#!/usr/bin/env bash
set -euo pipefail

pseudo='v[0-9]+\.[0-9]+\.[0-9]+-([0-9A-Za-z.]+\.)?[0-9]{14}-[0-9a-f]{12}'
status=0
while IFS= read -r mod; do
  while IFS= read -r line; do
    echo "::error file=${mod}::${line}: release that module first and require its tag"
    status=1
  done < <(grep -E "github\.com/kumi-blocks/[^ ]* ${pseudo}" "$mod" | sed -E 's/^[[:space:]]*(require[[:space:]]+)?//; s|[[:space:]]*//.*||' || true)
  while IFS= read -r line; do
    echo "::error file=${mod}::${line}: replace points outside the repository"
    status=1
  done < <(grep -E '=>[[:space:]]*\.\./' "$mod" | sed -E 's/^[[:space:]]*(replace[[:space:]]+)?//' || true)
done < <(git ls-files '*go.mod' ':!:**/testdata/**')
[ "$status" -eq 0 ] && echo "go.mod: every kumi-blocks requirement is a released version"
exit "$status"
