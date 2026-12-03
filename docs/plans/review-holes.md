# Last-round holes (#302)

## Goal

The review loop's only exit after `maxRounds` was `status/needs-human`. A
pull request whose last-round findings were all real but new, holes the
change doesn't open or widen in an area it improves, was parked with the
owner although it left `main` strictly better. After the last round the
operator now merges such a change and files its holes as `status/ready`
issues; a defect the change adds or makes worse still goes to a person.

## Decisions

- **The reviewer sorts, the operator decides.** The verdict JSON gains
  `introduced` (one sentence per defect the change adds or makes worse) and
  `holes` (each drafted as a follow-up: title, body, one to three criteria).
  Only a request for changes carries them. Explicit lists, rather than a
  flag, so a request that names neither kind fails as before.
- **When in doubt, `introduced`.** The prompt and the Standards' reviewer
  guides say so: wrongly calling a defect a hole ships it, wrongly calling a
  hole a defect only asks a person.
- **Holes block before the last round.** The next round may close them, and
  its feedback lists them. Only the last round turns them into issues.
- **A hole must be fileable.** At most three (`model.MaxHoles`), each with a
  title and criteria, since a `status/ready` issue without an *Acceptance
  criteria* checklist goes back before any tokens are spent. A hole past
  that fails the merge (`HolesLeft`), so nothing the reviewer found is lost.
- **A holes-only last round is an approval.** `model.LastRoundHoles` turns
  it into one whose follow-ups are the holes (marked `hole`) then the
  reviewer's suggestions, and whose summary starts with why. Everything an
  approval does then follows unchanged: the verifier, the Crew's approval
  rules, `[skip ci]`, the follow-up filing. the agent runner applies it where it
  reports the result, so the controller's readers of the raw sandbox result
  agree; the engine applies it to the facts, which covers the markers
  runtime, and is a no-op on an already-approved result.
- **Builds only.** A spec has its person's review point, a Standard change
  its gated merge, a plan its Brief: none merges this way.
- **Where holes go.** `status/ready`, in no milestone, so the Crew builds
  them (after released work, as the order says). The pull request gets a
  comment listing them, and the issue's close comment lists them apart from
  the proposed suggestions. `TaskFollowUp.hole` keeps the mark through a
  verification; `status.review.followUps` and `status.followUps` hold up to
  six (three holes, three suggestions).

## Steps

1. Model: `RunResult`/`Verdict` fields, `ParseVerdict`, `LastRoundHoles`,
   `HolesMerged`, feedback and failure wording, filing helpers.
2. Runner: report the fields; apply `LastRoundHoles`; the review prompt.
3. Engine and controller: apply to the facts; file holes ready, link them on
   the pull request.
4. API: `TaskFollowUp.hole`, caps of six.
5. Design doc and the Standards' reviewer guides.

## Done when

`internal/model/holes_test.go` covers both branches (holes only merge,
an introduced defect or an unfileable hole fails), `ParseVerdict`'s
sorting, and the runner's and the controller's parts have unit tests;
`make check` passes.
