param([string]$Exe, [string]$Name, [string]$ArgsText = "", [string]$Low = "", [string]$Wie = "")
$ErrorActionPreference = "Stop"
Add-Type -TypeDefinition @"
using System; using System.Runtime.InteropServices;
public class MW { [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h, int c);
[DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern IntPtr FindWindow(string c, string t);
[DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint m, IntPtr w, IntPtr l);
[DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr h); }
"@
$d = Join-Path $env:RUNNER_TEMP ("ram-" + [Guid]::NewGuid().ToString("N").Substring(0,6)); New-Item -ItemType Directory -Force $d,"$d\l" | Out-Null
Copy-Item $Exe "$d\W.exe"
$psi = New-Object System.Diagnostics.ProcessStartInfo; $psi.FileName="$d\W.exe"; $psi.WorkingDirectory=$d; $psi.UseShellExecute=$false
$e=$psi.EnvironmentVariables; $e["LOCALAPPDATA"]="$d\l"; $e["WINGVOX_STARTTEST"]="1"; $e["GALAXY_SPAR_SPIEL_LAEUFT"]="0"; $e["WINGVOX_TESTARGS"]=$ArgsText; $e["WINGVOX_TESTLOW"]=$Low
$p=[System.Diagnostics.Process]::Start($psi); Write-Host "RAM| gestartet $(Get-Date -f T)"
function Miss($wann) {
  $alle = Get-CimInstance Win32_Process | Select-Object ProcessId,ParentProcessId,Name,CommandLine
  $ids=@($p.Id); do { $n=$ids.Count; $ids=@($ids + @($alle | ? { $ids -contains $_.ParentProcessId -and $ids -notcontains $_.ProcessId } | % { $_.ProcessId })) } while ($ids.Count -gt $n)
  $perf = Get-CimInstance Win32_PerfRawData_PerfProc_Process | ? { $ids -contains $_.IDProcess }
  $sum=0; $priv=0; $teile=@()
  foreach ($x in $perf) { $c=($alle | ? ProcessId -eq $x.IDProcess); $t="$($c.Name)"; if ($c.CommandLine -match '--type=(\S+)') { $t=$Matches[1]; if ($c.CommandLine -match 'utility-sub-type=(\S+?)\.') {$t="util-"+$Matches[1]} }
    $m=[math]::Round($x.WorkingSetPrivate/1MB,1); $sum+=$m; $priv+=$x.PrivateBytes/1MB; $teile+="$t=$m" }
  Write-Host ("RAM| {0} | {1} | {2:N0} MB (zugesagt {3:N0}) | {4}" -f $Name,$wann,$sum,$priv,($teile -join " "))
}
$log="$d\l\WingVox\startup.log"
function Warte($muster,$anzahl,$sek) { $b=(Get-Date).AddSeconds($sek); while ((Get-Date) -lt $b) { if ((Test-Path $log) -and ([regex]::Matches((Get-Content $log -Raw),$muster).Count -ge $anzahl)) { return $true }; Start-Sleep -Milliseconds 200 }; return $false }
if (-not (Warte "Oberflaeche verbunden" 1 60)) { Write-Host "RAM| $Name | FEHLT Verbindung"; Get-Content $log | select -Last 20; $p.Kill(); exit 0 }
Start-Sleep 12; Miss "offen"
if ($Wie -eq "min") {
  $h=[MW]::FindWindow("WingvoxFenster",[NullString]::Value)
  foreach ($i in 1..2) {
    [void][MW]::ShowWindow($h,6); $ok=Warte "Anzeige entladen" $i 45; Start-Sleep 3; Miss "minimiert $i entladen=$ok"
    $sw=[System.Diagnostics.Stopwatch]::StartNew(); [void][MW]::ShowWindow($h,9); $ok=Warte "Oberflaeche verbunden" ($i+1) 40; Write-Host "RAM| $Name | wieder da=$ok nach $($sw.ElapsedMilliseconds) ms"
    Start-Sleep 4
  }
  Miss "wieder offen"
}
if ($Wie -eq "deck") {
  Add-Type -AssemblyName System.Windows.Forms
  $f=New-Object System.Windows.Forms.Form; $f.FormBorderStyle="None"; $f.WindowState="Maximized"; $f.TopMost=$true; $f.Show(); $f.Activate()
  $ok=$false; foreach ($j in 1..200) { [System.Windows.Forms.Application]::DoEvents(); Start-Sleep -Milliseconds 200; if ([regex]::Matches((Get-Content $log -Raw),"Anzeige entladen").Count -ge 1) { $ok=$true; break } }
  Miss "verdeckt entladen=$ok"; Start-Sleep 10; Miss "10 s spaeter"
  $f.Close(); $ok=Warte "Oberflaeche verbunden" 2 40; Write-Host "RAM| $Name | aufgedeckt, wieder da=$ok"
  Start-Sleep 2
}
[void][MW]::PostMessage([MW]::FindWindow("WingvoxFenster",[NullString]::Value),0x10,[IntPtr]::Zero,[IntPtr]::Zero)
if (-not $p.WaitForExit(15000)) { Write-Host "RAM| $Name | SCHLIESST NICHT"; $p.Kill() } else { Write-Host "RAM| $Name | Exit $($p.ExitCode)" }
Get-Content $log | select-string "TEMP|Sparsam|ERROR|abgest" | % { Write-Host "RAM| $Name | $_" }
