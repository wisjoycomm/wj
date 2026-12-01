#!/bin/sh
# Writes kit-history.txt: one hash per file that any released kit shipped.
usage() {
  cat <<'EOT'
Usage: .tools/release-new-wj-version/write-kit-history.sh [-h]

Writes kit-history.txt at the repo root: the hash of every file under kit/ in every
git tag and in HEAD (line endings as LF, sha256, first 16 hex digits), sorted.
wj init reads it to tell a kit file the user never edited (it gets the new version)
from one the user changed (it is merged). Run it before each release; the release
script does. Prints the number of hashes. Exit 0 = written.
EOT
}
set -eu
[ "${1:-}" = -h ] && { usage; exit 0; }
[ $# -eq 0 ] || { usage >&2; exit 2; }
cd "$(dirname "$0")/../.."
for ref in $(git tag) HEAD; do
  git ls-tree -r "$ref" -- kit | awk '{print $3}'
done | sort -u | while read -r blob; do
  git cat-file blob "$blob" | tr -d '\r' | sha256sum | cut -c1-16
done | sort -u > kit-history.txt
echo "kit-history.txt: $(wc -l < kit-history.txt | tr -d ' ') hashes"
