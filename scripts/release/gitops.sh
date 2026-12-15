#!/usr/bin/env bash
set -euo pipefail

: "${FILE:?}" "${TAG:?}" "${MESSAGE:?}"
PATHS="${PATHS:-.image.tag}"

set_tag() {
  mkdir -p "$(dirname "$FILE")"
  [ -f "$FILE" ] || : >"$FILE"
  for p in $PATHS; do yq -i "${p} = strenv(TAG)" "$FILE"; done
  git add "$FILE"
}

for attempt in 1 2 3 4 5; do
  set_tag
  if git diff --cached --quiet; then
    echo "${FILE} already at ${TAG}"
    exit 0
  fi
  git commit -qm "$MESSAGE"
  if git push -q origin HEAD:develop; then
    echo "kumi-gitops $(git rev-parse --short HEAD): ${FILE} = ${TAG}"
    exit 0
  fi
  echo "push rejected, rebasing on develop (${attempt})" >&2
  sleep $((attempt * 3))
  git fetch -q origin develop
  git reset -q --hard origin/develop
done
exit 1
