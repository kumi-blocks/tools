#!/usr/bin/env bash
# shellcheck disable=SC2016 # backticks in expected text are markdown
# Tests check.sh and publish.sh against testdata/v1.yaml and versions derived from it. The docs repository tests its
# own navigation and checks (kumi-blocks/kumi-api-docs, scripts/test.sh).
# VACUUM, OASDIFF and VACUUM_RULESET come from the environment (make test installs them from kumi-apitools).
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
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

says() {
  local name=$1 want=$2
  shift 2
  local got status=0
  got=$("$@" 2>&1) || status=$?
  if [ "$status" -eq 0 ] && grep -q -- "$want" <<<"$got"; then
    echo "ok   ${name}"
  else
    echo "FAIL ${name}: want success with '${want}', exit ${status}"
    printf '%s\n' "$got" | awk '{print "    " $0}'
    failures=$((failures + 1))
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

cat >"$work/access-compare" <<'EOF'
#!/usr/bin/env bash
[ "$(yq '.["x-kumi-scopes"].scopes | length' "$1")" = "$(yq '.["x-kumi-scopes"].scopes | length' "$2")" ] || echo "+ GET /v1/accounts: app may call it now"
EOF
chmod +x "$work/access-compare"
yq '.["x-kumi-scopes"] = {"module": "exemplo", "scopes": [{"name": "exemplo:accounts:read", "callers": ["person"], "tenant": "own"}]}' "$v1" >"$work/callers.yaml"
export ACCESS_COMPARE="$work/access-compare"
check "access that widens passes the check" ok run_check "$work/widened" "cat $work/callers.yaml" "" "$v1"
expect "access that widens is flagged for the review" test -f "$work/widened/access-widened"
expect "access that widens is in the summary" grep -q "+ GET /v1/accounts: app may call it now" "$work/widened/summary.md"
check "same access passes" ok run_check "$work/same-access" "cat $work/callers.yaml" "" "$work/callers.yaml"
expect "same access asks for no review" test ! -f "$work/same-access/access-widened"
unset ACCESS_COMPARE

docs="$work/docs"
mkdir -p "$docs"
publish() {
  DOCS_DIR="$docs" SERVICE="${3:-exemplo}" TITLE="${4:-Exemplo}" ROUTE_PREFIX="${5:-/exemplo}" SOURCE="kumi-blocks/exemplo@${1}" \
    PUBLISHED_AT=2026-12-19 OUT_DIR="$2" "$here/publish.sh"
}
entries() { grep -c '^<Update ' "$docs/services/exemplo/changelog.mdx"; }
check "publish first version" ok publish aaaaaaa "$work/first"
expect "first entry says so" grep -q "Primeira versão publicada" "$docs/services/exemplo/changelog.mdx"
says "publish the same contract again" "nothing to write" publish bbbbbbb "$work/first"
expect "same contract adds no entry" test "$(entries)" = 1
expect "same contract keeps the source" test "$(yq -r .source "$docs/services/exemplo/service.yaml")" = kumi-blocks/exemplo@aaaaaaa
check "publish additive version" ok publish ccccccc "$work/additive"
check "publish allowed breaking version" ok publish ddddddd "$work/allowed"
expect "published document is the exported one" cmp -s "$docs/services/exemplo/openapi.yaml" "$work/allowed/openapi.yaml"
expect "changelog is newest first" test "$(grep -o 'label="[^"]*"' "$docs/services/exemplo/changelog.mdx" | tr '\n' ' ')" = 'label="2026-12-19 · ddddddd" label="2026-12-19 · ccccccc" label="2026-12-19 · aaaaaaa" '
expect "additive entry has the oasdiff changelog" grep -q "endpoint added" "$docs/services/exemplo/changelog.mdx"
expect "path parameters are escaped for MDX" grep -q '&#123;account_id&#125;' "$docs/services/exemplo/changelog.mdx"
expect "no raw brace in the changelog" test -z "$(grep -n '[{}]' "$docs/services/exemplo/changelog.mdx")"
expect "breaking version is marked" grep -q "quebra compatibilidade" "$docs/services/exemplo/changelog.mdx"
expect "service.yaml has the contract version" test "$(yq -r .version "$docs/services/exemplo/service.yaml")" = "$(yq -r .info.version "$v1")"
expect "service.yaml has the last source" test "$(yq -r .source "$docs/services/exemplo/service.yaml")" = kumi-blocks/exemplo@ddddddd
yq '.info.description += " Mais texto."' "$work/allowed/openapi.yaml" >"$work/described.yaml"
check "description-only change passes" ok run_check "$work/described" "cat $work/described.yaml" "" "$work/allowed/openapi.yaml"
expect "description-only change has no oasdiff changelog" test ! -s "$work/described/changelog.md"
check "publish description-only change" ok publish 9999999 "$work/described"
expect "description-only entry says so" grep -q "Só a descrição do contrato mudou" "$docs/services/exemplo/changelog.mdx"
says "title change rewrites service.yaml only" "title or route prefix changed" publish eeeeeee "$work/described" exemplo "Outro título"
expect "title change adds no entry" test "$(entries)" = 4
expect "title change is in service.yaml" test "$(yq -r .title "$docs/services/exemplo/service.yaml")" = "Outro título"
check "host-rooted prefix passes" ok publish fffffff "$work/first" raiz Raiz /
expect "host-rooted prefix is kept" test "$(yq -r .route_prefix "$docs/services/raiz/service.yaml")" = /
check "bad service name" "lowercase" publish 1111111 "$work/first" Exemplo
check "prefix ending with a slash" "must be /" publish 1111111 "$work/first" exemplo Exemplo /exemplo/
check "source without a sha" "owner/repo" env DOCS_DIR="$docs" SERVICE=exemplo TITLE=Exemplo ROUTE_PREFIX=/exemplo SOURCE=kumi-blocks/exemplo OUT_DIR="$work/first" "$here/publish.sh"

if [ "$failures" -ne 0 ]; then
  echo "${failures} failure(s)"
  exit 1
fi
echo "all openapi script tests passed"
