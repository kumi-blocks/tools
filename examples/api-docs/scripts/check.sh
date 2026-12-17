#!/usr/bin/env bash
# Checks the docs repository as a whole: docs.json matches services/, every service has its files, each document
# passes the same lint the services run, no operationId repeats across services (Mintlify pages would collide) and
# every server path joined with every operation path starts with the route prefix the edge serves the service under
# exactly once (the prefix may sit in the server URL or in the paths), every code a route declares is in
# the service catalog (x-kumi-errors) and a code means the same status and title in every service.
# VACUUM and VACUUM_RULESET come from the environment (see Makefile).
set -euo pipefail

cd "$(dirname "$0")/.."
: "${VACUUM:?VACUUM is required}"
: "${VACUUM_RULESET:?VACUUM_RULESET is required}"
status=0

CHECK=1 ./scripts/build-nav.sh || status=1

ids="$(mktemp)"
codes="$(mktemp)"
trap 'rm -f "$ids" "$codes"' EXIT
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
    base="$(sed -E 's|^[a-zA-Z][a-zA-Z0-9+.-]*://[^/]*||; s|/$||' <<<"$url")"
    while IFS= read -r path; do
      full="${base}${path}"
      if [[ "$full" != "$prefix" && "$full" != "$prefix/"* ]] || [[ "${full#"$prefix"}" == "$prefix" || "${full#"$prefix"}" == "$prefix/"* ]]; then
        echo "check: ${dir}/openapi.yaml route ${full} (server ${url}) does not start with the route prefix ${prefix} exactly once" >&2
        status=1
      fi
    done < <(yq -r '.paths | keys | .[]' "${dir}/openapi.yaml")
  done < <(yq -r '.servers[].url' "${dir}/openapi.yaml")
  yq -r '.paths[][] | select(has("operationId")) | .operationId' "${dir}/openapi.yaml" | sed "s|$| ${dir}|" >>"$ids"
  if [ "$(yq -r 'has("x-kumi-errors")' "${dir}/openapi.yaml")" = true ]; then
    unknown="$(yq -r '(.["x-kumi-errors"] | map(.code)) as $known | [.paths[][] | select(has("x-kumi-error-codes")) | .["x-kumi-error-codes"][]] | unique | .[] | select(. as $c | $known | contains([$c]) | not)' "${dir}/openapi.yaml")"
    if [ -n "$unknown" ]; then
      echo "check: ${dir}/openapi.yaml routes declare codes missing from x-kumi-errors: ${unknown//$'\n'/ }" >&2
      status=1
    fi
    yq -r '.["x-kumi-errors"][] | .code + " " + (.status | tostring) + " " + .title' "${dir}/openapi.yaml" >>"$codes"
  fi
done

conflicting="$(sort -u "$codes" | awk '{print $1}' | uniq -d)"
if [ -n "$conflicting" ]; then
  echo "check: same code with different status or title across services:" >&2
  for code in $conflicting; do sort -u "$codes" | grep "^${code} " >&2; done
  status=1
fi

dups="$(awk '{print $1}' "$ids" | sort | uniq -d)"
if [ -n "$dups" ]; then
  echo "check: operationId used by more than one service:" >&2
  for id in $dups; do grep "^${id} " "$ids" >&2; done
  status=1
fi

[ "$status" -eq 0 ] && echo "check: ok"
exit "$status"
