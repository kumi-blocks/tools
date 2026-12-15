#!/usr/bin/env bash
set -euo pipefail

: "${PREVIOUS:?}" "${LEVEL:?}"
base="v${PREVIOUS}"

if ! git rev-parse --verify --quiet "refs/tags/${base}" >/dev/null; then
  echo "no ${base} tag: first release, nothing to compare the contract against"
  exit 0
fi

rank() {
  case "$1" in patch) echo 0 ;; minor) echo 1 ;; major) echo 2 ;; esac
}

required="patch"
reason="the contract did not change since ${base}"
if ! git diff --quiet "$base" HEAD -- api ':(exclude)api/gen'; then
  required="minor"
  reason="api/ changed since ${base} without breaking changes"
  if ! BREAKING_BASE="$base" make api-breaking; then
    if [ "${PREVIOUS%%.*}" = 0 ]; then required=minor; else required=major; fi
    reason="make api-breaking found incompatible changes since ${base}"
  fi
fi

echo "contract: ${reason}; needs at least a ${required} release"
if [ "$(rank "$LEVEL")" -lt "$(rank "$required")" ]; then
  echo "::error::${reason}: this release must be at least a ${required}, the title asks for a ${LEVEL}" >&2
  exit 1
fi
