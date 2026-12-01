#!/usr/bin/env bash
# Tests for hack/check-names.sh, the rename's ratchet (#395, step 1 of
# docs/plans/rename-thopus.md): the repository passes against
# hack/names-allowlist.txt; in a throwaway repository a theos outside the
# list fails with its path and line, one inside passes; the match is the
# word in any case (theos, Theos, THEOS_X, theos-agent, theos.factory.io,
# camelCase, escaped or URL-encoded) and not a longer word (theosophy); a
# path that says theos counts; a line of the list that names no file with
# the name fails, so the list only shrinks; the ratchet's own files are left
# out; --paths prints what still says it; and make check runs it as its own
# step, selected by any file.
# Run: hack/check-names_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
ROOT=$(cd "$(dirname "$0")/.." && pwd)
CHECK=$ROOT/hack/check-names.sh
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1

out=$("$CHECK" "$ROOT" 2>&1)
check "the repository says theos only inside hack/names-allowlist.txt (#395)" "$?" 0
[ -z "$out" ] || echo "$out" | head -20
check "the list keeps the history (decision 3)" \
  "$(grep -cxE 'docs/plans/done/|docs/design-history.md|docs/screenshots/|docs/results|docs/plans/rename-thopus.md|docs/plans/open-and-hosted.md' "$ROOT/hack/names-allowlist.txt")" 6
check "make names runs it" "$(grep -c '^	@hack/check-names.sh$' "$ROOT/Makefile")" 1
check "make check has it as a step of its own (hack/check.sh)" "$(grep -c '^! asked names || scan names$' "$ROOT/hack/check.sh")" 1
check "any file selects it (hack/check-cache.sh)" "$(grep -c '^    names) printf .%s\\n. \. ;;$' "$ROOT/hack/check-cache.sh")" 1

# tree: an empty repository with the list LINES... and the ratchet's files.
tree() {
  rm -rf "$T/r" && mkdir -p "$T/r/hack" "$T/r/docs" && git -C "$T/r" init -q
  printf '%s\n' "# a comment" "" "$@" >"$T/r/hack/names-allowlist.txt"
  printf 'theos\n' >"$T/r/hack/check-names.sh"
  printf 'theos\n' >"$T/r/hack/check-names_test.sh"
}
run() {
  git -C "$T/r" add -A
  out=$("$CHECK" "$@" "$T/r" 2>&1)
  rc=$?
}
# says TEXT: whether the file a.txt, holding TEXT alone, fails the check.
says() {
  tree
  printf '%s\n' "$1" >"$T/r/a.txt"
  run
  echo "$rc"
}

tree
printf 'thopus\n' >"$T/r/a.txt"
run
check "no theos: passes" "$rc" 0
check "the ratchet's own files are left out" "$out" ""

tree docs/
printf 'The theos factory.\n' >"$T/r/docs/x.md"
printf 'thopus\n' >"$T/r/a.txt"
run
check "a theos inside the list passes" "$rc" 0

tree docs/
printf 'thopus\n\nThe theos factory.\nand theos again\n' >"$T/r/a.txt"
run
check "a theos outside the list fails (#395)" "$rc" 1
check "it names the file, the line and what more" "$(grep -c '^a.txt:3: The theos factory\.  (and 1 more)$' <<<"$out")" 1
check "it says what to do" "$(grep -c '^check-names: 1 files say theos outside hack/names-allowlist.txt; rename it thopus' <<<"$out")" 1

check "the word: theos" "$(says 'run theos')" 1
check "any case: Theos" "$(says 'Theos runs')" 1
check "any case: THEOS_X" "$(says 'export THEOS_X=1')" 1
check "a command: theos-agent" "$(says 'cmd/theos-agent')" 1
check "the API group: theos.factory.io" "$(says 'group: theos.factory.io')" 1
check "a metric: theos_tasks" "$(says 'theos_tasks_total')" 1
check "an alert: TheosTasksFailing" "$(says 'alert: TheosTasksFailing')" 1
check "camelCase: newTheosChat" "$(says 'c := newTheosChat()')" 1
check "an escape: \\ntheos" "$(says '"x\n\ntheos-Source: y"')" 1
check "URL-encoded: %23theos" "$(says 'https://matrix.to/#/%23theos-a%3Atheos.internal')" 1
check "a longer word: theosophy" "$(says 'theosophy')" 0
check "a longer word in capitals: THEOSOPHY" "$(says 'THEOSOPHY')" 0
check "a longer word: atheos" "$(says 'atheos')" 0
check "the new name: thopus" "$(says 'thopus THOPUS_X thopus-agent')" 0

tree
mkdir -p "$T/r/cmd/theos"
printf 'package main\n' >"$T/r/cmd/theos/main.go"
run
check "a path that says theos fails" "$rc" 1
check "it says the path" "$(grep -c '^cmd/theos/main.go: its path$' <<<"$out")" 1

tree docs/x.md docs/y.md
printf 'theos\n' >"$T/r/docs/x.md"
printf 'thopus\n' >"$T/r/docs/y.md"
run
check "a line that names no file with the name fails: the list only shrinks" "$rc" 1
check "it names the line" "$(grep -c '^hack/names-allowlist.txt: docs/y.md names no file that says theos; remove the line' <<<"$out")" 1

tree a/b a/bc
mkdir -p "$T/r/a" && printf 'theos\n' >"$T/r/a/bc"
run
check "a file under two lines uses both" "$rc" 0

tree docs/
printf 'theos\n' >"$T/r/docs/x.md"
printf 'theos\n' >"$T/r/a.txt"
mkdir -p "$T/r/theos-dir" && printf 'x\n' >"$T/r/theos-dir/f"
git -C "$T/r" add -A
check "--paths prints what says theos, the list aside" "$("$CHECK" --paths "$T/r" | paste -sd' ')" "a.txt docs/x.md theos-dir/f"
printf 'theos\n' >"$T/r/new.txt"
check "an untracked file counts" "$("$CHECK" --paths "$T/r" | grep -c '^new.txt$')" 1
printf 'theos\n' >"$T/r/ignored.txt" && printf 'ignored.txt\n' >"$T/r/.gitignore"
check "an ignored file does not" "$("$CHECK" --paths "$T/r" | grep -c '^ignored.txt$')" 0
printf 'theos\0\001\002' >"$T/r/blob.bin"
check "a binary file does not" "$("$CHECK" --paths "$T/r" | grep -c '^blob.bin$')" 0

tree
rm "$T/r/hack/names-allowlist.txt"
run
check "no list: fails" "$rc" 1

exit $fail
