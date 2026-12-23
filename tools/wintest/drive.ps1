# A portable kit on a drive that can be taken out, in GitHub's tests (.github/workflows/ci.yml, after window.mjs): a virtual disk
# formatted exFAT stands in for a USB stick. It needs an administrator, which GitHub's runner is.
$ErrorActionPreference = 'Stop'
if (-not $env:CI) { throw "this makes a drive K: it's for GitHub's machines" }
$disk = Join-Path $env:RUNNER_TEMP 'stick.vhdx'
@"
create vdisk file="$disk" maximum=3000 type=expandable
attach vdisk
create partition primary
format fs=exfat label=STICK quick
assign letter=K
"@ | diskpart | Select-Object -Last 3
$kit = 'K:\My kit'
New-Item -ItemType Directory "$kit\www\hello" | Out-Null
Copy-Item dist\*.exe $kit
New-Item "$kit\portable.txt" | Out-Null
Set-Content -Encoding ascii "$kit\www\hello\index.php" '<?php echo "hello from a stick";'
# (as much of a WordPress as it takes to have a database)
New-Item -ItemType Directory "$kit\www\half\wp-includes" | Out-Null
Set-Content -Encoding ascii "$kit\www\half\wp-includes\version.php" '<?php $wp_version = "7.0";'
Set-Content -Encoding ascii "$kit\www\half\wp-config.php" '<?php define("DB_NAME", "wp_half");'
$own = "$kit\own.exe"
foreach ($tool in 'php 8.4', 'mariadb 11.8', 'mailpit', 'caddy') { & $own add @($tool -split ' ') | Select-Object -Last 1; if ($LASTEXITCODE) { throw "own add $tool" } }
& $own port caddy 8099; & $own port mariadb 3319
node tools/wintest/window.mjs --drive $kit
$code = $LASTEXITCODE
"select vdisk file=`"$disk`"", 'detach vdisk' | diskpart | Select-Object -Last 2
exit $code
