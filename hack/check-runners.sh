#!/usr/bin/env bash
# check-runners.sh SHARED POOL ALL_JSON POOL_JSON: whether a chart install's
# CI runners registered with Gitea, from two answers of Gitea's runners API
# (#466). Test Chart and Verify Release poll it until it passes.
#
#   SHARED     the labels of the shared runners Helm installs, which serve the
#              templates organization, such as "base go image"
#   POOL       the labels of the project's pool (its GitProvider's
#              spec.ci.giteaActions.runners), such as "base go go-release";
#              empty for a release whose GitProvider keeps no pool
#   ALL_JSON   GET /api/v1/admin/actions/runners: every runner of the instance
#   POOL_JSON  GET /api/v1/orgs/<project>/actions/runners: the pool's
#
# The admin list holds the pool's runners too, and a pool keeps a pod per
# label waiting and replaces one that ends, so a label can have several
# runners: the check compares each group's set of labels, of the runners
# that aren't offline. The shared runners are the admin list's that aren't
# the pool's. Each group must have every wanted label and no other; it
# prints both and exits 1 when either differs.
set -euo pipefail
want_shared=${1?usage: check-runners.sh SHARED POOL ALL_JSON POOL_JSON}
want_pool=${2?usage: check-runners.sh SHARED POOL ALL_JSON POOL_JSON}
all=${3:?usage: check-runners.sh SHARED POOL ALL_JSON POOL_JSON}
pool=${4:?usage: check-runners.sh SHARED POOL ALL_JSON POOL_JSON}

# set WORDS: the words, sorted, each once.
set_of() { tr ' ' '\n' <<<"$1" | sed '/^$/d' | sort -u | paste -sd' ' -; }

# An unreadable answer (Gitea starting, an older Gitea without the
# organization's list) is an empty list.
read_runners() { jq -c '[(.runners // [])[] | select(.status != "offline")]' "$1" 2>/dev/null || echo '[]'; }
all_runners=$(read_runners "$all")
pool_runners=$(read_runners "$pool")

got_pool=$(jq -r '[.[].labels[].name] | unique | join(" ")' <<<"$pool_runners")
got_shared=$(jq -r --argjson pool "$pool_runners" '($pool | map(.id)) as $ids |
  [.[] | select(.id as $id | $ids | index($id) | not) | .labels[].name] | unique | join(" ")' <<<"$all_runners")
want_shared=$(set_of "$want_shared")
want_pool=$(set_of "$want_pool")

echo "shared runners: ${got_shared:-none} (want ${want_shared:-none})"
echo "pool runners: ${got_pool:-none} (want ${want_pool:-none})"
[ "$got_shared" = "$want_shared" ] && [ "$got_pool" = "$want_pool" ]
