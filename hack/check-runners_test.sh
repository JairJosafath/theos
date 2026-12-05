#!/usr/bin/env bash
# Tests for hack/check-runners.sh (#466): the shared runners and the
# project's pool are told apart, a label with several runners counts once,
# offline runners don't count, and a missing or unexpected label fails.
# Run: hack/check-runners_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
ROOT=$(cd "$(dirname "$0")/.." && pwd)
CHECK=$ROOT/hack/check-runners.sh
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

# runners ID:LABEL:STATUS...: a runners API answer.
runners() {
  local r out=()
  for r in "$@"; do
    IFS=: read -r id label status <<<"$r"
    out+=("{\"id\":$id,\"name\":\"r$id\",\"status\":\"$status\",\"labels\":[{\"name\":\"$label\"}]}")
  done
  local IFS=,
  echo "{\"runners\":[${out[*]}],\"total_count\":${#out[@]}}"
}

shared=(1:base:idle 2:go:idle 3:image:idle)
pool=(4:base:idle 5:go:idle 6:go-release:idle 7:go-release:idle)

# v0.32.0's install: two go-release pods registered, the admin list holds
# the pool's runners too, "base base go go go-release image" (#466).
runners "${shared[@]}" "${pool[@]}" >"$T/all.json"
runners "${pool[@]}" >"$T/pool.json"
out=$("$CHECK" "base go image" "base go go-release" "$T/all.json" "$T/pool.json")
check "the shared runners and the pool, a label with two runners (#466)" "$?" 0
check "it prints the shared runners" "$(head -1 <<<"$out")" "shared runners: base go image (want base go image)"
check "it prints the pool" "$(tail -1 <<<"$out")" "pool runners: base go go-release (want base go go-release)"

"$CHECK" "go base image" "go-release go base" "$T/all.json" "$T/pool.json" >/dev/null
check "the wanted labels in any order" "$?" 0

runners 1:base:idle 3:image:idle "${pool[@]}" >"$T/all.json"
out=$("$CHECK" "base go image" "base go go-release" "$T/all.json" "$T/pool.json")
check "a shared runner missing fails, though the pool has its label" "$?" 1
check "it names what registered" "$(head -1 <<<"$out")" "shared runners: base image (want base go image)"

runners "${shared[@]}" 4:base:idle 5:go:idle 6:go-release:offline >"$T/all.json"
runners 4:base:idle 5:go:idle 6:go-release:offline >"$T/pool.json"
out=$("$CHECK" "base go image" "base go go-release" "$T/all.json" "$T/pool.json")
check "a pool label whose runners are offline fails" "$?" 1
check "it names the pool's" "$(tail -1 <<<"$out")" "pool runners: base go (want base go go-release)"

runners "${shared[@]}" 8:extra:idle >"$T/all.json"
echo '{"runners":[]}' >"$T/pool.json"
"$CHECK" "base go image" "" "$T/all.json" "$T/pool.json" >/dev/null
check "an unexpected shared runner fails" "$?" 1

# A release whose GitProvider keeps no pool, on a Gitea without the
# organization's runners list.
runners "${shared[@]}" >"$T/all.json"
echo 'Not Found' >"$T/pool.json"
out=$("$CHECK" "base go image" "" "$T/all.json" "$T/pool.json")
check "no pool, the organization's list unreadable" "$?" 0
check "it says none" "$(tail -1 <<<"$out")" "pool runners: none (want none)"

echo '' >"$T/all.json"
"$CHECK" "base go image" "" "$T/all.json" "$T/pool.json" >/dev/null
check "Gitea not answering fails" "$?" 1

exit $fail
