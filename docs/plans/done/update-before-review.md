# Update the branch with main before a review round (#303)

Issue [#303](https://github.com/JairJosafath/thopus/issues/303), its third
point only: before the operator starts a review round, it updates the pull
request's branch with main; when that conflicts, the implementer gets the
conflict, and the conflict costs no round. The other two points (a
Container's own test sets and a root-only CI job) belong to the
aws-standard template and come in a lane of their own.

## Goal

A review round starts only on a branch that has main. Main moving between
rounds is no defect of the change, so neither the update nor a conflict it
brings spends one of the Task's `maxRounds`, and no reviewer is asked to
judge a conflict.

## Decisions

1. **Where.** The decision is `internal/model`'s, in `checksPassedStep`:
   checks passed, the change not yet approved, its pull request behind main
   (`TaskFacts.Behind`) → `ActionUpdateBranch` with `TaskStep.BeforeReview`.
   The engine already merged main into an approved change's branch through
   the Git host (`engine.UpdateBranch`) and sent a conflict back to its
   implementer in the same round (`ActionResolveConflicts`); the review's
   update reuses both, so both runtimes, the operator and the lead runtime,
   get it from the one engine. No new action, phase or status field.
2. **After the update the change is reviewed, not merged.** A new transition,
   `UpdatedForReview`, is `UpdatedBranch` without `MergeWhenChecksPass`: the
   new head's checks run, and once they pass the review starts. If main moved
   again meanwhile, it takes main in again.
3. **A conflict has its own words.** `ReviewConflictStep` and
   `ReviewConflictFeedback` tell the implementer that the change passed its
   checks (not that it was approved), that main moved, and that resolving it
   costs no round. The round restarts in place (`restartRound`, as for an
   approved change's conflict), so the Progressing reason is the same
   `ResolvingConflicts`.
4. **The pull request is read whenever checks passed.** `engine.PullWanted`
   read it only for an approved change or one that merges on its checks; it
   now reads it for every Task in `Checking` whose checks passed, the only
   time `Behind` matters there. Its `mergeWhenChecksPass` parameter, then
   unused, went from `PullWanted` and `ReadPull`.
5. **What is left out.** A change its Crew's approval rules ask no review of
   is updated before its merge, as before. A Benchmark's Task stays on its
   pinned base: the operator never read its pull request, and the engine
   now skips the read for it too, so the lead runtime agrees. The host's
   stale "mergeable" flag decides nothing: a branch that has main's head is
   reviewed while the host still tests it.

## Steps

1. Model: the step, the transition, the conflict's words; table tests
   (`TestNextTaskStepBehindMain`, `TestNextTaskStepConflicts`,
   `TestTaskProgressTransitions`), each new case naming #303.
2. Engine: `updateBranch` saves `UpdatedForReview` and sends
   `ReviewConflictStep` for a `BeforeReview` step; `PullWanted` as above;
   `TestTaskTickTakesMainInBeforeTheReview303` and
   `TestTaskTickSendsAConflictBeforeTheReviewToTheImplementer303`.
3. Operator: the log line of an update says `beforeReview`; two envtest specs
   in `crew_controller_test.go` (`#303: merges main into a branch behind it
   before the review starts`, `#303: sends a conflict with main found before
   the review to the implementer`).
4. Docs: [design.md](../../design.md), *Agents and Tasks*, "A review round
   starts on a branch that has main"; [architecture.md](../../architecture.md)
   lists the transition.

## Done when

`make check` passes with the new table, engine and envtest cases, which fail
on main: there a branch behind main went straight to `StartReview`.
