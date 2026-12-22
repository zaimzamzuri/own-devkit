# A picture of Notepad++'s window (temporary, for editors.sh)
param([string]$File)
Add-Type -TypeDefinition @'
using System; using System.Runtime.InteropServices;
public static class W2 {
  public struct RECT { public int L, T, R, B; }
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h, IntPtr dc, uint f);
}
'@
Add-Type -AssemblyName System.Drawing
$p = Get-Process 'notepad++' -ErrorAction SilentlyContinue | Where-Object { $_.MainWindowHandle -ne 0 } | Select-Object -First 1
if (-not $p) { 'no window'; exit 0 }
"title: $($p.MainWindowTitle)"
$r = New-Object W2+RECT; [void][W2]::GetWindowRect($p.MainWindowHandle, [ref]$r)
$b = New-Object System.Drawing.Bitmap(($r.R - $r.L), ($r.B - $r.T)); $g = [System.Drawing.Graphics]::FromImage($b)
$dc = $g.GetHdc(); [void][W2]::PrintWindow($p.MainWindowHandle, $dc, 2); $g.ReleaseHdc($dc); $b.Save((Join-Path (Get-Location) $File))
