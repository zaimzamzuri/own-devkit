#!/bin/bash
# Puts the files in out/ on one of the releases that carry this repository's
# own builds for Macs, made on first use. A file that's there stays as it is.
#   publish.sh TAG TITLE NOTES
set -euo pipefail
tag=$1
gh release view "$tag" > /dev/null 2>&1 ||
  gh release create "$tag" --prerelease --latest=false --target "$GITHUB_SHA" --title "$2" --notes "$3"
have=$(gh release view "$tag" --json assets --jq '.assets[].name')
for f in out/*; do
  if grep -qxF "$(basename "$f")" <<< "$have"; then echo "$(basename "$f") is there already"; continue; fi
  gh release upload "$tag" "$f"
  echo "$(basename "$f") added"
done
latest=$(gh api "repos/$GH_REPO/releases/latest" --jq .tag_name)
case "$latest" in
  v*) echo "The latest release is still $latest." ;;
  *) echo "::error::The latest release is now $latest."; exit 1 ;;
esac
