#!/usr/bin/env bash
# Asks the Go proxy for each module at VERSION, so the first consumer finds it and sum.golang.org records its hash.
# MODULES is the space-separated module paths, as gomods.sh prints them.
set -euo pipefail

: "${VERSION:?VERSION is the tag version, vX.Y.Z[-pre]}"
: "${MODULES:?MODULES is the space-separated module paths}"
PROXY="${PROXY:-https://proxy.golang.org}"
ATTEMPTS="${ATTEMPTS:-6}"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
for module in $MODULES; do
  for attempt in $(seq 1 "$ATTEMPTS"); do
    if (cd "$tmp" && GOWORK=off GOFLAGS=-mod=mod GOPROXY="$PROXY" GOPRIVATE='' GONOSUMDB='' go list -m "${module}@${VERSION}"); then
      break
    fi
    if [ "$attempt" -eq "$ATTEMPTS" ]; then
      echo "::error::${PROXY} did not serve ${module}@${VERSION}" >&2
      exit 1
    fi
    sleep $((attempt * 5))
  done
done
