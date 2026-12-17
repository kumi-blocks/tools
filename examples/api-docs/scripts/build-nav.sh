#!/usr/bin/env bash
# shellcheck disable=SC2016 # backticks are markdown, not expansions
# Builds what is generated from services/: docs.json (docs.base.json plus one tab per service, in name order), the
# error table of each service (services/<name>/errors.mdx, codes per route from x-kumi-error-codes) and the whole
# catalog (erros.mdx, from x-kumi-errors of every service). CHECK=1 only compares and fails when any is out of date.
set -euo pipefail

cd "$(dirname "$0")/.."
out_dir="$(mktemp -d)"
trap 'rm -rf "$out_dir"' EXIT
pairs=()

write_errors_page() {
  local name=$1 title=$2 spec="services/$1/openapi.yaml"
  {
    printf -- '---\ntitle: "Erros"\ndescription: "Códigos de erro de %s, por rota."\n---\n\n' "$title"
    echo 'Todo erro é `application/problem+json` (RFC 9457). Decida pelo `code`, nunca pelo `title`.'
    echo
    echo '| Rota | Códigos |'
    echo '|---|---|'
    yq -r '.paths | to_entries[] | .key as $p | .value | to_entries[]
      | select(.value | has("x-kumi-error-codes"))
      | "| `" + (.key | upcase) + " " + $p + "` | " + ([.value["x-kumi-error-codes"][] | "`" + . + "`"] | join(", ")) + " |"' "$spec" | sort
    echo
    echo '## Catálogo'
    echo
    echo '| Código | Status | Título |'
    echo '|---|---|---|'
    yq -r '.["x-kumi-errors"][] | "| `" + .code + "` | " + (.status | tostring) + " | " + .title + " |"' "$spec"
  } >"$out_dir/errors-$name.mdx"
  pairs+=("errors-$name.mdx:services/$name/errors.mdx")
}

tabs='[]'
catalog='[]'
for meta in services/*/service.yaml; do
  [ -f "$meta" ] || continue
  dir="$(dirname "$meta")"
  name="$(yq -r '.name' "$meta")"
  title="$(yq -r '.title' "$meta")"
  if [ "$name" != "$(basename "$dir")" ]; then
    echo "build-nav: ${meta} names ${name}, but it is in ${dir}" >&2
    exit 1
  fi
  guides='[]'
  for g in "$dir"/guides/*.mdx; do
    [ -f "$g" ] || continue
    guides="$(jq -c --arg p "${g%.mdx}" '. + [$p]' <<<"$guides")"
  done
  has_errors="$(yq -r 'has("x-kumi-errors")' "$dir/openapi.yaml")"
  if [ "$has_errors" = true ]; then
    write_errors_page "$name" "$title"
    catalog="$(jq -c --arg svc "$name" --argjson errs "$(yq -o=json -I0 '.["x-kumi-errors"]' "$dir/openapi.yaml")" \
      '. + [$errs[] | . + {service: $svc}]' <<<"$catalog")"
  fi
  tab="$(jq -n --arg title "$title" --arg dir "$dir" --argjson guides "$guides" --arg errors "$has_errors" '{
    tab: $title,
    groups: (
      (if ($guides | length) > 0 then [{group: "Guias", pages: $guides}] else [] end)
      + [{group: "Referência", openapi: ($dir + "/openapi.yaml")}]
      + [{group: "Mudanças e erros", pages: ([($dir + "/changelog")] + (if $errors == "true" then [($dir + "/errors")] else [] end))}]
    )
  }')"
  tabs="$(jq -c --argjson t "$tab" '. + [$t]' <<<"$tabs")"
done

{
  printf -- '---\ntitle: "Catálogo de erros"\ndescription: "Todos os códigos de erro da Kumi."\n---\n\n'
  echo 'Os códigos `KUMI-*` valem em todo serviço; os demais são de um produto. A página "Erros" de cada serviço mostra os códigos que cada rota pode devolver.'
  echo
  echo '| Código | Status | Título | Serviços |'
  echo '|---|---|---|---|'
  jq -r 'group_by(.code)[] | "| `" + .[0].code + "` | " + (.[0].status | tostring) + " | " + .[0].title + " | " + ([.[].service] | unique | join(", ")) + " |"' <<<"$catalog"
} >"$out_dir/erros.mdx"
pairs+=("erros.mdx:erros.mdx")

jq --argjson tabs "$tabs" '.navigation.tabs[0].groups[0].pages += ["erros"] | .navigation.tabs += $tabs' docs.base.json >"$out_dir/docs.json"
pairs+=("docs.json:docs.json")

if [ "${CHECK:-}" = "1" ]; then
  status=0
  for pair in "${pairs[@]}"; do
    if ! cmp -s "$out_dir/${pair%%:*}" "${pair#*:}"; then
      echo "build-nav: ${pair#*:} is out of date, run make nav and commit" >&2
      status=1
    fi
  done
  [ "$status" -ne 0 ] || echo "build-nav: generated pages are up to date"
  exit "$status"
fi
for pair in "${pairs[@]}"; do
  cp "$out_dir/${pair%%:*}" "${pair#*:}"
done
echo "build-nav: docs.json has $(jq length <<<"$tabs") service tab(s), $(jq 'map(.code) | unique | length' <<<"$catalog") error code(s)"
