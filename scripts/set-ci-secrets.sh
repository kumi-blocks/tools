#!/usr/bin/env bash
set -euo pipefail

ORG=kumi-blocks

id=${KUMI_APP_ID:-}
key=${KUMI_APP_KEY_FILE:-}
if [ -z "$id" ] || [ ! -r "$key" ]; then
  echo "KUMI_APP_ID and a readable KUMI_APP_KEY_FILE are both needed" >&2
  exit 1
fi

if [ -n "${DRY_RUN:-}" ]; then
  echo "would set KUMI_APP_ID in $ORG, visible to all repositories"
  echo "would set KUMI_APP_PRIVATE_KEY in $ORG from $key, visible to all repositories"
  exit 0
fi

printf '%s' "$id" | gh secret set KUMI_APP_ID --org "$ORG" --visibility all
gh secret set KUMI_APP_PRIVATE_KEY --org "$ORG" --visibility all <"$key"
echo "KUMI_APP_ID and KUMI_APP_PRIVATE_KEY set in $ORG"
