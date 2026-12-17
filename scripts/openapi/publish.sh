#!/usr/bin/env bash
# Writes the document check.sh exported into a checkout of the docs repository: services/<SERVICE>/openapi.yaml as
# the service serves it, service.yaml with where it came from, and a changelog entry. Then runs the docs repository's
# own navigation build. Git and the pull request are the workflow's job. Inputs, from the environment:
#   DOCS_DIR         checkout of the docs repository
#   SERVICE, TITLE   name (folder) and title of the service in the docs
#   ROUTE_PREFIX     path the edge serves the service under, e.g. /ledger
#   RELEASE_VERSION  release of the service that serves this document, e.g. 0.3.0
#   SOURCE           <owner/repo>@<sha> of the service
#   OUT_DIR          results of check.sh (default .openapi-out)
set -euo pipefail

: "${DOCS_DIR:?DOCS_DIR is required}"
: "${SERVICE:?SERVICE is required}"
: "${TITLE:?TITLE is required}"
: "${ROUTE_PREFIX:?ROUTE_PREFIX is required}"
: "${RELEASE_VERSION:?RELEASE_VERSION is required}"
: "${SOURCE:?SOURCE is required}"
OUT_DIR="${OUT_DIR:-.openapi-out}"

if [[ ! "$SERVICE" =~ ^[a-z][a-z0-9-]*$ ]]; then
  echo "publish: service name ${SERVICE} must be lowercase letters, digits and dashes" >&2
  exit 1
fi
if [[ ! "$ROUTE_PREFIX" =~ ^/[a-z0-9/-]*[a-z0-9]$ ]]; then
  echo "publish: route prefix ${ROUTE_PREFIX} must start with / and must not end with /" >&2
  exit 1
fi

dir="${DOCS_DIR}/services/${SERVICE}"
mkdir -p "$dir"
cp "${OUT_DIR}/openapi.yaml" "${dir}/openapi.yaml"

TITLE="$TITLE" ROUTE_PREFIX="$ROUTE_PREFIX" RELEASE_VERSION="$RELEASE_VERSION" SOURCE="$SOURCE" SERVICE="$SERVICE" \
  yq -n '.name = strenv(SERVICE) | .title = strenv(TITLE) | .route_prefix = strenv(ROUTE_PREFIX)
    | .version = strenv(RELEASE_VERSION) | .source = strenv(SOURCE)' >"${dir}/service.yaml"

changelog="${dir}/changelog.mdx"
if [ ! -f "$changelog" ]; then
  printf -- '---\ntitle: "Changelog"\ndescription: "Mudanças da API %s por versão."\n---\n' "$TITLE" >"$changelog"
fi
entry="$(mktemp)"
trap 'rm -f "$entry"' EXIT
{
  printf '\n<Update label="%s" description="%s">\n' "$RELEASE_VERSION" "$(date -u +%Y-%m-%d)"
  if [ -s "${OUT_DIR}/changelog.md" ]; then
    sed -e '/^#* *API Changelog/d' -e '/^#* *API Changes/d' "${OUT_DIR}/changelog.md" | cat -s
  elif grep -q '^<Update ' "$changelog"; then
    echo "Sem mudança no contrato."
  else
    echo "Primeira versão publicada."
  fi
  if [ -f "${OUT_DIR}/breaking" ]; then
    echo
    echo "**Esta versão quebra compatibilidade.**"
  fi
  printf '</Update>\n'
} >"$entry"
awk -v entry="$entry" '
  BEGIN { while ((getline line < entry) > 0) e = e line "\n" }
  !done && fm == 2 { printf "%s", e; done = 1 }
  { print }
  /^---$/ { fm++ }
  END { if (!done) printf "%s", e }
' "$changelog" >"${changelog}.new"
mv "${changelog}.new" "$changelog"

if [ -x "${DOCS_DIR}/scripts/build-nav.sh" ]; then
  (cd "$DOCS_DIR" && ./scripts/build-nav.sh)
fi
echo "publish: ${SERVICE} ${RELEASE_VERSION} written to ${dir}"
