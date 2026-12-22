#!/usr/bin/env bash
# Exports the OpenAPI document a service serves, then checks it: drift against the committed contract, lint and
# breaking changes against the last published version. Run by openapi-publish.yml from the service checkout, and by
# hand. Every input comes from the environment:
#   SERVICE            name of the service in the docs repository (services/<SERVICE>/openapi.yaml)
#   OPENAPI_EXPORT     shell command that prints the document the code serves on stdout (JSON or YAML)
#   OPENAPI_CONTRACT   committed contract to compare against (design-first); empty skips the drift gate
#   OPENAPI_PREVIOUS   last published document; missing or empty means first publication
#   ALLOW_BREAKING     true lets a breaking change through (major release); default false
#   ACCESS_COMPARE     access-compare of kumi-auth, which tells how who may call each route changes; empty skips it
#   VACUUM, OASDIFF    binaries; VACUUM_RULESET is the vacuum ruleset
#   OUT_DIR            where results go (default .openapi-out)
set -euo pipefail

: "${SERVICE:?SERVICE is required}"
: "${OPENAPI_EXPORT:?OPENAPI_EXPORT is required}"
: "${VACUUM:?VACUUM is required}"
: "${OASDIFF:?OASDIFF is required}"
: "${VACUUM_RULESET:?VACUUM_RULESET is required}"
OPENAPI_CONTRACT="${OPENAPI_CONTRACT:-}"
OPENAPI_PREVIOUS="${OPENAPI_PREVIOUS:-}"
ACCESS_COMPARE="${ACCESS_COMPARE:-}"
ALLOW_BREAKING="${ALLOW_BREAKING:-false}"
OUT_DIR="${OUT_DIR:-.openapi-out}"

mkdir -p "$OUT_DIR"
spec="$OUT_DIR/openapi.yaml"
summary="$OUT_DIR/summary.md"
status=0

normalize() {
  yq -o=json -I2 'sort_keys(..)' "$1"
}

echo "## OpenAPI: ${SERVICE}" >"$summary"

echo "openapi: exporting the document the code serves"
bash -c "$OPENAPI_EXPORT" >"$OUT_DIR/exported.raw"
if ! yq -P -o=yaml '.' "$OUT_DIR/exported.raw" >"$spec" 2>"$OUT_DIR/export.err" || [ ! -s "$spec" ]; then
  echo "openapi: the export command did not print an OpenAPI document" >&2
  cat "$OUT_DIR/export.err" >&2
  exit 1
fi
if [ "$(yq -r 'type' "$spec")" != "!!map" ] || [[ "$(yq -r '.openapi // ""' "$spec")" != 3.* ]]; then
  echo "openapi: the export command did not print an OpenAPI 3 document" >&2
  exit 1
fi
version="$(yq -r '.info.version' "$spec")"
echo "- version in \`info.version\`: \`${version}\`" >>"$summary"

if [ -n "$OPENAPI_CONTRACT" ]; then
  normalize "$spec" >"$OUT_DIR/served.json"
  normalize "$OPENAPI_CONTRACT" >"$OUT_DIR/contract.json"
  if cmp -s "$OUT_DIR/served.json" "$OUT_DIR/contract.json"; then
    echo "openapi: no drift, the binary serves ${OPENAPI_CONTRACT}"
    echo "- drift: none, the binary serves \`${OPENAPI_CONTRACT}\`" >>"$summary"
  else
    echo "openapi: drift, the binary does not serve ${OPENAPI_CONTRACT}; regenerate (make api-generate) and commit" >&2
    diff -u "$OUT_DIR/contract.json" "$OUT_DIR/served.json" | head -80 >&2 || true
    echo "- drift: **the binary does not serve \`${OPENAPI_CONTRACT}\`**" >>"$summary"
    status=1
  fi
fi

echo "openapi: lint"
if "$VACUUM" lint -r "$VACUUM_RULESET" -b -d --fail-severity warn "$spec" >"$OUT_DIR/lint.txt" 2>&1; then
  echo "- lint: ok" >>"$summary"
else
  cat "$OUT_DIR/lint.txt" >&2
  echo "- lint: **failed** (vacuum, \`${VACUUM_RULESET##*/}\`)" >>"$summary"
  status=1
fi

: >"$OUT_DIR/changelog.md"
if [ -n "$OPENAPI_PREVIOUS" ] && [ -s "$OPENAPI_PREVIOUS" ]; then
  echo "openapi: breaking changes against ${OPENAPI_PREVIOUS}"
  if "$OASDIFF" breaking "$OPENAPI_PREVIOUS" "$spec" --fail-on ERR -f markdown >"$OUT_DIR/breaking.md" 2>&1; then
    echo "- breaking changes: none" >>"$summary"
  elif [ "$ALLOW_BREAKING" = "true" ]; then
    echo "- breaking changes: **allowed** (allow-breaking)" >>"$summary"
    touch "$OUT_DIR/breaking"
  else
    cat "$OUT_DIR/breaking.md" >&2
    echo "- breaking changes: **found**; publish them only with allow-breaking in a major release" >>"$summary"
    touch "$OUT_DIR/breaking"
    status=1
  fi
  if [ "$("$OASDIFF" changelog "$OPENAPI_PREVIOUS" "$spec" -f json | jq 'length')" -gt 0 ]; then
    "$OASDIFF" changelog "$OPENAPI_PREVIOUS" "$spec" -f markdown >"$OUT_DIR/changelog.md"
  fi
  if [ -s "$OUT_DIR/changelog.md" ]; then
    { echo; cat "$OUT_DIR/changelog.md"; } >>"$summary"
  else
    echo "- changelog: no change to the API" >>"$summary"
  fi
else
  echo "- previous version: none, first publication" >>"$summary"
fi

if [ -n "$ACCESS_COMPARE" ] && [ "$(yq '[.["x-kumi-scopes"].scopes[] | select(has("callers"))] | length' "$spec")" -gt 0 ]; then
  echo "openapi: who may call each route"
  if ! "$ACCESS_COMPARE" "${OPENAPI_PREVIOUS:-/dev/null}" "$spec" >"$OUT_DIR/access.txt"; then
    echo "- access: **the contract does not say who may call each route**" >>"$summary"
    status=1
  elif [ ! -s "$OUT_DIR/access.txt" ]; then
    echo "- access: nobody gains or loses access" >>"$summary"
  else
    if grep -q '^+ ' "$OUT_DIR/access.txt"; then
      touch "$OUT_DIR/access-widened"
      echo "- access: **widens**; the owner of the access must approve the docs pull request" >>"$summary"
    else
      echo "- access: narrows" >>"$summary"
    fi
    { echo; echo "### Who may call"; echo; echo '```diff'; cat "$OUT_DIR/access.txt"; echo '```'; } >>"$summary"
  fi
fi

cat "$summary"
exit "$status"
