#!/usr/bin/env bash
set -euo pipefail

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

if ! git rev-parse --git-dir >/dev/null 2>&1; then
  echo "api-breaking: not a git repository" >&2
  exit 1
fi
prefix="$(git rev-parse --show-prefix)"
toplevel="$(git rev-parse --show-toplevel)"
base="${BREAKING_BASE:-$(git describe --tags --abbrev=0 --match "${API_RELEASE_TAG}" 2>/dev/null || echo HEAD)}"

if ! sha="$(git rev-parse --verify --quiet "${base}^{commit}")"; then
  if [ -n "${BREAKING_BASE:-}" ]; then
    echo "api-breaking: unknown base ${base}" >&2
    exit 1
  fi
  echo "api-breaking: repository has no commit yet, nothing to compare against"
  exit 0
fi

echo "api-breaking: comparing against ${base} (${sha:0:12})"
status=0

if [ -n "${API_PROTO_DIR}" ] && git cat-file -e "${sha}:${prefix}${API_PROTO_DIR}" 2>/dev/null; then
  if [ -d "${API_PROTO_DIR}" ]; then
    buf breaking "${API_PROTO_DIR}" --config "${API_CONFIG}/buf.yaml" \
      --against "${toplevel}/.git#ref=${sha},subdir=${prefix}${API_PROTO_DIR}" || status=1
  else
    echo "${API_PROTO_DIR}: API definition removed"
    status=1
  fi
fi

while IFS= read -r spec; do
  spec="${spec#"${prefix}"}"
  if [ ! -f "$spec" ]; then
    echo "${spec}: API definition removed"
    status=1
    continue
  fi
  git show "${sha}:${prefix}${spec}" >"$tmp/base.yaml"
  "${API_BIN}/oasdiff" breaking "$tmp/base.yaml" "$spec" --fail-on ERR || status=1
done < <(git ls-tree -r --name-only "$sha" -- "${prefix}${API_OPENAPI_DIR}/" | grep '\.yaml$' || true)

if [ -n "${API_ERRORS}" ] && git cat-file -e "${sha}:${prefix}${API_ERRORS}" 2>/dev/null; then
  if [ -f "${API_ERRORS}" ]; then
    git show "${sha}:${prefix}${API_ERRORS}" >"$tmp/errors.yaml"
    "${ERRGEN}" -catalog "${API_ERRORS}" -against "$tmp/errors.yaml" || status=1
  else
    echo "${API_ERRORS}: error catalog removed"
    status=1
  fi
fi

if [ "$status" -ne 0 ]; then
  echo "api-breaking: incompatible changes found" >&2
  exit 1
fi
echo "api-breaking: no incompatible changes against ${base}"
