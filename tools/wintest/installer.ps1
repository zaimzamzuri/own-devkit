# Installs the latest release with install.ps1 for real, then again over the
# open one while its own runs. For a machine that's thrown away: it changes
# the account it runs in.   powershell -File tools\wintest\installer.ps1   (and with pwsh)
$ErrorActionPreference = 'Stop'
$to = Join-Path $env:LOCALAPPDATA 'Programs\OWN DevKit'
$own = Join-Path $to 'own.exe'
$link = Join-Path ([Environment]::GetFolderPath('Programs')) 'OWN DevKit.lnk'
$text = Get-Content -Raw (Join-Path $PSScriptRoot '..\..\install.ps1')
"PowerShell $($PSVersionTable.PSVersion)"
function Test-Installed($what) {
  $said = & $own version
  if ($said -notmatch '^OWN DevKit \d+\.\d+\.\d+$') { throw "${what}: own says '$said'" }
  if (-not (Test-Path $link)) { throw "${what}: nothing in the Start menu" }
  for ($i = 0; $i -lt 40 -and -not (Get-Process 'OWN DevKit' -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq "$to\OWN DevKit.exe" }); $i++) { Start-Sleep -Milliseconds 500 }
  if ($i -eq 40) { throw "${what}: it didn't open" }
  "ok: ${what}: $said"
}
Invoke-Expression $text
Test-Installed 'installed'
$busy = Start-Process $own -ArgumentList 'run', 'ping', '-n', '60', '127.0.0.1' -PassThru -WindowStyle Hidden
Start-Sleep 2
Invoke-Expression $text
Test-Installed 'installed over an open one'
if ($busy.HasExited) { throw 'the own that ran was ended' }
'ok: the own that ran goes on'
Get-Process 'OWN DevKit', 'own', 'ping' -ErrorAction SilentlyContinue | Stop-Process -Force
Start-Sleep 2
Remove-Item -LiteralPath $to -Recurse -Force
Remove-Item -LiteralPath $link
