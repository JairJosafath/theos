#!/usr/bin/env bash
# Tests for hack/check-sample-pins.sh (#289): the samples pin each template of
# the in-cluster Gitea at the tag the seed pushes, the one templates/versions.txt
# names. A sample pinned at a version versions.txt does not list fails, naming
# the file, the template, the pinned version and the seeded one; a pin marked
# "# pinned on purpose:" and a template outside the in-cluster Gitea pass.
# Run: hack/check-sample-pins_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
ROOT=$(cd "$(dirname "$0")/.." && pwd)
CHECK=$ROOT/hack/check-sample-pins.sh
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

"$CHECK"
check "every sample under config/samples pins the seeded tags (#289)" "$?" 0

printf 'ts-standard v1.12.0\nsmall v1.1.0\n' >"$T/versions.txt"
url=http://gitea.gitea.svc.cluster.local:3000/templates

# sample REF [MORE]: a sample pinning ts-standard at REF, then MORE.
sample() {
  cat >"$T/sample.yaml" <<YAML
kind: Standard
spec:
  template:
    url: $url/ts-standard
    ref: $1
---
kind: Compute
spec:
  template:
    url: "$url/small"
    ref: "v1.1.0"
$2
YAML
}

sample v1.12.0
"$CHECK" "$T/versions.txt" "$T/sample.yaml"
check "pins at the seeded tags pass" "$?" 0

sample v1.7.0
out=$("$CHECK" "$T/versions.txt" "$T/sample.yaml" 2>&1)
check "a pin at a version versions.txt does not list fails (#289)" "$?" 1
check "the message names the file, the template, the pin and the seeded tag" \
  "$(grep -c "sample.yaml:5: template ts-standard is pinned at v1.7.0, but the seed tags v1.12.0" <<<"$out")" 1

sample "v1.7.0  # pinned on purpose: the upgrade example bumps it"
"$CHECK" "$T/versions.txt" "$T/sample.yaml"
check "a pin marked on purpose passes" "$?" 0

sample v1.12.0 "---
kind: Framework
spec:
  template:
    url: $url/react-vite
    ref: v1.0.0"
out=$("$CHECK" "$T/versions.txt" "$T/sample.yaml" 2>&1)
check "a template versions.txt does not list fails" "$?" 1
check "and says the seed tags none" "$(grep -c 'versions.txt lists no react-vite' <<<"$out")" 1

sample v1.12.0 "---
kind: Framework
spec:
  template:
    url: https://github.com/someone/templates/react-vite
    ref: v0.1.0"
"$CHECK" "$T/versions.txt" "$T/sample.yaml"
check "a template outside the in-cluster Gitea passes" "$?" 0

exit $fail
