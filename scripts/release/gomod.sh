#!/usr/bin/env bash
# Checks the kumi-blocks requirements of every go.mod:
#   never a pseudo-version, in a require or a replace: release that module first and require its tag;
#   MODE=final (the Release PR into main, the default): never a pre-release such as a develop snapshot either;
#   a replace may point inside this repository (the libs modules find each other so), never outside it (../libs).
set -euo pipefail

MODE="${MODE:-final}"
root=$(cd "$(git rev-parse --show-toplevel)" && pwd -P)
pseudo='v[0-9]+\.[0-9]+\.[0-9]+-([0-9A-Za-z.]+\.)?[0-9]{14}-[0-9a-f]{12}'
prerelease='v[0-9]+\.[0-9]+\.[0-9]+-[0-9A-Za-z.-]+'

resolve_path() {
  python3 -c 'import os, sys; print(os.path.normpath(os.path.join(sys.argv[1], sys.argv[2])))' "$1" "$2"
}

list_kumi_requires() {
  go mod edit -json "$1" | jq -r '(.Require[]? | select(.Path | startswith("github.com/kumi-blocks/")) | "\(.Path) \(.Version)"),
    (.Replace[]? | select(.New.Version != null and (.New.Path | startswith("github.com/kumi-blocks/"))) | "\(.New.Path) \(.New.Version)")'
}

list_local_replaces() {
  go mod edit -json "$1" | jq -r '.Replace[]? | select(.New.Version == null) | .New.Path'
}

status=0
while IFS= read -r mod; do
  while read -r path version; do
    [ -n "$path" ] || continue
    if [[ $version =~ ^${pseudo}$ ]]; then
      echo "::error file=${mod}::${path} ${version}: release that module first and require its tag"
      status=1
    elif [ "$MODE" = final ] && [[ $version =~ ^${prerelease}$ ]]; then
      echo "::error file=${mod}::${path} ${version}: a release requires final versions, not snapshots"
      status=1
    fi
  done < <(list_kumi_requires "$mod")
  while IFS= read -r target; do
    [ -n "$target" ] || continue
    case "$(resolve_path "$root/$(dirname "$mod")" "$target")" in
      "$root" | "$root"/*) ;;
      *)
        echo "::error file=${mod}::replace => ${target} points outside the repository"
        status=1
        ;;
    esac
  done < <(list_local_replaces "$mod")
done < <(git ls-files '*go.mod' ':!:**/testdata/**')
[ "$status" -eq 0 ] && echo "go.mod: every kumi-blocks requirement is a released version (${MODE})"
exit "$status"
