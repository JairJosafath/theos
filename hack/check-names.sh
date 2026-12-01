#!/usr/bin/env bash
# The rename's ratchet (#395, step 1 of docs/plans/rename-thopus.md): fails on
# the old name, theos, anywhere outside the allow-list hack/names-allowlist.txt,
# in a file's text or in its path. The list holds path prefixes: the history
# that keeps the old name for good (decision 3 of the plan) and, until the
# rename's steps clear them, the files that still have it. A step that clears
# a file removes its line, and the check fails on a line that no longer
# names a file with the name, so the list only shrinks and each step's pull
# request shows what it cleared. The ratchet's own three files (this script,
# its test and the list) say the old name by necessity and are left out.
#
# A match is the word, in any case, as a reader or a program meets it: theos,
# Theos, THEOS_X, theos-agent, theos.factory.io, theos_tasks, newTheosChat,
# TheosURL, an escaped \ntheos or a URL-encoded %23theos; not a longer word
# that holds it, such as theosophy or atheos. So: the five letters, in any
# case, with no lower-case letter after them (nor an upper-case one after
# THEOS); and before them no letter, unless they start with a capital T after
# a lower-case letter or digit (camelCase), or follow a backslash escape (\n)
# or a %XX of URL encoding.
#
#   hack/check-names.sh [ROOT]           check the files of ROOT (default: the repository)
#   hack/check-names.sh --paths [ROOT]   print every path, one per line, that has the
#                                        name, the allow-list aside: what the list starts
#                                        from, and what a step looks at to see what is left
#
# The files are git's: tracked, and untracked ones that aren't ignored. Binary
# files are left out. hack/check-names_test.sh runs it on the repository in
# make check, and make check runs it by itself when any file changed (make names).
set -euo pipefail
export LC_ALL=C

paths_only=
if [ "${1:-}" = --paths ]; then
  paths_only=1
  shift
fi
ROOT=${1:-$(cd "$(dirname "$0")/.." && pwd)}
cd "$ROOT"
LIST=hack/names-allowlist.txt
OWN=(hack/check-names.sh hack/check-names_test.sh "$LIST")

# The matcher: reads "PATH<TAB>LINE<TAB>TEXT" records, one per line, and prints
# those whose TEXT holds the name as above.
# shellcheck disable=SC2016 # awk's program, not the shell's
MATCH='
function hit(s,    l, i, w, c, p) {
  l = tolower(s)
  while ((i = index(l, "theos")) > 0) {
    w = substr(s, i, 5); c = substr(s, i + 5, 1); p = substr(s, i - 1, 1)
    if (c !~ /[a-z]/ && !(w == "THEOS" && c ~ /[A-Z]/) &&
      (i == 1 || p !~ /[A-Za-z]/ ||
        (substr(w, 1, 1) == "T" && p ~ /[a-z0-9]/) ||
        (i > 2 && substr(s, i - 2, 1) == "\\") ||
        (i > 3 && substr(s, i - 3, 1) == "%" && substr(s, i - 2, 2) ~ /^[0-9A-Fa-f][0-9A-Fa-f]$/)))
      return 1
    s = substr(s, i + 5); l = substr(l, i + 5)
  }
  return 0
}
{ text = $0; sub(/^[^\t]*\t[^\t]*\t/, "", text) }
hit(text) { print }
'

# hits: every match, "PATH<TAB>LINE<TAB>TEXT", LINE 0 for a match in the path.
hits() {
  {
    git ls-files -co --exclude-standard | awk '{ print $0 "\t0\t" $0 }'
    # git grep -z: PATH NUL LINE NUL TEXT. Exit 1 is no match at all.
    git grep -z -I -i -n --untracked -e theos -- . | tr '\t' ' ' | tr '\0' '\t' || [ $? = 1 ]
  } | awk -F'\t' "$MATCH" | awk -F'\t' -v own="$(printf '%s\n' "${OWN[@]}")" '
    BEGIN { n = split(own, o, "\n"); for (i = 1; i <= n; i++) skip[o[i]] = 1 }
    !($1 in skip)'
}

if [ -n "$paths_only" ]; then
  hits | cut -f1 | sort -u
  exit 0
fi

if [ ! -f "$LIST" ]; then
  echo "check-names: no $LIST" >&2
  exit 1
fi
# The prefixes: each line of the list, without comments and blanks.
mapfile -t prefixes < <(sed -e 's/[[:space:]]*#.*//' -e 's/[[:space:]]*$//' -e '/^$/d' "$LIST")

found=$(mktemp)
trap 'rm -f "$found"' EXIT
if ! hits >"$found"; then
  echo "check-names: could not search $ROOT" >&2
  exit 1
fi

# The files outside the list, each with its first match and how many more.
# A prefix that holds no file with the name is stale.
awk -F'\t' -v plist="$(printf '%s\n' "${prefixes[@]}")" -v listf="$LIST" '
  BEGIN { np = split(plist, pre, "\n"); if (plist == "") np = 0 }
  {
    listed = 0
    for (i = 1; i <= np; i++) if (index($1, pre[i]) == 1) { used[i] = 1; listed = 1 }
    if (listed) next
    if (!($1 in first)) {
      order[++nf] = $1
      t = $3; if (length(t) > 120) t = substr(t, 1, 117) "..."
      first[$1] = ($2 == 0 ? $1 ": its path" : $1 ":" $2 ": " t)
    } else more[$1]++
  }
  END {
    for (k = 1; k <= nf; k++) {
      f = order[k]
      print first[f] (more[f] ? "  (and " more[f] " more)" : "")
    }
    if (nf) printf "check-names: %d files say theos outside %s; rename it thopus (docs/plans/rename-thopus.md), or for history add the path to the list\n", nf, listf
    for (i = 1; i <= np; i++) if (!used[i]) {
      printf "%s: %s names no file that says theos; remove the line, the list only shrinks\n", listf, pre[i]
      stale++
    }
    exit (nf || stale) ? 1 : 0
  }' "$found"
