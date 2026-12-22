#!/bin/bash
# Puts what StaticPHP built (buildroot/) in one folder and packs it:
# php-VERSION-bN-mac-arm64.tar.gz, and in sources/ the sources of the
# libraries in it that are under the LGPL. Run by .github/workflows/
# php-mac.yml, from the folder ./spc craft ran in.
set -euxo pipefail
here=$(cd "$(dirname "$0")" && pwd)
v=$(buildroot/bin/php -r 'echo PHP_VERSION;')
n="php-$v-mac-arm64"
mkdir -p "$n/ext" "$n/licenses" sources
cp buildroot/bin/php buildroot/bin/php-fpm "$n/"
if [ -f buildroot/modules/xdebug.so ]; then cp buildroot/modules/xdebug.so "$n/ext/"; fi
ini=$(find source -maxdepth 2 -name php.ini-development)
cp "${ini%%$'\n'*}" "$n/"
cp -R buildroot/license/. "$n/licenses/"
{
  echo "PHP $v for Macs with Apple silicon, built for OWN DevKit (https://github.com/$GITHUB_REPOSITORY)."
  echo
  echo "How:  https://github.com/$GITHUB_REPOSITORY/blob/$GITHUB_SHA/.github/workflows/php-mac.yml"
  echo "      with StaticPHP $SPC (https://github.com/crazywhalecc/static-php-cli)"
  echo "From:"
  buildroot/bin/php "$here/sources.php" downloads sources "$LGPL"
  echo
  echo "The sources of the parts under the LGPL ($LGPL) are on the release this file came from."
} > "$n/BUILT.txt"
cat "$n/BUILT.txt"
# every part comes with its licence: StaticPHP doesn't find its own copies of
# these, so they come from their sources
for x in bzip2:LICENSE gmp:COPYING.LESSERv3 icu:LICENSE postgresql:COPYRIGHT zlib:LICENSE; do
  l="$n/licenses/${x%%:*}_LICENSE.txt"
  [ -s "$l" ] || cp "source/${x%%:*}/${x#*:}" "$l"
done
echo 'SQLite is in the public domain: https://www.sqlite.org/copyright.html' > "$n/licenses/sqlite_LICENSE.txt"
for x in $(sed -n '/^From:/,/^$/p' "$n/BUILT.txt" | awk '/^  /{print $1}'); do
  [ -s "$n/licenses/${x}_LICENSE.txt" ] || { echo "no licence text for $x"; exit 1; }
done
ls -la sources "$n/licenses"
for f in "$n/php" "$n/php-fpm" "$n"/ext/*.so; do
  if [ -f "$f" ]; then codesign --force --sign - "$f"; fi
done
# the same version may be built again (a new OpenSSL, say): bNUMBER says which build it is
f="php-$v-b$GITHUB_RUN_NUMBER-mac-arm64.tar.gz"
tar -czf "$f" "$n"
shasum -a 256 "$f" | tee "$f.sha256"
ls -la "$n" "$n/ext" "$f"
