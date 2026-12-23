#!/bin/bash
# Publishes a release from out/ (run by .github/workflows/release.yml): with
# the Mac app when it's there. When the release is out already, without its
# Mac app, that's added. Run again after a try that broke off, it finishes
# what's left: a file that's out is never replaced, and the SHA-256 list
# names every file as GitHub has it. Fails when the release still has no Mac
# app.
#   release.sh v0.22.0
set -euo pipefail
tag=$1 v=${1#v}
zip="OWN-DevKit-$v-mac-arm64.zip"
none() { echo "::error::$tag is out without its Mac app. If GitHub had no Mac free, this run is tried again by itself. Otherwise: run the Release workflow by hand, with $tag."; exit 1; }

try() { # a command, a few times: GitHub's uploads fail now and then
  local n
  for n in 1 2 3 4 5; do
    "$@" && return
    [ "$n" = 5 ] || sleep $((n * ${WAIT:-5}))
  done
  return 1
}

# every file of the release but the list itself, as sha256sum prints them
# (GitHub works the SHA-256 out itself); an upload that broke off has none
files() {
  gh api "repos/$GH_REPO/releases/tags/$tag" --jq '.assets[] | select(.state == "uploaded" and .name != "SHA256SUMS") | "\(.digest // "" | ltrimstr("sha256:"))  \(.name)"' |
    grep -E '^[0-9a-f]{64}  ' | LC_ALL=C sort -k 2
}

# a draft is what's left of a try that broke off before it was out
if [ "$(gh release view "$tag" --json isDraft --jq .isDraft 2> /dev/null || true)" = true ]; then gh release delete "$tag" --yes; fi

if ! gh release view "$tag" > /dev/null 2>&1; then
  test -f "out/OWN-DevKit-$v-windows-x64.zip"
  (cd out && sha256sum -- * > ../sums && mv ../sums SHA256SUMS && cat SHA256SUMS)
  awk -v v="## $tag " 'index($0, v) == 1 {on=1; next} /^## v/ {on=0} on' CHANGELOG.md > notes.md
  test -s notes.md || echo "OWN DevKit $v" > notes.md
  gh release create "$tag" out/* --verify-tag --title "OWN DevKit $v" --notes-file notes.md
  [ -f "out/$zip" ] || none
  exit 0
fi

# the app first: once the list names it, it's there
has() { files > sums && grep -q "  $zip\$" sums; }
if ! has; then
  [ -f "out/$zip" ] || none
  try gh release upload "$tag" "out/$zip" --clobber
  try has
  if ! grep -qxF "$(sha256sum "out/$zip" | cut -d ' ' -f 1)  $zip" sums; then echo "::error::$zip arrived at GitHub damaged: run this again."; gh release delete-asset "$tag" "$zip" --yes; exit 1; fi
fi
now=$(gh release download "$tag" -p SHA256SUMS -O - 2> /dev/null | tr -d '\r' | sed 's/ \*/  /' | LC_ALL=C sort -k 2 || true)
if [ "$now" != "$(cat sums)" ]; then
  mv sums SHA256SUMS
  cat SHA256SUMS
  try gh release upload "$tag" SHA256SUMS --clobber
fi
echo "$tag has its Mac app, and it's in the SHA-256 list."
