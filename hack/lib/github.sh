#!/usr/bin/env bash
# GitHub helpers for work on the factory itself. That work is tracked as issues
# on JairJosafath/thopus, one issue per piece of work, and sessions hand off
# through comments on them (the handoff skill). Product work, the apps the
# factory builds, stays in Gitea, where the Crews work it.
#
# Source it for the gh_* functions (hack/relay.sh), or run it:
#
#   hack/lib/github.sh labels            create the labels below, update their descriptions, delete the retired ones (safe to repeat)
#   hack/lib/github.sh pick              the issue to work next: NUMBER TITLE URL STATUS, tab-separated
#   hack/lib/github.sh blocked [--unworked]
#                                        what holds back each ready or in-progress issue pick skips: N waits on M
#                                        (M's status, its claim, what M waits on); --unworked: only Ms nobody works
#   hack/lib/github.sh cycles [--report] the open issues that wait on each other in a cycle, one cycle per line;
#                                        --report comments each issue in one once, the newest to needs-maintainer
#   hack/lib/github.sh proposed [--since EPOCH]
#                                        the open status/proposed issues' numbers, oldest first, one per line;
#                                        with --since, N CHANGED CLOSED for the relay watch (see gh_proposed)
#   hack/lib/github.sh escalated         the open status/needs-maintainer issues, oldest first: N SINCE, SINCE
#                                        being when N got that label, in epoch seconds (the relay watch reads it)
#   hack/lib/github.sh parents [--apply] [M]
#                                        the plan parents: open status/in-progress or status/waiting issues whose body
#                                        says Depends on #S and that have a merged pull request saying Refs #N (their
#                                        plan), one line each: N closes (every step closed) or N waits on #S...; with
#                                        M, only those that depend on M. --apply closes the first kind with a comment
#                                        naming the steps, and moves an in-progress one no live claim holds to
#                                        status/waiting with a comment naming the steps left. close, the Issue closed
#                                        workflow and the relay watch run it with --apply
#   hack/lib/github.sh show N            issue N, its newest handoff comment and the comments after it
#   hack/lib/github.sh take N            claim N for this checkout and swap it to status/in-progress;
#                                        prints NAME BRANCH, tab-separated. Exit 4: someone else holds it.
#                                        This checkout's claim on a closed issue is released first
#   hack/lib/github.sh release [REASON]  release this checkout's claim and cluster lease (default reason: released)
#   hack/lib/github.sh claims            the live and stale claims on open issues
#   hack/lib/github.sh stale [--apply]   the live claims on in-progress issues with no progress (a commit on the
#                                        claim's branch or a <branch>-* one, a handoff, the claim's start) for
#                                        THOPUS_CLAIM_STALE (2h; 0: off). --apply escalates each (needs-maintainer)
#                                        with one <!-- c4-claim-stale --> comment, once per stale stretch,
#                                        and leaves the claim alone. The relay watch runs it
#   hack/lib/github.sh beat              refresh this checkout's claim heartbeat and cluster lease, at most every 15
#                                        minutes; nothing in an agent sandbox (IS_SANDBOX=1). Exit 2: the claim was taken over; stop working
#   hack/lib/github.sh handoff N FILE    post FILE as N's handoff comment and release the claim and lease; if
#                                        GitHub can't be reached, keep it in .relay/pending-handoff-N.md (exit 3)
#   hack/lib/github.sh flush             post the handoffs kept in .relay/ while GitHub was away, releasing their claims
#   hack/lib/github.sh comment N FILE    post FILE as a comment on N
#   hack/lib/github.sh label N LABEL...  add labels to N
#   hack/lib/github.sh milestone N [TITLE]
#                                        set N's milestone to the open milestone titled TITLE; without TITLE,
#                                        clear it. Exit 1: no open milestone has that title (the error lists them)
#   hack/lib/github.sh milestones        the open milestones, by due date: TITLE OPEN CLOSED DUE, tab-separated,
#                                        OPEN and CLOSED being their issue counts, DUE the date or empty
#   hack/lib/github.sh cluster acquire [--wait DURATION] [--fresh] [--bare]
#                                        for a human only: refused (exit 5) unless THOPUS_HUMAN_CLUSTER=1, which the
#                                        relay never sets. Lease one of this device's Kind clusters (THOPUS_CLUSTERS, default 2) to this
#                                        checkout and print its name, creating it if it does not exist yet; wait up
#                                        to DURATION (default 30m) while other checkouts hold every one; exit 4 names them.
#                                        --fresh: prefer one not created yet, else delete and recreate the leased one
#                                        (only it); pass it when the issue asks for a fresh cluster or what is installed
#                                        isn't yours: a pool cluster belongs to nobody between leases.
#                                        --bare (implies --fresh): create it with make cluster only, no testenv Gitea
#                                        or seed; pass it to install a release (docs/getting-started.md) on it. The
#                                        cluster stays marked bare: a plain acquire takes it last and recreates it
#                                        with Gitea and the seed (one this checkout already holds is kept, with a warning)
#   hack/lib/github.sh cluster release   drop this checkout's cluster lease
#   hack/lib/github.sh cluster name      the cluster this checkout's make targets use: its lease's, else thopus
#   hack/lib/github.sh cluster holder [NAME]
#                                        the live cluster leases (or NAME's); exit 1: none
#   hack/lib/github.sh cluster pool      each cluster in the pool: leased, free or not created yet, and bare
#   hack/lib/github.sh status N STATUS   swap N's status label: proposed, ready, in-progress, waiting,
#                                        needs-maintainer, needs-human. Agents escalate with needs-maintainer; only
#                                        the maintainer sets needs-human (GOVERNANCE.md). Those two and waiting
#                                        (a plan's parent, waiting on its steps) release the claim and lease. ready is refused
#                                        (exit 1) for an issue with no kind/* label: take names the branch by it
#   hack/lib/github.sh close N FILE      comment FILE (what landed: SHAs, branch), close N, drop its status labels,
#                                        release the claim and lease, then close the plan parents N finishes (parents).
#                                        Refused (exit 1) while a "Depends on #S" line of N's body names an open S:
#                                        a plan's parent closes itself when its last step closes
#   hack/lib/github.sh closes-check FILE whether a pull request body or commit message (FILE, - for stdin) may
#                                        close what it names: refused (exit 1, naming the line) when a closing
#                                        keyword (closes, fixed, resolves, ..., any case, prose too) names an issue
#                                        the text also says Refs, or one with a Depends on step still open that the
#                                        text doesn't close too. Exit 2: GitHub could not be asked. hack/close-guard.sh
#                                        runs it before a session's gh pr create, edit or merge and git commit
#   hack/lib/github.sh pr-check PR       closes-check over pull request PR's title, body and commit messages,
#                                        its Refs #N read from the body alone: a commit's Refs #N closes nothing
#   hack/lib/github.sh merge PR          merge pull request PR with a merge commit. Refused (exit 1) when its body
#                                        says Refs #N and a closing word next to #N (closes #N, fixed #N, even in
#                                        prose or a commit message) or GitHub's closingIssuesReferences would
#                                        still close N: a plan's pull request must not close its parent. Refused too
#                                        when it would close an issue no line starts with Closes, Fixes or Resolves #N
#                                        for (prose such as "its PR closes #9"), naming the line to reword, and
#                                        when its head is behind its base (main): two pull requests green alone can
#                                        make main red together: land it instead. Refused as well while another
#                                        pull request holds the merge turn (land), naming it, and when it closes a
#                                        kind/bug issue but changes no test file (*_test.go, *_test.sh, *.test.ts,
#                                        *.test.mjs; a deleted one is none) and no line of its body says
#                                        No test: <why>, a reason in place of <why>. While yolo mode is on
#                                        (yolo status), it merges at once instead: only the closing-keyword
#                                        refusals stay
#   hack/lib/github.sh land PR [--wait DURATION]
#                                        the way to merge PR: in this checkout of PR's branch (a bug fix without a
#                                        test is refused before it queues, as merge refuses it), git fetch (retried
#                                        GH_LAND_FETCH_TRIES times) and merge origin/main (when that changes this
#                                        script, land goes on as the merged copy, whose refusals count), make
#                                        check and push; then
#                                        wait for the merge turn (one pull request at a time, across every device,
#                                        first come first served) and merge PR at once when origin/main is still what
#                                        was checked, else merge it in and check again under the turn (at most
#                                        GH_LAND_RECHECKS times; that check takes the device's next free heavy-job
#                                        slot ahead of the waiters); give the turn up, merged or not (a conflict or a
#                                        red check is said, and so is a check that rewrote a tracked file or left a
#                                        new untracked one, which pushes nothing (#1449, #1462); make check's output, the path taken and how long the turn
#                                        was held are kept in .relay/land-PR.log). The turn is a comment on the
#                                        Maintainer report issue, refreshed every GH_LAND_BEAT seconds while it
#                                        waits and runs; one older than THOPUS_LAND_TTL (45m) was abandoned and is
#                                        dropped. Exit 4: not its turn within DURATION (default 2h); its place is
#                                        given up. Refused before it queues when PR changes more than
#                                        GH_REVIEW_LINES (400) lines in hand-written files and carries no review
#                                        pass (review-check). A PR merged outside land (by hand) is finished
#                                        work: land looks at its state at the start, every GH_LAND_BEAT seconds
#                                        of a make check (stopping it), on every look at the queue and before each
#                                        check under the turn, and exits 0 naming who merged it (#1369); one
#                                        closed without a merge exits 1. While yolo mode is on (yolo status),
#                                        land skips all of that and merges PR at once, from any checkout. A PR
#                                        that changes only files nothing but the docs read (docs/ but
#                                        docs/getting-started.md, .claude/skills/, and *.md anywhere but the
#                                        root README.md and under templates/, dist/ or ui/), under
#                                        GH_SIMPLE_LINES (200) lines in all, takes the simple path (#1524):
#                                        origin/main merged in, make test-hack only when one of them is
#                                        docs/dev/testenv.md or under .claude/skills/ (no heavy-job slot),
#                                        pushed and merged without the merge turn; said in the log
#   hack/lib/github.sh yolo on|off|status|merge
#                                        yolo mode (#1534): once a pull request is made, it merges: no make
#                                        check, no review pass, no merge turn, no bug-fix-test gate; only the
#                                        closing-keyword refusals stay (they guard issue state, not code). The
#                                        mode is the mode/yolo label on the Maintainer report issue, so every
#                                        device sees it: on puts it there (creating the label the first time),
#                                        off takes it off. status prints on (exit 0) or off (exit 1; exit 2:
#                                        GitHub could not be asked), and turns the mode off itself when the
#                                        Maintainer report is the only open issue. merge, the relay's round,
#                                        merges every open non-draft pull request to main while on (one it
#                                        can't is said, the rest go on; a branch behind main gets main merged
#                                        in by GitHub first), and does nothing while off
#   hack/lib/github.sh review-check PR  whether PR may land as reviewed: the lines it changes in hand-written
#                                        files (zz_generated.*, config/crd/bases/, config/rbac/role.yaml,
#                                        lockfiles and docs/screenshots/ don't count); over GH_REVIEW_LINES it
#                                        needs a comment that starts with Review:, by the owner's account (an
#                                        owner, member or collaborator) with an Agent: NAME line, whose every
#                                        top-level list item (a finding) starts with Fixed or Dismissed; the newest
#                                        such comment decides, so a review is settled by posting it again with the
#                                        verdicts, never by editing it (#1615). Exit 1: it needs one and has none,
#                                        saying why
#   hack/lib/github.sh duplicate N M     close N as a duplicate of M, saying so in a comment on N; drops N's status labels
#   hack/lib/github.sh closed N          drop closed issue N's status/* labels (open N is left alone); the
#                                        Issue closed workflow runs it, for issues a pull request's Closes #N closes
#   hack/lib/github.sh create TITLE FILE LABEL...
#                                        file an issue, FILE as its body; prints its number. An open
#                                        issue with the same title is left as it is.
#   hack/lib/github.sh create --next TITLE FILE kind/bug|kind/chore|kind/docs [LABEL...]
#                                        a follow-up you decided: filed status/ready and, in a relay worker's
#                                        session, reserved for this worktree's next session (.relay/next): its pick
#                                        returns it first, every other pick skips it for THOPUS_LEASE_TTL. Refused
#                                        without one of those kinds or with a status other than ready
#   hack/lib/github.sh red WORKFLOW      whether WORKFLOW (its file, test.yml) is red on main: its two newest
#                                        finished runs there failed (cancelled and skipped runs, and runs its
#                                        runner lost, don't count: see gh_lost)
#                                        and none runs there now (it may be the fix).
#                                        Prints an issue body naming the runs, their commits, the failing jobs
#                                        and the newest run's last 40 failed log lines. Exit 1: not red
#                                        (a run whose jobs never started doesn't count). Exit 3: GitHub
#                                        started none of the newest run's failed jobs (failed payments, a
#                                        spending limit); prints an issue body with their annotation
#   hack/lib/github.sh flakes [--days N] [--seen FILE] [--count | --closed TITLE]
#                                        the Ginkgo specs and shell test cases (TEST FILE: CASE) that failed on
#                                        main in the last N days (default 7): SPEC<tab>RUN<tab>TIME<tab>STREAK for
#                                        each [FAIL] line, and each FAIL line test-hack.sh shows, of each failed
#                                        run's log. STREAK is the commit of the first failure in the run's red
#                                        streak, the failed runs of its workflow with no pass between them
#                                        (cancelled and skipped runs are neither): failures in a row share it.
#                                        --seen skips the runs FILE lists and writes there the runs it read
#                                        (the relay watch's); --count prints COUNT<tab>SPEC instead, most first;
#                                        --closed prints NUMBER<tab>CLOSED_AT of the newest closed issue titled
#                                        TITLE that closed in the window, nothing when none (#1824)
#   hack/lib/github.sh queued [--minutes M]
#                                        whether runs on main wait for a runner: when the oldest run on main
#                                        with a job queued was queued more than M minutes ago (default 30),
#                                        prints waiting<tab>OLDEST<tab>COUNT<tab>ONLINE: its createdAt, how
#                                        many runs are queued there and how many of the repository's runners
#                                        are online. Exit 1: none waits that long. A run queued that long with
#                                        no jobs is GitHub's: no runner can take it, and GitHub won't cancel
#                                        it (#1236). It isn't counted, and prints no-jobs<tab>ID<tab>CREATED,
#                                        whatever the exit. A queued run never fails, so red can't see runners
#                                        that are all offline; the relay watch asks this
#   hack/lib/github.sh activity          one line that changes whenever an issue or pull request changes (the
#                                        Maintainer report excluded) or main moves; the relay watch compares it
#   hack/lib/github.sh swept [START ACTIVITY]
#                                        the project's last full maintainer sweep, "START ACTIVITY" (its start
#                                        in epoch seconds and the activity it saw), from the record on the
#                                        Maintainer report issue, nothing when none; with START ACTIVITY,
#                                        record that sweep (hack/relay.sh --maintain does, #1322)
#   hack/lib/github.sh report FILE       set FILE as the body of the pinned Maintainer report issue (label
#                                        maintainer/report, no status), creating and pinning it the first time;
#                                        prints its URL. The watch's notes (report-note) the old body has and
#                                        FILE lacks are kept
#   hack/lib/github.sh report-note KEY [HEALTH [NEEDS]]
#                                        put the line HEALTH under the Maintainer report's Health and NEEDS
#                                        (default HEALTH) as a task under its Needs you, each marked
#                                        <!-- watch:KEY --> and replacing the lines KEY marked before; an
#                                        empty NEEDS ("") puts HEALTH under Health only; with no text, remove
#                                        them. The relay watch's notes; the maintainer keeps them
#   hack/lib/github.sh intake N          label issue N by where it came from: a "### Reported by" name in its
#                                        body gives user/<name> + source/user, else source/dev; adds
#                                        status/proposed when it has no status. Only for issues from the
#                                        owner, members and collaborators; safe to repeat
#
# FILE may be - for stdin. Pickup order: a status/ready issue this checkout
# reserved (create --next), else by priority/N, 1 first (no priority label
# counts as 5; of several, the lowest counts); within a number a
# status/in-progress issue without a live claim before a status/ready one,
# oldest first. Issues with a live claim, or whose body says "Depends on #M"
# while #M is open, are skipped. A handoff comment starts with the line
# <!-- relay-handoff -->.
#
# The Kind cluster: agents never create, lease or deploy to one; Go tests,
# validate-yaml, envtest and the local Gitea are the gate, and Kind is a tier
# only a human runs. So `cluster acquire` refuses unless the human sets
# THOPUS_HUMAN_CLUSTER=1 (the relay never does), and pick and take hand out every
# issue whether or not the device has a cluster (THOPUS_CLUSTER=none). The human's
# checkouts share a pool of Kind clusters through leases: acquire, deploy the
# branch (make deploy) to the cluster it got, verify, `cluster release`. A lease lives in the git common dir,
# beside every checkout, names the cluster, agent, issue and worktree, is
# refreshed by beat and is stale after THOPUS_LEASE_TTL. release, handoff, close,
# needs-maintainer and needs-human drop it too. In the relay and its sessions
# (gh_headless) those commands and beat touch no lease: they hold none.
# hack/lib/github_test.sh tests these rules against a stubbed GitHub.
#
# Claims (docs/plans/done/parallel-agents.md): taking an issue posts a comment that
# starts with <!-- c4-claim --> and names the agent (otter-23), host, branch and
# session. It is live while it says "works on this issue" and was edited within
# THOPUS_LEASE_TTL (2h; 90m, 300s and plain seconds work too). The local half is
# .relay/claim; a checkout holds one claim at a time. THOPUS_HOST names the host
# (default: hostname), THOPUS_SESSION_ID the session (default: CLAUDE_CODE_SESSION_ID).
# A reservation (create --next) is a claim comment that says "reserved this
# issue" instead: live for THOPUS_LEASE_TTL from when it was posted, so every other
# checkout's pick skips it and take refuses it, while the checkout that posted
# it, whose .relay/next names it, picks it first and takes it.
#
# Auth: GH_TOKEN, else the git credential helper's github.com password, kept in
# the environment and never printed. Needs gh and jq. THOPUS_GITHUB_REPO overrides
# the repository.

GH_LIB_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
THOPUS_GITHUB_REPO=${THOPUS_GITHUB_REPO:-JairJosafath/thopus}
GH_PENDING_DIR=${GH_PENDING_DIR:-$GH_LIB_ROOT/.relay}
GH_HANDOFF_MARKER='<!-- relay-handoff -->'
GH_CLAIM_MARKER='<!-- c4-claim -->'
GH_STALE_MARKER='<!-- c4-claim-stale -->'
THOPUS_CLAIM_STALE=${THOPUS_CLAIM_STALE:-2h}
GH_CLAIM_FILE=${GH_CLAIM_FILE:-$GH_PENDING_DIR/claim}
THOPUS_LEASE_TTL=${THOPUS_LEASE_TTL:-2h}
GH_CLAIM_SETTLE=${GH_CLAIM_SETTLE:-5}  # seconds take waits before checking it won
GH_BEAT_EVERY=${GH_BEAT_EVERY:-900}    # seconds between heartbeats
GH_MAINT_BEATS=${GH_MAINT_BEATS:-3}    # missed heartbeats after which the maintainer lease is stale (#1322)
export GH_PROMPT_DISABLED=1 GH_NO_UPDATE_NOTIFIER=1

# Agent names are WORD-N; the Nth agent on an issue gets the Nth unused word.
GH_NAMES=(otter heron lynx wren finch badger marten plover stoat ibis kestrel
  vole puffin newt egret ferret curlew shrew tern hare dipper robin gecko crane)

# gh_now: the clock heartbeats are written with and their age and freshness
# read from, in epoch seconds. GH_NOW pins it (hack/lib/github_test.sh does, so
# an age it expects is the same however long the run takes; #1194). How long a
# wait has lasted is timed with SECONDS or date, never with this clock.
gh_now() { echo "${GH_NOW:-$(date +%s)}"; }
# GH_NOW_JQ: jq's now, read from the same clock.
GH_NOW_JQ='
  def _now: now;
  def now: $ENV.GH_NOW // "" | if . == "" then _now else tonumber end;
'

# jq definitions over the comments a marker line starts ({id, updated_at,
# body}): claims, the maintainer lease and merge turns. They need --arg m (the
# marker) and --argjson ttl. A comment names its agent in bold and its fields
# as NAME `VALUE`, and is fresh while it was edited within ttl seconds.
GH_MARKED_JQ=$GH_NOW_JQ'
  def marked: .body | sub("^\\s+"; "") | startswith($m);
  def fresh: (.updated_at | fromdateiso8601) > (now - $ttl);
  def cname: [.body | capture("\\*\\*(?<n>[^*]+)\\*\\*") | .n] | first // "";
  def cfield($f): [.body | capture($f + " `(?<v>[^`]+)`") | .v] | first // "";
  def age: (now - (.updated_at | fromdateiso8601)) / 60 | floor | "\(.)m ago";
'

# Claims: GH_MARKED_JQ with --arg m "$GH_CLAIM_MARKER".
GH_CLAIM_JQ=$GH_MARKED_JQ'
  def claim: marked;
  def held: .body | test("\\*\\* works on this issue");
  def reserved: .body | test("\\*\\* reserved this issue");
  def live: claim and (held or reserved) and fresh;
'

# name|color|description, the same words the factory uses in Gitea. GitHub
# refuses a description longer than 100 characters.
GH_LABELS=(
  'status/proposed|c5def5|Filed, not yet decided: triage, the maintainer or the owner readies it'
  'status/ready|0e8a16|Decided and unblocked: the relay picks it'
  'status/in-progress|fbca04|An agent holds a claim on it'
  'status/waiting|bfdadc|A plan'"'"'s parent, waiting on its steps, not on an agent'
  'status/needs-maintainer|e99695|An agent escalated it; the newest comment says what it needs'
  'status/needs-human|d93f0b|The maintainer sent it to the owner; only the maintainer sets it'
  'priority/1|b60205|Picked first: something is broken now (a red main, a dead relay, a failed release check)'
  'priority/2|d73a4a|Picked after 1, before the velocity work (3)'
  'priority/3|e36209|Makes development itself faster (relay, land, checks, flakes, tooling); picked after 1 and 2'
  'priority/4|f66a0a|Picked after 3, before the default (5)'
  'priority/5|fbca04|The default: an issue with no priority label counts as 5'
  'priority/6|e4e669|Picked after the default (5)'
  'priority/7|c5def5|Picked after 6'
  'priority/8|bfdadc|Picked after 7'
  'priority/9|d4d4d4|Picked after 8'
  'priority/10|ededed|Picked last'
  'kind/bug|d73a4a|Something is broken'
  'kind/feature|a2eeef|New behaviour'
  'kind/chore|ededed|Upkeep: operations, releases, tooling'
  'kind/docs|0075ca|Documentation'
  'kind/improvement|84b6eb|Make something that works better'
  'source/dev|bfd4f2|Made while developing thopus'
  'source/user|f9d0c4|Reported from an install of thopus; user/<name> names it'
  'maintainer/report|5319e7|The pinned Maintainer report; the maintainer rewrites it each sweep'
  'mode/yolo|ff7f0e|Yolo mode: a pull request merges once made, until only the Maintainer report is open'
)
# Labels gh_labels deletes from the repository when present: the old priority
# words the 1-10 scale replaced (#1329).
GH_RETIRED_LABELS=(priority/urgent priority/velocity)
GH_REPORT_LABEL=maintainer/report
GH_REPORT_TITLE='Maintainer report'
# Yolo mode (#1534) is this label on the Maintainer report issue: see gh_yolo.
GH_YOLO_LABEL=mode/yolo

# gh_token: export GH_TOKEN, from the git credential helper unless already set.
gh_token() {
  if [ -z "${GH_TOKEN:-}" ]; then
    GH_TOKEN=$(printf 'protocol=https\nhost=github.com\n\n' |
      GIT_TERMINAL_PROMPT=0 timeout 30 git credential fill 2>/dev/null |
      sed -n 's/^password=//p') || true
  fi
  if [ -z "${GH_TOKEN:-}" ]; then
    echo "github: no token: GH_TOKEN is unset and the git credential helper gave none" >&2
    return 1
  fi
  export GH_TOKEN
}

# gh_api ARGS...: gh api against GitHub with the token.
gh_api() {
  gh_token || return 1
  gh api -H 'Accept: application/vnd.github+json' "$@"
}

# gh_read FILE: FILE's contents, or stdin for -.
gh_read() {
  if [ "${1:--}" = - ]; then cat; else cat -- "$1"; fi
}

gh_labels() {
  local have line name color desc was
  have=$(gh_api --paginate "repos/$THOPUS_GITHUB_REPO/labels?per_page=100" --jq '.[] | [.name, .description // ""] | @tsv') || return 1
  for line in "${GH_LABELS[@]}"; do
    IFS='|' read -r name color desc <<<"$line"
    if grep -q -- "^$name"$'\t' <<<"$have"; then
      was=$(grep -- "^$name"$'\t' <<<"$have" | head -1 | cut -f2)
      if [ "$was" = "$desc" ]; then
        echo "label $name: exists"
      else
        gh_api --method PATCH "repos/$THOPUS_GITHUB_REPO/labels/${name//\//%2F}" -f description="$desc" >/dev/null || return 1
        echo "label $name: description updated"
      fi
      continue
    fi
    gh_api --method POST "repos/$THOPUS_GITHUB_REPO/labels" \
      -f name="$name" -f color="$color" -f description="$desc" >/dev/null || return 1
    echo "label $name: created"
  done
  for name in "${GH_RETIRED_LABELS[@]}"; do
    grep -q -- "^$name"$'\t' <<<"$have" || continue
    gh_api --method DELETE "repos/$THOPUS_GITHUB_REPO/labels/${name//\//%2F}" >/dev/null || return 1
    echo "label $name: retired"
  done
}

# gh_seconds VALUE NAME: VALUE (1d, 2h, 90m, 300s or 300) in seconds; NAME is
# what the error message calls it.
gh_seconds() {
  local t=$1
  [[ $t =~ ^[0-9]+[smhd]?$ ]] || { echo "github: $2 must look like 1d, 2h, 90m, 300s or 300" >&2; return 1; }
  case $t in
    *d) echo $((${t%d} * 86400)) ;;
    *h) echo $((${t%h} * 3600)) ;;
    *m) echo $((${t%m} * 60)) ;;
    *) echo "${t%s}" ;;
  esac
}

# gh_ttl: THOPUS_LEASE_TTL in seconds.
gh_ttl() { gh_seconds "$THOPUS_LEASE_TTL" THOPUS_LEASE_TTL; }

# gh_recent_claims SECONDS: the claim comments on any issue edited in the last
# SECONDS, as one JSON array of {id, issue, created_at, updated_at, html_url, body}.
gh_recent_claims() {
  local since pages
  since=$(date -u -d "@$(($(gh_now) - $1))" +%Y-%m-%dT%H:%M:%SZ)
  pages=$(gh_api --paginate --slurp "repos/$THOPUS_GITHUB_REPO/issues/comments?since=$since&per_page=100") || return 1
  jq -c --arg m "$GH_CLAIM_MARKER" --argjson ttl 0 "$GH_CLAIM_JQ"'
    [.[][] | select(claim) | {id, issue: (.issue_url | sub(".*/"; "") | tonumber), created_at, updated_at, html_url, body}]' <<<"$pages"
}

# gh_pick: the issue to work next, as NUMBER TITLE URL STATUS (tab-separated),
# STATUS being next, in-progress or ready. A ready issue this checkout
# reserved (create --next, .relay/next) comes first, while its reservation is
# live: the session that filed it decided it for this worker's next session.
# Then by priority/N, 1 first (#1329): 1 is something broken now, so a "main
# is red" fix (the relay watch files it ready and priority/1) is worked before
# an in-progress issue that keeps failing; 3 is what makes development itself
# faster (docs/plans/done/velocity.md); an issue with no priority label counts as
# 5, and of several labels the lowest counts. Within a number, an in-progress
# issue without a live claim comes before a ready one, oldest first.
# GH_NEXT_FILES, one per line, adds other checkouts' .relay/next: the relay
# watch counts every worker's reservations, so a reserved issue starts the
# relay after its worker stopped. Exit 1: nothing to pick; exit 2: GitHub
# could not be asked.
gh_pick() {
  local ttl issues claims next row extra
  ttl=$(gh_ttl) || return 2
  issues=$(gh_api --paginate --slurp \
    "repos/$THOPUS_GITHUB_REPO/issues?state=open&sort=created&direction=asc&per_page=100") || return 2
  claims=$(gh_recent_claims "$ttl") || return 2
  mapfile -t extra <<<"${GH_NEXT_FILES:-}"
  next=$(gh_next_read "$GH_PENDING_DIR/next" "${extra[@]}")
  row=$(jq -r --arg m "$GH_CLAIM_MARKER" --argjson ttl "$ttl" --slurpfile claims <(printf '%s' "$claims") \
    --slurpfile next <(printf '%s' "$next") "$GH_CLAIM_JQ"'
    $claims[0] as $claims | $next[0] as $next
    | def has($l): .labels | any(. == $l);
    def priority: [.labels[] | capture("^priority/(?<n>[0-9]+)$").n | tonumber | select(. >= 1 and . <= 10)] | min // 5;
    [.[][]] as $all
    | [$all[].number] as $open
    | [$next[] | select(.id as $i | $claims | any(.id == $i and reserved and live))] as $mine
    | [$claims[] | select(live) | select(.id as $i | $mine | any(.id == $i) | not) | .issue] as $taken
    | [$all[] | select(.pull_request | not)
        | select(.number as $n | $taken | any(. == $n) | not)
        | select([(.body // "") | scan("[Dd]epends on #([0-9]+)") | .[0] | tonumber]
            | any(. as $d | $open | any(. == $d)) | not)
        | {number, title, html_url, labels: [.labels[].name]}] as $free
    | [($mine[] as $r | $free[] | select(.number == $r.issue and has("status/ready")) | . + {how: "next"}),
       ([$free | to_entries[] | .value + {age: .key}
          | if has("status/in-progress") then . + {how: "in-progress", rank: 0}
            elif has("status/ready") then . + {how: "ready", rank: 1}
            else empty end]
        | sort_by(priority, .rank, .age)[])]
    | first // empty | [.number, .title, .html_url, .how] | @tsv' <<<"$issues") || return 2
  [ -n "$row" ] || return 1
  echo "$row"
}

# jq definitions over open issues: deps, the issues one says it depends on.
GH_DEPS_JQ='
  def deps: [(.body // "") | scan("[Dd]epends on #([0-9]+)") | .[0] | tonumber] | unique;
'

# gh_open_issues: the open issues, not pull requests, oldest first, as one JSON array.
gh_open_issues() {
  local pages
  pages=$(gh_api --paginate --slurp \
    "repos/$THOPUS_GITHUB_REPO/issues?state=open&sort=created&direction=asc&per_page=100") || return 1
  jq -c '[.[][] | select(.pull_request | not)]' <<<"$pages"
}

# gh_blocked [--unworked]: what holds back each open status/ready or
# status/in-progress issue that pick skips because it waits on an open issue
# (and no live claim holds it): one line per issue it waits on, oldest first,
#   N waits on M (STATUS, CLAIM[, waits on #X, #Y])
# STATUS being M's status label (or "no status"), CLAIM "claimed by NAME" while
# a live claim holds M, else "no claim", and the last part the open issues M
# waits on itself. With --unworked, only the lines whose M nobody works (in
# progress with a live claim). Exit 2: GitHub could not be asked.
gh_blocked() {
  local ttl issues claims unworked=false
  case ${1:-} in
    --unworked) unworked=true ;;
    '') ;;
    *) echo "usage: hack/lib/github.sh blocked [--unworked]" >&2; return 1 ;;
  esac
  ttl=$(gh_ttl) || return 2
  issues=$(gh_open_issues) || return 2
  claims=$(gh_recent_claims "$ttl") || return 2
  jq -r --arg m "$GH_CLAIM_MARKER" --argjson ttl "$ttl" --slurpfile claims <(printf '%s' "$claims") \
    --argjson unworked "$unworked" "$GH_CLAIM_JQ$GH_DEPS_JQ"'
    $claims[0] as $claims
    | def has($l): .labels | any(.name == $l);
    def isopen($n): any(.[]; .number == $n);
    . as $all
    | def holder($n): [$claims[] | select(live and .issue == $n)] | last | if . then cname else null end;
      def waits($i): [$i | deps[] | select(. as $d | $all | isopen($d))];
      .[] | select(has("status/ready") or has("status/in-progress"))
      | select(holder(.number) == null)
      | .number as $n | waits(.)[] as $d
      | ($all[] | select(.number == $d)) as $m
      | ([$m.labels[].name | select(startswith("status/"))] | first // "no status") as $status
      | holder($d) as $h
      | select($unworked and $status == "status/in-progress" and $h != null | not)
      | waits($m) as $w
      | "\($n) waits on \($d) (\($status), \(if $h then "claimed by \($h)" else "no claim" end)"
        + (if $w == [] then "" else ", waits on \($w | map("#\(.)") | join(", "))" end) + ")"' <<<"$issues" || return 2
}

# gh_plan_pr N: N's plan: the newest merged pull request whose body says
# Refs #N (or Closes, Fixes, Resolves #N), found in N's timeline, and that
# adds or changes a file in docs/plans/ or docs/design.md (a plan written as a
# change to the design, AGENTS.md "Designing is our job"); nothing if none.
# The plan file is what tells a plan from a step's partial work that says
# Refs #N.
gh_plan_pr() {
  local pages pr files
  pages=$(gh_api --paginate --slurp "repos/$THOPUS_GITHUB_REPO/issues/$1/timeline?per_page=100") || return 1
  for pr in $(jq -r --argjson n "$1" '[.[][] | select(.event == "cross-referenced") | .source.issue // empty
    | select(.pull_request.merged_at != null)
    | select((.body // "") | test("(?i)\\b(refs|closes|fixes|resolves) #\($n)\\b"))
    | .number] | unique | reverse | .[]' <<<"$pages"); do
    files=$(gh_api --paginate "repos/$THOPUS_GITHUB_REPO/pulls/$pr/files?per_page=100" --jq '.[].filename') || return 1
    grep -qE '^docs/(plans/|design\.md$)' <<<"$files" && { echo "$pr"; return 0; }
  done
  return 0
}

# gh_parents [--apply] [M]: the plan parents (AGENTS.md, "Small pull requests
# to main"): open status/in-progress or status/waiting issues whose body says
# Depends on #S, one per step, and that have a merged plan pull request
# (gh_plan_pr). One line each, oldest first: "#N closes: ..." when every step
# is closed, else "#N waits on #S, ... (of #S, ...; plan #P)". With M, only the
# parents that depend on M (close passes the issue it closed). --apply closes
# the first kind with a comment naming the steps (gh_close, which tends their
# own parents in turn), and moves an in-progress one that no live claim holds
# to status/waiting with a comment naming the steps left: pick takes neither
# status/waiting nor an issue with an open Depends on, so a waiting parent is
# never handed out. An issue with Depends on lines but no merged plan is a
# plain wait and is left alone. Exit 2: GitHub could not be asked.
gh_parents() {
  local apply=false only=null issues rows n deps left all pr d st claims= ttl steps open says
  while [ $# -gt 0 ]; do
    case $1 in
      --apply) apply=true ;;
      *[!0-9]* | '') echo "usage: hack/lib/github.sh parents [--apply] [M]" >&2; return 1 ;;
      *) only=$1 ;;
    esac
    shift
  done
  issues=$(gh_open_issues) || return 2
  # NUMBER, STATUS, its steps and its open steps; with --apply, a waiting
  # parent with steps left has nothing to do.
  rows=$(jq -r --argjson only "$only" --argjson apply "$apply" "$GH_DEPS_JQ"'
    def has($l): .labels | any(.name == $l);
    [.[].number] as $open
    | .[] | select(has("status/in-progress") or has("status/waiting"))
    | select(deps != [] and ($only == null or (deps | any(. == $only))))
    | [deps[] | select(. as $d | $open | any(. == $d))] as $left
    | (if has("status/waiting") then "waiting" else "in-progress" end) as $s
    | select(($apply and $s == "waiting" and $left != []) | not)
    | [.number, $s, (deps | map(tostring) | join(" ")), ($left | map(tostring) | join(" "))] | @tsv' <<<"$issues") || return 2
  while IFS=$'\t' read -r n st all left; do
    [ -n "$n" ] || continue
    pr=$(gh_plan_pr "$n") || return 2
    [ -n "$pr" ] || continue
    steps=$(sed 's/[0-9][0-9]*/#&/g; s/ /, /g' <<<"$all")
    if [ -z "$left" ]; then
      # Not among the open issues: closed, or a pull request; ask each. A step
      # closed however (completed, or not planned: a duplicate whose work lands
      # elsewhere) counts as closed; one GitHub can't answer for (no such
      # issue) keeps the parent open.
      for d in $all; do
        if ! says=$(gh_api "repos/$THOPUS_GITHUB_REPO/issues/$d" --jq '"\(.state) \(.state_reason // "")"' 2>/dev/null); then
          echo "github: #$n depends on #$d, which GitHub could not show; #$n stays open" >&2
          left+=" $d"
          continue
        fi
        [[ $says == closed* ]] || left+=" $d"
      done
      left=${left# }
    fi
    # An agent that still holds it (the plan's own session, before its
    # handoff) keeps it as it is.
    if $apply && { [ -z "$left" ] || [ "$st" = in-progress ]; }; then
      if [ -z "$claims" ]; then
        ttl=$(gh_ttl) || return 2
        claims=$(gh_recent_claims "$ttl") || return 2
      fi
      if jq -e --arg m "$GH_CLAIM_MARKER" --argjson ttl "$ttl" --argjson n "$n" "$GH_CLAIM_JQ"'
        any(.[]; live and .issue == $n)' <<<"$claims" >/dev/null; then
        continue
      fi
    fi
    if [ -z "$left" ]; then
      if $apply; then
        printf '%s\n' "Its steps $steps are all closed and its plan's pull request #$pr merged: nothing it waits on is left, so the relay closes it." |
          gh_close "$n" - >/dev/null || return 2
        echo "#$n closed: its steps $steps closed; plan #$pr"
      else
        echo "#$n closes: its steps $steps closed; plan #$pr"
      fi
      continue
    fi
    open=$(sed 's/[0-9][0-9]*/#&/g; s/ /, /g' <<<"$left")
    if ! $apply || [ "$st" = waiting ]; then
      echo "#$n waits on $open (of $steps; plan #$pr)"
      continue
    fi
    printf '%s\n' "Waiting on its steps, not on an agent: $open still open (of $steps). Its plan's pull request #$pr merged, so it is status/waiting: pick skips it, and it closes itself when its last step closes." |
      gh_comment "$n" - >/dev/null || return 2
    gh_set_status "$n" waiting >/dev/null || return 2
    echo "#$n to status/waiting: waits on $open (of $steps; plan #$pr)"
  done <<<"$rows"
}

GH_CYCLE_MARKER='<!-- relay-cycle -->'

# gh_cycles [--report]: the open issues that wait on each other in a cycle
# (Depends on #M in their bodies), one cycle per line as #A #B ..., oldest
# first. With --report, each issue in a cycle gets one comment naming it (an
# issue that has that comment already is left alone) and, when one was posted
# or no issue in the cycle waits on the maintainer or the owner
# (status/needs-maintainer or status/needs-human), the newest goes to
# status/needs-maintainer; prints what it did.
# Exit 2: GitHub could not be asked.
gh_cycles() {
  local issues cycles cycle report=false n posted newest all body
  case ${1:-} in
    --report) report=true ;;
    '') ;;
    *) echo "usage: hack/lib/github.sh cycles [--report]" >&2; return 1 ;;
  esac
  issues=$(gh_open_issues) || return 2
  cycles=$(jq -r "$GH_DEPS_JQ"'
    [.[].number] as $open
    | (reduce .[] as $i ({}; .["\($i.number)"] = [$i | deps[] | select(. as $d | $open | any(. == $d))])) as $g
    | def reach($n): {seen: [], todo: $g["\($n)"]}
        | until(.todo == []; .todo[0] as $x | .todo |= .[1:]
            | if (.seen | any(. == $x)) then . else .seen += [$x] | .todo += $g["\($x)"] end)
        | .seen;
      [$open[] as $n | reach($n) as $r | select($r | any(. == $n))
        | [$r[] | select(. as $m | reach($m) | any(. == $n))] | sort] | unique
    | .[] | map("#\(.)") | join(" ")' <<<"$issues") || return 2
  if ! $report; then
    [ -z "$cycles" ] || echo "$cycles"
    return 0
  fi
  while IFS= read -r cycle; do
    [ -n "$cycle" ] || continue
    newest=${cycle##*#}
    body="$GH_CYCLE_MARKER"$'\n'"${cycle// /, } wait on each other in a cycle (\`Depends on #M\` in their bodies), so pick skips each of them for good. Drop one \`Depends on\` line to break it; #$newest, the newest, goes to status/needs-maintainer until then."
    posted=
    for n in $cycle; do
      n=${n#\#}
      all=$(gh_comments "$n") || return 2
      jq -e --arg b "$body" 'any(.[]; .body == $b)' <<<"$all" >/dev/null && continue
      printf '%s\n' "$body" | gh_comment "$n" - >/dev/null || return 2
      posted+=" #$n"
    done
    # Also when an earlier round commented but failed to move the newest.
    [ -n "$posted" ] || ! jq -e --arg c "$cycle" '[$c | scan("[0-9]+") | tonumber] as $m
      | any(.[] | select(.number as $n | $m | any(. == $n));
          .labels | any(.name == "status/needs-maintainer" or .name == "status/needs-human"))' \
      <<<"$issues" >/dev/null || continue
    gh_set_status "$newest" needs-maintainer >/dev/null || return 2
    echo "cycle $cycle: ${posted:+commented on${posted}; }#$newest to status/needs-maintainer"
  done <<<"$cycles"
}

# gh_proposed [--since T]: the open status/proposed issues' numbers, oldest
# first, one per line, for the relay's triage. With --since T (epoch seconds,
# the last triage's start), each line is N CHANGED CLOSED for hack/relay-watch.sh:
# CHANGED is when N last changed in a way the triage didn't (its body, title,
# labels or a comment that isn't a triage's, <!-- relay-triage -->), CLOSED
# when the newest issue it waits on closed (Depends on #M in its body, or an #M
# in its newest triage comment); either is 0 when nothing after T says so.
# Exit 2: GitHub could not be asked.
gh_proposed() {
  local issues since= comments closed n triage='[]' t
  case ${1:-} in
    --since) [[ ${2:-} =~ ^[0-9]+$ ]] || { echo "github: proposed --since takes epoch seconds" >&2; return 1; }
      since=$(date -u -d "@$2" +%Y-%m-%dT%H:%M:%SZ) ;;
    '') ;;
    *) echo "usage: hack/lib/github.sh proposed [--since EPOCH]" >&2; return 1 ;;
  esac
  issues=$(gh_api --paginate --slurp \
    "repos/$THOPUS_GITHUB_REPO/issues?state=open&sort=created&direction=asc&per_page=100") || return 2
  issues=$(jq -c '[.[][] | select(.pull_request | not) | select(.labels | any(.name == "status/proposed"))]' <<<"$issues") ||
    return 2
  if [ -z "$since" ]; then
    jq -r '.[].number' <<<"$issues"
    return
  fi
  comments=$(gh_api --paginate --slurp "repos/$THOPUS_GITHUB_REPO/issues/comments?since=$since&per_page=100") || return 2
  closed=$(gh_api --paginate --slurp "repos/$THOPUS_GITHUB_REPO/issues?state=closed&since=$since&per_page=100") || return 2
  closed=$(jq -c --arg s "$since" '[.[][] | select(.closed_at != null and .closed_at > $s) | {number, closed_at}]' <<<"$closed") ||
    return 2
  # Only when something closed since T: each issue's newest triage comment, for the #M it names.
  if [ "$closed" != '[]' ]; then
    for n in $(jq -r '.[].number' <<<"$issues"); do
      t=$(gh_comments "$n") || return 2
      triage=$(jq -c --argjson n "$n" --slurpfile c <(printf '%s' "$t") \
        '$c[0] as $c | . + [{n: $n, body: ([$c[] | select(.body | startswith("<!-- relay-triage -->"))] | last | .body // "")}]' <<<"$triage")
    done
  fi
  # Through files, not argv: a busy evening's listings pass Linux's 128 KiB per argument (#1359).
  jq -r --arg s "$since" --slurpfile comments <(printf '%s' "$comments") --slurpfile closed <(printf '%s' "$closed") \
    --slurpfile triage <(printf '%s' "$triage") '
    $comments[0] as $comments | $closed[0] as $closed | $triage[0] as $triage
    | def ep: fromdateiso8601;
    def mine: .body | startswith("<!-- relay-triage -->");
    [$comments[][] | select(.updated_at > $s) | . + {n: (.issue_url | sub(".*/"; "") | tonumber)}] as $since
    | .[] | .number as $n
    | [$since[] | select(.n == $n)] as $c
    # The triage comment bumps the issue'"'"'s updated_at; a change in its few
    # seconds is taken for the triage'"'"'s own.
    | ([$c[] | select(mine) | .updated_at | ep] | max) as $tc
    | ([$c[] | select(mine | not) | .updated_at | ep]
        + (if (.updated_at | ep) > (($tc // 0) + 10) then [.updated_at | ep] else [] end)
        | max // 0) as $changed
    | ([(.body // "") | scan("[Dd]epends on #([0-9]+)") | .[0] | tonumber]
        + [$triage[] | select(.n == $n) | .body | scan("#([0-9]+)") | .[0] | tonumber]) as $refs
    | ([$closed[] | select(.number as $m | $refs | any(. == $m)) | .closed_at | ep] | max // 0) as $done
    | "\($n) \($changed) \($done)"' <<<"$issues" || return 2
}

# gh_escalated: the open status/needs-maintainer issues, oldest first, one per
# line as N SINCE, SINCE being when N last got that label (epoch seconds; 0
# when its events don't say). hack/relay-watch.sh starts the maintainer for
# one escalated after the last sweep started; the maintainer's own comments on
# it don't count, so a sweep that leaves it there doesn't start another. The
# labels query carries its slash as is: GitHub's list matches nothing for an
# encoded one (#1802); only a /labels/NAME path segment encodes it.
gh_escalated() {
  local pages n events
  pages=$(gh_api --paginate --slurp \
    "repos/$THOPUS_GITHUB_REPO/issues?state=open&labels=status/needs-maintainer&sort=created&direction=asc&per_page=100") ||
    return 1
  for n in $(jq -r '.[][] | select(.pull_request | not) | select(.labels | any(.name == "status/needs-maintainer"))
    | .number' <<<"$pages"); do
    events=$(gh_api --paginate --slurp "repos/$THOPUS_GITHUB_REPO/issues/$n/events?per_page=100") || return 1
    jq -r --argjson n "$n" '[.[][] | select(.event == "labeled" and .label.name == "status/needs-maintainer")
      | .created_at | fromdateiso8601] | "\($n) \(max // 0)"' <<<"$events" || return 1
  done
}

# gh_comments N: issue N's comments, oldest first, as one JSON array.
gh_comments() {
  local pages
  pages=$(gh_api --paginate --slurp "repos/$THOPUS_GITHUB_REPO/issues/$1/comments?per_page=100") || return 1
  jq -c '[.[][] | {id, created_at, updated_at, html_url, user: .user.login, body}]' <<<"$pages"
}

# gh_latest_handoff N: the newest handoff comment on N as JSON, or nothing.
gh_latest_handoff() {
  local all
  all=$(gh_comments "$1") || return 1
  jq -c --arg m "$GH_HANDOFF_MARKER" \
    '[.[] | select(.body | sub("^\\s+"; "") | startswith($m))] | last // empty' <<<"$all"
}

gh_show() {
  local n=${1:?usage: show N} issue all
  issue=$(gh_api "repos/$THOPUS_GITHUB_REPO/issues/$n") || return 1
  all=$(gh_comments "$n") || return 1
  jq -r '"#\(.number) \(.title)\n\(.html_url)\n\(.state); labels: \(.labels | map(.name) | join(", "))\n\n\(.body // "")"' <<<"$issue"
  jq -r --arg m "$GH_HANDOFF_MARKER" '
    def handoff: .body | sub("^\\s+"; "") | startswith($m);
    ([to_entries[] | select(.value | handoff) | .key] | last) as $i
    | if $i == null then
        "\n--- no handoff comment yet; \(length) other comment(s) ---",
        (.[] | "\n--- comment by \(.user), \(.created_at) ---\n\(.body)")
      else
        "\n--- newest handoff comment, \(.[$i].created_at), \(.[$i].html_url) ---\n\(.[$i].body)",
        (.[$i + 1:][] | "\n--- comment after it, by \(.user), \(.created_at) ---\n\(.body)")
      end' <<<"$all"
}

# gh_comment N FILE: post FILE as a comment on N; prints the comment's URL.
gh_comment() {
  local n=${1:?usage: comment N FILE} body
  body=$(gh_read "${2:--}") || return 1
  [ -n "$body" ] || { echo "github: empty comment" >&2; return 1; }
  jq -n --arg b "$body" '{body: $b}' |
    gh_api --method POST "repos/$THOPUS_GITHUB_REPO/issues/$n/comments" --input - --jq .html_url
}

# gh_put_labels N: make the lines on stdin N's labels, in one PUT. GitHub
# applies it whole, so writers on two devices swapping N's status at once leave
# one's list or the other's: one status label, never two or none, as a DELETE
# per old label and a POST of the new one interleaved did. A label another
# writer adds between the caller's read and the PUT is lost; status swaps are
# many, other label writes few.
gh_put_labels() {
  jq -Rn '{labels: [inputs | select(. != "")]}' |
    gh_api --method PUT "repos/$THOPUS_GITHUB_REPO/issues/$1/labels" --input - >/dev/null
}

# gh_set_status N STATUS: make status/STATUS N's only status label.
gh_set_status() {
  local n=${1:?usage: status N STATUS} want labels
  case ${2:-} in
    proposed | ready | in-progress | waiting | needs-maintainer | needs-human) want=status/$2 ;;
    *) echo "github: status must be proposed, ready, in-progress, waiting, needs-maintainer or needs-human" >&2; return 1 ;;
  esac
  labels=$(gh_api "repos/$THOPUS_GITHUB_REPO/issues/$n/labels?per_page=100" --jq '.[].name') || return 1
  # take names the branch from the kind/* label, and the release notes file
  # the work by it, so a ready issue needs one.
  if [ "$want" = status/ready ] && ! grep -q '^kind/' <<<"$labels"; then
    echo "github: #$n has no kind/* label; give it one (kind/bug, kind/feature, kind/improvement, kind/chore or kind/docs) before readying it" >&2
    return 1
  fi
  if [ "$(grep '^status/' <<<"$labels")" != "$want" ]; then
    { grep -v '^status/' <<<"$labels"; echo "$want"; } | gh_put_labels "$n" || return 1
  fi
  case $want in
    status/waiting | status/needs-maintainer | status/needs-human)
      if ! gh_headless; then gh_lease_release_for "$n"; fi
      gh_release_for "$n" "${want#status/}"
      ;;
  esac
}

# gh_unstatus N: drop every status/* label from N.
gh_unstatus() {
  local n=${1:?usage: gh_unstatus N} labels
  labels=$(gh_api "repos/$THOPUS_GITHUB_REPO/issues/$n/labels?per_page=100" --jq '.[].name') || return 1
  grep -q '^status/' <<<"$labels" || return 0
  { grep -v '^status/' <<<"$labels" || :; } | gh_put_labels "$n"
}

# gh_closed N: drop closed issue N's status labels; an open N is left alone.
gh_closed() {
  local n=${1:?usage: closed N} state
  [[ $n =~ ^[0-9]+$ ]] || { echo "github: closed takes an issue number" >&2; return 1; }
  state=$(gh_api "repos/$THOPUS_GITHUB_REPO/issues/$n" --jq .state) || return 1
  [ "$state" = closed ] || { echo "github: #$n is open; its status labels stay" >&2; return 0; }
  gh_unstatus "$n"
}

# gh_edit_comment ID BODY: replace comment ID's body.
gh_edit_comment() {
  jq -n --arg b "$2" '{body: $b}' |
    gh_api --method PATCH "repos/$THOPUS_GITHUB_REPO/issues/comments/$1" --input - >/dev/null
}

# gh_delete_comment ID: delete comment ID (a maintainer lease, a merge turn);
# one already gone counts as deleted.
gh_delete_comment() {
  local out
  out=$(gh_api --method DELETE "repos/$THOPUS_GITHUB_REPO/issues/comments/${1:?usage: gh_delete_comment ID}" 2>&1) && return 0
  grep -q 'HTTP 404' <<<"$out" && return 0
  echo "$out" >&2
  return 1
}

# gh_claim_comment ID: comment ID as JSON {id, updated_at, body}, or nothing
# when it was deleted. Exit 1: GitHub could not be asked.
gh_claim_comment() {
  local out
  if out=$(gh_api "repos/$THOPUS_GITHUB_REPO/issues/comments/$1" --jq '{id, updated_at, body}' 2>&1); then
    echo "$out"
    return 0
  fi
  grep -q 'HTTP 404' <<<"$out" && return 0
  echo "$out" >&2
  return 1
}

# gh_claim_read: set c_issue, c_id, c_name and c_branch from .relay/claim.
# Exit 1: this checkout holds no claim.
gh_claim_read() {
  [ -s "$GH_CLAIM_FILE" ] || return 1
  IFS=$'\t' read -r c_issue c_id c_name c_branch < <(jq -r '[.issue, .id, .name, .branch] | @tsv' "$GH_CLAIM_FILE")
  [ -n "$c_id" ]
}

# gh_claim_held: print this checkout's claim comment if it still says c_name
# works on the issue (past the TTL too: nobody has taken it over yet). Exit 1:
# released, taken over or deleted; exit 2: GitHub could not be asked.
gh_claim_held() {
  local c
  c=$(gh_claim_comment "$c_id") || return 2
  [ -n "$c" ] || return 1
  jq -e --arg m "$GH_CLAIM_MARKER" --argjson ttl 0 --arg name "$c_name" \
    "$GH_CLAIM_JQ"'held and cname == $name' <<<"$c" >/dev/null || return 1
  echo "$c"
}

# gh_claim_body NAME BRANCH: a live claim comment's body.
gh_claim_body() {
  local session=${THOPUS_SESSION_ID:-${CLAUDE_CODE_SESSION_ID:-}} line
  line="**$1** works on this issue · host \`${THOPUS_HOST:-$(hostname)}\` · branch \`$2\`"
  [ -z "$session" ] || line+=" · \`claude --resume $session\`"
  printf '%s\n%s\nHeartbeat: %s\n' "$GH_CLAIM_MARKER" "$line" "$(date -u +%Y-%m-%dT%H:%MZ)"
}

# gh_next_read [FILE...]: the reservations in FILEs, by default this
# checkout's .relay/next (one JSON line {issue, id, at} per create --next, id
# being the reservation comment's), as one JSON array, oldest first; [] when
# there are none or a file is unreadable.
gh_next_read() {
  local f all=
  [ $# -gt 0 ] || set -- "$GH_PENDING_DIR/next"
  for f; do [ -s "$f" ] && all+=$(cat "$f")$'\n'; done
  jq -sc . <<<"$all" 2>/dev/null || echo '[]'
}

# gh_next_drop N TTL: drop N's reservation from .relay/next, and every one
# older than TTL seconds, which nobody honours any more.
gh_next_drop() {
  local f=$GH_PENDING_DIR/next keep
  [ -e "$f" ] || return 0
  keep=$(gh_next_read | jq -c --argjson n "$1" --argjson ttl "$2" --argjson now "$(gh_now)" \
    '.[] | select(.issue != $n and .at > $now - $ttl)')
  if [ -n "$keep" ]; then echo "$keep" >"$f"; else rm -f "$f"; fi
}

# gh_branch_name: the branch for the issue JSON on stdin, <type>/<N>-<slug>, the
# type from its kind/* label (bug is fix, feature and improvement are feat).
gh_branch_name() {
  jq -r '
    ([.labels[].name | select(startswith("kind/")) | ltrimstr("kind/")] | first // "") as $k
    | ({bug: "fix", feature: "feat", improvement: "feat", chore: "chore", docs: "docs"}[$k] // "feat") as $t
    | ([.title | ascii_downcase | scan("[a-z0-9]+")]
      | reduce .[] as $w ({s: "", done: false};
          if .done then .
          elif .s == "" then .s = $w
          elif (.s | length) + 1 + ($w | length) <= 40 then .s += "-" + $w
          else .done = true end)
      | .s) as $slug
    | "\($t)/\(.number)-\(if $slug == "" then "work" else $slug end)"'
}

# gh_device_locked CMD ARGS...: run CMD under a lock shared by the device's
# checkouts (in the git common dir), so two takes on the device don't race
# each other.
gh_device_locked() {
  local dir fd rc
  dir=$(git -C "$GH_LIB_ROOT" rev-parse --path-format=absolute --git-common-dir 2>/dev/null) ||
    { "$@"; return; }
  exec {fd}>>"$dir/c4-take.lock"
  flock -w 120 "$fd" || echo "github: waited 2 minutes for $dir/c4-take.lock; going on without it" >&2
  "$@"
  rc=$?
  exec {fd}>&-
  return $rc
}

# gh_take N: claim N for this checkout, under the device lock.
gh_take() { gh_device_locked gh_take_locked "$@"; }

# gh_take_locked N: claim N for this checkout and print NAME BRANCH (tab-separated).
# A claim this checkout already holds on N is printed again; one it holds on a
# closed issue is released first; its live reservation on N (create --next)
# becomes the claim. Exit 4: someone else holds or reserved N, or won the race
# to it; exit 1: this checkout holds another issue, or GitHub could not be
# asked.
gh_take_locked() {
  local n=${1:?usage: take N} ttl c_issue c_id c_name c_branch rc state issue all holder used w name branch stale id winner rid
  ttl=$(gh_ttl) || return 1
  if gh_claim_read; then
    gh_claim_held >/dev/null
    rc=$?
    [ "$rc" = 2 ] && return 1
    if [ "$rc" = 0 ]; then
      if [ "$c_issue" = "$n" ]; then
        printf '%s\t%s\n' "$c_name" "$c_branch"
        return 0
      fi
      # A merged pull request saying "Closes #N" closes N but leaves its claim.
      state=$(gh_api "repos/$THOPUS_GITHUB_REPO/issues/$c_issue" --jq .state) || return 1
      if [ "$state" != closed ]; then
        echo "github: this checkout holds #$c_issue as $c_name; release it (hack/lib/github.sh release) or take #$n from another worktree" >&2
        return 1
      fi
      gh_release finished >&2 || return 1
    fi
    rm -f "$GH_CLAIM_FILE"
  fi

  issue=$(gh_api "repos/$THOPUS_GITHUB_REPO/issues/$n") || return 1
  all=$(gh_comments "$n") || return 1
  # This checkout's live reservation on N (create --next), which it turns
  # into its claim.
  local q=(--arg m "$GH_CLAIM_MARKER" --argjson ttl "$ttl")
  rid=$(gh_next_read | jq -r --argjson n "$n" '[.[] | select(.issue == $n) | .id] | last // empty')
  [ -z "$rid" ] || rid=$(jq -r "${q[@]}" --arg rid "$rid" "$GH_CLAIM_JQ"'
    [.[] | select((.id | tostring) == $rid and reserved and live) | .id] | first // empty' <<<"$all")
  q+=(--arg rid "$rid")

  # 1. Someone else holds it, or reserved it.
  holder=$(jq -r "${q[@]}" "$GH_CLAIM_JQ"'
    [.[] | select(live and (.id | tostring) != $rid)] | first // empty
    | "\(cname) on host \(cfield("host")), heartbeat \(age)"' <<<"$all")
  if [ -n "$holder" ]; then
    echo "github: #$n is claimed by $holder" >&2
    return 4
  fi

  # The next unused name, and the branch of the newest claim (else a new one).
  used=$(jq -r "${q[@]}" "$GH_CLAIM_JQ"'.[] | select(claim and (reserved | not)) | cname' <<<"$all")
  name=
  for w in "${GH_NAMES[@]}"; do
    grep -qxF -- "$w-$n" <<<"$used" || { name=$w-$n; break; }
  done
  [ -n "$name" ] || name=agent$(($(grep -c . <<<"$used") + 1))-$n
  branch=$(jq -r "${q[@]}" "$GH_CLAIM_JQ"'
    [.[] | select(claim) | cfield("branch") | select(. != "")] | last // empty' <<<"$all")
  [ -n "$branch" ] || branch=$(gh_branch_name <<<"$issue")

  # 2. Expire the claims and reservations past the TTL. Each keeps the host it
  # was held on, so whoever reads it knows which device's sessions stopped.
  while IFS=$'\t' read -r id w host stale; do
    [ -n "$id" ] || continue
    if [ "$stale" = reserved ]; then
      gh_edit_comment "$id" "$(printf '%s\n**%s**'"'"'s reservation expired, taken over by %s · host `%s`' \
        "$GH_CLAIM_MARKER" "$w" "$name" "$host")" || return 1
      continue
    fi
    gh_edit_comment "$id" "$(printf '%s\n**%s** expired, taken over by %s · host `%s` · branch `%s`' \
      "$GH_CLAIM_MARKER" "$w" "$name" "$host" "$stale")" || return 1
  done < <(jq -r "${q[@]}" "$GH_CLAIM_JQ"'
    .[] | select(claim and (held or reserved) and (fresh | not))
    | [.id, cname, (cfield("host") | select(. != "") // "unknown"), if reserved then "reserved" else cfield("branch") end]
    | @tsv' <<<"$all")

  # 3. Claim, wait, and keep it only if it is the oldest live claim. This
  # checkout's reservation becomes the claim: it is already the oldest.
  if [ -n "$rid" ]; then
    id=$rid
    gh_edit_comment "$id" "$(gh_claim_body "$name" "$branch")" || return 1
  else
    id=$(gh_claim_body "$name" "$branch" | jq -Rs '{body: .}' |
      gh_api --method POST "repos/$THOPUS_GITHUB_REPO/issues/$n/comments" --input - --jq .id) || return 1
  fi
  sleep "$GH_CLAIM_SETTLE"
  if ! all=$(gh_comments "$n"); then
    gh_api --method DELETE "repos/$THOPUS_GITHUB_REPO/issues/comments/$id" >/dev/null
    return 1
  fi
  winner=$(jq -r "${q[@]}" "$GH_CLAIM_JQ"'
    [.[] | select(live)] | min_by(.id) // empty | "\(.id)\t\(cname)"' <<<"$all")
  if [ "${winner%%$'\t'*}" != "$id" ]; then
    gh_api --method DELETE "repos/$THOPUS_GITHUB_REPO/issues/comments/$id" >/dev/null
    echo "github: #$n was claimed at the same time by ${winner#*$'\t'}, who won" >&2
    return 4
  fi

  # 4. The local half, and the status.
  mkdir -p "$GH_PENDING_DIR"
  [ -e "$GH_PENDING_DIR/.gitignore" ] || echo '*' >"$GH_PENDING_DIR/.gitignore"
  jq -n --argjson n "$n" --argjson id "$id" --arg name "$name" --arg branch "$branch" --argjson beat "$(gh_now)" \
    '{issue: $n, id: $id, name: $name, branch: $branch, beat: $beat}' >"$GH_CLAIM_FILE"
  gh_next_drop "$n" "$ttl"
  gh_set_status "$n" in-progress || echo "github: claimed #$n but could not label it status/in-progress" >&2
  printf '%s\t%s\n' "$name" "$branch"
}

# gh_label N LABEL...: add LABELs to N.
gh_label() {
  local n=${1:?usage: label N LABEL...}
  shift
  [ $# -gt 0 ] || { echo "usage: label N LABEL..." >&2; return 64; }
  jq -n '{labels: $ARGS.positional}' --args "$@" |
    gh_api --method POST "repos/$THOPUS_GITHUB_REPO/issues/$n/labels" --input - >/dev/null || return 1
  echo "labeled #$n: $*"
}

# gh_open_milestones: the open milestones as JSON objects, one per line, by due date.
gh_open_milestones() {
  local all
  all=$(gh_api --paginate "repos/$THOPUS_GITHUB_REPO/milestones?state=open&sort=due_on&direction=asc&per_page=100") || return 1
  jq -c '.[]' <<<"$all"
}

# gh_milestone N [TITLE]: set N's milestone to the open one titled TITLE, or clear it.
gh_milestone() {
  local n=${1:?usage: milestone N [TITLE]} title=${2:-} open num=null
  if [ -n "$title" ]; then
    open=$(gh_open_milestones) || return 1
    num=$(jq -r --arg t "$title" 'select(.title == $t) | .number' <<<"$open" | head -1)
    if [ -z "$num" ]; then
      echo "github: no open milestone is titled \"$title\"; open: $(jq -rs 'map(.title) | join(", ")' <<<"$open")" >&2
      return 1
    fi
  fi
  jq -n --argjson m "$num" '{milestone: $m}' |
    gh_api --method PATCH "repos/$THOPUS_GITHUB_REPO/issues/$n" --input - >/dev/null || return 1
  echo "milestone #$n: ${title:-cleared}"
}

# gh_milestones: the open milestones: TITLE OPEN CLOSED DUE, tab-separated.
gh_milestones() {
  local open
  open=$(gh_open_milestones) || return 1
  [ -z "$open" ] || jq -r '[.title, .open_issues, .closed_issues, ((.due_on // "")[:10])] | @tsv' <<<"$open"
}

# The cluster pool: the device runs THOPUS_CLUSTERS Kind clusters (default 2),
# thopus, thopus-2, ..., and its checkouts share them through leases. A
# deploy and its verification take a whole cluster (one operator Deployment,
# one set of cluster-scoped CRDs, a node that verifications stop), so a session
# leases one only around the steps that touch it, and the make targets in its
# checkout use that one (cluster name). Each cluster's lease is a JSON file in
# the git common dir, beside every checkout: {cluster, name, issue, worktree,
# beat}. It is live while its worktree exists and its beat is within
# THOPUS_LEASE_TTL; a stale one is taken over. A checkout holds at most one.
# THOPUS_CLUSTER_LEASE names the first cluster's file (the tests); the others sit
# beside it. A pool cluster that does not exist yet is created on its first
# lease (make cluster gitea seed; THOPUS_MAKE overrides make, KIND kind). A pool
# cluster belongs to nobody between leases: what an earlier session installed
# stays on it, so acquire --fresh deletes and recreates the cluster it leased
# (make cluster-delete, then as above), and never one another checkout holds.
# acquire --bare does the same and creates it with make cluster only: nothing
# installed, for a release's chart, which brings its own Gitea. A cluster made
# so is marked bare beside its lease, a mark that outlives the lease: a plain
# acquire prefers other clusters, and recreates a bare one it gets with Gitea
# and the seed, so it never hands out a bare cluster as a testenv one.
GH_LEASE_POLL=${GH_LEASE_POLL:-15} # seconds between tries while acquire waits
GH_POOL_FIRST=thopus

# gh_headless: exit 0 in the relay and its sessions (THOPUS_HEADLESS=1, set by
# hack/relay.sh and hack/relay-watch.sh). They hold no lease: acquire wants
# THOPUS_HUMAN_CLUSTER=1, which hack/lib/session-env.sh unsets there. So beat,
# release, handoff, close and the status swaps touch a lease only elsewhere,
# in a checkout a human may have leased one to, however they opted in.
gh_headless() { [ "${THOPUS_HEADLESS:-}" = 1 ]; }

# gh_pool: the pool's cluster names, one per line.
gh_pool() {
  local n=${THOPUS_CLUSTERS:-2} k
  [[ $n =~ ^[1-9][0-9]{0,1}$ ]] || { echo "github: THOPUS_CLUSTERS must be a number from 1 to 99, not '$n'" >&2; return 64; }
  echo "$GH_POOL_FIRST"
  for ((k = 2; k <= n; k++)); do echo "$GH_POOL_FIRST-$k"; done
}

# gh_lease_base: the first cluster's lease file; the lock sits beside it.
gh_lease_base() {
  local dir
  [ -z "${THOPUS_CLUSTER_LEASE:-}" ] || { echo "$THOPUS_CLUSTER_LEASE"; return; }
  dir=$(git -C "$GH_LIB_ROOT" rev-parse --path-format=absolute --git-common-dir 2>/dev/null) || dir=$GH_PENDING_DIR
  echo "$dir/c4-cluster.lease"
}

# gh_lease_file NAME: the path of cluster NAME's lease.
gh_lease_file() {
  local base
  base=$(gh_lease_base)
  case ${1:?usage: gh_lease_file NAME} in
    "$GH_POOL_FIRST") echo "$base" ;;
    *) echo "${base%.lease}-$1.lease" ;;
  esac
}

# gh_bare_file NAME: the mark that cluster NAME was created bare (acquire
# --bare), beside its lease; it outlives the lease.
gh_bare_file() { local f; f=$(gh_lease_file "${1:?usage: gh_bare_file NAME}"); echo "${f%.lease}.bare"; }

# gh_bare NAME: exit 0 when cluster NAME is marked bare.
gh_bare() { [ -e "$(gh_bare_file "$1")" ]; }

# gh_lease_names: the clusters that have a lease file, live or not, one per line.
gh_lease_names() {
  local base f
  base=$(gh_lease_base)
  [ ! -s "$base" ] || echo "$GH_POOL_FIRST"
  for f in "${base%.lease}"-*.lease; do
    [ -s "$f" ] || continue
    f=${f##*/}
    f=${f#"$(basename "${base%.lease}")-"}
    echo "${f%.lease}"
  done
}

# gh_checkout: this checkout's root, the worktree a lease names (the relay's
# workers set GH_PENDING_DIR to their worktree's .relay).
gh_checkout() { realpath -m "$GH_PENDING_DIR/.."; }

# gh_lease_read NAME: set l_name, l_issue, l_wt and l_beat from cluster NAME's
# lease, live or not. Exit 1: there is none.
gh_lease_read() {
  local f
  f=$(gh_lease_file "$1")
  [ -s "$f" ] || return 1
  IFS=$'\x1f' read -r l_name l_issue l_wt l_beat < <(jq -r \
    '[.name // "", (.issue // "" | tostring), .worktree // "", (.beat // 0 | tostring)] | join("\u001f")' "$f" 2>/dev/null)
  [ -n "$l_wt" ]
}

# gh_lease_live NAME: gh_lease_read, and exit 1 unless the lease is live. A bad
# THOPUS_LEASE_TTL counts as live: better wait than deploy over another session.
gh_lease_live() {
  local ttl
  gh_lease_read "$1" && [ -d "$l_wt" ] || return 1
  ttl=$(gh_ttl 2>/dev/null) || return 0
  [ $(($(gh_now) - ${l_beat:-0})) -lt "$ttl" ]
}

# gh_lease_mine: exit 0 when the lease read names this checkout.
gh_lease_mine() { [ "$(realpath -m "$l_wt")" = "$(gh_checkout)" ]; }

# gh_lease_desc: the lease read, as "otter-23 (#23, PATH), heartbeat 5m ago".
gh_lease_desc() {
  echo "$l_name (${l_issue:+#$l_issue, }$l_wt), heartbeat $((($(gh_now) - ${l_beat:-0}) / 60))m ago"
}

# gh_lease_name: the cluster whose lease names this checkout, live or not.
# Exit 1: this checkout holds none.
gh_lease_name() {
  local c l_name l_issue l_wt l_beat
  for c in $(gh_lease_names); do
    gh_lease_read "$c" && gh_lease_mine && { echo "$c"; return 0; }
  done
  return 1
}

# gh_lease_holder NAME: the checkout other than this one that holds a live
# lease on cluster NAME, as gh_lease_desc prints it. Exit 1: none does.
gh_lease_holder() {
  local l_name l_issue l_wt l_beat
  gh_lease_live "${1:?usage: gh_lease_holder NAME}" && ! gh_lease_mine || return 1
  gh_lease_desc
}

# gh_lease_locked CMD ARGS...: run CMD under the leases' lock, so acquires,
# releases and beats in different checkouts don't interleave. Not the device
# lock: take holds that while it releases a claim, and so the lease.
gh_lease_locked() {
  local fd rc
  exec {fd}>>"$(gh_lease_base).lock"
  flock -w 30 "$fd" || { echo "github: waited 30s for the cluster leases' lock" >&2; exec {fd}>&-; return 2; }
  "$@"
  rc=$?
  exec {fd}>&-
  return $rc
}

# gh_kind_clusters: the Kind clusters that exist on this device, one per line.
gh_kind_clusters() { "${KIND:-kind}" get clusters 2>/dev/null; }

# gh_kind_exists NAME: the Kind cluster NAME exists. It reads the whole list
# first: grep -q on kind's pipe can exit while kind still writes, and
# pipefail turns its SIGPIPE into a "no".
gh_kind_exists() {
  local list
  list=$(gh_kind_clusters)
  grep -qxF -- "$1" <<<"$list"
}

# gh_lease_take [FRESH]: lease a pool cluster to this checkout and print its
# name: the one it already holds, else a free one that exists and is not
# marked bare, else one that does not exist yet, else the first free one; with
# FRESH set, a free one that does not exist yet, else the first free one. With every cluster held by
# other checkouts, print them and exit 1. Run under gh_lease_locked.
gh_lease_take() {
  local fresh=${1:-} pool c f pick= free=() held=() exist name= issue= c_issue c_id c_name c_branch l_name l_issue l_wt l_beat
  pool=$(gh_pool) || return 64
  # The cluster this checkout holds, while it is still in the pool (THOPUS_CLUSTERS may have shrunk).
  pick=$(gh_lease_name) && grep -qxF -- "$pick" <<<"$pool" || pick=
  if [ -z "$pick" ]; then
    [ -z "$(gh_lease_name)" ] || gh_lease_release_locked >/dev/null
    for c in $pool; do
      if gh_lease_live "$c"; then held+=("$c: $(gh_lease_desc)"); else free+=("$c"); fi
    done
    if [ ${#free[@]} -eq 0 ]; then
      f=$(printf '%s; ' "${held[@]}")
      echo "${f%; }"
      return 1
    fi
    exist=$(gh_kind_clusters)
    for c in "${free[@]}"; do
      if grep -qxF -- "$c" <<<"$exist"; then [ -n "$fresh" ] || gh_bare "$c" || { pick=$c; break; }; else [ -z "$fresh" ] || { pick=$c; break; }; fi
    done
    if [ -z "$pick$fresh" ]; then
      for c in "${free[@]}"; do grep -qxF -- "$c" <<<"$exist" || { pick=$c; break; }; done
    fi
    pick=${pick:-${free[0]}}
  fi
  if gh_claim_read; then name=$c_name issue=$c_issue; fi
  f=$(gh_lease_file "$pick")
  jq -n --arg c "$pick" --arg name "${name:-${USER:-$(id -un)}}" --arg issue "$issue" --arg wt "$(gh_checkout)" \
    --argjson beat "$(gh_now)" '{cluster: $c, name: $name, issue: ($issue | tonumber? // null), worktree: $wt, beat: $beat}' \
    >"$f.$$" && mv "$f.$$" "$f" && echo "$pick"
}

# gh_lease_acquire [--wait DURATION] [--fresh] [--bare]: lease a pool cluster
# to this checkout, waiting up to DURATION (default 30m) while other checkouts
# hold every one; create it if it does not exist yet. --fresh prefers one that
# does not exist yet, and deletes and recreates the leased one if it does.
# --bare implies --fresh and creates it without Gitea and the seed, and marks
# it bare. Without either, a newly leased cluster marked bare is recreated with
# them; one this checkout already held is kept, with a warning. Prints
# the cluster's name on stdout, the rest on stderr. Exit 4 naming the holders
# when the wait runs out. Exit 5 without THOPUS_HUMAN_CLUSTER=1: only a human
# runs Kind; agents never lease a cluster.
gh_lease_acquire() {
  local wait=30m secs t0 out said= fresh= bare= held= l_name l_issue l_wt l_beat
  if [ "${THOPUS_HUMAN_CLUSTER:-}" != 1 ]; then
    echo "github: cluster acquire is for a human only: set THOPUS_HUMAN_CLUSTER=1 to run Kind yourself. Agents never lease a cluster; make check (Go tests, validate-yaml, envtest) is the gate" >&2
    return 5
  fi
  while [ $# -gt 0 ]; do
    case $1 in
      --wait) wait=${2:-}; shift 2 || shift ;;
      --wait=*) wait=${1#*=}; shift ;;
      --fresh) fresh=1; shift ;;
      --bare) fresh=1 bare=1; shift ;;
      *) echo "usage: cluster acquire [--wait DURATION] [--fresh] [--bare]" >&2; return 64 ;;
    esac
  done
  secs=$(gh_seconds "$wait" --wait) || return 64
  gh_ttl >/dev/null || return 64
  gh_pool >/dev/null || return 64
  held=$(gh_lease_name) || held=
  t0=$(date +%s)
  while ! out=$(gh_lease_locked gh_lease_take $fresh); do
    [ -n "$out" ] || return 1
    if [ $(($(date +%s) - t0)) -ge "$secs" ]; then
      echo "github: every Kind cluster in the pool is in use ($out). Land what needs no cluster and hand off with only the cluster steps left" >&2
      return 4
    fi
    [ -n "$said" ] || echo "github: every Kind cluster in the pool is leased ($out); waiting up to $wait" >&2
    said=1
    sleep "$GH_LEASE_POLL"
  done
  if [ -z "$fresh" ] && gh_bare "$out" && gh_kind_exists "$out"; then
    if [ "$out" = "$held" ]; then
      echo "github: Kind cluster $out, which this checkout already leased, was created bare (acquire --bare): no testenv Gitea or seed. Kept as it is; acquire --fresh makes it a testenv one" >&2
    else
      echo "github: Kind cluster $out was created bare (acquire --bare), with no testenv Gitea or seed, and is the only free one; recreating it as a testenv one" >&2
      fresh=1
    fi
  fi
  if [ -n "$fresh" ] && gh_kind_exists "$out"; then
    # Only the cluster this checkout's lease names, checked once more.
    if ! gh_lease_read "$out" || ! gh_lease_mine; then
      echo "github: the lease on Kind cluster $out no longer names this checkout; not deleting it" >&2
      return 1
    fi
    echo "github: --fresh: deleting Kind cluster $out, which this checkout now leases (no other checkout holds it), to create it again (make cluster-delete KIND_CLUSTER=$out)" >&2
    if ! "${THOPUS_MAKE:-make}" -C "$GH_LIB_ROOT" cluster-delete "KIND_CLUSTER=$out" >&2; then
      gh_lease_release >/dev/null
      echo "github: could not delete Kind cluster $out; released its lease" >&2
      return 1
    fi
    rm -f "$(gh_bare_file "$out")"
  fi
  if [ -n "$bare" ] && ! gh_kind_exists "$out"; then
    echo "github: --bare: creating Kind cluster $out with nothing installed (make cluster KIND_CLUSTER=$out)" >&2
    if ! "${THOPUS_MAKE:-make}" -C "$GH_LIB_ROOT" cluster "KIND_CLUSTER=$out" >&2; then
      gh_lease_release >/dev/null
      echo "github: could not create Kind cluster $out; released its lease" >&2
      return 1
    fi
    : >"$(gh_bare_file "$out")"
  elif ! gh_kind_exists "$out"; then
    echo "github: Kind cluster $out does not exist yet; creating it with Gitea and the seeded templates (make cluster gitea seed KIND_CLUSTER=$out)" >&2
    rm -f "$(gh_bare_file "$out")"
    if ! "${THOPUS_MAKE:-make}" -C "$GH_LIB_ROOT" cluster gitea seed "KIND_CLUSTER=$out" >&2; then
      gh_lease_release >/dev/null
      echo "github: could not create Kind cluster $out; released its lease" >&2
      return 1
    fi
  fi
  gh_lease_read "$out"
  echo "github: Kind cluster $out is leased to $(gh_lease_desc). make in this checkout uses it; kubectl needs --context kind-$out. Release it when verification is done (hack/lib/github.sh cluster release)" >&2
  echo "$out"
}

# gh_lease_release: drop this checkout's lease, live or stale; other
# checkouts' are left alone.
gh_lease_release() { gh_lease_locked gh_lease_release_locked; }

# gh_lease_release_for N: drop this checkout's lease if it works on N: its
# claim is on N, or its lease was taken for N. Marking, handing off or closing
# another issue leaves the lease alone.
gh_lease_release_for() {
  local c c_issue c_id c_name c_branch l_name l_issue l_wt l_beat
  if ! { gh_claim_read && [ "$c_issue" = "$1" ]; }; then
    c=$(gh_lease_name) && gh_lease_read "$c" && [ "$l_issue" = "$1" ] || return 0
  fi
  gh_lease_release
}

gh_lease_release_locked() {
  local c l_name l_issue l_wt l_beat
  c=$(gh_lease_name) || return 0
  gh_lease_read "$c"
  rm -f "$(gh_lease_file "$c")"
  echo "released Kind cluster $c ($l_name${l_issue:+, #$l_issue})"
}

# gh_lease_beat: refresh this checkout's lease, at most every GH_BEAT_EVERY seconds.
gh_lease_beat() {
  local c l_name l_issue l_wt l_beat
  c=$(gh_lease_name) || return 0
  gh_lease_read "$c"
  [ $(($(gh_now) - ${l_beat:-0})) -ge "$GH_BEAT_EVERY" ] || return 0
  gh_lease_locked gh_lease_beat_locked
}

gh_lease_beat_locked() {
  local c f
  c=$(gh_lease_name) || return 0
  f=$(gh_lease_file "$c")
  jq --argjson t "$(gh_now)" '.beat = $t' "$f" >"$f.$$" && mv "$f.$$" "$f"
}

# gh_lease_pool: each pool cluster and whether it is leased, free or not
# created yet, and whether it was created bare.
gh_lease_pool() {
  local c pool exist b l_name l_issue l_wt l_beat
  pool=$(gh_pool) || return 64
  exist=$(gh_kind_clusters)
  for c in $pool; do
    b=
    if grep -qxF -- "$c" <<<"$exist" && gh_bare "$c"; then b=", bare (acquire --bare: no testenv Gitea or seed)"; fi
    if gh_lease_live "$c"; then
      echo "$c: leased to $(gh_lease_desc)$(gh_lease_mine && echo ' (this checkout)')$b"
    elif [ -n "$b" ]; then
      echo "$c: free$b; a plain acquire takes it last and recreates it"
    elif grep -qxF -- "$c" <<<"$exist"; then
      echo "$c: free"
    else
      echo "$c: free, not created yet (its first lease creates it)"
    fi
  done
}

# gh_cluster acquire [--wait DURATION] [--fresh] [--bare] | release | name | holder [NAME] | pool:
# the cluster pool. name prints the cluster this checkout's make targets use:
# its lease's, else thopus. holder prints the live leases, or NAME's; exit
# 1 when there is none.
gh_cluster() {
  local c found= l_name l_issue l_wt l_beat
  case ${1:-} in
    acquire) shift; gh_lease_acquire "$@" ;;
    release) gh_lease_release ;;
    name) gh_lease_name || echo "$GH_POOL_FIRST" ;;
    pool) gh_lease_pool ;;
    holder)
      for c in ${2:-$(gh_lease_names)}; do
        gh_lease_live "$c" || continue
        echo "$c: $(gh_lease_desc)$(gh_lease_mine && echo ' (this checkout)')"
        found=1
      done
      [ -n "$found" ]
      ;;
    *) echo "usage: cluster acquire [--wait DURATION] [--fresh] [--bare] | release | name | holder [NAME] | pool" >&2; return 64 ;;
  esac
}

# gh_release [REASON]: release this checkout's claim, and its cluster lease
# (gh_headless); the claim's comment then says "**NAME** released this issue:
# REASON" and keeps the host it was held on. Without a claim there is nothing
# more to do.
gh_release() {
  local reason=${1:-released} c_issue c_id c_name c_branch rc c host
  if ! gh_headless; then gh_lease_release; fi
  gh_claim_read || return 0
  c=$(gh_claim_held)
  rc=$?
  [ "$rc" = 2 ] && return 1
  if [ "$rc" = 0 ]; then
    host=$(jq -r --arg m "$GH_CLAIM_MARKER" --argjson ttl 0 "$GH_CLAIM_JQ"'cfield("host")' <<<"$c")
    gh_edit_comment "$c_id" "$(printf '%s\n**%s** released this issue: %s · host `%s` · branch `%s`' \
      "$GH_CLAIM_MARKER" "$c_name" "$reason" "${host:-${THOPUS_HOST:-$(hostname)}}" "$c_branch")" || return 1
    echo "released #$c_issue ($c_name): $reason"
  else
    echo "github: $c_name's claim on #$c_issue was already released or taken over" >&2
  fi
  rm -f "$GH_CLAIM_FILE"
}

# gh_release_for N REASON: release this checkout's claim if it is on N. A
# failure only warns: the claim then expires after THOPUS_LEASE_TTL.
gh_release_for() {
  local c_issue c_id c_name c_branch
  gh_claim_read && [ "$c_issue" = "$1" ] || return 0
  gh_release "$2" >/dev/null ||
    echo "github: could not release the claim on #$1; it expires after $THOPUS_LEASE_TTL" >&2
}

# gh_beat: refresh this checkout's claim heartbeat, and its cluster lease
# (gh_headless), at most every GH_BEAT_EVERY seconds. GitHub errors are
# ignored until the next beat. Exit 2: the claim was taken over, with what to
# do on stderr. In an agent sandbox (IS_SANDBOX=1, hack/agent/Dockerfile)
# there is no claim and no lease: it does nothing, exit 0 (#1894).
gh_beat() {
  local c_issue c_id c_name c_branch c rc last body
  [ "${IS_SANDBOX:-}" = 1 ] && return 0
  if ! gh_headless; then gh_lease_beat; fi
  gh_claim_read || return 0
  last=$(jq -r '.beat // 0' "$GH_CLAIM_FILE")
  [ $(($(gh_now) - last)) -ge "$GH_BEAT_EVERY" ] || return 0
  c=$(gh_claim_held 2>/dev/null)
  rc=$?
  [ "$rc" = 2 ] && return 0
  if [ "$rc" = 1 ]; then
    rm -f "$GH_CLAIM_FILE"
    cat >&2 <<EOF
github: $c_name no longer holds #$c_issue: another agent took it over (or it was released). Stop working on it:
push what you have to $c_branch-$c_name (git push origin HEAD:refs/heads/$c_branch-$c_name),
comment that branch on #$c_issue (hack/lib/github.sh comment $c_issue -), and stop.
EOF
    return 2
  fi
  body=$(jq -r .body <<<"$c" | sed "s/^Heartbeat: .*/Heartbeat: $(date -u +%Y-%m-%dT%H:%MZ)/")
  gh_edit_comment "$c_id" "$body" 2>/dev/null || return 0
  jq --argjson t "$(gh_now)" '.beat = $t' "$GH_CLAIM_FILE" >"$GH_CLAIM_FILE.tmp" &&
    mv "$GH_CLAIM_FILE.tmp" "$GH_CLAIM_FILE"
}

# gh_claims: the newest unreleased claim on each open issue, edited in the last
# 7 days, or its live reservation: ISSUE NAME live|stale|reserved HOST
# HEARTBEAT BRANCH, tab-separated.
gh_claims() {
  local ttl claims open
  ttl=$(gh_ttl) || return 1
  claims=$(gh_recent_claims $((7 * 86400))) || return 1
  open=$(gh_api --paginate --slurp "repos/$THOPUS_GITHUB_REPO/issues?state=open&per_page=100" |
    jq -c '[.[][].number]') || return 1
  jq -r --arg m "$GH_CLAIM_MARKER" --argjson ttl "$ttl" --argjson open "$open" "$GH_CLAIM_JQ"'
    [group_by(.issue)[] | max_by(.id) | select(.issue as $i | $open | any(. == $i)) | select(held or (reserved and fresh))]
    | sort_by(.issue)[]
    | ["#\(.issue)", cname, (if reserved then "reserved" elif fresh then "live" else "stale" end), cfield("host"), "heartbeat \(age)", cfield("branch")]
    | @tsv' <<<"$claims"
}

# gh_branch_progress BRANCH: the newest commit on origin's BRANCH and its
# BRANCH-* takeover branches, as EPOCH REF (tab-separated); nothing when there
# is none. Exit 1: GitHub could not be asked.
gh_branch_progress() {
  local refs ref sha d best=0 bref=
  refs=$(gh_api "repos/$THOPUS_GITHUB_REPO/git/matching-refs/heads/$1" --jq '.[] | [.ref, .object.sha] | @tsv') || return 1
  while IFS=$'\t' read -r ref sha; do
    [ -n "$sha" ] || continue
    ref=${ref#refs/heads/}
    [ "$ref" = "$1" ] || [[ $ref == "$1"-* ]] || continue
    d=$(gh_api "repos/$THOPUS_GITHUB_REPO/commits/$sha" --jq .commit.committer.date) || return 1
    d=$(date -d "$d" +%s 2>/dev/null) || continue
    [ "$d" -le "$best" ] || { best=$d; bref=$ref; }
  done <<<"$refs"
  [ "$best" = 0 ] || printf '%s\t%s\n' "$best" "$bref"
}

# gh_stale_since ALL AT: whether the comments ALL hold a stale-claim marker
# posted at or after epoch AT (this stale stretch was flagged); prints the
# oldest such comment's id.
gh_stale_since() {
  jq -er --arg m "$GH_STALE_MARKER" --argjson at "$2" '
    [.[] | select((.body | sub("^\\s+"; "") | startswith($m)) and (.created_at | fromdateiso8601) >= $at)]
    | min_by(.id) // empty | .id' <<<"$1"
}

# gh_stale [--apply]: the live, held claims on open status/in-progress issues
# with no progress for THOPUS_CLAIM_STALE (2h; 0 turns it off), one line each.
# Progress is the newest of the claim's start, a handoff comment and a commit
# on origin's claim branch or a <branch>-* takeover branch; heartbeats don't
# count. A live heartbeat means the work may go on, so the claim is left
# alone: --apply escalates the issue (status/needs-maintainer) with one comment
# marked <!-- c4-claim-stale --> for the maintainer to decide. A stretch with a
# marker since its last progress is not flagged again; two watches flagging
# at once keep the older comment. Exit 2: GitHub could not be asked.
gh_stale() {
  local apply=false ttl stale now claims issues rows rc=0 n name host branch start beat all at what h bp line id first
  case ${1:-} in
    --apply) apply=true ;;
    '') ;;
    *) echo "usage: hack/lib/github.sh stale [--apply]" >&2; return 1 ;;
  esac
  ttl=$(gh_ttl) || return 2
  stale=$(gh_seconds "$THOPUS_CLAIM_STALE" THOPUS_CLAIM_STALE) || return 2
  [ "$stale" -gt 0 ] || return 0
  now=$(gh_now)
  claims=$(gh_recent_claims "$ttl") || return 2
  issues=$(gh_open_issues) || return 2
  rows=$(jq -r --arg m "$GH_CLAIM_MARKER" --argjson ttl "$ttl" --argjson stale "$stale" \
    --slurpfile issues <(printf '%s' "$issues") "$GH_CLAIM_JQ"'
    [$issues[0][] | select(any(.labels[]; .name == "status/in-progress")) | .number] as $prog
    | group_by(.issue)[] | max_by(.id)
    | select(held and fresh and (.issue as $i | $prog | any(. == $i)))
    | (.created_at | fromdateiso8601) as $start
    | select($start <= now - $stale)
    | [.issue, cname, (cfield("host") | select(. != "") // "unknown"), cfield("branch"), $start, (.updated_at | fromdateiso8601)]
    | @tsv' <<<"$claims") || return 2
  while IFS=$'\t' read -r n name host branch start beat; do
    [ -n "$n" ] || continue
    all=$(gh_comments "$n") || { rc=2; continue; }
    at=$start what="the claim's start"
    h=$(jq -r --arg m "$GH_HANDOFF_MARKER" '
      [.[] | select(.body | sub("^\\s+"; "") | startswith($m)) | .created_at | fromdateiso8601] | max // 0' <<<"$all")
    [ "$h" -le "$at" ] || { at=$h what="a handoff"; }
    if [ -n "$branch" ]; then
      bp=$(gh_branch_progress "$branch") || { rc=2; continue; }
      [ -z "$bp" ] || [ "${bp%%$'\t'*}" -le "$at" ] || { at=${bp%%$'\t'*} what="a commit on \`${bp#*$'\t'}\`"; }
    fi
    [ $((now - at)) -ge "$stale" ] || continue
    gh_stale_since "$all" "$at" >/dev/null && continue
    line="#$n: $name on host $host, no progress since $(date -u -d "@$at" +%Y-%m-%dT%H:%MZ) ($what), heartbeat $(((now - beat) / 60))m ago, branch ${branch:-none}"
    if ! $apply; then echo "$line"; continue; fi
    # Another device's watch may have flagged it since the first read.
    all=$(gh_comments "$n") || { rc=2; continue; }
    gh_stale_since "$all" "$at" >/dev/null && continue
    id=$(printf '%s\n%s\n\n%s\n' "$GH_STALE_MARKER" \
      "**Stale claim.** **$name** on host \`$host\` holds this issue with a live heartbeat ($(((now - beat) / 60))m ago) but no progress for $(((now - at) / 60))m: the last was $what at $(date -u -d "@$at" +%Y-%m-%dT%H:%MZ). Branch \`${branch:-none}\`." \
      "Maintainer: decide the next step (the maintainer skill's stale claims): ask the holder, release the claim and ready the issue, or leave it with a new deadline. The claim is left as it is." |
      jq -Rs '{body: .}' | gh_api --method POST "repos/$THOPUS_GITHUB_REPO/issues/$n/comments" --input - --jq .id) || { rc=2; continue; }
    sleep "$GH_CLAIM_SETTLE"
    if all=$(gh_comments "$n") && first=$(gh_stale_since "$all" "$at") && [ "$first" != "$id" ]; then
      gh_api --method DELETE "repos/$THOPUS_GITHUB_REPO/issues/comments/$id" >/dev/null
      continue
    fi
    gh_set_status "$n" needs-maintainer || { rc=2; continue; }
    echo "$line: escalated"
  done <<<"$rows"
  return $rc
}

# gh_handoff N FILE: post FILE as N's handoff comment, the marker line first,
# and drop this checkout's cluster lease (gh_headless) if it works on N. If GitHub can't be reached, keep the text in .relay/pending-handoff-N.md and
# exit 3; gh_flush posts it later. A newer handoff replaces an unposted older
# one: each handoff is a full snapshot.
gh_handoff() {
  local n=${1:?usage: handoff N FILE} body pending url
  body=$(gh_read "${2:--}") || return 1
  [ -n "$body" ] || { echo "github: empty handoff" >&2; return 1; }
  [ "$(head -1 <<<"$body")" = "$GH_HANDOFF_MARKER" ] || body="$GH_HANDOFF_MARKER"$'\n'"$body"
  pending="$GH_PENDING_DIR/pending-handoff-$n.md"
  if ! gh_headless; then gh_lease_release_for "$n" >&2; fi
  if url=$(printf '%s\n' "$body" | gh_comment "$n" -); then
    rm -f "$pending"
    echo "$url"
    gh_release_for "$n" "handed off"
    return 0
  fi
  mkdir -p "$GH_PENDING_DIR"
  [ -e "$GH_PENDING_DIR/.gitignore" ] || echo '*' >"$GH_PENDING_DIR/.gitignore"
  printf '%s\n' "$body" >"$pending"
  echo "github: could not post the handoff; kept it in $pending for the next session (hack/lib/github.sh flush)" >&2
  return 3
}

# gh_flush: post every handoff kept in .relay/, printing each comment's URL,
# and release this checkout's claim on its issue as gh_handoff would have;
# exit 1 if any is still there.
gh_flush() {
  local f n url held rc=0
  for f in "$GH_PENDING_DIR"/pending-handoff-*.md; do
    [ -e "$f" ] || continue
    n=${f##*/pending-handoff-}
    n=${n%.md}
    if url=$(gh_comment "$n" "$f"); then
      rm -f "$f"
      echo "posted the pending handoff on #$n: $url"
      held=$(jq -r .issue "$GH_CLAIM_FILE" 2>/dev/null)
      gh_release_for "$n" "handed off"
      [ "$held" != "$n" ] || [ -e "$GH_CLAIM_FILE" ] || echo "released #$n: handed off"
    else
      echo "github: still could not post $f" >&2
      rc=1
    fi
  done
  return $rc
}

# gh_closing_refs [--leading]: the issues the text on stdin closes, one number
# per line: a GitHub closing keyword (close[sd], fix(e[sd]), resolve[sd], any
# case, an optional colon) before #N, OWNER/REPO#N or the issue's URL, of this
# repository. A pull request body, or a commit message that reaches main,
# saying one closes N at merge, wherever the words sit, prose included. With
# --leading, only the keywords that start a line (Closes #N on its own line).
# The one closing-keyword matcher: merge, closes-check and close-guard use it.
gh_closing_refs() {
  local m ref repo before='(^|[^[:alnum:]_])'
  [ "${1:-}" != --leading ] || before='^[[:space:]]*'
  grep -oiE "$before"'(close[sd]?|fix(e[sd])?|resolve[sd]?):?[[:space:]]+(https?://github\.com/[[:alnum:]_.-]+/[[:alnum:]_.-]+/issues/[0-9]+|([[:alnum:]_.-]+/[[:alnum:]_.-]+)?#[0-9]+)' |
    while IFS= read -r m; do
      ref=${m##*[[:space:]]}
      if [[ $ref =~ github\.com/([^/]+/[^/]+)/issues/([0-9]+)$ ]]; then
        repo=${BASH_REMATCH[1]} ref=${BASH_REMATCH[2]}
      else
        repo=${ref%#*} ref=${ref##*#}
      fi
      [ -z "$repo" ] || [ "${repo,,}" = "${THOPUS_GITHUB_REPO,,}" ] || continue
      echo "$ref"
    done
}

# gh_closing_line N: the first line of the text on stdin that closes N
# (gh_closing_refs), trimmed; nothing when none does.
gh_closing_line() {
  local line
  while IFS= read -r line; do
    grep -qxF -- "$1" <<<"$(gh_closing_refs <<<"$line")" && { sed -E 's/^[[:space:]]+|[[:space:]]+$//g' <<<"$line"; return; }
  done
}

# gh_steps N [SKIP...]: N's steps, the "Depends on #S" lines of its body, one
# per line as S<TAB>STATE<TAB>LINE, STATE being S's (open or closed), or
# closing for a SKIP, which GitHub is not asked about.
gh_steps() {
  local n=$1 body line s state
  shift
  body=$(gh_api "repos/$THOPUS_GITHUB_REPO/issues/$n" --jq '.body // ""') || return 1
  while IFS= read -r line; do
    line=$(sed -E 's/^[[:space:]]+|[[:space:]]+$//g' <<<"$line")
    for s in $(grep -oiE 'depends on #[0-9]+' <<<"$line" | grep -oE '[0-9]+'); do
      if [[ " $* " == *" $s "* ]]; then
        state=closing
      else
        state=$(gh_api "repos/$THOPUS_GITHUB_REPO/issues/$s" --jq .state) || return 1
      fi
      printf '%s\t%s\t%s\n' "$s" "$state" "$line"
    done
  done < <(grep -iE 'depends on #[0-9]+' <<<"$body" | tr -d '\r')
  return 0
}

# gh_closes_check FILE [BODY]: refuse a pull request body or commit message
# (FILE, or - for stdin) that would close the parent of a plan too early: a
# closing keyword for an issue with a "Depends on #S" step still open, or for
# one the same text names with Refs #N while it has no steps yet (a plan's
# pull request, whose steps are filed after it merges). Steps the same text
# closes count as closed, so a last step's Closes #S and Closes #N passes.
# When FILE holds a whole pull request (title, body and commit messages), BODY
# is its body: a pull request's intent is its body, so only BODY's Refs #N
# make it a plan's; a commit's Refs #N closes nothing (#1200). Its commits'
# closing keywords still count.
# Each refusal names the line, on stderr. Exit 1: refused; 2: GitHub could
# not be asked. Text without a closing keyword never asks GitHub.
gh_closes_check() {
  local text refs closes line n s state dline rc=0 said="the same text says"
  text=$(gh_read "${1:--}") || return 2
  closes=$(gh_closing_refs <<<"$text" | sort -nu)
  [ -n "$closes" ] || return 0
  [ $# -lt 2 ] || said="the pull request's body says"
  refs=$(grep -oiE '(^|[^[:alnum:]_])refs:?[[:space:]]+#[0-9]+([[:space:]]*(,|and)[[:space:]]*#[0-9]+)*' <<<"${2-$text}" |
    grep -oE '#[0-9]+' | tr -d '#' | sort -nu)
  local -A steps=()
  for n in $closes; do
    # shellcheck disable=SC2086 # one SKIP per closed issue
    steps[$n]=$(gh_steps "$n" $closes) || return 2
  done
  while IFS= read -r line; do
    for n in $(gh_closing_refs <<<"$line" | sort -nu); do
      line=$(sed -E 's/^[[:space:]]+|[[:space:]]+$//g' <<<"$line")
      if [ -z "${steps[$n]}" ] && grep -qxF -- "$n" <<<"$refs"; then
        echo "github: refused: \"$line\" closes #$n at merge, and $said Refs #$n. A plan's pull request only refers to its parent: reword the line so no close, fix or resolve word sits before #$n (in a pushed commit: the handoff skill, Plan only). If this finishes #$n, which has no plan, drop the Refs #$n and keep the Closes #$n: Refs #$n is only a plan's word." >&2
        rc=1
        continue
      fi
      while IFS=$'\t' read -r s state dline; do
        [ "$state" = open ] || continue
        echo "github: refused: \"$line\" closes #$n at merge, but its step #$s is open (\"$dline\" in #$n's body). The parent of a plan closes itself when its last step closes." >&2
        rc=1
      done <<<"${steps[$n]}"
    done
  done <<<"$text"
  return $rc
}

# gh_pr_text PR: what merging pull request PR puts on main that can close an
# issue: its title (the merge commit's), body and commit messages.
gh_pr_text() {
  local pr=${1:?usage: pr-check PR}
  gh_api "repos/$THOPUS_GITHUB_REPO/pulls/$pr" --jq '.title, (.body // "")' || return 1
  gh_api --paginate "repos/$THOPUS_GITHUB_REPO/pulls/$pr/commits?per_page=100" --jq '.[].commit.message' || return 1
}

# gh_pr_body PR: pull request PR's body, whose Refs #N alone make it a plan's.
gh_pr_body() {
  gh_api "repos/$THOPUS_GITHUB_REPO/pulls/${1:?usage: pr-check PR}" --jq '.body // ""'
}

# gh_pr_check PR: gh_closes_check over pull request PR's title, body and
# commits, its Refs #N read from the body alone.
gh_pr_check() {
  local text body
  text=$(gh_pr_text "$@") || return 2
  body=$(gh_pr_body "$@") || return 2
  gh_closes_check - "$body" <<<"$text"
}

# gh_close_check N [SKIP...]: refuse closing N by hand while a "Depends on
# #S" step of its body is open, naming each step on stderr: the parent of a
# plan closes itself when its last step closes, never by hand. A SKIP is an
# issue the same command closes, counted as closed (gh_steps). close,
# duplicate and close-guard ask it. Exit 1: refused; 2: GitHub could not be
# asked.
gh_close_check() {
  local n=${1:?usage: close-check N [SKIP...]} steps s line
  steps=$(gh_steps "$@") || { echo "github: could not read #$n's steps from GitHub" >&2; return 2; }
  steps=$(awk -F'\t' '$2 == "open" { print $1 "\t" $3 }' <<<"$steps")
  [ -n "$steps" ] || return 0
  while IFS=$'\t' read -r s line; do
    echo "github: refused to close #$n: its step #$s is open (\"$line\" in #$n's body). The parent of a plan closes itself when its last step closes, never by hand." >&2
  done <<<"$steps"
  return 1
}

# gh_close N FILE: comment what landed, close N as completed, drop its status
# labels, then release the claim and the cluster lease (gh_headless) if they are on N. Closing comes first: if it fails, the claim stays live, so pick does
# not offer the open, in-progress issue again as abandoned work. A close that
# fails because a merged pull request's Closes #N already closed N (GitHub
# answers 422) still drops the labels and releases. Last, the plan parents
# whose last step N was close too (gh_parents); that failing is only said.
# An N whose body has a "Depends on #S" step still open is refused, naming
# it (gh_close_check).
gh_close() {
  local n=${1:?usage: close N FILE}
  gh_close_check "$n" || return 1
  gh_comment "$n" "${2:--}" || return 1
  if ! gh_api --method PATCH "repos/$THOPUS_GITHUB_REPO/issues/$n" \
    -f state=closed -f state_reason=completed --jq '"closed #\(.number)"'; then
    [ "$(gh_api "repos/$THOPUS_GITHUB_REPO/issues/$n" --jq .state 2>/dev/null)" = closed ] || return 1
    echo "#$n was already closed"
  fi
  gh_unstatus "$n" || echo "github: closed #$n but could not drop its status labels" >&2
  if ! gh_headless; then gh_lease_release_for "$n"; fi
  gh_release_for "$n" finished
  gh_parents --apply "$n" || echo "github: closed #$n but could not close the plan parents waiting on it (hack/lib/github.sh parents --apply)" >&2
}

# gh_merge PR: merge pull request PR with a merge commit, unless it would close
# an issue its body says Refs #N to. GitHub reads a closing keyword next to #N
# anywhere in the body or a commit message, prose included ("its PR closes
# #N"), so a plan's pull request would close its parent with the steps
# unbuilt. Refused (exit 1) when such a phrase is there or GraphQL's
# closingIssuesReferences lists N; the message names the line to reword.
# Only the body's Refs #N make it a plan's: a commit's Refs #N closes
# nothing, so a finishing pull request merges though a commit says it (#1200).
# Refused as well when it would close any issue that no line of the body or a
# commit message starts with Closes, Fixes or Resolves #N for: a step's or a
# fix's prose ("its PR closes #9") closes #9 too, and the message names the line.
# Refused too when it would close an issue with a "Depends on #S" step still
# open (gh_closes_check), or GitHub can't be asked whether it would.
# Refused when it closes a kind/bug issue and changes no test file, unless its
# body says why on a line No test: <why> (gh_bugfix_check).
# Refused while another pull request holds the merge turn (gh_land), naming it.
# Refused last when its head doesn't contain its base's current commit: two
# pull requests that each pass make check alone can still fail together, so
# only a branch that has main merged in and passed make check merges (land
# does both in its turn). The merge is pinned to the head checked, so a push
# after the check refuses too.
# gh_merge PR HEAD (land's call, #1320): the head is HEAD, the commit land
# checked and pushed, not whatever GitHub shows at merge time; when GitHub's
# head differs (a push while land waited for its turn), refused, the two
# named, and nothing merges. Without HEAD, merge reads GitHub's head.
# gh_merge PR [HEAD [simple]]: merge PR, pinned to HEAD when given (#1320).
# With simple, land's simple path (#1524): the merge-turn refusal is skipped
# (nothing it merges can turn main red), every other one stays.
gh_merge() {
  local pr=${1:?usage: merge PR [HEAD]} checked=${2:-} simple=${3:-} view base head behind turn
  [[ $pr =~ ^[0-9]+$ ]] || { echo "github: merge takes a pull request number" >&2; return 1; }
  [ -z "$checked" ] || [[ $checked =~ ^[0-9a-f]{40}$ ]] || { echo "github: merge's head is a commit SHA, not $checked" >&2; return 1; }
  # Yolo mode (#1534): it merges at once; unknown (exit 2) takes the normal path.
  if gh_yolo status >/dev/null 2>&1; then gh_yolo_merge "$pr"; return; fi
  view=$(gh_merge_view "$pr") || return 1
  gh_merge_closes "$pr" "$view" || return 1
  # Nor may it fix a bug without a test.
  gh_bugfix_check "$pr" "$view" || return 1
  # Nor may it jump the merge queue: while another pull request holds the turn, only that one merges.
  turn=$( [ "$simple" = simple ] || gh_land_holder) || { echo "github: #$pr: could not ask GitHub who holds the merge turn; merge refused" >&2; return 1; }
  if [ -n "$turn" ] && [ "${turn%%$'\t'*}" != "$pr" ]; then
    echo "github: #$pr: it is #${turn%%$'\t'*}'s turn to merge (${turn#*$'\t'}); land with hack/lib/github.sh land $pr, which waits for its turn" >&2
    return 1
  fi
  # Nor may it be behind its base: the merged tree is one no make check ran on.
  base=$(jq -r '.baseRefName // "main"' <<<"$view")
  head=$(jq -r '.headRefOid // empty' <<<"$view")
  [ -n "$head" ] || { echo "github: #$pr: GitHub did not say its head commit; merge refused" >&2; return 1; }
  if [ -n "$checked" ] && [ "$head" != "$checked" ]; then
    echo "github: #$pr: the branch moved since the check (${checked:0:12} checked, GitHub's head is ${head:0:12}); land again" >&2
    return 1
  fi
  behind=$(gh_api "repos/$THOPUS_GITHUB_REPO/compare/$base...$head" --jq .behind_by) || {
    echo "github: #$pr: could not ask GitHub whether it is behind $base; merge refused" >&2; return 1; }
  if [ "$behind" != 0 ]; then
    echo "github: #$pr is $behind commit(s) behind $base: land it (hack/lib/github.sh land $pr), which merges $base in, runs make check and merges in its turn" >&2
    return 1
  fi
  gh_token || return 1
  gh pr merge "$pr" --repo "$THOPUS_GITHUB_REPO" --merge --match-head-commit "$head"
}

# gh_merge_view PR: pull request PR as merge reads it from GitHub's GraphQL
# API: body, base, head, closing references with their labels, files and
# commit messages.
gh_merge_view() {
  gh_api graphql -F owner="${THOPUS_GITHUB_REPO%/*}" -F name="${THOPUS_GITHUB_REPO#*/}" -F pr="$1" -f query='
    query($owner: String!, $name: String!, $pr: Int!) { repository(owner: $owner, name: $name) { pullRequest(number: $pr) {
      body baseRefName headRefOid closingIssuesReferences(first: 100) { nodes { number labels(first: 30) { nodes { name } } } }
      files(first: 100) { totalCount nodes { path changeType } } commits(last: 100) { nodes { commit { message } } } } } }' \
    --jq .data.repository.pullRequest
}

# gh_merge_closes PR VIEW: refuse (exit 1, saying why) pull request PR, as
# gh_merge_view read it into VIEW, when what it closes on merge is wrong: a
# Refs #N it would close, an issue it closes that no line starting with
# Closes, Fixes or Resolves names, or a plan's parent with a step still open
# (closes-check). These guard the issues' state, not the code, so yolo mode
# keeps them.
gh_merge_closes() {
  local pr=$1 view=$2 body text refs closing meant line n bad=
  body=$(jq -r '.body // ""' <<<"$view")
  text=$(jq -r '.body // "", (.commits.nodes[]?.commit.message)' <<<"$view")
  closing=$(jq -r '.closingIssuesReferences.nodes[]?.number' <<<"$view")
  refs=$(grep -oiE '\brefs:?[[:space:]]+#[0-9]+\b' <<<"$body" | grep -oE '[0-9]+$' | sort -un)
  for n in $refs; do
    line=$(gh_closing_line "$n" <<<"$text")
    if [ -n "$line" ]; then
      echo "github: #$pr says Refs #$n, but \"$line\" in it closes #$n on merge; reword it (no close, fix or resolve word before #$n)" >&2
      bad=1
    elif grep -qx "$n" <<<"$closing"; then
      echo "github: #$pr says Refs #$n, but GitHub would close #$n on merge (closingIssuesReferences); drop the link or the closing word before it" >&2
      bad=1
    fi
  done
  [ -z "$bad" ] || return 1
  # It closes only what a line starts with Closes, Fixes or Resolves #N names.
  meant=$(gh_closing_refs --leading <<<"$text" | sort -un)
  for n in $( { gh_closing_refs <<<"$text"; echo "$closing"; } | sort -un); do
    grep -qxF -- "$n" <<<"$meant" && continue
    line=$(gh_closing_line "$n" <<<"$text")
    if [ -n "$line" ]; then
      echo "github: #$pr would close #$n on merge: \"$line\" names it with a closing word, and no line starts with Closes #$n; reword it (no close, fix or resolve word before #$n), or put Closes #$n on its own line" >&2
    else
      echo "github: #$pr would close #$n on merge (closingIssuesReferences), and no line starts with Closes #$n; unlink #$n, or put Closes #$n on its own line" >&2
    fi
    bad=1
  done
  [ -z "$bad" ] || return 1
  # Nor may it close an issue with a Depends on step still open (closes-check).
  gh_closes_check - "$body" <<<"$text" || return 1
}

# gh_bugfix_check PR VIEW: refuse (exit 1, naming the rule and the issue) a
# pull request that closes a kind/bug issue but changes no test file
# (*_test.go, *_test.sh, *.test.ts or .tsx, and the UI's node tests,
# *.test.mjs or .js, #1203; deleting one is no test), unless a line of its
# body is "No test: <why>" (a docs-only or chart-only fix says so) with a
# reason of its own words in place of <why>. VIEW is the pull
# request as gh_merge's GraphQL query reads it: body, closingIssuesReferences
# with their labels, and files. Bugs came back after fixes with no test that
# would have caught them (#606 then #864, #835 then #1019). A pull request of
# more than 100 files is let through: the first 100 can't say it has none.
gh_bugfix_check() {
  local pr=$1 view=$2 bugs
  bugs=$(jq -r '.closingIssuesReferences.nodes[]? | select(any(.labels.nodes[]?; .name == "kind/bug")) | "#\(.number)"' <<<"$view" | paste -sd, - | sed 's/,/, /g')
  [ -n "$bugs" ] || return 0
  jq -e '((.files.totalCount // 0) > 100) or any(.files.nodes[]? | select(.changeType != "DELETED") | .path; test("(_test\\.(go|sh)|\\.test\\.(tsx?|m?js))$"))' <<<"$view" >/dev/null && return 0
  # The reason is a line's own words: neither nothing nor the placeholder <why> copied as it stands (#1211).
  jq -r '.body // ""' <<<"$view" | sed -nE 's/^[[:space:]]*[Nn][Oo] [Tt][Ee][Ss][Tt]:[[:space:]]*//p' | sed -E 's/[[:space:]]+$//' |
    grep -qvE '^(<[^>]*>)?$' && return 0
  echo "github: #$pr closes $bugs, a kind/bug issue, but changes no test file (*_test.go, *_test.sh, *.test.ts, *.test.mjs): a bug fix adds a test that failed before the fix and names its issue (AGENTS.md, How to Work); if no test can, say why on a line of the body: No test: <why>" >&2
  return 1
}

# gh_bugfix_pr PR: gh_bugfix_check for pull request PR, read from GitHub;
# land runs it before it queues for the merge turn.
gh_bugfix_pr() {
  local pr=$1 view
  view=$(gh_api graphql -F owner="${THOPUS_GITHUB_REPO%/*}" -F name="${THOPUS_GITHUB_REPO#*/}" -F pr="$pr" -f query='
    query($owner: String!, $name: String!, $pr: Int!) { repository(owner: $owner, name: $name) { pullRequest(number: $pr) {
      body closingIssuesReferences(first: 100) { nodes { number labels(first: 30) { nodes { name } } } }
      files(first: 100) { totalCount nodes { path changeType } } } } }' \
    --jq .data.repository.pullRequest) || { echo "github: #$pr: could not ask GitHub what it closes and changes; land refused" >&2; return 1; }
  gh_bugfix_check "$pr" "$view"
}

# gh_yolo on|off|status|merge: yolo mode (#1534), the owner's call. While it
# is on, a pull request merges once it is made: no make check, no review
# pass, no merge turn and no bug-fix-test gate; only the closing-keyword
# refusals (gh_merge_closes) stay, as they guard the issues' state, not the
# code. The mode is the mode/yolo label on the Maintainer report issue, so
# every device sees the same answer. status prints on (exit 0) or off (exit
# 1; exit 2: GitHub could not be asked, said on stderr), and turns the mode
# off when the Maintainer report is the only open issue. merge, the relay's
# round, merges every open non-draft pull request to main while on, saying
# which one it could not; off or unknown, it does nothing.
gh_yolo() {
  local cmd=${1:-status} n s open prs p
  case $cmd in
    on)
      gh_label_make "$GH_YOLO_LABEL" || return 1
      n=$(gh_report_issue) || return 1
      jq -n --arg l "$GH_YOLO_LABEL" '{labels: [$l]}' |
        gh_api --method POST "repos/$THOPUS_GITHUB_REPO/issues/$n/labels" --input - >/dev/null || return 1
      echo "yolo: on" ;;
    off)
      n=$(gh_report_issue) || return 1
      if gh_yolo_labeled "$n"; then gh_yolo_off "$n" || return 1; fi
      echo "yolo: off" ;;
    status)
      n=$(gh_report_find) || { echo "github: could not ask GitHub for the Maintainer report; yolo mode unknown" >&2; return 2; }
      [ -n "$n" ] || { echo off; return 1; }
      s=0
      gh_yolo_labeled "$n" || s=$?
      case $s in
        1) echo off; return 1 ;;
        2) echo "github: could not read the Maintainer report's labels; yolo mode unknown" >&2; return 2 ;;
      esac
      open=$(gh_api --paginate "repos/$THOPUS_GITHUB_REPO/issues?state=open&per_page=100" \
        --jq '.[] | select(.pull_request | not) | .number') || {
        echo "github: could not list the open issues; yolo mode unknown" >&2; return 2; }
      if [ "$(grep -vx "$n" <<<"$open" | grep -c .)" = 0 ]; then
        gh_yolo_off "$n" || echo "github: could not take $GH_YOLO_LABEL off the Maintainer report (#$n); yolo off is retried at the next status" >&2
        echo "yolo: off: the Maintainer report is the only open issue" >&2
        echo off
        return 1
      fi
      echo on ;;
    merge)
      gh_yolo status >/dev/null || return 0
      prs=$(gh_api --paginate "repos/$THOPUS_GITHUB_REPO/pulls?state=open&base=main&per_page=100" \
        --jq '.[] | select(.draft | not) | .number') || {
        echo "github: could not list the open pull requests; nothing merged" >&2; return 0; }
      for p in $prs; do
        gh_yolo_merge "$p" || echo "github: #$p: not merged" >&2
      done
      return 0 ;;
    *) echo "usage: yolo on|off|status|merge" >&2; return 64 ;;
  esac
}

# gh_yolo_labeled N: whether issue N carries the mode/yolo label. Exit 1: no;
# 2: GitHub could not be asked.
gh_yolo_labeled() {
  local labels
  labels=$(gh_api "repos/$THOPUS_GITHUB_REPO/issues/$1" --jq '[.labels[].name] | join(" ")') || return 2
  [[ " $labels " == *" $GH_YOLO_LABEL "* ]]
}

# gh_yolo_off N: take the mode/yolo label off issue N.
gh_yolo_off() {
  gh_api --method DELETE "repos/$THOPUS_GITHUB_REPO/issues/$1/labels/${GH_YOLO_LABEL//\//%2F}" >/dev/null
}

# gh_yolo_merge PR: merge pull request PR as yolo mode does: the
# closing-keyword refusals (gh_merge_closes), then, when it is behind its base,
# GitHub merges the base into its branch (update-branch) and the new head is
# waited for; then gh pr merge, pinned to that head. No bug-fix-test gate, no
# review check, no merge turn, no make.
gh_yolo_merge() {
  local pr=$1 view base head behind new= i
  view=$(gh_merge_view "$pr") || return 1
  gh_merge_closes "$pr" "$view" || return 1
  base=$(jq -r '.baseRefName // "main"' <<<"$view")
  head=$(jq -r '.headRefOid // empty' <<<"$view")
  [ -n "$head" ] || { echo "github: #$pr: GitHub did not say its head commit; not merged" >&2; return 1; }
  behind=$(gh_api "repos/$THOPUS_GITHUB_REPO/compare/$base...$head" --jq .behind_by) || {
    echo "github: #$pr: could not ask GitHub whether it is behind $base; not merged" >&2; return 1; }
  if [ "$behind" != 0 ]; then
    gh_api --method PUT "repos/$THOPUS_GITHUB_REPO/pulls/$pr/update-branch" -f expected_head_sha="$head" >/dev/null || {
      echo "github: #$pr: GitHub could not merge $base into its branch (a conflict?); merge it by hand and push" >&2; return 1; }
    for i in 1 2 3 4 5 6 7 8 9 10; do
      new=$(gh_api "repos/$THOPUS_GITHUB_REPO/pulls/$pr" --jq .head.sha) || new=
      [ -n "$new" ] && [ "$new" != "$head" ] && break
      new=
      sleep "$GH_LAND_SETTLE"
    done
    [ -n "$new" ] || { echo "github: #$pr: GitHub merged $base into its branch, but its head is still $head; merge it again" >&2; return 1; }
    head=$new
  fi
  gh_token || return 1
  gh pr merge "$pr" --repo "$THOPUS_GITHUB_REPO" --merge --match-head-commit "$head" || return 1
  echo "github: #$pr merged (yolo mode: no make check, review or merge turn)" >&2
}

# gh_duplicate N M: comment on N that it duplicates M, close N as not planned
# and drop its status labels. Refused as close is when N has a step still
# open (gh_close_check).
gh_duplicate() {
  local n=${1:?usage: duplicate N M} m=${2:?usage: duplicate N M}
  [[ $n =~ ^[0-9]+$ && $m =~ ^[0-9]+$ && $n != "$m" ]] || { echo "github: duplicate takes two issue numbers" >&2; return 1; }
  gh_close_check "$n" || return 1
  echo "Duplicate of #$m." | gh_comment "$n" - >/dev/null || return 1
  gh_api --method PATCH "repos/$THOPUS_GITHUB_REPO/issues/$n" \
    -f state=closed -f state_reason=not_planned --jq '"closed #\(.number) as a duplicate of #'"$m"'"' || return 1
  gh_unstatus "$n"
}

# gh_create [--next] TITLE FILE LABEL...: file an issue and print its number. An open
# issue with exactly this title is left as it is, and its number printed.
# --next is for a follow-up its finder decided (a kind/bug whose body names
# its failing test, a kind/chore or kind/docs whose Done-when it can state):
# the issue is filed status/ready and reserved for this checkout's next
# session (gh_reserve). It refuses another kind or status, or no kind at all.
gh_create() {
  local next=
  [ "${1:-}" = --next ] && { next=1; shift; }
  local title=${1:?usage: create [--next] TITLE FILE LABEL...} file=${2:?usage: create [--next] TITLE FILE LABEL...} body found n a l=()
  shift 2
  if [ -n "$next" ]; then
    gh_next_labels "$@" || return 1
    for a in "$@"; do [ "$a" = status/ready ] || l+=("$a"); done
    set -- status/ready "${l[@]}"
  fi
  found=$(gh_api --paginate "repos/$THOPUS_GITHUB_REPO/issues?state=open&per_page=100" \
    --jq ".[] | select((.pull_request | not) and .title == $(jq -n --arg t "$title" '$t')) | .number" |
    head -1) || return 1
  if [ -n "$found" ]; then
    echo "github: an open issue with this title exists: #$found${next:+; not reserved}" >&2
    echo "$found"
    return 0
  fi
  body=$(gh_read "$file") || return 1
  local has_source=
  for a in "$@"; do [[ $a == source/* ]] && has_source=1; done
  [ -n "$has_source" ] || set -- "$@" source/dev
  n=$(jq -n --arg t "$title" --arg b "$body" '{title: $t, body: $b, labels: $ARGS.positional}' --args "$@" |
    gh_api --method POST "repos/$THOPUS_GITHUB_REPO/issues" --input - --jq .number) || return 1
  [ -z "$next" ] || gh_reserve "$n" ||
    echo "github: filed #$n ready but could not reserve it; any worker picks it" >&2
  echo "$n"
}

# gh_next_labels LABEL...: exit 1, saying why, unless the labels suit
# create --next: one kind/bug, kind/chore or kind/docs, and no status but
# status/ready, which --next adds.
gh_next_labels() {
  local a kind=
  for a in "$@"; do
    case $a in
      kind/bug | kind/chore | kind/docs) kind=$a ;;
      kind/*)
        echo "github: create --next is for a decided follow-up: a kind/bug whose body names its failing test, or a kind/chore or kind/docs whose Done-when you can state; file a $a status/proposed" >&2
        return 1
        ;;
      status/ready) ;;
      status/*)
        echo "github: create --next files the issue status/ready; leave out $a" >&2
        return 1
        ;;
    esac
  done
  [ -n "$kind" ] && return 0
  echo "github: create --next needs a kind/* label: kind/bug, kind/chore or kind/docs" >&2
  return 1
}

# gh_reserve N: reserve ready issue N for this checkout's next session: a
# reservation comment (a claim that says "reserved this issue"), which every
# other checkout's pick skips and take refuses for THOPUS_LEASE_TTL, and a line in
# .relay/next, which this checkout's pick reads first and its take turns into
# the claim. Only a relay worker's session (THOPUS_RELAY_WORKER=1, 2, ...) has a
# next session: in any other, the triage's and the maintainer's too, N is
# left ready for any worker.
gh_reserve() {
  local n=${1:?usage: gh_reserve N} c_issue c_id c_name c_branch who from= id
  if ! [[ ${THOPUS_RELAY_WORKER:-} =~ ^[0-9]+$ ]]; then
    echo "github: #$n is ready and not reserved: only a relay worker's session has a next session to reserve it for" >&2
    return 0
  fi
  if gh_claim_read; then
    who=$c_name from=" · from #$c_issue"
  else
    who=$(basename "$(gh_checkout)")
  fi
  id=$(printf '%s\n**%s** reserved this issue for the next session in `%s` · host `%s`%s\nAnyone may take it once this comment is %s old.\n' \
    "$GH_CLAIM_MARKER" "$who" "$(basename "$(gh_checkout)")" "${THOPUS_HOST:-$(hostname)}" "$from" "$THOPUS_LEASE_TTL" |
    jq -Rs '{body: .}' | gh_api --method POST "repos/$THOPUS_GITHUB_REPO/issues/$n/comments" --input - --jq .id) || return 1
  mkdir -p "$GH_PENDING_DIR"
  [ -e "$GH_PENDING_DIR/.gitignore" ] || echo '*' >"$GH_PENDING_DIR/.gitignore"
  # Without the local half not even this checkout picks it: drop the comment.
  if ! jq -nc --argjson n "$n" --argjson id "$id" --argjson at "$(gh_now)" '{issue: $n, id: $id, at: $at}' >>"$GH_PENDING_DIR/next"; then
    gh_api --method DELETE "repos/$THOPUS_GITHUB_REPO/issues/comments/$id" >/dev/null
    return 1
  fi
  echo "github: reserved #$n for this checkout's next session, for $THOPUS_LEASE_TTL" >&2
}

# gh_activity: one line, UPDATED SHA: the newest updated_at among the issues
# and pull requests (the report issue left out, so the maintainer's own report
# doesn't count) and main's commit. It changes whenever anything does.
gh_activity() {
  local updated sha
  updated=$(gh_api "repos/$THOPUS_GITHUB_REPO/issues?state=all&sort=updated&direction=desc&per_page=20" \
    --jq "[.[] | select(.labels | any(.name == \"$GH_REPORT_LABEL\") | not) | .updated_at] | first // \"none\"") || return 1
  sha=$(gh_api "repos/$THOPUS_GITHUB_REPO/commits/main" --jq .sha) || return 1
  [ -n "$updated" ] && [ -n "$sha" ] || { echo "github: activity: GitHub gave no answer" >&2; return 1; }
  echo "$updated $sha"
}

# gh_report_find: the Maintainer report issue's number (the oldest open issue
# labeled maintainer/report), or nothing when there is none. The slash stays
# unencoded, as in gh_escalated (#1802).
gh_report_find() {
  gh_api "repos/$THOPUS_GITHUB_REPO/issues?state=open&labels=$GH_REPORT_LABEL&per_page=10" \
    --jq '[.[] | select(.pull_request | not) | .number] | min // empty'
}

# gh_label_make NAME: create label NAME, as GH_LABELS describes it, when the
# repository lacks it.
gh_label_make() {
  local name=$1 line color desc
  gh_api "repos/$THOPUS_GITHUB_REPO/labels/${name//\//%2F}" >/dev/null 2>&1 && return 0
  for line in "${GH_LABELS[@]}"; do
    [[ $line == "$name|"* ]] || continue
    IFS='|' read -r _ color desc <<<"$line"
    gh_api --method POST "repos/$THOPUS_GITHUB_REPO/labels" -f name="$name" -f color="$color" \
      -f description="$desc" >/dev/null || return 1
    return 0
  done
  echo "github: no label $name in GH_LABELS" >&2
  return 1
}

# gh_report FILE: make FILE the body of the open issue labeled
# maintainer/report, and print its URL. The first time there is none, create
# it (and the label) and pin it; a pin that fails is said, not fatal. The issue
# carries no status, so nothing picks or triages it.
gh_report() {
  local body n url id old
  body=$(gh_read "${1:?usage: report FILE}") || return 1
  [ -n "$body" ] || { echo "github: empty report" >&2; return 1; }
  n=$(gh_report_find) || return 1
  if [ -n "$n" ]; then
    old=$(gh_api "repos/$THOPUS_GITHUB_REPO/issues/$n" --jq '.body // ""') || return 1
    body=$(gh_keep_watch "$old" <<<"$body") || return 1
    jq -n --arg b "$body" '{body: $b}' |
      gh_api --method PATCH "repos/$THOPUS_GITHUB_REPO/issues/$n" --input - --jq .html_url
    return
  fi
  gh_label_make "$GH_REPORT_LABEL" || return 1
  url=$(jq -n --arg t "$GH_REPORT_TITLE" --arg b "$body" --arg l "$GH_REPORT_LABEL" '{title: $t, body: $b, labels: [$l]}' |
    gh_api --method POST "repos/$THOPUS_GITHUB_REPO/issues" --input - --jq '"\(.node_id) \(.html_url)"') || return 1
  id=${url%% *} url=${url#* }
  gh_api graphql -f query='mutation($id: ID!) { pinIssue(input: {issueId: $id}) { issue { number } } }' \
    -f id="$id" >/dev/null || echo "github: created $url but could not pin it; pin it by hand" >&2
  echo "$url"
}

# gh_keep_watch OLD: the report body on stdin with every note of the watch
# that OLD, the body it replaces, has and it lacks put back in its section
# (#1212): a sweep's report doesn't drop the watch's lines.
gh_keep_watch() {
  local new key line sec health needs
  new=$(cat)
  while IFS= read -r key; do
    [ -n "$key" ] && [[ $new != *"<!-- watch:$key -->"* ]] || continue
    health= needs= sec=
    while IFS= read -r line; do
      [[ $line != "## "* ]] || sec=$line
      [[ $line == *" <!-- watch:$key -->" ]] || continue
      line=${line%" <!-- watch:$key -->"}
      if [ "$sec" = "## Needs you" ]; then needs=${line#"- [ ] "}; else health=$line; fi
    done <<<"$1"
    new=$(gh_note_body "$key" "${health:-$needs}" "$needs" <<<"$new") || return 1
  done < <(grep -o '<!-- watch:[^ ]* -->' <<<"$1" | sed 's/^<!-- watch://; s/ -->$//' | awk '!seen[$0]++')
  printf '%s\n' "$new"
}

# gh_note_body KEY [HEALTH [NEEDS]]: the report body on stdin with the lines
# marked <!-- watch:KEY --> replaced by HEALTH, first under "## Health", and
# "- [ ] NEEDS", first under "## Needs you" (see the usage above). NEEDS
# unset is HEALTH; an empty one leaves Needs you alone (#1269), and with no
# HEALTH there is no NEEDS either. A heading the body lacks is added at its
# end. Needs you's "Nothing." line goes while a NEEDS line is there, and comes
# back when a note without one leaves Needs you empty.
GH_NOTHING='Nothing. The project runs without you.'
gh_note_body() {
  local key="<!-- watch:${1:?usage: report-note KEY [HEALTH [NEEDS]]} -->" health=${2:-} needs=${3-${2:-}}
  [ -n "$health" ] || needs=
  H=$health N=$needs awk -v key="$key" -v nothing="$GH_NOTHING" '
    { l[++n] = $0 }
    # empty(J): whether the section after line J has no line but blank ones.
    function empty(j) {
      for (j++; j <= m && o[j] !~ /^## /; j++) if (o[j] !~ /^[ \t]*$/) return 0
      return 1
    }
    # put(J, LINE): print heading J, its blank line, then LINE; return the last line printed.
    function put(j, line) {
      print o[j]
      if (j < m && o[j + 1] ~ /^[ \t]*$/) print o[++j]
      print line
      return j
    }
    END {
      h = ENVIRON["H"]; nd = ENVIRON["N"]
      for (i = 1; i <= n; i++) {
        if (index(l[i], key)) continue
        if (l[i] ~ /^## /) sec = l[i]
        if (nd != "" && sec == "## Needs you" && index(l[i], nothing) == 1) continue
        o[++m] = l[i]
      }
      while (m > 0 && o[m] ~ /^[ \t]*$/) m--
      for (j = 1; j <= m; j++) {
        if (nd != "" && o[j] == "## Needs you" && !needs_done) { j = put(j, "- [ ] " nd " " key); needs_done = 1; continue }
        if (h != "" && o[j] == "## Health" && !health_done) { j = put(j, h " " key); health_done = 1; continue }
        if (nd == "" && o[j] == "## Needs you" && empty(j)) {
          print o[j]; print ""; print nothing
          for (j++; j <= m && o[j] !~ /^## /; j++) ;
          if (j <= m) { print ""; j-- }
          continue
        }
        print o[j]
      }
      if (nd != "" && !needs_done) { if (m) print ""; print "## Needs you"; print ""; print "- [ ] " nd " " key; m++ }
      if (h != "" && !health_done) { if (m) print ""; print "## Health"; print ""; print h " " key }
    }'
}

# gh_report_note KEY [HEALTH [NEEDS]]: see the usage above. The report is
# edited only when the note changes it; exit 1 when there is no report. The
# body is read again just before the edit, and a body that changed in between
# (a sweep's report) starts the note over, up to three tries (#1212).
gh_report_note() {
  local n body new try
  n=$(gh_report_find) || return 1
  [ -n "$n" ] || { echo "github: no Maintainer report issue to note in" >&2; return 1; }
  for try in 1 2 3; do
    body=$(gh_api "repos/$THOPUS_GITHUB_REPO/issues/$n" --jq '.body // ""') || return 1
    new=$(gh_note_body "$@" <<<"$body") || return 1
    [ "$new" != "$body" ] || return 0
    [ "$(gh_api "repos/$THOPUS_GITHUB_REPO/issues/$n" --jq '.body // ""')" = "$body" ] || continue
    jq -n --arg b "$new" '{body: $b}' | gh_api --method PATCH "repos/$THOPUS_GITHUB_REPO/issues/$n" --input - >/dev/null
    return
  done
  echo "github: report-note: the Maintainer report kept changing; try again" >&2
  return 1
}

# The maintainer lease (#526): the maintainer runs once per project, not once
# per device. Before hack/relay.sh --maintain starts a session it takes the
# lease, a comment on the pinned Maintainer report issue that starts with
# <!-- c4-maintainer --> and names the host and pid. The relay refreshes it
# every GH_BEAT_EVERY seconds while the session runs and deletes it when the
# session ends; it is live while it was edited within GH_MAINT_BEATS
# heartbeats (3, 45m), not the claims' THOPUS_LEASE_TTL: a dead device's lease
# held the maintainer off for two hours (#1322). Only the relay's maintainer, under its device lock
# (.relay/maintain.lock), takes it, so a live lease of this host is one a
# crashed maintainer left: it is taken over like a stale one.
GH_MAINT_MARKER='<!-- c4-maintainer -->'
# GH_MARKED_JQ with --arg m "$GH_MAINT_MARKER" and --arg host.
GH_MAINT_JQ=$GH_MARKED_JQ'
  def lease: marked;
  def mine: cfield("host") == $host;
'

# gh_report_issue: the Maintainer report issue's number, creating it (with a
# placeholder the first sweep replaces) when there is none.
gh_report_issue() {
  local n
  n=$(gh_report_find) || return 1
  if [ -z "$n" ]; then
    gh_report - <<<"No sweep has written this report yet." >/dev/null || return 1
    n=$(gh_report_find) || return 1
  fi
  [ -n "$n" ] || { echo "github: no Maintainer report issue to hold the lease" >&2; return 1; }
  echo "$n"
}

# gh_maint_body: the lease comment's body.
gh_maint_body() {
  printf '%s\n**maintainer** sweeps · host `%s` · pid `%s`\nHeartbeat: %s\n' \
    "$GH_MAINT_MARKER" "${THOPUS_HOST:-$(hostname)}" "${GH_MAINT_PID:-$$}" "$(date -u +%Y-%m-%dT%H:%MZ)"
}

# gh_maint_ttl: seconds a maintainer lease stays live without a heartbeat.
gh_maint_ttl() { echo $((GH_MAINT_BEATS * GH_BEAT_EVERY)); }

# gh_maint_take: take the maintainer lease and print its comment's ID. Exit 4:
# another host holds a live one, or won the race to it; prints who, as "host
# H (pid P), heartbeat 5m ago". Exit 1: GitHub could not be asked.
gh_maint_take() {
  local ttl n all id holder winner
  ttl=$(gh_maint_ttl)
  n=$(gh_report_issue) || return 1
  all=$(gh_comments "$n") || return 1
  local q=(--arg m "$GH_MAINT_MARKER" --argjson ttl "$ttl" --arg host "${THOPUS_HOST:-$(hostname)}")
  holder=$(jq -r "${q[@]}" "$GH_MAINT_JQ"'
    [.[] | select(lease and fresh and (mine | not))] | min_by(.id) // empty
    | "host \(cfield("host")) (pid \(cfield("pid"))), heartbeat \(age)"' <<<"$all")
  if [ -n "$holder" ]; then
    echo "$holder"
    return 4
  fi
  # Stale leases, and this host's (its maintainer crashed), are deleted.
  while read -r id; do
    [ -n "$id" ] || continue
    gh_api --method DELETE "repos/$THOPUS_GITHUB_REPO/issues/comments/$id" >/dev/null || return 1
  done < <(jq -r "${q[@]}" "$GH_MAINT_JQ"'.[] | select(lease and ((fresh | not) or mine)) | .id' <<<"$all")
  # Post, wait, and keep it only if it is the oldest live lease.
  id=$(gh_maint_body | jq -Rs '{body: .}' |
    gh_api --method POST "repos/$THOPUS_GITHUB_REPO/issues/$n/comments" --input - --jq .id) || return 1
  sleep "$GH_CLAIM_SETTLE"
  if ! all=$(gh_comments "$n"); then
    gh_delete_comment "$id"
    return 1
  fi
  winner=$(jq -r "${q[@]}" "$GH_MAINT_JQ"'
    [.[] | select(lease and fresh)] | min_by(.id) // empty
    | "\(.id)\thost \(cfield("host")) (pid \(cfield("pid"))), heartbeat \(age)"' <<<"$all")
  if [ "${winner%%$'\t'*}" != "$id" ]; then
    gh_delete_comment "$id"
    echo "${winner#*$'\t'}"
    return 4
  fi
  echo "$id"
}

# gh_maint_beat ID: refresh lease ID's heartbeat. Exit 1: it is gone (another
# host took it over as stale) or GitHub could not be asked.
gh_maint_beat() { gh_edit_comment "${1:?usage: gh_maint_beat ID}" "$(gh_maint_body)"; }

# The last full sweep (#1322): the maintainer's cadence is the project's, not
# a device's. A sweep that ran to its end is recorded on the Maintainer report
# issue, in one comment per project that starts with <!-- c4-swept --> and
# names its start and the activity it saw, edited in place, next to the
# sweeping device's own .relay/maintained. The watch and the next sweep's
# prompt count the newer of the two, so a sweep on one device holds the
# others' off for WATCH_MAINTAIN, and an escalation one sweep looked at and
# left waits for the next regular sweep on every device.
GH_SWEPT_MARKER='<!-- c4-swept -->'

# gh_swept [START ACTIVITY]: with no arguments, print the project's last full
# sweep as "START ACTIVITY" (its start in epoch seconds, then the activity it
# saw), or nothing when none was recorded. With them, record the sweep that
# started at START and saw ACTIVITY in place of the last record. Exit 1:
# GitHub could not be asked.
gh_swept() {
  local n all ids id first body
  n=$(gh_report_issue) || return 1
  all=$(gh_comments "$n") || return 1
  local q=(--arg m "$GH_SWEPT_MARKER" --argjson ttl 0)
  if [ $# = 0 ]; then
    jq -r "${q[@]}" "$GH_MARKED_JQ"'
      [.[] | select(marked)] | max_by(.id) // empty
      | "\(cfield("start")) \(cfield("activity"))"' <<<"$all"
    return
  fi
  [ $# = 2 ] && [[ $1 =~ ^[0-9]+$ ]] || { echo "usage: swept [START ACTIVITY]" >&2; return 64; }
  body=$(printf '%s\n**maintainer** swept · host `%s` · start `%s` · activity `%s`\nStarted: %s\n' \
    "$GH_SWEPT_MARKER" "${THOPUS_HOST:-$(hostname)}" "$1" "$2" "$(date -u -d "@$1" +%Y-%m-%dT%H:%MZ)")
  ids=$(jq -r "${q[@]}" "$GH_MARKED_JQ"'[.[] | select(marked)] | sort_by(.id) | reverse | .[].id' <<<"$all")
  if [ -n "$ids" ]; then
    # The newest record is edited in place; any older one is a leftover.
    first=${ids%%$'\n'*}
    gh_edit_comment "$first" "$body" || return 1
    for id in $ids; do
      [ "$id" = "$first" ] || gh_delete_comment "$id" || return 1
    done
    return 0
  fi
  jq -n --arg b "$body" '{body: $b}' |
    gh_api --method POST "repos/$THOPUS_GITHUB_REPO/issues/$n/comments" --input - >/dev/null
}

# The merge turn (#1037): merge refuses a pull request behind main, so with
# several agents landing at once a branch's make check is outrun by the next
# merge to main, over and over. So one pull request at a time, across every
# device, merges: land checks with main merged in before it queues, and under
# the turn checks again only when main moved since (#1281). land PR queues for that
# turn with a comment on the Maintainer report issue that starts with
# <!-- c4-land -->, names the agent, the pull request, the host and the pid,
# and is refreshed every GH_LAND_BEAT seconds. The oldest fresh one holds the
# turn (first come, first served); one not edited within THOPUS_LAND_TTL was
# abandoned and is deleted by the next land that sees it. land deletes its own
# when it ends, merged or not.
GH_LAND_MARKER='<!-- c4-land -->'
THOPUS_LAND_TTL=${THOPUS_LAND_TTL:-45m}
GH_LAND_POLL=${GH_LAND_POLL:-60}    # seconds between looks at the queue
GH_LAND_BEAT=${GH_LAND_BEAT:-300}   # seconds between heartbeats of a place in it
GH_LAND_SETTLE=${GH_LAND_SETTLE:-3} # seconds between asks whether GitHub saw the push
# git fetch tries before land gives its turn up; worktrees share refs/remotes,
# so a fetch in another one at the same moment fails this one's ref update.
GH_LAND_FETCH_TRIES=${GH_LAND_FETCH_TRIES:-5}
GH_LAND_FETCH_PAUSE=${GH_LAND_FETCH_PAUSE:-5} # seconds between those tries
# checks under the turn when main moved since the last one, before land gives the turn up
GH_LAND_RECHECKS=${GH_LAND_RECHECKS:-4}
# The simple path (#1524): a pull request that changes only files nothing but
# the docs read, under GH_SIMPLE_LINES lines in all, merges without a heavy-job
# slot or the merge turn (gh_land_simple, gh_land_turn). A move of main under
# the turn by such files is merged in the same way, with no make check.
GH_SIMPLE_LINES=${GH_SIMPLE_LINES:-200}
# GH_MARKED_JQ with --arg m "$GH_LAND_MARKER".
GH_LAND_JQ=$GH_MARKED_JQ'
  def turn: marked;
  def who: "\(cname | select(. != "") // "someone") lands #\(cfield("pull request")) (host \(cfield("host"))), heartbeat \(age)";
'

# gh_land_simple_goal: the paths on stdin, one a line, classified for the
# simple path (#1524). The simple set is what no Go test, linter or workflow
# reads: docs/ but docs/getting-started.md (the release reads it),
# .claude/skills/, and *.md anywhere but the root README.md and under
# templates/, dist/ or ui/ (rendered, released or Prettier-checked). Exit 0
# prints the make goal that reads them: test-hack when one is
# docs/dev/testenv.md or under .claude/skills/ (hack/check-cache.sh
# tier_paths), else none. Exit 1: a path outside the set, or no path at all.
gh_land_simple_goal() {
  awk '
    function simple(p) {
      if (p == "docs/getting-started.md" || p == "README.md") return 0
      if (p ~ /^docs\// || p ~ /^\.claude\/skills\//) return 1
      if (p ~ /^(templates|dist|ui)\//) return 0
      return p ~ /\.md$/
    }
    NF == 0 { next }
    { n++ }
    !simple($0) { bad = 1; exit }
    $0 == "docs/dev/testenv.md" || $0 ~ /^\.claude\/skills\// { goal = "test-hack" }
    END { if (bad || !n) exit 1; print (goal ? goal : "none") }'
}

# gh_land_simple PR: whether pull request PR takes the simple path (#1524):
# every file it changes (a rename's old path too) is in the simple set, and
# they change under GH_SIMPLE_LINES lines in all. Exit 0 prints GOAL<tab>LINES;
# exit 1: not simple; exit 2: GitHub could not be asked.
gh_land_simple() {
  local files goal lines
  files=$(gh_api --paginate "repos/$THOPUS_GITHUB_REPO/pulls/$1/files?per_page=100" \
    --jq '.[] | "\(.additions + .deletions)\t\(.filename)\t\(.previous_filename // "")"') || return 2
  goal=$(cut -f2- <<<"$files" | tr '\t' '\n' | gh_land_simple_goal) || return 1
  lines=$(awk -F'\t' '{ n += $1 } END { print n + 0 }' <<<"$files")
  ((lines < GH_SIMPLE_LINES)) || return 1
  printf '%s\t%s\n' "$goal" "$lines"
}

# gh_land_queue N: the merge-turn comments on issue N, as JSON.
gh_land_queue() {
  local all ttl
  ttl=$(gh_seconds "$THOPUS_LAND_TTL" THOPUS_LAND_TTL) || return 1
  all=$(gh_comments "$1") || return 1
  jq -c --arg m "$GH_LAND_MARKER" --argjson ttl "$ttl" "$GH_LAND_JQ"'
    [.[] | select(turn) | . + {fresh: fresh, who: who, pr: cfield("pull request")}]' <<<"$all"
}

# gh_land_holder: who holds the merge turn, as PR<tab>WHO; nothing when nobody
# does. Exit 1: GitHub could not be asked.
gh_land_holder() {
  local n q
  n=$(gh_report_find) || return 1
  [ -n "$n" ] || return 0
  q=$(gh_land_queue "$n") || return 1
  jq -r '[.[] | select(.fresh)] | min_by(.id) // empty | "\(.pr)\t\(.who)"' <<<"$q"
}

# gh_land_body PR: a merge-turn comment's body.
gh_land_body() {
  local name
  name=$(jq -r '.name // empty' "$GH_CLAIM_FILE" 2>/dev/null)
  printf '%s\n**%s** lands pull request `%s` · host `%s` · pid `%s`\nHeartbeat: %s\n' "$GH_LAND_MARKER" \
    "${name:-${USER:-someone}}" "$1" "${THOPUS_HOST:-$(hostname)}" "${GH_LAND_PID:-$$}" "$(date -u +%Y-%m-%dT%H:%MZ)"
}

# The review pass (#1104): nothing read a change before it landed but its
# author, and bugs named earlier pull requests as their cause. So a pull
# request over GH_REVIEW_LINES changed lines in hand-written files lands only
# with a review: a comment starting with Review:, posted through the owner's
# account (every agent posts as the owner, so an outsider's comment never
# counts) and naming its agent on an Agent: line, each finding a top-level
# list item that starts with Fixed or Dismissed (the handoff skill has the format).
# The newest Review: comment that counts decides, so a session settles a review
# by posting it again, each finding with its verdict: auto mode refuses the
# edit of an existing comment (#1615), and nothing here needs one.
GH_REVIEW_LINES=${GH_REVIEW_LINES:-400}
GH_REVIEW_SKIP='(^|/)zz_generated\.[^/]*$|^config/crd/bases/|^config/rbac/role\.yaml$|^docs/screenshots/|(^|/)(go\.sum|go\.work\.sum|package-lock\.json|npm-shrinkwrap\.json|yarn\.lock|pnpm-lock\.yaml|bun\.lockb?|uv\.lock|poetry\.lock|Cargo\.lock|Gemfile\.lock|composer\.lock|Chart\.lock)$'

# gh_review_lines PR: the lines PR adds and deletes in hand-written files.
gh_review_lines() {
  local files
  files=$(gh_api --paginate "repos/$THOPUS_GITHUB_REPO/pulls/$1/files?per_page=100" \
    --jq '.[] | "\(.additions + .deletions)\t\(.filename)"') || return 1
  # Through the environment: awk -v would read the regexp's backslashes as escapes.
  SKIP=$GH_REVIEW_SKIP awk -F'\t' '$2 !~ ENVIRON["SKIP"] { n += $1 } END { print n + 0 }' <<<"$files"
}

# gh_review_check PR: exit 0 when PR is small or carries a review pass that
# counts (see above); else exit 1, saying what is missing.
gh_review_check() {
  local pr=${1:?usage: review-check PR} lines pages verdict
  [[ $pr =~ ^[0-9]+$ ]] || { echo "github: review-check takes a pull request number" >&2; return 64; }
  lines=$(gh_review_lines "$pr") || { echo "github: #$pr: could not ask GitHub how many lines it changes" >&2; return 1; }
  if ((lines <= GH_REVIEW_LINES)); then
    echo "github: #$pr changes $lines lines in hand-written files: no review pass needed" >&2
    return 0
  fi
  pages=$(gh_api --paginate --slurp "repos/$THOPUS_GITHUB_REPO/issues/$pr/comments?per_page=100") || {
    echo "github: #$pr: could not read its comments" >&2; return 1; }
  # The newest Review: comment that counts decides; an outsider's or one naming no agent never does.
  verdict=$(jq -r '
    def review: .body // "" | sub("^\\s+"; "") | startswith("Review:");
    def ours: .author_association | IN("OWNER", "MEMBER", "COLLABORATOR");
    def agent: [.body | capture("(?m)^[ \\t]*Agent:[ \\t]*(?<n>[^\\s]+)") | .n] | first;
    # A finding is a top-level list item outside a code fence, a rule (* * *) is none;
    # settled, it starts with Fixed or Dismissed (bold or not).
    def open: [foreach (.body | gsub("[\r\t]"; " ") | split("\n")[]) as $l ({f: false};
        .l = $l | if $l | test("^\\s*(```|~~~)") then .f = (.f | not) | .l = null else . end; .)
      | select(.f | not) | .l // empty
      | select(test("^([-*+]|[0-9]+[.)])\\s+\\S") and (test("^([-*_]\\s*){3,}$") | not))
      | select(test("(?i)^([-*+]|[0-9]+[.)])\\s+[*_[]*(fixed|dismissed)\\b") | not)];
    [.[][] | select(review)] as $all
    | ([$all[] | select(ours and agent != null)] | last) as $r
    | if $r == null then
        ($all | last) as $l
        | if $l == null then "none"
          elif ($l | ours | not) then "outsider\t\($l.user.login) (\($l.author_association))"
          else "noagent\t\($l.html_url)" end
      elif ($r | open | length) > 0 then "open\t\($r.html_url)\t\($r | open | first)\t\($r | open | length)"
      else "ok\t\($r | agent)\t\($r.html_url)" end' <<<"$pages") || return 1
  local how="run /code-review in a subagent, post its findings as a comment that starts with Review: and names the agent on an Agent: line, fix or dismiss each, then land (the handoff skill, \"Review before landing\")"
  case ${verdict%%$'\t'*} in
    ok)
      verdict=${verdict#*$'\t'}
      echo "github: #$pr changes $lines lines in hand-written files; reviewed by ${verdict%%$'\t'*} (${verdict#*$'\t'})" >&2
      return 0 ;;
    none) echo "github: #$pr changes $lines lines in hand-written files (over $GH_REVIEW_LINES) and has no review pass: $how" >&2 ;;
    outsider) echo "github: #$pr changes $lines lines in hand-written files (over $GH_REVIEW_LINES); its Review: comment by ${verdict#*$'\t'} doesn't count, only one posted through the owner's account does: $how" >&2 ;;
    noagent) echo "github: #$pr changes $lines lines in hand-written files (over $GH_REVIEW_LINES); its Review: comment (${verdict#*$'\t'}) names no agent: add an Agent: NAME line to it" >&2 ;;
    open)
      local rest=${verdict#*$'\t'} url item n
      IFS=$'\t' read -r url item n <<<"$rest"
      echo "github: #$pr changes $lines lines in hand-written files (over $GH_REVIEW_LINES); $n finding(s) of its review ($url) start with neither Fixed nor Dismissed, the first: \"$item\"; fix or dismiss each, then post the review again as a new Review: comment with each finding's verdict (the handoff skill, \"Review before landing\")" >&2 ;;
  esac
  return 1
}

# gh_land PR [--wait DURATION]: merge the base into this checkout's branch, run
# make check and push; then wait for the merge turn, take it and, when the base
# has not moved since, merge PR (gh_merge) at once; when it has, merge it in and
# check again under the turn. Give the turn up however it ends. Exit 0: merged.
# Exit 1: refused or failed, the reason said. Exit 4: still not its turn after
# DURATION (default 2h).
# The refusals and the merge are the base's: a branch cut before a gate landed
# carries a github.sh without it (#1195 merged past #1196's). So when merging
# the base in changes hack/lib/github.sh, land execs the merged copy, which
# refuses, checks and merges from the top, keeping the turn if it was held
# (GH_LAND_TURN, its comment's id; #1211).
gh_land() {
  local pr=${1:?usage: land PR [--wait DURATION]} wait=2h
  [[ $pr =~ ^[0-9]+$ ]] || { echo "github: land takes a pull request number" >&2; return 64; }
  shift
  case "${1:-}" in
    --wait) wait=${2:?usage: land PR [--wait DURATION]} ;;
    '') ;;
    *) echo "usage: land PR [--wait DURATION]" >&2; return 64 ;;
  esac
  ( gh_land_turn "$pr" "$wait" )
}

# gh_land_say PR MESSAGE: say MESSAGE, and keep it in PR's land log.
gh_land_say() {
  echo "github: #$1$2" >&2
  [ -z "${GH_LAND_LOG:-}" ] || echo "land: #$1$2" >>"$GH_LAND_LOG"
}

# gh_land_done PR: whether PR is finished without land (#1369): the owner
# merges a green pull request by hand, and a land that went on would check,
# queue and check again under the turn for an hour before merge said so.
# Exit 0: merged, who merged it and when said. Exit 1: closed without a
# merge, said. Exit 2: open, or GitHub could not be asked.
gh_land_done() {
  local out state merged by at
  out=$(gh_api "repos/$THOPUS_GITHUB_REPO/pulls/$1" \
    --jq '"\(.state)\t\(.merged)\t\(.merged_by.login // "someone")\t\(.merged_at // "")"') || return 2
  IFS=$'\t' read -r state merged by at <<<"$out"
  if [ "$merged" = true ]; then
    gh_land_say "$1" " was merged by $by at $at, outside land: nothing left to land"
    return 0
  fi
  [ "$state" = closed ] || return 2
  echo "github: #$1 was closed without a merge; nothing to land" >&2
  return 1
}

# gh_land_fetch PR: git fetch origin, retried GH_LAND_FETCH_TRIES times.
gh_land_fetch() {
  local try=1
  until git -C "$GH_LIB_ROOT" fetch -q origin; do
    ((try >= GH_LAND_FETCH_TRIES)) && { echo "github: #$1: git fetch origin failed $try times" >&2; return 1; }
    echo "github: #$1: git fetch origin failed; trying again in ${GH_LAND_FETCH_PAUSE}s" >&2
    sleep "$GH_LAND_FETCH_PAUSE"
    ((try++))
  done
}

# gh_land_sync PR BASE BRANCH [ID] [GOAL]: merge origin/BASE (as fetched) into BRANCH,
# run make GOAL (default check; with none, nothing runs and nothing is
# looked at: the simple path, #1524; an argument, never an environment
# variable, so make's children don't inherit it: make test-hack runs
# github_test.sh, whose land must check, #1960), push, and wait until GitHub shows the push. With ID, the
# merge-turn comment ID is heartbeaten while make check runs, and make check
# goes first in the device's heavy-job queue (THOPUS_HEAVY_FIRST, #1290): every
# device's lands wait on it, and only the turn's one holder may. Exit 3: PR
# was merged outside land meanwhile, make check stopped (#1369). Exit 0 sets
# GH_LAND_HEAD to the commit it checked and pushed: the one the merge is
# pinned to (#1320).
gh_land_sync() {
  local pr=$1 base=$2 branch=$3 id=${4:-} goal=${5:-check} rc local_head i s self out
  # The tree is clean, so the copy at HEAD before the merge is the one running.
  self=$(git -C "$GH_LIB_ROOT" rev-parse -q --verify HEAD:hack/lib/github.sh)
  if ! out=$(git -C "$GH_LIB_ROOT" merge -q --no-edit "origin/$base" 2>&1); then
    echo "$out" >&2
    # A merge that stops on no conflict (no committer identity, #1289) says
    # what stopped it, not "conflicts".
    if [ -z "$(git -C "$GH_LIB_ROOT" diff --name-only --diff-filter=U)" ]; then
      git -C "$GH_LIB_ROOT" merge --abort 2>/dev/null
      gh_land_say "$pr" ": merging origin/$base into $branch failed, with no conflict: $(grep -m1 '^fatal' <<<"$out" || tail -n1 <<<"$out")"
      return 1
    fi
    git -C "$GH_LIB_ROOT" merge --abort 2>/dev/null
    gh_land_say "$pr" ": merging origin/$base into $branch conflicts; merge it by hand (git merge origin/$base), make check, push and land again"
    return 1
  fi
  if [ "$(git -C "$GH_LIB_ROOT" rev-parse -q --verify HEAD:hack/lib/github.sh)" != "$self" ]; then
    gh_land_say "$pr" ": merging origin/$base changed hack/lib/github.sh; landing with the merged copy"
    trap - EXIT INT TERM
    GH_LAND_TURN=$id exec bash "$GH_LIB_ROOT/hack/lib/github.sh" land "$pr" --wait "${wait}s"
  fi
  if [ "$goal" = none ]; then
    gh_land_push "$pr"
    return
  fi
  # The watcher: every GH_LAND_BEAT seconds it heartbeats the turn (with ID)
  # and looks whether PR got merged or closed meanwhile; then it stops make
  # check, this shell's other child (#1369). Its sleep is killed with it, and it
  # holds no pipe of the caller's open.
  local parent=$BASHPID done=$GH_PENDING_DIR/land-$pr.done
  rm -f "$done"
  (
    trap 'kill "$s" 2>/dev/null; exit 0' TERM
    while :; do
      sleep "$GH_LAND_BEAT" &
      s=$!
      wait "$s"
      [ -z "$id" ] || gh_edit_comment "$id" "$(gh_land_body "$pr")"
      GH_LAND_LOG= gh_land_done "$pr" && { : >"$done"; pgrep -P "$parent" | grep -vx "$BASHPID" | xargs -r kill; exit 0; }
    done
  ) >/dev/null 2>&1 &
  GH_LAND_BEATER=$!
  # The untracked files before the check, so the ones it leaves can be named
  # (#1462); the log is made first, where a checkout doesn't ignore it.
  local untracked
  : >>"$GH_LAND_LOG"
  untracked=$(git -C "$GH_LIB_ROOT" ls-files --others --exclude-standard | sort)
  THOPUS_HEAVY_FIRST=${id:+1} "${THOPUS_MAKE:-make}" -C "$GH_LIB_ROOT" "$goal" >>"$GH_LAND_LOG" 2>&1
  rc=$?
  kill "$GH_LAND_BEATER" 2>/dev/null
  wait "$GH_LAND_BEATER" 2>/dev/null
  GH_LAND_BEATER=
  if [ -e "$done" ]; then
    rm -f "$done"
    gh_land_say "$pr" ": stopped make $goal: the pull request was merged meanwhile"
    gh_land_done "$pr" && return 3
  fi
  if [ "$rc" != 0 ]; then
    tail -40 "$GH_LAND_LOG" >&2
    gh_land_say "$pr" ": make $goal failed (exit $rc) with origin/$base merged in (the merge is committed here, not pushed; the whole output is in $GH_LAND_LOG); fix it, push and land again"
    return 1
  fi
  # make check's fmt, manifests and generate rewrite files in place, so its
  # lint passes on a tree the commit isn't: pushing it would merge the stale
  # files, and the Lint workflow, which only checks, goes red on main (#1449).
  # A file it created (a new zz_generated or CRD file) is untracked, which git
  # diff never lists: it is named too, and nothing is pushed (#1462).
  local rewrote left what
  rewrote=$(git -C "$GH_LIB_ROOT" diff --name-only HEAD | tr '\n' ' ')
  left=$(comm -13 <(echo "$untracked") <(git -C "$GH_LIB_ROOT" ls-files --others --exclude-standard | sort) | tr '\n' ' ')
  what=${rewrote:+rewrote ${rewrote% }}${rewrote:+${left:+ and }}${left:+left untracked ${left% }}
  if [ -n "$what" ]; then
    gh_land_say "$pr" ": make $goal $what (fmt, manifests or generate; the merge is committed here, not pushed); commit them, push and land again"
    return 1
  fi
  gh_land_push "$pr"
}

# gh_land_push PR: push HEAD to origin and wait until GitHub shows it; exit 0
# sets GH_LAND_HEAD to it (gh_land_sync's last step).
gh_land_push() {
  local pr=$1 local_head i
  git -C "$GH_LIB_ROOT" push -q origin HEAD || { gh_land_say "$pr" ": git push failed"; return 1; }
  # merge compares the head it is given with GitHub's: wait until it shows the push.
  local_head=$(git -C "$GH_LIB_ROOT" rev-parse HEAD)
  for i in 1 2 3 4 5 6 7 8 9 10; do
    [ "$(gh_api "repos/$THOPUS_GITHUB_REPO/pulls/$pr" --jq .head.sha)" = "$local_head" ] && break
    sleep "$GH_LAND_SETTLE"
  done
  GH_LAND_HEAD=$local_head
}

gh_land_turn() {
  local pr=$1 wait ttl info state base head branch n id me q first ahead said= t0 beat s who checked now t1 rechecks=0 moves=0 simple goal
  wait=$(gh_seconds "$2" --wait) || return 64
  ttl=$(gh_seconds "$THOPUS_LAND_TTL" THOPUS_LAND_TTL) || return 64
  gh_land_done "$pr"
  s=$?
  ((s == 2)) || return "$s"
  info=$(gh_api "repos/$THOPUS_GITHUB_REPO/pulls/$pr" --jq '"\(.state) \(.base.ref) \(.head.ref)"') || return 1
  read -r state base head <<<"$info"
  [ "$state" = open ] || { echo "github: #$pr is $state; nothing to land" >&2; return 1; }
  # Yolo mode (#1534): merged at once, from any checkout; unknown (exit 2) takes the normal path.
  if gh_yolo status >/dev/null 2>&1; then gh_yolo_merge "$pr"; return; fi
  branch=$(git -C "$GH_LIB_ROOT" symbolic-ref --short -q HEAD)
  [ "$branch" = "$head" ] || {
    echo "github: #$pr's branch is $head, but this checkout is on ${branch:-a detached HEAD}: land it from its own checkout" >&2; return 1; }
  [ -z "$(git -C "$GH_LIB_ROOT" status --porcelain --untracked-files=no)" ] || {
    echo "github: this checkout has uncommitted changes: commit and push them, then land" >&2; return 1; }
  # The turn of the copy that exec'd this one (gh_land_sync); make check's land tests must not inherit it.
  id=${GH_LAND_TURN:-}
  unset GH_LAND_TURN
  [ -z "$id" ] || [[ $id =~ ^[0-9]+$ ]] || { echo "github: GH_LAND_TURN is a merge-turn comment's id, not $id" >&2; return 64; }
  # Give the place up however this ends; jobs it forks inherit the trap, so only this shell runs it.
  me=$BASHPID GH_LAND_BEATER=
  gh_land_trap() {
    trap 'if [ "$BASHPID" = "'"$me"'" ]; then [ -z "$GH_LAND_BEATER" ] || kill "$GH_LAND_BEATER" 2>/dev/null; gh_delete_comment "'"$id"'" >/dev/null 2>&1 ||
      echo "github: could not delete the merge turn (comment '"$id"'); it lapses after $THOPUS_LAND_TTL" >&2; fi' EXIT
    trap 'exit 130' INT TERM
  }
  [ -z "$id" ] || gh_land_trap
  gh_bugfix_pr "$pr" || return 1
  gh_review_check "$pr" || return 1
  mkdir -p "$GH_PENDING_DIR"
  GH_LAND_LOG=$GH_PENDING_DIR/land-$pr.log
  [ -n "$id" ] || : >"$GH_LAND_LOG"
  # The simple path (#1524): files nothing but the docs read need no heavy
  # slot, and no merge turn: a main that moved under them can't go red by them.
  if simple=$(gh_land_simple "$pr"); then
    goal=${simple%%$'\t'*}
    gh_land_say "$pr" ": the simple path: changes only files nothing but the docs read (${simple#*$'\t'} lines, under $GH_SIMPLE_LINES): merging origin/$base in, then $([ "$goal" = none ] && echo "no check" || echo "make $goal"), and merging without the merge turn"
    gh_land_fetch "$pr" || return 1
    gh_land_sync "$pr" "$base" "$branch" "" "$goal"
    s=$?
    ((s == 3)) && return 0
    ((s == 0)) || return 1
    gh_merge "$pr" "$GH_LAND_HEAD" simple
    s=$?
    gh_land_say "$pr" ": $( ((s == 0)) && echo merged || echo "merge failed (exit $s)") on the simple path"
    return "$s"
  fi
  n=$(gh_report_issue) || return 1
  # The check before the turn (#1281): the turn is held for seconds when main
  # has not moved by the time it comes.
  gh_land_say "$pr" ": merging origin/$base, then make check, before queuing for the merge turn"
  gh_land_fetch "$pr" || return 1
  checked=$(git -C "$GH_LIB_ROOT" rev-parse "origin/$base") || return 1
  gh_land_sync "$pr" "$base" "$branch" "$id"
  s=$?
  ((s == 3)) && return 0
  ((s == 0)) || return 1
  if [ -z "$id" ]; then
    id=$(gh_land_body "$pr" | jq -Rs '{body: .}' |
      gh_api --method POST "repos/$THOPUS_GITHUB_REPO/issues/$n/comments" --input - --jq .id) || return 1
    [ -n "$id" ] || { echo "github: could not queue #$pr for the merge turn" >&2; return 1; }
    gh_land_trap
  fi
  t0=$SECONDS beat=$SECONDS
  while :; do
    # Merged by hand while it checked or waited: done, its place given up (#1369).
    gh_land_done "$pr"
    s=$?
    ((s == 2)) || return "$s"
    q=$(gh_land_queue "$n") || { echo "github: could not read the merge queue on #$n" >&2; return 1; }
    while IFS=$'\t' read -r s who; do
      [ -n "$s" ] || continue
      gh_delete_comment "$s" >/dev/null && echo "github: dropped an abandoned merge turn: $who" >&2
    done < <(jq -r '.[] | select(.fresh | not) | "\(.id)\t\(.who)"' <<<"$q")
    jq -e --argjson id "$id" 'any(.[]; .id == $id and .fresh)' <<<"$q" >/dev/null || {
      echo "github: #$pr lost its place in the merge queue (its comment on #$n is gone or lapsed); land again" >&2; return 1; }
    first=$(jq -r '[.[] | select(.fresh)] | min_by(.id) | "\(.id)\t\(.who)"' <<<"$q")
    [ "${first%%$'\t'*}" = "$id" ] && break
    ahead=$(jq --argjson id "$id" '[.[] | select(.fresh and .id < $id)] | length' <<<"$q")
    if [ "$said" != "$ahead ${first%%$'\t'*}" ] || ((SECONDS - beat >= GH_LAND_BEAT)); then
      echo "github: #$pr waits for its turn to land: $ahead ahead; ${first#*$'\t'}" >&2
      said="$ahead ${first%%$'\t'*}"
    fi
    if ((SECONDS - t0 >= wait)); then
      echo "github: #$pr gave up its place after $2: still $ahead ahead; ${first#*$'\t'}" >&2
      return 4
    fi
    if ((SECONDS - beat >= GH_LAND_BEAT)); then
      gh_edit_comment "$id" "$(gh_land_body "$pr")" || echo "github: could not refresh #$pr's place in the merge queue" >&2
      beat=$SECONDS
    fi
    sleep "$GH_LAND_POLL"
  done
  t1=$SECONDS
  gh_edit_comment "$id" "$(gh_land_body "$pr")" || true
  # Under the turn nobody else lands, so main moves only by a merge outside
  # land; each move costs one more check, GH_LAND_RECHECKS at most.
  while :; do
    gh_land_fetch "$pr" || { gh_land_say "$pr" ": gave the turn up after $((SECONDS - t1))s"; return 1; }
    now=$(git -C "$GH_LIB_ROOT" rev-parse "origin/$base") || return 1
    [ "$now" = "$checked" ] && break
    # A move by files nothing but the docs read (the simple path, #1524) is
    # merged in with what reads them, no make check, GH_LAND_RECHECKS times at most.
    if goal=$(git -C "$GH_LIB_ROOT" diff --name-only "$checked" "$now" | gh_land_simple_goal) && ((moves < GH_LAND_RECHECKS)); then
      ((moves++))
      gh_land_say "$pr" ": its turn; origin/$base moved since the check (${checked:0:12} -> ${now:0:12}) by files nothing but the docs read: merging it in with $([ "$goal" = none ] && echo "no check" || echo "make $goal"), holding the turn"
      checked=$now
      gh_land_sync "$pr" "$base" "$branch" "$id" "$goal"
      s=$?
      ((s == 0)) || { gh_land_say "$pr" ": gave the turn up after $((SECONDS - t1))s"; return $((s == 3 ? 0 : 1)); }
      continue
    fi
    if ((rechecks >= GH_LAND_RECHECKS)); then
      gh_land_say "$pr" ": origin/$base moved again after $rechecks checks under the turn (something merges without land); gave the turn up after $((SECONDS - t1))s: land again"
      return 1
    fi
    # main moves under the turn mostly by a merge outside land, maybe this one's (#1369).
    gh_land_done "$pr"
    s=$?
    ((s == 2)) || { gh_land_say "$pr" ": gave the turn up after $((SECONDS - t1))s"; return "$s"; }
    ((rechecks++))
    ((rechecks > 2)) && gh_land_say "$pr" ": origin/$base moved under the turn again: check $rechecks of at most $GH_LAND_RECHECKS (over 2: something merges without land)"
    gh_land_say "$pr" ": its turn; origin/$base moved since the check (${checked:0:12} -> ${now:0:12}): merging it in and checking again, holding the turn"
    checked=$now
    gh_land_sync "$pr" "$base" "$branch" "$id"
    s=$?
    ((s == 0)) || { gh_land_say "$pr" ": gave the turn up after $((SECONDS - t1))s"; return $((s == 3 ? 0 : 1)); }
  done
  # Only the head it checked and pushed merges (#1320): a push to the branch
  # while it waited (an Also fixes commit, say) is one no check ran on, and
  # main did not move, so nothing above saw it. GitHub's head is compared
  # here, and the merge is pinned to the checked one besides.
  now=$(gh_api "repos/$THOPUS_GITHUB_REPO/pulls/$pr" --jq .head.sha) || {
    gh_land_say "$pr" ": could not ask GitHub for its head; nothing merged, gave the turn up after $((SECONDS - t1))s: land again"; return 1; }
  if [ "$now" != "$GH_LAND_HEAD" ]; then
    gh_land_say "$pr" ": its branch $branch moved since the check (${GH_LAND_HEAD:0:12} checked, GitHub's head is ${now:0:12}): nothing merged, gave the turn up after $((SECONDS - t1))s; land again"
    return 1
  fi
  if ((rechecks == 0 && moves == 0)); then
    gh_land_say "$pr" ": its turn; origin/$base is still ${checked:0:12}, as checked: merging at once"
  fi
  gh_merge "$pr" "$GH_LAND_HEAD"
  s=$?
  gh_land_say "$pr" ": $( ((s == 0)) && echo merged || echo "merge failed (exit $s)"); held the turn $((SECONDS - t1))s, $rechecks check(s) under it$( ((moves > 0)) && echo ", $moves docs-only move(s) of origin/$base merged in unchecked")"
  return "$s"
}

# gh_red WORKFLOW: print an issue body when WORKFLOW's two newest finished runs
# on main failed (see the usage above); exit 1 when it isn't red, 2 when GitHub
# can't say.
gh_red() {
  local wf=${1:?usage: red WORKFLOW} runs n id
  gh_token || return 2
  runs=$(gh run list --repo "$THOPUS_GITHUB_REPO" --branch main --workflow "$wf" --limit 10 \
    --json databaseId,status,conclusion,headSha,displayTitle,url,createdAt,workflowName) || return 2
  # A run still going on main may be the fix: wait for it.
  [ "$(jq -r 'sort_by(.createdAt) | last | .status // "completed"' <<<"$runs")" = completed ] || return 1
  runs=$(jq -c '[.[] | select(.conclusion != "cancelled" and .conclusion != "skipped")] | sort_by(.createdAt) | reverse' <<<"$runs") ||
    return 2
  # A failed run its runner lost says nothing about the code either: drop it
  # like a cancelled one, and keep the two newest left.
  local kept='[]' run
  while IFS= read -r run; do
    [ "$(jq length <<<"$kept")" -lt 2 ] || break
    if jq -e '.conclusion == "failure"' <<<"$run" >/dev/null; then
      gh_lost "$(jq -r .databaseId <<<"$run")"
      case $? in
        0) continue ;;
        1) ;;
        *) return 2 ;;
      esac
    fi
    kept=$(jq -c --argjson r "$run" '. + [$r]' <<<"$kept")
  done < <(jq -c '.[]' <<<"$runs")
  runs=$kept
  n=$(jq '[.[] | select(.conclusion == "failure" or .conclusion == "timed_out" or .conclusion == "startup_failure")] | length' <<<"$runs")
  [ "$n" = 2 ] || return 1
  # A run whose jobs GitHub never started says nothing about the code: when
  # the newest is one, Actions is at fault (exit 3); when only the older is,
  # main hasn't failed twice.
  local why rc
  why=$(gh_unstarted "$(jq -r '.[0].databaseId' <<<"$runs")")
  rc=$?
  case $rc in
    0)
      echo "GitHub Actions started no job of \`$(jq -r '.[0].workflowName' <<<"$runs")\` (\`$wf\`) on main, so main's CI says nothing about the code. Its annotation:"
      echo
      sed 's/^/> /' <<<"$why"
      echo
      jq -r '.[0] | "Run: [\(.databaseId)](\(.url)) at \(.createdAt), commit \(.headSha[:7]): \(.displayTitle)"' <<<"$runs"
      echo
      echo "Only the owner can fix this (the account's billing or spending limit, or Actions settings); no code change will. Filed by hack/relay-watch.sh, which files no \"main is red\" issue while it lasts. Close this issue once Actions runs jobs again."
      return 3
      ;;
    1) ;;
    *) return 2 ;;
  esac
  why=$(gh_unstarted "$(jq -r '.[1].databaseId' <<<"$runs")")
  case $? in
    0) return 1 ;;
    1) ;;
    *) return 2 ;;
  esac
  echo "\`$(jq -r '.[0].workflowName' <<<"$runs")\` (\`$wf\`) failed on main twice in a row; every pull request built on main fails with it."
  echo
  echo "## Runs"
  echo
  for id in $(jq -r '.[].databaseId' <<<"$runs"); do
    jq -r --argjson id "$id" '.[] | select(.databaseId == $id) |
      "- [\(.databaseId)](\(.url)) at \(.createdAt), \(.conclusion), commit \(.headSha[:7]): \(.displayTitle)"' <<<"$runs"
    gh run view "$id" --repo "$THOPUS_GITHUB_REPO" --json jobs \
      --jq '.jobs[] | select(.conclusion == "failure" or .conclusion == "timed_out") | "  - failed job: \(.name)"' || return 2
  done
  echo
  echo "## The newest run's failed log, last 40 lines"
  echo
  echo '```'
  gh run view "$(jq -r '.[0].databaseId' <<<"$runs")" --repo "$THOPUS_GITHUB_REPO" --log-failed 2>&1 | tail -40
  echo '```'
  echo
  echo "Filed by hack/relay-watch.sh. The session that fixes main closes this issue; when the cause already has an open issue, close this one as its duplicate (\`hack/lib/github.sh duplicate N M\`)."
}

# gh_queued [--minutes M]: see the usage above; exit 2 when GitHub can't say.
# The runs queued longer than M are asked for their jobs, oldest first, up to
# the first with a job queued: its wait is the one reported, and the runs
# after it count unasked, so a round costs a call per run before it, not one
# per run. The runners are asked only when a run waits.
gh_queued() {
  local minutes=30 runs id at old jobs since= n=0 online
  while [ $# -gt 0 ]; do
    case $1 in
      --minutes) minutes=${2:?usage: queued [--minutes M]}; shift 2 ;;
      *) echo "usage: queued [--minutes M]" >&2; return 64 ;;
    esac
  done
  [[ $minutes =~ ^[0-9]+$ ]] || { echo "usage: queued [--minutes M]" >&2; return 64; }
  gh_token || return 2
  # Every page: the list comes newest first, and a cut one loses the oldest (#1212).
  runs=$(gh_api --paginate "repos/$THOPUS_GITHUB_REPO/actions/runs?branch=main&status=queued&per_page=100" \
    --jq '.workflow_runs[] | {databaseId: .id, status, createdAt: .created_at}') || return 2
  runs=$(jq -sr --argjson m "$minutes" "$GH_NOW_JQ"'[.[] | select(.status == "queued")] | sort_by(.createdAt) | .[] |
    "\(.databaseId)\t\(.createdAt)\t\((now - (.createdAt | fromdateiso8601)) > $m * 60)"' <<<"$runs") || return 2
  while IFS=$'\t' read -r id at old; do
    [ -n "$id" ] || continue
    if [ -n "$since" ]; then n=$((n + 1)); continue; fi
    [ "$old" = true ] || break
    jobs=$(gh run view "$id" --repo "$THOPUS_GITHUB_REPO" --json jobs \
      --jq '"\(.jobs | length) \([.jobs[] | select(.status == "queued")] | length)"') || return 2
    case $jobs in
      "0 0") printf 'no-jobs\t%s\t%s\n' "$id" "$at" ;;
      *" 0") ;; # no job of it waits for a runner: they started, or wait on something else
      *) since=$at n=1 ;;
    esac
  done <<<"$runs"
  [ -n "$since" ] || return 1
  online=$(gh_api --paginate "repos/$THOPUS_GITHUB_REPO/actions/runners?per_page=100" \
    --jq '[.runners[] | select(.status == "online")] | length') || return 2
  printf 'waiting\t%s\t%s\t%s\n' "$since" "$n" "$(awk '{ s += $1 } END { print s + 0 }' <<<"$online")"
}

# gh_fail_specs: the Ginkgo specs a failed log on stdin names in its
# "[FAIL] <spec>" summary lines, and the shell test cases hack/test-hack.sh
# names under a failing test's "FAIL <test file> (exit N, Ns):" line in its
# indented "FAIL <case>: got [...] want [...]" lines, as "<test file>: <case>"
# (#1208). Once each, colour codes, carriage returns and "[It] " dropped and
# tabs made spaces (the spec is a column of a TSV). gh run view --log-failed
# writes a colour code's escape as the text "^[" when its output isn't a
# terminal, and as the byte when it is: both go.
gh_fail_specs() {
  tr -d '\r' | LC_ALL=C sed -E "s/("$'\e'"|\\^\\[)\\[[0-9;]*m//g" | awk '
    function emit(s) { gsub(/\t/, " ", s); sub(/ +$/, "", s); if (s != "" && !seen[s]++) print s }
    /\[FAIL\] +[^ ]/ { s = $0; sub(/^.*\[FAIL\] +/, "", s); gsub(/\[It\] /, "", s); emit(s); next }
    file != "" && /    FAIL [^ ]/ { s = $0; sub(/^.*    FAIL /, "", s); sub(/: got \[.*$/, "", s); emit(file ": " s); next }
    /FAIL [^ ]+_test\.sh \(exit [0-9]+, [0-9]+s\):$/ { file = $0; sub(/^.*FAIL /, "", file); sub(/ \(exit [0-9]+, [0-9]+s\):$/, "", file); next }
    /test-hack: / { file = "" }
  '
}

# gh_flakes [--days N] [--seen FILE] [--count | --closed TITLE]: see the usage
# above. A run whose log can't be read is left out of FILE, so the next call
# reads it again; FILE keeps only the runs still in the window. Every run on
# main in the window is listed, not just the failed ones, so a failure's
# streak can be told (#1398): a run still going is neither a pass nor a
# failure, so one that fails after it joins the streak before it. --closed is
# the watch's question before it files: the issues updated in the window hold
# every one closed in it, so a bug closed before the window, whose runs are
# all before it too, needn't be found (#1824).
gh_flakes() {
  local days=7 seen= count= closed= since runs id at log out= read=
  local usage='usage: flakes [--days N] [--seen FILE] [--count | --closed TITLE]'
  while [ $# -gt 0 ]; do
    case $1 in
      --days) days=${2:?$usage}; shift 2 ;;
      --seen) seen=${2:?$usage}; shift 2 ;;
      --count) count=1; shift ;;
      --closed) closed=${2:?$usage}; shift 2 ;;
      *) echo "$usage" >&2; return 64 ;;
    esac
  done
  gh_token || return 1
  since=$(date -u -d "$days days ago" +%Y-%m-%dT%H:%M:%SZ) || return 1
  if [ -n "$closed" ]; then
    gh_api --paginate "repos/$THOPUS_GITHUB_REPO/issues?state=closed&since=$since&per_page=100" \
      --jq ".[] | select((.pull_request | not) and .closed_at != null and .title == $(jq -n --arg t "$closed" '$t')) | [.closed_at, .number] | @tsv" |
      sort -r | head -1 | awk -F'\t' '{ print $2 "\t" $1 }'
    return "${PIPESTATUS[0]}"
  fi
  runs=$(gh run list --repo "$THOPUS_GITHUB_REPO" --branch main --created ">=${since%%T*}" --limit 1000 \
    --json databaseId,createdAt,conclusion,workflowName,headSha) || return 1
  runs=$(jq -r --arg since "$since" 'group_by(.workflowName)[] | sort_by(.createdAt) |
    reduce .[] as $r ({streak: null, out: []};
      if $r.conclusion == "failure" or $r.conclusion == "timed_out" then
        .streak //= $r.headSha | .out += [[$r.databaseId, $r.createdAt, .streak]]
      elif $r.conclusion == "success" then .streak = null
      else . end) |
    .out[] | select(.[1] >= $since) | @tsv' <<<"$runs") || return 1
  while IFS=$'\t' read -r id at streak; do
    [ -n "$id" ] || continue
    if [ -n "$seen" ] && grep -qxF "$id" "$seen" 2>/dev/null; then
      read+="$id"$'\n'
      continue
    fi
    log=$(gh run view "$id" --repo "$THOPUS_GITHUB_REPO" --log-failed 2>/dev/null) || continue
    read+="$id"$'\n'
    out+=$(gh_fail_specs <<<"$log" | awk -v r="$id" -v t="$at" -v k="$streak" '{ print $0 "\t" r "\t" t "\t" k }')$'\n'
  done <<<"$runs"
  [ -z "$seen" ] || printf '%s' "$read" | grep -v '^$' >"$seen"
  out=$(grep -v '^$' <<<"$out")
  if [ -n "$count" ]; then
    [ -z "$out" ] || cut -f1 <<<"$out" | sort | uniq -c | sort -k1,1nr -k2 | sed -E 's/^ *([0-9]+) /\1\t/'
  else
    [ -z "$out" ] || printf '%s\n' "$out"
  fi
}

# gh_lost RUN: exit 0 when failed RUN failed for its runner, not its code: a
# self-hosted runner stopped mid-job (its step is cancelled, "The operation
# was canceled.") or never took the job (the job is cancelled, without steps,
# "not acquired by Runner"). No job timed out, none has a failed step, and none
# failed without steps (that is gh_unstarted's). Exit 1 otherwise, 2 when
# GitHub can't say.
gh_lost() {
  local jobs
  jobs=$(gh run view "${1:?usage: gh_lost RUN}" --repo "$THOPUS_GITHUB_REPO" --json jobs --jq '.jobs') || return 2
  jq -e 'length > 0 and all(.[]; .conclusion != "timed_out"
    and (((.steps // []) | length > 0) or .conclusion != "failure")
    and all((.steps // [])[]; .conclusion != "failure"))' <<<"$jobs" >/dev/null || return 1
}

# gh_unstarted RUN: print the annotations of RUN's failed jobs and exit 0 when
# GitHub never started any of them: RUN has failed jobs, none has a step, and
# each has an annotation saying the job was not started (failed payments, a
# spending limit). Exit 1 when a failed job started, 2 when GitHub can't say.
gh_unstarted() {
  local run=${1:?usage: gh_unstarted RUN} jobs id msg out=
  jobs=$(gh run view "$run" --repo "$THOPUS_GITHUB_REPO" --json jobs \
    --jq '[.jobs[] | select(.conclusion == "failure" or .conclusion == "timed_out" or .conclusion == "startup_failure")]') ||
    return 2
  [ "$(jq length <<<"$jobs")" -gt 0 ] || return 1
  [ "$(jq '[.[] | select((.steps // []) | length > 0)] | length' <<<"$jobs")" = 0 ] || return 1
  for id in $(jq -r '.[].databaseId' <<<"$jobs"); do
    msg=$(gh_api "repos/$THOPUS_GITHUB_REPO/check-runs/$id/annotations" --jq '.[].message') || return 2
    grep -qi 'was not started' <<<"$msg" || return 1
    [[ $'\n'"$out"$'\n' == *$'\n'"$msg"$'\n'* ]] || out+=${out:+$'\n'}$msg
  done
  printf '%s\n' "$out"
}

GH_USER_COLOR=fef2c0

# gh_reporter: the name under the "### Reported by" heading of the issue body
# on stdin, or nothing. Headings inside fenced code blocks don't count.
gh_reporter() {
  tr -d '\r' | awk '
    /^```/ { fence = !fence; next }
    fence { next }
    want {
      if ($0 ~ /^[ \t]*$/) next
      if ($0 !~ /^### / && $0 !~ /^_No response_[ \t]*$/) { sub(/^[ \t]+/, ""); sub(/[ \t]+$/, ""); print }
      exit
    }
    /^### Reported by *$/ { want = 1 }
  '
}

# gh_user_slug NAME: NAME as a label-safe slug, or nothing.
gh_user_slug() {
  local s
  s=$(printf '%s' "$1" | tr 'A-Z' 'a-z' | sed 's/[^a-z0-9][^a-z0-9]*/-/g; s/^-//; s/-$//')
  s=${s:0:40}
  printf '%s\n' "${s%-}"
}

# gh_intake N: label issue N by its source (see the usage above). Issues from
# anyone but the owner, members and collaborators are left alone.
gh_intake() {
  local n=${1:?usage: intake N} issue assoc body labels name slug user_label add=() del=() l
  issue=$(gh_api "repos/$THOPUS_GITHUB_REPO/issues/$n") || return 1
  assoc=$(jq -r .author_association <<<"$issue")
  case $assoc in OWNER | MEMBER | COLLABORATOR) ;; *) return 0 ;; esac
  body=$(jq -r '.body // ""' <<<"$issue")
  labels=$(jq -r '.labels[].name' <<<"$issue")
  # The Maintainer report is no piece of work: no source, no status.
  grep -qxF -- "$GH_REPORT_LABEL" <<<"$labels" && return 0
  name=$(gh_reporter <<<"$body")
  slug=$(gh_user_slug "$name")
  if [ -n "$slug" ]; then
    user_label=user/$slug
    for l in $(grep -x 'user/.*' <<<"$labels" | grep -vxF -- "$user_label"); do del+=("$l"); done
    grep -qxF source/dev <<<"$labels" && del+=(source/dev)
    grep -qxF -- "$user_label" <<<"$labels" || add+=("$user_label")
    grep -qxF source/user <<<"$labels" || add+=(source/user)
  else
    grep -q '^source/' <<<"$labels" || add+=(source/dev)
  fi
  grep -q '^status/' <<<"$labels" || add+=(status/proposed)
  for l in "${del[@]}"; do
    gh_api --method DELETE "repos/$THOPUS_GITHUB_REPO/issues/$n/labels/${l//\//%2F}" >/dev/null || return 1
  done
  [ ${#add[@]} -gt 0 ] || return 0
  if [ -n "${user_label:-}" ] && [[ " ${add[*]} " == *" $user_label "* ]] &&
    ! gh_api "repos/$THOPUS_GITHUB_REPO/labels/${user_label//\//%2F}" >/dev/null 2>&1; then
    gh_api --method POST "repos/$THOPUS_GITHUB_REPO/labels" -f name="$user_label" -f color="$GH_USER_COLOR" \
      -f description="Reported by the install $slug" >/dev/null || return 1
  fi
  jq -n '{labels: $ARGS.positional}' --args "${add[@]}" |
    gh_api --method POST "repos/$THOPUS_GITHUB_REPO/issues/$n/labels" --input - >/dev/null
}

if [ "${BASH_SOURCE[0]}" = "$0" ]; then
  set -uo pipefail
  cmd=${1:-help}
  shift || true
  case $cmd in
    labels) gh_labels ;;
    pick) gh_pick ;;
    blocked) gh_blocked "$@" ;;
    cycles) gh_cycles "$@" ;;
    proposed) gh_proposed "$@" ;;
    escalated) gh_escalated ;;
    parents) gh_parents "$@" ;;
    show) gh_show "$@" ;;
    take) gh_take "$@" ;;
    release) gh_release "$@" ;;
    claims) gh_claims ;;
    stale) gh_stale "$@" ;;
    beat) gh_beat ;;
    handoff) gh_handoff "$@" ;;
    flush) gh_flush ;;
    comment) gh_comment "$@" ;;
    label) gh_label "$@" ;;
    milestone) gh_milestone "$@" ;;
    milestones) gh_milestones ;;
    cluster) gh_cluster "$@" ;;
    status) gh_set_status "$@" ;;
    close) gh_close "$@" ;;
    closes-check) gh_closes_check "$@" ;;
    pr-check) gh_pr_check "$@" ;;
    merge) gh_merge "$@" ;;
    land) gh_land "$@" ;;
    yolo) gh_yolo "$@" ;;
    review-check) gh_review_check "$@" ;;
    duplicate) gh_duplicate "$@" ;;
    closed) gh_closed "$@" ;;
    create) gh_create "$@" ;;
    intake) gh_intake "$@" ;;
    red) gh_red "$@" ;;
    flakes) gh_flakes "$@" ;;
    queued) gh_queued "$@" ;;
    activity) gh_activity ;;
    swept) gh_swept "$@" ;;
    report) gh_report "$@" ;;
    report-note) gh_report_note "$@" ;;
    *)
      sed -n '2,/^$/{s/^# \{0,1\}//;p}' "$0"
      [ "$cmd" = help ] || exit 64
      ;;
  esac
fi
