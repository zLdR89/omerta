#!/bin/sh
# Prints the GitHub release notes of a version from CHANGELOG.md: upgrade note, "### Highlights"
# and a link to the details. Usage: scripts/release-notes.sh v0.5.0
set -eu
version="${1#v}"
file="$(dirname "$0")/../CHANGELOG.md"
repo="https://github.com/zLdR89/omerta"

section="$(awk -v head="## [$version]" '
  index($0, "## [") == 1 || /^\[[^]]*\]: / { on = (index($0, head) == 1); next }
  on' "$file")"
highlights="$(printf '%s\n' "$section" | awk '/^### /{ on = ($0 == "### Highlights"); next } on && NF')"
if [ -z "$highlights" ]; then
  echo "CHANGELOG.md has no '### Highlights' for $version" >&2
  exit 1
fi
upgrade="$(printf '%s\n' "$section" | awk '/^### /{ exit } /^> /')"
previous="$(awk -v head="## [$version]" '
  found && index($0, "## [") == 1 { split($0, p, /[][]/); print p[2]; exit }
  index($0, head) == 1 { found = 1 }' "$file")"

[ -z "$upgrade" ] || printf '%s\n\n' "$upgrade"
printf '## Highlights\n\n%s\n\n' "$highlights"
printf '**Details:** [Changelog](%s/blob/v%s/CHANGELOG.md)' "$repo" "$version"
[ -z "$previous" ] || printf ' · [All changes since v%s](%s/compare/v%s...v%s)' "$previous" "$repo" "$previous" "$version"
printf '\n'
