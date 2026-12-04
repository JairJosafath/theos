#!/usr/bin/env bash
# Checks that every image Release builds (each docker build in
# .github/workflows/release.yml) is labelled with the repository it comes
# from: its Dockerfile's last stage has
#
#   ARG IMAGE_SOURCE=https://github.com/<owner>/<repository>
#   LABEL org.opencontainers.image.source=$IMAGE_SOURCE
#
# GHCR connects a new package to the repository that label names, whoever
# pushes it first. An image without it, pushed by hand, is a package under
# the owner that no repository can write to until its admin grants the access
# (the v0.32.0 release was denied on two such packages). The label is in the
# Dockerfile, not on Release's command line, so every way of building it
# carries it; Release passes --build-arg IMAGE_SOURCE with its own repository
# and checks the label on each image it built.
#
#   hack/check-image-source.sh [ROOT]   the repository at ROOT (default this one)
#
# Prints each Dockerfile that lacks it and exits 1.
# hack/check-image-source_test.sh runs it in make check.
set -euo pipefail

ROOT=${1:-$(cd "$(dirname "$0")/.." && pwd)}
REL=$ROOT/.github/workflows/release.yml

# The Dockerfile of each docker build: -f FILE, else CONTEXT/Dockerfile.
mapfile -t files < <(grep -E '^[[:space:]]*docker build ' "$REL" | awk '
  {
    file = ""; ctx = ""
    for (i = 3; i <= NF; i++) {
      if ($i == "-f" || $i == "--file") { file = $(++i); continue }
      if ($i ~ /^-/) { if ($i !~ /=/) i++; continue }
      ctx = $i
    }
    if (file == "") file = (ctx == "." ? "Dockerfile" : ctx "/Dockerfile")
    print file
  }' | sort -u)

if [ ${#files[@]} -eq 0 ]; then
  echo "$REL: no docker build" >&2
  exit 1
fi

fail=0
for f in "${files[@]}"; do
  if [ ! -f "$ROOT/$f" ]; then
    echo "$f: release.yml builds it, but there is no such file" >&2
    fail=1
    continue
  fi
  # The last stage: from the last FROM to the end.
  stage=$(awk '/^FROM[[:space:]]/ { s = "" } { s = s $0 "\n" } END { printf "%s", s }' "$ROOT/$f")
  if ! grep -qE '^ARG IMAGE_SOURCE=https://github\.com/[^/[:space:]]+/[^/[:space:]]+$' <<<"$stage" ||
    ! grep -qE '^LABEL org\.opencontainers\.image\.source=(\$IMAGE_SOURCE|\$\{IMAGE_SOURCE\})$' <<<"$stage"; then
    echo "$f: its last stage doesn't label the image with its repository (ARG IMAGE_SOURCE=https://github.com/<owner>/<repository> and LABEL org.opencontainers.image.source=\$IMAGE_SOURCE), so a package pushed from it isn't connected to the repository" >&2
    fail=1
  fi
done
exit "$fail"
