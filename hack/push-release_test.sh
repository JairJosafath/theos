#!/usr/bin/env bash
# Tests for hack/push-release.sh, on a fake docker and helm: Release retries a
# push GHCR denies (v0.32.0's gitea-runner-base was denied in the second its
# own push created the package), pushes every image and the chart even when
# GHCR keeps denying some, and fails at the end
# with one ::error:: per denied package naming its settings page, where the
# owner gives this repository write access (v0.32.0 was denied one package
# per 20-minute build). pushed.txt and the pushed output hold exactly what
# pushed, with its digest.
# Run: hack/push-release_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
ROOT=$(cd "$(dirname "$0")/.." && pwd)
PUSH=$ROOT/hack/push-release.sh
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

mkdir -p "$T/bin" "$T/work"
# FAKE_DENY and FAKE_FAIL: the names (an image's, or charts/thopus) the
# registry denies, or that fail some other way; FAKE_DENY_ONCE: those it
# denies on the first try only. $FAKE_PUSHED.tries counts the tries.
cat >"$T/bin/docker" <<'SH'
#!/usr/bin/env bash
ref=${!#}
name=${ref##*/}; name=${name%%:*}
case "$1 $2" in
  "push "*)
    echo "The push refers to repository [${ref%:*}]"
    echo "8e93cd662c78: Pushed"
    echo "$name" >>"$FAKE_PUSHED.tries"
    case " $FAKE_DENY_ONCE " in *" $name "*)
      [ "$(grep -cx "$name" "$FAKE_PUSHED.tries")" -gt 1 ] || { echo "error from registry: denied"; exit 1; } ;;
    esac
    case " $FAKE_DENY " in *" $name "*) echo "error from registry: denied"; echo denied; exit 1 ;; esac
    case " $FAKE_FAIL " in *" $name "*) echo "connection reset by peer"; exit 1 ;; esac
    echo "$name" >>"$FAKE_PUSHED"
    echo "0.0.1: digest: sha256:$name size: 1" ;;
  "image inspect")
    # A digest only for an image whose push went through, and another name's
    # digest first, which isn't this repository's.
    echo "docker.io/other/$name@sha256:other"
    grep -qx "$name" "$FAKE_PUSHED" 2>/dev/null && echo "${ref%:*}@sha256:$name" ;;
  *) exit 2 ;;
esac
SH
cat >"$T/bin/helm" <<'SH'
#!/usr/bin/env bash
[ "$1" = push ] || exit 2
case " $FAKE_DENY " in *" charts/thopus "*)
  echo 'Error: failed to perform "Push" on destination: PUT https://ghcr.io/v2/acme/app/charts/thopus/manifests/0.0.1: response status code 403: denied: permission_denied: write_package'
  exit 1 ;;
esac
echo "Pushed: ${2#oci://}/thopus:0.0.1"
echo "Digest: sha256:chart"
SH
chmod +x "$T/bin/docker" "$T/bin/helm"

# run: hack/push-release.sh in $T/work with the fakes, its output in $T/out.
run() {
  rm -f "$T/work/pushed.txt" "$T/pushed" "$T/pushed.tries" "$T/output"
  (cd "$T/work" && PATH="$T/bin:$PATH" FAKE_PUSHED="$T/pushed" GITHUB_OUTPUT="$T/output" PUSH_WAIT=0 \
    REGISTRY=ghcr.io/acme/app VERSION=0.0.1 IMAGES="operator ui gitea-runner-base" OWNER=Acme \
    REPOSITORY=Acme/App CHART=thopus-0.0.1.tgz "$PUSH") >"$T/out" 2>&1
}

FAKE_DENY= FAKE_FAIL= run
check "everything pushed passes" "$?" 0
check "pushed.txt has each image and the chart with this repository's digest" "$(cat "$T/work/pushed.txt")" \
  "operator sha256:operator
ui sha256:ui
gitea-runner-base sha256:gitea-runner-base
charts/thopus sha256:chart"
check "the pushed output is the same as JSON" "$(cat "$T/output")" \
  'pushed=[{"name":"operator","digest":"sha256:operator"},{"name":"ui","digest":"sha256:ui"},{"name":"gitea-runner-base","digest":"sha256:gitea-runner-base"},{"name":"charts/thopus","digest":"sha256:chart"}]'
check "and no error" "$(grep -c '::error' "$T/out")" 0

# v0.32.0: the denial on a new package's first push passes on a retry.
FAKE_DENY= FAKE_FAIL= FAKE_DENY_ONCE=gitea-runner-base run
check "a push denied once passes on its retry" "$?" 0
check "it is in pushed.txt" "$(grep -c '^gitea-runner-base sha256:gitea-runner-base$' "$T/work/pushed.txt")" 1
check "and the retry is a warning, not an error" "$(grep -c '^::warning::the push of ghcr.io/acme/app/gitea-runner-base failed (try 1 of 4)' "$T/out")" 1
check "with no error" "$(grep -c '::error' "$T/out")" 0

export FAKE_DENY="operator gitea-runner-base charts/thopus"
run
check "a denied push fails the step" "$?" 1
check "each denied image was tried 4 times, the rest once" "$(sort "$T/pushed.tries" | uniq -c | awk '{ printf "%s:%s ", $2, $1 }')" "gitea-runner-base:4 operator:4 ui:1 "
check "after every push was tried: the one that wasn't denied is in pushed.txt alone" "$(cat "$T/work/pushed.txt")" "ui sha256:ui"
check "and in the output" "$(cat "$T/output")" 'pushed=[{"name":"ui","digest":"sha256:ui"}]'
check "one ::error:: per denied package" "$(grep -c '^::error' "$T/out")" 3
check "naming the package and its settings page, the name URL-encoded" \
  "$(grep -c '^::error title=GHCR denied ghcr.io/acme/app/gitea-runner-base::.*https://github.com/users/Acme/packages/container/app%2Fgitea-runner-base/settings, Manage Actions access, add the repository Acme/App with the Write role' "$T/out")" 1
check "the chart's is charts/thopus under the repository" \
  "$(grep -c 'https://github.com/users/Acme/packages/container/app%2Fcharts%2Fthopus/settings' "$T/out")" 1
check "a summary names them all" "$(grep -c 'denied 3 package(s): operator gitea-runner-base charts/thopus' "$T/out")" 1

FAKE_DENY=operator OWNER_TYPE=Organization run
check "an organization's settings page is under orgs/" \
  "$(grep -c 'https://github.com/orgs/Acme/packages/container/app%2Foperator/settings' "$T/out")" 1

FAKE_DENY= FAKE_FAIL=ui run
check "a push that fails otherwise fails the step too" "$?" 1
check "the rest still pushed" "$(cut -d' ' -f1 "$T/work/pushed.txt" | tr '\n' ' ')" "operator gitea-runner-base charts/thopus "
check "and it isn't called a denial" "$(grep -c '^::error::ghcr.io/acme/app/ui didn.t push, and the registry didn.t deny it' "$T/out")" 1
check "with no settings page" "$(grep -c 'Manage Actions access' "$T/out")" 0

exit "$fail"
