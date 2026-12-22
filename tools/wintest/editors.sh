# A try on GitHub's Windows machine (temporary): projects open in the editors a PC has, with their own versions.   editors.sh NEW-KIT OLD-KIT
set -u
export MSYS_NO_PATHCONV=1
N=$(cd "$1" && pwd); O=$(cd "$2" && pwd); mkdir -p pics
"$N/own.exe" version; "$O/own.exe" version
ls "$(cygpath -u "$LOCALAPPDATA")/Programs"; reg.exe query 'HKCU\Software\Classes\Applications\Code.exe\shell\open\command' /ve
"$N/own.exe" add php 8.4 | tail -1; "$N/own.exe" add php 8.3 | tail -1
for v in 8.4 8.3; do d=$(ls "$N/tools/php" | grep "^$v" | head -1); "$O/own.exe" add-local php "$d" "$(cygpath -w "$N/tools/php/$d")" | tail -1; done
settings='{"task.allowAutomaticTasks":"on","security.workspace.trust.enabled":false,"workbench.startupEditor":"none","telemetry.telemetryLevel":"off","update.mode":"none"}'
mkdir -p "$(cygpath -u "$APPDATA")/Code/User"; echo "$settings" > "$(cygpath -u "$APPDATA")/Code/User/settings.json"
project() { # KIT NAME PHP
  d="$1/www/$2"; mkdir -p "$d/.vscode"; printf 'php = "%s"\n' "$3" > "$d/own.toml"; echo '<?php echo 1;' > "$d/index.php"; echo one > "$d/one.txt"; echo two > "$d/two.txt"
  cat > "$d/.vscode/tasks.json" <<'J'
{"version":"2.0.0","tasks":[{"label":"seen","type":"shell","command":"php -r \"file_put_contents('seen.txt', PHP_VERSION);\"","runOptions":{"runOn":"folderOpen"},"options":{"shell":{"executable":"cmd.exe","args":["/d","/c"]}}}]}
J
}
seen() { for i in $(seq 90); do [ -s "$1/seen.txt" ] && { cat "$1/seen.txt"; echo; return; }; sleep 1; done; echo "nothing after 90 s"; }
go() { # KIT NAME: opens it and says which PHP the editor's own terminal has
  (cd "$1/www/$2" && "$1/own.exe" code) ; echo "  $2 -> PHP $(seen "$1/www/$2")"; }
stop() { powershell -NoProfile -Command "Get-Process Code -ErrorAction SilentlyContinue | Stop-Process -Force; Start-Sleep 3" ; }
echo "=== the PC's own VS Code, found by itself"
project "$N" one 8.3; project "$N" two 8.4
go "$N" one; go "$N" two
powershell -NoProfile -Command "Get-Process Code | Where-Object MainWindowTitle | Select-Object -ExpandProperty MainWindowTitle"; stop
echo "=== the same through v0.21.1, with VS Code in its kit"
"$O/own.exe" add vscode | tail -1
V=$(ls -d "$O"/tools/vscode/*/data | head -1); mkdir -p "$V/user-data/User"; echo "$settings" > "$V/user-data/User/settings.json"
project "$O" one 8.3; project "$O" two 8.4; go "$O" one; go "$O" two; stop
echo "=== and with VS Code in the kit, now"
"$N/own.exe" add vscode | tail -1
V=$(ls -d "$N"/tools/vscode/*/data | head -1); mkdir -p "$V/user-data/User"; echo "$settings" > "$V/user-data/User/settings.json"
project "$N" three 8.3; project "$N" four 8.4; go "$N" three; go "$N" four; stop
"$N/own.exe" remove vscode "$(ls "$N/tools/vscode" | grep '^[0-9]' | head -1)" 2>&1 | tail -1
echo "=== Notepad++"
npp() { # KIT EDITOR PICTURE
  python - "$(cygpath -m "$1/settings.json")" "$2" <<'P'
import json,sys
p=sys.argv[1]; d=json.load(open(p,encoding='utf-8')); d['editor']=sys.argv[2]; json.dump(d,open(p,'w',encoding='utf-8'))
P
  (cd "$1/www/one" && "$1/own.exe" code); sleep 8
  powershell -NoProfile -ExecutionPolicy Bypass -File tools/wintest/editors.ps1 "pics/$3.png"
  powershell -NoProfile -Command "Get-CimInstance Win32_Process -Filter \"Name='notepad++.exe'\" | Select-Object -ExpandProperty CommandLine; Get-Process notepad++ | Stop-Process -Force; Start-Sleep 2"
}
"$O/own.exe" add notepadpp | tail -1; npp "$O" notepadpp npp-before
npp "$N" pc-notepadpp npp-now
echo "=== the window"
