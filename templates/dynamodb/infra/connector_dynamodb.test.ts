import { App, Stack } from 'aws-cdk-lib';
import type { CfnElement } from 'aws-cdk-lib';
import { Match, Template } from 'aws-cdk-lib/assertions';
import { Role, ServicePrincipal } from 'aws-cdk-lib/aws-iam';
import { Code, Function as LambdaFunction, Runtime } from 'aws-cdk-lib/aws-lambda';
import { describe, expect, it } from 'vitest';

import {
  DYNAMODB_ACTIONS,
  DYNAMODB_TABLE_NAME,
  connectDynamoDB,
  grantDynamoDB,
} from './connector_dynamodb';
import type { DataStoreUser } from './connector_dynamodb';
import { TIER_RULES } from './standard';
import type { Tier } from './standard';

/** A stack holding one function connected to the table, for `tier`. */
function synth(tier: Tier): Template {
  const stack = new Stack(new App(), 'test');
  const fn = new LambdaFunction(stack, 'Fn', {
    runtime: Runtime.NODEJS_24_X,
    handler: 'index.handler',
    code: Code.fromInline('export const handler = async () => {};'),
  });
  connectDynamoDB(stack, fn, TIER_RULES[tier]);
  return Template.fromStack(stack);
}

describe('connectDynamoDB', () => {
  it('keeps an on-demand table keyed by pk and sk, kept and recoverable in production', () => {
    const template = synth('production');
    template.resourceCountIs('AWS::DynamoDB::Table', 1);
    template.hasResource('AWS::DynamoDB::Table', {
      DeletionPolicy: 'Retain',
      UpdateReplacePolicy: 'Retain',
      Properties: {
        KeySchema: [
          { AttributeName: 'pk', KeyType: 'HASH' },
          { AttributeName: 'sk', KeyType: 'RANGE' },
        ],
        BillingMode: 'PAY_PER_REQUEST',
        SSESpecification: { SSEEnabled: true },
        PointInTimeRecoverySpecification: { PointInTimeRecoveryEnabled: true },
        DeletionProtectionEnabled: true,
      },
    });
  });

  it('throws the table away with the stack in development', () => {
    synth('development').hasResource('AWS::DynamoDB::Table', {
      DeletionPolicy: 'Delete',
      Properties: {
        PointInTimeRecoverySpecification: { PointInTimeRecoveryEnabled: false },
        DeletionProtectionEnabled: false,
      },
    });
  });

  it("hands the function the table's name and lets it make only the item calls", () => {
    const template = synth('production');
    template.hasResourceProperties('AWS::Lambda::Function', {
      Environment: { Variables: { [DYNAMODB_TABLE_NAME]: { Ref: Match.anyValue() } } },
    });
    expect(grantedActions(template)).toEqual([...DYNAMODB_ACTIONS]);
  });

  it('takes any grantee with an environment, not only a Lambda: a task role and its container', () => {
    const stack = new Stack(new App(), 'test');
    const role = new Role(stack, 'TaskRole', {
      assumedBy: new ServicePrincipal('ecs-tasks.amazonaws.com'),
    });
    const environment: Record<string, string> = {};
    const user: DataStoreUser = {
      grantPrincipal: role,
      addEnvironment: (key, value) => {
        environment[key] = value;
      },
    };
    const table = connectDynamoDB(stack, user, TIER_RULES.production);
    expect(environment).toEqual({ [DYNAMODB_TABLE_NAME]: table.tableName });
    const template = Template.fromStack(stack);
    template.resourceCountIs('AWS::Lambda::Function', 0);
    template.hasResourceProperties('AWS::IAM::Policy', {
      Roles: [{ Ref: stack.getLogicalId(role.node.defaultChild as CfnElement) }],
    });
    expect(grantedActions(template)).toEqual([...DYNAMODB_ACTIONS]);
  });

  it('gives each of two functions only the item calls it makes (#274)', () => {
    const stack = new Stack(new App(), 'test');
    const checker = fnIn(stack, 'Checker');
    const web = fnIn(stack, 'Web');
    const table = connectDynamoDB(stack, checker, TIER_RULES.production, [
      'dynamodb:GetItem',
      'dynamodb:UpdateItem',
    ]);
    grantDynamoDB(table, web, ['dynamodb:Query']);
    const template = Template.fromStack(stack);
    template.resourceCountIs('AWS::DynamoDB::Table', 1);
    const role = (f: LambdaFunction): string =>
      stack.getLogicalId(f.role?.node.defaultChild as CfnElement);
    expect(grantedActions(template, role(checker))).toEqual([
      'dynamodb:GetItem',
      'dynamodb:UpdateItem',
    ]);
    expect(grantedActions(template, role(web))).toEqual(['dynamodb:Query']);
    for (const f of ['Checker', 'Web']) {
      template.hasResourceProperties('AWS::Lambda::Function', {
        Role: { 'Fn::GetAtt': [Match.stringLikeRegexp(`^${f}`), 'Arn'] },
        Environment: { Variables: { [DYNAMODB_TABLE_NAME]: { Ref: Match.anyValue() } } },
      });
    }
  });

  it('refuses to grant no item call at all', () => {
    const stack = new Stack(new App(), 'test');
    const table = connectDynamoDB(stack, fnIn(stack), TIER_RULES.production);
    expect(() => {
      grantDynamoDB(table, fnIn(stack, 'Other'), []);
    }).toThrow(/at least one/);
  });
});

/** A Lambda function in `stack`, named `id`. */
function fnIn(stack: Stack, id = 'Fn'): LambdaFunction {
  return new LambdaFunction(stack, id, {
    runtime: Runtime.NODEJS_24_X,
    handler: 'index.handler',
    code: Code.fromInline('export const handler = async () => {};'),
  });
}

/** Every action the stack's policies grant, sorted: those attached to `role` when it names one. */
function grantedActions(template: Template, role?: string): string[] {
  const statements = Object.values(template.findResources('AWS::IAM::Policy'))
    .map(
      (policy) =>
        (
          policy as {
            Properties: {
              Roles: { Ref: string }[];
              PolicyDocument: { Statement: { Action: unknown }[] };
            };
          }
        ).Properties,
    )
    .filter((p) => role === undefined || p.Roles.some((r) => r.Ref === role))
    .flatMap((p) => p.PolicyDocument.Statement);
  return statements
    .flatMap((s) => [s.Action].flat())
    .map(String)
    .sort();
}
