#!/usr/bin/env bash
set -euo pipefail

ORG=kumi-blocks
SERVICES=(core-kura edge-torii platform-hashira platform-kagi platform-nagare)
LIBS=(kumi-auth kumi-core kumi-events kumi-runtime kumi-store kumi-tenancy kumi-testkit kumi-java-parent)
PLATFORM=(kumi-tools kumi-helm kumi-api-docs)

ALL=("${SERVICES[@]}" "${LIBS[@]}" "${PLATFORM[@]}")
GITOPS_WRITERS=("${SERVICES[@]}" kumi-tools)
PACKAGE_READERS=(kumi-auth kumi-core kumi-events kumi-runtime kumi-store kumi-tenancy kumi-testkit platform-kagi kumi-tools)

login=$(gh api user -q .login)
if [ "$login" != l-furquim ]; then
  echo "gh is logged in as $login; run as l-furquim" >&2
  exit 1
fi

set_value() {
  local repo=$1 name=$2 value=$3
  if [ -n "${DRY_RUN:-}" ]; then
    echo "would set $name in $ORG/$repo"
    return
  fi
  printf '%s' "$value" | gh secret set "$name" --repo "$ORG/$repo"
}

set_file() {
  local repo=$1 name=$2 file=$3
  if [ -n "${DRY_RUN:-}" ]; then
    echo "would set $name in $ORG/$repo from $file"
    return
  fi
  gh secret set "$name" --repo "$ORG/$repo" <"$file"
}

app_group() {
  local prefix=$1
  shift
  local id_var="${prefix}_ID" key_var="${prefix}_KEY_FILE"
  local id=${!id_var:-} key=${!key_var:-}
  if [ -z "$id" ] && [ -z "$key" ]; then
    return
  fi
  if [ -z "$id" ] || [ ! -r "$key" ]; then
    echo "$id_var and a readable $key_var are both needed" >&2
    exit 1
  fi
  for repo in "$@"; do
    set_value "$repo" "${prefix}_ID" "$id"
    set_file "$repo" "${prefix}_PRIVATE_KEY" "$key"
  done
  echo "$prefix: $# repositories"
}

app_group KUMI_CI_APP "${ALL[@]}"
app_group KUMI_RELEASE_APP "${ALL[@]}"
app_group KUMI_GITOPS_APP "${GITOPS_WRITERS[@]}"

if [ -n "${KUMI_PACKAGES_TOKEN:-}" ]; then
  for repo in "${PACKAGE_READERS[@]}"; do
    set_value "$repo" KUMI_PACKAGES_TOKEN "$KUMI_PACKAGES_TOKEN"
  done
  echo "KUMI_PACKAGES_TOKEN: ${#PACKAGE_READERS[@]} repositories"
fi
