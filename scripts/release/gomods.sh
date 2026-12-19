#!/usr/bin/env bash
# Tags every nested Go module of the repository (each <dir>/go.mod) at one version. The tags sit on a stamp commit:
# a child of HEAD whose only change sets each require of a sibling module to that version, so the published go.mod
# files resolve by tag while the branches keep their placeholders and replaces. No branch points at the stamp.
#   MODE=snapshot  on develop: <dir>/vBASE-snapshot.N, BASE the next patch after the last vX.Y.Z, 0.1.0 before any
#   MODE=final     on main: <dir>/vVERSION
# PUSH=1 pushes the new tags in one atomic push.
set -euo pipefail

: "${MODE:?MODE is snapshot or final}"
out="${GITHUB_OUTPUT:-/dev/stdout}"
semver='(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)'
bot_name="github-actions[bot]"
bot_email="41898282+github-actions[bot]@users.noreply.github.com"

fail() {
  echo "::error::$*" >&2
  exit 1
}

head=$(git rev-parse HEAD)
mods=$(git ls-files '*/go.mod' ':!:**/testdata/**' | sed 's|/go.mod$||' | sort)
if [ -z "$mods" ]; then
  echo "no nested go.mod: nothing to tag"
  echo "version=" >>"$out"
  exit 0
fi

list_requires() {
  go mod edit -json "$1" | jq -r '.Require[]?.Path'
}

paths=""
for m in $mods; do
  paths+="$(go mod edit -json "$m/go.mod" | jq -r .Module.Path)"$'\n'
done
repo=$(sed -nE 's|^(github\.com/[^/]+/[^/]+)/.*|\1|p' <<<"$paths" | sort -u)
[ "$(wc -l <<<"$repo")" -eq 1 ] || fail "the modules do not share one github.com/<org>/<repo>/ path: ${repo}"

case "$MODE" in
  final)
    : "${VERSION:?VERSION is the release, X.Y.Z}"
    [[ "$VERSION" =~ ^${semver}$ ]] || fail "a final version is X.Y.Z, got ${VERSION}"
    git merge-base --is-ancestor "$head" refs/remotes/origin/main || fail "a final version is tagged only from a commit of main"
    version=$VERSION
    ;;
  snapshot)
    git merge-base --is-ancestor "$head" refs/remotes/origin/develop || fail "a snapshot is tagged only from a commit of develop"
    previous=$(git tag --list | grep -E "^v${semver}$" | sed 's/^v//' | sort -t. -k1,1n -k2,2n -k3,3n | tail -n1 || true)
    if [ -z "$previous" ]; then
      base=0.1.0
    else
      IFS=. read -r major minor patch <<<"$previous"
      base="${major}.${minor}.$((patch + 1))"
    fi
    snapshots=$(git tag --list '*-snapshot.*' | while read -r t; do grep -qxF "${t%/v*}" <<<"$mods" && echo "$t"; done || true)
    parents=$(for t in $snapshots; do git rev-parse "refs/tags/${t}^{commit}^"; done | sort -u)
    reuse=$(grep -xF "$head" <<<"$parents" || true)
    if [ -z "$reuse" ]; then
      for parent in $parents; do
        if git merge-base --is-ancestor "$head" "$parent"; then
          echo "a later commit, ${parent:0:12}, already has a snapshot: nothing to tag for ${head:0:12}"
          echo "version=" >>"$out"
          exit 0
        fi
      done
    fi
    if [ -n "$reuse" ]; then
      for t in $snapshots; do
        if [ "$(git rev-parse "refs/tags/${t}^{commit}^")" = "$head" ]; then
          version=${t##*/v}
          break
        fi
      done
    else
      last=$(grep -F "/v${base}-snapshot." <<<"$snapshots" | sed -E 's/.*\.//' | sort -n | tail -n1 || true)
      version="${base}-snapshot.$((${last:-0} + 1))"
    fi
    ;;
  *) fail "MODE is snapshot or final, got ${MODE}" ;;
esac

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export GIT_INDEX_FILE="$tmp/index"
git read-tree "$head"
for m in $mods; do
  git show "${head}:${m}/go.mod" >"$tmp/go.mod"
  for p in $(list_requires "$tmp/go.mod" | grep -F "${repo}/" || true); do
    grep -qxF "$p" <<<"$paths" || fail "${m}/go.mod requires ${p}, which this repository does not tag"
    go mod edit -require="${p}@v${version}" "$tmp/go.mod"
  done
  git update-index --cacheinfo "100644,$(git hash-object -w "$tmp/go.mod"),${m}/go.mod"
done
tree=$(git write-tree)
unset GIT_INDEX_FILE
date=$(git show -s --format=%cI "$head")
stamp=$(GIT_AUTHOR_NAME=$bot_name GIT_AUTHOR_EMAIL=$bot_email GIT_COMMITTER_NAME=$bot_name GIT_COMMITTER_EMAIL=$bot_email \
  GIT_AUTHOR_DATE=$date GIT_COMMITTER_DATE=$date git commit-tree "$tree" -p "$head" -m "Go modules at v${version}")

new=()
for m in $mods; do
  tag="${m}/v${version}"
  if existing=$(git rev-parse --verify --quiet "refs/tags/${tag}^{commit}"); then
    [ "$existing" = "$stamp" ] || fail "tag ${tag} already exists at ${existing:0:12}"
    continue
  fi
  git tag -a "$tag" -m "${m} v${version}" "$stamp"
  new+=("$tag")
done
if [ "${#new[@]}" -gt 0 ] && [ -n "${PUSH:-}" ]; then
  git push --atomic origin "${new[@]/#/refs/tags/}"
fi

{
  echo "version=v${version}"
  echo "stamp=${stamp}"
  echo "modules=$(tr '\n' ' ' <<<"$paths" | sed 's/ *$//')"
} >>"$out"
echo "stamp ${stamp:0:12} on ${head:0:12}: ${#new[@]} new tags at v${version}"
