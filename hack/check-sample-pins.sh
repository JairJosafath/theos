#!/usr/bin/env bash
# Checks that every template a sample pins in the chart's in-cluster Gitea
# (a template.url under GITEA_URL/templates/) is pinned at the tag the seed
# pushes: the version templates/versions.txt names for it (#289). The seed only
# tags what versions.txt says and never moves a tag, so any other ref is one a
# freshly seeded Gitea does not have. A sample that pins another version on
# purpose, such as an upgrade example, says so on the ref's line:
#
#   ref: v1.0.0  # pinned on purpose: <why>
#
# make validate-yaml runs it.
#
#   hack/check-sample-pins.sh [VERSIONS [FILE...]]
#
# VERSIONS defaults to templates/versions.txt and the FILEs to every YAML file
# under config/samples. Exit 1, naming the file, the template, the pinned
# version and the seeded one, when a pin is off.
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
GITEA_URL=${GITEA_URL:-http://gitea.gitea.svc.cluster.local:3000}
VERSIONS=${1:-$ROOT/templates/versions.txt}
shift || true
if [ $# -eq 0 ]; then
  mapfile -t files < <(find "$ROOT/config/samples" -name '*.yaml' -type f | sort)
else
  files=("$@")
fi

awk -v prefix="$GITEA_URL/templates/" -v root="$ROOT/" '
  FNR == NR { if (NF >= 2) seeded[$1] = $2; next }
  FNR == 1 { name = "" }
  {
    line = $0
    if (match(line, /url: *"?[^ "#]+/)) {
      url = substr(line, RSTART, RLENGTH)
      sub(/url: *"?/, "", url)
      name = (index(url, prefix) == 1) ? substr(url, length(prefix) + 1) : ""
      next
    }
    if (name != "" && line ~ /^ *ref: */) {
      ref = line
      sub(/^ *ref: *"?/, "", ref)
      sub(/["# ].*/, "", ref)
      file = FILENAME
      if (index(file, root) == 1) file = substr(file, length(root) + 1)
      if (line ~ /# pinned on purpose:/) {
        name = ""
        next
      }
      if (!(name in seeded)) {
        printf "%s:%d: template %s is pinned at %s, but versions.txt lists no %s, so the seed tags none\n", file, FNR, name, ref, name
        bad = 1
      } else if (ref != seeded[name]) {
        printf "%s:%d: template %s is pinned at %s, but the seed tags %s (templates/versions.txt); pin %s, or say why on the line: # pinned on purpose: <why>\n", file, FNR, name, ref, seeded[name], seeded[name]
        bad = 1
      }
      name = ""
    }
  }
  END { exit bad }
' "$VERSIONS" "${files[@]}" >&2
