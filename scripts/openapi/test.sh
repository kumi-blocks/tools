#!/usr/bin/env bash
# shellcheck disable=SC2016 # backticks in expected text are markdown
# Tests check.sh, publish.sh and the docs skeleton scripts against testdata/v1.yaml and versions derived from it.
# VACUUM, OASDIFF and VACUUM_RULESET come from the environment (make test installs them from kumi-apitools).
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
skeleton="$(cd "$here/../../examples/api-docs" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
: "${VACUUM:?}" "${OASDIFF:?}" "${VACUUM_RULESET:?}"
export VACUUM OASDIFF VACUUM_RULESET
failures=0

check() {
  local name=$1 want=$2
  shift 2
  local got status=0
  got=$("$@" 2>&1) || status=$?
  if [ "$want" = ok ] && [ "$status" -ne 0 ]; then
    echo "FAIL ${name}: exit ${status}"
    printf '%s\n' "$got" | awk '{print "    " $0}'
    failures=$((failures + 1))
  elif [ "$want" != ok ] && { [ "$status" -eq 0 ] || ! grep -q -- "$want" <<<"$got"; }; then
    echo "FAIL ${name}: want failure with '${want}', exit ${status}"
    printf '%s\n' "$got" | awk '{print "    " $0}'
    failures=$((failures + 1))
  else
    echo "ok   ${name}"
  fi
}

expect() {
  local name=$1
  shift
  if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; failures=$((failures + 1)); fi
}

v1="$here/testdata/v1.yaml"
added="$work/added.yaml"
yq '.paths["/v1/holders/{account_id}"] = .paths["/v1/accounts/{account_id}"] | .paths["/v1/holders/{account_id}"].get.operationId = "getHolder"' "$v1" >"$added"
yq '.info.description = ""' "$v1" >"$work/unlinted.yaml"

run_check() {
  local out=$1 export=$2 contract=${3:-} previous=${4:-} allow=${5:-false}
  SERVICE=exemplo OUT_DIR="$out" OPENAPI_EXPORT="$export" OPENAPI_CONTRACT="$contract" OPENAPI_PREVIOUS="$previous" \
    ALLOW_BREAKING="$allow" "$here/check.sh"
}

check "first publication passes" ok run_check "$work/first" "cat $v1" "$v1"
check "drift fails" "drift" run_check "$work/drift" "cat $added" "$v1"
check "drift ignores key order and format" ok run_check "$work/json" "yq -o=json . $v1" "$v1"
check "lint fails" "lint: \*\*failed" run_check "$work/lint" "cat $work/unlinted.yaml"
check "additive change passes" ok run_check "$work/additive" "cat $added" "" "$v1"
expect "additive change has a changelog" grep -q "endpoint added" "$work/additive/changelog.md"
check "breaking change fails" "breaking changes: \*\*found" run_check "$work/breaking" "cat $v1" "" "$added"
check "breaking change passes with allow-breaking" ok run_check "$work/allowed" "cat $v1" "" "$added" true
expect "allowed breaking change is flagged" test -f "$work/allowed/breaking"
check "export that is not OpenAPI 3 fails" "OpenAPI 3" run_check "$work/bad" "echo swagger: 2.0"
check "export command that fails stops" "" run_check "$work/fail" "exit 3"

docs="$work/docs"
cp -R "$skeleton" "$docs"
rm -rf "$docs/services"
publish() {
  DOCS_DIR="$docs" SERVICE="${3:-exemplo}" TITLE=Exemplo ROUTE_PREFIX=/exemplo RELEASE_VERSION="$1" SOURCE=kumi-blocks/exemplo@abc \
    OUT_DIR="$2" "$here/publish.sh"
}
check "publish first version" ok publish 0.1.0 "$work/first"
check "publish additive version" ok publish 0.2.0 "$work/additive"
check "publish allowed breaking version" ok publish 1.0.0 "$work/allowed"
expect "published document is the exported one" cmp -s "$docs/services/exemplo/openapi.yaml" "$work/allowed/openapi.yaml"
expect "changelog is newest first" test "$(grep -o 'label="[^"]*"' "$docs/services/exemplo/changelog.mdx" | tr '\n' ' ')" = 'label="1.0.0" label="0.2.0" label="0.1.0" '
expect "breaking version is marked" grep -q "quebra compatibilidade" "$docs/services/exemplo/changelog.mdx"
expect "service.yaml has the last version" test "$(yq -r .version "$docs/services/exemplo/service.yaml")" = 1.0.0
expect "navigation has the service tab" test "$(jq -r '.navigation.tabs[1].groups[0].openapi' "$docs/docs.json")" = services/exemplo/openapi.yaml
expect "navigation has the errors page" test "$(jq -r '.navigation.tabs[1].groups[1].pages[1]' "$docs/docs.json")" = services/exemplo/errors
expect "errors page lists the codes of each route" grep -q '| `POST /v1/transfers` | `EXEMPLO-0001`, `EXEMPLO-0002`, `KUMI-0001`' "$docs/services/exemplo/errors.mdx"
expect "catalog page lists every code" grep -q '| `EXEMPLO-0001` | 422 | Insufficient funds | exemplo |' "$docs/erros.mdx"
check "bad service name" "lowercase" publish 0.1.0 "$work/first" Exemplo
check "docs check passes" ok "$docs/scripts/check.sh"

spec="$docs/services/exemplo/openapi.yaml"
cp "$spec" "$work/published.yaml"
yq -i '.servers[].url |= sub("/exemplo$"; "") | .paths |= with_entries(.key = "/exemplo" + .key)' "$spec"
"$docs/scripts/build-nav.sh" >/dev/null
check "route prefix in the paths passes" ok "$docs/scripts/check.sh"
yq -i '.servers[].url += "/exemplo"' "$spec"
check "route prefix twice fails" "exactly once" "$docs/scripts/check.sh"
yq -i '.servers[].url |= sub("/exemplo$"; "") | .paths |= with_entries(.key |= sub("^/exemplo"; ""))' "$spec"
"$docs/scripts/build-nav.sh" >/dev/null
check "route without the prefix fails" "exactly once" "$docs/scripts/check.sh"
cp "$work/published.yaml" "$spec"
"$docs/scripts/build-nav.sh" >/dev/null

yq -i '.paths["/v1/transfers"].post["x-kumi-error-codes"] += ["EXEMPLO-0999"]' "$docs/services/exemplo/openapi.yaml"
check "route code missing from the catalog fails" "missing from x-kumi-errors" "$docs/scripts/check.sh"
check "stale errors page fails" "errors.mdx is out of date" env CHECK=1 "$docs/scripts/build-nav.sh"
cp "$work/allowed/openapi.yaml" "$docs/services/exemplo/openapi.yaml"
"$docs/scripts/build-nav.sh" >/dev/null
cp -R "$docs/services/exemplo" "$docs/services/outro"
yq -i '.name = "outro"' "$docs/services/outro/service.yaml"
check "stale navigation fails" "out of date" env CHECK=1 "$docs/scripts/build-nav.sh"
"$docs/scripts/build-nav.sh" >/dev/null
check "operationId repeated across services fails" "more than one service" "$docs/scripts/check.sh"
yq -i '(.paths[][] | select(has("operationId")) | .operationId) |= "outro" + .' "$docs/services/outro/openapi.yaml"
yq -i '(.["x-kumi-errors"][] | select(.code == "KUMI-0002") | .status) = 410' "$docs/services/outro/openapi.yaml"
"$docs/scripts/build-nav.sh" >/dev/null
check "same code with another status in another service fails" "different status or title" "$docs/scripts/check.sh"

if [ "$failures" -ne 0 ]; then
  echo "${failures} failure(s)"
  exit 1
fi
echo "all openapi script tests passed"
