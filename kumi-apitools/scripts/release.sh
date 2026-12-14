#!/usr/bin/env bash
set -euo pipefail

version="${1#v}"
if ! [[ "$version" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "api-release: VERSION must be SemVer X.Y.Z, got ${1}" >&2
  exit 2
fi
major="${BASH_REMATCH[1]}"
prefix="$(git rev-parse --show-prefix 2>/dev/null || true)"

tags=("v${version}")
module=""
if [ -n "${API_GO_DIR}" ]; then
  module="$(sed -n 's/^module //p' "${API_GO_DIR}/go.mod")"
  if [ "$major" -ge 2 ] && [[ "$module" != */v"${major}" ]]; then
    echo "api-release: v${major} needs module ${module}/v${major} in ${API_GO_DIR}/go.mod" >&2
    exit 1
  fi
  tags+=("${prefix}${API_GO_DIR}/v${version}")
fi
for tag in "${tags[@]}"; do
  if git rev-parse --verify --quiet "refs/tags/${tag}" >/dev/null; then
    echo "api-release: tag ${tag} already exists" >&2
    exit 1
  fi
done

if commit="$(git rev-parse --verify --quiet HEAD)"; then
  target="${commit:0:12}"
else
  target="<no commit yet>"
fi

echo "release v${version} at ${target} (dry run, nothing created):"
echo "  v${version}    service release: binary, contract, Java client"
if [ -n "$module" ]; then
  echo "  ${prefix}${API_GO_DIR}/v${version}    Go version of ${module}"
fi
echo
echo "to create them:"
echo "  git tag -a v${version} -m \"v${version}\" HEAD"
if [ -n "$module" ]; then
  echo "  git tag ${prefix}${API_GO_DIR}/v${version} HEAD"
fi
if [ -n "${API_JAVA_POM}" ]; then
  echo "  mvn -f ${API_JAVA_POM} versions:set -DnewVersion=${version} && mvn -f ${API_JAVA_POM} deploy"
fi
if [ -n "${API_BLOCK}" ]; then
  echo "then open the docs PR:"
  echo "  make -C kumi-api-docs bump BLOCK=${API_BLOCK} VERSION=${version}"
fi
