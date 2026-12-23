#!/bin/bash
# Tries a packed PHP the way OWN DevKit uses it: unpacked in a folder with a
# space in its name, needing nothing but macOS, with PHP-FPM answering a
# web server's question and Xdebug loaded in both.
#   try.sh php-VERSION-bN-mac-arm64.tar.gz
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
t=$(mktemp -d "/tmp/own php XXXX")
trap 'kill "${fpm:-}" 2>/dev/null || true; rm -rf "$t"' EXIT
tar -xzf "$1" -C "$t"
b=$(echo "$t"/php-*)
v=$("$b/php" -r 'echo PHP_VERSION;')
bad=0
for f in "$b/php" "$b/php-fpm" "$b"/ext/*.so; do
  [ -f "$f" ] || continue
  codesign --verify --strict "$f"
  more=$(otool -L "$f" | tail -n +2 | awk '{print $1}' | grep -vE '^(/usr/lib/|/System/)' || true)
  if [ -n "$more" ]; then echo "$(basename "$f") needs $more"; bad=1; fi
  # a function only newer systems have would crash PHP on an older one; the
  # three left out are asked for first, and only used where they're there
  more=$(nm -mu "$f" 2>/dev/null | grep 'weak external' | grep -vE ' (__Z.*|__availability_version_check|_dispatch_once_f|_voucher_mach_msg_set) ' | tr '\n' ' ' || true)
  if [ -n "$more" ]; then echo "$(basename "$f") may miss $more"; bad=1; fi
  echo "$(basename "$f"): $(vtool -show-build "$f" | grep -E 'minos|sdk' | tr -s ' \n' ' ')"
done
[ $bad = 0 ]

"$b/php" -v
"$b/php" -m | tr '\n' ' '; echo
# (the kit gives PHP its own list of certificate authorities; here, the Mac's)
"$b/php" -d openssl.cafile=/etc/ssl/cert.pem -d curl.cainfo=/etc/ssl/cert.pem "$here/try.php"

x=()
if [ -f "$b/ext/xdebug.so" ]; then
  x=(-d "zend_extension=$b/ext/xdebug.so" -d xdebug.mode=develop)
  "$b/php" "${x[@]}" -v | grep -i 'with xdebug'
fi
printf '[global]\nerror_log = /dev/stderr\ndaemonize = no\n[www]\nlisten = 127.0.0.1:9123\npm = static\npm.max_children = 2\n' > "$t/fpm.conf"
"$b/php-fpm" -t -y "$t/fpm.conf"
"$b/php-fpm" -y "$t/fpm.conf" ${x[@]+"${x[@]}"} &
fpm=$!
sleep 2
"$b/php" "$here/try.php" ask 9123 "$here/try.php" | tee "$t/said"
grep -q "hello from fpm-fcgi $v" "$t/said"
if [ -f "$b/ext/xdebug.so" ]; then grep -q 'xdebug 3' "$t/said"; fi
echo "PHP $v works."
