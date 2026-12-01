---
name: plan-issues
description: Use when the owner, in their own session, asks to finish several open GitHub issues or plan steps of this repository at once (a plan's steps in docs/plans/, follow-up chores), to "orchestrate agents", "work them in parallel" or "take these issues and merge them", with the session's own context kept small. Not for a Crew's agents, which never merge.
---

# Finishing plan issues with parallel builder sessions

One session orchestrates; each issue is built by a cloud builder session of
its own, with its own branch and container, so `make check` runs don't
compete. The orchestrator reads only issue states, PR check names and short
messages, never diffs or transcripts, so its context stays small across
hours of work.

This is the owner's tool. AGENTS.md says agents never merge, so merging
needs the owner's word in this session: "you merge", "I won't merge",
"go fully auto" or the like. With it, builders and the orchestrator merge
green PRs. Without it, builders stop at a green PR and the orchestrator
lists those PRs for the owner. The same goes for the factory-self
Standard's protectedPaths: builders change them only if the owner said so;
otherwise a builder that needs one says so in its PR and stops.

The owner's instructions win over this skill: if they say "no summaries",
skip the reports below except a one-line answer when asked.

## 1. Map the work, once

1. Read the active plans' status lines (`docs/plans/*.md`, the `**Status**`
   line and the Steps table) and the open issues they name
   (`gh api repos/JairJosafath/theos/issues/N --jq '"\(.number) \(.state)"'`).
   Code on main can be ahead of an issue: an issue whose steps all merged
   is closed with a comment, not built again.
2. Write each open step's dependencies from the plan's "Needs" column
   (for issues outside a plan, from what each issue names) and sort the
   steps into waves: a wave holds steps whose needs are all closed. When
   two steps extend the same new code (one adapter, one CRD field), add
   the earlier one to the later one's needs, so they run in sequence. Ties
   go in the plan's order. Issues that aren't plan steps and need a design
   first get a plan in `docs/plans/` from their first builder, as
   AGENTS.md asks.
3. Put manual checks aside: anything that needs a real host, account,
   cluster or person is a sub-issue of #361, not a builder's task.
4. Show the owner the manual list and the waves once, with the choices you
   made (merging, protected paths, extra chores). After that, report only
   when asked: the PRs and the plans' "as built" sections are the record.

## 2. Keep state outside the context

Write a short state file in the scratchpad: waves with each issue's needs,
each issue's session id, the pending check-in's `trigger_id`, and what
merged when. Every check-in starts by reading it, so a check-in works the
same after the context was summarised.

## 3. Start a builder per issue

`create_session` with `source_url` the repository, a title naming the
issue, a tag per wave (`theos-plan-wave1`), and the brief in
[brief.md](brief.md) filled in for the issue. Leave environment, model and
permission mode unset: the builder inherits this session's. Small chores
that touch the same files share one session. Start a whole wave in one
message.

## 4. Check in on a timer, not by polling

Schedule each check-in with `send_later` (30 to 75 minutes; sooner when a
wave is nearly green). Builders also message the orchestrator when their PR
is green. Each check-in:

1. Read the state file.
2. For each open PR, read `head.sha` and `mergeable_state` from
   `gh api .../pulls/N`, then list only the checks that are not
   `success`/`neutral`/`skipped` from
   `gh api ".../commits/SHA/check-runs?per_page=100"`. When none are left
   and `mergeable_state` is `clean`, squash-merge it
   (`gh api -X PUT repos/JairJosafath/theos/pulls/N/merge -f merge_method=squash`).
   A docs-only PR runs fewer checks; that is still green. `behind` or
   `dirty`: tell the builder to merge main. `blocked` or `unstable` with
   checks still running: wait. If your own merge is refused, tell the owner
   in one line which PR and why.
3. If the issue is still open after the merge (no `Closes #N` in the
   description), close it with a comment that links the PR, ending with the
   Claude Code footer. Builders often can't comment.
4. Start the next wave's issues whose needs are now closed.
5. A session that is idle with no PR: `send_message` it one line saying
   what to do next. A session that asks a question: answer it.
6. Record what changed in the state file and schedule the next check-in
   unless every issue is closed. Keep one pending check-in: when a
   builder's message makes you act early, `delete_trigger` the pending one
   (its id is in the state file) before you schedule the next.

## Quick reference

| Need | Call | Keep it small by |
| --- | --- | --- |
| Issue states | `gh api .../issues/N --jq '.state'` | one word per issue |
| PR health | `gh api .../commits/SHA/check-runs` | only non-green names |
| Builder status | `list_sessions children=true limit=5`, `get_session` | the `post_turn_summary` fields |
| Builder transcript | avoid `list_events` | it returns whole result logs; if needed, `kinds=["result"]` and a small `limit` |
| Wake later | `send_later` | one pending check-in at a time |

## Common mistakes

- **Expecting builders to merge.** A cloud builder's permissions often
  refuse the merge call and its issue comments; some builders get
  through. The brief has it try once and otherwise message `@parent` when
  green; the orchestrator merges and closes.
- **Starting a dependent step from unmerged code.** Builders work from
  main. Start a step when its needs are closed, and name the merged PRs in
  its brief so it reads their "as built" notes.
- **A builder waiting on `make check` targets the proxy blocks.**
  `validate-yaml` and `test-hack` download from GitHub and get a 403 in a
  cloud session; the brief says to name them and let CI run them.
- **A guide written before the steps it documents land.** Brief the docs
  step to cover what has merged and to ask the remaining steps' sessions to
  add their part; pass that ask on yourself if it can't comment.
- **The owner pauses a builder.** A peer message cannot resume it. Stop
  the check-ins for it and tell the owner what is unpushed and how to resume.

## Wrapping up

When the owner says to wrap up: start no new builders. A builder already
running finishes its issue: message it to commit, push and open its PR,
whatever state it is in. Keep checking in until each of those PRs is
merged (or green, without merge permission), then stop scheduling and
`delete_trigger` any pending check-in. Archive the finished builders with
`archive_session` once `get_session` shows no unpushed work
(`external_metadata.unpushed_work: false`). Then tell the owner what is
closed, what was not started, and which manual checks under #361 remain.
