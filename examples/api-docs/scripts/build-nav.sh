#!/usr/bin/env bash
# Builds docs.json from docs.base.json plus one tab per services/<name>/service.yaml, in name order. The tab has the
# service guides (services/<name>/guides/*.mdx, if any), the reference Mintlify generates from openapi.yaml and the
# changelog. CHECK=1 only compares and fails when docs.json is out of date.
set -euo pipefail

cd "$(dirname "$0")/.."
tabs='[]'
for meta in services/*/service.yaml; do
  [ -f "$meta" ] || continue
  dir="$(dirname "$meta")"
  name="$(yq -r '.name' "$meta")"
  if [ "$name" != "$(basename "$dir")" ]; then
    echo "build-nav: ${meta} names ${name}, but it is in ${dir}" >&2
    exit 1
  fi
  guides='[]'
  for g in "$dir"/guides/*.mdx; do
    [ -f "$g" ] || continue
    guides="$(jq -c --arg p "${g%.mdx}" '. + [$p]' <<<"$guides")"
  done
  tab="$(jq -n --arg title "$(yq -r '.title' "$meta")" --arg dir "$dir" --argjson guides "$guides" '{
    tab: $title,
    groups: (
      (if ($guides | length) > 0 then [{group: "Guias", pages: $guides}] else [] end)
      + [{group: "Referência", openapi: ($dir + "/openapi.yaml")},
         {group: "Changelog", pages: [($dir + "/changelog")]}]
    )
  }')"
  tabs="$(jq -c --argjson t "$tab" '. + [$t]' <<<"$tabs")"
done

out="$(jq --argjson tabs "$tabs" '.navigation.tabs += $tabs' docs.base.json)"
if [ "${CHECK:-}" = "1" ]; then
  if [ "$out" != "$(cat docs.json 2>/dev/null)" ]; then
    echo "build-nav: docs.json is out of date, run make nav and commit" >&2
    exit 1
  fi
  echo "build-nav: docs.json is up to date"
  exit 0
fi
printf '%s\n' "$out" >docs.json
echo "build-nav: docs.json has $(jq length <<<"$tabs") service tab(s)"
