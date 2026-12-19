#!/usr/bin/env bash
# Moves every module of the libs repository that go.mod requires to one version, a snapshot or a final, and tidies.
# Run it at the root of a service: scripts/release/libs-bump.sh v0.1.0-snapshot.3
set -euo pipefail

version="${1:?usage: libs-bump.sh vX.Y.Z[-snapshot.N]}"
prefix="${LIBS_PREFIX:-github.com/kumi-blocks/libs/}"
[[ "$version" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-snapshot\.[1-9][0-9]*)?$ ]] ||
  { echo "::error::${version} is neither vX.Y.Z nor vX.Y.Z-snapshot.N" >&2; exit 1; }

modules=$(go mod edit -json | jq -r --arg p "$prefix" '.Require[]?.Path | select(startswith($p))')
[ -n "$modules" ] || { echo "go.mod requires no module under ${prefix}"; exit 0; }
for module in $modules; do
  go mod edit -droprequire="$module" -dropreplace="$module"
done
args=()
for module in $modules; do args+=("${module}@${version}"); done
GOWORK=off go get "${args[@]}"
GOWORK=off go mod tidy
echo "libs at ${version}: $(wc -w <<<"$modules" | tr -d ' ') modules"
