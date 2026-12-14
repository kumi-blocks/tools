#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -ne 4 ]; then
  echo "usage: install-release.sh URL SHA256 BINARY DEST_DIR" >&2
  exit 2
fi
url="$1"
sum="$2"
binary="$3"
dest="$4"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

archive="$tmp/release.tar.gz"
curl -fsSL --retry 3 -o "$archive" "$url"

if command -v sha256sum >/dev/null 2>&1; then
  echo "$sum  $archive" | sha256sum -c --quiet -
else
  echo "$sum  $archive" | shasum -a 256 -c --quiet -
fi

tar -xzf "$archive" -C "$tmp" "$binary"
mkdir -p "$dest"
install -m 0755 "$tmp/$binary" "$dest/$binary"
