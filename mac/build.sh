#!/bin/sh
# Builds "OWN DevKit.app" for Macs with Apple silicon, and the zip a release
# has. Needs Go and Apple's command line tools, nothing else.
#   sh mac/build.sh [VERSION]
# With HELPERS=FOLDER, it takes the two Go programs (devkit and own, for
# darwin/arm64) from there.
set -eu
cd "$(dirname "$0")"
VERSION=${1:-0.0.0-dev}
APP="build/OWN DevKit.app"
ZIP="OWN-DevKit-$VERSION-mac-arm64.zip"
rm -rf ./build "./$ZIP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Helpers" "$APP/Contents/Resources"
if [ -n "${HELPERS:-}" ]; then
  cp "$HELPERS/devkit" "$HELPERS/own" "$APP/Contents/Helpers/"
else
  (cd .. && for c in devkit own; do
    CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "mac/$APP/Contents/Helpers/$c" "./cmd/$c"
  done)
fi
xcrun swiftc -O -swift-version 5 -target arm64-apple-macos14.0 -o "$APP/Contents/MacOS/OWN DevKit" DevKit.swift
# The program draws its own icon, so on an Intel Mac that takes a copy that runs there.
DRAW="$APP/Contents/MacOS/OWN DevKit"
if [ "$(uname -m)" != arm64 ]; then
  DRAW=build/draw
  xcrun swiftc -swift-version 5 -target x86_64-apple-macos14.0 -o "$DRAW" DevKit.swift
fi
"$DRAW" --make-icon build/icon.iconset
iconutil -c icns -o "$APP/Contents/Resources/icon.icns" build/icon.iconset
sed "s/@VERSION@/${VERSION%%-*}/g" Info.plist > "$APP/Contents/Info.plist"
plutil -lint -s "$APP/Contents/Info.plist"
cp ../LICENSE ../THIRD_PARTY_NOTICES.md "$APP/Contents/Resources/"
# Signed for this Mac only: there's no paid Apple certificate yet.
for f in "$APP/Contents/Helpers/devkit" "$APP/Contents/Helpers/own" "$APP"; do codesign --force --sign - "$f"; done
codesign --verify --deep --strict "$APP"
ditto -c -k --keepParent "$APP" "$ZIP"
echo "Built $(pwd)/$ZIP ($(stat -f %z "$ZIP") bytes)"
