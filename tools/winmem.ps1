# winmem.ps1: what LookyLook and the Edge parts that draw its window take on a real Windows, as Task Manager counts it.
# winmem.ps1 -Exe LookyLook.exe [-Name label] [-Flags "--browser-arguments"] [-Steps]
param([string]$Exe, [string]$Name = 'now', [string]$Flags = '', [switch]$Steps, [int]$Wait = 45)
Add-Type @'
using System; using System.Runtime.InteropServices;
public class W { [DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern IntPtr FindWindow(string c, string t);
[DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h, int n);
[DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint m, IntPtr w, IntPtr l); }
'@
function Tree {
  $all = Get-CimInstance Win32_Process | Select-Object ProcessId, ParentProcessId, Name, CommandLine, PrivatePageCount
  $ws = @{}; Get-CimInstance Win32_PerfRawData_PerfProc_Process | ForEach-Object { $ws[[int]$_.IDProcess] = $_.WorkingSetPrivate }
  $ids = @($all | Where-Object { $_.Name -eq 'LookyLook.exe' } | ForEach-Object { $_.ProcessId }); $n = 0
  while ($ids.Count -ne $n) { $n = $ids.Count; $ids = @($all | Where-Object { $ids -contains $_.ProcessId -or $ids -contains $_.ParentProcessId } | ForEach-Object { $_.ProcessId }) }
  $all | Where-Object { $ids -contains $_.ProcessId } | ForEach-Object {
    $kind = if ($_.CommandLine -match '--utility-sub-type=([\w.]+)') { $Matches[1] } elseif ($_.CommandLine -match '--type=([\w-]+)') { $Matches[1] } elseif ($_.Name -eq 'LookyLook.exe') { if ($_.CommandLine -match ' -window') { 'WINDOW' } else { 'RECORDER' } } else { $_.Name }
    [pscustomobject]@{ kind = $kind; mb = [math]::Round($ws[[int]$_.ProcessId] / 1MB, 1); commit = [math]::Round($_.PrivatePageCount / 1MB, 1); cmd = $_.CommandLine } }
}
function Report($when) {
  $t = Tree; $sum = ($t | Measure-Object mb -Sum).Sum; $rec = ($t | Where-Object kind -eq 'RECORDER' | Measure-Object mb -Sum).Sum
  "RESULT | $Name | $when | total $([math]::Round($sum,1)) | recorder $rec | window $([math]::Round($sum - $rec,1)) | " + (($t | Sort-Object mb -Descending | ForEach-Object { "$($_.kind) $($_.mb) ($($_.commit))" }) -join ', ')
}
$k = 'HKLM:\SOFTWARE\Policies\Microsoft\Edge\WebView2\AdditionalBrowserArguments'; Remove-Item $k -ErrorAction SilentlyContinue
if ($Flags) { New-Item $k -Force | Out-Null; New-ItemProperty $k -Name 'LookyLook.exe' -Value $Flags -Force | Out-Null }
$p = Start-Process $Exe -ArgumentList '-demo' -PassThru; $h = [IntPtr]::Zero
for ($i = 0; $i -lt 60 -and $h -eq [IntPtr]::Zero; $i++) { Start-Sleep 1; $h = [W]::FindWindow('LookyLookWindow47811', [NullString]::Value) }
"window $h after $i s"; Start-Sleep $Wait; Report 'open'
if ($Flags) { $b = Tree | Where-Object { $_.kind -eq 'msedgewebview2.exe' } | Select-Object -First 1; "flags seen: " + ($b.cmd -like "*$(($Flags -split ' ')[0])*") }
if ($Steps) {
  Start-Sleep 60; Report 'open a minute more'
  [void][W]::ShowWindow($h, 6); Start-Sleep 60; Report 'minimised for a minute'
  [void][W]::ShowWindow($h, 9); Start-Sleep 20; Report 'back again'
}
[void][W]::PostMessage($h, 0x10, [IntPtr]::Zero, [IntPtr]::Zero); Start-Sleep 25; Report 'closed'
Get-Process LookyLook, msedgewebview2 -ErrorAction SilentlyContinue | Stop-Process -Force; Start-Sleep 3
