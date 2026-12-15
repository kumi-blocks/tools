#!/usr/bin/env bash
set -euo pipefail

repo_url="${KUMI_TOOLS_URL:-https://github.com/kumi-labs/kumi-tools.git}"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
git init -q "$work/refs"
status=0

for wf in .github/workflows/*.yml; do
  while IFS=$'\t' read -r job target; do
    [ -n "$target" ] || continue
    file="${target%@*}"
    file="${file#kumi-labs/kumi-tools/}"
    ref="${target##*@}"
    if ! git -C "$work/refs" fetch -q --depth 1 "$repo_url" "$ref" 2>/dev/null; then
      echo "::error file=${wf}::job ${job}: ref ${ref} of kumi-tools does not exist"
      status=1
      continue
    fi
    if ! git -C "$work/refs" show "FETCH_HEAD:${file}" >"$work/called.yml" 2>/dev/null; then
      echo "::error file=${wf}::job ${job}: ${file} does not exist at kumi-tools@${ref}, so the whole workflow fails to start"
      status=1
      continue
    fi
    declared=$(yq -r '.on.workflow_call.inputs // {} | keys | .[]' "$work/called.yml")
    for input in $(JOB="$job" yq -r '.jobs[strenv(JOB)].with // {} | keys | .[]' "$wf"); do
      if ! grep -qx -- "$input" <<<"$declared"; then
        echo "::error file=${wf}::job ${job}: input ${input} is not declared by ${file}@${ref}"
        status=1
      fi
    done
    for input in $(yq -r '.on.workflow_call.inputs // {} | to_entries | .[] | select(.value.required == true and .value.default == null) | .key' "$work/called.yml"); do
      if ! JOB="$job" INPUT="$input" yq -e '.jobs[strenv(JOB)].with | has(strenv(INPUT))' "$wf" >/dev/null 2>&1; then
        echo "::error file=${wf}::job ${job}: required input ${input} of ${file}@${ref} is missing"
        status=1
      fi
    done
  done < <(yq -r '.jobs // {} | to_entries | .[] | select(.value.uses // "" | test("^kumi-labs/kumi-tools/")) | [.key, .value.uses] | @tsv' "$wf")
done

[ "$status" -ne 0 ] || echo "every kumi-tools reusable workflow reference resolves"
exit "$status"
