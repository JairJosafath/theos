# aws-event-ts (Framework)

An event consumer on AWS in TypeScript: an EventBridge rule on the default
event bus that invokes a Lambda function, storing the item each event
carries in DynamoDB through the AWS SDK v3, with a dead-letter queue for the
events that keep failing and its infrastructure as a CDK app. Nothing
deploys: the check synthesizes the CloudFormation offline.

- **Supports:** `worker`
- **Layout:** `src/handler.ts` creates the DynamoDB client, Powertools'
  `Logger` and `Metrics` and the idempotent `consume` at module scope, reads
  `TABLE_NAME` and `IDEMPOTENCY_TABLE_NAME`, and runs each event through
  `reporting(checkingFirst(consumeOnce))`: `checkingFirst` refuses an event
  that carries no item before it is recorded, `consumeOnce` is
  `counting(consume)` behind Powertools' `makeIdempotent` (keyed by the
  EventBridge event's `id`, which every retry keeps, records kept a day, so
  an event delivered twice is stored and counted once, and a failure keeps
  no record), `counting` counts `ConsumedEvents` with `Metrics` and logs
  the event's id, and `reporting` counts `FailedEvents` and logs a failure
  with the event's id alone, throwing again so Lambda retries the event. `consume` in
  `src/consume.ts` checks the event with `checkEvent` and stores the item
  of its `detail`, where a Container's own work goes, and throws `Malformed`
  for an event that carries none. `src/items.ts` holds the rules (an
  EventBridge event has a non-empty `id`, `source` and `detail-type`; an
  item has an id of 1 to 64 letters, digits, `-` or `_`, a name of at most
  200 characters, trimmed, and a whole quantity, 0 or more) and imports
  neither the SDK nor the `aws-lambda` types; `src/item_store.ts` wraps
  DynamoDB behind the `ItemStore` interface, as `aws-queue-ts` has them.
  Tests next to the code (`*.test.ts`) use a fake store and a fake document
  client; none calls AWS.
- **Operations:** `infra/operations.ts`, rendered from `.Operations` (the
  Container's `spec.operations` with the factory's defaults), exports one
  frozen `OPERATIONS` of the Standard's `Operations` type: `backups`
  (`retentionDays`, `copyToRegion`), `recovery` (`rpo`, `rto`) and `alerts`
  (`email`), each string rendered with `ts`. The factory overwrites it when
  the block changes; it is not a protected path.
- **Infrastructure:** `infra/stacks.ts` exports `defineStacks(app: App, tier:
  Tier): Stack[]`, which adds one stack named after the package (the
  Container, and `<name>-development` in development, the Standard's
  `stackNameFor`), `infra/event_stack.ts`, built for the tier with the
  Standard's `TIER_RULES` and the stack's name as the events' `source` (the
  Container's, `<name>-development` in development, so a development stack
  never takes production's events),
  and in production with `copyToRegion` and backups set a second,
  `<name>-backup-copy` in that region (`infra/backups.ts`'s
  `BackupCopyStack`, as `aws-lambda-ts` has it), which the first depends on.
  The stack has one EventBridge rule, `Events`, on the account's default
  event bus, where a rule's `Ref` is its name and so the `RuleName` of its
  metrics (on a custom bus it is `bus|rule`); its pattern is
  `eventPatternFor(source)`, `{"source": [<the stack's name>], "detail-type":
  ["ItemSubmitted"]}`. Its target is the function, with a retry policy (10
  attempts within an hour) and the dead-letter queue; CDK's target adds the
  function's resource policy for `events.amazonaws.com` with the rule's ARN
  as `SourceArn`, and the queue policy's statement letting the rule, by the
  same `aws:SourceArn`, send to the dead-letter queue. One SQS queue, the
  dead-letter queue (kept 14 days, SQS-managed encryption, a queue policy
  refusing requests without TLS, `RETAIN` in production, `DESTROY` in
  development; `AwsSolutions-SQS3` acknowledged, since no redrive policy
  names it). Two on-demand DynamoDB tables, the items and Powertools'
  idempotency records (TTL `expiration`), KMS-encrypted, with point-in-time
  recovery, deletion protection and `RETAIN` in production and none of
  them, `DESTROY`, in development. A `NodejsFunction` (Node.js 24, arm64,
  256 MB, 30 seconds, JSON logs to its own log group, X-Ray `Active` in
  production only, its own role granted only `PutItem` on the items,
  `GetItem`, `PutItem`, `UpdateItem` and `DeleteItem` on the idempotency
  records, `sqs:SendMessage` on the dead-letter queue and writing its log
  group), invoked asynchronously: its `EventInvokeConfig` retries an event
  that threw twice within an hour, and its `DeadLetterConfig` names the
  dead-letter queue. `infra/alarms.ts`'s `Alarms` makes the alarm topic,
  the `AlertEmail` parameter, the subscription under `HasAlertEmail` and
  the `MonitoringFacade` with a dashboard named after the stack, as in
  `aws-lambda-ts`: alarms on the events the rule lost (`FailedInvocations`
  and `InvocationsFailedToBeSentToDlq` of `AWS/Events` by `RuleName`, any,
  missing data not breaching), the dead-letter queue's depth (any message),
  the function's errors, throttles and p99 duration (over 24 seconds of its
  30), and each table's read and write throttles and system errors, each on
  one bad five-minute period. In production with `retentionDays` over 0,
  `infra/backups.ts`'s `Backups` adds the vault, the daily plan and the
  selection of its `Items` table by ARN, as in `aws-ec2-ts`, never by the
  Container's tag, which a development stack carries too, nor the
  `Idempotency` table, whose records expire (#1267). The
  stack outputs `EntryPoint` (the rule's ARN), `EventPattern` (the pattern
  as EventBridge's JSON, what a producer's events on the default bus must
  match), `FunctionName` (what a person invokes to run a dead-lettered event
  again) and `AlarmTopicArn`. `infra/event_stack.test.ts` asserts it with
  `Template.fromStack` for both tiers.
- **Data stores:** `infra/connectors.ts`, rendered from `.Connectors`, exports
  `DATA_STORES`: one entry per Connector of a DataStore the Container's
  Relationships name that this Framework knows (`dynamodb`, whose
  `infra/connector_dynamodb.ts` makes the table, and since v1.3.0 `rds`,
  whose `infra/connector_rds.ts` makes an Aurora Serverless v2 PostgreSQL
  cluster), and none otherwise. A `DataStore` is a `Table` or a
  `DatabaseCluster`. The stack calls each entry with the function and the
  tier's `TIER_RULES`, so the Connector makes its store, grants the function
  its calls and hands it the store's name or ARNs; the stack alarms on a
  table like its own, on a cluster by its CPU (90%) and its connections (nine
  tenths of what its largest capacity allows, `maxConnections`), and backs
  each up by ARN (`Arn`, `DBClusterArn`). The `Items` table stays beside it as the starter's example; the
  README says new data goes in the DataStore's table. `infra/connectors.ts`
  is aws-lambda-ts's.
- **Writes:** `package.json`, `package-lock.json`, `tsconfig.json`,
  `vitest.config.mts`, `cdk.json`, `src/`, `infra/stacks.ts`,
  `infra/event_stack.ts`, `infra/event_stack.test.ts`, `infra/alarms.ts`,
  `infra/backups.ts`, `infra/operations.ts`, `infra/connectors.ts`,
  `README.md`, `CHANGELOG.md`, `.gitignore`
- **Package:** `name` is the Container, version `0.0.1`, private and
  licensed as the repository is scaffolded (`UNLICENSED` with no license, #73), an ES module, `engines.node` `>=22`. The SDK clients and
  Powertools' `logger`, `metrics` and `idempotency` 2.36.0 are
  `dependencies`, which esbuild bundles into the function (not the
  runtime's copy); the CDK, CDK Nag, `cdk-monitoring-constructs` 10.3.2,
  tsx and the Standard's tools are `devDependencies`.
- **Build:** `NodejsFunction` bundles `src/handler.ts` with the installed
  esbuild (`forceDockerBundling: false`, minified, with a source map); never
  Docker. `cdk.json`'s `app` runs `infra/main.ts` with tsx, and its context
  holds the feature flags `cdk init` of aws-cdk 2.1145.0 recommends.
- **Tests:** vitest runs `src/**/*.test.ts` and `infra/**/*.test.ts` in
  Node, with a 60-second timeout for the tests that synthesize a stack and
  120 seconds for a `beforeAll` that synthesizes both tiers.
- **Type check:** `tsconfig.json` is `strict` with `noUncheckedIndexedAccess`,
  `exactOptionalPropertyTypes` and the other strict flags, Node's types and
  `resolveJsonModule`; `noEmit`. It includes `src`, `infra` and
  `vitest.config.mts`.
- **Lockfile:** `package-lock.json` was generated by npm 11 on Node 24; only its
  two `name` fields are templated, so `npm ci` installs exactly the versions
  in `package.json`. `allowScripts` lets esbuild's install script run.
- **Standard:** made for `aws-standard` v1.17.0 or later (since
  this Framework's v1.1.0; the first whose test takes a table left out of the backups; v1.14.0 is the first that supports this Framework), which owns
  `infra/main.ts`, `infra/standard.ts` (the tier, `TIER_RULES` and the
  `Operations` type this Framework imports) and `infra/standard.test.ts`. Lists its tools in
  `devDependencies` with exact versions: `eslint` 10.11.0, `@eslint/js`
  10.0.1, `typescript-eslint` 8.71.0, `prettier` 3.9.9, `typescript` 6.0.3,
  `vitest` 5.0.3, `esbuild` 0.28.2, `aws-cdk-lib` 2.273.0, `constructs`
  10.8.1, `aws-cdk` 2.1145.0, `cdk-nag` 3.0.2 and `tsx` 4.23.15. TypeScript
  is 6.0.3 because typescript-eslint 8.71 supports `<6.1.0`.
- **History:** v1.1.0 (with `aws-standard` v1.17.0) backs up the stack's
  data tables by ARN instead of everything carrying the Container's tag,
  which reached a `<name>-development` stack's tables too (#1267); the `Idempotency` table, whose records expire, is left
  out.
  v1.1.1's README deploys production with `--all`, as a `copyToRegion`
  makes a second stack, `<name>-backup-copy` (#1465).
  v1.2.0 renders `infra/connectors.ts` and connects the function to each
  `dynamodb` DataStore's table, alarming on it and backing it up (#1741).
- **Devcontainer:** `.thopus/devcontainer.json` uses `thopus/go:1.26`, the
  Go and Node toolchain CI and agents use, with ESLint and Prettier set up.

## How a template works

Everything in this repository is copied into the new Container repository at the
same path, except `.thopus/`, which is input for the factory. Files ending in
`.tmpl` are rendered with Go `text/template` (missing keys are errors) and lose the
suffix; a `.tmpl` that renders to only whitespace is left out. Other files are copied
byte for byte. Paths are never rendered, only contents.

Data: `.Project`, `.SoftwareSystem`, `.Container`, `.DisplayName`, `.Type`, the chosen
`.Framework`, `.Standard`, `.Compute` and `.Deployment` (empty when none is chosen),
`.Connectors` (sorted names) and `.Operations` (the Container's
`spec.operations`, defaults filled in). Functions: `has`, `snake`, `upper`,
`lower`, `dart`, `ts` (a TypeScript string literal, quoted as Prettier
quotes it), plus the `text/template` builtins. `infra/operations.ts.tmpl` is
the one TypeScript file rendered: the CDK app reads the stack's name and
description from `package.json`.

Each path belongs to exactly one layer; `.devcontainer/**` and `.thopus.yaml`
belong to the operator. Release a change by tagging a new version and bumping it in
`templates/versions.txt` of thopus; a tag is never moved.
