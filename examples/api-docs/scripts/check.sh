#!/usr/bin/env bash
# Checks the docs repository as a whole: docs.json matches services/, every service has its files, each document
# passes the same lint the services run, no operationId repeats across services (Mintlify pages would collide) and
# every server URL ends with the route prefix the edge serves the service under.
# VACUUM and VACUUM_RULESET come from the environment (see Makefile).
set -euo pipefail

cd "$(dirname "$0")/.."
: "${VACUUM:?VACUUM is required}"
: "${VACUUM_RULESET:?VACUUM_RULESET is required}"
status=0

CHECK=1 ./scripts/build-nav.sh || status=1

ids="$(mktemp)"
trap 'rm -f "$ids"' EXIT
for dir in services/*/; do
  [ -d "$dir" ] || continue
  dir="${dir%/}"
  for f in openapi.yaml service.yaml changelog.mdx; do
    if [ ! -f "${dir}/${f}" ]; then
      echo "check: ${dir}/${f} is missing" >&2
      status=1
    fi
  done
  [ -f "${dir}/openapi.yaml" ] || continue
  "$VACUUM" lint -r "$VACUUM_RULESET" -b -d --fail-severity warn "${dir}/openapi.yaml" || status=1
  prefix="$(yq -r '.route_prefix' "${dir}/service.yaml")"
  while IFS= read -r url; do
    if [[ "$url" != *"$prefix" ]]; then
      echo "check: ${dir}/openapi.yaml server ${url} does not end with the route prefix ${prefix}" >&2
      status=1
    fi
  done < <(yq -r '.servers[].url' "${dir}/openapi.yaml")
  yq -r '.paths[][] | select(has("operationId")) | .operationId' "${dir}/openapi.yaml" | sed "s|$| ${dir}|" >>"$ids"
done

dups="$(awk '{print $1}' "$ids" | sort | uniq -d)"
if [ -n "$dups" ]; then
  echo "check: operationId used by more than one service:" >&2
  for id in $dups; do grep "^${id} " "$ids" >&2; done
  status=1
fi

[ "$status" -eq 0 ] && echo "check: ok"
exit "$status"
