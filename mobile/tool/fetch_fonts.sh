#!/usr/bin/env bash
# Downloads the brand fonts (SIL Open Font License 1.1) into assets/fonts/ and
# verifies pinned SHA-256 checksums. Fonts are not committed to the repository.
set -euo pipefail
cd "$(dirname "$0")/.."
dest=assets/fonts
mkdir -p "$dest"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

jakarta_rev=master
jakarta_base="https://raw.githubusercontent.com/tokotype/PlusJakartaSans/${jakarta_rev}/fonts/ttf"
jbm_zip="https://github.com/JetBrains/JetBrainsMono/releases/download/v2.304/JetBrainsMono-2.304.zip"

verify() { # file sha256 (macOS ships a sha256sum without --check, so compare the digest directly)
  local actual
  if command -v shasum >/dev/null 2>&1; then actual=$(shasum -a 256 "$1"); else actual=$(sha256sum "$1"); fi
  [ "${actual%% *}" = "$2" ] || { echo "checksum mismatch: $1" >&2; exit 1; }
}

for w in Regular:bd6276d4060e3b1ebc45047469e0bb86b08f301ba681cdf1ceb6245ea10478d2 \
         Medium:c77bab757d7402ec6d9341d5f7ddaafb2474e17026792697ba4624c7dc89caf7 \
         SemiBold:65dbcedb6596a41c30869729eb31cb57d1f5edfe365684314bba8a1994eaa4cb \
         Bold:5f5342ef76862b5b5365d1dff1a667629dfa484e388dd602552f647219c3870f \
         ExtraBold:7d60d21b5dec501c77437e80aabd539f1d7a7b0ac7d4ada361d4d42abc7c55ea; do
  name=${w%%:*}; sum=${w#*:}
  f="$dest/PlusJakartaSans-$name.ttf"
  if [ ! -f "$f" ]; then curl -fsSL -o "$f" "$jakarta_base/PlusJakartaSans-$name.ttf"; fi
  verify "$f" "$sum"
done

curl -fsSL -o "$tmp/jbm.zip" "$jbm_zip"
verify "$tmp/jbm.zip" 6f6376c6ed2960ea8a963cd7387ec9d76e3f629125bc33d1fdcd7eb7012f7bbf
for name in Regular Medium SemiBold Bold; do
  unzip -qjo "$tmp/jbm.zip" "fonts/ttf/JetBrainsMono-$name.ttf" -d "$dest"
done
echo "fonts ready in $dest"
