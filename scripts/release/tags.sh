#!/usr/bin/env bash
set -euo pipefail

: "${VERSION:?}"
TAG_PREFIXES="${TAG_PREFIXES:-}"
COMPONENT_TAGS="${COMPONENT_TAGS:-}"
out="${GITHUB_OUTPUT:-/dev/stdout}"
head=$(git rev-parse HEAD)
if ! git merge-base --is-ancestor "$head" refs/remotes/origin/main 2>/dev/null; then
  echo "::error::release tags are created only on a commit of main, and ${head:0:12} is not on origin/main" >&2
  exit 1
fi

new=()
add_tag() {
  local tag=$1 message=$2
  if existing=$(git rev-parse --verify --quiet "refs/tags/${tag}^{commit}"); then
    if [ "$existing" != "$head" ]; then
      echo "::error::tag ${tag} already exists at ${existing:0:12}" >&2
      exit 1
    fi
    echo "${tag} already at ${head:0:12}"
    return
  fi
  git tag -a "$tag" -m "$message" "$head"
  new+=("$tag")
}

add_tag "v${VERSION}" "Release ${VERSION}"
for prefix in $TAG_PREFIXES; do
  add_tag "${prefix%/}/v${VERSION}" "Release ${VERSION}"
done
for pair in $COMPONENT_TAGS; do
  prefix="${pair%%=*}"
  component_version=$(tr -d '[:space:]' <"${pair#*=}")
  tag="${prefix%/}/v${component_version#v}"
  if git rev-parse --verify --quiet "refs/tags/${tag}" >/dev/null; then
    echo "${tag} exists: ${prefix} did not change version"
    continue
  fi
  add_tag "$tag" "${prefix} ${component_version#v}"
done

if [ "${#new[@]}" -gt 0 ] && [ -n "${PUSH:-}" ]; then
  git push --atomic origin "${new[@]/#/refs/tags/}"
fi
echo "tags=${new[*]:-}" >>"$out"
[ "${#new[@]}" -eq 0 ] || printf 'created %s\n' "${new[@]}"
