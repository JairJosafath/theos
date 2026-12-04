#!/usr/bin/env bash
# Pushes a release's images and its chart to GHCR, every one of them even
# when the registry denies some, and fails at the end, naming each package it
# denied and how to fix it. Release (release.yml) runs it once the images are
# built and the chart is packaged.
#
# GHCR lets a workflow's GITHUB_TOKEN create a package, but not write to one
# that already exists and hasn't given this repository Actions access: the
# layers go up, then the manifest is denied ("error from registry: denied").
# No workflow can grant itself that access; the package's admin does it once,
# in the package's settings. A release stopped at the first denial showed one
# package per 20-minute build (v0.32.0); this shows them all in one run.
#
#   hack/push-release.sh
#
# From the environment:
#   REGISTRY    ghcr.io/<owner>/<repository>, lower case
#   VERSION     the tag the images carry and the chart's version
#   IMAGES      the image names, pushed as $REGISTRY/<name>:$VERSION
#   CHART       the packaged chart (default thopus-$VERSION.tgz), pushed to
#               oci://$REGISTRY/charts; CHART=none pushes no chart
#   OWNER       the packages' owner as GitHub spells it (default the
#               registry's), and OWNER_TYPE, User or Organization (default
#               User): where the settings page is
#   REPOSITORY  owner/name of the repository to grant (default $GITHUB_REPOSITORY)
#
# It writes pushed.txt, "name digest" per line for each image and the chart
# that pushed, what the signatures and provenance are bound to, and, under
# GitHub Actions, the output pushed=[{"name": ..., "digest": ...}] from it.
# One ::error:: line per package that failed. Exit 1 when any did.
set -uo pipefail

: "${REGISTRY:?REGISTRY is ghcr.io/<owner>/<repository>}" "${VERSION:?VERSION is the release version}"
IMAGES=${IMAGES:-}
CHART=${CHART:-thopus-$VERSION.tgz}
REPOSITORY=${REPOSITORY:-${GITHUB_REPOSITORY:-}}
path=${REGISTRY#ghcr.io/}
OWNER=${OWNER:-${path%%/*}}
case ${OWNER_TYPE:-User} in
  Organization) owners=orgs ;;
  *) owners=users ;;
esac

log=$(mktemp)
trap 'rm -f "$log"' EXIT
: >pushed.txt
denied=()
failed=()

# fix NAME: the ::error:: line for the package of NAME, which the registry
# denied. Its name on GHCR is its path below the owner, / encoded.
fix() {
  local pkg=${path#*/}/$1
  local url="https://github.com/$owners/$OWNER/packages/container/${pkg//\//%2F}/settings"
  echo "::error title=GHCR denied $REGISTRY/$1::The registry denied the push of $REGISTRY/$1: the package exists and hasn't given ${REPOSITORY:-this repository} write access. Open $url, Manage Actions access, add the repository ${REPOSITORY:-this repository} with the Write role, then re-run the failed jobs."
}

# was_denied LOG: whether the push whose output is LOG was denied by the
# registry, rather than failing some other way.
was_denied() {
  grep -qiE '(^|[^a-z])denied|status code 403' "$1"
}

for name in $IMAGES; do
  docker push "$REGISTRY/$name:$VERSION" 2>&1 | tee "$log"
  if [ "${PIPESTATUS[0]}" -ne 0 ]; then
    if was_denied "$log"; then denied+=("$name"); else failed+=("$name"); fi
    continue
  fi
  # The digest of this repository's push, not of another name the same
  # image was pushed under.
  digest=$(docker image inspect --format '{{range .RepoDigests}}{{println .}}{{end}}' "$REGISTRY/$name:$VERSION" |
    sed -n "s|^$REGISTRY/$name@||p" | head -n1)
  if [ -z "$digest" ]; then
    echo "::error::no digest for $REGISTRY/$name after its push"
    failed+=("$name")
    continue
  fi
  echo "$name $digest" >>pushed.txt
done

if [ "$CHART" != none ]; then
  helm push "$CHART" "oci://$REGISTRY/charts" 2>&1 | tee "$log"
  if [ "${PIPESTATUS[0]}" -ne 0 ]; then
    if was_denied "$log"; then denied+=(charts/thopus); else failed+=(charts/thopus); fi
  else
    digest=$(sed -n 's/^Digest: //p' "$log")
    if [ -z "$digest" ]; then
      echo "::error::helm push printed no digest"
      failed+=(charts/thopus)
    else
      echo "charts/thopus $digest" >>pushed.txt
    fi
  fi
fi

cat pushed.txt
if [ -n "${GITHUB_OUTPUT:-}" ]; then
  echo "pushed=[$(awk '{ printf "%s{\"name\":\"%s\",\"digest\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2 }' pushed.txt)]" >>"$GITHUB_OUTPUT"
fi

for name in "${denied[@]}"; do fix "$name"; done
for name in "${failed[@]}"; do
  echo "::error::$REGISTRY/$name didn't push, and the registry didn't deny it: see its output above"
done
if [ ${#denied[@]} -gt 0 ]; then
  echo "The registry denied ${#denied[@]} package(s): ${denied[*]}. Each is a package that existed before this repository pushed to it; its settings page grants the access once (docs/dev/testenv.md, section The GHCR packages)."
fi
[ ${#denied[@]} -eq 0 ] && [ ${#failed[@]} -eq 0 ]
