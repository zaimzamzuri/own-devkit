#!/bin/bash
# Publishes a release from out/ (run by .github/workflows/release.yml): with
# the Mac app when it's there. When the release is out already, without its
# Mac app, that's added. Fails when the release still has no Mac app.
#   release.sh v0.22.0
set -euo pipefail
tag=$1 v=${1#v}
zip="OWN-DevKit-$v-mac-arm64.zip"
none() { echo "::error::$tag is out without its Mac app. If GitHub had no Mac free, this run is tried again by itself. Otherwise: run the Release workflow by hand, with $tag."; exit 1; }

if ! gh release view "$tag" > /dev/null 2>&1; then
  test -f "out/OWN-DevKit-$v-windows-x64.zip"
  (cd out && sha256sum -- * > ../sums && mv ../sums SHA256SUMS && cat SHA256SUMS)
  awk -v v="## $tag " 'index($0, v) == 1 {on=1; next} /^## v/ {on=0} on' CHANGELOG.md > notes.md
  test -s notes.md || echo "OWN DevKit $v" > notes.md
  gh release create "$tag" out/* --verify-tag --title "OWN DevKit $v" --notes-file notes.md
  [ -f "out/$zip" ] || none
  exit 0
fi

if gh release view "$tag" --json assets --jq '.assets[].name' | grep -qxF "$zip"; then echo "$tag has its Mac app."; exit 0; fi
[ -f "out/$zip" ] || none
gh release download "$tag" -p SHA256SUMS -D .
{ grep -v " $zip\$" SHA256SUMS || true; (cd out && sha256sum "$zip"); } > sums
mv sums SHA256SUMS
cat SHA256SUMS
# the app first: once the list names it, it's there
gh release upload "$tag" "out/$zip"
gh release upload "$tag" SHA256SUMS --clobber
echo "$tag has its Mac app now."
