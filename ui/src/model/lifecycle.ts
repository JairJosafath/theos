// Each kind's lifecycle (docs/plans/done/ui-lifecycle.md, decision 3; #705's table,
// "Lifecycle of each level"): the phases on its path, the side exits off it,
// what moves it along, and what a person does at each step. Object pages read
// it from here, so no page invents its own. Pure, and read only from status.

import type {
  Brief,
  BriefPhase,
  Condition,
  Container,
  ContainerPhase,
  Crew,
  CrewPhase,
  Relationship,
  SessionPhase,
  Task,
  TaskPhase,
} from '../k8s/types'
import { briefTarget } from '../k8s/crews'
import { findCondition } from '../k8s/types'
import { describeBriefPhase } from './brief'
import { choicesOf } from './choices'
import { isFinal } from './factory'
import { outsideTurn } from './outside'
import {
  describeContainerPhase,
  describeCrewPhase,
  describeSessionPhase,
  describeTaskPhase,
  type Tone,
} from './describe'

export type LifecycleKind =
  | 'Brief'
  | 'Container'
  | 'Crew'
  | 'Task'
  | 'Project'
  | 'SoftwareSystem'
  | 'Relationship'
  | 'Session'
  | 'Standard'
  | 'Compute'
  | 'Bundle'
  | 'Domain'
  | 'Deployment'
  | 'GitProvider'
  | 'DeployTarget'
  | 'Benchmark'
  | 'TestEnvironment'

interface StepDef {
  phase: string
  /** What a person does while the object is at this step. */
  person: string
}

interface LifecycleDef {
  path: StepDef[]
  /** Phases off the path, such as Failed. */
  exits: StepDef[]
  /** What moves the object along its path. */
  moves: string
  describe: (phase: string | undefined) => { label: string; tone: Tone; explanation: string }
  /** For a kind with no phases (an empty path): what a person does with it, always. */
  still?: string
}

/** A kind with no phases: no path, no exits, and the same thing to do always. */
function phaseless(moves: string, still: string): LifecycleDef {
  return {
    path: [],
    exits: [],
    moves,
    still,
    describe: () => ({ label: '', tone: 'unknown', explanation: '' }),
  }
}

const SESSION_TONES: Record<SessionPhase, Tone> = { Active: 'ok', Stale: 'waiting' }

/** The Applied reasons of a Container to DataStore Relationship, as steps. */
const APPLIED: Record<string, { label: string; tone: Tone; explanation: string }> = {
  WaitingForScaffold: {
    label: 'Waiting for the scaffold',
    tone: 'waiting',
    explanation: 'Its Connector is applied when the Container is scaffolded.',
  },
  AppliedAtScaffold: {
    label: 'Applied at the scaffold',
    tone: 'ok',
    explanation: 'Its Connector was part of the Container’s scaffold.',
  },
  AddedAfterScaffold: {
    label: 'Added after the scaffold',
    tone: 'waiting',
    explanation: 'The Container was scaffolded before it existed; the factory scaffolds once, so it is not applied.',
  },
}

const CATALOG_STILL =
  'Nothing: Containers name it, and it is rendered into their repositories when they are scaffolded. A new template ref reaches only new Containers.'

const LIFECYCLES: Record<LifecycleKind, LifecycleDef> = {
  Brief: {
    path: [
      {
        phase: 'Pending',
        person: 'Nothing yet: the first round starts by itself. You can add a prompt, or pause the Brief.',
      },
      {
        phase: 'Planning',
        person: 'Nothing: wait for the round. A prompt you add now waits for the next round.',
      },
      {
        phase: 'Applying',
        person: 'Nothing: wait for the round. A prompt you add now waits for the next round.',
      },
      {
        phase: 'Planned',
        person:
          'Add a prompt to steer the next round; take or skip suggestions; answer what needs you; pause or resume.',
      },
    ],
    exits: [
      { phase: 'NeedsInput', person: "Answer the planner's question in a prompt; it starts the next round." },
      { phase: 'Failed', person: 'Read why the round failed, then add a prompt; it starts the next round.' },
    ],
    moves: 'A new prompt starts a round; with autopilot on, the Brief starts tending rounds by itself.',
    describe: (phase) => describeBriefPhase(phase as BriefPhase | undefined),
  },
  Container: {
    path: [
      { phase: 'Pending', person: 'Nothing, unless a condition below names something missing: create it.' },
      { phase: 'Scaffolding', person: 'Nothing: the factory is creating the repository.' },
      {
        phase: 'Ready',
        person: 'Work in its repository. When a Standard update pull request leaves files out, bring them up to date.',
      },
    ],
    exits: [{ phase: 'Failed', person: 'Fix what the failed condition names, then retry the scaffold.' }],
    moves: 'Scaffolded once, when created; a bump of its Standard’s ref opens an update pull request.',
    describe: (phase) => describeContainerPhase(phase as ContainerPhase | undefined),
  },
  Crew: {
    path: [
      {
        phase: 'Waiting',
        person:
          'Fix what its Ready condition names, such as a Container that isn’t Ready yet; the Crew goes on by itself.',
      },
      {
        phase: 'Idle',
        person:
          'Nothing is ready to pick up. Label an issue with acceptance criteria status/ready in its Container’s repository, and the Crew takes it.',
      },
      { phase: 'Working', person: 'Nothing: its Tasks run. Follow them below.' },
    ],
    exits: [
      {
        phase: 'Paused',
        person: 'Resume it when it should pick up issues again; a Task already started runs to its end.',
      },
    ],
    moves:
      'Ready issues and free places: it starts a Task per ready issue, urgent and lowest number first, as many at once as its parallel count.',
    describe: (phase) => describeCrewPhase(phase as CrewPhase | undefined),
  },
  Task: {
    path: [
      { phase: 'Pending', person: 'Nothing: it waits for its Container, an earlier Task or a free agent slot.' },
      { phase: 'Implementing', person: 'Nothing: the agent writes the change in a sandbox.' },
      {
        phase: 'Checking',
        person: 'Nothing: CI runs on the pull request; failed checks go back to the agent in the next round.',
      },
      {
        phase: 'Reviewing',
        person: 'Nothing: an agent reviews the pull request; changes it asks for start the next round.',
      },
      {
        phase: 'Verifying',
        person:
          'Nothing: where the Crew names a verifier, it runs the change against each acceptance criterion; a failure starts the next round.',
      },
      { phase: 'Merged', person: 'Nothing: the change is in. Take or skip the follow-up issues the review proposed.' },
    ],
    exits: [
      {
        phase: 'AwaitingApproval',
        person:
          'A spec, or a change the Crew’s approval rules hold for a person: read it and approve its pull request on the Git host; then it merges.',
      },
      {
        phase: 'Blocked',
        person: 'Review and merge the Standard change it filed; the Task goes on when it merges.',
      },
      {
        phase: 'Failed',
        person: 'Read why it failed. To try again, give the work a new Task, or do it by hand.',
      },
      {
        phase: 'Approved',
        person: 'Nothing: a Benchmark’s run ends here instead of merging; its Benchmark compares it with the others.',
      },
    ],
    moves: 'The agent, CI and the reviewer, round by round, up to its implementer’s maxRounds.',
    describe: (phase) => describeTaskPhase(phase as TaskPhase | undefined),
  },
  Project: phaseless(
    'One per namespace, made by the chart or the planner; it counts what its namespace holds.',
    'Nothing: pick it to see its story. Its conditions say when something about the namespace is wrong.',
  ),
  SoftwareSystem: phaseless(
    'Part of the model; its counts follow its Containers.',
    'Nothing: its Containers are where the work is. Open one below.',
  ),
  Relationship: {
    path: [
      { phase: 'WaitingForScaffold', person: 'Nothing: its Connector is applied when the Container is scaffolded.' },
      { phase: 'AppliedAtScaffold', person: 'Nothing: its Connector is in the Container’s repository.' },
    ],
    exits: [
      {
        phase: 'AddedAfterScaffold',
        person:
          'Add what its Connector would have, by hand, in the Container’s repository: the factory scaffolds a Container once and never again.',
      },
    ],
    moves: 'Only a Container to DataStore relationship moves: the Container’s scaffold applies its Connector.',
    describe: (phase) =>
      (phase ? APPLIED[phase] : undefined) ?? {
        label: 'Not reported yet',
        tone: 'unknown',
        explanation: 'The factory has not reported whether it is applied.',
      },
  },
  Session: {
    path: [{ phase: 'Active', person: 'Open it in the editor to join the work.' }],
    exits: [
      {
        phase: 'Stale',
        person: 'Nothing: its client stopped sending heartbeats. It turns Active again when they come back.',
      },
    ],
    moves: 'Its client (thopus-session) sends heartbeats; the operator marks it Stale when they stop.',
    describe: (phase) => ({
      ...describeSessionPhase(phase as SessionPhase | undefined),
      tone: SESSION_TONES[phase as SessionPhase] ?? 'unknown',
    }),
  },
  Benchmark: phaseless(
    'It makes its runs in turn, has its Scorers judge each, cleans up after them and compares its variants; Done says when every run finished.',
    'Nothing: read what it found. It can’t change: to compare again, make a new one.',
  ),
  Standard: phaseless(
    'A catalog entry. A new template ref opens an update pull request on each Ready Container that names it; the factory merges it once its checks pass.',
    'Nothing: its Containers’ update pull requests carry a new ref; open a Container to see its own.',
  ),
  Compute: phaseless('A catalog entry, rendered into a Container once, at its scaffold.', CATALOG_STILL),
  Deployment: phaseless('A catalog entry, rendered into a Container once, at its scaffold.', CATALOG_STILL),
  Bundle: phaseless(
    'The four catalog entries a team picked together. A Container names it instead of the four; the factory expands it into the Container’s status until the scaffold, and marks a Ready Container BundleCurrent=False when the Bundle changes afterwards.',
    'Nothing: a Ready Container keeps what the Bundle named when it was scaffolded, and a Bundle fix reaches a Container not yet scaffolded by itself. To follow a changed Bundle after the scaffold, create a new Container.',
  ),
  Domain: phaseless(
    'A catalog entry: what a system is about. Its system names it, and it is rendered into each of the system’s Containers once, at their scaffold, under docs/agents/domain/<name>/.',
    'Nothing: a scaffolded Container keeps the Domains it was scaffolded with, and a new template ref or a Domain named later reaches only new Containers; the Container reports the difference as DomainsApplied.',
  ),
  GitProvider: phaseless(
    'Where the factory creates each Container’s repository, with the credentials of the Secret it names.',
    'Nothing, unless a Container fails to create its repository: then check the Secret it names, in the cluster.',
  ),
  DeployTarget: phaseless(
    'A place Containers ship to. The factory checks the credential of the Secret it names, and ships each release of the Containers that name it, through the tool that owns the place.',
    'Nothing while it is Ready. Otherwise its Ready condition says what to fix: the Secret it names, in the cluster, or what the target refused.',
  ),
  TestEnvironment: phaseless(
    'Tools the agents’ runs and CI lease. A run of an issue labelled env/<name>, or of a Container whose Standard or Framework names it, takes a lease before its sandbox and returns it when it ends or is suspended; the provider ends a lease past its time.',
    'Nothing while it is Ready. Otherwise its Ready condition says what to fix: an image that isn’t pinned, the project’s fence for its pods, or a remote one’s credential, whose CredentialsValid condition says what is wrong with the Secret it names; past the day’s budget, raise limits.budgetUSDPerDay or wait for tomorrow.',
  ),
}

/** Whether the kind has phases to show on a stepper. */
export function hasPhases(kind: LifecycleKind): boolean {
  return LIFECYCLES[kind].path.length > 0
}

/** Where a Relationship is on its lifecycle: its Applied condition's reason, when it has one. */
export function relationshipPhase(relationship: Relationship): string | undefined {
  return relationship.status?.conditions?.find((c) => c.type === 'Applied')?.reason
}

/** Whether the factory applies this Relationship: only a Container to DataStore one adds a Connector. */
export function appliesConnector(relationship: Relationship): boolean {
  return relationship.spec.source.kind === 'Container' && relationship.spec.target.kind === 'DataStore'
}

/** Whether the shell has an object page for this kind. */
export function hasPage(kind: string): kind is LifecycleKind {
  return Object.hasOwn(LIFECYCLES, kind)
}

/** done: passed; current: here now; next: still ahead; off: a side exit it isn't on. */
export type StepState = 'done' | 'current' | 'next' | 'off'

export interface StepView {
  phase: string
  label: string
  explanation: string
  tone: Tone
  state: StepState
}

export interface LifecycleView {
  kind: LifecycleKind
  path: StepView[]
  exits: StepView[]
  /** The phase the object reported, as a step; undefined before it reports one. */
  current?: StepView
  /** What a person does now. */
  person: string
  moves: string
}

/**
 * Where an object of this kind is on its lifecycle. On a side exit no step of
 * the path is marked done: status says which exit, not where it left the path.
 */
export function lifecycleOf(kind: LifecycleKind, phase: string | undefined): LifecycleView {
  const def = LIFECYCLES[kind]
  const at = def.path.findIndex((s) => s.phase === phase)
  const exit = def.exits.find((s) => s.phase === phase)
  const view = (s: StepDef, state: StepState): StepView => ({ phase: s.phase, ...def.describe(s.phase), state })
  const path = def.path.map((s, i) =>
    view(s, at < 0 ? (exit ? 'off' : 'next') : i < at ? 'done' : i === at ? 'current' : 'next'),
  )
  const exits = def.exits.map((s) => view(s, s === exit ? 'current' : 'off'))
  const current = path.find((s) => s.state === 'current') ?? exits.find((s) => s.state === 'current')
  const step = def.path[at] ?? exit
  return {
    kind,
    path,
    exits,
    current,
    person: step?.person ?? def.still ?? `Nothing yet: the factory has not reported on this ${kind} yet.`,
    moves: def.moves,
  }
}

/** The conditions that decide a Container's scaffold, in the order the operator checks them. */
const SCAFFOLD_CONDITIONS = ['ReferencesResolved', 'ChoicesValid', 'RepositoryCreated', 'Scaffolded']

/** The condition a Failed Container failed on: the first scaffold condition that is False. */
export function failedCondition(container: Container): Condition | undefined {
  if (container.status?.phase !== 'Failed') return undefined
  for (const type of SCAFFOLD_CONDITIONS) {
    const c = container.status.conditions?.find((x) => x.type === type)
    if (c?.status === 'False') return c
  }
  return undefined
}

/** The command that makes the operator try a Failed Container's scaffold again. */
export function retryCommand(container: Container): string {
  const ns = container.metadata.namespace ?? 'default'
  return `kubectl -n ${ns} annotate containers.factory.thopus.io ${container.metadata.name} factory.thopus.io/retry=$(date +%s) --overwrite`
}

/** The exact next step for a person on a Container, when there is one. */
export interface NextStep {
  /** What to do, in a sentence. */
  text: string
  /** A command to run, with a copy button. */
  command?: string
  /** Where to do it: a pull request or the repository. */
  link?: { href: string; label: string }
  /** Where to do it in the UI: an object's page, in the same namespace. */
  page?: { kind: string; name: string; label: string }
}

/**
 * The StandardUpdated reasons of a Standard that waits to come into an adopted repository (#97)
 * and is fixed on the Standard, not in a pull request or the repository (#183): the Standard
 * doesn't exist, doesn't fit, or can't be fetched or rendered, and only a person changes it.
 */
export const STANDARD_FIX_REASONS = [
  'UnsupportedFramework',
  'NotFound',
  'UnpinnedRef',
  'TemplatePathNotFound',
  'Failed',
] as const

/** The StandardUpdated reasons of a Standard that waits to come into an adopted repository (#97). */
export const STANDARD_WAITS_REASONS = [
  'PullRequestOpen',
  'StandardFilesDiffer',
  'UpdateClosed',
  ...STANDARD_FIX_REASONS,
] as const

export type StandardWaitsReason = (typeof STANDARD_WAITS_REASONS)[number]

/** A Standard that waits to come into the repository its Container adopted. */
export interface StandardWaits {
  /** The Standard the Container names. */
  standard: string
  reason: StandardWaitsReason
  /** StandardUpdated, False: why it waits, in the operator's words. */
  condition: Condition
  /** The pull request that brings it, while that is open. */
  pullRequest?: { href: string; number?: number }
}

/**
 * The pull request that brings a Standard into an adopted repository, while it
 * is open: status.standardAdoption has one and didn't stop.
 */
export function standardAdoptionPullRequest(container: Container): { href: string; number?: number } | undefined {
  const adoption = container.status?.standardAdoption
  return adoption?.pullRequestURL && !adoption.stopped
    ? { href: adoption.pullRequestURL, number: adoption.pullRequest }
    : undefined
}

/**
 * "Its Standard waits to come in" (#172): the Container adopted its
 * repository, is Ready, names a Standard that status doesn't record (the
 * operator's awaitsStandard), and StandardUpdated is False with one of the
 * reasons that wait on a person: a pull request to merge or close, files to
 * bring to main, or a Standard that is missing, doesn't fit or doesn't render (#183). Until a person acts no agent works on
 * the repository. The Container's page, its next step and Needs you all read
 * this one rule. An ordinary update that a person closed says UpdateClosed
 * too, on a Container whose Standard is recorded: that one is not this.
 */
export function standardWaits(container: Container): StandardWaits | undefined {
  const status = container.status
  const standard = choicesOf(container).standard
  if (!container.spec.adopt || !standard || status?.phase !== 'Ready' || status.standard) return undefined
  const condition = findCondition(status.conditions, 'StandardUpdated')
  const reason = STANDARD_WAITS_REASONS.find((r) => r === condition?.reason)
  if (condition?.status !== 'False' || !reason) return undefined
  return { standard, reason, condition, pullRequest: standardAdoptionPullRequest(container) }
}

/**
 * What a person does next on this Container: on Failed, fix the cause and
 * retry; while its Standard waits to come into the repository it adopted
 * (standardWaits), what that takes, with no retry line: the operator reads
 * main again when it moves; on a Standard update that waits (failed checks,
 * refused), its pull request; after one that left files out, those files.
 * Undefined when nothing waits on a person.
 */
export function containerNextStep(container: Container): NextStep | undefined {
  const status = container.status
  if (status?.phase === 'Failed') {
    const why = failedCondition(container)
    const repo = status.repositoryURL ? { href: status.repositoryURL, label: 'Open the repository' } : undefined
    const command = retryCommand(container)
    switch (why?.reason) {
      case 'ForeignCommits':
        return {
          text: 'The repository has commits the factory didn’t make. Empty it, then retry the scaffold.',
          command,
          link: repo,
        }
      case 'LayerConflict':
        return {
          text: 'Two templates write the same file. Change the templates or the catalog entries so each file has one, then retry.',
          command,
        }
      case 'NothingToAdopt':
        return {
          text: 'The repository to adopt is empty. Push its history first, then retry.',
          command,
          link: repo,
        }
      case 'IdentityMismatch':
        return {
          text: 'Make main’s .thopus.yaml name this project and container, then retry.',
          command,
          link: repo,
        }
      case 'UnpinnedRef':
        return { text: 'Pin the template’s ref to a tag or commit, never a branch, then retry.', command }
      case 'TemplatePathNotFound':
        return {
          text: 'Point the template’s path at a directory its repository has at the pinned ref, or pin a ref that has it, then retry.',
          command,
        }
      case 'UnsupportedCI':
        return {
          text: 'A template has CI files, but none for the Git host’s CI system. Pick a template that supports it, or one without CI files, then retry.',
          command,
        }
      case 'UnsupportedType':
      case 'UnsupportedFramework':
        return {
          text: 'Pick catalog entries that support this Container’s type; the change retries by itself.',
          command,
        }
      case 'NotWired':
        return {
          text: 'A Connector it reaches is wired only by the Frameworks the condition names. Pick one of them; the change retries by itself.',
          command,
        }
      case 'DeploysItself':
        return {
          text: 'Its Framework is its own deployment: remove the Compute, and any Deployment but gitea-release; the change retries by itself.',
          command,
        }
      default:
        return { text: 'Fix what the failed condition names, then retry the scaffold.', command, link: repo }
    }
  }
  const waits = standardWaits(container)
  if (waits) {
    const repo = status?.repositoryURL ? { href: status.repositoryURL, label: 'Open the repository' } : undefined
    switch (waits.reason) {
      case 'PullRequestOpen':
        return {
          text: `Its Standard ${waits.standard} arrives as a pull request. Read it like any change, push to it what the repository must keep, and merge it, or close it to stay without the Standard’s files. The factory never merges it, and no agent works on the repository until it is merged.`,
          link: waits.pullRequest
            ? {
                href: waits.pullRequest.href,
                label: `Open pull request${waits.pullRequest.number ? ` #${waits.pullRequest.number}` : ''}`,
              }
            : undefined,
        }
      case 'StandardFilesDiffer':
        return {
          text: `The pull request with ${waits.standard}’s files merged, but main holds files the Standard protects with other content. Bring the files the condition names to what the Standard renders; the factory finds them when main moves. No agent works on the repository until then.`,
          link: repo,
        }
      case 'UpdateClosed':
        return {
          text: `The pull request was closed without ${waits.standard}’s files, so no agent works on the repository. Bring the files the condition names to main, or name no Standard. A new pull request comes when the Standard’s ref or the Container’s checks change.`,
          link: repo,
        }
      case 'UnsupportedFramework': {
        const page = { kind: 'Standard', name: waits.standard, label: `Open Standard ${waits.standard}` }
        // A Container that names a Bundle can name neither a frameworkRef nor another Standard
        // beside it, and its bundleRef can't change (the API refuses each): it gets here only
        // when the Standard's list changed under it, and that list is where it is fixed.
        if (choicesOf(container).bundle) {
          return {
            text: `${waits.standard} no longer lists the Framework this Container’s Bundle named, and a Container that names a Bundle can name no other Framework or Standard. Fix it in the Standard’s supportedFrameworks. No pull request opens and no agent works on the repository until then.`,
            page,
          }
        }
        return {
          text: `${waits.standard} fits only the Frameworks it lists. Name one of them as the Container’s frameworkRef (nothing is scaffolded from it), or name another Standard. No pull request opens and no agent works on the repository until then.`,
          page,
        }
      }
      // #183: a Standard a person fixes. The operator reads it again when it changes.
      case 'NotFound':
        // A Container that names a Bundle can name no other Standard (its bundleRef can't change),
        // so only creating this one fixes it. The Standard's own page does not exist to link.
        if (choicesOf(container).bundle) {
          return {
            text: `The Standard ${waits.standard}, which this Container’s Bundle names, does not exist, and a Container that names a Bundle can name no other Standard. Create it. No pull request opens and no agent works on the repository until then.`,
          }
        }
        return {
          text: `The Container names the Standard ${waits.standard}, which does not exist. Create it, or name another Standard. No pull request opens and no agent works on the repository until then.`,
        }
      case 'UnpinnedRef':
        return {
          text: `${waits.standard}’s template’s ref is a branch, or a tag or commit its repository does not have. Pin its ref to a tag or commit the repository has, on the Standard. No pull request opens and no agent works on the repository until then.`,
          page: { kind: 'Standard', name: waits.standard, label: `Open Standard ${waits.standard}` },
        }
      case 'TemplatePathNotFound':
        return {
          text: `${waits.standard}’s template path is not a directory its repository has at the pinned ref. Point the path at one that exists, or pin a ref that has it, on the Standard. No pull request opens and no agent works on the repository until then.`,
          page: { kind: 'Standard', name: waits.standard, label: `Open Standard ${waits.standard}` },
        }
      case 'Failed':
        return {
          text: `${waits.standard}’s files could not be rendered: the condition says why. Fix its templates and pin the Standard’s ref to the fixed one. No pull request opens and no agent works on the repository until then.`,
          page: { kind: 'Standard', name: waits.standard, label: `Open Standard ${waits.standard}` },
        }
    }
  }
  const standard = status?.standard
  const update = standard?.update
  const updated = status?.conditions?.find((c) => c.type === 'StandardUpdated')
  const pr = update?.pullRequestURL
    ? { href: update.pullRequestURL, label: `Open pull request${update.pullRequest ? ` #${update.pullRequest}` : ''}` }
    : undefined
  if (update?.take && updated?.status === 'False' && updated.reason === 'ChecksFailed') {
    return {
      text: `Taking ${standard!.name} ${update.ref}’s version waits: its checks failed. Fix them in its pull request, or close it to leave the files behind.`,
      link: pr,
    }
  }
  if (update && updated?.status === 'False' && updated.reason === 'ChecksFailed') {
    return {
      text: `The Standard update to ${update.ref} waits: its checks failed. Fix them in its pull request, or close it to drop the update.`,
      link: pr,
    }
  }
  if (update?.take && updated?.status === 'False' && updated.reason === 'UpdateRefused') {
    return {
      text: `The factory stopped taking ${standard!.name} ${update.ref}’s version; the condition says why. Look at its pull request; the files stay behind until the Standard’s ref changes again.`,
      link: pr,
    }
  }
  if (update && updated?.status === 'False' && updated.reason === 'UpdateRefused') {
    return {
      text: `The factory stopped the Standard update to ${update.ref}; the condition says why. Look at its pull request; the update waits until the Standard’s ref changes again.`,
      link: pr,
    }
  }
  const behind = standard?.behind ?? []
  if (standard && behind.length && !update) {
    const n = behind.length
    const files = behind.map((b) => `${b.path} (at ${b.ref})`).join(', ')
    const url = behind.findLast((b) => b.pullRequestURL)?.pullRequestURL
    return {
      text: `${standard.name}’s updates left ${n === 1 ? 'a file' : `${n} files`} out that the repository changed in the same lines: ${files}. Take ${standard.name} ${standard.ref}’s version with the command below, or keep the repository’s with factory.thopus.io/standard-keep=${standard.ref} instead.`,
      command: standardTakeCommand(container),
      link: url ? { href: url, label: 'Open the update pull request' } : undefined,
    }
  }
  return undefined
}

/** The command that takes the Standard's version of the files its updates left out (design.md, *A Standard's fixes reach its Containers*). */
export function standardTakeCommand(container: Container): string {
  const ns = container.metadata.namespace ?? 'default'
  return `kubectl -n ${ns} annotate container ${container.metadata.name} factory.thopus.io/standard-take=${container.status?.standard?.ref ?? ''}`
}

/** The command that keeps the repository's version of the files the Standard's updates left out. */
export function standardKeepCommand(container: Container): string {
  const ns = container.metadata.namespace ?? 'default'
  return `kubectl -n ${ns} annotate container ${container.metadata.name} factory.thopus.io/standard-keep=${container.status?.standard?.ref ?? ''}`
}

/**
 * The Standard update in flight or stopped, in a heading and a sentence: a
 * take of the Standard's version of the files left out reads as a take, any
 * other as an update to its ref.
 */
export function describeStandardUpdate(container: Container): { title: string; text: string } | undefined {
  const standard = container.status?.standard
  const update = standard?.update
  if (!standard || !update) return undefined
  if (update.take) {
    const paths = update.paths?.length ? ` of ${update.paths.join(', ')}` : ''
    return {
      title: `Taking ${standard.name} ${update.ref}’s version`,
      text: update.stopped
        ? `Stopped (${update.stopped}); the files stay behind until the Standard’s ref changes again.`
        : update.pullRequestURL
          ? `Its pull request takes ${standard.name} ${update.ref}’s version${paths}; the factory merges it once CI passes.`
          : `The factory is preparing the pull request that takes ${standard.name} ${update.ref}’s version${paths}.`,
    }
  }
  return {
    title: `Standard update to ${update.ref}`,
    text: update.stopped
      ? `Stopped (${update.stopped}); it waits until the Standard’s ref changes again.`
      : update.pullRequestURL
        ? 'The factory merges its pull request once its checks pass.'
        : 'The factory is preparing its pull request.',
  }
}

/**
 * The pull request that brings a Standard into an adopted repository
 * (status.standardAdoption), open or stopped, in a heading and a sentence. It
 * names the Standard the pull request is for: the Container may name another
 * since, and the operator closes this one once that Standard fits.
 */
export function describeStandardAdoption(container: Container): { title: string; text: string } | undefined {
  const adoption = container.status?.standardAdoption
  if (!adoption) return undefined
  const name = adoption.name || choicesOf(container).standard || 'its Standard'
  const title = `Bringing in ${name} at ${adoption.ref}`
  switch (adoption.stopped || undefined) {
    case undefined:
      return {
        title,
        text: 'Its pull request writes the Standard’s files that main lacks or holds with other content. A person merges it, or closes it to leave the repository without them; the factory never merges it, and no agent works on the repository until it is merged.',
      }
    case 'UpdateClosed':
      return {
        title,
        text: 'Its pull request was closed without merging, so no agent works on the repository. Files brought to main by hand are found; a new pull request comes when the Standard’s ref or the Container’s checks change.',
      }
    case 'StandardFilesDiffer':
      return {
        title,
        text: 'Its pull request merged, but main holds a file the Standard protects with other content, so no agent works on the repository. The factory compares again when main moves; a new pull request comes when the Standard’s ref or the Container’s checks change.',
      }
    default:
      return { title, text: `Stopped (${adoption.stopped}).` }
  }
}

/** The command that re-runs a Crew's failed release runs (design.md, *Crews and releases*, "The release run"). */
export function rerunReleaseCommand(crew: Crew): string {
  const ns = crew.metadata.namespace ?? 'default'
  return `kubectl -n ${ns} annotate crews.factory.thopus.io ${crew.metadata.name} factory.thopus.io/rerun-release=$(date +%s) --overwrite`
}

/** The command that resumes a paused Crew. */
export function resumeCrewCommand(crew: Crew): string {
  const ns = crew.metadata.namespace ?? 'default'
  return `kubectl -n ${ns} patch crews.factory.thopus.io ${crew.metadata.name} --type merge -p '{"spec":{"paused":false}}'`
}

/**
 * What a person does next on this Crew: re-run its last release's failed runs;
 * fix what keeps its release from publishing; settle a target changed under
 * its Brief; resume it, through its Brief
 * when the Brief is what paused it; or fix what keeps it Waiting. Undefined
 * when nothing waits on a person.
 */
export function crewNextStep(crew: Crew, briefs: Brief[]): NextStep | undefined {
  const status = crew.status
  const release = status?.lastRelease
  if (release?.run === 'Failed') {
    return {
      text: `Release ${release.tag}’s CI runs failed. Fix what failed, then re-run them; the Crew watches the new attempts.`,
      command: rerunReleaseCommand(crew),
      link: release.runURL ? { href: release.runURL, label: 'Open the failed run' } : undefined,
    }
  }
  if (release?.publish?.state === 'Failed') {
    const to = crew.spec.publishReleases?.github
    return {
      text: `Publishing ${release.tag}${to ? ` to ${to.repository}` : ''} failed${release.publish.message ? `: ${release.publish.message}` : ''}. Fix what it names${to ? `, such as the token in Secret ${to.tokenSecretRef.name}` : ''}; the Crew tries again each time it reads the issues.`,
    }
  }
  const target = briefTarget(crew)
  if (target?.held) {
    const own = crew.spec.publishReleases?.github.repository
    return {
      text: `Its release target differs from Brief ${target.brief}’s: the Crew says ${own ?? 'publish nowhere'}, the Brief ${target.target?.github.repository ?? 'another'}. Nothing is published until they agree: pick one under Releases below, or change the Brief’s spec.releases.`,
      page: { kind: 'Brief', name: target.brief, label: `Open Brief ${target.brief}` },
    }
  }
  if (release?.goModule?.state === 'Invalid') {
    return {
      text: `Go can’t take the module at ${release.tag}${release.goModule.message ? `: ${release.goModule.message}` : ''}. Fix go.mod’s module path; the next release publishes it.`,
    }
  }
  if (release?.goModule?.state === 'NotFetchable') {
    const { path, version, message } = release.goModule
    return {
      text: `Go can’t fetch ${path ? `${path}@${version ?? release.tag}` : `the module at ${release.tag}`}${message ? `: ${message}` : ''}. Put the version where Go reads its path; the Crew asks the Go proxy again every few minutes.`,
    }
  }
  if (status?.phase === 'Paused') {
    const ns = crew.metadata.namespace ?? ''
    const brief = briefs.find(
      (b) =>
        (b.metadata.namespace ?? '') === ns &&
        b.spec.paused &&
        b.status?.created?.some((c) => c.kind === 'Crew' && c.name === crew.metadata.name),
    )
    if (brief) {
      return {
        text: `Its Brief ${brief.metadata.name} is paused, and with it every Crew the Brief made. Resume the Brief to resume them.`,
        page: { kind: 'Brief', name: brief.metadata.name, label: `Open Brief ${brief.metadata.name}` },
      }
    }
    return { text: 'Resume it when it should pick up issues again:', command: resumeCrewCommand(crew) }
  }
  const ready = findCondition(status?.conditions, 'Ready')
  if (status?.phase === 'Waiting' && ready?.status === 'False') {
    const container = crew.spec.containerRef.name
    return {
      text: `It can’t pick up issues${ready.message ? `: ${ready.message}` : ''}.`,
      page:
        ready.reason === 'ContainerNotReady'
          ? { kind: 'Container', name: container, label: `Open Container ${container}` }
          : undefined,
    }
  }
  return undefined
}

/**
 * What a person does next on this Task: a Blocked one waits on the Standard
 * change it filed; a spec, or a change its Crew's approval rules hold, waits
 * for a person to approve its pull request; a Failed one handed its issue back. Undefined while the
 * loop needs nobody.
 */
export function taskNextStep(task: Task): NextStep | undefined {
  const status = task.status
  const change = status?.standardChange
  if (status?.phase === 'Blocked' && change) {
    return {
      text: `It waits for the Standard change it filed, #${change.issue}, for ${change.paths.join(', ')}. Review and merge it; the Task goes on when it merges.`,
      link: change.issueURL ? { href: change.issueURL, label: `Open the Standard change #${change.issue}` } : undefined,
    }
  }
  if (status?.phase === 'AwaitingApproval' && task.spec.kind !== 'Spec') {
    // A change its Crew's approval rules hold for a person (#62).
    const pr = status.pullRequest
    const why = status.approval?.reason ? ` (${status.approval.reason})` : ''
    return {
      text: `Its change passed CI and the factory’s review and waits for you${pr ? ` in pull request #${pr}` : ''}, as the Crew’s approval rules ask${why}: approve the pull request on the Git host and the operator merges it; request changes there for another round, or close it to drop the change.`,
      link: status.pullRequestURL
        ? { href: status.pullRequestURL, label: `Open the pull request${pr ? ` #${pr}` : ''}` }
        : undefined,
    }
  }
  if (status?.phase === 'AwaitingApproval') {
    const pr = status.pullRequest
    return {
      text: `Its spec waits for you${pr ? ` in pull request #${pr}` : ''}: read it and approve the pull request on the Git host. The operator then merges it and the issue goes on to be built; close the pull request to decline the spec.`,
      link: status.pullRequestURL
        ? { href: status.pullRequestURL, label: `Open the spec${pr ? ` #${pr}` : ''}` }
        : undefined,
    }
  }
  if (status?.phase === 'Failed' && task.spec.issue) {
    return {
      text: `Its issue #${task.spec.issue} went back to you, labelled status/needs-human with why. Answer it there, then label it status/ready to try again, or close it.`,
      link: status.issueURL ? { href: status.issueURL, label: `Open issue #${task.spec.issue}` } : undefined,
    }
  }
  const turn = isFinal(status?.phase) ? undefined : outsideTurn(task)
  if (turn) {
    // An outside turn (#312): no sandbox; the agent works on its own machine and the issue carries the run.
    const issue = task.spec.issue ? `issue #${task.spec.issue}` : 'its issue'
    const text = {
      WaitingForAgent: `Its turn is offered on ${issue} to an agent outside the cluster, and nothing runs until the agent claims it. Unclaimed for one lease, the Task asks for you.`,
      RunningOutside: `Nothing: an agent outside the cluster claimed its turn on ${issue}, writes the change on its own machine and pushes it to the branch.`,
      DoneNotHead: `The agent outside the cluster said done on ${issue} for a commit that is not the branch’s head; the Task waits for it to push that commit or say done again.`,
    }[turn.reason]
    return {
      text: text ?? turn.words,
      link:
        status?.issueURL && task.spec.issue
          ? { href: status.issueURL, label: `Open issue #${task.spec.issue}` }
          : undefined,
    }
  }
  return undefined
}
