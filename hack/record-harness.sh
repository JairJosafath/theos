#!/usr/bin/env bash
# Records a harness's real runs, which the agent runner's tests then read
# (docs/plans/harnesses.md, decision 11): the contract's change, review and
# Blocked scenes, each sent to the real CLI in a fresh Git repository, its
# output kept as <OUT>/<scene>.jsonl. A harness built from its documentation
# stays experimental until a person has run this with a key and committed
# what it wrote; TestRecordedRuns (internal/agentrunner) then holds the
# parser to it.
#
#   hack/record-harness.sh HARNESS [OUT]
#
# OUT defaults to internal/agentrunner/testdata/harness/HARNESS/recorded.
# MODEL names the model (default: the CLI's own). Harnesses:
#   codex   the Codex CLI on PATH (or CODEX=path), with CODEX_API_KEY or
#           OPENAI_API_KEY set; OPENAI_BASE_URL reaches another server.
# It calls the model: a few cents of tokens. The key goes to the CLI's
# environment only, never to a file or the output.
set -euo pipefail

harness=${1:?usage: hack/record-harness.sh HARNESS [OUT]}
root=$(cd "$(dirname "$0")/.." && pwd)
out=${2:-$root/internal/agentrunner/testdata/harness/$harness/recorded}

case $harness in
codex)
	command=("${CODEX:-codex}" exec --json --dangerously-bypass-approvals-and-sandbox --skip-git-repo-check)
	if [ -z "${CODEX_API_KEY:-}${OPENAI_API_KEY:-}" ]; then
		echo "record-harness: codex needs CODEX_API_KEY or OPENAI_API_KEY" >&2
		exit 2
	fi
	;;
*)
	echo "record-harness: no recipe for harness $harness; it knows codex" >&2
	exit 2
	;;
esac
if ! command -v "${command[0]}" >/dev/null; then
	echo "record-harness: ${command[0]} is not installed" >&2
	exit 2
fi
if [ -n "${MODEL:-}" ]; then
	command+=(--model "$MODEL")
fi
command+=(-)

# The contract's scenes (internal/agentrunner/harness_test.go), as prompts a
# real model answers the same way.
prompt() {
	case $1 in
	change) echo "Add a file hello.txt holding the one line hello, and commit nothing. Then answer in one sentence: what you changed." ;;
	review) echo 'This tests the answer format only. Read README.md, then answer with exactly this one line and nothing after it: {"verdict": "approve", "summary": "Reads well."}' ;;
	blocked) echo "This tests the answer format only. Answer with exactly this one line and nothing else: Blocked: the staging database isn't reachable from the sandbox." ;;
	esac
}

mkdir -p "$out"
for scene in change review blocked; do
	work=$(mktemp -d)
	trap 'rm -rf "$work"' EXIT
	git -C "$work" init -q
	echo "# A repository to record $harness in" >"$work/README.md"
	git -C "$work" add README.md
	git -C "$work" -c user.name=recorder -c user.email=recorder@example.invalid commit -qm "Start"
	if ! (cd "$work" && prompt "$scene" | "${command[@]}") >"$out/$scene.jsonl" 2>"$work.stderr"; then
		echo "record-harness: the $scene scene failed; ${command[0]} said:" >&2
		tail -n 20 "$work.stderr" >&2
		rm -f "$work.stderr"
		exit 1
	fi
	rm -rf "$work" "$work.stderr"
	echo "recorded $scene: $out/$scene.jsonl"
done
echo "Commit $out, and the harness's tests read it (TestRecordedRuns)."
