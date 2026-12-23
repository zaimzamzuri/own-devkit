# The window as Windows sees it, for window.mjs:
#   window.ps1 title       1 when its title bar is dark, 0 when light, "none" without a window
#   window.ps1 tell        tells every program that Windows' colours changed
#   window.ps1 close       closes it, as its X does
#   window.ps1 shot FILE   its picture, title bar included
#   window.ps1 what        what runs, when there's no window
#   window.ps1 from DIR    the programs that run from a folder
#   window.ps1 free DIR    "free" when no program has anything open on its drive (what Windows asks before it ejects one)
param([string]$Do, [string]$File)
Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class Win {
  public struct RECT { public int L, T, R, B; }
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern IntPtr FindWindowW(string c, string t);
  [DllImport("dwmapi.dll")] public static extern int DwmGetWindowAttribute(IntPtr h, int a, out int v, int n);
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h, IntPtr dc, uint f);
  [DllImport("user32.dll")] public static extern bool PostMessageW(IntPtr h, uint m, IntPtr w, IntPtr l);
  [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)] public static extern IntPtr CreateFileW(string n, uint a, uint s, IntPtr x, uint d, uint f, IntPtr t);
  [DllImport("kernel32.dll", SetLastError = true)] public static extern bool DeviceIoControl(IntPtr h, uint c, IntPtr i, uint il, IntPtr o, uint ol, out uint n, IntPtr v);
  [DllImport("kernel32.dll")] public static extern bool CloseHandle(IntPtr h);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern IntPtr SendMessageTimeoutW(IntPtr h, uint m, IntPtr w, string l, uint f, uint t, out IntPtr r);
}
'@
$none = [IntPtr]::Zero
if ($Do -eq 'tell') {
  $r = $none
  [void][Win]::SendMessageTimeoutW([IntPtr]0xffff, 0x1A, $none, 'ImmersiveColorSet', 2, 3000, [ref]$r)
  exit 0
}
if ($Do -eq 'what') {
  Get-Process | Where-Object { $_.ProcessName -match 'DevKit|webview' -or $_.MainWindowTitle } | Format-Table Id, ProcessName, SessionId, MainWindowTitle -AutoSize | Out-String -Width 200
  exit 0
}
if ($Do -eq 'from') {
  (Get-Process | Where-Object { $_.Path -and $_.Path.StartsWith($File, 'OrdinalIgnoreCase') } | ForEach-Object ProcessName) -join ' '
  exit 0
}
if ($Do -eq 'free') {
  $h = [Win]::CreateFileW('\\.\' + (Split-Path -Qualifier $File), 3221225472, 3, $none, 3, 0, $none)
  $n = 0
  if ([Win]::DeviceIoControl($h, 0x90018, $none, 0, $none, 0, [ref]$n, $none)) { 'free' } else { 'held (' + [Runtime.InteropServices.Marshal]::GetLastWin32Error() + ')' } # FSCTL_LOCK_VOLUME
  [void][Win]::CloseHandle($h)
  exit 0
}
$h = [Win]::FindWindowW([NullString]::Value, 'OWN DevKit') # ($null would be an empty name)
if ($h -eq $none) { 'none'; exit 0 }
switch ($Do) {
  'title' { $v = 0; [void][Win]::DwmGetWindowAttribute($h, 20, [ref]$v, 4); $v }
  'close' { [void][Win]::PostMessageW($h, 0x10, $none, $none) }
  'shot' {
    Add-Type -AssemblyName System.Drawing
    $r = New-Object Win+RECT
    [void][Win]::GetWindowRect($h, [ref]$r)
    $b = New-Object System.Drawing.Bitmap(($r.R - $r.L), ($r.B - $r.T))
    $g = [System.Drawing.Graphics]::FromImage($b)
    $dc = $g.GetHdc(); [void][Win]::PrintWindow($h, $dc, 2); $g.ReleaseHdc($dc)
    $b.Save($File)
  }
}
