#!/usr/bin/env bash
set -euo pipefail

: "${TITLE:?TITLE is the pull request title}"
: "${HEAD_REF:?HEAD_REF is the pull request head branch}"
COMPONENT_PREFIXES="${COMPONENT_PREFIXES:-}"
out="${GITHUB_OUTPUT:-/dev/stdout}"

fail() {
  echo "::error::$*" >&2
  exit 1
}

semver='(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)'
if ! [[ "$TITLE" =~ ^Release\ ${semver}$ ]]; then
  fail "the title must be 'Release X.Y.Z' (SemVer, no v, no suffix), got: ${TITLE}"
fi
version="${BASH_REMATCH[1]}.${BASH_REMATCH[2]}.${BASH_REMATCH[3]}"

latest_of() {
  sed -E 's|^(.*/)?v||' | sort -t. -k1,1n -k2,2n -k3,3n | tail -n1
}

previous=$(git tag --list | grep -E "^v${semver}$" | latest_of || true)
if [ -z "$previous" ]; then
  previous=$(git tag --list | grep -E "^(.+/)?v${semver}$" | while read -r tag; do
    prefix="${tag%v*}"
    prefix="${prefix%/}"
    skip=false
    for p in $COMPONENT_PREFIXES; do
      [ "$prefix" = "$p" ] && skip=true
    done
    $skip || echo "$tag"
  done | latest_of || true)
fi
if [ -z "$previous" ] && [ -n "${VERSION_FLOOR:-}" ]; then
  previous=$(tr ' ' '\n' <<<"$VERSION_FLOOR" | grep -E "^${semver}$" | latest_of || true)
fi
previous="${previous:-0.0.0}"

IFS=. read -r pmaj pmin ppat <<<"$previous"
if [ "$version" = "$((pmaj + 1)).0.0" ]; then
  level="major"
elif [ "$version" = "${pmaj}.$((pmin + 1)).0" ]; then
  level="minor"
elif [ "$version" = "${pmaj}.${pmin}.$((ppat + 1))" ]; then
  level="patch"
else
  fail "${version} is not the next version after ${previous}: use $((pmaj + 1)).0.0, ${pmaj}.$((pmin + 1)).0 or ${pmaj}.${pmin}.$((ppat + 1))"
fi

snapshot=$(git tag --list | grep -E "^(.+/)?v${semver}-snapshot\.[0-9]+$" | sed -E 's/-snapshot\.[0-9]+$//' | latest_of || true)
if [ -n "$snapshot" ] && [ "$(printf '%s\n%s\n' "$version" "$snapshot" | sort -t. -k1,1n -k2,2n -k3,3n | head -n1)" != "$snapshot" ]; then
  fail "${version} sorts below the published snapshots of ${snapshot}: release ${snapshot} or later"
fi

case "$HEAD_REF" in
  develop) ;;
  hotfix/*) [ "$level" = patch ] || fail "a hotfix (${HEAD_REF}) releases only the next patch, ${pmaj}.${pmin}.$((ppat + 1))" ;;
  *) fail "a release comes from develop or hotfix/*, not ${HEAD_REF}" ;;
esac

if git rev-parse --verify --quiet "refs/tags/v${version}" >/dev/null; then
  fail "tag v${version} already exists"
fi

{
  echo "version=${version}"
  echo "previous=${previous}"
  echo "level=${level}"
} >>"$out"
echo "release ${version} (${level} after ${previous}) from ${HEAD_REF}"
