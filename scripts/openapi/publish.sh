#!/usr/bin/env bash
# Writes the document check.sh exported into a checkout of the docs repository: services/<SERVICE>/openapi.yaml as
# the service serves it, service.yaml with where it came from, and a changelog entry. Writes nothing when the contract,
# the title and the route prefix are what the docs already publish. Then runs the docs repository's own navigation
# build. Git and the pull request are the workflow's job. Inputs, from the environment:
#   DOCS_DIR         checkout of the docs repository
#   SERVICE, TITLE   name (folder) and title of the service in the docs
#   ROUTE_PREFIX     path the edge serves the service under, e.g. /kura; / when the service owns its host root
#   SOURCE           <owner/repo>@<sha> of the service
#   PUBLISHED_AT     date of the entry, YYYY-MM-DD (default today, UTC)
#   OUT_DIR          results of check.sh (default .openapi-out)
set -euo pipefail

: "${DOCS_DIR:?DOCS_DIR is required}"
: "${SERVICE:?SERVICE is required}"
: "${TITLE:?TITLE is required}"
: "${ROUTE_PREFIX:?ROUTE_PREFIX is required}"
: "${SOURCE:?SOURCE is required}"
OUT_DIR="${OUT_DIR:-.openapi-out}"
PUBLISHED_AT="${PUBLISHED_AT:-$(date -u +%Y-%m-%d)}"

if [[ ! "$SERVICE" =~ ^[a-z][a-z0-9-]*$ ]]; then
  echo "publish: service name ${SERVICE} must be lowercase letters, digits and dashes" >&2
  exit 1
fi
if [[ "$ROUTE_PREFIX" != / && ! "$ROUTE_PREFIX" =~ ^/[a-z0-9/-]*[a-z0-9]$ ]]; then
  echo "publish: route prefix ${ROUTE_PREFIX} must be / or start with / and not end with /" >&2
  exit 1
fi
if [[ ! "$SOURCE" =~ ^[A-Za-z0-9._/-]+@[0-9a-f]{7,40}$ ]]; then
  echo "publish: source ${SOURCE} must be <owner/repo>@<sha>" >&2
  exit 1
fi

normalize() {
  yq -o=json -I2 'sort_keys(..)' "$1"
}

dir="${DOCS_DIR}/services/${SERVICE}"
spec="${OUT_DIR}/openapi.yaml"
contract_changed=true
if [ -f "${dir}/openapi.yaml" ] && cmp -s <(normalize "${dir}/openapi.yaml") <(normalize "$spec"); then
  contract_changed=false
  if [ -f "${dir}/service.yaml" ] && [ "$(yq -r '.title' "${dir}/service.yaml")" = "$TITLE" ] &&
    [ "$(yq -r '.route_prefix' "${dir}/service.yaml")" = "$ROUTE_PREFIX" ]; then
    echo "publish: ${SERVICE} already publishes this contract, nothing to write"
    exit 0
  fi
fi

mkdir -p "$dir"
first=true
[ -f "${dir}/openapi.yaml" ] && first=false
cp "$spec" "${dir}/openapi.yaml"

version="$(yq -r '.info.version' "$spec")"
TITLE="$TITLE" ROUTE_PREFIX="$ROUTE_PREFIX" VERSION="$version" SOURCE="$SOURCE" SERVICE="$SERVICE" PUBLISHED_AT="$PUBLISHED_AT" \
  yq -n '.name = strenv(SERVICE) | .title = strenv(TITLE) | .route_prefix = strenv(ROUTE_PREFIX)
    | .version = strenv(VERSION) | .source = strenv(SOURCE) | .published_at = strenv(PUBLISHED_AT)' >"${dir}/service.yaml"

changelog="${dir}/changelog.mdx"
if [ ! -f "$changelog" ]; then
  printf -- '---\ntitle: "Changelog"\ndescription: "Mudanças da API %s, a mais recente primeiro."\n---\n' "$TITLE" >"$changelog"
fi
if [ "$contract_changed" = false ]; then
  echo "publish: ${SERVICE} title or route prefix changed, the contract did not"
  if [ -x "${DOCS_DIR}/scripts/build-nav.sh" ]; then (cd "$DOCS_DIR" && ./scripts/build-nav.sh); fi
  exit 0
fi

sha="${SOURCE##*@}"
entry="$(mktemp)"
trap 'rm -f "$entry"' EXIT
{
  printf '\n<Update label="%s · %s" description="Contrato %s, de %s">\n' "$PUBLISHED_AT" "${sha:0:7}" "$version" "${SOURCE%@*}"
  if [ "$first" = true ]; then
    echo "Primeira versão publicada."
  elif [ -s "${OUT_DIR}/changelog.md" ]; then
    sed -e '/^#* *API Changelog/d' -e '/^#* *API Changes/d' -e 's/&/\&amp;/g' -e 's/{/\&#123;/g' -e 's/}/\&#125;/g' -e 's/</\&lt;/g' \
      "${OUT_DIR}/changelog.md" | cat -s
  else
    echo "Só a descrição do contrato mudou: nenhuma rota, campo ou resposta."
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
echo "publish: ${SERVICE} contract ${version} from ${SOURCE} written to ${dir}"
