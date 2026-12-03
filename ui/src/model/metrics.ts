// The Work area's "How well it works" (docs/plans/done/measure-and-improve.md, step
// 3): over a period, how much merged, how much merged with no person's code,
// how long each stage of a merged Task took and what a merged Task cost by its
// size, for every Task and per Agent configuration. Plain functions over Tasks,
// tested without React; the numbers come from what each Task records (each
// run's Agent, harness and model; personCommits; pullRequestSize).

import type { Task, TaskAgentRun } from '../k8s/types'
import { mergedChange, median, time } from './factory'
import { compareText } from './order'

/** The periods the panel offers, in days. */
export const PERIODS = [7, 30] as const
export type Period = (typeof PERIODS)[number]

/** The sizes of a change, by its changed lines, as internal/model's ChangeSize splits them. */
export type Size = 'S' | 'M' | 'L' | 'XL'
export const SIZES: { key: Size; label: string }[] = [
  { key: 'S', label: 'S (under 100 lines)' },
  { key: 'M', label: 'M (100 to 499)' },
  { key: 'L', label: 'L (500 to 999)' },
  { key: 'XL', label: 'XL (1000 or more)' },
]

/** The size of a change of additions and deletions: S under 100 changed lines, M under 500, L under 1000, XL beyond. */
export function changeSize(additions = 0, deletions = 0): Size {
  const lines = additions + deletions
  if (lines < 100) return 'S'
  if (lines < 500) return 'M'
  if (lines < 1000) return 'L'
  return 'XL'
}

/** What a merged Task's implementer ran on: its harness and model, from its last implement run that recorded them. */
export interface RunConfig {
  harness: string
  /** Empty for the harness's default model. */
  model: string
}

/** The configuration key of the Tasks whose runs recorded none. */
export const NOT_RECORDED = 'not recorded'

export function configKey(config: RunConfig | undefined): string {
  return config ? `${config.harness} · ${config.model || 'default model'}` : NOT_RECORDED
}

/** The implementer's configuration a Task ran on: its newest implement run's that recorded one. */
export function implementerConfig(task: Task): RunConfig | undefined {
  const runs: TaskAgentRun[] = task.status?.runs ?? []
  for (let i = runs.length - 1; i >= 0; i--) {
    const run = runs[i]
    if (run.role === 'implement' && run.harness) return { harness: run.harness, model: run.model ?? '' }
  }
  return undefined
}

/** One row of the panel: the merged Tasks of a configuration, or of all of them. */
export interface MetricsRow {
  /** configKey, or "all". */
  key: string
  merged: number
  /** Merged with no person's commit, of those whose commits were read; undefined when none were. */
  autonomy?: number
  /** How many merged Tasks had their commits read: autonomy's whole. */
  commitsRead: number
  /** Merged in round 1, of merged. */
  firstRound?: number
  /**
   * Merged on a person's approval, of merged: a spec at its review point, or a
   * change the Crew's approval rules held (#92). What a Crew that starts small
   * could hand over next.
   */
  personApproved?: number
  /** Medians from the first Implementing step: to the pull request (Checking), to the first review, to the merge. */
  toPullMs?: number
  toReviewMs?: number
  toMergeMs?: number
  /** The median cost of a merged Task, in thousandths of a US dollar, over those that reported one. */
  costMilliUSD?: number
}

/** The median cost of the merged Tasks of one size, and how many there were. */
export interface SizeCost {
  size: Size
  tasks: number
  /** How many of them reported a cost: the median's whole. */
  reported: number
  costMilliUSD?: number
}

/**
 * What a merged Task cost over a period, over all and by size (#290), with how
 * many Tasks merged and how many of them reported a cost. A period with no
 * reported cost has no median, which is not zero.
 */
export interface PeriodCost {
  merged: number
  reported: number
  costMilliUSD?: number
  bySize: SizeCost[]
}

export interface Metrics {
  period: Period
  all: MetricsRow
  /** One row per configuration, most merged first, then by name (compareText); "not recorded" last. */
  byConfig: MetricsRow[]
  bySize: SizeCost[]
  /** Merged Tasks whose size wasn't read: left out of bySize. */
  withoutSize: number
  /** What a merged Task cost in the period and in the period of the same length before it (#290). */
  cost: PeriodCost
  before: PeriodCost
}

const DAY = 24 * 60 * 60 * 1000

export { mergedChange }

/** A Task that merged a change inside the period ending now. */
function mergedIn(task: Task, from: number, now: number): boolean {
  const done = time(task.status?.completedAt)
  return mergedChange(task) && done !== undefined && done >= from && done <= now
}

/** When a Task's timeline first reached phase, at or after from; undefined when it never did. */
function firstAt(task: Task, phase: string, from: number): number | undefined {
  for (const step of task.status?.history ?? []) {
    const at = time(step.at)
    if (step.phase === phase && at !== undefined && at >= from) return at
  }
  return undefined
}

/** Whether a person approved the Task's merged pull request: its spec, or its change the Crew's approval rules held. */
export function approvedByPerson(task: Task): boolean {
  return Boolean(task.status?.approval?.approvedBy || task.status?.spec?.approvedBy)
}

function row(key: string, tasks: Task[]): MetricsRow {
  const read = tasks.filter((t) => t.status?.personCommits !== undefined)
  const toPull: number[] = []
  const toReview: number[] = []
  const toMerge: number[] = []
  for (const t of tasks) {
    const start = firstAt(t, 'Implementing', -Infinity)
    if (start === undefined) continue
    const pull = firstAt(t, 'Checking', start)
    const review = firstAt(t, 'Reviewing', start)
    const merged = time(t.status?.completedAt)
    if (pull !== undefined) toPull.push(pull - start)
    if (review !== undefined) toReview.push(review - start)
    if (merged !== undefined) toMerge.push(merged - start)
  }
  const costs = tasks.map((t) => t.status?.costMilliUSD).filter((c): c is number => c !== undefined && c > 0)
  return {
    key,
    merged: tasks.length,
    commitsRead: read.length,
    autonomy: read.length ? read.filter((t) => t.status?.personCommits === 0).length / read.length : undefined,
    firstRound: tasks.length ? tasks.filter((t) => (t.status?.round ?? 1) <= 1).length / tasks.length : undefined,
    personApproved: tasks.length ? tasks.filter(approvedByPerson).length / tasks.length : undefined,
    toPullMs: median(toPull),
    toReviewMs: median(toReview),
    toMergeMs: median(toMerge),
    costMilliUSD: median(costs),
  }
}

/** The metrics of the Tasks that merged in the period days long ending now. */
export function factoryMetrics(tasks: Task[], now: number, period: Period): Metrics {
  const merged = tasks.filter((t) => mergedIn(t, now - period * DAY, now))
  const groups = new Map<string, Task[]>()
  for (const t of merged) {
    const key = configKey(implementerConfig(t))
    groups.set(key, [...(groups.get(key) ?? []), t])
  }
  const byConfig = [...groups.entries()]
    .map(([key, ts]) => row(key, ts))
    .sort(
      (a, b) =>
        Number(a.key === NOT_RECORDED) - Number(b.key === NOT_RECORDED) ||
        b.merged - a.merged ||
        compareText(a.key, b.key),
    )
  const cost = periodCost(merged)
  const before = periodCost(tasks.filter((t) => mergedIn(t, now - 2 * period * DAY, now - period * DAY)))
  const withoutSize = merged.filter((t) => !t.status?.pullRequestSize).length
  return { period, all: row('all', merged), byConfig, bySize: cost.bySize, withoutSize, cost, before }
}

/** The reported costs of tasks: a cost of 0 is none reported. */
function costs(tasks: Task[]): number[] {
  return tasks.map((t) => t.status?.costMilliUSD).filter((c): c is number => c !== undefined && c > 0)
}

/** What the merged Tasks cost, over all and by the size of their change. */
function periodCost(merged: Task[]): PeriodCost {
  const sized = merged.filter((t) => t.status?.pullRequestSize)
  const bySize = SIZES.map(({ key }) => {
    const ts = sized.filter(
      (t) => changeSize(t.status?.pullRequestSize?.additions, t.status?.pullRequestSize?.deletions) === key,
    )
    const c = costs(ts)
    return { size: key, tasks: ts.length, reported: c.length, costMilliUSD: median(c) }
  })
  const all = costs(merged)
  return { merged: merged.length, reported: all.length, costMilliUSD: median(all), bySize }
}
