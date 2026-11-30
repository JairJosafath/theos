// An outside spot (docs/plans/external-agents.md, step 8 of #260): an Agent
// whose harness is external runs outside the cluster, on its own account on
// the Git host, and loses six things the sandbox gives. The UI marks such an
// Agent wherever it names one, says on the Crew's page what its OutsideAgents
// condition says and where each account's access stands, and marks each run
// recorded with harness external. It decides nothing: the operator decides
// where an Agent may run, and the Crew and the Task say so in their status.

import {
  findCondition,
  type Agent,
  type Container,
  type Crew,
  type ContainerOutsideAccount,
  type Task,
} from '../k8s/types'

/** The harness of an Agent outside the cluster, and of the runs it records. */
export const HARNESS_EXTERNAL = 'external'

/** One thing the sandbox gives that an outside spot loses: its reason word and what is in its place. */
export interface OutsideLoss {
  reason: string
  says: string
}

/**
 * internal/model's OutsideLosses, in the loss table's order. Both sides are
 * held to testdata/outside/losses.json (TestOutsideLossesAreTheUIs312 in Go,
 * outside.test.ts here), so a word changed on one side alone fails a test.
 */
export const OUTSIDE_LOSSES: OutsideLoss[] = [
  { reason: 'NoFence', says: 'no NetworkPolicy, ServiceAccount or deadline holds the agent: only its own runtime' },
  { reason: 'OwnModelCredential', says: 'the agent brings its own model credential' },
  {
    reason: 'NoCheckpoint',
    says: 'a run that dies leaves its commits on the branch for the next claim; a pause offers nothing new and stops no run under way',
  },
  { reason: 'CostUnreported', says: "each run counts in runsWithoutCost; the Crew's budget does not see it" },
  {
    reason: 'OwnCredential',
    says: "the account's own token, with the scopes and the life its holder gives it: the factory takes the access away, and cannot narrow or end the token",
  },
  {
    reason: 'OfferIsAComment',
    says: 'the work order is a comment on the issue, told from a look-alike only by its author',
  },
]

/** internal/model's OutsideLossLine: the last line of every work order offered outside. */
export const OUTSIDE_LOSS_LINE = `Outside the cluster: ${OUTSIDE_LOSSES.map((l) => l.reason).join(', ')}.`

/** The Crew's condition that lists its spots filled outside and what each loses. */
export const CONDITION_OUTSIDE_AGENTS = 'OutsideAgents'

/** An external Agent's account and the spots it may fill; undefined for an Agent the factory runs. */
export function outsideOf(agent: Agent | undefined): { account: string; roles: string[] } | undefined {
  if (agent?.spec.harness !== HARNESS_EXTERNAL) return undefined
  return { account: agent.spec.external?.account ?? '', roles: agent.spec.external?.roles ?? [] }
}

/** The words on an outside mark: whose account it runs as, then the loss line. */
export function outsideTitle(account: string | undefined): string {
  return account ? `Runs outside the cluster as account ${account}. ${OUTSIDE_LOSS_LINE}` : OUTSIDE_LOSS_LINE
}

/** A spot of a Crew and the external Agent named in it. */
export interface OutsideSpot {
  /** As the Crew's page names it: implementer, spec writer, triager, or a route's implementer. */
  spot: string
  agent: string
  account: string
}

/** What a Crew's page says of its outside spots. */
export interface CrewOutside {
  /** Its spots whose Agent is external, each Agent once per spot. */
  spots: OutsideSpot[]
  /** The OutsideAgents condition's message, the operator's own words; undefined until it sets it. */
  message?: string
  /** The Container's record of each of these Agents' accounts on the repository. */
  accounts: ContainerOutsideAccount[]
}

/**
 * The spots of a Crew an external Agent fills, by its spec and the Agents as
 * the UI reads them, with the condition's words and the Container's record
 * of the accounts. Undefined when it has none and no condition says it has.
 */
export function crewOutside(crew: Crew, agents: Agent[], container?: Container): CrewOutside | undefined {
  const ns = crew.metadata.namespace ?? ''
  const external = (name: string) =>
    outsideOf(agents.find((a) => a.metadata.name === name && (!a.metadata.namespace || a.metadata.namespace === ns)))
  const spots: OutsideSpot[] = []
  const add = (spot: string, name: string | undefined) => {
    if (!name) return
    const out = external(name)
    if (out && !spots.some((s) => s.spot === spot && s.agent === name))
      spots.push({ spot, agent: name, account: out.account })
  }
  add('implementer', crew.spec.implementer.name)
  add('spec writer', crew.spec.specWriter?.name)
  add('triager', crew.spec.triager?.name)
  for (const r of crew.spec.routes ?? []) add(`implementer for ${r.label}`, r.implementer?.name)
  const condition = findCondition(crew.status?.conditions, CONDITION_OUTSIDE_AGENTS)
  const message = condition?.status === 'True' ? condition.message?.trim() || undefined : undefined
  if (!spots.length && !message) return undefined
  const agentNames = new Set(spots.map((s) => s.agent))
  const accounts = (container?.status?.outsideAccounts ?? []).filter((a) => agentNames.has(a.agent))
  return { spots, message, accounts }
}

/** Where an account's write access stands, in words. */
export function describeAccess(a: ContainerOutsideAccount): string {
  switch (a.state) {
    case 'Given':
      return 'has write access to the repository'
    case 'NotInvited':
      return 'was given write access and has not accepted the invitation yet'
    case 'Refused':
      return 'was refused: no work is offered to it'
  }
  return a.state
}

/** The waits of a Task's outside turn, as its Progressing condition names them. */
const OUTSIDE_TURN: Record<string, string> = {
  WaitingForAgent: 'offered on the issue, not claimed yet',
  RunningOutside: 'claimed, running outside the cluster',
  DoneNotHead: 'said done for a commit that is not the branch’s head',
}

/** A Task's outside turn under way: what its Progressing condition says, in words; undefined for none. */
export function outsideTurn(task: Task): { reason: string; words: string; since?: string } | undefined {
  const progressing = findCondition(task.status?.conditions, 'Progressing')
  const reason = progressing?.reason
  if (!reason || !(reason in OUTSIDE_TURN)) return undefined
  return { reason, words: OUTSIDE_TURN[reason], since: progressing.lastTransitionTime || undefined }
}

/** The history reasons of an outside turn on which no run is under way yet. */
export const OUTSIDE_NOT_RUNNING = ['WaitingForAgent', 'WaitingForAccess', 'AccountNotInvited']
