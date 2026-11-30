// #312, step 8 of the external-agents plan (#260): the UI marks an outside
// spot with the plan's words, on the Crew's spot, on the Agent wherever it is
// named and on each run. The words are the operator's: the Crew's
// OutsideAgents condition as it says it, and the loss table held to
// internal/model's by testdata/outside/losses.json.

import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest'
import type { CrewWriter } from '../../k8s/crews'
import type { Agent, Container, Crew, Task, TaskTransition } from '../../k8s/types'
import { agentRole } from '../../model/factory'
import { taskNextStep } from '../../model/lifecycle'
import { OUTSIDE_LOSSES, OUTSIDE_LOSS_LINE, crewOutside, outsideTurn } from '../../model/outside'
import lossesJSON from '../../model/testdata/outside/losses.json?raw'
import { AgentName } from '../bits'
import { CrewPage } from './CrewPage'
import { agentRuns } from './rows'
import { TaskPage } from './TaskPage'

const NS = 'webshop'
const LINE =
  'Outside the cluster: NoFence, OwnModelCredential, NoCheckpoint, CostUnreported, OwnCredential, OfferIsAComment.'
// The operator's message, as model.OutsideAgentsMessage writes it.
const CONDITION = `Filled outside the cluster: implementer laptop. ${LINE}`

const inside: Agent = {
  metadata: { name: 'reviewer', namespace: NS },
  spec: { image: 'agent:1', harness: 'claude-code', model: 'opus' },
}
const laptop: Agent = {
  metadata: { name: 'laptop', namespace: NS },
  spec: {
    displayName: 'Ada’s laptop',
    harness: 'external',
    external: { account: 'ada-agent', roles: ['implementer'], delegateOf: 'ada@example.com' },
  },
}
const agents = [inside, laptop]

const crew: Crew = {
  metadata: { name: 'orders-api', namespace: NS },
  spec: { containerRef: { name: 'orders-api' }, implementer: { name: 'laptop' }, reviewer: { name: 'reviewer' } },
  status: {
    phase: 'Working',
    conditions: [
      {
        type: 'OutsideAgents',
        status: 'True',
        reason: 'OutsideAgents',
        message: CONDITION,
        lastTransitionTime: '2026-11-30T09:00:00Z',
      },
    ],
  },
}
const container = (state: 'Given' | 'NotInvited' | 'Refused', reason?: string, message?: string): Container =>
  ({
    metadata: { name: 'orders-api', namespace: NS },
    spec: { softwareSystemRef: { name: 'shop' }, type: 'service', gitProviderRef: { name: 'gitea' } },
    status: { outsideAccounts: [{ agent: 'laptop', account: 'ada-agent', state, reason, message }] },
  }) as Container
const writer = {} as CrewWriter

const step = (phase: TaskTransition['phase'], round: number, reason?: string): TaskTransition => ({
  phase,
  round,
  reason,
  at: `2026-11-30T10:0${round}:00Z`,
})
function task(status: Task['status']): Task {
  return {
    metadata: { name: 'orders-api-7', namespace: NS },
    spec: {
      containerRef: { name: 'orders-api' },
      agentRef: { name: 'laptop' },
      reviewerRef: { name: 'reviewer' },
      issue: 7,
    },
    status: { issueTitle: 'Refunds', ...status },
  }
}
const progressing = (reason: string) => ({
  type: 'Progressing',
  status: 'False' as const,
  reason,
  message: reason,
  lastTransitionTime: '2026-11-30T10:05:00Z',
})

/** The page's text, without its markup. */
const text = (html: string) => html.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ')

beforeAll(() => vi.stubGlobal('window', { location: { pathname: '/', search: '', hash: '' } }))
afterAll(() => vi.unstubAllGlobals())

describe('the loss words (#312)', () => {
  it('are internal/model’s, as testdata/outside/losses.json holds them (TestOutsideLossesAreTheUIs312)', () => {
    expect(OUTSIDE_LOSSES).toEqual(JSON.parse(lossesJSON))
  })

  it('make the loss line the operator ends every work order with', () => {
    expect(OUTSIDE_LOSS_LINE).toBe(LINE)
  })
})

describe('the outside mark on an Agent (#312)', () => {
  it('marks an external Agent wherever it is named, with its account and the loss line', () => {
    const role = agentRole(agents, NS, 'laptop')
    expect(role.outside).toEqual({ account: 'ada-agent' })
    const html = renderToStaticMarkup(createElement(AgentName, { role }))
    expect(html).toContain('class="outside-mark"')
    expect(text(html)).toContain('Ada’s laptop outside')
    expect(html).toContain(`Runs outside the cluster as account ada-agent. ${LINE}`)
  })

  it('leaves an Agent the factory runs unmarked', () => {
    const role = agentRole(agents, NS, 'reviewer')
    expect(role.outside).toBeUndefined()
    expect(renderToStaticMarkup(createElement(AgentName, { role }))).not.toContain('outside')
  })
})

describe('the Crew’s outside spot (#312)', () => {
  const render = (c: Crew, containers: Container[] = []) =>
    renderToStaticMarkup(
      createElement(CrewPage, { crew: c, agents, tasks: [], containers, standards: [], briefs: [], writer }),
    )

  it('marks the spot, says the OutsideAgents condition’s words and what each loss is', () => {
    const html = render(crew, [container('Given')])
    const t = text(html)
    expect(t).toContain('Outside the cluster')
    expect(html).toContain(`role="note">${CONDITION}</p>`)
    expect(t).toContain('implementer · Agent laptop outside')
    expect(t).toContain('Account ada-agent has write access to the repository')
    for (const l of OUTSIDE_LOSSES) expect(t).toContain(`${l.reason} ${l.says}`.replace(/'/g, '&#x27;'))
    // The implementer's row in "Who works" carries the mark too; the reviewer's does not.
    expect(t).toContain('Implements Ada’s laptop outside')
    expect(t).toContain('Reviews reviewer opus Places')
  })

  it('says where the account stands: waiting on its invitation, or refused and why', () => {
    expect(text(render(crew, [container('NotInvited', 'AccountNotInvited')]))).toContain(
      'was given write access and has not accepted the invitation yet (AccountNotInvited)',
    )
    const refused = text(
      render(crew, [
        container(
          'Refused',
          'AccountAdministers',
          'Agent laptop names account ada-agent, which administers the repository',
        ),
      ]),
    )
    expect(refused).toContain('was refused: no work is offered to it: Agent laptop names account ada-agent')
    expect(text(render(crew))).toContain('Account ada-agent has no access to the repository recorded yet')
  })

  it('names the spot before the operator has said so, and nothing for a Crew all inside', () => {
    const unsaid = { ...crew, status: {} }
    expect(crewOutside(unsaid, agents)?.message).toBeUndefined()
    expect(text(render(unsaid))).toContain('The operator has not said yet which of its spots it fills outside.')
    const allInside = { ...crew, spec: { ...crew.spec, implementer: { name: 'reviewer' } }, status: {} }
    expect(crewOutside(allInside, agents)).toBeUndefined()
    expect(render(allInside)).not.toContain('crew-outside')
  })

  it('lists a spec writer, a triager and a route’s implementer outside', () => {
    const wide: Crew = {
      ...crew,
      spec: {
        ...crew.spec,
        implementer: { name: 'reviewer' },
        specWriter: { name: 'laptop' },
        triager: { name: 'laptop' },
        routes: [{ label: 'kind/docs', implementer: { name: 'laptop' } }],
      },
    }
    expect(crewOutside(wide, agents)?.spots.map((s) => s.spot)).toEqual([
      'spec writer',
      'triager',
      'implementer for kind/docs',
    ])
    const t = text(render(wide))
    expect(t).toContain('Writes specs Ada’s laptop outside')
    expect(t).toContain('Triages Ada’s laptop outside')
  })
})

describe('each outside run (#312)', () => {
  it('marks a run recorded with harness external, and says it recorded no cost', () => {
    const t = task({
      phase: 'Reviewing',
      round: 1,
      runsWithoutCost: 1,
      runs: [{ round: 1, role: 'implement', agent: 'laptop', harness: 'external', endedAt: '2026-11-30T10:30:00Z' }],
    })
    expect(agentRuns(t).map((r) => [r.n, r.role, r.agent, Boolean(r.outside)])).toEqual([
      [1, 'implement', 'laptop', true],
    ])
    const html = renderToStaticMarkup(createElement(TaskPage, { task: t, agents }))
    expect(text(html)).toContain('round 1, implement by laptop outside')
    expect(text(html)).toContain('no cost recorded')
    expect(html).toContain(`Runs outside the cluster as account ada-agent. ${LINE}`)
    // The overview says where its turns go, and what they lose.
    expect(text(html)).toContain('Its turns are offered on the issue to account ada-agent')
    expect(text(html)).toContain('What its outside runs lose')
  })

  it.each([
    ['WaitingForAgent', 'offered on the issue, not claimed yet'],
    ['RunningOutside', 'claimed, running outside the cluster'],
    ['DoneNotHead', 'said done for a commit that is not the branch’s head'],
  ])('shows the turn under way, with no sandbox, while the Task says %s', (reason, words) => {
    const t = task({
      phase: 'Implementing',
      round: 1,
      conditions: [progressing(reason)],
      history: [step('Implementing', 1, reason)],
    })
    expect(outsideTurn(t)?.words).toBe(words)
    const runs = agentRuns(t)
    expect(runs.map((r) => [r.n, r.agent, r.current, r.outside, r.outsideTurn])).toEqual([
      [1, 'laptop', true, true, words],
    ])
    const html = text(renderToStaticMarkup(createElement(TaskPage, { task: t, agents })))
    expect(html).toContain(`round 1, implement by laptop outside`)
    expect(html).toContain(`${words}, since`)
    // Since the condition says, not "never"; and what a person does now names the issue, not a sandbox.
    expect(runs[0].at).toBe('2026-11-30T10:05:00Z')
    expect(taskNextStep(t)?.text).toContain('issue #7')
    expect(html).not.toContain('in a sandbox')
  })

  it('marks a run from the history alone, and starts none while the offer or the access waits', () => {
    const waiting = task({
      phase: 'Merged',
      history: [
        step('Implementing', 1, 'WaitingForAccess'),
        step('Implementing', 1, 'WaitingForAgent'),
        step('Implementing', 1, 'RunningOutside'),
        step('Reviewing', 1, 'Running'),
        step('Merged', 1, 'Merged'),
      ],
    })
    expect(agentRuns(waiting).map((r) => [r.n, r.role, r.agent, Boolean(r.outside)])).toEqual([
      [1, 'implement', 'laptop', true],
      [2, 'review', 'reviewer', false],
    ])
  })
})
