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
$rel = Invoke-RestMethod "https://api.github.com/repos/$repo/releases/latest" -Headers $headers
$v = $rel.tag_name.TrimStart('v')
$zipName = "OWN-DevKit-$v-windows-x64.zip"
$zip = $rel.assets | Where-Object { $_.name -eq $zipName }
$sums = $rel.assets | Where-Object { $_.name -eq 'SHA256SUMS' }
if (-not $zip -or -not $sums) { throw "Release $v has no $zipName or SHA256SUMS" }
$tmp = Join-Path $env:TEMP "own-devkit-$v"
New-Item -ItemType Directory -Force $tmp | Out-Null
$zipPath = Join-Path $tmp $zipName
Write-Host "Downloading OWN DevKit $v"
Invoke-WebRequest $zip.browser_download_url -OutFile $zipPath -UseBasicParsing -Headers $headers
$list = (Invoke-WebRequest $sums.browser_download_url -UseBasicParsing -Headers $headers).Content
if ($list -is [byte[]]) { $list = [Text.Encoding]::UTF8.GetString($list) }
$want = ($list -split "`n" | Where-Object { $_ -match [regex]::Escape($zipName) } | Select-Object -First 1) -split '\s+' | Select-Object -First 1
$got = (Get-FileHash $zipPath -Algorithm SHA256).Hash.ToLower()
if (-not $want -or $got -ne $want.ToLower()) { throw "The download doesn't match the release's SHA-256 list, so it wasn't installed" }
$dest = Join-Path $env:LOCALAPPDATA 'Programs\OWN DevKit'
Get-Process 'OWN DevKit' -ErrorAction SilentlyContinue | Stop-Process -Force
Start-Sleep -Milliseconds 500
Expand-Archive $zipPath -DestinationPath $dest -Force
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
