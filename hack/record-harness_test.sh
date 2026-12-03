#!/usr/bin/env bash
# Tests for hack/record-harness.sh: an unknown harness and a missing key or
# CLI refused; with a faked codex, the three scenes recorded from its output,
# each run in a Git repository of its own with the prompt on its stdin, and
# the key in no file or output. codex is faked.
# Run: hack/record-harness_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

# The fake codex: its argv and stdin kept, the repository's state checked,
# one event line printed with the prompt's first word.
cat >"$T/codex" <<'CODEX'
#!/usr/bin/env bash
echo "$*" >>"$FAKE/args"
prompt=$(cat)
git rev-parse --is-inside-work-tree >>"$FAKE/repos" 2>&1
printf '{"type":"item.completed","item":{"type":"agent_message","text":"%s"}}\n' "${prompt%% *}"
CODEX
chmod +x "$T/codex"
export FAKE=$T
key=$(head -c 18 /dev/urandom | base64 | tr -d '/+=')

hack=$ROOT/hack/record-harness.sh
"$hack" copilot "$T/out" >"$T/log" 2>&1
check "an unknown harness: refused" "$?" 2
check "and named" "$(grep -c 'no recipe for harness copilot' "$T/log")" 1

env -u CODEX_API_KEY -u OPENAI_API_KEY CODEX="$T/codex" "$hack" codex "$T/out" >"$T/log" 2>&1
check "no key: refused" "$?" 2
check "and says which" "$(grep -c 'CODEX_API_KEY or OPENAI_API_KEY' "$T/log")" 1

CODEX_API_KEY=$key CODEX="$T/missing" "$hack" codex "$T/out" >"$T/log" 2>&1
check "no CLI: refused" "$?" 2

CODEX_API_KEY=$key MODEL=gpt-test CODEX="$T/codex" "$hack" codex "$T/out" >"$T/log" 2>&1
check "with a key and the CLI: records" "$?" 0
for scene in change review blocked; do
	check "the $scene scene is the CLI's output" "$(grep -c '"type":"item.completed"' "$T/out/$scene.jsonl")" 1
done
check "change's prompt asks for a change" "$(grep -c '"text":"Add"' "$T/out/change.jsonl")" 1
check "each scene ran in a Git repository" "$(grep -c true "$T/repos")" 3
check "the CLI ran headless, with the model, the prompt on stdin" \
	"$(grep -c -- 'exec --json --dangerously-bypass-approvals-and-sandbox --skip-git-repo-check --model gpt-test -$' "$T/args")" 3
check "the key is in no file or output" "$(cat "$T/out"/* "$T/log" "$T/args" | grep -c "$key")" 0

exit $fail
