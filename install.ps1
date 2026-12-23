# Installs OWN DevKit for this Windows user, with no admin rights:
#
#   irm https://github.com/zaimzamzuri/own-devkit/releases/latest/download/install.ps1 | iex
#
# It downloads the latest release, checks it against the release's SHA-256
# list, unpacks it into %LOCALAPPDATA%\Programs\OWN DevKit, adds a Start menu
# entry, and opens it.
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$repo = 'zaimzamzuri/own-devkit'
$headers = @{ 'User-Agent' = 'own-devkit-install' }
# the latest release's address says which one it is (GitHub's API answers only
# 60 questions an hour, for everyone at the same internet address)
$ask = [Net.WebRequest]::Create("https://github.com/$repo/releases/latest")
$ask.AllowAutoRedirect = $false
$ask.UserAgent = $headers['User-Agent']
$answer = $ask.GetResponse()
$at = $answer.Headers['Location']
$answer.Close()
if ($at -notmatch '/releases/tag/v([0-9]+\.[0-9]+\.[0-9]+)$') { throw "GitHub didn't say which release is the latest. Try again in a minute." }
$v = $Matches[1]
$files = "https://github.com/$repo/releases/download/v$v"
$zipName = "OWN-DevKit-$v-windows-x64.zip"
$tmp = Join-Path $env:TEMP "own-devkit-$v"
New-Item -ItemType Directory -Force $tmp | Out-Null
$zipPath = Join-Path $tmp $zipName
Write-Host "Downloading OWN DevKit $v"
Invoke-WebRequest "$files/$zipName" -OutFile $zipPath -UseBasicParsing -Headers $headers
$list = (Invoke-WebRequest "$files/SHA256SUMS" -UseBasicParsing -Headers $headers).Content
if ($list -is [byte[]]) { $list = [Text.Encoding]::UTF8.GetString($list) }
$want = ($list -split "`n" | Where-Object { $_ -match [regex]::Escape($zipName) } | Select-Object -First 1) -split '\s+' | Select-Object -First 1
$got = (Get-FileHash $zipPath -Algorithm SHA256).Hash.ToLower()
if (-not $want -or $got -ne $want.ToLower()) { throw "The download doesn't match the release's SHA-256 list, so it wasn't installed" }
$dest = Join-Path $env:LOCALAPPDATA 'Programs\OWN DevKit'
Expand-Archive $zipPath -DestinationPath "$tmp\new" -Force
New-Item -ItemType Directory -Force $dest | Out-Null
# an open one closes; what you run in it keeps running (and a portable one,
# elsewhere, stays open)
Get-Process 'OWN DevKit' -ErrorAction SilentlyContinue | Where-Object { $_.Path -and (Split-Path $_.Path) -eq $dest } | Stop-Process -Force
Start-Sleep -Milliseconds 500
foreach ($new in Get-ChildItem -LiteralPath "$tmp\new" -File) {
  # Windows won't replace a program that runs (own, in a terminal), but it
  # will rename it; OWN DevKit deletes the .old ones when it starts
  $at = Join-Path $dest $new.Name
  if (Test-Path -LiteralPath $at) {
    Remove-Item -LiteralPath "$at.old" -Force -ErrorAction SilentlyContinue
    Move-Item -LiteralPath $at "$at.old" -Force
  }
  Copy-Item -LiteralPath $new.FullName $at
}
Remove-Item $tmp -Recurse -Force
$lnk = Join-Path ([Environment]::GetFolderPath('Programs')) 'OWN DevKit.lnk'
$shell = New-Object -ComObject WScript.Shell
$s = $shell.CreateShortcut($lnk)
$s.TargetPath = Join-Path $dest 'OWN DevKit.exe'
$s.WorkingDirectory = $dest
$s.Description = 'Your web dev stack on Windows'
$s.Save()
Start-Process (Join-Path $dest 'OWN DevKit.exe')
Write-Host "OWN DevKit $v is installed in $dest, with a Start menu entry. It's opening now."
