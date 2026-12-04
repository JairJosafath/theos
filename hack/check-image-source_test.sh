#!/usr/bin/env bash
# Tests for hack/check-image-source.sh: every Dockerfile Release builds labels
# its image org.opencontainers.image.source in its last stage, so GHCR
# connects a package pushed from it to the repository, and Release isn't
# denied a package someone else pushed first. A Dockerfile without the label, with it
# only in an earlier stage, or one release.yml names that doesn't exist fails,
# naming the file.
# Run: hack/check-image-source_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
ROOT=$(cd "$(dirname "$0")/.." && pwd)
CHECK=$ROOT/hack/check-image-source.sh
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

"$CHECK"
check "every image release.yml builds is labelled with its repository" "$?" 0

LABEL='ARG IMAGE_SOURCE=https://github.com/acme/app
LABEL org.opencontainers.image.source=$IMAGE_SOURCE'
mkdir -p "$T/.github/workflows" "$T/ui" "$T/tools"
cat >"$T/.github/workflows/release.yml" <<'YAML'
jobs:
  release:
    steps:
      - run: |
          docker build -t "$REGISTRY/operator:$VERSION" "${src[@]}" --build-arg VERSION="$VERSION" .
          docker build -t "$REGISTRY/ui:$VERSION" "${src[@]}" -f ui/Dockerfile .
          docker build -t "$REGISTRY/tools:$VERSION" "${src[@]}" tools
YAML
printf 'FROM golang AS build\nRUN true\nFROM scratch\n%s\n' "$LABEL" >"$T/Dockerfile"
printf 'FROM node\n%s\n' "$LABEL" >"$T/ui/Dockerfile"
printf 'ARG BASE=x\nFROM ${BASE}\nRUN true\n%s\n' "$LABEL" >"$T/tools/Dockerfile"
"$CHECK" "$T"
check "labelled last stages pass" "$?" 0

printf 'FROM node\nRUN true\n' >"$T/ui/Dockerfile"
out=$("$CHECK" "$T" 2>&1)
check "a Dockerfile without the label fails" "$?" 1
check "and is named" "$(grep -c '^ui/Dockerfile: its last stage' <<<"$out")" 1

printf 'FROM golang AS build\n%s\nFROM scratch\n' "$LABEL" >"$T/ui/Dockerfile"
"$CHECK" "$T" >/dev/null 2>&1
check "the label in an earlier stage only fails" "$?" 1

printf 'FROM node\nLABEL org.opencontainers.image.source=$IMAGE_SOURCE\n' >"$T/ui/Dockerfile"
"$CHECK" "$T" >/dev/null 2>&1
check "the label without its ARG fails" "$?" 1

printf 'FROM node\n%s\n' "$LABEL" >"$T/ui/Dockerfile"
rm "$T/tools/Dockerfile"
out=$("$CHECK" "$T" 2>&1)
check "a Dockerfile release.yml builds that doesn't exist fails" "$?" 1
check "and is named" "$(grep -c '^tools/Dockerfile: release.yml builds it' <<<"$out")" 1

exit "$fail"
