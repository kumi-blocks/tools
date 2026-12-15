#!/usr/bin/env bash
set -euo pipefail

: "${MODE:?release or dev}" "${REGISTRY:?}"
CHARTS_DIR="${CHARTS_DIR:-charts}"
out="${GITHUB_OUTPUT:-/dev/stdout}"
dist="${DIST:-$(mktemp -d)}"
short=$(git rev-parse --short=7 HEAD)

case "$MODE" in
  release)
    : "${VERSION:?}"
    base="v${PREVIOUS:-0.0.0}"
    ;;
  dev)
    base="${BASE:-HEAD^}"
    ;;
  *) echo "MODE must be release or dev" >&2; exit 2 ;;
esac

chart_names() {
  for c in "$CHARTS_DIR"/*/; do basename "$c"; done
}

file_deps() {
  yq -r '(.dependencies // [])[] | select(.repository | test("^file://")) | .repository | sub("^file://\.\./"; "")' "$CHARTS_DIR/$1/Chart.yaml"
}

changed=()
if git rev-parse --verify --quiet "${base}^{commit}" >/dev/null; then
  for name in $(chart_names); do
    git diff --quiet "$base" HEAD -- "$CHARTS_DIR/$name" || changed+=("$name")
  done
else
  echo "no ${base}: every chart is new"
  read -r -a changed <<<"$(chart_names | tr '\n' ' ')"
fi

grow=true
while $grow; do
  grow=false
  for name in $(chart_names); do
    [[ " ${changed[*]:-} " == *" ${name} "* ]] && continue
    for dep in $(file_deps "$name"); do
      if [[ " ${changed[*]:-} " == *" ${dep} "* ]]; then
        changed+=("$name")
        grow=true
        break
      fi
    done
  done
done

if [ "${#changed[@]}" -eq 0 ]; then
  echo "no chart changed since ${base}"
  echo "charts=" >>"$out"
  exit 0
fi

for name in "${changed[@]}"; do
  if [ "$MODE" = release ]; then
    v="$VERSION"
  else
    v="$(yq -r .version "$CHARTS_DIR/$name/Chart.yaml")-dev.${short}"
  fi
  V="$v" yq -i '.version = strenv(V)' "$CHARTS_DIR/$name/Chart.yaml"
done
for name in $(chart_names); do
  for dep in $(file_deps "$name"); do
    DEP="$dep" V="$(yq -r .version "$CHARTS_DIR/$dep/Chart.yaml")" \
      yq -i '(.dependencies[] | select(.repository == "file://../" + strenv(DEP)) | .version) = strenv(V)' "$CHARTS_DIR/$name/Chart.yaml"
  done
done

published=()
for name in "${changed[@]}"; do
  chart="$CHARTS_DIR/$name"
  v=$(yq -r .version "$chart/Chart.yaml")
  if yq -e '.dependencies | length > 0' "$chart/Chart.yaml" >/dev/null 2>&1; then
    helm dependency update --skip-refresh "$chart" >/dev/null
  fi
  if helm show chart "${REGISTRY}/${name}" --version "$v" >/dev/null 2>&1; then
    if [ "$MODE" = release ] && ! [ "$(git rev-parse --verify --quiet "refs/tags/${name}/v${v}^{commit}")" = "$(git rev-parse HEAD)" ]; then
      echo "::error::${name} ${v} is already published from another commit: release a higher version" >&2
      exit 1
    fi
    echo "${name} ${v} already published"
  else
    helm package "$chart" -d "$dist" >/dev/null
    if [ -n "${DRY_RUN:-}" ]; then
      echo "would push ${name} ${v}"
    else
      helm push "$dist/${name}-${v}.tgz" "$REGISTRY"
    fi
  fi
  published+=("${name}:${v}")
done

if [ "$MODE" = release ] && [ -n "${PUSH:-}" ]; then
  tags=()
  for name in "${changed[@]}"; do
    tag="${name}/v${VERSION}"
    git rev-parse --verify --quiet "refs/tags/${tag}" >/dev/null && continue
    git tag -a "$tag" -m "${name} ${VERSION}" HEAD
    tags+=("refs/tags/${tag}")
  done
  [ "${#tags[@]}" -eq 0 ] || git push --atomic origin "${tags[@]}"
fi

echo "charts=${published[*]}" >>"$out"
printf 'chart %s\n' "${published[@]}"
