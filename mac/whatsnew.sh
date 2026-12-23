#!/bin/bash
# What this repository's own builds for Macs lack: the versions of PHP or
# MariaDB that are out, but not on the php-mac or mariadb-mac release yet.
# Prints them as a GitHub Actions matrix (a JSON array). Needs gh, jq, curl.
#   whatsnew.sh php        PHP's lines (LINES_OF_PHP='8.6 8.5'), from php.net
#   whatsnew.sh mariadb    MariaDB's newest two long-term lines, from
#                          mariadb.org, with each source's SHA-256
# With ALL=1, those that are there too.
set -euo pipefail
tool=$1
if ! have=$(gh release view "$tool-mac" --json assets --jq '.assets[].name' 2> /tmp/why); then
  grep -q 'release not found' /tmp/why || { cat /tmp/why >&2; exit 1; }
  have=
fi
get() { curl -fsSL --retry 5 --retry-all-errors "$1"; }
missing() { [ "${ALL:-}" = 1 ] || ! grep -qE "^$tool-${1//./\\.}-b[0-9]+-mac-arm64\.tar\.gz$" <<< "$have"; }
out='[]'
add() { out=$(jq -c --argjson x "$1" '. + [$x]' <<< "$out"); }

case "$tool" in
  php)
    for l in ${LINES_OF_PHP:?}; do
      v=$(get "https://www.php.net/releases/index.php?json&version=$l" | jq -r '.version // empty')
      case "$v" in "$l".*) ;; *) echo "php.net has no version of PHP $l: $v" >&2; exit 1 ;; esac
      if missing "$v"; then add "{\"php\": \"$l\", \"version\": \"$v\"}"; fi
    done ;;
  mariadb)
    api=https://downloads.mariadb.org/rest-api/mariadb
    for l in $(get "$api/" | jq -r '[.major_releases[] | select(.release_status == "Stable" and (.release_support_type | startswith("Long Term")))][:2][].release_id'); do
      x=$(get "$api/$l/latest/" | jq -c '.releases | to_entries[0] | {version: .key, sha256: (.value.files[] | select(.file_name | test("^mariadb-[0-9.]+\\.tar\\.gz$")) | .checksum.sha256sum)}')
      v=$(jq -r .version <<< "$x")
      jq -e --arg l "$l." '(.version | startswith($l)) and (.sha256 | test("^[0-9a-f]{64}$"))' <<< "$x" > /dev/null || { echo "mariadb.org has no source of MariaDB $l: $x" >&2; exit 1; }
      if missing "$v"; then add "$x"; fi
    done
    [ "${v:-}" ] || { echo "mariadb.org lists no long-term line" >&2; exit 1; } ;;
  *) echo "php or mariadb?" >&2; exit 1 ;;
esac
echo "$out"
