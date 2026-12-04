#!/usr/bin/env bash
# Tests for take claiming an issue on a device without a cluster,
# acquire refusing without the human opt-in (THOPUS_HUMAN_CLUSTER=1),
# and the cluster pool's leases (acquire, wait, exit 4, stale lease, two leases
# on two clusters, a third waiting, a released cluster reused, a missing one
# created, --fresh recreating only the cluster it leased, a bare cluster taken last and recreated; release on handoff, close and release, and kept when marking, handing off or closing another issue),
# for flush releasing the claim of the handoff it posts,
# for blocked naming what holds back the issues pick skips and cycles reporting the issues that wait on each other,
# for parents closing a plan's parent when its last step closes (close doing it too), moving a waiting one to status/waiting and leaving a plain Depends on wait alone,
# for status needs-maintainer releasing the claim and lease, for status and closed swapping the labels in one PUT so a second writer between the read and the write leaves one status label (none after closed), never two, for escalated listing the issues waiting on the maintainer,
# for milestone setting and clearing an issue's milestone and milestones listing the open ones,
# for proposed listing the issues the relay's triage reads, for report creating the pinned Maintainer report once and then editing it, for report-note putting the watch's line under Health and Needs you, or under Health alone when its NEEDS is empty, for activity leaving the report out, for closes-check and pr-check refusing a closing keyword for a plan's parent too early and reading a pull request's Refs #N from its body alone, for close and duplicate refusing a parent with an open step, for close keeping the claim when the close fails and releasing it when a pull request already closed the issue, for close, duplicate and closed dropping the status labels, for merge refusing a pull request that says Refs #N and would close N (by #N, OWNER/REPO#N or the issue URL) or is behind main or while another pull request holds the merge turn, for merge letting through a pull request whose body says Closes #N though a commit says Refs #N, for merge and land refusing a kind/bug fix that changes no test file unless its body says No test: <why>, for land merging main in and checking before it queues, waiting for the merge turn, taking over an abandoned one, heartbeating it, merging at once when main has not moved and checking again under the turn when it has (at most GH_LAND_RECHECKS times), that check alone going first in the heavy-job queue, retrying a failed fetch, and giving the turn up merged, red, conflicting, failing to merge with no conflict (no committer identity, said as such), unable to fetch or out of time, and refusing a large pull request with no review pass before it queues, for yolo mode (#1534: on, off and status against the mode/yolo label on the Maintainer report, status turning it off when the report is the only open issue, land and merge merging at once while it is on with GitHub merging main into a branch behind it, only the closing-keyword refusals kept, and yolo merge merging every open non-draft pull request, one refused not stopping the rest), for review-check counting hand-written lines only (generated files, lockfiles and screenshots left out) against GH_REVIEW_LINES and accepting only a Review: comment by the owner's account that names its agent and settles every finding, for take releasing a claim on a closed issue, for take losing a race (its comment deleted, also when the re-read fails), refusing a live claim, expiring a stale one, naming its agent (the next unused word, then agentK-N) and reusing the newest earlier claim's branch, for beat rewriting a held claim's heartbeat, asking nothing within GH_BEAT_EVERY, riding out GitHub failing and stopping on a takeover, for claims listing the newest held claim on each open issue, for show printing every comment without a handoff and else the newest handoff and the comments after it, for labels leaving a label as it is, updating a changed description, creating the missing ones and deleting the retired ones present, for a released or expired claim keeping the host it was held on, and for pick's order, against a stubbed GitHub and a throwaway repository with two worktrees, a fake kind and a fake make.
# Run: hack/lib/github_test.sh
. "$(dirname "$0")/github.sh"
set -o pipefail # as github.sh runs as a script
unset THOPUS_CLUSTER THOPUS_HUMAN_CLUSTER THOPUS_HEADLESS IS_SANDBOX GH_LAND_GOAL # ./dev setup --lite sets the first, a human the second, the relay the third, an agent sandbox the fourth; each test sets its own
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
git init -q "$T/main"
git -C "$T/main" -c user.name=t -c user.email=t@t commit -q --allow-empty -m init
git -C "$T/main" worktree add -q --detach "$T/wt2"
git -C "$T/main" worktree add -q --detach "$T/wt3"
GH_LIB_ROOT=$T/main
GH_CLAIM_FILE=$T/main/.relay/claim
GH_PENDING_DIR=$T/main/.relay
GH_CLAIM_SETTLE=0
# The clock heartbeats are written with and their age read from, pinned (#1194):
# an age a case expects is the same however long the run takes. Cases write
# their heartbeats from it; how long a wait lasted is timed with date.
GH_NOW=$(date -d 2026-10-06T09:00:00Z +%s)
export GH_NOW
now=$(date -u -d "@$GH_NOW" +%Y-%m-%dT%H:%M:%SZ)
gh_token() { :; }
gh_api() {
  local url
  for a in "$@"; do case $a in repos/*) url=$a ;; esac; done
  if [[ " $* " == *" --method POST "* || " $* " == *" --method DELETE "* || " $* " == *" --method PUT "* ]]; then
    local m=POST in=
    [[ " $* " == *" --method DELETE "* ]] && m=DELETE
    [[ " $* " == *" --method PUT "* ]] && m=PUT
    [[ " $* " == *" --input - "* ]] && in=" $(jq -c . </dev/stdin)"
    echo "$m $url$in" >>"$T/calls"
    [ "$m" = POST ] || return 0
    [[ $url == */issues ]] && { echo 99; return 0; }
  fi
  case $url in
    */issues/*/events*) local e=${url#*/issues/}; cat "$T/events-${e%%/*}.json" 2>/dev/null || echo '[[]]' ;;
    */issues/9[0-9]) cat "$T/issue-${url##*/}.json" ;;
    */labels/user%2Flaptop-2) echo '{}' ;;
    */labels/user%2F*) return 1 ;;
    */issues/50/labels*) printf 'status/in-progress\n' ;;
    */issues/51/labels*) printf 'status/in-progress\n' ;;
    */issues/7[2-5]/labels*) printf 'kind/bug\nstatus/in-progress\nstatus/ready\n' ;;
    */issues/60) echo '{"number":60,"title":"Deploy","labels":[{"name":"kind/feature"}]}' ;;
    */issues/71) return 1 ;; # closing #71 fails
    */issues/73) echo closed ;; # --jq .state, as take asks
    */issues/74) echo open ;;
    */issues/75) [[ " $* " == *" PATCH "* ]] && return 1; echo closed ;; # a merged pull request closed #75 first
    */issues/61) echo '{"number":61,"title":"Docs","labels":[{"name":"kind/docs"}]}' ;;
    */issues/77/comments*) return 1 ;; # posting on #77 fails
    */issues/*/comments*)
      if [[ " $* " == *" POST "* ]]; then touch "$T/posted"; echo 999; return; fi
      [ -e "$T/posted" ] || { echo '[[]]'; return; }
      echo "[[{\"id\":999,\"created_at\":\"$now\",\"updated_at\":\"$now\",\"html_url\":\"u\",\"user\":{\"login\":\"x\"},\"body\":\"<!-- c4-claim -->\\n**otter-6x** works on this issue\"}]]" ;;
    */issues/comments/1) # the claim() comment: heron-73 and heron-74 still hold theirs
      if [[ " $* " == *" PATCH "* ]]; then cat >"$T/edited"; return; fi
      echo '{"id":1,"updated_at":"'"$now"'","body":"<!-- c4-claim -->\n**heron-73** works on this issue · host `far` · branch `b`"}' |
        { [ -e "$T/hold74" ] && sed 's/heron-73/heron-74/' || cat; } ;;
    */issues/comments\?since*) echo "${CLAIMS:-[[]]}" ;;
    */issues/comments*) echo '[[]]' ;;
    */issues\?state=open*) [ -e "$T/no-open" ] && return 0; [ -n "${OPEN:-}" ] && { echo "$OPEN"; return; }; echo '[[{"number":60,"title":"Deploy","html_url":"u60","body":"","labels":[{"name":"status/ready"}]},{"number":61,"title":"Docs","html_url":"u61","body":"","labels":[{"name":"status/ready"}]}]]' ;;
    *) return 0 ;;
  esac
}
eval "real_set_status() $(declare -f gh_set_status | tail -n +2)"
gh_set_status() { :; }
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }
# said PATTERN FILE: wait for a line of FILE to match PATTERN, for up to a
# minute; a test waits for the event, never for a number of seconds (#1409).
said() { local _; for _ in $(seq 600); do grep -qs -- "$1" "$2" && return 0; sleep 0.1; done; return 1; }
claim() { mkdir -p "$1/.relay"; jq -n --argjson i "$2" --argjson b "$3" '{issue:$i,id:1,name:"heron-\($i)",branch:"b",beat:$b}' >"$1/.relay/claim"; }
clear() { rm -rf "$T"/{main,wt2,wt3}/.relay; }

# The cluster pool. as WT CMD...: run CMD as the checkout WT would. A fake kind
# lists $T/kind-clusters; a fake make records what it was asked and creates the cluster.
as() { local wt=$1; shift; GH_PENDING_DIR=$wt/.relay GH_CLAIM_FILE=$wt/.relay/claim "$@"; }
LEASE=$T/main/.git/c4-cluster.lease
LEASE2=$T/main/.git/c4-cluster-thopus-2.lease
lease() { jq -n --arg wt "$1" --argjson i "$2" --argjson b "$3" '{name:"heron-\($i)",issue:$i,worktree:$wt,beat:$b}' >"${4:-$LEASE}"; }
mkdir -p "$T/bin"
# It goes on writing after the list, more than a pipe holds: under pipefail
# (as github.sh runs) a grep -q on its pipe would exit early and read a "no".
printf '#!/bin/sh\n[ "$1 $2" = "get clusters" ] && cat "%s/kind-clusters" && seq 100000\n' "$T" >"$T/bin/kind"
cat >"$T/bin/make" <<EOF
#!/bin/sh
echo "\$*" >>"$T/made"
[ ! -e "$T/make-fails" ] || exit 1
for a; do case \$a in KIND_CLUSTER=*) c=\${a#*=} ;; esac; done
if [ "\$3" = cluster-delete ]; then grep -vxF "\$c" "$T/kind-clusters" >"$T/kind-clusters.new"; mv "$T/kind-clusters.new" "$T/kind-clusters"
else echo "\$c" >>"$T/kind-clusters"; fi
EOF
chmod +x "$T"/bin/*
export KIND=$T/bin/kind THOPUS_MAKE=$T/bin/make
echo thopus >"$T/kind-clusters"
clear

# One cluster (THOPUS_CLUSTERS=1): acquire, wait, exit 4, stale lease, release, beat.
export THOPUS_CLUSTERS=1
check "lease file in the git common dir" "$(as "$T/wt2" gh_lease_file thopus)" "$LEASE"
check "second cluster's lease beside it" "$(as "$T/wt2" gh_lease_file thopus-2)" "$LEASE2"
as "$T/wt2" gh_cluster holder >/dev/null; check "holder, none" $? 1
check "name, no lease: the default" "$(as "$T/wt2" gh_cluster name)" thopus
claim "$T/wt2" 50 "$GH_NOW"
out=$(as "$T/wt2" gh_cluster acquire --wait 0 2>"$T/err"); check "acquire, no human opt-in: refused" "$?|$out|$([ -e "$LEASE" ] && echo leased)" "5||"
grep -q "THOPUS_HUMAN_CLUSTER=1" "$T/err"; check "acquire, no human opt-in: names it" $? 0
THOPUS_HUMAN_CLUSTER=0 as "$T/wt2" gh_cluster acquire --wait 0 >/dev/null 2>&1; check "acquire, opt-in not 1: refused" $? 5
export THOPUS_HUMAN_CLUSTER=1 # the rest of the pool tests are a human's
out=$(as "$T/wt2" gh_cluster acquire --wait 0 2>"$T/err"); check "acquire, free" "$? $out" "0 thopus"
case $(cat "$T/err") in "github: Kind cluster thopus is leased to heron-50 (#50, $T/wt2), heartbeat 0m ago."*) r=yes ;; *) r=no ;; esac
check "acquire names the lease" $r yes
check "lease names cluster, agent, issue, worktree" "$(jq -c '[.cluster, .name, .issue, .worktree]' "$LEASE")" "[\"thopus\",\"heron-50\",50,\"$T/wt2\"]"
check "holder, other checkout" "$(gh_cluster holder)" "thopus: heron-50 (#50, $T/wt2), heartbeat 0m ago"
check "holder, this checkout" "$(as "$T/wt2" gh_cluster holder)" "thopus: heron-50 (#50, $T/wt2), heartbeat 0m ago (this checkout)"
check "acquire again, own lease" "$(as "$T/wt2" gh_cluster acquire --wait 0 2>/dev/null)" thopus
gh_cluster acquire --wait 0 2>"$T/err"; check "acquire, held: exit 4" $? 4
grep -q "thopus: heron-50 (#50, $T/wt2)" "$T/err"; check "acquire, held: names the holder" $? 0
gh_cluster acquire --wait x 2>/dev/null; check "acquire, bad wait" $? 64
THOPUS_LEASE_TTL=bogus gh_cluster acquire --wait 0 2>/dev/null; check "acquire, bad TTL" $? 64
THOPUS_CLUSTERS=0 gh_cluster acquire --wait 0 2>/dev/null; check "acquire, bad THOPUS_CLUSTERS" $? 64
check "bad TTL: the lease counts as live" "$(THOPUS_LEASE_TTL=bogus gh_lease_holder thopus | cut -d' ' -f1)" heron-50
# The release waits for acquire's waiting line, not for a second, so a loaded
# device can't release before acquire looks (#1409).
: >"$T/err"
(said "waiting up to" "$T/err"; as "$T/wt2" gh_cluster release >/dev/null) &
GH_LEASE_POLL=0.2 gh_cluster acquire --wait 60s >/dev/null 2>"$T/err"; check "acquire waits for a release" $? 0
wait
grep -q "every Kind cluster in the pool is leased (thopus: heron-50.*); waiting up to 60s" "$T/err"; check "acquire says it waits" $? 0
check "acquire after the wait: lease is main's" "$(jq -r .worktree "$LEASE")" "$T/main"
check "name, own lease" "$(gh_cluster name)" thopus
gh_cluster release >/dev/null; check "release" "$([ -e "$LEASE" ] && echo kept || echo gone)" gone
lease "$T/wt2" 50 $((GH_NOW - 3 * 3600))
gh_cluster holder >/dev/null; check "stale lease: no holder" $? 1
gh_cluster acquire --wait 0 >/dev/null 2>&1; check "stale lease taken over" "$? $(jq -r .worktree "$LEASE")" "0 $T/main"
lease "$T/gone" 50 "$GH_NOW"
gh_cluster acquire --wait 0 >/dev/null 2>&1; check "lease of a removed worktree taken over" "$? $(jq -r .worktree "$LEASE")" "0 $T/main"
lease "$T/wt2" 50 "$GH_NOW"
gh_cluster release >/dev/null; check "release leaves another checkout's lease" "$(jq -r .worktree "$LEASE")" "$T/wt2"
lease "$T/main" 50 $((GH_NOW - 3600))
THOPUS_HEADLESS=1 gh_beat; check "beat, the relay's: no lease touched (#1128)" "$(jq .beat "$LEASE")" $((GH_NOW - 3600))
# The heartbeat hook runs beat without the opt-in a human gave acquire inline.
THOPUS_HUMAN_CLUSTER= gh_beat; check "beat refreshes the lease" "$(jq .beat "$LEASE")" "$GH_NOW"
lease "$T/wt2" 50 $((GH_NOW - 3600)); b=$(jq .beat "$LEASE")
gh_beat; check "beat leaves another checkout's lease" "$(jq .beat "$LEASE")" "$b"
# A heartbeat 45 s old across a minute boundary is 0m old; 90 s old, 1m (#1194).
lease "$T/wt2" 50 $((GH_NOW + 30))
check "holder, 45 s on, past a minute boundary" "$(GH_NOW=$((GH_NOW + 75)) gh_cluster holder)" "thopus: heron-50 (#50, $T/wt2), heartbeat 0m ago"
check "holder, 90 s on" "$(GH_NOW=$((GH_NOW + 120)) gh_cluster holder)" "thopus: heron-50 (#50, $T/wt2), heartbeat 1m ago"
rm -f "$LEASE"

# A pool of two: two leases at once get different clusters, a third waits, a
# released cluster is reused, and a missing one is created on its first lease.
export THOPUS_CLUSTERS=2
clear; rm -f "$T/made"; claim "$T/wt2" 50 "$GH_NOW"; claim "$T/wt3" 51 "$GH_NOW"
check "pool, thopus-2 not created" "$(gh_cluster pool | tail -1)" "thopus-2: free, not created yet (its first lease creates it)"
check "two at once: the first gets thopus" "$(as "$T/wt2" gh_cluster acquire --wait 0 2>/dev/null)" thopus
check "two at once: no cluster made for an existing one" "$(cat "$T/made" 2>/dev/null)" ""
out=$(as "$T/wt3" gh_cluster acquire --wait 0 2>"$T/err"); check "two at once: the second gets thopus-2" "$? $out" "0 thopus-2"
check "a missing cluster is created on its first lease" "$(cat "$T/made")" "-C $T/main cluster gitea seed KIND_CLUSTER=thopus-2"
grep -q "Kind cluster thopus-2 does not exist yet; creating it" "$T/err"; check "acquire says it creates" $? 0
check "second lease names its cluster" "$(jq -r '"\(.cluster) \(.worktree)"' "$LEASE2")" "thopus-2 $T/wt3"
check "name, each checkout its own" "$(as "$T/wt2" gh_cluster name) $(as "$T/wt3" gh_cluster name)" "thopus thopus-2"
check "holder lists both" "$(gh_cluster holder | cut -d' ' -f1-2 | tr '\n' ' ')" "thopus: heron-50 thopus-2: heron-51 "
check "holder NAME" "$(gh_cluster holder thopus-2 | cut -d: -f1)" thopus-2
check "pool, both leased" "$(gh_cluster pool | grep -c ': leased to ')" 2
gh_cluster acquire --wait 0 2>"$T/err"; check "a third: exit 4" $? 4
grep -q "thopus: heron-50.*; thopus-2: heron-51" "$T/err"; check "a third: names both holders" $? 0
: >"$T/err"
(said "waiting up to" "$T/err"; as "$T/wt3" gh_cluster release >/dev/null) &
out=$(GH_LEASE_POLL=0.2 gh_cluster acquire --wait 60s 2>"$T/err"); check "a third waits, then reuses the released cluster" "$? $out" "0 thopus-2"
wait
check "reused cluster not created again" "$(wc -l <"$T/made")" 1
as "$T/wt2" gh_cluster release >/dev/null
check "release leaves the other checkout's cluster" "$([ -e "$LEASE" ] && echo kept || echo gone) $(jq -r .worktree "$LEASE2")" "gone $T/main"
gh_cluster release >/dev/null
echo thopus-2 >"$T/kind-clusters"
check "a free cluster that exists goes first" "$(gh_cluster acquire --wait 0 2>/dev/null)" thopus-2
gh_cluster release >/dev/null
: >"$T/kind-clusters"; touch "$T/make-fails"
gh_cluster acquire --wait 0 >/dev/null 2>"$T/err"; check "create fails: exit 1" $? 1
check "create fails: lease dropped" "$([ -e "$LEASE" ] && echo kept || echo gone)" gone
rm -f "$T/make-fails"; echo thopus >"$T/kind-clusters"
lease "$T/main" 50 "$GH_NOW" "$LEASE2"
check "pool shrunk: a lease outside it is dropped for one inside" "$(THOPUS_CLUSTERS=1 gh_cluster acquire --wait 0 2>/dev/null) $([ -e "$LEASE2" ] && echo kept || echo gone)" "thopus gone"
gh_cluster release >/dev/null

# --fresh: a cluster not created yet goes first; else the leased one, and only
# it, is deleted and created again; with every cluster held it waits and exits 4.
rm -f "$T/made"; echo thopus >"$T/kind-clusters"
out=$(gh_cluster acquire --wait 0 --fresh 2>"$T/err"); check "fresh: a not-yet-created cluster first" "$? $out" "0 thopus-2"
check "fresh, not created: created, nothing deleted" "$(cat "$T/made")" "-C $T/main cluster gitea seed KIND_CLUSTER=thopus-2"
gh_cluster release >/dev/null; rm -f "$T/made"
lease "$T/wt2" 50 "$GH_NOW"
out=$(gh_cluster acquire --fresh --wait 0 2>"$T/err"); check "fresh: an existing free cluster when all exist" "$? $out" "0 thopus-2"
check "fresh: recreates only the cluster it leased" "$(cat "$T/made")" "-C $T/main cluster-delete KIND_CLUSTER=thopus-2
-C $T/main cluster gitea seed KIND_CLUSTER=thopus-2"
check "fresh: the held cluster is left alone" "$(sort "$T/kind-clusters" | tr '\n' ' ') $(jq -r .worktree "$LEASE")" "thopus thopus-2  $T/wt2"
grep -q "deleting Kind cluster thopus-2, which this checkout now leases (no other checkout holds it)" "$T/err"; check "fresh: says what it deletes and why" $? 0
rm -f "$T/made"
check "fresh, own lease: recreated again" "$(gh_cluster acquire --wait 0 --fresh 2>/dev/null) $(head -1 "$T/made")" "thopus-2 -C $T/main cluster-delete KIND_CLUSTER=thopus-2"
rm -f "$T/made"
as "$T/wt3" gh_cluster acquire --wait 0 --fresh 2>"$T/err"; check "fresh, every cluster held: exit 4" $? 4
check "fresh, every cluster held: nothing deleted" "$(cat "$T/made" 2>/dev/null)" ""
touch "$T/make-fails"
gh_cluster acquire --wait 0 --fresh >/dev/null 2>"$T/err"; check "fresh, delete fails: exit 1" $? 1
check "fresh, delete fails: lease dropped" "$([ -e "$LEASE2" ] && echo kept || echo gone)" gone
rm -f "$T/make-fails" "$LEASE" "$T/made"; echo thopus >"$T/kind-clusters"

# --bare, with or without --fresh: as --fresh, and created with make cluster
# only: no testenv Gitea, no seed, for a release install.
out=$(gh_cluster acquire --wait 0 --fresh --bare 2>"$T/err"); check "bare: a not-yet-created cluster first" "$? $out" "0 thopus-2"
check "bare, not created: make cluster only" "$(cat "$T/made")" "-C $T/main cluster KIND_CLUSTER=thopus-2"
grep -q "creating Kind cluster thopus-2 with nothing installed" "$T/err"; check "bare: says it installs nothing" $? 0
rm -f "$T/made"
check "bare, own lease: recreated bare" "$(gh_cluster acquire --wait 0 --bare 2>/dev/null) $(cat "$T/made")" "thopus-2 -C $T/main cluster-delete KIND_CLUSTER=thopus-2
-C $T/main cluster KIND_CLUSTER=thopus-2"
touch "$T/make-fails"; gh_cluster release >/dev/null; : >"$T/kind-clusters"
gh_cluster acquire --wait 0 --bare >/dev/null 2>"$T/err"; check "bare, create fails: exit 1" $? 1
check "bare, create fails: lease dropped" "$([ -e "$LEASE" ] && echo kept || echo gone)" gone
rm -f "$T/make-fails" "$LEASE" "$LEASE2" "$T/made"; echo thopus >"$T/kind-clusters"

# A cluster made bare stays marked bare after its lease: a plain acquire
# prefers any other free cluster, and recreates a bare one it must take with
# Gitea and the seed; one this checkout already holds is kept, with a warning.
BARE=$T/main/.git/c4-cluster.bare
BARE2=$T/main/.git/c4-cluster-thopus-2.bare
check "bare mark beside the lease" "$(gh_bare_file thopus) $(gh_bare_file thopus-2)" "$BARE $BARE2"
check "bare: the mark outlives the lease" "$([ -e "$BARE2" ] && echo kept || echo gone)" kept
rm -f "$BARE2"; printf 'thopus\nthopus-2\n' >"$T/kind-clusters"; touch "$BARE"
check "pool says free, bare" "$(gh_cluster pool | head -1)" "thopus: free, bare (acquire --bare: no testenv Gitea or seed); a plain acquire takes it last and recreates it"
out=$(gh_cluster acquire --wait 0 2>/dev/null); check "plain: a free testenv cluster before a bare one" "$? $out $(cat "$T/made" 2>/dev/null)" "0 thopus-2 "
gh_cluster release >/dev/null
echo thopus >"$T/kind-clusters"
out=$(gh_cluster acquire --wait 0 2>/dev/null); check "plain: a cluster not created yet before a bare one" "$? $out $(cat "$T/made")" "0 thopus-2 -C $T/main cluster gitea seed KIND_CLUSTER=thopus-2"
gh_cluster release >/dev/null; rm -f "$T/made"
lease "$T/wt2" 50 "$GH_NOW" "$LEASE2"
out=$(gh_cluster acquire --wait 0 2>"$T/err"); check "plain, only a bare one free: it" "$? $out" "0 thopus"
check "plain, only a bare one free: recreated as a testenv one" "$(cat "$T/made")" "-C $T/main cluster-delete KIND_CLUSTER=thopus
-C $T/main cluster gitea seed KIND_CLUSTER=thopus"
grep -q "Kind cluster thopus was created bare (acquire --bare), with no testenv Gitea or seed, and is the only free one; recreating it" "$T/err"; check "plain, bare: says why it recreates" $? 0
check "plain, bare recreated: the mark is gone" "$([ -e "$BARE" ] && echo kept || echo gone) $(gh_cluster pool | head -1 | cut -d' ' -f1-3)" "gone thopus: leased to"
gh_cluster release >/dev/null; rm -f "$T/made"
gh_cluster acquire --wait 0 --bare >/dev/null 2>&1; rm -f "$T/made"
case $(gh_cluster pool | head -1) in "thopus: leased to "*"(this checkout), bare (acquire --bare: no testenv Gitea or seed)") r=yes ;; *) r=no ;; esac
check "pool says leased, bare" $r yes
out=$(gh_cluster acquire --wait 0 2>"$T/err"); check "plain, own bare lease: kept as it is" "$? $out $(cat "$T/made" 2>/dev/null)" "0 thopus "
grep -q "which this checkout already leased, was created bare (acquire --bare): no testenv Gitea or seed. Kept as it is; acquire --fresh makes it a testenv one" "$T/err"; check "plain, own bare lease: warns" $? 0
gh_cluster acquire --wait 0 --fresh >/dev/null 2>&1; check "fresh: a bare cluster becomes a testenv one" "$([ -e "$BARE" ] && echo kept || echo gone) $(tail -1 "$T/made")" "gone -C $T/main cluster gitea seed KIND_CLUSTER=thopus"
rm -f "$LEASE" "$LEASE2" "$BARE" "$BARE2" "$T/made"; echo thopus >"$T/kind-clusters"

# take claims an issue without a cluster, and while another checkout holds the lease.
clear; lease "$T/wt2" 50 "$GH_NOW"
rm -f "$T/posted"; out=$(THOPUS_CLUSTER=none gh_take 60 2>/dev/null); check "take 60, no cluster" "$? $(cut -f1 <<<"$out" | grep -c .)" "0 1"
rm -f "$T/main/.relay/claim"
rm -f "$T/posted"; gh_take 60 >/dev/null 2>&1; check "take 60, lease held elsewhere" $? 0
rm -f "$T/main/.relay/claim"
gh_label 61 kind/docs >/dev/null 2>&1; check "label" $? 0

# release, handoff, close and needs-human drop this checkout's lease when it works on that issue.
clear; claim "$T/main" 72 "$GH_NOW"; lease "$T/main" 72 "$GH_NOW"
echo landed | gh_close 72 - >/dev/null 2>&1; check "close drops the lease" "$([ -e "$LEASE" ] && echo kept || echo gone)" gone
clear; claim "$T/main" 71 "$GH_NOW"; lease "$T/main" 71 "$GH_NOW"
echo landed | gh_close 71 - >/dev/null 2>&1; check "close fails, lease kept" "$([ -e "$LEASE" ] && echo kept || echo gone)" kept
clear; lease "$T/main" 73 "$GH_NOW"
echo h | gh_handoff 73 - >/dev/null 2>&1; check "handoff drops the lease" "$([ -e "$LEASE" ] && echo kept || echo gone)" gone
clear; lease "$T/main" 77 "$GH_NOW"
echo h | gh_handoff 77 - >/dev/null 2>&1; check "handoff kept for later drops the lease" "$? $([ -e "$LEASE" ] && echo kept || echo gone)" "3 gone"
clear; lease "$T/main" 73 "$GH_NOW"
gh_release >/dev/null 2>&1; check "release without a claim drops the lease" "$([ -e "$LEASE" ] && echo kept || echo gone)" gone
clear; claim "$T/main" 51 "$GH_NOW"; lease "$T/main" 51 "$GH_NOW"; : >"$T/calls"
real_set_status 51 needs-maintainer >/dev/null 2>&1
check "needs-maintainer drops the lease and the claim" \
  "$([ -e "$LEASE" ] && echo kept || echo gone) $([ -e "$T/main/.relay/claim" ] && echo kept || echo released)" "gone released"
check "needs-maintainer swaps the status" "$(cat "$T/calls")" \
  "PUT repos/JairJosafath/thopus/issues/51/labels {\"labels\":[\"status/needs-maintainer\"]}"
clear; claim "$T/main" 51 "$GH_NOW"; lease "$T/main" 51 "$GH_NOW"
real_set_status 51 needs-human >/dev/null 2>&1
check "needs-human drops the lease and the claim" \
  "$([ -e "$LEASE" ] && echo kept || echo gone) $([ -e "$T/main/.relay/claim" ] && echo kept || echo released)" "gone released"
# ready needs a kind/* label: take names the branch by it, the release notes file by it.
clear; : >"$T/calls"
out=$(real_set_status 51 ready 2>&1); rc=$?
check "ready without a kind label is refused" "$rc $(grep -c 'no kind/\* label' <<<"$out") $(grep -c . "$T/calls")" "1 1 0"
clear; : >"$T/calls"
real_set_status 72 ready >/dev/null 2>&1; rc=$?
check "ready with a kind label" "$rc $(cat "$T/calls")" "0 PUT repos/JairJosafath/thopus/issues/72/labels {\"labels\":[\"kind/bug\",\"status/ready\"]}"
# Marking, handing off or closing another issue keeps this checkout's lease and claim.
clear; claim "$T/main" 52 "$GH_NOW"; lease "$T/main" 52 "$GH_NOW"
real_set_status 51 needs-human >/dev/null 2>&1
check "needs-human on another issue keeps the lease and the claim" \
  "$([ -e "$LEASE" ] && echo kept || echo gone) $([ -e "$T/main/.relay/claim" ] && echo kept || echo released)" "kept kept"
clear; lease "$T/main" 52 "$GH_NOW"
real_set_status 51 needs-maintainer >/dev/null 2>&1
check "needs-maintainer on another issue, no claim, keeps the lease" "$([ -e "$LEASE" ] && echo kept || echo gone)" kept
clear; claim "$T/main" 51 "$GH_NOW"; lease "$T/main" null "$GH_NOW"
real_set_status 51 needs-human >/dev/null 2>&1
check "needs-human, claim on it, lease taken before the claim: dropped" "$([ -e "$LEASE" ] && echo kept || echo gone)" gone
clear; claim "$T/main" 52 "$GH_NOW"; lease "$T/main" 52 "$GH_NOW"
echo h | gh_handoff 73 - >/dev/null 2>&1; check "handoff of another issue keeps the lease" "$([ -e "$LEASE" ] && echo kept || echo gone)" kept
clear; claim "$T/main" 52 "$GH_NOW"; lease "$T/main" 52 "$GH_NOW"
echo landed | gh_close 72 - >/dev/null 2>&1; check "close of another issue keeps the lease" "$([ -e "$LEASE" ] && echo kept || echo gone)" kept
# The relay's release, handoff, close and status touch no lease, even one
# naming its checkout and issue (#1128): only a human's checkout holds one.
clear; claim "$T/main" 72 "$GH_NOW"; lease "$T/main" 72 "$GH_NOW"
echo landed | THOPUS_HEADLESS=1 gh_close 72 - >/dev/null 2>&1
check "close, the relay's: the claim released, no lease touched" \
  "$([ -e "$T/main/.relay/claim" ] && echo kept || echo released) $([ -e "$LEASE" ] && echo kept || echo gone)" "released kept"
clear; lease "$T/main" 73 "$GH_NOW"
echo h | THOPUS_HEADLESS=1 gh_handoff 73 - >/dev/null 2>&1; check "handoff, the relay's: no lease touched" "$([ -e "$LEASE" ] && echo kept || echo gone)" kept
clear; lease "$T/main" 73 "$GH_NOW"
THOPUS_HEADLESS=1 gh_release >/dev/null 2>&1; check "release, the relay's: no lease touched" "$([ -e "$LEASE" ] && echo kept || echo gone)" kept
clear; claim "$T/main" 51 "$GH_NOW"; lease "$T/main" 51 "$GH_NOW"
THOPUS_HEADLESS=1 real_set_status 51 needs-maintainer >/dev/null 2>&1
check "needs-maintainer, the relay's: the claim released, no lease touched" \
  "$([ -e "$T/main/.relay/claim" ] && echo kept || echo released) $([ -e "$LEASE" ] && echo kept || echo gone)" "released kept"
real_set_status 51 bogus 2>/dev/null; check "status, unknown" $? 1
rm -f "$LEASE" "$T/posted" "$T/edited" "$T/calls"

# The status swap is one PUT of the whole label list, which GitHub applies
# whole: a second writer that swaps #40's status between the first's read and
# its write leaves the first's status, one label, never two or none. A
# stateful fake keeps #40's labels in a file, answers a DELETE of a label #40
# doesn't have with an error as GitHub does, and runs SECOND once, right after
# the first writer's read.
(
  L=$T/labels-40
  gh_api() {
    local url m=GET st l s
    for a in "$@"; do case $a in repos/*) url=$a ;; esac; done
    [[ " $* " =~ \ --method\ ([A-Z]+)\  ]] && m=${BASH_REMATCH[1]}
    echo "$m" >>"$T/methods"
    case $m in
      GET)
        st=$(cat "$L")
        if [ -n "${SECOND:-}" ]; then s=$SECOND; SECOND=; eval "$s" >/dev/null 2>&1; fi
        echo "$st" ;;
      PUT) [ -e "$T/put-fails" ] && return 1; jq -r '.labels[]' >"$L" ;;
      POST) jq -r '.labels[]' >>"$L" ;;
      DELETE)
        l=${url##*/labels/}; l=${l//%2F//}
        grep -qxF -- "$l" "$L" || return 1
        { grep -vxF -- "$l" "$L" || :; } >"$L.new"; mv "$L.new" "$L" ;;
    esac
  }
  # race START SECOND FIRST...: #40 labeled START, run FIRST with SECOND
  # between its read and its write; prints FIRST's exit code and the labels.
  race() {
    local start=$1 second=$2 rc
    shift 2
    tr ' ' '\n' <<<"$start" >"$L"
    SECOND=$second "$@" >/dev/null 2>&1; rc=$?
    echo "$rc $(paste -sd' ' "$L")"
  }
  check "status, another status swapped in between: the first's" \
    "$(race 'kind/bug priority/1 status/ready' 'real_set_status 40 proposed' real_set_status 40 in-progress)" \
    "0 kind/bug priority/1 status/in-progress"
  check "status, none before, another status added in between: one, the first's" \
    "$(race kind/bug 'real_set_status 40 in-progress' real_set_status 40 ready)" "0 kind/bug status/ready"
  check "status, closed's unstatus in between: the status" \
    "$(race 'kind/bug status/ready' 'gh_unstatus 40' real_set_status 40 in-progress)" "0 kind/bug status/in-progress"
  check "unstatus, a status swapped in between: none" \
    "$(race 'kind/bug status/ready' 'real_set_status 40 in-progress' gh_unstatus 40)" "0 kind/bug"
  check "unstatus, only status labels: none" "$(race 'status/ready status/in-progress' '' gh_unstatus 40)" "0 "
  touch "$T/put-fails"
  check "status, the write fails: the old status kept" \
    "$(race 'kind/bug status/ready' '' real_set_status 40 in-progress)" "1 kind/bug status/ready"
  rm "$T/put-fails"
  : >"$T/methods"
  check "status, already the only one: read, no write" \
    "$(race 'kind/bug status/ready' '' real_set_status 40 ready) $(paste -sd' ' "$T/methods")" "0 kind/bug status/ready GET"
  : >"$T/methods"
  check "unstatus, no status label: read, no write" \
    "$(race kind/bug '' gh_unstatus 40) $(paste -sd' ' "$T/methods")" "0 kind/bug GET"
  check "status, two before: one" "$(race 'status/ready kind/bug status/in-progress' '' real_set_status 40 in-progress)" \
    "0 kind/bug status/in-progress"
  exit $fail
) || fail=1
rm -f "$T/labels-40" "$T/methods"

# escalated: the open issues waiting on the maintainer, with when each last got
# that label; one whose events don't say gets 0.
echo '[[{"event":"labeled","label":{"name":"status/needs-maintainer"},"created_at":"2026-10-06T08:00:00Z"},
  {"event":"commented","created_at":"2026-10-06T08:30:00Z"},
  {"event":"labeled","label":{"name":"status/ready"},"created_at":"2026-10-06T08:40:00Z"},
  {"event":"labeled","label":{"name":"status/needs-maintainer"},"created_at":"2026-10-06T09:00:00Z"}]]' >"$T/events-88.json"
check "escalated" "$(OPEN='[[{"number":88,"labels":[{"name":"status/needs-maintainer"}]},
  {"number":89,"labels":[{"name":"status/needs-maintainer"}]},
  {"number":91,"labels":[{"name":"status/needs-human"}]},
  {"number":92,"labels":[{"name":"status/needs-maintainer"}],"pull_request":{}}]]' gh_escalated)" \
  "88 $(date -d 2026-10-06T09:00:00Z +%s)
89 0"
check "escalated, none" "$(OPEN='[[]]' gh_escalated)" ""
# The list query names the label with a literal slash: GitHub matches nothing
# for labels=status%2Fneeds-maintainer (#1802).
check "escalated: labels=status/needs-maintainer, slash unencoded (#1802)" "$(
  gh_api() { local a; for a; do case $a in repos/*) echo "$a" >>"$T/escalated-urls" ;; esac; done; echo '[[]]'; }
  gh_escalated >/dev/null; cat "$T/escalated-urls"
)" "repos/$THOPUS_GITHUB_REPO/issues?state=open&labels=status/needs-maintainer&sort=created&direction=asc&per_page=100"

rm -rf "$T"/{main,wt2,wt3}/.relay "$T/posted"
# The other take holds the lock until told to let go, and this one is seen
# waiting while it holds it, not timed (#1409).
(exec 9>"$T/main/.git/c4-take.lock"; flock 9; echo held >"$T/held"; said . "$T/go") &
said . "$T/held"
gh_take 61 >/dev/null 2>&1 &
taker=$!
sleep 1
kill -0 "$taker" 2>/dev/null; check "take waits for another checkout's take" $? 0
echo go >"$T/go"
wait
rm -f "$T/held" "$T/go"
rm -rf "$T"/{main,wt2,wt3}/.relay
claim "$T/main" 71 "$GH_NOW"
echo landed | gh_close 71 - >/dev/null 2>&1; check "close fails" $? 1
check "close fails, claim kept" "$(jq .issue "$T/main/.relay/claim")" 71
claim "$T/main" 72 "$GH_NOW"; : >"$T/calls"
echo landed | gh_close 72 - >/dev/null 2>&1; check "close" $? 0
check "close, claim released" "$([ -e "$T/main/.relay/claim" ] && echo kept || echo released)" released
R=repos/$THOPUS_GITHUB_REPO
check "close drops every status label" "$(grep PUT "$T/calls")" "PUT $R/issues/72/labels {\"labels\":[\"kind/bug\"]}"
claim "$T/main" 75 "$GH_NOW"; lease "$T/main" 75 "$GH_NOW"; : >"$T/calls"
echo landed | gh_close 75 - >/dev/null 2>&1; check "close, already closed" $? 0
check "close, already closed, claim and lease released" \
  "$([ -e "$T/main/.relay/claim" ] && echo kept || echo released) $([ -e "$LEASE" ] && echo kept || echo gone)" "released gone"
check "close, already closed, drops every status label" "$(grep PUT "$T/calls")" "PUT $R/issues/75/labels {\"labels\":[\"kind/bug\"]}"
: >"$T/calls"
gh_duplicate 72 61 >/dev/null 2>&1; check "duplicate" $? 0
check "duplicate drops every status label" "$(grep PUT "$T/calls")" "PUT $R/issues/72/labels {\"labels\":[\"kind/bug\"]}"
# closed: what the Issue closed workflow runs after a pull request's Closes #N.
: >"$T/calls"
gh_closed 73 >/dev/null 2>&1; check "closed" $? 0
check "closed drops every status label" "$(grep PUT "$T/calls")" "PUT $R/issues/73/labels {\"labels\":[\"kind/bug\"]}"
: >"$T/calls"
gh_closed 74 >/dev/null 2>&1; check "closed, open issue" "$? $(cat "$T/calls")" "0 "
gh_closed x 2>/dev/null; check "closed, not a number" $? 1
rm -rf "$T"/{main,wt2,wt3}/.relay "$T/posted" "$T/edited"
claim "$T/main" 73 "$GH_NOW"
gh_take 61 >/dev/null 2>&1; check "take, own claim on a closed issue" $? 0
check "take, closed issue's claim released" "$(jq -r .body "$T/edited" | grep -c 'heron-73\*\* released this issue: finished')" 1
check "take, the released claim keeps the host it was held on (#1199)" "$(jq -r .body "$T/edited" | sed -n 2p)" \
  "**heron-73** released this issue: finished · host \`far\` · branch \`b\`"
check "take, new claim" "$(jq .issue "$T/main/.relay/claim")" 61
rm -rf "$T"/{main,wt2,wt3}/.relay "$T/posted" "$T/edited"
touch "$T/hold74"; claim "$T/main" 74 "$GH_NOW"
gh_take 61 >/dev/null 2>&1; check "take, own claim on an open issue" $? 1
check "take, open issue's claim kept" "$(jq .issue "$T/main/.relay/claim")" 74
rm -f "$T/hold74"

# Flush: a kept handoff, once posted, releases this checkout's claim on its
# issue as handed off, and leaves a claim on another issue alone.
pending() { mkdir -p "$T/main/.relay"; echo handoff >"$T/main/.relay/pending-handoff-$1.md"; }
rm -rf "$T"/{main,wt2,wt3}/.relay "$T/posted" "$T/edited"
claim "$T/main" 73 "$GH_NOW"; pending 73
out=$(gh_flush 2>&1); check "flush" $? 0
check "flush prints the URL" "$(head -1 <<<"$out")" "posted the pending handoff on #73: 999"
check "flush says it released" "$(sed -n 2p <<<"$out")" "released #73: handed off"
check "flush, claim released as handed off" "$(jq -r .body "$T/edited" | grep -c 'heron-73\*\* released this issue: handed off')" 1
check "flush, claim file gone" "$([ -e "$T/main/.relay/claim" ] && echo kept || echo released)" released
check "flush, pending file gone" "$([ -e "$T/main/.relay/pending-handoff-73.md" ] && echo kept || echo gone)" gone
rm -rf "$T"/{main,wt2,wt3}/.relay "$T/posted" "$T/edited"
touch "$T/hold74"; claim "$T/main" 74 "$GH_NOW"; pending 73
out=$(gh_flush 2>&1); check "flush, claim on another issue" "$? $out" "0 posted the pending handoff on #73: 999"
check "flush, other claim kept" "$(jq .issue "$T/main/.relay/claim")" 74
check "flush, other claim not edited" "$([ -e "$T/edited" ] && echo edited || echo untouched)" untouched
rm -f "$T/hold74"
rm -rf "$T"/{main,wt2,wt3}/.relay
claim "$T/main" 77 "$GH_NOW"; pending 77
gh_flush >/dev/null 2>&1; check "flush fails" $? 1
check "flush fails, claim kept" "$(jq .issue "$T/main/.relay/claim")" 77
check "flush fails, pending kept" "$([ -e "$T/main/.relay/pending-handoff-77.md" ] && echo kept || echo gone)" kept
rm -rf "$T"/{main,wt2,wt3}/.relay

# Pick order (#1329): by priority/N, 1 first, an issue with no priority label
# counting as 5 and the lowest of several labels counting; within a number, an
# in-progress issue nobody holds before a ready one, oldest first; proposed
# and needs-human issues are never picked, nor ones that depend on an open
# issue.
rm -rf "$T"/{main,wt2,wt3}/.relay "$T/posted" "$T/edited"
issues() { jq -c '[[.[] | {number: .[0], title: "t", html_url: "u", body: (.[2] // ""), labels: (.[1] | map({name: .}))}]]'; }
# picked JSON [N...]: what pick returns from the open issues JSON without N...
picked() { OPEN=$(jq --argjson drop "[${2:-}]" 'map(select(.[0] as $n | $drop | index($n) | not))' <<<"$1" | issues) gh_pick | cut -f1,4; }
all='[[80, ["status/needs-human", "priority/1"]], [81, ["status/proposed", "priority/1"]], [82, ["status/ready"]],
  [83, ["status/ready", "priority/1"], "Depends on #81"], [84, ["status/ready", "priority/1"]],
  [85, ["status/in-progress"]]]'
check "pick, ready + priority/1 first (#1329)" "$(picked "$all")" "84	ready"
check "pick, then in-progress" "$(picked "$all" 84)" "85	in-progress"
check "pick, in-progress + priority/1 before ready + priority/1 (#1329)" \
  "$(picked "$(jq '. + [[86, ["status/in-progress", "priority/1"]]]' <<<"$all")")" "86	in-progress"
check "pick, then ready" "$(picked "$all" 83,84,85)" "82	ready"
picked "$all" 82,83,84,85 >/dev/null
check "pick, only proposed and needs-human" $? 1

# The scale (#1329): 1 before 3 before none (5) before 7, oldest last here so
# age never decides; 10 after 9, by number, not by text.
scale='[[82, ["status/ready", "priority/7"]], [83, ["status/ready"]], [84, ["status/ready", "priority/3"]],
  [85, ["status/ready", "priority/1"]]]'
check "pick, priority/1 before 3 (#1329)" "$(picked "$scale")" "85	ready"
check "pick, priority/3 before none (#1329)" "$(picked "$scale" 85)" "84	ready"
check "pick, none (5) before priority/7 (#1329)" "$(picked "$scale" 84,85)" "83	ready"
check "pick, priority/7 last (#1329)" "$(picked "$scale" 83,84,85)" "82	ready"
check "pick, priority/9 before 10 (#1329)" \
  "$(picked '[[82, ["status/ready", "priority/10"]], [83, ["status/ready", "priority/9"]]]')" "83	ready"
check "pick, an older issue with none waits for a newer priority/4 (#1329)" \
  "$(picked '[[82, ["status/ready"]], [89, ["status/ready", "priority/4"]]]')" "89	ready"
check "pick, an older priority/6 waits for a newer one with none (#1329)" \
  "$(picked '[[82, ["status/ready", "priority/6"]], [89, ["status/ready"]]]')" "89	ready"
check "pick, the lowest of two labels counts (#1329)" \
  "$(picked '[[82, ["status/ready", "priority/3"]], [83, ["status/ready", "priority/7", "priority/2"]]]')" "83	ready"
check "pick, two at one number: the oldest (#1329)" \
  "$(picked '[[82, ["status/ready", "priority/3"]], [83, ["status/ready", "priority/3"]]]')" "82	ready"

# Within a number, an in-progress issue nobody holds comes before a ready one,
# its STATUS in-progress at every number (#1309), but never before a lower
# number.
level='[[86, ["status/ready", "priority/3"]], [87, ["status/in-progress", "priority/3"]],
  [88, ["status/in-progress"]], [89, ["status/ready"]]]'
check "pick, in-progress before ready at priority/3 (#1329, #1309)" "$(picked "$level")" "87	in-progress"
check "pick, ready + priority/3 before in-progress with none (#1329)" "$(picked "$level" 87)" "86	ready"
check "pick, in-progress before an older ready at none (#1329)" \
  "$(picked '[[82, ["status/ready"]], [88, ["status/in-progress"]]]')" "88	in-progress"

# A parent issue split into a plan and steps stays open and in progress with
# no claim, its body a "Depends on #S" line per step: pick skips it while a
# step is open and offers it again once every step closed.
parent='[[90, ["status/in-progress"], "Plan: docs/plans/p.md\nDepends on #91\nDepends on #92"],
  [91, ["status/ready"]], [92, ["status/proposed"]]]'
check "pick, parent waits on its steps" "$(OPEN=$(issues <<<"$parent") gh_pick | cut -f1,4)" "91	ready"
OPEN=$(jq 'map(select(.[0] != 91))' <<<"$parent" | issues) gh_pick >/dev/null
check "pick, parent waits on its last step" $? 1
check "pick, parent once its steps closed" "$(OPEN=$(jq 'map(select(.[0] == 90))' <<<"$parent" | issues) gh_pick | cut -f1,4)" "90	in-progress"

# Proposed: the open status/proposed issues, oldest first, for the relay's triage.
check "proposed" "$(OPEN=$(jq '. + [[86, ["status/proposed", "kind/bug"]]]' <<<"$all" | issues) gh_proposed | tr '\n' ' ')" "81 86 "
check "proposed, none" "$(OPEN=$(jq 'map(select(.[0] != 81))' <<<"$all" | issues) gh_proposed)" ""
gh_proposed --since soon 2>/dev/null
check "proposed --since takes epoch seconds" $? 1
# #1359: a busy evening's listings pass Linux's 128 KiB per-argument limit;
# jq reads them from files, not argv.
pad=$(head -c 200000 /dev/zero | tr '\0' x)
padded() { jq -Rc --argjson c "$(claimed "$1")" '. as $p | $c | .[0][0].body += $p' <<<"$pad"; }
check "proposed --since, listings over 128 KiB (#1359)" "$(
  gh_api() {
    case $* in
      *issues\?state=open*) jq -c '.[0][0] += {updated_at: "2026-10-06T07:00:00Z"}' <<<"$(issues <<<'[[81, ["status/proposed"], "Depends on #9"]]')" ;;
      *issues\?state=closed*) echo '[[{"number": 9, "closed_at": "2026-10-06T08:30:00Z"}]]' ;;
      *issues/comments\?since*) jq -Rc '[[{issue_url: "x/issues/81", updated_at: "2026-10-06T08:20:00Z", body: .}]]' <<<"$pad" ;;
      */issues/81/comments*) jq -Rc '[[{body: "<!-- relay-triage -->\n\(.)"}]]' <<<"$pad" ;;
    esac
  }
  gh_proposed --since $((GH_NOW - 3600)) 2>&1)" "81 $(date -d 2026-10-06T08:20:00Z +%s) $(date -d 2026-10-06T08:30:00Z +%s)"

# Blocked: what holds back each ready or in-progress issue that pick skips for
# an open dependency, with the blocker's status, claim and own dependencies;
# --unworked leaves out the blockers in progress under a live claim. Cycles:
# the issues that wait on each other, and --report comments each once.
dep='[[100, ["status/ready"], "Depends on #101"], [101, ["status/proposed"]],
  [102, ["status/ready"], "Depends on #103\nDepends on #104"], [104, ["status/in-progress"]],
  [105, ["status/in-progress"], "Depends on #106"], [106, ["status/ready"], "depends on #105"],
  [107, ["status/ready"], "Depends on #101"], [108, ["status/ready"], "Depends on #109"], [109, []],
  [110, ["status/proposed"], "Depends on #111"], [111, ["status/proposed"], "Depends on #112"],
  [112, ["status/needs-human"], "Depends on #110"]]'
claimed() { jq -nc --arg now "$now" '[[$ARGS.positional[] | tonumber | {id: ., issue_url: "x/issues/\(.)", updated_at: $now,
  body: "<!-- c4-claim -->\n**otter-\(.)** works on this issue"}]]' --args "$@"; }
check "blocked" "$(OPEN=$(issues <<<"$dep") CLAIMS=$(claimed 104 107) gh_blocked)" "100 waits on 101 (status/proposed, no claim)
102 waits on 104 (status/in-progress, claimed by otter-104)
105 waits on 106 (status/ready, no claim, waits on #105)
106 waits on 105 (status/in-progress, no claim, waits on #106)
108 waits on 109 (no status, no claim)"
check "blocked --unworked" "$(OPEN=$(issues <<<"$dep") CLAIMS=$(claimed 104 107) gh_blocked --unworked | cut -d' ' -f1-4)" "100 waits on 101
105 waits on 106
106 waits on 105
108 waits on 109"
check "blocked, a claimed blocker not in progress is unworked" \
  "$(OPEN=$(issues <<<"$dep") CLAIMS=$(claimed 101) gh_blocked --unworked | head -1)" "100 waits on 101 (status/proposed, claimed by otter-101)"
check "blocked, none" "$(OPEN=$(issues <<<"$all") gh_blocked)" "83 waits on 81 (status/proposed, no claim)"
# Not exported: jq would get it in its environment, as long a string.
check "pick, claims over 128 KiB (#1359)" "$(OPEN=$(issues <<<'[[82, ["status/ready"]]]') CLAIMS=$(padded 83)
  gh_pick 2>&1 | cut -f1)" "82"
check "blocked, claims over 128 KiB (#1359)" "$(OPEN=$(issues <<<'[[82, ["status/ready"], "Depends on #83"], [83, ["status/in-progress"]]]') CLAIMS=$(padded 83)
  gh_blocked 2>&1)" "82 waits on 83 (status/in-progress, claimed by otter-83)"
check "blocked, the blocker closed" "$(OPEN=$(jq 'map(select(.[0] != 81))' <<<"$all" | issues) gh_blocked)" ""
gh_blocked --bogus 2>/dev/null
check "blocked, unknown flag" $? 1
check "cycles" "$(OPEN=$(issues <<<"$dep") gh_cycles)" "#105 #106
#110 #111 #112"
check "cycles, none" "$(OPEN=$(issues <<<"$all") gh_cycles)" ""
cyc=$T/cycle
mkdir -p "$cyc"
report() {
  (
    gh_comments() { if [ -e "$cyc/$1" ]; then jq -sc . "$cyc/$1"; else echo '[]'; fi; }
    gh_comment() { jq -Rsc '{body: rtrimstr("\n")}' >>"$cyc/$1"; echo "comment #$1" >>"$cyc/log"; }
    gh_set_status() { echo "status #$1 $2" >>"$cyc/log"; }
    OPEN=$(issues <<<"$dep") gh_cycles --report
  )
}
body="$GH_CYCLE_MARKER"$'\n#105, #106 wait on each other in a cycle (`Depends on #M` in their bodies), so pick skips each of them for good. Drop one `Depends on` line to break it; #106, the newest, goes to status/needs-maintainer until then.'
jq -nc --arg b "$body" '{body: $b}' >"$cyc/105"
check "cycles --report" "$(report)" "cycle #105 #106: commented on #106; #106 to status/needs-maintainer
cycle #110 #111 #112: commented on #110 #111 #112; #112 to status/needs-maintainer"
check "cycles --report, what it did" "$(cat "$cyc/log")" "comment #106
status #106 needs-maintainer
comment #110
comment #111
comment #112
status #112 needs-maintainer"
check "cycles --report, the comment names the cycle" "$(jq -r .body "$cyc/106")" "$body"
: >"$cyc/log"
# The maintainer may have sent one on to the owner: either status counts.
dep=$(jq '(.[] | select(.[0] == 106)) |= (.[1] = ["status/needs-maintainer"])
  | (.[] | select(.[0] == 112)) |= (.[1] = ["status/needs-human"])' <<<"$dep")
check "cycles --report, once" "$(report)$(cat "$cyc/log")" ""
dep=$(jq '(.[] | select(.[0] == 106)) |= (.[1] = ["status/ready"])
  | (.[] | select(.[0] == 112)) |= (.[1] = ["status/proposed"])' <<<"$dep")
check "cycles --report, commented but not moved: moves the newest" "$(report)" "cycle #105 #106: #106 to status/needs-maintainer
cycle #110 #111 #112: #112 to status/needs-maintainer"

# Intake: labels an issue by where it came from.
R=repos/JairJosafath/thopus
issue() { # N ASSOC LABELS BODY
  jq -n --argjson n "$1" --arg a "$2" --arg b "$4" --arg l "$3" \
    '{number: $n, author_association: $a, body: $b, labels: ($l | split(" ") | map(select(. != "") | {name: .}))}' >"$T/issue-$1.json"
  : >"$T/calls"
}
calls() { cat "$T/calls"; }
form=$'### Reported by\n\nlaptop-2\n\n### What happened\n\nCrew stalls'
check "reporter form" "$(gh_reporter <<<"$form")" laptop-2
check "reporter crlf" "$(gh_reporter <<<$'### Reported by  \r\n\r\nlaptop-2\r\n')" laptop-2
check "reporter none" "$(gh_reporter <<<$'### Reported by\n\n_No response_\n')" ""
check "reporter next heading" "$(gh_reporter <<<$'### Reported by\n\n### What happened\nx')" ""
check "fenced heading" "$(gh_reporter <<<$'```\n### Reported by\n\nlaptop-2\n```')" ""
check "slug" "$(gh_user_slug '  WSL_box.2 ')" wsl-box-2
check "slug empty" "$(gh_user_slug '!!!')" ""
check "slug long" "$(gh_user_slug "$(printf 'a%.0s' {1..39})-bbbb")" "$(printf 'a%.0s' {1..39})"

issue 90 OWNER '' "$form"; gh_intake 90 >/dev/null
check "new report" "$(calls)" "POST $R/issues/90/labels {\"labels\":[\"user/laptop-2\",\"source/user\",\"status/proposed\"]}"
issue 91 OWNER '' "${form/laptop-2/laptop-3}"; gh_intake 91 >/dev/null
check "new install" "$(calls | sed 's|^\(POST [^ ]*\) .*|\1|')" "POST $R/labels
POST $R/issues/91/labels"
check "new install labels" "$(calls | tail -1)" "POST $R/issues/91/labels {\"labels\":[\"user/laptop-3\",\"source/user\",\"status/proposed\"]}"
issue 92 OWNER 'user/laptop-3 source/dev status/ready' "$form"; gh_intake 92 >/dev/null
check "reporter changed" "$(calls)" "DELETE $R/issues/92/labels/user%2Flaptop-3
DELETE $R/issues/92/labels/source%2Fdev
POST $R/issues/92/labels {\"labels\":[\"user/laptop-2\",\"source/user\"]}"
issue 93 OWNER '' 'Plain text'; gh_intake 93 >/dev/null
check "dev issue" "$(calls)" "POST $R/issues/93/labels {\"labels\":[\"source/dev\",\"status/proposed\"]}"
issue 94 OWNER 'user/laptop-2 source/user status/proposed' "$form"; gh_intake 94 >/dev/null
check "idempotent" "$(calls)" ""
issue 95 NONE '' "$form"; gh_intake 95 >/dev/null
check "stranger" "$? $(calls)" "0 "

: >"$T/calls"; touch "$T/no-open"
echo x >"$T/body"
gh_create T "$T/body" status/proposed kind/bug >/dev/null
check "create adds source/dev" "$(calls | jq -c '.labels' <<<"$(sed 's/^POST [^ ]* //' "$T/calls")")" '["status/proposed","kind/bug","source/dev"]'
: >"$T/calls"
gh_create T "$T/body" source/user >/dev/null
check "create keeps source/user" "$(sed 's/^POST [^ ]* //' "$T/calls" | jq -c .labels)" '["source/user"]'
rm -f "$T/no-open"
issue 96 OWNER 'maintainer/report' 'The report'; gh_intake 96 >/dev/null
check "intake leaves the report issue alone" "$(calls)" ""

# report: the first call creates the label, the issue and pins it; later calls
# edit that issue's body. activity: the newest updated_at, the report left out,
# and main's SHA. A fake GitHub keeps the report issue in $T/report.
(
  rm -f "$T/report" "$T/report-label"
  : >"$T/calls"
  gh_api() {
    local url= a m=GET
    for a in "$@"; do case $a in repos/*) url=$a ;; graphql) url=$a m=POST ;; POST | PATCH) m=$a ;; esac; done
    [[ " $* " == *" --input - "* ]] && cat >"$T/in"
    echo "$m $url" >>"$T/calls"
    case "$m $url" in
      "GET $R/issues?state=open&labels=maintainer/report"*) [ ! -e "$T/report" ] || echo 7 ;;
      "GET $R/labels/maintainer%2Freport") [ -e "$T/report-label" ] ;;
      "POST $R/labels") touch "$T/report-label" ;;
      "POST $R/issues") jq -c '{title, labels}' "$T/in" >"$T/report"; jq -r .body "$T/in" >"$T/body7"; echo "N7 https://x/issues/7" ;;
      "PATCH $R/issues/7") jq -r .body "$T/in" >"$T/body7"; echo https://x/issues/7 ;;
      # $T/race, when there, becomes the body after this read: a sweep's report landing in between.
      "GET $R/issues/7") cat "$T/body7"; [ ! -e "$T/race" ] || mv "$T/race" "$T/body7" ;;
      "POST graphql") ;;
      "GET $R/issues?state=all"*) jq -r '[.[] | select(.labels | any(.name == "maintainer/report") | not) | .updated_at] | first // "none"' <<<'[{"updated_at":"2026-10-06T09:00:00Z","labels":[{"name":"maintainer/report"}]},{"updated_at":"2026-10-06T08:00:00Z","labels":[]}]' ;;
      "GET $R/commits/main") echo abc123 ;;
    esac
  }
  echo "first" >"$T/r1"
  out=$(gh_report "$T/r1" 2>&1)
  check "report: first call creates and pins, labels=maintainer/report unencoded (#1802)" "$out | $(calls | tr '\n' ',')" "https://x/issues/7 | GET $R/issues?state=open&labels=maintainer/report&per_page=10,GET $R/labels/maintainer%2Freport,POST $R/labels,POST $R/issues,POST graphql,"
  check "report: the issue's title and label" "$(cat "$T/report")" '{"title":"Maintainer report","labels":["maintainer/report"]}'
  : >"$T/calls"
  echo "second" | gh_report - >"$T/out" 2>&1
  check "report: then edits it" "$(cat "$T/out") | $(calls | tr '\n' ',') | $(cat "$T/body7")" "https://x/issues/7 | GET $R/issues?state=open&labels=maintainer/report&per_page=10,GET $R/issues/7,PATCH $R/issues/7, | second"
  check "activity: newest change, the report left out, and main" "$(gh_activity)" "2026-10-06T08:00:00Z abc123"

  # report-note: the watch's line under Health and Needs you (Nothing. goes),
  # replaced, not added, by a new count, an edit only when it changes the
  # body, and its removal giving the report back as it was.
  printf '%s\n' '<!-- relay-maintainer -->' 'Updated 03:10' '' '## Needs you' '' "$GH_NOTHING" '' \
    '## Health' 'Relay: 9 workers · main: green' '' '## Since 01:10' '- Decided: #1' >"$T/body7"
  cp "$T/body7" "$T/sweep"
  : >"$T/calls"
  gh_report_note runners 'Runners offline since T: 2 runs queued' 'Runners offline since T: 2 runs queued. Start Docker.'
  check "report-note: the lines in Health and Needs you" "$(cat "$T/body7")" "<!-- relay-maintainer -->
Updated 03:10

## Needs you

- [ ] Runners offline since T: 2 runs queued. Start Docker. <!-- watch:runners -->

## Health
Runners offline since T: 2 runs queued <!-- watch:runners -->
Relay: 9 workers · main: green

## Since 01:10
- Decided: #1"
  check "report-note: reads and edits the report" "$(calls | tr '\n' ',')" "GET $R/issues?state=open&labels=maintainer/report&per_page=10,GET $R/issues/7,GET $R/issues/7,PATCH $R/issues/7,"
  gh_report_note runners 'Runners offline since T: 3 runs queued'
  check "report-note: a new count replaces the lines" "$(grep -c 'watch:runners' "$T/body7") $(grep -c '3 runs queued' "$T/body7")" "2 2"
  : >"$T/calls"
  gh_report_note runners 'Runners offline since T: 3 runs queued'
  check "report-note: the same note edits nothing" "$(calls | grep -c PATCH)" 0
  gh_report_note runners
  check "report-note: removed, the report is as it was" "$(diff "$T/sweep" "$T/body7")" ""
  # An empty NEEDS puts the line under Health only: Needs you and its
  # Nothing. line stay as they were (#1269).
  gh_report_note tmp-h '/tmp on h is 93% full' ''
  check "report-note #1269: a Health-only note leaves Needs you alone" "$(cat "$T/body7")" "<!-- relay-maintainer -->
Updated 03:10

## Needs you

$GH_NOTHING

## Health
/tmp on h is 93% full <!-- watch:tmp-h -->
Relay: 9 workers · main: green

## Since 01:10
- Decided: #1"
  gh_report_note tmp-h
  check "report-note #1269: a Health-only note removed, the report is as it was" "$(diff "$T/sweep" "$T/body7")" ""
  gh_report_note runners A
  gh_report_note runners A ''
  check "report-note #1269: a note gone Health-only brings Nothing. back" \
    "$(grep -c "^$GH_NOTHING$" "$T/body7") $(grep -c 'watch:runners' "$T/body7")" "1 1"
  gh_report_note runners
  check "report-note #1269: and removed, the report is as it was" "$(diff "$T/sweep" "$T/body7")" ""
  # #1212: a body that changes between report-note's read and its write
  # keeps the change; a report without the watch's lines keeps them, each in
  # its section, and one that has them takes its own.
  gh_report_note runners A 'A. Start Docker.'
  sed 's/Decided: #1/Decided: #2/' "$T/body7" >"$T/race"
  gh_report_note runners B 'B. Start Docker.'
  check "report-note #1212: a body changed between read and write keeps the change" \
    "$(grep -c 'Decided: #2' "$T/body7") $(grep -c 'watch:runners' "$T/body7") $(grep -c '^B <!-- watch:runners -->$' "$T/body7")" "1 2 1"
  gh_report_note tmp-h '/tmp on h is 93% full' ''
  printf '%s\n' '<!-- relay-maintainer -->' 'Updated 05:10' '' '## Needs you' '' '- [ ] Decide #3' '' \
    '## Health' 'Relay: 8 workers' '' '## Since 03:10' '- Decided: #3' >"$T/r2"
  gh_report "$T/r2" >/dev/null
  check "report #1212: a report without the watch's lines keeps them" "$(cat "$T/body7")" "<!-- relay-maintainer -->
Updated 05:10

## Needs you

- [ ] B. Start Docker. <!-- watch:runners -->
- [ ] Decide #3

## Health
/tmp on h is 93% full <!-- watch:tmp-h -->
B <!-- watch:runners -->
Relay: 8 workers

## Since 03:10
- Decided: #3"
  printf '%s\n' '## Health' 'C <!-- watch:runners -->' 'Relay: 7 workers' >"$T/r3"
  gh_report "$T/r3" >/dev/null
  check "report #1212: a report with a watch line keeps its own" "$(cat "$T/body7")" "## Health
/tmp on h is 93% full <!-- watch:tmp-h -->
C <!-- watch:runners -->
Relay: 7 workers"
  rm -f "$T/report"
  check "report-note: no report fails" "$(gh_report_note runners x 2>&1; echo $?)" "github: no Maintainer report issue to note in
1"
  printf 'Just text\n' | gh_note_body runners A >"$T/out"
  check "report-note: missing headings are added" "$(cat "$T/out")" "Just text

## Needs you

- [ ] A <!-- watch:runners -->

## Health

A <!-- watch:runners -->"
  printf 'Just text\n' | gh_note_body tmp-h A '' >"$T/out"
  check "report-note #1269: a Health-only note adds no Needs you" "$(cat "$T/out")" "Just text

## Health

A <!-- watch:tmp-h -->"
  exit $fail
) || fail=1

# queued (#1236): a run queued past --minutes counts only while it has a job
# queued. One GitHub made no jobs for is named and not counted, and neither is
# one whose jobs started; the runs after the first that waits count unasked.
# The line says how many of the repository's runners are online, over every
# page; GitHub is asked for them only when a run waits.
(
  # Counts back from the pinned GH_NOW, never the real clock: a second ticking
  # between building RUNS and a check's expectation failed it (#1299).
  ago() { date -u -d "$now $1 ago" +%Y-%m-%dT%H:%M:%SZ; }
  declare -A JOBS
  NONE='{"jobs":[]}'
  gh() {
    case "$1 $2" in
      "run view") echo "$3" >>"$T/asked"; jq -r "${@: -1}" <<<"${JOBS[$3]:-$NONE}" ;;
      *) return 1 ;;
    esac
  }
  gh_api() {
    local a q= p
    for a in "$@"; do [ "$p" != --jq ] || q=$a; p=$a; done
    # The queued runs: RUNS split into pages of two, as GitHub's API names them.
    if [[ " $* " == *" --paginate $R/actions/runs?branch=main&status=queued&per_page=100 "* ]]; then
      jq -c '. as $a | range(0; length; 2) | $a[.:.+2] | {workflow_runs: [.[] | {id: .databaseId, status, created_at: .createdAt}]}' <<<"$RUNS" |
        while IFS= read -r p; do jq -r "$q" <<<"$p"; done
      return
    fi
    [[ " $* " == *" $R/actions/runners?per_page=100 "* ]] || return 1
    echo runners >>"$T/asked"
    for p in "${PAGES[@]}"; do jq -r "$q" <<<"$p"; done
  }
  queued() { rm -f "$T/asked"; gh_queued "$@"; echo "exit $?"; }
  asked() { cat "$T/asked" 2>/dev/null | tr '\n' ' '; }
  # One clock reading per age: a second ago() later wants a different second than the runs carry.
  t9d=$(ago '9 days') t40m=$(ago '40 minutes')
  RUNS=$(jq -nc --arg g "$t9d" --arg a "$(ago '2 hours')" --arg b "$t40m" --arg c "$(ago '5 minutes')" \
    '[{databaseId: 4, status: "queued", createdAt: $b}, {databaseId: 1, status: "queued", createdAt: $g},
      {databaseId: 5, status: "queued", createdAt: $c}, {databaseId: 2, status: "queued", createdAt: $a},
      {databaseId: 9, status: "in_progress", createdAt: $g}]')
  JOBS[2]='{"jobs":[{"status":"in_progress"},{"status":"completed"}]}'
  JOBS[4]='{"jobs":[{"status":"completed"},{"status":"queued"}]}'
  PAGES=('{"runners":[{"status":"offline"},{"status":"offline"}]}' '{"runners":[{"status":"offline"}]}')
  check "queued: no jobs named, not counted; every runner offline" "$(queued)|$(asked)" \
    "$(printf 'no-jobs\t1\t%s\nwaiting\t%s\t2\t0\nexit 0' "$t9d" "$t40m")|1 2 4 runners "
  PAGES=('{"runners":[{"status":"offline"},{"status":"online"}]}' '{"runners":[{"status":"online"}]}')
  check "queued: says how many runners are online" "$(queued | sed -n 2p)" "$(printf 'waiting\t%s\t2\t2' "$t40m")"
  PAGES=('{"runners":[{"status":"online"}]}')
  check "queued: one online" "$(queued | sed -n 2p | cut -f4)" 1
  JOBS[4]='{"jobs":[]}'
  check "queued: only runs without a job queued: exit 1, runners not asked" "$(queued)|$(asked)" \
    "$(printf 'no-jobs\t1\t%s\nno-jobs\t4\t%s\nexit 1' "$t9d" "$t40m")|1 2 4 "
  check "queued: none that old: nothing asked" "$(queued --minutes 20000)|$(asked)" "exit 1|"
  check "queued: GitHub can't list the runners: exit 2" "$(JOBS[4]='{"jobs":[{"status":"queued"}]}'; gh_api() { return 1; }; queued | tail -1)" "exit 2"
  # #1212: 101 queued runs, newest first over pages: the oldest one's time.
  t3h=$(ago '3 hours')
  RUNS=$(jq -nc --arg o "$t3h" --arg y "$t40m" '[range(100) | {databaseId: (1000 + .), status: "queued", createdAt: $y}] +
    [{databaseId: 7, status: "queued", createdAt: $o}]')
  JOBS[7]='{"jobs":[{"status":"queued"}]}'
  check "queued #1212: 101 runs give the oldest one's time and all of them" "$(queued | head -1)" "$(printf 'waiting\t%s\t101\t1' "$t3h")"
  exit $fail
) || fail=1

# Labels: GitHub refuses a description longer than 100 characters.
long=$(for l in "${GH_LABELS[@]}"; do d=${l#*|}; d=${d#*|}; [ ${#d} -le 100 ] || echo "${l%%|*}"; done)
check "labels: descriptions fit GitHub's 100 characters" "$long" ""

# parents: a plan's parent (in progress or waiting, Depends on #S per step, a
# merged pull request that says Refs #N and adds its plan in docs/plans/ or
# changes docs/design.md)
# closes with a comment once every step closed; one with a step open stays
# open and, unclaimed, goes to status/waiting; Depends on lines without a
# merged plan close nothing. pick skips a waiting parent, and blocked tells it
# apart from an issue an agent works.
(
  : >"$T/calls"
  gh_set_status() { real_set_status "$@"; }
  # timeline N: merged (M) or open (O) pull requests P that say Refs #N.
  xref() { local n=$1 out= x; shift; for x; do out+="${out:+,}{\"event\":\"cross-referenced\",\"source\":{\"issue\":{\"number\":${x#?},\"body\":\"Plan.\\nRefs #$n\",\"pull_request\":{\"merged_at\":$([ "${x:0:1}" = M ] && echo '"t"' || echo null)}}}}"; done; echo "[[{\"event\":\"labeled\"},$out]]"; }
  gh_api() {
    local url= a m=GET in=
    for a in "$@"; do case $a in repos/*) url=$a ;; PATCH | POST | DELETE | PUT) m=$a ;; esac; done
    [ "$m" = GET ] || echo "$m $url" >>"$T/calls"
    [[ " $* " != *" --input - "* ]] || in=$(jq -r '.body // empty')
    case "$m $url" in
      "GET $R/issues?state=open"*) echo "$OPEN" ;;
      "GET $R/issues/comments?since"*) echo "${CLAIMS:-[[]]}" ;;
      "GET $R/issues/120/timeline"*) xref 120 M130 ;;
      "GET $R/issues/"12[389]/timeline* | "GET $R/issues/"14[024]/timeline*) a=${url#*issues/}; xref "${a%%/*}" M131 ;;
      "GET $R/issues/126/timeline"*) xref 126 O132 M133 ;;
      "GET $R/issues/146/timeline"*) xref 146 M134 ;;
      "GET $R/issues/"*/timeline*) echo '[[]]' ;;
      "GET $R/pulls/"13[01]/files*) printf 'docs/plans/p.md\nhack/x.sh\n' ;;
      "GET $R/pulls/134/files"*) printf 'docs/design.md\n' ;;
      "GET $R/pulls/"*/files*) echo hack/x.sh ;;
      "GET $R/issues/"12[1257]) echo "closed completed" ;;
      "GET $R/issues/141") echo "closed not_planned" ;;
      "GET $R/issues/143") return 1 ;;
      "GET $R/issues/"*/labels*) echo status/in-progress ;;
      "GET $R/issues/"[0-9]*) echo open ;;
      "POST $R/issues/"*/comments) a=${url#*issues/}; echo "$in" >"$T/comment-${a%%/*}"; echo "https://x/c" ;;
      "PATCH $R/issues/"*) echo "closed #${url##*/}" ;;
    esac
  }
  R=repos/$THOPUS_GITHUB_REPO
  plans='[[120, ["status/in-progress"], "Plan: docs/plans/p.md\nDepends on #121\nDepends on #122"],
    [123, ["status/in-progress"], "Depends on #124\nDepends on #125"], [124, ["status/ready"]],
    [126, ["status/in-progress"], "Depends on #127"],
    [128, ["status/waiting"], "Depends on #124"],
    [129, ["status/in-progress"], "Depends on #124"]]'
  export OPEN; OPEN=$(issues <<<"$plans")
  check "parents: what each does" "$(gh_parents)" "#120 closes: its steps #121, #122 closed; plan #130
#123 waits on #124 (of #124, #125; plan #131)
#128 waits on #124 (of #124; plan #131)
#129 waits on #124 (of #124; plan #131)"
  check "parents: asking changes nothing" "$(cat "$T/calls")" ""
  out=$(CLAIMS=$(claimed 129) gh_parents --apply 2>&1)
  check "parents --apply: closes the finished one, marks the waiting one" "$out" "#120 closed: its steps #121, #122 closed; plan #130
#123 to status/waiting: waits on #124 (of #124, #125; plan #131)"
  check "parents --apply: the close comment names the steps" "$(cat "$T/comment-120")" "Its steps #121, #122 are all closed and its plan's pull request #130 merged: nothing it waits on is left, so the relay closes it."
  check "parents --apply: the waiting comment names the steps left" "$(cat "$T/comment-123")" "Waiting on its steps, not on an agent: #124 still open (of #124, #125). Its plan's pull request #131 merged, so it is status/waiting: pick skips it, and it closes itself when its last step closes."
  check "parents --apply: what it changed" "$(cat "$T/calls")" "POST $R/issues/120/comments
PATCH $R/issues/120
PUT $R/issues/120/labels
POST $R/issues/123/comments
PUT $R/issues/123/labels"
  : >"$T/calls"
  check "parents --apply M: only M's parents" "$(gh_parents --apply 125 2>&1)" "#123 to status/waiting: waits on #124 (of #124, #125; plan #131)"
  check "parents --apply M: a step without parents" "$(gh_parents --apply 999 2>&1)" ""
  check "parents --apply M: a plain wait closes nothing" "$(gh_parents --apply 127 2>&1)$(grep -c 126 "$T/calls")" "0"
  gh_parents --bogus 2>/dev/null; check "parents, bad argument" $? 1
  # Not closed: a step GitHub can't show, a parent its plan's session still
  # holds. Closed: a parent whose step closed as not planned (a duplicate),
  # and one whose plan only changed docs/design.md.
  : >"$T/calls"
  odd=$(issues <<<'[[140, ["status/in-progress"], "Depends on #141"], [142, ["status/in-progress"], "Depends on #143"],
    [144, ["status/in-progress"], "Depends on #121"], [146, ["status/in-progress"], "Depends on #121"]]')
  check "parents: lists what each does" "$(OPEN=$odd gh_parents 2>/dev/null)" "#140 closes: its steps #141 closed; plan #131
#142 waits on #143 (of #143; plan #131)
#144 closes: its steps #121 closed; plan #131
#146 closes: its steps #121 closed; plan #134"
  out=$(OPEN=$odd CLAIMS=$(claimed 142 144) gh_parents --apply 2>"$T/err")
  check "parents --apply: not planned or design-only closes, missing or held stays open" "$? $out | $(grep -E 'PATCH|POST' "$T/calls" | tr '\n' ' ')" "0 #140 closed: its steps #141 closed; plan #131
#146 closed: its steps #121 closed; plan #134 | POST $R/issues/140/comments PATCH $R/issues/140 POST $R/issues/146/comments PATCH $R/issues/146 "
  check "parents --apply: says which step it could not see" "$(cat "$T/err")" "github: #142 depends on #143, which GitHub could not show; #142 stays open"
  # close tends the parents of the issue it closed.
  : >"$T/calls"
  echo landed | gh_close 122 - >/dev/null 2>&1
  check "close closes the parent its last step finishes" "$(grep -c "PATCH $R/issues/120" "$T/calls")" 1
  # A waiting parent: pick skips it, even with its steps closed; blocked lists
  # the in-progress one and not the waiting one.
  check "pick skips a waiting parent" "$(OPEN=$(jq -c '[[.[][] | select(.number == 128) | .body = ""]]' <<<"$OPEN") gh_pick; echo $?)" 1
  waiting=$(issues <<<'[[123, ["status/waiting"], "Depends on #124"], [124, ["status/ready"]], [129, ["status/in-progress"], "Depends on #124"]]')
  check "blocked tells a waiting parent from a worked one" "$(OPEN=$waiting gh_blocked | cut -d' ' -f1-4)" "129 waits on 124"
  real_set_status 123 bogus 2>/dev/null; check "status waiting is known, bogus not" "$?$(real_set_status 123 waiting >/dev/null 2>&1; echo $?)" 10
  exit $fail
) || fail=1

# milestone: sets an issue's milestone by the open milestone's title, clears it
# without one, and refuses a title no open milestone has; milestones lists them.
(
  : >"$T/calls"
  gh_api() {
    local url= a m=GET
    for a in "$@"; do case $a in repos/*) url=$a ;; PATCH) m=$a ;; esac; done
    if [[ " $* " == *" --input - "* ]]; then echo "$m $url $(jq -c . </dev/stdin)" >>"$T/calls"; else echo "$m $url" >>"$T/calls"; fi
    case "$m $url" in
      "GET $R/milestones?state=open"*) echo '[{"number":1,"title":"Briefs","open_issues":3,"closed_issues":2,"due_on":"2026-10-09T07:00:00Z"},{"number":3,"title":"1.0: a stable API","open_issues":0,"closed_issues":0,"due_on":null}]' ;;
    esac
  }
  out=$(gh_milestone 42 '1.0: a stable API' 2>&1)
  check "milestone: sets it by title" "$out | $(calls | tail -1)" "milestone #42: 1.0: a stable API | PATCH $R/issues/42 {\"milestone\":3}"
  : >"$T/calls"
  out=$(gh_milestone 42 2>&1)
  check "milestone: no title clears it" "$out | $(calls)" "milestone #42: cleared | PATCH $R/issues/42 {\"milestone\":null}"
  : >"$T/calls"
  out=$(gh_milestone 42 Upgrades 2>&1)
  check "milestone: an unknown title fails and sets nothing" "$? $out | $(calls | grep -c PATCH)" '1 github: no open milestone is titled "Upgrades"; open: Briefs, 1.0: a stable API | 0'
  check "milestones: title, open, closed, due" "$(gh_milestones)" "Briefs	3	2	2026-10-09
1.0: a stable API	0	0	"
  exit $fail
) || fail=1
# closes-check and close: a plan's parent closes with its last step, never
# before. #467 waits on its steps #472 to #475 (#475 open, #474 open while
# $T/474-open exists); #468's steps are all closed. A fake GitHub notes each
# call in $T/calls.
(
  : >"$T/calls"
  rm -f "$T/474-open"
  gh_api() {
    local url= a m=GET
    for a in "$@"; do case $a in repos/*) url=$a ;; POST | PATCH) m=$a ;; esac; done
    [[ " $* " == *" --input - "* ]] && cat >/dev/null
    echo "$m $url" >>"$T/calls"
    case "$m $url" in
      "GET $R/issues/467") printf 'Plan: docs/plans/x.md\nDepends on #472\nDepends on #473\r\n- depends on #474, the docs\nDepends on #475\n' ;;
      "GET $R/issues/468") printf 'Depends on #472\nDepends on #473\n' ;;
      "GET $R/issues/469") return 1 ;;
      "GET $R/issues/486") echo 'The plan is #510.' ;;
      "GET $R/issues/474") [ -e "$T/474-open" ] && echo open || echo closed ;;
      "GET $R/issues/475") echo open ;;
      "GET $R/issues/47"[23]) echo closed ;;
      "GET $R/pulls/510") [[ " $* " == *' .title,'* ]] && echo 'docs(486): plan'; echo 'Refs #486' ;;
      "GET $R/pulls/510/commits"*) printf 'docs(486): plan\n\nSteps: #506 (turn on Ask by default, closes #486)\n' ;;
      "GET $R/pulls/511") [[ " $* " == *' .title,'* ]] && echo 'fix(487): it works'; echo 'Closes #487' ;;
      "GET $R/pulls/511/commits"*) printf 'fix(487): it works\n\nRefs #487\n' ;;
      "POST $R/issues/"*/comments) echo u ;;
      "PATCH $R/issues/"*) echo "closed #${url##*/}" ;;
    esac
  }
  out=$(printf 'docs(486): plan\n\nRefs #486\n\n- #506 (turn on `Ask` by default, closes #486)\n' | gh_closes_check - 2>&1)
  check "closes-check: closes #N in prose beside Refs #N is refused, naming the line" "$? $out" \
    '1 github: refused: "- #506 (turn on `Ask` by default, closes #486)" closes #486 at merge, and the same text says Refs #486. A plan'"'"'s pull request only refers to its parent: reword the line so no close, fix or resolve word sits before #486 (in a pushed commit: the handoff skill, Plan only). If this finishes #486, which has no plan, drop the Refs #486 and keep the Closes #486: Refs #486 is only a plan'"'"'s word.'
  check "closes-check: asks GitHub only for the body of the issue it closes" "$(cat "$T/calls")" "GET $R/issues/486"
  : >"$T/calls"
  out=$(printf 'feat(486): ask\n\nRefs #486\n' | gh_closes_check - 2>&1)
  check "closes-check: no closing keyword asks GitHub nothing" "$? $out $(grep -c . "$T/calls")" "0  0"
  out=$(echo 'Resolves: https://github.com/JairJosafath/thopus/issues/486 (Refs #486)' | gh_closes_check - 2>&1)
  check "closes-check: an issue URL after a keyword closes it too" "$? $(grep -c 'closes #486 at merge' <<<"$out")" "1 1"
  out=$(echo 'Fixes other/repo#486, see https://github.com/other/repo/issues/467' | gh_closes_check - 2>&1)
  check "closes-check: another repository's issue is not ours" "$? $out" "0 "
  out=$(gh_pr_check 510 2>&1)
  check "pr-check: a commit message's closes #N beside the body's Refs #N is refused" "$? $(grep -c 'refused: "Steps: #506' <<<"$out")" "1 1"
  # A pull request's intent is its body: a commit's Refs #N closes nothing (#1200).
  out=$(gh_pr_check 511 2>&1)
  check "pr-check: the body's Closes #N passes though a commit says Refs #N (#1200)" "$? $out" "0 "
  out=$(printf 'Closes #486\nfix(486): ask\n\nRefs #486\n' | gh_closes_check - 'Closes #486' 2>&1)
  check "closes-check: with the body given, a commit's Refs #N is no plan's (#1200)" "$? $out" "0 "
  out=$(printf 'Refs #486\ndocs(486): plan\n\nCloses #486\n' | gh_closes_check - 'Refs #486' 2>&1)
  check "closes-check: the body's Refs #N beside a commit's Closes #N is refused" "$? $(grep -c '^github: refused: "Closes #486" closes #486 at merge, and the pull request.s body says Refs #486' <<<"$out")" "1 1"
  : >"$T/calls"
  printf 'feat(475): the last step\n\nCloses #475\ncloses #467\n' >"$T/last"
  out=$(gh_closes_check "$T/last" 2>&1)
  check "closes-check: the last step's Closes #N, its other steps closed, passes" "$? $out" "0 "
  out=$(printf 'feat(475): the last step\n\nRefs #467\n\nCloses #475\nCloses #467\n' | gh_closes_check - 2>&1)
  check "closes-check: the last step may say Refs #N in a commit too" "$? $out" "0 "
  touch "$T/474-open"
  out=$(gh_closes_check "$T/last" 2>&1)
  check "closes-check: Closes #N while another step is open is refused, naming the step" "$? $out" \
    '1 github: refused: "closes #467" closes #467 at merge, but its step #474 is open ("- depends on #474, the docs" in #467'"'"'s body). The parent of a plan closes itself when its last step closes.'
  : >"$T/calls"
  out=$(echo landed | gh_close 467 - 2>&1)
  check "close: a parent with an open step is refused, naming each" "$? $out" \
    '1 github: refused to close #467: its step #474 is open ("- depends on #474, the docs" in #467'"'"'s body). The parent of a plan closes itself when its last step closes, never by hand.
github: refused to close #467: its step #475 is open ("Depends on #475" in #467'"'"'s body). The parent of a plan closes itself when its last step closes, never by hand.'
  check "close: refused, nothing posted or closed" "$(grep -cE '^(POST|PATCH)' "$T/calls")" 0
  : >"$T/calls"
  out=$(echo landed | gh_close 468 - 2>&1)
  check "close: a parent whose steps are all closed closes" "$? $(grep -E '^(POST|PATCH)' "$T/calls" | tr '\n' ,)" \
    "0 POST $R/issues/468/comments,PATCH $R/issues/468,"
  : >"$T/calls"
  out=$(gh_duplicate 467 9 2>&1)
  check "duplicate: a parent with an open step is refused as close is, naming it (#1127)" \
    "$? $(grep -c '^github: refused to close #467: its step #475 is open' <<<"$out") $(grep -cE '^(POST|PATCH)' "$T/calls")" "1 1 0"
  : >"$T/calls"
  out=$(gh_duplicate 468 9 2>&1)
  check "duplicate: a parent whose steps are all closed closes" "$? $(grep -E '^(POST|PATCH)' "$T/calls" | tr '\n' ,)" \
    "0 POST $R/issues/468/comments,PATCH $R/issues/468,"
  out=$(gh_close_check 467 474 475 2>&1)
  check "close-check: steps the same command closes count as closed" "$? $out" "0 "
  out=$(gh_close_check 469 2>&1)
  check "close-check: GitHub can't be asked, exit 2" "$? $out" "2 github: could not read #469's steps from GitHub"
  exit $fail
) || fail=1

# merge refuses a plan's pull request that would close the parent it refers to.
(
  # PR is the pull request GraphQL shows: body, closing references, commit messages.
  # Issue N's body is $T/body-N, its state open when $T/open-N exists.
  gh_api() {
    local a
    [ "$1" = graphql ] && { echo "$PR"; return; }
    # compare BASE...HEAD: how far the head is behind its base, BEHIND (0 by default).
    # The merge queue: TURNS, the comments on the report issue #7 (none by default).
    [[ $1 == repos/*/issues\?state=open* ]] && { [ -z "${TURNS:-}" ] || echo 7; return; }
    [[ " $* " == *" repos/$THOPUS_GITHUB_REPO/issues/7/comments"* ]] && { echo "$TURNS"; return; }
    [[ $1 == repos/*/compare/* ]] && { echo "$1" >>"$T/compared"; [ "${BEHIND:-0}" != fail ] || return 1; echo "${BEHIND:-0}"; return; }
    for a in "$@"; do case $a in repos/*/issues/*) a=${a##*/}; [[ " $* " == *" .state "* ]] && { [ -e "$T/open-$a" ] && echo open || echo closed; } || cat "$T/body-$a" 2>/dev/null; return 0 ;; esac; done
    return 1
  }
  gh_token() { :; }
  gh() { echo "gh $*" >>"$T/merged"; }
  pr() { jq -n --arg b "$1" --argjson c "${2:-[]}" --arg m "${3:-feat: plan}" \
    '{body: $b, baseRefName: "main", headRefOid: "h1", closingIssuesReferences: {nodes: [$c[] | {number: .}]}, commits: {nodes: [{commit: {message: $m}}]}}'; }
  rm -f "$T/merged"
  out=$(PR=$(pr $'Refs #7\n\n#9 (the prompt path; its PR closes #7)' '[7]') gh_merge 12 2>&1)
  check "merge: refuses Refs #7 plus prose that closes #7" "$? $(cat "$T/merged" 2>/dev/null)" "1 "
  check "merge: names the line to reword" "$out" 'github: #12 says Refs #7, but "#9 (the prompt path; its PR closes #7)" in it closes #7 on merge; reword it (no close, fix or resolve word before #7)'
  out=$(PR=$(pr $'Refs #7\n\nFixed: '"$THOPUS_GITHUB_REPO"'#7 in step two' '[]') gh_merge 12 2>&1)
  check "merge: any closing word, colon and OWNER/REPO#N too" "$? $out" "1 github: #12 says Refs #7, but \"Fixed: $THOPUS_GITHUB_REPO#7 in step two\" in it closes #7 on merge; reword it (no close, fix or resolve word before #7)"
  out=$(PR=$(pr $'Refs #7\n\nSteps: #8, #9; the last one closes https://github.com/'"$THOPUS_GITHUB_REPO"'/issues/7' '[]') gh_merge 12 2>&1)
  check "merge: refuses Refs #7 plus the issue URL after a closing word" "$? $(grep -c 'says Refs #7, but "Steps: #8, #9; the last one closes https://github.com/.*/issues/7" in it closes #7 on merge' <<<"$out")" "1 1"
  out=$(PR=$(pr 'Refs #7' '[]' $'docs: plan\n\nresolves #7') gh_merge 12 2>&1)
  check "merge: a commit message counts" "$? $out" '1 github: #12 says Refs #7, but "resolves #7" in it closes #7 on merge; reword it (no close, fix or resolve word before #7)'
  out=$(PR=$(pr 'Refs #7, see https://github.com/o/r/issues/7' '[7]') gh_merge 12 2>&1)
  check "merge: closingIssuesReferences alone refuses" "$? $out" '1 github: #12 says Refs #7, but GitHub would close #7 on merge (closingIssuesReferences); drop the link or the closing word before it'
  check "merge: nothing merged while refused" "$(cat "$T/merged" 2>/dev/null)" ""
  out=$(PR=$(pr $'Refs #7\n\nSteps: #8 (finishes #7), #9\nCloses #70' '[70]') gh_merge 12 2>&1)
  check "merge: only Refs #7 merges" "$? $out | $(cat "$T/merged")" "0  | gh pr merge 12 --repo $THOPUS_GITHUB_REPO --merge --match-head-commit h1"
  rm -f "$T/merged"
  # A pull request's intent is its body: a commit's Refs #N closes nothing (#1200).
  out=$(PR=$(pr 'Closes #18' '[18]' $'fix(18): the first commit\n\nRefs #18') gh_merge 18 2>&1)
  check "merge: the body's Closes #N merges though a commit says Refs #N (#1200)" "$? $out | $(cat "$T/merged" 2>/dev/null)" "0  | gh pr merge 18 --repo $THOPUS_GITHUB_REPO --merge --match-head-commit h1"
  rm -f "$T/merged"
  out=$(PR=$(pr 'Refs #18' '[]' $'docs(18): plan\n\nCloses #18') gh_merge 18 2>&1)
  check "merge: the body's Refs #N with a commit's Closes #N is still refused" "$? $out | $(cat "$T/merged" 2>/dev/null)" '1 github: #18 says Refs #18, but "Closes #18" in it closes #18 on merge; reword it (no close, fix or resolve word before #18) | '
  rm -f "$T/merged"
  out=$(PR=$(pr 'Closes #565' '[565]') gh_merge 13 2>&1)
  check "merge: a step's Closes #N merges" "$? $(cat "$T/merged")" "0 gh pr merge 13 --repo $THOPUS_GITHUB_REPO --merge --match-head-commit h1"
  gh_merge abc 2>/dev/null; check "merge: bad argument" $? 1
  rm -f "$T/merged"
  out=$(PR=$(pr $'Closes #5\n\nFollows #8; its PR closes #9.' '[5, 9]') gh_merge 15 2>&1)
  check "merge: refuses prose that closes an issue no Closes line names" "$? $out $(cat "$T/merged" 2>/dev/null)" \
    '1 github: #15 would close #9 on merge: "Follows #8; its PR closes #9." names it with a closing word, and no line starts with Closes #9; reword it (no close, fix or resolve word before #9), or put Closes #9 on its own line '
  out=$(PR=$(pr 'Closes #5' '[5]' $'fix: thing\n\nThis fixes #9 too.') gh_merge 15 2>&1)
  check "merge: a commit message's prose counts" "$? $(grep -c '"This fixes #9 too." names it' <<<"$out")" "1 1"
  out=$(PR=$(pr 'Closes #5' '[5, 9]') gh_merge 15 2>&1)
  check "merge: a linked issue with no Closes line refuses" "$? $out" '1 github: #15 would close #9 on merge (closingIssuesReferences), and no line starts with Closes #9; unlink #9, or put Closes #9 on its own line'
  check "merge: nothing merged while prose closes" "$(cat "$T/merged" 2>/dev/null)" ""
  out=$(PR=$(pr $'Closes #5\n  fixes: #6\nResolves '"$THOPUS_GITHUB_REPO#7" '[5, 6, 7]') gh_merge 15 2>&1)
  check "merge: only Closes, Fixes, Resolves lines merge" "$? $out | $(cat "$T/merged")" "0  | gh pr merge 15 --repo $THOPUS_GITHUB_REPO --merge --match-head-commit h1"
  rm -f "$T/merged"
  out=$(PR=$(pr "Closes https://github.com/$THOPUS_GITHUB_REPO/issues/5" '[5]') gh_merge 15 2>&1)
  check "merge: a Closes line with the issue URL merges" "$? $out | $(cat "$T/merged")" "0  | gh pr merge 15 --repo $THOPUS_GITHUB_REPO --merge --match-head-commit h1"
  rm -f "$T/merged"
  printf 'Depends on #571\nDepends on #572\n' >"$T/body-570"
  touch "$T/open-571" "$T/open-572"
  out=$(PR=$(pr $'Closes #572\nCloses #570' '[572, 570]') gh_merge 14 2>&1)
  check "merge: refuses closing a parent while another step is open" "$? $(grep -c 'its step #571 is open' <<<"$out") $(cat "$T/merged" 2>/dev/null)" "1 1 "
  rm "$T/open-571"
  out=$(PR=$(pr $'Closes #572\nCloses #570' '[572, 570]') gh_merge 14 2>&1)
  check "merge: the last step closes its parent" "$? $(cat "$T/merged")" "0 gh pr merge 14 --repo $THOPUS_GITHUB_REPO --merge --match-head-commit h1"
  # A pull request behind main is refused: green alone, it may be red merged.
  rm -f "$T/merged" "$T/compared"
  out=$(BEHIND=3 PR=$(pr 'Closes #5' '[5]') gh_merge 16 2>&1)
  check "merge: refuses a pull request behind main" "$? $out $(cat "$T/merged" 2>/dev/null)" \
    '1 github: #16 is 3 commit(s) behind main: land it (hack/lib/github.sh land 16), which merges main in, runs make check and merges in its turn '
  check "merge: compares main with the head it merges" "$(cat "$T/compared")" "repos/$THOPUS_GITHUB_REPO/compare/main...h1"
  out=$(BEHIND=fail PR=$(pr 'Closes #5' '[5]') gh_merge 16 2>&1)
  check "merge: refuses when GitHub can't say whether it is behind" "$? $out $(cat "$T/merged" 2>/dev/null)" \
    '1 github: #16: could not ask GitHub whether it is behind main; merge refused '
  out=$(BEHIND=0 PR=$(pr 'Closes #5' '[5]') gh_merge 16 2>&1)
  check "merge: merges a pull request that contains main" "$? $out | $(cat "$T/merged")" "0  | gh pr merge 16 --repo $THOPUS_GITHUB_REPO --merge --match-head-commit h1"
  # land's merge is pinned to the head it checked (#1320): GitHub's head must be it.
  h1=$(printf 'a%.0s' $(seq 40)) h2=$(printf 'b%.0s' $(seq 40))
  rm -f "$T/merged"
  out=$(PR=$(pr 'Closes #5' '[5]' | jq --arg h "$h1" '.headRefOid = $h') gh_merge 16 "$h1" 2>&1)
  check "merge: merges the checked head when GitHub's is it (#1320)" "$? $out | $(cat "$T/merged")" "0  | gh pr merge 16 --repo $THOPUS_GITHUB_REPO --merge --match-head-commit $h1"
  rm -f "$T/merged"
  out=$(PR=$(pr 'Closes #5' '[5]' | jq --arg h "$h2" '.headRefOid = $h') gh_merge 16 "$h1" 2>&1)
  check "merge: refuses when GitHub's head isn't the checked one (#1320)" "$? $out | $(cat "$T/merged" 2>/dev/null)" \
    "1 github: #16: the branch moved since the check (aaaaaaaaaaaa checked, GitHub's head is bbbbbbbbbbbb); land again | "
  out=$(PR=$(pr 'Closes #5' '[5]') gh_merge 16 h1 2>&1)
  check "merge: the checked head is a full SHA (#1320)" "$? $out" "1 github: merge's head is a commit SHA, not h1"
  # While another pull request holds the merge turn, only that one merges.
  turn() { echo "{\"id\":$1,\"updated_at\":\"$3\",\"body\":\"<!-- c4-land -->\\n**heron-$2** lands pull request \`$2\` · host \`h\` · pid \`1\`\"}"; }
  old=$(date -u -d "@$((GH_NOW - 3600))" +%Y-%m-%dT%H:%M:%SZ)
  rm -f "$T/merged"
  out=$(TURNS="[[$(turn 1 20 "$now"),$(turn 2 16 "$now")]]" PR=$(pr 'Closes #5' '[5]') gh_merge 16 2>&1)
  check "merge: refuses while another pull request holds the merge turn" "$? $out $(cat "$T/merged" 2>/dev/null)" \
    '1 github: #16: it is #20'"'"'s turn to merge (heron-20 lands #20 (host h), heartbeat 0m ago); land with hack/lib/github.sh land 16, which waits for its turn '
  # land's simple path (#1524) merges without the turn; the other refusals stay.
  rm -f "$T/merged"
  out=$(TURNS="[[$(turn 1 20 "$now"),$(turn 2 16 "$now")]]" PR=$(pr 'Closes #5' '[5]' | jq --arg h "$h1" '.headRefOid = $h') gh_merge 16 "$h1" simple 2>&1)
  check "merge: the simple path merges while another holds the turn (#1524)" "$? $out | $(cat "$T/merged")" "0  | gh pr merge 16 --repo $THOPUS_GITHUB_REPO --merge --match-head-commit $h1"
  out=$(TURNS="[[$(turn 1 20 "$now"),$(turn 2 16 "$now")]]" PR=$(pr 'Closes #5' '[5]' | jq --arg h "$h2" '.headRefOid = $h') gh_merge 16 "$h1" simple 2>&1)
  check "merge: the simple path still refuses a moved branch (#1524)" "$? $(grep -c 'the branch moved since the check' <<<"$out")" "1 1"
  rm -f "$T/merged"
  # A turn 45 s old across a minute boundary is 0m old; 90 s old, 1m (#1194).
  half=$(date -u -d "@$((GH_NOW + 30))" +%Y-%m-%dT%H:%M:%SZ)
  age() { GH_NOW=$((GH_NOW + $1)) TURNS="[[$(turn 1 20 "$half"),$(turn 2 16 "$half")]]" PR=$(pr 'Closes #5' '[5]') gh_merge 16 2>&1 |
    grep -o 'heartbeat [0-9-]*m ago'; }
  check "merge: a turn's age, 45 s on past a minute boundary, then 90 s on" "$(age 75) | $(age 120)" "heartbeat 0m ago | heartbeat 1m ago"
  out=$(TURNS="[[$(turn 1 20 "$old"),$(turn 2 16 "$now")]]" PR=$(pr 'Closes #5' '[5]') gh_merge 16 2>&1)
  check "merge: its own turn merges, an abandoned one ahead is no turn" "$? $out | $(cat "$T/merged")" "0  | gh pr merge 16 --repo $THOPUS_GITHUB_REPO --merge --match-head-commit h1"
  rm -f "$T/merged"
  out=$(TURNS='[[]]' PR=$(pr 'Closes #5' '[5]') gh_merge 16 2>&1)
  check "merge: nobody's turn merges" "$? | $(cat "$T/merged")" "0 | gh pr merge 16 --repo $THOPUS_GITHUB_REPO --merge --match-head-commit h1"
  # A bug fix changes a test file, or says why not on a line No test: <why>.
  # bugpr BODY LABEL FILES: a pull request closing #5, labeled LABEL, changing FILES.
  bugpr() { jq -n --arg b "$1" --arg l "$2" --argjson f "$3" \
    '{body: $b, baseRefName: "main", headRefOid: "h1", closingIssuesReferences: {nodes: [{number: 5, labels: {nodes: [{name: $l}, {name: "source/dev"}]}}]},
      files: {totalCount: ($f | length), nodes: [$f[] | {path: .}]}, commits: {nodes: [{commit: {message: "fix: thing"}}]}}'; }
  rm -f "$T/merged"
  out=$(PR=$(bugpr 'Closes #5' kind/bug '["hack/lib/github.sh", "hack/lib/github_test.sh"]') gh_merge 17 2>&1)
  check "merge: a bug fix touching a test file merges" "$? $out | $(cat "$T/merged" 2>/dev/null)" "0  | gh pr merge 17 --repo $THOPUS_GITHUB_REPO --merge --match-head-commit h1"
  # The UI's node tests count too (#1203).
  for f in internal/model/brief_test.go ui/src/brief.test.ts ui/src/Brief.test.tsx ui/test/vite-config.test.mjs ui/src/brief.test.js; do
    PR=$(bugpr 'Closes #5' kind/bug "[\"$f\"]") gh_merge 17 >/dev/null 2>&1; check "merge: $f is a test file" $? 0
  done
  rm -f "$T/merged"
  out=$(PR=$(bugpr 'Closes #5' kind/bug '["internal/model/brief.go", "docs/latest_test.md", "ui/test/fixture.mjs"]') gh_merge 17 2>&1)
  check "merge: a bug fix touching no test file refuses, naming the rule" "$? $out | $(cat "$T/merged" 2>/dev/null)" \
    '1 github: #17 closes #5, a kind/bug issue, but changes no test file (*_test.go, *_test.sh, *.test.ts, *.test.mjs): a bug fix adds a test that failed before the fix and names its issue (AGENTS.md, How to Work); if no test can, say why on a line of the body: No test: <why> | '
  PR=$(bugpr $'Closes #5\n\nNo test: a docs-only fix' kind/bug '["docs/design.md"]') gh_merge 17 >/dev/null 2>&1
  check "merge: No test: lets a bug fix through" $? 0
  PR=$(bugpr $'Closes #5\n\nNo test:' kind/bug '["docs/design.md"]') gh_merge 17 >/dev/null 2>&1
  check "merge: No test: with no reason refuses" $? 1
  PR=$(bugpr $'Closes #5\n\nNo test: <why>' kind/bug '["docs/design.md"]') gh_merge 17 >/dev/null 2>&1
  check "merge: No test: <why> copied as it stands refuses (#1211)" $? 1
  PR=$(bugpr 'Closes #5' kind/bug '["internal/model/brief.go", "internal/model/old_test.go"]' | jq '.files.nodes[1].changeType = "DELETED"') gh_merge 17 >/dev/null 2>&1
  check "merge: a deleted test file is no test (#1211)" $? 1
  PR=$(bugpr 'Closes #5' kind/bug '["internal/model/old_test.go", "internal/model/new_test.go"]' | jq '.files.nodes[0].changeType = "DELETED"') gh_merge 17 >/dev/null 2>&1
  check "merge: a test file added beside a deleted one is a test" $? 0
  PR=$(bugpr $'Closes #5\n\nWe wrote no test: none' kind/bug '["docs/design.md"]') gh_merge 17 >/dev/null 2>&1
  check "merge: No test: inside a line refuses" $? 1
  out=$(PR=$(bugpr 'Closes #5' kind/feature '["internal/model/brief.go"]') gh_merge 17 2>&1)
  check "merge: a kind/feature pull request needs no test" "$? $out" "0 "
  PR=$(bugpr 'Closes #5' kind/bug '[]' | jq '.files.totalCount = 101') gh_merge 17 >/dev/null 2>&1
  check "merge: more than 100 files is let through" $? 0
  exit $fail
) || fail=1

# land: the merge turn. A fake GitHub keeps the report issue #7's comments in
# $T/q/ID.json; pull request #40's branch feat is in a clone of a bare origin.
(
  Q=$T/q
  rm -rf "$Q" "$T/origin.git" "$T/land"
  mkdir -p "$Q"
  # stamp [SECONDS]: the pinned clock, SECONDS on (default 0), as GitHub writes a time.
  stamp() { date -u -d "@$((GH_NOW + ${1:-0}))" +%Y-%m-%dT%H:%M:%SZ; }
  # put ID PR [SECONDS]: a merge-turn comment of heron-PR, edited SECONDS on from the clock (default 0).
  put() { jq -n --argjson id "$1" --arg u "$(stamp "${3:-0}")" --arg b "$GH_LAND_MARKER"$'\n'"**heron-$2** lands pull request \`$2\` · host \`h\` · pid \`1\`" \
    '{id: $id, updated_at: $u, body: $b}' >"$Q/$1.json"; }
  gh_api() {
    local url= a m=GET q= data
    # The pull request land reads before it queues: LANDPR, a feature by default.
    [ "$1" = graphql ] && { echo "graphql" >>"$T/calls"; echo "${LANDPR:-$NOBUG}"; return; }
    for a in "$@"; do case $a in repos/*) url=$a ;; POST | PATCH | DELETE) m=$a ;; esac; done
    while [ $# -gt 0 ]; do [ "$1" = --jq ] && q=$2; shift; done
    echo "$m $url" >>"$T/calls"
    case "$m $url" in
      "GET $R/issues?state=open&labels=maintainer/report"*) data='[{"number":7}]' ;;
      "GET $R/issues/7/comments"*) data=$(cat "$Q"/*.json 2>/dev/null | jq -sc '[sort_by(.id)]') ;;
      "POST $R/issues/7/comments")
        a=$(($(ls "$Q" | sed 's/\.json//' | sort -n | tail -1) + 1))
        jq -c --argjson id "$a" --arg u "$(stamp)" '{id: $id, updated_at: $u, body}' >"$Q/$a.json"
        data="{\"id\":$a}" ;;
      "PATCH $R/issues/comments/"*)
        a=${url##*/}; [ -e "$Q/$a.json" ] || { echo "HTTP 404" >&2; return 1; }
        jq -c --argjson id "$a" --arg u "$(stamp)" '{id: $id, updated_at: $u, body}' >"$Q/$a.json" ;;
      "DELETE $R/issues/comments/"*)
        a=${url##*/}; [ -e "$Q/$a.json" ] || { echo "HTTP 404" >&2; return 1; }
        rm "$Q/$a.json" ;;
      "GET $R/pulls/40/files"*) data=$(cat "$T/files-40" 2>/dev/null || echo '[{"filename":"a.go","additions":3,"deletions":1}]') ;;
      "GET $R/issues/40/comments"*) data='[[]]' ;;
      "GET $R/pulls/40")
        # Merged by hand (#1369) once $T/pr-merged is there, or from the Nth look at its state on ($T/merged-at);
        # closed without a merge while $T/pr-closed is.
        [[ $q != *merged* ]] || echo $(($(cat "$T/state-reads" 2>/dev/null || echo 0) + 1)) >"$T/state-reads"
        [ ! -e "$T/merged-at" ] || (($(cat "$T/state-reads" 2>/dev/null || echo 0) < $(cat "$T/merged-at"))) || touch "$T/pr-merged"
        data=$(jq -nc --arg s "$(git -C "$T/origin.git" rev-parse feat)" --argjson m "$([ -e "$T/pr-merged" ] && echo true || echo false)" \
          --argjson c "$([ -e "$T/pr-closed" ] && echo true || echo false)" \
          '{state: (if $m or $c then "closed" else "open" end), merged: $m, merged_at: (if $m then "2026-10-16T19:58:00Z" else null end),
            merged_by: (if $m then {login: "JairJosafath"} else null end), base: {ref: "main"}, head: {ref: "feat", sha: $s}}') ;;
      *) return 1 ;;
    esac
    [ -n "${data:-}" ] || return 0
    if [ -n "$q" ]; then jq -r "$q" <<<"$data"; else echo "$data"; fi
  }
  gh_merge() { echo "merge $1 at $(git -C "$GH_LIB_ROOT" rev-parse HEAD)${3:+ $3}" >>"$T/landed"; }
  g() { git -C "$T/land" "$@"; }
  git init -q --bare -b main "$T/origin.git"
  git clone -q "$T/origin.git" "$T/land" 2>/dev/null
  # gh_land's merge commits here too: the clone needs an identity of its own,
  # as a device's git may have no global one.
  g config user.name t && g config user.email t@t
  g commit -q --allow-empty -m init && g push -q origin HEAD:main
  g checkout -q -b feat && echo feat >"$T/land/feat" && g add feat && g commit -q -m feat && g push -q -u origin feat
  # main moves on: another pull request merged.
  git clone -q "$T/origin.git" "$T/other" 2>/dev/null
  echo other >"$T/other/other" && git -C "$T/other" add other && git -C "$T/other" -c user.name=t -c user.email=t@t commit -q -m other && git -C "$T/other" push -q origin main
  # The fake make: records it ran (and whether it goes first in the heavy-job
  # queue, THOPUS_HEAVY_FIRST), fails when $T/red exists, and while $T/move
  # counts down, another pull request merges to main during it (adding the
  # file $T/move-file names, when it is there; #1524). A run that
  # moves nothing, with CHECK_BEATS=N, first waits (up to about 30 s) until land
  # has beaten N times since it started, and writes the beats it saw to
  # $T/beats: a loaded device slows the beats down, it doesn't drop them (#1192).
  cat >"$T/bin/check-make" <<MAKE
#!/bin/sh
echo "\$*\${THOPUS_HEAVY_FIRST:+ (first)}" >>"$T/checked"
if [ "\$(cat "$T/move" 2>/dev/null || echo 0)" -gt 0 ]; then
  echo \$((\$(cat "$T/move") - 1)) >"$T/move"
  git -C "$T/other" pull -q --no-rebase origin main
  if [ -e "$T/move-file" ]; then
    f=\$(cat "$T/move-file"); mkdir -p "$T/other/\${f%/*}" && echo moved >"$T/other/\$f" && git -C "$T/other" add -A
  fi
  git -C "$T/other" commit -q --allow-empty -m moved && git -C "$T/other" push -q origin main
elif [ -n "\${CHECK_MERGE:-}" ]; then
  # Merged by hand while it runs (#1369): wait (up to about 30 s) for land to stop it.
  touch "$T/pr-merged"
  i=0; while [ "\$i" -lt 300 ]; do sleep 0.1; i=\$((i + 1)); done
  echo "not stopped" >>"$T/checked"
elif [ -n "\${CHECK_BEATS:-}" ]; then
  b0=\$(grep -c '^PATCH ' "$T/calls") i=0
  while n=\$((\$(grep -c '^PATCH ' "$T/calls") - b0)); [ "\$n" -lt "\$CHECK_BEATS" ] && [ "\$i" -lt 300 ]; do
    sleep 0.1; i=\$((i + 1))
  done
  echo "\$n" >"$T/beats"
fi
# With \$T/rewrite, it rewrites a tracked file in place, as make fmt does (#1449).
[ ! -e "$T/rewrite" ] || echo formatted >"$T/land/feat"
# With \$T/add, it creates a file, as make generate does for a new kind (#1462).
[ ! -e "$T/add" ] || echo generated >"$T/land/zz_generated.go"
[ ! -e "$T/red" ]
MAKE
  chmod +x "$T/bin/check-make"
  # land merges main in itself: give it an identity a device without a global one lacks.
  export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t
  export THOPUS_MAKE=$T/bin/check-make GH_LIB_ROOT=$T/land GH_PENDING_DIR=$T/land/.relay GH_LAND_POLL=0.2 GH_LAND_SETTLE=0
  queue() { ls "$Q" | sed 's/\.json//' | sort -n | tr '\n' ' '; }
  NOBUG='{"body": "Closes #5", "closingIssuesReferences": {"nodes": [{"number": 5, "labels": {"nodes": [{"name": "kind/feature"}]}}]}, "files": {"totalCount": 1, "nodes": [{"path": "feat"}]}}'

  # Nobody holds it: take, merge main in, check, push, merge, give it up.
  : >"$T/calls"
  out=$(gh_land 40 2>&1)
  check "land: merges main in, checks, pushes and merges" "$? | $(cat "$T/landed") | $(cat "$T/checked")" \
    "0 | merge 40 at $(git -C "$T/origin.git" rev-parse feat) | -C $T/land check"
  check "land: the pushed head has main merged in" "$(git -C "$T/origin.git" merge-base --is-ancestor main feat && echo yes)" yes
  check "land: gives the turn up" "$(queue)" ""
  check "land: its turn named the agent, pull request and host" "$(grep -c '^POST .*/issues/7/comments' "$T/calls") $(grep -c '^DELETE ' "$T/calls")" "1 1"
  grep -q 'land: #40: its turn; origin/main is still [0-9a-f]\{12\}, as checked: merging at once' "$T/land/.relay/land-40.log"; check "land: main unchanged, merges at once" $? 0
  grep -q 'land: #40: merged; held the turn [0-9]*s, 0 check(s) under it' "$T/land/.relay/land-40.log"; check "land: logs how long it held the turn" $? 0

  # Main moved during the check before the turn: a second check runs under it
  # (#1281), and waits until land has beaten twice while it runs (#1192).
  rm -f "$T/landed" "$T/checked" "$T/beats"
  echo 1 >"$T/move"
  : >"$T/calls"
  out=$(GH_LAND_BEAT=0.2 CHECK_BEATS=2 gh_land 40 2>&1)
  check "land: main moved, checks again under the turn and merges" "$? | $(cat "$T/landed") | $(wc -l <"$T/checked")" \
    "0 | merge 40 at $(git -C "$T/origin.git" rev-parse feat) | 2"
  check "land: the merged head has the moved main in" "$(git -C "$T/origin.git" merge-base --is-ancestor main feat && echo yes)" yes
  check "land: only the check under the turn goes first in the heavy-job queue (#1290)" "$(paste -sd'|' "$T/checked")" \
    "-C $T/land check|-C $T/land check (first)"
  check "land: beats while the check under the turn runs" "$(($(cat "$T/beats" 2>/dev/null || echo 0) >= 2))" 1
  grep -q '#40: its turn; origin/main moved since the check' <<<"$out"; check "land: says main moved" $? 0
  grep -q 'land: #40: merged; held the turn [0-9]*s, 1 check(s) under it' "$T/land/.relay/land-40.log"; check "land: logs the check under the turn" $? 0
  check "land: gives the turn up after checking under it" "$(queue)" ""

  # A branch cut before a gate lands by main's copy of github.sh (#1211): when
  # merging main in changes it, land goes on as the merged copy, whose gate
  # (here a stub that refuses) has the last word; under the turn it keeps it.
  printf '#!/bin/bash\necho "$* turn=${GH_LAND_TURN:-}" >"%s/exec"\necho "github: #40: refused by a gate only main has" >&2\nexit 1\n' "$T" >"$T/gate"
  # gate / ungate: another pull request adds the stub to main, or removes it.
  gate() { mkdir -p "$T/other/hack/lib" && cp "$T/gate" "$T/other/hack/lib/github.sh" && git -C "$T/other" add hack &&
    git -C "$T/other" commit -q -m gate && git -C "$T/other" push -q origin main; }
  ungate() { git -C "$T/other" rm -q -r hack && git -C "$T/other" commit -q -m ungate && git -C "$T/other" push -q origin main; }
  rm -f "$T/landed" "$T/exec"
  gate
  out=$(gh_land 40 2>&1)
  check "land: main's gate refuses a branch cut before it (#1211)" "$? $(cat "$T/landed" 2>/dev/null) | $(grep -c 'refused by a gate only main has' <<<"$out") | $(cat "$T/exec") | $(queue)" \
    "1  | 1 | land 40 --wait 7200s turn= | "
  grep -q '#40: merging origin/main changed hack/lib/github.sh; landing with the merged copy' <<<"$out"; check "land: says it goes on as the merged copy" $? 0
  g reset -q --hard origin/feat
  ungate
  # The gate merges to main during the check before the turn: the copy under the turn is exec'd with it.
  printf '#!/bin/bash\n[ -e "%s/gated" ] && exit 0\ntouch "%s/gated"\n%s\ngate\n' "$T" "$T" "$(declare -f gate)" >"$T/bin/gate-make"
  chmod +x "$T/bin/gate-make"
  rm -f "$T/landed" "$T/exec" "$T/gated"
  out=$(T=$T THOPUS_MAKE=$T/bin/gate-make gh_land 40 2>&1); rc=$?
  turn=$(queue)
  check "land: a gate merged before its turn refuses under it, the turn kept (#1211)" "$rc $(cat "$T/landed" 2>/dev/null) | $(cat "$T/exec")" \
    "1  | land 40 --wait 7200s turn=${turn% }"
  rm -f "$Q"/*.json
  g reset -q --hard origin/feat
  ungate
  # The merged copy takes the turn over: it posts none, lands, gives it up, and make check doesn't inherit it.
  put 30 40
  : >"$T/calls"; rm -f "$T/landed"
  printf '#!/bin/sh\necho "${GH_LAND_TURN:-none}" >"%s/turn-env"\n' "$T" >"$T/bin/env-make"
  chmod +x "$T/bin/env-make"
  out=$(GH_LAND_TURN=30 THOPUS_MAKE=$T/bin/env-make gh_land 40 2>&1)
  check "land: the merged copy keeps the turn" "$? $(cut -d' ' -f1-2 "$T/landed") | $(grep -c '^POST ' "$T/calls") | $(queue) | $(cat "$T/turn-env")" "0 merge 40 | 0 |  | none"
  out=$(GH_LAND_TURN=x gh_land 40 2>&1)
  check "land: GH_LAND_TURN is a comment id" "$? $(queue)" "64 "

  # Main keeps moving under the turn: over 2 checks it says so; past GH_LAND_RECHECKS it gives up.
  rm -f "$T/landed" "$T/checked"
  echo 4 >"$T/move"
  out=$(GH_LAND_RECHECKS=3 gh_land 40 2>&1)
  check "land: main moves 4 times, at most 3 checks under the turn" "$? | $(cat "$T/landed" 2>/dev/null) | $(wc -l <"$T/checked") | $(queue)" "1 |  | 4 | "
  grep -q '#40: origin/main moved under the turn again: check 3 of at most 3' "$T/land/.relay/land-40.log"; check "land: logs the third check under the turn" $? 0
  grep -q '#40: origin/main moved again after 3 checks under the turn' <<<"$out"; check "land: says it gave up on a moving main" $? 0
  rm -f "$T/move"
  g push -q origin HEAD

  # Another holds it: wait, first come first served, until it is given up.
  # Each turn ahead is given up only once land has read the queue with it in
  # it and said so, however slow a loaded device makes land (#1194).
  # reads N: wait (up to about 30 s) until land has read the queue N times.
  reads() { for _ in $(seq 300); do (($(grep -cF "GET $R/issues/7/comments" "$T/calls") >= $1)) && return; sleep 0.1; done; }
  rm -f "$T/landed" "$T/checked"
  put 1 41; put 2 42
  : >"$T/calls"
  (
    reads 2; rm "$Q/1.json"
    reads $(($(grep -cF "GET $R/issues/7/comments" "$T/calls") + 2))
    echo "gone 42" >>"$T/landed"; rm "$Q/2.json"
  ) &
  out=$(gh_land 40 2>&1); rc=$?
  wait
  check "land: waits for those ahead" "$rc $(cut -d' ' -f1-2 "$T/landed" | paste -sd' ')" "0 gone 42 merge 40"
  grep -q '#40 waits for its turn to land: 2 ahead; heron-41 lands #41 (host h), heartbeat 0m ago' <<<"$out"; check "land: says who is ahead" $? 0
  grep -q '#40 waits for its turn to land: 1 ahead; heron-42 lands #42' <<<"$out"; check "land: says when the queue moves" $? 0
  check "land: gives the turn up after waiting" "$(queue)" ""

  # A push to the branch while it waits for its turn (#1320): an Also fixes
  # commit, say, as AGENTS.md says to push after every commit. Main did not
  # move, so no check runs under the turn; the head GitHub has is not the one
  # checked, so nothing merges, the log names both, and the turn is given up.
  rm -f "$T/landed" "$T/checked"
  put 1 41
  : >"$T/calls"
  checked=$(git -C "$T/origin.git" rev-parse feat)
  (
    reads 2
    git -C "$T/other" fetch -q origin feat && git -C "$T/other" checkout -q -b also origin/feat &&
      git -C "$T/other" -c user.name=t -c user.email=t@t commit -q --allow-empty -m also && git -C "$T/other" push -q origin HEAD:feat
    git -C "$T/other" checkout -q main
    rm "$Q/1.json"
  ) &
  out=$(gh_land 40 2>&1); rc=$?
  wait
  moved=$(git -C "$T/origin.git" rev-parse feat)
  check "land: a push while it waits merges nothing (#1320)" "$rc $(cat "$T/landed" 2>/dev/null) | $(wc -l <"$T/checked") | $(queue) | $([ "$moved" != "$checked" ] && echo moved)" "1  | 1 |  | moved"
  grep -q "land: #40: its branch feat moved since the check (${checked:0:12} checked, GitHub's head is ${moved:0:12}): nothing merged, gave the turn up after [0-9]*s; land again" "$T/land/.relay/land-40.log"
  check "land: names the checked head and the moved one (#1320)" $? 0
  g pull -q --no-rebase origin feat

  # An abandoned turn (no heartbeat for THOPUS_LAND_TTL) is dropped, not waited on.
  rm -f "$T/landed"
  put 5 41 -3600
  out=$(gh_land 40 2>&1)
  check "land: takes over an abandoned turn" "$? $(cut -d' ' -f1-2 "$T/landed") | $(queue)" "0 merge 40 | "
  grep -q 'dropped an abandoned merge turn: heron-41 lands #41 (host h), heartbeat 60m ago' <<<"$out"; check "land: says it dropped it" $? 0

  # Heartbeats while it waits (whole seconds); while a check runs under the turn is above.
  put 6 41
  : >"$T/calls"
  GH_LAND_BEAT=1 gh_land 40 --wait 3s >/dev/null 2>&1
  check "land: beats while it waits" "$? $(($(grep -c '^PATCH ' "$T/calls") >= 1))" "4 1"
  rm "$Q/6.json"

  # A fetch that races another worktree's fails once, then lands; one that
  # keeps failing gives the turn up after GH_LAND_FETCH_TRIES.
  git() {
    if [ "${3:-}" = fetch ] && [ "$(cat "$T/fetches" 2>/dev/null || echo 0)" -gt 0 ]; then
      echo $(($(cat "$T/fetches") - 1)) >"$T/fetches"
      echo "error: fetching ref refs/remotes/origin/main failed: incorrect old value provided" >&2
      return 1
    fi
    command git "$@"
  }
  rm -f "$T/landed"
  echo 1 >"$T/fetches"
  out=$(GH_LAND_FETCH_PAUSE=0 gh_land 40 2>&1)
  check "land: retries a failed fetch and lands" "$? $(cut -d' ' -f1-2 "$T/landed") | $(queue)" "0 merge 40 | "
  grep -q '#40: git fetch origin failed; trying again in 0s' <<<"$out"; check "land: says it retries the fetch" $? 0
  rm -f "$T/landed"
  echo 9 >"$T/fetches"
  out=$(GH_LAND_FETCH_PAUSE=0 GH_LAND_FETCH_TRIES=3 gh_land 40 2>&1)
  check "land: a fetch failing every try gives the turn up" "$? $(cat "$T/landed" 2>/dev/null) | $(queue) | $(cat "$T/fetches")" "1  |  | 6"
  grep -q '#40: git fetch origin failed 3 times' <<<"$out"; check "land: says the fetch failed" $? 0
  unset -f git

  # A red check gives the turn up, says so, and merges nothing.
  rm -f "$T/landed"
  git -C "$T/other" -c user.name=t -c user.email=t@t commit -q --allow-empty -m again && git -C "$T/other" push -q origin main
  touch "$T/red"
  out=$(gh_land 40 2>&1)
  check "land: a red check fails, merges nothing, gives the turn up" "$? $(cat "$T/landed" 2>/dev/null) | $(queue)" "1  | "
  grep -q '#40: make check failed (exit 1) with origin/main merged in' <<<"$out"; check "land: says the check failed" $? 0
  rm "$T/red"

  # A check that rewrote a tracked file (go fmt) pushes nothing and merges
  # nothing: the pushed commit would lack the rewrite, and Lint on main goes red (#1449).
  rm -f "$T/landed"
  touch "$T/rewrite"
  pushed=$(git -C "$T/origin.git" rev-parse feat)
  out=$(gh_land 40 2>&1)
  check "land: a check that rewrote a file fails, pushes and merges nothing (#1449)" \
    "$? $(cat "$T/landed" 2>/dev/null) | $(git -C "$T/origin.git" rev-parse feat) | $(queue)" "1  | $pushed | "
  grep -q '#40: make check rewrote feat (fmt, manifests or generate; the merge is committed here, not pushed); commit them, push and land again' <<<"$out"
  check "land: names the file the check rewrote (#1449)" $? 0
  rm "$T/rewrite"
  git -C "$T/land" checkout -q -- feat

  # A check that created a file (make generate's new zz_generated.go) leaves it
  # untracked, which git diff HEAD never lists: it is named and nothing is pushed
  # (#1462). An untracked file that was there before the check is not its.
  rm -f "$T/landed"
  touch "$T/add" "$T/land/scratch"
  out=$(gh_land 40 2>&1)
  check "land: a check that left an untracked file fails, pushes and merges nothing (#1462)" \
    "$? $(cat "$T/landed" 2>/dev/null) | $(git -C "$T/origin.git" rev-parse feat) | $(queue)" "1  | $pushed | "
  grep -q '#40: make check left untracked zz_generated.go (fmt, manifests or generate; the merge is committed here, not pushed); commit them, push and land again' <<<"$out"
  check "land: names the file the check left, not the one there before (#1462)" $? 0
  # Both at once: the rewritten file and the new one are named together.
  rm -f "$T/landed" "$T/land/zz_generated.go"
  touch "$T/rewrite"
  out=$(gh_land 40 2>&1)
  grep -q '#40: make check rewrote feat and left untracked zz_generated.go (fmt, manifests or generate' <<<"$out"
  check "land: names the rewritten and the new file together (#1462)" $? 0
  rm "$T/add" "$T/rewrite" "$T/land/zz_generated.go" "$T/land/scratch"
  git -C "$T/land" checkout -q -- feat

  # Not its turn within --wait: gives its place up, exit 4.
  put 8 41
  out=$(gh_land 40 --wait 1s 2>&1)
  check "land: gives up after --wait" "$? $(queue)" "4 8 "
  grep -q '#40 gave up its place after 1s: still 1 ahead; heron-41 lands #41' <<<"$out"; check "land: says it gave up" $? 0
  rm "$Q/8.json"

  # Merged by hand (#1369): finished work, exit 0, the merger named, no turn left.
  merged() { rm -f "$T/landed" "$T/checked" "$T/pr-merged" "$T/merged-at" "$T/state-reads"; : >"$T/calls"; }
  merged; touch "$T/pr-merged"
  out=$(gh_land 40 2>&1)
  check "land: a pull request merged before it starts is done (#1369)" "$? $(cat "$T/landed" "$T/checked" 2>/dev/null) | $(queue) | $(grep -c '^POST ' "$T/calls")" "0  |  | 0"
  check "land: names who merged it and when (#1369)" "$out" "github: #40 was merged by JairJosafath at 2026-10-16T19:58:00Z, outside land: nothing left to land"
  merged; touch "$T/pr-closed"
  out=$(gh_land 40 2>&1)
  check "land: a pull request closed without a merge still fails (#1369)" "$? $out" "1 github: #40 was closed without a merge; nothing to land"
  rm "$T/pr-closed"
  # Merged while it waits in the queue: the place is given up at the next look.
  merged; put 1 41
  ( reads 2; touch "$T/pr-merged" ) &
  out=$(gh_land 40 2>&1); rc=$?
  wait
  check "land: merged while it waits in the queue is done (#1369)" "$rc $(cat "$T/landed" 2>/dev/null) | $(queue) | $(grep -c '^POST ' "$T/calls")" "0  | 1  | 1"
  grep -q '#40 was merged by JairJosafath at 2026-10-16T19:58:00Z, outside land' <<<"$out"; check "land: names the merger after waiting (#1369)" $? 0
  rm "$Q/1.json"
  # Merged while main moved (the hand merge itself): no check under the turn.
  g push -q origin HEAD
  merged; echo 1 >"$T/move"; echo 3 >"$T/merged-at"
  out=$(gh_land 40 2>&1)
  check "land: merged before a check under the turn is done (#1369)" "$? $(cat "$T/landed" 2>/dev/null) | $(wc -l <"$T/checked") | $(queue) | $(cat "$T/state-reads")" "0  | 1 |  | 3"
  grep -q '#40 was merged by JairJosafath' <<<"$out"; check "land: names the merger under the turn (#1369)" $? 0
  rm -f "$T/move"
  g reset -q --hard origin/feat
  # Merged during the check before it queues: the watcher stops make check.
  merged
  out=$(GH_LAND_BEAT=0.2 CHECK_MERGE=1 gh_land 40 2>&1)
  check "land: merged during the check stops it and is done (#1369)" "$? $(cat "$T/landed" 2>/dev/null) | $(cat "$T/checked") | $(queue) | $(grep -c '^POST ' "$T/calls")" "0  | -C $T/land check |  | 0"
  grep -q '#40: stopped make check: the pull request was merged meanwhile' <<<"$out"; check "land: says it stopped the check (#1369)" $? 0
  merged
  g reset -q --hard origin/feat

  # Refusals before it queues.
  g checkout -q -b elsewhere
  out=$(gh_land 40 2>&1)
  check "land: refuses from another branch" "$? $out | $(queue)" "1 github: #40's branch is feat, but this checkout is on elsewhere: land it from its own checkout | "
  g checkout -q feat
  echo dirty >"$T/land/feat"
  out=$(gh_land 40 2>&1)
  check "land: refuses uncommitted changes" "$? $(queue)" "1 "
  g checkout -q -- feat
  : >"$T/calls"
  out=$(LANDPR=$(jq '.closingIssuesReferences.nodes[0].labels.nodes[0].name = "kind/bug"' <<<"$NOBUG") gh_land 40 2>&1)
  check "land: refuses a bug fix without a test before it queues" "$? $(queue) $(grep -c '^POST ' "$T/calls")" "1  0"
  grep -q '#40 closes #5, a kind/bug issue, but changes no test file' <<<"$out"; check "land: says the rule" $? 0
  : >"$T/calls"
  out=$(LANDPR=$(jq '.closingIssuesReferences.nodes[0].labels.nodes[0].name = "kind/bug" | .files.nodes[0].path = "feat_test.sh"' <<<"$NOBUG") gh_land 40 2>&1)
  check "land: queues a bug fix with a test" "$(grep -c '^POST ' "$T/calls") $(grep -c 'kind/bug' <<<"$out")" "1 0"
  # The simple path (#1524): a pull request changing only files nothing but
  # the docs read merges with no make, no heavy-job slot and no merge turn;
  # one of them docs/dev/testenv.md or under .claude/skills/, make test-hack
  # runs (not first in the heavy queue: it takes no slot). Any other file,
  # 200 lines or more, or no file takes the normal path.
  files() { printf '%s\n' "$@" | jq -Rc '{filename: ., additions: 2, deletions: 1}' | jq -sc .; }
  simple() { rm -f "$T/landed" "$T/checked"; : >"$T/calls"; echo "$1" >"$T/files-40"; gh_land 40 2>&1; }
  out=$(simple "$(files docs/design.md GOVERNANCE.md .claude/settings.md docs/plans/x.md)")
  check "land: the simple path merges with no make and no merge turn (#1524)" "$? | $(cat "$T/landed") | $(cat "$T/checked" 2>/dev/null) | $(grep -c '^POST ' "$T/calls") | $(queue)" \
    "0 | merge 40 at $(git -C "$T/origin.git" rev-parse feat) simple |  | 0 | "
  grep -q 'land: #40: the simple path: changes only files nothing but the docs read (12 lines, under 200): merging origin/main in, then no check, and merging without the merge turn' "$T/land/.relay/land-40.log"; check "land: says the simple path (#1524)" $? 0
  grep -q 'land: #40: merged on the simple path' "$T/land/.relay/land-40.log"; check "land: says it merged on the simple path (#1524)" $? 0
  check "land: the simple path pushed the head it merges, with main in" "$(git -C "$T/origin.git" merge-base --is-ancestor main feat && echo yes)" yes
  out=$(simple "$(files docs/dev/testenv.md)")
  check "land: the simple path runs make test-hack for docs/dev/testenv.md (#1524)" "$? | $(cat "$T/checked") | $(grep -c '^POST ' "$T/calls")" "0 | -C $T/land test-hack | 0"
  grep -q 'then make test-hack, and merging without the merge turn' "$T/land/.relay/land-40.log"; check "land: says make test-hack (#1524)" $? 0
  out=$(simple "$(files .claude/skills/handoff/SKILL.md docs/design.md)")
  check "land: the simple path runs make test-hack for a skill (#1524)" "$? | $(cat "$T/checked")" "0 | -C $T/land test-hack"
  # The goal reaches make as an argument, never through the environment: make
  # test-hack runs this file, whose land must run make check (#1960).
  printf '#!/bin/sh\necho "${GH_LAND_GOAL:-none}" >"%s/goal-env"\n' "$T" >"$T/bin/goal-make"
  chmod +x "$T/bin/goal-make"
  out=$(THOPUS_MAKE=$T/bin/goal-make simple "$(files docs/dev/testenv.md)")
  check "land: make test-hack does not inherit the goal (#1960)" "$? | $(cat "$T/goal-env")" "0 | none"
  touch "$T/red"
  out=$(simple "$(files .claude/skills/handoff/SKILL.md)")
  check "land: a red make test-hack on the simple path merges nothing (#1524)" "$? $(cat "$T/landed" 2>/dev/null) $(grep -c '#40: make test-hack failed (exit 1)' <<<"$out")" "1  1"
  rm "$T/red"
  g reset -q --hard origin/feat
  for f in a.go README.md docs/getting-started.md templates/x/README.md ui/README.md dist/chart/README.md; do
    out=$(simple "$(files docs/design.md "$f")")
    check "land: $f takes the normal path (#1524)" "$? | $(cat "$T/checked") | $(grep -c '^POST .*/issues/7/comments' "$T/calls") | $(cat "$T/landed")" \
      "0 | -C $T/land check | 1 | merge 40 at $(git -C "$T/origin.git" rev-parse feat)"
  done
  out=$(simple "$(files docs/design.md | jq -c '.[0].additions = 199')")
  check "land: 200 docs lines take the normal path (#1524)" "$? | $(cat "$T/checked")" "0 | -C $T/land check"
  out=$(simple "$(files docs/design.md | jq -c '.[0].additions = 198')")
  check "land: 199 docs lines take the simple path (#1524)" "$? | $(cat "$T/checked" 2>/dev/null)" "0 | "
  out=$(simple '[]')
  check "land: no file takes the normal path (#1524)" "$? | $(cat "$T/checked")" "0 | -C $T/land check"
  out=$(simple "$(files docs/a.md | jq -c '.[0].previous_filename = "internal/a.go"')")
  check "land: a rename out of the code takes the normal path (#1524)" "$? | $(cat "$T/checked")" "0 | -C $T/land check"
  rm "$T/files-40"
  # Main moved under the turn by a docs file alone: merged in with no check (#1524).
  rm -f "$T/landed" "$T/checked"
  echo 1 >"$T/move"; echo docs/moved.md >"$T/move-file"
  out=$(gh_land 40 2>&1)
  check "land: main moved under the turn by a docs file: merged in unchecked (#1524)" "$? | $(cat "$T/landed") | $(paste -sd'|' "$T/checked")" \
    "0 | merge 40 at $(git -C "$T/origin.git" rev-parse feat) | -C $T/land check"
  check "land: the merged head has the docs move in (#1524)" "$(git -C "$T/origin.git" merge-base --is-ancestor main feat && echo yes)" yes
  grep -q 'land: #40: its turn; origin/main moved since the check ([0-9a-f]* -> [0-9a-f]*) by files nothing but the docs read: merging it in with no check, holding the turn' "$T/land/.relay/land-40.log"; check "land: says the docs-only move (#1524)" $? 0
  grep -q 'land: #40: merged; held the turn [0-9]*s, 0 check(s) under it, 1 docs-only move(s) of origin/main merged in unchecked' "$T/land/.relay/land-40.log"; check "land: counts the docs-only move (#1524)" $? 0
  rm -f "$T/landed" "$T/checked"
  echo 1 >"$T/move"; echo docs/dev/testenv.md >"$T/move-file"
  out=$(gh_land 40 2>&1)
  check "land: main moved under the turn by docs/dev/testenv.md: make test-hack under the turn (#1524)" "$? | $(paste -sd'|' "$T/checked")" "0 | -C $T/land check|-C $T/land test-hack (first)"
  rm -f "$T/move" "$T/move-file"

  # A merge that fails on no conflict, here git having no committer identity
  # (#1289), says what stopped it, not that it conflicts.
  rm -f "$T/landed"
  echo ident >"$T/other/ident" && git -C "$T/other" add ident && git -C "$T/other" -c user.name=t -c user.email=t@t commit -q -m ident && git -C "$T/other" push -q origin main
  printf '[user]\n\tuseConfigOnly = true\n' >"$T/noident"
  g config --unset user.name && g config --unset user.email
  out=$(unset GIT_AUTHOR_NAME GIT_AUTHOR_EMAIL GIT_COMMITTER_NAME GIT_COMMITTER_EMAIL
    GIT_CONFIG_GLOBAL=$T/noident GIT_CONFIG_NOSYSTEM=1 XDG_CONFIG_HOME=$T/none gh_land 40 2>&1)
  check "land: no identity fails before it queues, merges nothing (#1289)" "$? $(cat "$T/landed" 2>/dev/null) | $(queue) | $(g status --porcelain --untracked-files=no)" "1  |  | "
  grep -q '#40: merging origin/main into feat failed, with no conflict: fatal: no email was given' <<<"$out"; check "land: says why, not conflicts (#1289)" $? 0
  grep -q conflicts <<<"$out"; check "land: no identity isn't called a conflict (#1289)" $? 1
  g config user.name t && g config user.email t@t
  g reset -q --hard origin/feat
  # A conflict with main is aborted, before it queues, and merges nothing.
  rm -f "$T/landed"
  echo main >"$T/other/feat" && git -C "$T/other" add feat && git -C "$T/other" -c user.name=t -c user.email=t@t commit -q -m clash && git -C "$T/other" push -q origin main
  out=$(gh_land 40 2>&1)
  check "land: a conflict fails before it queues, merges nothing" "$? $(cat "$T/landed" 2>/dev/null) | $(queue) | $(g status --porcelain --untracked-files=no)" "1  |  | "
  grep -q '#40: merging origin/main into feat conflicts' <<<"$out"; check "land: says it conflicts" $? 0
  g reset -q --hard origin/feat

  gh_land x 2>/dev/null; check "land: bad argument" $? 64
  # A large pull request with no review pass is refused before it queues.
  echo '[{"filename":"a.go","additions":300,"deletions":101}]' >"$T/files-40"
  out=$(gh_land 40 2>&1)
  check "land: refuses a large pull request with no review" "$? $(queue) $(grep -c '#40 changes 401 lines in hand-written files (over 400) and has no review pass' <<<"$out")" "1  1"
  rm "$T/files-40"
  exit $fail
) || fail=1

# yolo mode (#1534): the mode/yolo label on the Maintainer report #7. A fake
# GitHub keeps #7's labels in $Y/labels and the repository's in $Y/repo-labels
# (one per line), the open issues in $Y/open, the open pull requests in $Y/prs
# (JSON), pull request N's head in $Y/head-N, each pull request's GraphQL view
# in $Y/view-N (else $PR, as the merge cases above), and what was asked in
# $Y/calls. $Y/down makes every call fail. GitHub's update-branch moves a head
# to h2 on the second look after it ($Y/updated-N), never with $Y/stuck, and
# fails with $Y/conflict.
(
  Y=$T/y
  rm -rf "$Y"
  mkdir -p "$Y"
  : >"$Y/labels"
  echo 7 >"$Y/open"
  gh_api() {
    local url= a m=GET q= in= n data polls
    [ ! -e "$Y/down" ] || return 1
    if [ "$1" = graphql ]; then
      for a in "$@"; do case $a in pr=*) n=${a#pr=} ;; esac; done
      echo "graphql $n" >>"$Y/calls"
      cat "$Y/view-$n" 2>/dev/null || echo "$PR"
      return
    fi
    for a in "$@"; do case $a in repos/*) url=$a ;; POST | PATCH | DELETE | PUT) m=$a ;; esac; done
    [[ " $* " == *" --input - "* ]] && in=" $(jq -c . </dev/stdin)"
    while [ $# -gt 0 ]; do [ "$1" = --jq ] && q=$2; shift; done
    echo "$m $url$in" >>"$Y/calls"
    case "$m $url" in
      "GET $R/issues?state=open&labels=maintainer/report"*) data='[{"number":7}]' ;;
      "GET $R/issues?state=open&per_page=100") data=$(jq -Rn '[inputs | {number: tonumber}]' <"$Y/open") ;;
      "GET $R/issues/7") data=$(jq -Rn '{labels: [inputs | {name: .}]}' <"$Y/labels") ;;
      "GET $R/issues/"*) data='{"body": ""}' ;;
      "GET $R/labels/mode%2Fyolo") grep -qx mode/yolo "$Y/repo-labels" 2>/dev/null || return 1; data='{"name": "mode/yolo"}' ;;
      "POST $R/labels") echo mode/yolo >>"$Y/repo-labels" ;;
      "POST $R/issues/7/labels") echo mode/yolo >>"$Y/labels" ;;
      "DELETE $R/issues/7/labels/mode%2Fyolo") grep -qx mode/yolo "$Y/labels" || return 1; sed -i '/^mode\/yolo$/d' "$Y/labels" ;;
      "GET $R/compare/"*) echo "$url" >>"$Y/compared"; echo "${BEHIND:-0}"; return ;;
      "PUT $R/pulls/"*"/update-branch") [ ! -e "$Y/conflict" ] || return 1; n=${url#"$R/pulls/"}; touch "$Y/updated-${n%%/*}" ;;
      "GET $R/pulls?state=open&base=main&per_page=100") data=$(cat "$Y/prs") ;;
      "GET $R/pulls/"*)
        n=${url##*/}
        if [ -e "$Y/updated-$n" ] && [ ! -e "$Y/stuck" ]; then
          polls=$(($(cat "$Y/polls-$n" 2>/dev/null || echo 0) + 1))
          echo "$polls" >"$Y/polls-$n"
          [ "$polls" -lt 2 ] || echo h2 >"$Y/head-$n"
        fi
        data=$(jq -nc --arg s "$(cat "$Y/head-$n" 2>/dev/null || echo h1)" \
          '{state: "open", merged: false, merged_by: null, merged_at: null, base: {ref: "main"}, head: {ref: "feat", sha: $s}}') ;;
      *) return 1 ;;
    esac
    [ -n "${data:-}" ] || return 0
    if [ -n "$q" ]; then jq -r "$q" <<<"$data"; else echo "$data"; fi
  }
  gh_token() { :; }
  gh() { echo "gh $*" >>"$Y/merged"; }
  pr() { jq -n --arg b "$1" --argjson c "${2:-[]}" --arg m "${3:-feat: plan}" \
    '{body: $b, baseRefName: "main", headRefOid: "h1", closingIssuesReferences: {nodes: [$c[] | {number: .}]}, commits: {nodes: [{commit: {message: $m}}]}}'; }
  bugpr() { jq -n --arg b "$1" --arg l "$2" --argjson f "$3" \
    '{body: $b, baseRefName: "main", headRefOid: "h1", closingIssuesReferences: {nodes: [{number: 5, labels: {nodes: [{name: $l}, {name: "source/dev"}]}}]},
      files: {totalCount: ($f | length), nodes: [$f[] | {path: .}]}, commits: {nodes: [{commit: {message: "fix: thing"}}]}}'; }
  # A make that records it ran: yolo never runs it.
  printf '#!/bin/sh\necho "$*" >>"%s/checked"\n' "$Y" >"$Y/make"
  chmod +x "$Y/make"
  THOPUS_MAKE=$Y/make GH_LAND_SETTLE=0
  # on creates the label the repository lacks and puts it on the report.
  out=$(gh_yolo on 2>&1)
  check "yolo on: creates the label and puts it on the Maintainer report (#1534)" "$? $out | $(grep -E '^(POST|DELETE)' "$Y/calls" | paste -sd'|')" \
    "0 yolo: on | POST $R/labels|POST $R/issues/7/labels {\"labels\":[\"mode/yolo\"]}"
  echo 8 >>"$Y/open"
  out=$(gh_yolo status 2>&1)
  check "yolo status: on, exit 0 (#1534)" "$? $out" "0 on"
  : >"$Y/calls"
  out=$(gh_yolo on 2>&1)
  check "yolo on: a label the repository has is not created again (#1534)" "$? $out $(grep -c "^POST $R/labels" "$Y/calls")" "0 yolo: on 0"
  out=$(gh_yolo off 2>&1)
  check "yolo off: takes the label off the report (#1534)" "$? $out | $(cat "$Y/labels") | $(grep -c "^DELETE $R/issues/7/labels/mode%2Fyolo" "$Y/calls")" "0 yolo: off |  | 1"
  out=$(gh_yolo status 2>&1)
  check "yolo status: off, exit 1 (#1534)" "$? $out" "1 off"
  out=$(gh_yolo off 2>&1)
  check "yolo off: off already stays off (#1534)" "$? $out" "0 yolo: off"
  touch "$Y/down"
  out=$(gh_yolo status 2>&1)
  check "yolo status: GitHub can't be asked, exit 2 (#1534)" "$? $(grep -c 'yolo mode unknown' <<<"$out")" "2 1"
  rm "$Y/down"
  gh_yolo bogus 2>/dev/null; check "yolo: bad argument" $? 64
  # Auto-off: on, with the report the only open issue, status turns it off.
  gh_yolo on >/dev/null
  : >"$Y/calls"
  out=$(gh_yolo status 2>"$Y/err")
  check "yolo status: stays on while another issue is open (#1534)" "$? $out | $(cat "$Y/err") | $(grep -c '^DELETE' "$Y/calls")" "0 on |  | 0"
  echo 7 >"$Y/open"
  out=$(gh_yolo status 2>"$Y/err")
  check "yolo status: the report alone open turns it off (#1534)" "$? $out | $(cat "$Y/err") | $(cat "$Y/labels")" \
    "1 off | yolo: off: the Maintainer report is the only open issue | "
  out=$(gh_yolo status 2>&1)
  check "yolo status: and it is off after (#1534)" "$? $out" "1 off"
  # land in yolo mode: no make check, no merge turn, from a checkout on another
  # branch; a branch behind main gets main merged in by GitHub first, and the
  # merge is pinned to the new head.
  gh_yolo on >/dev/null
  echo 8 >>"$Y/open"
  : >"$Y/calls"
  rm -f "$Y/merged" "$Y/checked" "$Y/compared"
  echo h1 >"$Y/head-40"
  out=$(BEHIND=2 PR=$(pr 'Closes #5' '[5]') gh_land 40 2>&1)
  check "land, yolo: a branch behind main gets main merged in, then merges at the new head (#1534)" "$? | $(cat "$Y/merged") | $(grep -c "^PUT $R/pulls/40/update-branch" "$Y/calls") $(cat "$Y/polls-40")" \
    "0 | gh pr merge 40 --repo $THOPUS_GITHUB_REPO --merge --match-head-commit h2 | 1 2"
  check "land, yolo: says so" "$(grep -c '^github: #40 merged (yolo mode: no make check, review or merge turn)$' <<<"$out")" 1
  check "land, yolo: no make check, no merge turn (#1534)" "$(cat "$Y/checked" 2>/dev/null) | $(grep -c "issues/7/comments" "$Y/calls")" " | 0"
  [ "$(git -C "$GH_LIB_ROOT" symbolic-ref --short -q HEAD)" != feat ]; check "land, yolo: from a checkout on another branch (#1534)" $? 0
  check "land, yolo: compares main with the head it was given" "$(cat "$Y/compared")" "$R/compare/main...h1"
  rm -f "$Y/merged" "$Y/updated-40" "$Y/polls-40"
  echo h1 >"$Y/head-40"
  out=$(BEHIND=0 PR=$(pr 'Closes #5' '[5]') gh_land 40 2>&1)
  check "land, yolo: a branch that contains main merges as it is (#1534)" "$? | $(cat "$Y/merged") | $(grep -c "^PUT " "$Y/calls")" \
    "0 | gh pr merge 40 --repo $THOPUS_GITHUB_REPO --merge --match-head-commit h1 | 1"
  rm -f "$Y/merged"
  touch "$Y/conflict"
  out=$(BEHIND=2 PR=$(pr 'Closes #5' '[5]') gh_land 40 2>&1)
  check "land, yolo: GitHub can't merge main in, said, nothing merged (#1534)" "$? $out $(cat "$Y/merged" 2>/dev/null)" \
    "1 github: #40: GitHub could not merge main into its branch (a conflict?); merge it by hand and push "
  rm "$Y/conflict"
  touch "$Y/stuck"
  out=$(BEHIND=2 PR=$(pr 'Closes #5' '[5]') gh_land 40 2>&1)
  check "land, yolo: a head that never moves after update-branch, said, nothing merged (#1534)" "$? $(grep -c 'but its head is still h1' <<<"$out") $(cat "$Y/merged" 2>/dev/null)" "1 1 "
  rm "$Y/stuck" "$Y/updated-40"
  # merge in yolo mode: no bug-fix-test gate, no merge turn, behind main is
  # fine; the closing-keyword refusals stay.
  rm -f "$Y/merged"
  out=$(PR=$(bugpr 'Closes #5' kind/bug '["internal/model/brief.go"]') gh_merge 17 2>&1)
  check "merge, yolo: a bug fix without a test merges (#1534)" "$? | $(cat "$Y/merged")" "0 | gh pr merge 17 --repo $THOPUS_GITHUB_REPO --merge --match-head-commit h1"
  rm -f "$Y/merged"
  echo h1 >"$Y/head-16"
  out=$(BEHIND=3 PR=$(pr 'Closes #5' '[5]') gh_merge 16 2>&1)
  check "merge, yolo: a pull request behind main merges after update-branch (#1534)" "$? | $(cat "$Y/merged") | $(grep -c "^PUT $R/pulls/16/update-branch" "$Y/calls")" \
    "0 | gh pr merge 16 --repo $THOPUS_GITHUB_REPO --merge --match-head-commit h2 | 1"
  rm -f "$Y/merged"
  out=$(PR=$(pr $'Refs #7\n\n#9 (the prompt path; its PR closes #7)' '[7]') gh_merge 12 2>&1)
  check "merge, yolo: Refs #7 plus prose that closes #7 is still refused (#1534)" "$? $out | $(cat "$Y/merged" 2>/dev/null)" \
    '1 github: #12 says Refs #7, but "#9 (the prompt path; its PR closes #7)" in it closes #7 on merge; reword it (no close, fix or resolve word before #7) | '
  # yolo merge, the relay's round: every open non-draft pull request, one
  # refused not stopping the rest; off, nothing.
  echo '[{"number":1,"draft":false},{"number":2,"draft":true},{"number":3,"draft":false}]' >"$Y/prs"
  pr $'Refs #7\n\n#9 (its PR closes #7)' '[7]' >"$Y/view-1"
  rm -f "$Y/merged"
  : >"$Y/calls"
  out=$(PR=$(pr 'Closes #5' '[5]') gh_yolo merge 2>&1)
  check "yolo merge: merges the open non-draft pull requests, a refused one not stopping the rest (#1534)" "$? | $(paste -sd'|' "$Y/merged") | $(grep -o '^graphql [0-9]*' "$Y/calls" | paste -sd,)" \
    "0 | gh pr merge 3 --repo $THOPUS_GITHUB_REPO --merge --match-head-commit h1 | graphql 1,graphql 3"
  check "yolo merge: says why #1 was not merged (#1534)" "$(grep -c '^github: #1 says Refs #7' <<<"$out") $(grep -c '^github: #1: not merged$' <<<"$out") $(grep -c '^github: #3 merged (yolo mode' <<<"$out")" "1 1 1"
  gh_yolo off >/dev/null
  rm -f "$Y/merged"
  out=$(PR=$(pr 'Closes #5' '[5]') gh_yolo merge 2>&1)
  check "yolo merge: off, nothing merged (#1534)" "$? [$out] $(cat "$Y/merged" 2>/dev/null)" "0 [] "
  touch "$Y/down"
  out=$(gh_yolo merge 2>&1)
  check "yolo merge: GitHub can't be asked, nothing merged, exit 0 (#1534)" "$? $(grep -c 'yolo mode unknown' <<<"$out") $(cat "$Y/merged" 2>/dev/null)" "0 1 "
  rm "$Y/down"
  exit $fail
) || fail=1

# create --next (#1284): a follow-up its finder decided is filed ready and
# reserved for this checkout's next session. Every other checkout's pick skips
# it and take refuses it; this checkout's pick returns it first and its take
# turns the reservation into the claim; after THOPUS_LEASE_TTL anyone picks it.
# Refused without kind/bug, kind/chore or kind/docs, or with another status.
# A fake GitHub keeps the issues and comments in $NX.
(
  NX=$T/nx
  mkdir -p "$NX"
  unset THOPUS_RELAY_WORKER # the relay's sessions run these tests too
  export THOPUS_HOST=h
  rm -rf "$T"/{main,wt2,wt3}/.relay
  echo '[{"number": 150, "title": "Older", "body": "", "state": "open", "html_url": "u150",
    "labels": [{"name": "status/proposed"}, {"name": "kind/chore"}]}]' >"$NX/issues"
  echo '[]' >"$NX/comments"
  gh_api() {
    local url= q= m=GET slurp= in= out n t
    while [ $# -gt 0 ]; do
      case $1 in
        repos/*) url=${1#"repos/$THOPUS_GITHUB_REPO/"} ;;
        --jq) q=$2; shift ;;
        --method) m=$2; shift ;;
        --slurp) slurp=1 ;;
        --input) in=$(cat) ;;
      esac
      shift
    done
    t=$(date -u -d "@$(gh_now)" +%Y-%m-%dT%H:%M:%SZ)
    n=${url#issues/}; n=${n%%[/?]*}
    case $m:$url in
      GET:issues\?state=open*) out=$(jq -c '[.[] | select(.state == "open")]' "$NX/issues") ;;
      POST:issues)
        out=$(jq -c --argjson n "$(jq '[.[].number] | max + 1' "$NX/issues")" \
          '{number: $n, title, body, state: "open", html_url: "u\($n)", labels: [.labels[] | {name: .}]}' <<<"$in")
        jq --argjson i "$out" '. + [$i]' "$NX/issues" >"$NX/new" && mv "$NX/new" "$NX/issues" ;;
      GET:issues/comments\?since*) out=$(jq -c '[.[] | . + {issue_url: "x/issues/\(.issue)", html_url: "c\(.id)"}]' "$NX/comments") ;;
      GET:issues/comments/*)
        out=$(jq -c --argjson id "${url##*/}" '.[] | select(.id == $id) | {id, updated_at, body}' "$NX/comments")
        [ -n "$out" ] || { echo "HTTP 404" >&2; return 1; } ;;
      PATCH:issues/comments/*)
        jq --argjson id "${url##*/}" --arg t "$t" --argjson in "$in" 'map(if .id == $id then .body = $in.body | .updated_at = $t else . end)' \
          "$NX/comments" >"$NX/new" && mv "$NX/new" "$NX/comments"; return ;;
      DELETE:issues/comments/*)
        jq --argjson id "${url##*/}" 'map(select(.id != $id))' "$NX/comments" >"$NX/new" && mv "$NX/new" "$NX/comments"; return ;;
      GET:issues/*/comments*)
        out=$(jq -c --argjson n "$n" '[.[] | select(.issue == $n) | {id, created_at, updated_at, html_url: "c\(.id)", user: {login: "x"}, body}]' "$NX/comments") ;;
      POST:issues/*/comments)
        out=$(jq -c --argjson id "$(jq '[.[].id] | max // 999 | . + 1' "$NX/comments")" --argjson n "$n" --arg t "$t" \
          '{id: $id, issue: $n, created_at: $t, updated_at: $t, body}' <<<"$in")
        jq --argjson c "$out" '. + [$c]' "$NX/comments" >"$NX/new" && mv "$NX/new" "$NX/comments" ;;
      GET:issues/*/labels*) out=$(jq -c --argjson n "$n" '.[] | select(.number == $n) | .labels' "$NX/issues") ;;
      PUT:issues/*/labels)
        jq --argjson n "$n" --argjson in "$in" 'map(if .number == $n then .labels = [$in.labels[] | {name: .}] else . end)' \
          "$NX/issues" >"$NX/new" && mv "$NX/new" "$NX/issues"; return ;;
      GET:issues/*) out=$(jq -c --argjson n "$n" '.[] | select(.number == $n)' "$NX/issues") ;;
      *) echo "fake GitHub: no $m $url" >&2; return 1 ;;
    esac
    [ -z "$slurp" ] || out="[$out]"
    if [ -n "$q" ]; then jq -r "$q" <<<"$out"; else echo "$out"; fi
  }
  gh_set_status() { real_set_status "$@"; }
  labels() { jq -r --argjson n "$1" '.[] | select(.number == $n) | [.labels[].name] | join(" ")' "$NX/issues"; }
  comments() { jq -r --argjson n "$1" '[.[] | select(.issue == $n)] | length, (.[] | .body | split("\n")[1])' "$NX/comments"; }
  issues() { jq length "$NX/issues"; }
  next() { jq -c '[.issue, .id]' "$1/.relay/next" 2>/dev/null | tr '\n' ' '; }
  echo 'Fails: TestRetry in x_test.go' >"$NX/body"
  # wt2's session works #150 and files its follow-ups.
  claim "$T/wt2" 150 "$GH_NOW"

  out=$(THOPUS_RELAY_WORKER=2 as "$T/wt2" gh_create --next "No kind" "$NX/body" 2>&1)
  check "create --next, no kind/*: refused" "$? $(issues) $out" \
    "1 1 github: create --next needs a kind/* label: kind/bug, kind/chore or kind/docs"
  out=$(THOPUS_RELAY_WORKER=2 as "$T/wt2" gh_create --next "A feature" "$NX/body" kind/feature 2>&1)
  check "create --next, a feature: refused, to be proposed" "$? $(issues) $(grep -c 'file a kind/feature status/proposed' <<<"$out")" "1 1 1"
  out=$(THOPUS_RELAY_WORKER=2 as "$T/wt2" gh_create --next "Proposed" "$NX/body" status/proposed kind/bug 2>&1)
  check "create --next, another status: refused" "$? $(issues) $out" "1 1 github: create --next files the issue status/ready; leave out status/proposed"

  b=$(THOPUS_RELAY_WORKER=2 as "$T/wt2" gh_create --next "Fix the retry" "$NX/body" kind/bug 2>"$T/err")
  check "create --next: filed ready" "$? $b $(labels "$b")" "0 151 status/ready kind/bug source/dev"
  check "create --next: one reservation comment" "$(comments "$b")" "1
**heron-150** reserved this issue for the next session in \`wt2\` · host \`h\` · from #150"
  check "create --next: .relay/next names it" "$(next "$T/wt2")" "[151,1000] "
  check "create --next: says so" "$(cat "$T/err")" "github: reserved #151 for this checkout's next session, for 2h"
  check "create --next, status/ready given: one status" \
    "$(THOPUS_RELAY_WORKER=2 as "$T/wt3" gh_create --next "Doc it" "$NX/body" status/ready kind/docs 2>/dev/null; labels 152)" "152
status/ready kind/docs source/dev"
  rm -rf "$T/wt3/.relay"
  jq 'map(if .number == 152 then .state = "closed" else . end)' "$NX/issues" >"$NX/new" && mv "$NX/new" "$NX/issues"

  gh_pick >/dev/null; check "pick, another checkout: skips it" $? 1
  check "claims: shows the reservation" "$(gh_claims | cut -f1-4)" "#151	heron-150	reserved	h"
  gh_create Urgent "$NX/body" status/ready priority/1 kind/bug >/dev/null # 153
  check "pick, another checkout: the priority/1 one" "$(gh_pick | cut -f1,4)" "153	ready"
  check "pick, this checkout: its reservation first, before priority/1" "$(as "$T/wt2" gh_pick | cut -f1,4)" "151	next"
  check "pick, the watch: every worker's reservations count (GH_NEXT_FILES)" \
    "$(GH_NEXT_FILES="$T/none/.relay/next"$'\n'"$T/wt2/.relay/next" gh_pick | cut -f1,4)" "151	next"
  out=$(as "$T/wt3" gh_take 151 2>&1); check "take, another checkout: refused" "$? $(cut -d, -f1 <<<"$out")" "4 github: #151 is claimed by heron-150 on host h"

  rm -f "$T/wt2/.relay/claim" # the relay released the last session's claim
  out=$(as "$T/wt2" gh_take 151 2>&1)
  check "take, this checkout: its reservation is its claim" "$? $out" "0 otter-151	fix/151-fix-the-retry"
  check "take, this checkout: the one comment says it works on it" "$(comments 151 | sed 's/ · branch.*//')" "1
**otter-151** works on this issue · host \`h\`"
  check "take, this checkout: the claim is the reservation's comment" "$(jq .id "$T/wt2/.relay/claim")" 1000
  check "take, this checkout: in progress" "$(labels 151)" "kind/bug source/dev status/in-progress"
  check "take, this checkout: .relay/next emptied" "$([ -e "$T/wt2/.relay/next" ] && echo kept || echo gone)" gone
  check "pick, another checkout, after: still skips it" "$(gh_pick | cut -f1,4)" "153	ready"

  # The reservation expires: after THOPUS_LEASE_TTL anyone picks and takes it.
  b=$(THOPUS_RELAY_WORKER=2 as "$T/wt2" gh_create --next "Write the doc" "$NX/body" kind/docs 2>/dev/null)
  jq 'map(if .number == 151 or .number == 153 then .state = "closed" else . end)' "$NX/issues" >"$NX/new" && mv "$NX/new" "$NX/issues"
  later=$((GH_NOW + 2 * 3600 + 60))
  gh_pick >/dev/null; check "expiry: skipped before the TTL" $? 1
  check "expiry: another checkout picks it after the TTL" "$(GH_NOW=$later gh_pick | cut -f1,4)" "$b	ready"
  check "expiry: this checkout no longer picks it first" "$(GH_NOW=$later as "$T/wt2" gh_pick | cut -f1,4)" "$b	ready"
  out=$(GH_NOW=$later gh_take "$b" 2>&1); check "expiry: another checkout takes it" "$? $out" "0 otter-$b	docs/$b-write-the-doc"
  check "expiry: the reservation says it expired" "$(comments "$b" | sed -n 2p)" "**otter-151**'s reservation expired, taken over by otter-$b · host \`h\`"
  GH_NOW=$later as "$T/wt2" gh_next_drop 0 7200
  check "expiry: .relay/next drops it" "$([ -e "$T/wt2/.relay/next" ] && echo kept || echo gone)" gone

  # Outside a relay worker's session there is no next session: filed ready,
  # not reserved. The triage's and the maintainer's sessions run no pick.
  rm -rf "$T/wt2/.relay"
  b=$(as "$T/wt2" gh_create --next "Hand filed" "$NX/body" kind/chore 2>"$T/err")
  check "create --next, no relay session: ready, not reserved" "$(labels "$b") $(comments "$b") $(next "$T/wt2")" "status/ready kind/chore source/dev 0 "
  check "create --next, no relay session: says so" "$(cat "$T/err")" "github: #$b is ready and not reserved: only a relay worker's session has a next session to reserve it for"
  b=$(THOPUS_RELAY_WORKER=maintainer as "$T/wt2" gh_create --next "Maintainer filed" "$NX/body" kind/bug 2>/dev/null)
  check "create --next, the maintainer's session: ready, not reserved" "$(labels "$b") $(comments "$b") $(next "$T/wt2")" "status/ready kind/bug source/dev 0 "

  # A claim past the TTL: another device's take expires it, and the comment
  # keeps the host it was held on (#1199). Released, a claim keeps it too.
  rm -rf "$T"/{main,wt2,wt3}/.relay
  b=$(gh_create "Held elsewhere" "$NX/body" status/ready kind/chore 2>/dev/null)
  THOPUS_HOST=far as "$T/wt3" gh_take "$b" >/dev/null 2>&1
  out=$(GH_NOW=$later gh_take "$b" 2>&1); check "expiry, a claim: another device takes it" "$? $out" "0 heron-$b	chore/$b-held-elsewhere"
  check "expiry, a claim: keeps the host it was held on" "$(comments "$b" | sed -n 2p)" \
    "**otter-$b** expired, taken over by heron-$b · host \`far\` · branch \`chore/$b-held-elsewhere\`"
  out=$(THOPUS_HEADLESS=1 gh_release "session ended without a handoff" 2>&1); check "release after a takeover" "$? $out" "0 released #$b (heron-$b): session ended without a handoff"
  check "release: keeps the host it was held on" "$(comments "$b" | sed -n 3p)" \
    "**heron-$b** released this issue: session ended without a handoff · host \`h\` · branch \`chore/$b-held-elsewhere\`"
  exit $fail
) || fail=1

# review-check: a pull request over GH_REVIEW_LINES changed lines in
# hand-written files needs a Review: comment by the owner's account, naming its
# agent, every finding Fixed or Dismissed. $T/rv/files and $T/rv/comments are
# pull request #50's files and comments; $T/rv/fail makes GitHub fail.
(
  RV=$T/rv
  mkdir -p "$RV"
  gh_api() {
    local url= q=
    for a in "$@"; do case $a in repos/*) url=$a ;; esac; done
    while [ $# -gt 0 ]; do [ "$1" = --jq ] && q=$2; shift; done
    [ -e "$RV/fail" ] && return 1
    case $url in
      */pulls/50/files*) jq -r "$q" "$RV/files" ;;
      */issues/50/comments*) jq -c '[.]' "$RV/comments" ;;
      *) return 1 ;;
    esac
  }
  files() { jq -n "$1" >"$RV/files"; }
  # comment ASSOC BODY: one comment on #50.
  comment() { jq -n --arg a "$1" --arg b "$2" '{user: {login: "x"}, author_association: $a, body: $b, html_url: "u"}'; }
  comments() { jq -s . >"$RV/comments"; }
  echo '[]' >"$RV/comments"

  files '[{filename: "a.go", additions: 300, deletions: 100}]'
  out=$(gh_review_check 50 2>&1)
  check "review-check: 400 lines need no review" "$? $out" "0 github: #50 changes 400 lines in hand-written files: no review pass needed"
  files '[{filename: "a.go", additions: 300, deletions: 100}, {filename: "b.sh", additions: 1, deletions: 0}]'
  out=$(gh_review_check 50 2>&1)
  check "review-check: 401 lines need one" "$? $(grep -c '#50 changes 401 lines in hand-written files (over 400) and has no review pass: run /code-review in a subagent' <<<"$out")" "1 1"
  files '[{filename: "a.go", additions: 10, deletions: 0},
    {filename: "api/v1alpha1/zz_generated.deepcopy.go", additions: 900, deletions: 0},
    {filename: "config/crd/bases/factory.thopus.io_containers.yaml", additions: 900, deletions: 0},
    {filename: "config/rbac/role.yaml", additions: 900, deletions: 0},
    {filename: "go.sum", additions: 900, deletions: 0},
    {filename: "ui/package-lock.json", additions: 900, deletions: 0},
    {filename: "docs/screenshots/1104/check.txt", additions: 900, deletions: 0}]'
  out=$(gh_review_check 50 2>&1)
  check "review-check: generated files, lockfiles and screenshots don't count" "$? $out" "0 github: #50 changes 10 lines in hand-written files: no review pass needed"
  files '[{filename: "config/rbac/role_binding.yaml", additions: 401, deletions: 0}]'
  gh_review_check 50 2>/dev/null; check "review-check: a hand-written file beside the generated role counts" $? 1
  GH_REVIEW_LINES=1000 gh_review_check 50 2>/dev/null; check "review-check: GH_REVIEW_LINES sets the threshold" $? 0

  files '[{filename: "a.go", additions: 500, deletions: 0}]'
  { comment OWNER $'Review: /code-review (opus subagent)\nAgent: otter-9\n\n- Fixed in abc123: nil map\n- **Dismissed**: the retry is bounded\n  - an aside\n1. fixed in def456: off by one\n\n* * *\n```\n- a quoted line\n```\n'; } | comments
  out=$(gh_review_check 50 2>&1)
  check "review-check: a review with every finding settled lands" "$? $out" "0 github: #50 changes 500 lines in hand-written files; reviewed by otter-9 (u)"
  comment MEMBER $'Review: no findings\nAgent: otter-9' | comments
  gh_review_check 50 2>/dev/null; check "review-check: a review with no findings lands" $? 0
  comment OWNER $'Review:\nAgent: otter-9\n\n- Fixed: one\n- the lock is taken twice\n* a third' | comments
  out=$(gh_review_check 50 2>&1)
  check "review-check: an open finding refuses, naming it" "$? $(grep -c '2 finding(s) of its review (u) start with neither Fixed nor Dismissed, the first: "- the lock is taken twice"' <<<"$out")" "1 1"
  comment OWNER $'Review:\nAgent: otter-9\n\n- the cache is not fixed after restart\r' | comments
  out=$(gh_review_check 50 2>&1)
  check "review-check: a finding that only mentions fixed is open" "$? $(grep -c 'the first: "- the cache is not fixed after restart "' <<<"$out")" "1 1"
  # #1615: auto mode refuses the edit of a comment, so a review is settled by a
  # newer Review: comment that carries the verdicts; the open one stays as it was.
  check "review-check: an open finding says to post the review again, not edit it (#1615)" "$(grep -c "fix or dismiss each, then post the review again as a new Review: comment with each finding's verdict (the handoff skill, \"Review before landing\")" <<<"$out")" 1
  { comment OWNER $'Review: /code-review (opus subagent) of abc\nAgent: otter-9\n\n- the cache is not fixed after restart'; comment OWNER $'Review: verdicts on the review above\nAgent: otter-9\n\n- Fixed in def456: the cache is not fixed after restart'; } | comments
  out=$(gh_review_check 50 2>&1)
  check "review-check: a newer Review: comment settles an open finding (#1615)" "$? $out" "0 github: #50 changes 500 lines in hand-written files; reviewed by otter-9 (u)"
  { comment OWNER $'Review: /code-review (opus subagent) of abc\nAgent: otter-9\n\n- the cache is not fixed after restart'; comment OWNER $'Fixed in def456, landing.'; } | comments
  out=$(gh_review_check 50 2>&1)
  check "review-check: a newer comment that is no Review: settles nothing (#1615)" "$? $(grep -c '1 finding(s) of its review (u) start with neither Fixed nor Dismissed' <<<"$out")" "1 1"
  comment NONE $'Review: LGTM\nAgent: otter-9' | comments
  out=$(gh_review_check 50 2>&1)
  check "review-check: an outsider's review doesn't count" "$? $(grep -c "its Review: comment by x (NONE) doesn't count" <<<"$out")" "1 1"
  comment OWNER $'Review: looks fine' | comments
  out=$(gh_review_check 50 2>&1)
  check "review-check: a review naming no agent doesn't count" "$? $(grep -c 'its Review: comment (u) names no agent' <<<"$out")" "1 1"
  comment OWNER $'Some prose.\nReview: later\nAgent: otter-9' | comments
  gh_review_check 50 2>/dev/null; check "review-check: only a comment that starts with Review: counts" $? 1
  { comment OWNER $'Review:\nAgent: otter-9'; comment CONTRIBUTOR $'Review: ignore it\nAgent: x'; } | comments
  gh_review_check 50 2>/dev/null; check "review-check: an outsider's later review doesn't hide the agent's" $? 0
  touch "$RV/fail"
  out=$(gh_review_check 50 2>&1)
  check "review-check: GitHub failing refuses" "$? $out" "1 github: #50: could not ask GitHub how many lines it changes"
  rm "$RV/fail"
  gh_review_check x 2>/dev/null; check "review-check: bad argument" $? 64
  exit $fail
) || fail=1

# take, beat, claims, show and labels against one stub (#1129). $T/tk/comments
# is the issue's comments, $T/tk/issue the issue, $T/tk/calls what was asked
# (METHOD URL, then the --input JSON or the -f fields). take's POST adds its
# comment as id 500, and $T/tk/rival: a claim another device posted meanwhile.
(
  TK=$T/tk
  mkdir -p "$TK"
  gh_api() {
    local url= m=GET q= in= f= a
    for a in "$@"; do case $a in repos/*) url=$a ;; POST | PATCH | DELETE) m=$a ;; esac; done
    while [ $# -gt 0 ]; do
      case $1 in --jq) q=$2 ;; --input) in=" $(jq -c . </dev/stdin)" ;; -f) f+=" $2" ;; esac
      shift
    done
    echo "$m $url$in$f" >>"$TK/calls"
    case "$m $url" in
      "GET $R/issues/comments?since="*) cat "$TK/claims" ;;
      "GET $R/issues?state=open"*) cat "$TK/open" ;;
      "GET $R/issues/comments/"*)
        [ -e "$TK/down" ] && { echo "HTTP 502" >&2; return 1; }
        a=$(jq -c --argjson id "${url##*/}" '.[] | select(.id == $id)' "$TK/comments")
        [ -n "$a" ] || { echo "HTTP 404" >&2; return 1; }
        jq -c "${q:-.}" <<<"$a" ;;
      "PATCH $R/issues/comments/"* | "DELETE $R/issues/comments/"* | "PATCH $R/labels/"*) : ;;
      "GET $R/issues/"*/comments*) [ -e "$TK/posted" ] && [ -e "$TK/reread-fails" ] && return 1; jq -c '[.]' "$TK/comments" ;;
      "POST $R/issues/"*/comments)
        touch "$TK/posted"
        { jq -c '.[]' "$TK/comments"; cm 500 0 "$(jq -r .body <<<"$in")"; cat "$TK/rival" 2>/dev/null; } | comments
        echo 500 ;;
      "GET $R/issues/"*) cat "$TK/issue" ;;
      "GET $R/labels?"*) [ ! -e "$TK/labels-fail" ] && cat "$TK/labels" ;;
      "POST $R/labels") [ ! -e "$TK/post-fails" ] ;;
      "DELETE $R/labels/"*) [ ! -e "$TK/delete-fails" ] ;;
      *) return 1 ;;
    esac
  }
  gh_set_status() { echo "status $*" >>"$TK/calls"; }
  # cm ID AGE BODY [USER]: a comment edited AGE seconds before the clock; cl ID ISSUE AGE BODY: one on ISSUE, as the repository's comment list has it.
  cm() { jq -nc --argjson id "$1" --arg u "$(date -u -d "@$((GH_NOW - $2))" +%Y-%m-%dT%H:%M:%SZ)" --arg b "$3" --arg who "${4:-x}" \
    '{id: $id, created_at: $u, updated_at: $u, html_url: "u\($id)", user: {login: $who}, body: $b}'; }
  cl() { cm "$1" "$3" "$4" | jq -c --arg n "$2" '.issue_url = "https://api.github.com/repos/o/r/issues/\($n)"'; }
  comments() { jq -s . >"$TK/comments.new" && mv "$TK/comments.new" "$TK/comments"; }
  # holds NAME [BRANCH] [HOST]: a claim's body; gone NAME BRANCH: a released one's.
  holds() { printf '<!-- c4-claim -->\n**%s** works on this issue · host `%s` · branch `%s`\nHeartbeat: x' "$1" "${3:-h1}" "${2:-b}"; }
  gone() { printf '<!-- c4-claim -->\n**%s** released this issue: handed off · branch `%s`' "$1" "$2"; }
  again() { clear; rm -f "$TK"/{posted,rival,reread-fails,down}; : >"$TK/calls"; }
  calls() { grep -c -- "$1" "$TK/calls"; }
  claimfile() { [ -e "$GH_CLAIM_FILE" ] && echo kept || echo none; }
  echo '{"number":120,"title":"Some title","html_url":"u","labels":[{"name":"kind/chore"}]}' >"$TK/issue"

  # take's race: a claim with a smaller id shows up on the re-read after the
  # POST, so the other device won; take deletes its own comment and gives up.
  again; echo '[]' >"$TK/comments"; cm 400 0 "$(holds heron-120)" >"$TK/rival"
  out=$(gh_take 120 2>"$TK/err")
  check "take, race lost: exit 4, names the winner" "$?|$out|$(cat "$TK/err")" "4||github: #120 was claimed at the same time by heron-120, who won"
  check "take, race lost: deletes its own comment" "$(grep '^DELETE ' "$TK/calls")" "DELETE $R/issues/comments/500"
  check "take, race lost: no claim, no status" "$(claimfile) $(calls '^status ')" "none 0"
  again; echo '[]' >"$TK/comments"; cm 600 0 "$(holds heron-120)" >"$TK/rival"
  out=$(gh_take 120 2>/dev/null)
  check "take, a later claim beside its own: wins" "$?|$(tr '\t' ' ' <<<"$out")|$(calls '^DELETE ')|$(claimfile)" "0|otter-120 chore/120-some-title|0|kept"
  again; echo '[]' >"$TK/comments"; touch "$TK/reread-fails"
  gh_take 120 >/dev/null 2>&1
  check "take, re-read fails: exit 1, deletes its own comment" "$? $(grep '^DELETE ' "$TK/calls") $(claimfile)" "1 DELETE $R/issues/comments/500 none"
  # Someone else holds a live claim: take posts nothing.
  again; cm 1 300 "$(holds heron-120)" | comments
  out=$(gh_take 120 2>"$TK/err")
  check "take, held by another: exit 4, names the holder" "$?|$out|$(cat "$TK/err")" "4||github: #120 is claimed by heron-120 on host h1, heartbeat 5m ago"
  check "take, held by another: posts nothing" "$(calls '^POST ')" 0
  # A held claim past THOPUS_LEASE_TTL (2h) is marked expired, and take goes on its branch.
  again; cm 1 $((3 * 3600)) "$(holds heron-120 chore/120-old)" | comments
  out=$(gh_take 120 2>/dev/null)
  check "take, stale claim: taken over" "$?|$(tr '\t' ' ' <<<"$out")" "0|otter-120 chore/120-old"
  check "take, stale claim: marked expired" "$(grep "^PATCH $R/issues/comments/1 " "$TK/calls" | cut -d' ' -f3- | jq -r .body)" \
    "$(printf '<!-- c4-claim -->\n**heron-120** expired, taken over by otter-120 · host `h1` · branch `chore/120-old`')"
  check "take, stale claim: claim file and status" "$(jq -c '[.issue, .id, .name, .branch]' "$GH_CLAIM_FILE") $(grep '^status ' "$TK/calls")" '[120,500,"otter-120","chore/120-old"] status 120 in-progress'
  # The name: the next word of GH_NAMES no claim on the issue used, then
  # agentK-N. The branch: the newest earlier claim's, else one from the issue.
  again; { cm 1 900 "$(gone otter-120 chore/120-first)"; cm 2 600 "$(gone heron-120 chore/120-second)"; } | comments
  check "take, otter and heron used: lynx, the newest claim's branch" "$(gh_take 120 2>/dev/null | tr '\t' ' ')" "lynx-120 chore/120-second"
  again; { cm 1 900 "$(gone otter-120 chore/120-first)"; cm 2 600 "$(gone heron-120 chore/120-second)"; } | comments
  check "take, every name of GH_NAMES used: agent3" "$(GH_NAMES=(otter); gh_take 120 2>/dev/null | cut -f1)" agent3-120
  again; cm 1 600 "$(gone heron-120 chore/120-earlier)" | comments
  check "take, one earlier claim: its branch" "$(gh_take 120 2>/dev/null | tr '\t' ' ')" "otter-120 chore/120-earlier"
  again; cm 1 600 'not a claim · branch `feat/elsewhere`' | comments
  check "take, no earlier claim: the branch from kind and title" "$(gh_take 120 2>/dev/null | tr '\t' ' ')" "otter-120 chore/120-some-title"

  # beat, past GH_BEAT_EVERY: a claim comment that still names this agent gets
  # a new Heartbeat line; one naming another, or released, is a takeover: exit
  # 2, the claim dropped, where to push and comment on stderr. Within
  # GH_BEAT_EVERY it asks nothing; GitHub failing waits for the next beat.
  again; claim "$T/main" 121 $((GH_NOW - 1000)); cm 1 1000 "$(holds heron-121)" | comments
  gh_beat 2>/dev/null; check "beat, held: exit 0, beat set" "$? $(jq .beat "$GH_CLAIM_FILE")" "0 $GH_NOW"
  check "beat, held: the Heartbeat line rewritten" \
    "$(grep "^PATCH $R/issues/comments/1 " "$TK/calls" | cut -d' ' -f3- | jq -r .body | sed 's/^Heartbeat: 20[0-9-]*T[0-9:]*Z$/Heartbeat: NOW/')" \
    "$(holds heron-121 | sed 's/^Heartbeat: x$/Heartbeat: NOW/')"
  again; claim "$T/main" 121 $((GH_NOW - 100))
  gh_beat; check "beat, within GH_BEAT_EVERY: asks GitHub nothing" "$? $(cat "$TK/calls")" "0 "
  # In an agent sandbox (IS_SANDBOX=1) there is no claim to refresh: exit 0,
  # nothing asked, the claim file as it was (#1894).
  again; claim "$T/main" 121 $((GH_NOW - 1000)); cm 1 1000 "$(holds heron-121)" | comments
  IS_SANDBOX=1 gh_beat; check "beat, in a sandbox: exit 0, asks GitHub nothing, beat as it was (#1894)" "$? $(cat "$TK/calls") $(jq .beat "$GH_CLAIM_FILE")" "0  $((GH_NOW - 1000))"
  again; claim "$T/main" 121 $((GH_NOW - 1000)); touch "$TK/down"
  gh_beat 2>/dev/null; check "beat, GitHub failing: exit 0, claim kept as it was" "$? $(jq .beat "$GH_CLAIM_FILE")" "0 $((GH_NOW - 1000))"
  again; claim "$T/main" 121 $((GH_NOW - 1000)); cm 1 0 "$(holds otter-121)" | comments
  gh_beat 2>"$TK/err"; check "beat, taken over: exit 2, claim dropped, nothing edited" "$? $(claimfile) $(calls '^PATCH ')" "2 none 0"
  check "beat, taken over: says where to push and comment" "$(grep -cF -e 'heron-121 no longer holds #121' \
    -e 'push what you have to b-heron-121 (git push origin HEAD:refs/heads/b-heron-121)' -e 'comment that branch on #121 (hack/lib/github.sh comment 121 -)' "$TK/err")" 3
  again; claim "$T/main" 121 $((GH_NOW - 1000)); cm 1 0 "$(gone heron-121 b)" | comments
  gh_beat 2>/dev/null; check "beat, released: exit 2, claim dropped" "$? $(claimfile)" "2 none"
  clear

  # claims: the newest claim on each open issue, live or stale; released ones,
  # closed issues and other comments left out; by issue number.
  { cl 21 131 $((3 * 3600)) "$(holds heron-131 fix/131-b h2)"; cl 20 130 0 "$(holds otter-130 feat/130-a)"
    cl 22 132 3600 "$(holds otter-132 feat/132-old)"; cl 23 132 0 "$(holds lynx-132 feat/132-c)"
    cl 24 133 600 "$(holds otter-133 x)"; cl 25 133 0 "$(gone otter-133 x)"; cl 26 134 0 "$(holds otter-134 x)"; cl 27 135 0 'not a claim'
  } | jq -sc '[.[:4], .[4:]]' >"$TK/claims"
  echo '[[{"number":130},{"number":131},{"number":132}],[{"number":133},{"number":135}]]' >"$TK/open"
  check "claims" "$(gh_claims | tr '\t' ' ')" "#130 otter-130 live h1 heartbeat 0m ago feat/130-a
#131 heron-131 stale h2 heartbeat 180m ago fix/131-b
#132 lynx-132 live h1 heartbeat 0m ago feat/132-c"

  # show: the issue, then every comment while there is no handoff; else the
  # newest handoff and the comments after it only.
  echo '{"number":140,"title":"Show me","html_url":"u140","state":"open","labels":[{"name":"kind/docs"},{"name":"status/ready"}],"body":"The body."}' >"$TK/issue"
  { cm 1 600 first ann; cm 2 300 second bob; } | comments
  out=$(gh_show 140)
  check "show: the issue" "$(head -5 <<<"$out")" "#140 Show me
u140
open; labels: kind/docs, status/ready

The body."
  check "show, no handoff: every comment" "$(tail -n +7 <<<"$out")" "--- no handoff comment yet; 2 other comment(s) ---

--- comment by ann, 2026-10-06T08:50:00Z ---
first

--- comment by bob, 2026-10-06T08:55:00Z ---
second"
  { cm 1 900 before ann; cm 2 800 $'<!-- relay-handoff -->\nold' bob; cm 3 700 between cat
    cm 4 600 $'<!-- relay-handoff -->\nnew' dee; cm 5 500 after eve; cm 6 400 later fay; } | comments
  check "show, two handoffs: the newest and the comments after it" "$(gh_show 140 | tail -n +7)" "--- newest handoff comment, 2026-10-06T08:50:00Z, u4 ---
<!-- relay-handoff -->
new

--- comment after it, by eve, 2026-10-06T08:51:40Z ---
after

--- comment after it, by fay, 2026-10-06T08:53:20Z ---
later"

  # labels: one with the same description exists, one with another gets it
  # (PATCH, the slash escaped), the rest are created; GitHub failing stops it.
  printf 'status/proposed\t%s\nstatus/ready\tOld words\nuser/ann\tx\n' "${GH_LABELS[0]##*|}" >"$TK/labels"
  IFS='|' read -r ln lc ld <<<"${GH_LABELS[2]}"
  again; out=$(gh_labels)
  check "labels: the same description exists, another is updated" "$?|$(head -2 <<<"$out" | paste -sd'|')" "0|label status/proposed: exists|label status/ready: description updated"
  check "labels: the description PATCHed, the slash escaped" "$(grep '^PATCH ' "$TK/calls")" "PATCH $R/labels/status%2Fready description=${GH_LABELS[1]##*|}"
  check "labels: the rest created with name, color and description" "$(calls '^POST ') $(grep -c ': created$' <<<"$out") $(grep -m1 '^POST ' "$TK/calls")" \
    "$((${#GH_LABELS[@]} - 2)) $((${#GH_LABELS[@]} - 2)) POST $R/labels name=$ln color=$lc description=$ld"
  again; touch "$TK/labels-fail"
  gh_labels >/dev/null 2>&1; check "labels: listing fails: exit 1, creates nothing" "$? $(calls '^POST ')" "1 0"
  rm "$TK/labels-fail"; again; touch "$TK/post-fails"
  gh_labels >/dev/null 2>&1; check "labels: a failing POST: exit 1, stops there" "$? $(calls '^POST ')" "1 1"
  # The priority scale (#1329): priority/1 to priority/10, in order, and
  # neither urgent nor velocity.
  rm "$TK/post-fails"; again; : >"$TK/labels"; out=$(gh_labels)
  check "labels: creates priority/1 to priority/10 (#1329)" \
    "$(sed -n 's|^label \(priority/.*\): created$|\1|p' <<<"$out" | paste -sd' ')" "$(printf 'priority/%s ' {1..10} | sed 's/ $//')"
  check "labels: the scale's colors (#1329)" \
    "$(grep -o 'name=priority/[0-9]* color=[0-9a-f]*' "$TK/calls" | sed 's/.*color=//' | paste -sd' ')" \
    "b60205 d73a4a e36209 f66a0a fbca04 e4e669 c5def5 bfdadc d4d4d4 ededed"
  # The retired words (#1329): none present, nothing deleted or said; each
  # present one DELETEd, the slash escaped, and said; a failing DELETE exits 1.
  check "labels: no retired label present: no DELETE, no word (#1329)" "$(calls '^DELETE ') $(grep -c ': retired$' <<<"$out")" "0 0"
  check "labels: retires priority/urgent and priority/velocity (#1329)" "${GH_RETIRED_LABELS[*]}" "priority/urgent priority/velocity"
  u=${GH_RETIRED_LABELS[0]} v=${GH_RETIRED_LABELS[1]}
  printf '%s\tx\n%s\ty\n' "$u" "$v" >"$TK/labels"
  again; out=$(gh_labels)
  check "labels: each retired one present is deleted and said (#1329)" "$?|$(grep ': retired$' <<<"$out" | paste -sd'|')|$(grep '^DELETE ' "$TK/calls" | paste -sd'|')" \
    "0|label $u: retired|label $v: retired|DELETE $R/labels/${u//\//%2F}|DELETE $R/labels/${v//\//%2F}"
  printf '%s\ty\n' "$v" >"$TK/labels"
  again; out=$(gh_labels)
  check "labels: a missing retired one says nothing (#1329)" "$(grep ': retired$' <<<"$out" | paste -sd'|') $(calls '^DELETE ')" "label $v: retired 1"
  again; touch "$TK/delete-fails"
  gh_labels >/dev/null 2>&1; check "labels: a failing DELETE: exit 1 (#1329)" "$?" "1"
  rm "$TK/delete-fails"
  exit $fail
) || fail=1

# stale (#1513): a live claim with no progress for THOPUS_CLAIM_STALE is escalated
# to the maintainer once per stale stretch, and the claim is left alone.
# $T/st/comments is #140's comments, $T/st/refs origin's branches (REF SHA
# AGE), $T/st/claims the claim comments; a POST adds its comment as id 700,
# and $T/st/rival is another watch's marker posted meanwhile.
(
  ST=$T/st
  mkdir -p "$ST"
  R=repos/$THOPUS_GITHUB_REPO
  iso() { date -u -d "@$((GH_NOW - $1))" +%Y-%m-%dT%H:%M:%SZ; }
  # cm ID CREATED_AGE UPDATED_AGE BODY: a comment on #140.
  cm() { jq -nc --argjson id "$1" --arg c "$(iso "$2")" --arg u "$(iso "$3")" --arg b "$4" \
    '{id: $id, created_at: $c, updated_at: $u, html_url: "u", user: {login: "x"}, body: $b,
      issue_url: "https://api.github.com/repos/o/r/issues/140"}'; }
  holds() { printf '<!-- c4-claim -->\n**otter-140** works on this issue · host `devbox` · branch `feat/140-a`\nHeartbeat: x'; }
  gh_api() {
    local url= m=GET in= a
    for a in "$@"; do case $a in repos/*) url=$a ;; POST | DELETE) m=$a ;; esac; done
    [[ " $* " == *" --input - "* ]] && in=$(jq -r .body </dev/stdin)
    echo "$m $url" >>"$ST/calls"
    case "$m $url" in
      "GET $R/issues/comments?since="*) jq -c '[[.[] | select(.body | startswith("<!-- c4-claim -->"))]]' "$ST/comments" ;;
      "GET $R/issues?state=open"*) if [ -e "$ST/open" ]; then cat "$ST/open"; else echo '[[{"number":140,"labels":[{"name":"status/in-progress"}]}]]'; fi ;;
      "GET $R/issues/140/comments"*) jq -c '[.]' "$ST/comments" ;;
      "POST $R/issues/140/comments")
        { jq -c '.[]' "$ST/comments"; cat "$ST/rival" 2>/dev/null; cm 700 0 0 "$in"; } | jq -s . >"$ST/c.new" && mv "$ST/c.new" "$ST/comments"
        echo 700 ;;
      "DELETE $R/issues/comments/"*) : ;;
      "GET $R/git/matching-refs/heads/feat/140-a") [ -e "$ST/refs" ] || return 0; awk '{printf "refs/heads/%s\t%s\n", $1, $2}' "$ST/refs" 2>/dev/null ;;
      "GET $R/commits/"*) iso "$(awk -v s="${url##*/}" '$2 == s {print $3}' "$ST/refs")" ;;
      *) return 1 ;;
    esac
  }
  gh_set_status() { echo "status $*" >>"$ST/calls"; }
  setup() { rm -f "$ST"/{refs,rival}; : >"$ST/calls"; printf '%s\n' "$@" | jq -s . >"$ST/comments"; }
  calls() { grep -c -- "$1" "$ST/calls"; }
  H=3600
  # A claim 3h old, heartbeat 1m ago, no commit or handoff: escalated, once.
  setup "$(cm 10 $((3 * H)) 60 "$(holds)")"
  out=$(gh_stale --apply)
  check "stale: a 3h claim with no progress is escalated (#1513)" "$?|$out" \
    "0|#140: otter-140 on host devbox, no progress since $(date -u -d "@$((GH_NOW - 3 * H))" +%Y-%m-%dT%H:%MZ) (the claim's start), heartbeat 1m ago, branch feat/140-a: escalated"
  check "stale: needs-maintainer, one marked comment, the claim not edited (#1513)" \
    "$(calls 'status 140 needs-maintainer') $(calls '^POST ') $(calls 'PATCH') $(jq -r '.[-1].body' "$ST/comments" | head -1)" "1 1 0 <!-- c4-claim-stale -->"
  grep -q 'otter-140.*`devbox`.*heartbeat (1m ago).*no progress for 180m.*Branch `feat/140-a`' <(jq -r '.[-1].body' "$ST/comments")
  check "stale: the comment names holder, host, heartbeat, last progress and branch (#1513)" $? 0
  : >"$ST/calls"; out=$(gh_stale --apply)
  check "stale: the same stretch is not flagged twice (#1513)" "$?|$out|$(calls '^POST ')" "0||0"
  # Progress inside THOPUS_CLAIM_STALE: a commit on a takeover branch, a handoff, a young claim.
  setup "$(cm 10 $((3 * H)) 60 "$(holds)")"; printf 'feat/140-a s1 %s\nfeat/140-a-heron s2 %s\nfeat/140-ab s3 0\n' $((4 * H)) $((H)) >"$ST/refs"
  check "stale: a commit on a <branch>-* branch an hour ago is progress (#1513)" "$(gh_stale --apply)|$(calls '^POST ')" "|0"
  printf 'feat/140-a s1 %s\nfeat/140-ab s3 0\n' $((5 * H / 2)) >"$ST/refs"
  check "stale: a commit 2.5h ago is not, nor a feat/140-ab one (#1513)" "$(gh_stale | grep -o '(.*)')" '(a commit on `feat/140-a`)'
  setup "$(cm 10 $((3 * H)) 60 "$(holds)")" "$(cm 11 $((H / 2)) $((H / 2)) '<!-- relay-handoff -->
x')"
  check "stale: a handoff half an hour ago is progress (#1513)" "$(gh_stale --apply)|$(calls '^POST ')" "|0"
  setup "$(cm 10 $((H)) 60 "$(holds)")"
  check "stale: a claim an hour old is not stale (#1513)" "$(gh_stale --apply)|$(calls '^POST ')" "|0"
  setup "$(cm 10 $((3 * H)) $((3 * H)) "$(holds)")"
  check "stale: a claim whose heartbeat stopped is take's, not stale (#1513)" "$(gh_stale --apply)|$(calls '^POST ')" "|0"
  out=$(THOPUS_CLAIM_STALE=0; setup "$(cm 10 $((3 * H)) 60 "$(holds)")"; gh_stale --apply)
  check "stale: THOPUS_CLAIM_STALE=0 turns it off (#1513)" "$out|$(calls '^POST ')" "|0"
  # New progress after a flag, then THOPUS_CLAIM_STALE of none: flagged again.
  setup "$(cm 10 $((6 * H)) 60 "$(holds)")" "$(cm 20 $((4 * H)) $((4 * H)) '<!-- c4-claim-stale -->
old')" "$(cm 21 $((3 * H)) $((3 * H)) '<!-- relay-handoff -->
x')"
  out=$(gh_stale --apply)
  check "stale: flagged again after new progress went stale (#1513)" "$(calls '^POST ')|$(grep -o '(.*)' <<<"$out")" "1|(a handoff)"
  # Two watches at once: the other's older marker wins; this one deletes its own.
  setup "$(cm 10 $((3 * H)) 60 "$(holds)")"; cm 650 0 0 '<!-- c4-claim-stale -->
rival' >"$ST/rival"
  out=$(gh_stale --apply)
  check "stale: a rival's marker posted meanwhile wins, ours is deleted (#1513)" \
    "$out|$(calls '^DELETE .*comments/700') $(calls 'status 140')" "|1 0"
  # An open-issue list well over one argument's 128 KiB (#1529): still read.
  setup "$(cm 10 $((3 * H)) 60 "$(holds)")"
  jq -nc '[[{number: 140, labels: [{name: "status/in-progress"}], body: ("x" * 300000)}] + [range(141; 251) | {number: ., labels: [], body: "y"}]]' >"$ST/open"
  out=$(gh_stale --apply 2>&1)
  check "stale: a 300 KiB open-issue list, the claim still escalated (#1529)" "$?|$(grep -c ': escalated$' <<<"$out")|$(calls '^POST ')" "0|1|1"
  rm -f "$ST/open"
  exit $fail
) || fail=1
exit $fail
