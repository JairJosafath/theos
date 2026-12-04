#!/usr/bin/env bash
# Checks a release's signatures (#51): every image Release pushes and the Helm
# chart are signed keyless with cosign by Release (release.yml) on the release's
# tag, and every image carries an SPDX SBOM attestation signed the same way.
# cosign checks each against the workflow's identity, so an image or a chart
# that another workflow, another tag or another repository pushed fails.
# Release runs it right after it signs; docs/getting-started.md shows its one
# cosign verify line, and dist/chart/README.md how a cluster refuses an image
# that doesn't pass.
#
#   hack/verify-signatures.sh vX.Y.Z
#
#   REPO      owner/name whose Release signed (default $GITHUB_REPOSITORY,
#             else JairJosafath/thopus): a fork's releases are its own
#   REGISTRY  where the images are (default ghcr.io/<REPO in lower case>)
#   IMAGES    the images to check (default: every one Release pushes, the
#             IMAGES of release.yml; hack/verify-signatures_test.sh keeps the two
#             in step)
set -euo pipefail

TAG=${1:-}
if ! [[ $TAG =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "usage: hack/verify-signatures.sh vX.Y.Z (got: ${TAG:-nothing})" >&2
  exit 2
fi
REPO=${REPO:-${GITHUB_REPOSITORY:-JairJosafath/thopus}}
REGISTRY=${REGISTRY:-ghcr.io/${REPO,,}}
IMAGES=${IMAGES:-operator ui seed base go agent-base agent-go gitea-runner-base gitea-runner-go gitea-runner-image env-browser env-android env-godot}
VERSION=${TAG#v}
# The certificate Fulcio gave Release on this tag names the workflow and the tag.
IDENTITY=https://github.com/$REPO/.github/workflows/release.yml@refs/tags/$TAG
ISSUER=https://token.actions.githubusercontent.com
id=(--certificate-identity "$IDENTITY" --certificate-oidc-issuer "$ISSUER")

fail=0
# shellcheck disable=SC2086 # IMAGES is a list of names
for name in $IMAGES; do
  ref=$REGISTRY/$name:$VERSION
  if ! cosign verify "${id[@]}" "$ref" >/dev/null; then
    echo "$ref: no signature by $IDENTITY" >&2
    fail=1
  fi
  if ! cosign verify-attestation --type spdxjson "${id[@]}" "$ref" >/dev/null; then
    echo "$ref: no SPDX SBOM attestation by $IDENTITY" >&2
    fail=1
  fi
done
chart=$REGISTRY/charts/thopus:$VERSION
if ! cosign verify "${id[@]}" "$chart" >/dev/null; then
  echo "$chart: no signature by $IDENTITY" >&2
  fail=1
fi
[ "$fail" = 1 ] || echo "$TAG: every image and the chart are signed by $IDENTITY, and every image has its SBOM"
exit $fail
