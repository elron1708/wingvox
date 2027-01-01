# Starttest fuer die tatsaechlich gebaute Windows-EXE.
# Prueft: sichtbares Hauptfenster, lebender Prozess, antwortende Nachrichtenschleife,
# kein sichtbares Konsolenfenster, startup.log, kontrollierter Exit-Code 0.
param(
    [Parameter(Mandatory = $true)][string]$Exe,
    [string]$Label = "start",
    [int]$AliveSeconds = 8,
    [string[]]$AppArgs = @(),
    [switch]$ExpectDiagnose,
    [switch]$AllowConsole
)

$ErrorActionPreference = "Stop"

Add-Type -TypeDefinition @"
using System;
using System.Collections.Generic;
using System.Runtime.InteropServices;
using System.Text;

public class WVWin {
    [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h, int cmd);
    public delegate bool EnumProc(IntPtr h, IntPtr l);
    [DllImport("user32.dll")] public static extern bool EnumWindows(EnumProc cb, IntPtr l);
    [DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr h, out uint pid);
    [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr h);
    [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern int GetWindowText(IntPtr h, StringBuilder sb, int max);
    [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern int GetClassName(IntPtr h, StringBuilder sb, int max);
    [DllImport("user32.dll")] public static extern IntPtr SendMessageTimeout(IntPtr h, uint msg, IntPtr w, IntPtr l, uint flags, uint timeout, out IntPtr res);
    [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint msg, IntPtr w, IntPtr l);

    public static string Text(IntPtr h) {
        var sb = new StringBuilder(1024);
        GetWindowText(h, sb, sb.Capacity);
        return sb.ToString();
    }
    public static string Class(IntPtr h) {
        var sb = new StringBuilder(256);
        GetClassName(h, sb, sb.Capacity);
        return sb.ToString();
    }
    public static List<IntPtr> VisibleTopLevel() {
        var list = new List<IntPtr>();
        EnumWindows((h, l) => {
            if (IsWindowVisible(h) && Text(h).Length > 0) list.Add(h);
            return true;
        }, IntPtr.Zero);
        return list;
    }
    public static List<IntPtr> VisibleForPid(uint pid) {
        var list = new List<IntPtr>();
        EnumWindows((h, l) => {
            uint p; GetWindowThreadProcessId(h, out p);
            if (p == pid && IsWindowVisible(h)) list.Add(h);
            return true;
        }, IntPtr.Zero);
        return list;
    }
    public static List<IntPtr> VisibleByClass(string cls) {
        var list = new List<IntPtr>();
        EnumWindows((h, l) => {
            if (IsWindowVisible(h) && Class(h) == cls) list.Add(h);
            return true;
        }, IntPtr.Zero);
        return list;
    }
    public static bool Responsive(IntPtr h) {
        IntPtr res;
        return SendMessageTimeout(h, 0, IntPtr.Zero, IntPtr.Zero, 2, 2000, out res) != IntPtr.Zero;
    }
}
"@

function Fail([string]$Message, [string]$LogPath) {
    Write-Host "::error::$Label - $Message"
    if ($LogPath -and (Test-Path -LiteralPath $LogPath)) {
        Write-Host "----- startup.log -----"
        Get-Content -LiteralPath $LogPath -Encoding UTF8 | Select-Object -Last 100 | ForEach-Object { Write-Host $_ }
    }
    throw "$Label - $Message"
}

$exePath = (Resolve-Path -LiteralPath $Exe).Path
$root = Join-Path $env:RUNNER_TEMP ("Wingvox Starttest Übung $Label " + [Guid]::NewGuid().ToString("N").Substring(0, 8))
$appDir = Join-Path $root "Programm Ordner mit Ümläuten"
$localDir = Join-Path $root "LocalAppData"
$appDataDir = Join-Path $root "AppData"
New-Item -ItemType Directory -Force -Path $appDir, $localDir, $appDataDir | Out-Null
$exeCopy = Join-Path $appDir "Wingvox Kopie.exe"
Copy-Item -LiteralPath $exePath -Destination $exeCopy
$configPath = Join-Path $appDir "config.json"

# Speicher (wie im Task-Manager) und Anzahl der Prozesse von Wingvox samt WebView2.
function Get-Speicher([int]$Id) {
    $alle = Get-CimInstance Win32_Process -Property ProcessId, ParentProcessId
    $ids = @($Id)
    do {
        $vorher = $ids.Count
        $ids += @($alle | Where-Object { $ids -contains $_.ParentProcessId -and $ids -notcontains $_.ProcessId } | ForEach-Object { $_.ProcessId })
    } while ($ids.Count -gt $vorher)
    $werte = @(Get-CimInstance Win32_PerfRawData_PerfProc_Process | Where-Object { $ids -contains $_.IDProcess })
    [pscustomobject]@{ Prozesse = $ids.Count; MB = ($werte | Measure-Object WorkingSetPrivate -Sum).Sum / 1MB }
}

$script:ScenarioNr = 0

function Invoke-Szenario {
    param(
        [string]$Name,
        [string]$ConfigContent,
        [switch]$ExpectError,
        [int]$RunIndex = 1,
        [string[]]$AppArgs = @(),
        [switch]$ExpectDiagnose,
        [switch]$Foto,
        [switch]$Sparsam
    )
    $script:ScenarioNr++
    if ($null -ne $ConfigContent -and $ConfigContent -ne "__DELETE__") {
        [System.IO.File]::WriteAllText($configPath, $ConfigContent, (New-Object System.Text.UTF8Encoding($false)))
    } elseif ($ConfigContent -eq "__DELETE__") {
        Remove-Item -LiteralPath $configPath -ErrorAction SilentlyContinue
    }
    $logPath = Join-Path $localDir "WingVox\startup.log"
    if ($RunIndex -eq 1) {
        Remove-Item -LiteralPath $logPath -ErrorAction SilentlyContinue
    }
    $consoleBefore = @{}
    foreach ($h in [WVWin]::VisibleByClass("ConsoleWindowClass")) { $consoleBefore[$h.ToInt64()] = $true }

    $psi = New-Object System.Diagnostics.ProcessStartInfo
    $psi.FileName = $exeCopy
    $psi.WorkingDirectory = $appDir
    $psi.UseShellExecute = $false
    if ($AppArgs.Count -gt 0) { $psi.Arguments = ($AppArgs -join " ") }
    $psi.EnvironmentVariables["LOCALAPPDATA"] = $localDir
    $psi.EnvironmentVariables["APPDATA"] = $appDataDir
    $psi.EnvironmentVariables["GALAXY_SPAR_OLLAMA"] = (Join-Path $root "gibt-es-nicht\ollama.exe")
    $psi.EnvironmentVariables["GALAXY_SPAR_SPIEL_LAEUFT"] = "0"
    $psi.EnvironmentVariables["WINGVOX_STARTTEST"] = "1"
    $psi.EnvironmentVariables["HTTPS_PROXY"] = "http://127.0.0.1:9"
    $psi.EnvironmentVariables["HTTP_PROXY"] = "http://127.0.0.1:9"
    $psi.EnvironmentVariables["NO_PROXY"] = ""
    $psi.EnvironmentVariables.Remove("GEMINI_API_KEY")
    $psi.EnvironmentVariables.Remove("OPENROUTER_API_KEY")

    Write-Host "=== Szenario $Name (Versuch $RunIndex) ==="
    $sw = [System.Diagnostics.Stopwatch]::StartNew()
    $p = [System.Diagnostics.Process]::Start($psi)

    # Das Fenster muss da sein und die Seite darin sich gemeldet haben.
    $main = [IntPtr]::Zero
    $verbunden = $false
    $deadline = (Get-Date).AddSeconds(60)
    while ((Get-Date) -lt $deadline) {
        if ($p.HasExited) { Fail "Prozess endete vor Anzeige des Fensters (ExitCode=$($p.ExitCode))" $logPath }
        foreach ($h in [WVWin]::VisibleForPid([uint32]$p.Id)) {
            if ([WVWin]::Class($h) -eq "WingvoxFenster") { $main = $h; break }
        }
        if (Test-Path -LiteralPath $logPath) {
            $bisher = Get-Content -LiteralPath $logPath -Raw -Encoding UTF8
            $verbunden = ([regex]::Matches("$bisher", "GUI: Oberflaeche verbunden")).Count -ge $RunIndex
        }
        if ($main -ne [IntPtr]::Zero -and $verbunden) { break }
        Start-Sleep -Milliseconds 150
    }
    if ($main -ne [IntPtr]::Zero -and -not $verbunden) { $p.Kill(); Fail "Seite hat sich innerhalb von 60 s nicht gemeldet" $logPath }
    if ($main -eq [IntPtr]::Zero) { $p.Kill(); Fail "Kein sichtbares Fenster innerhalb von 60 s" $logPath }
    Write-Host ("Fenster nach {0:N1}s: {1} | {2}" -f $sw.Elapsed.TotalSeconds, [WVWin]::Text($main), [WVWin]::Class($main))

    $p.Refresh()
    if ($p.HasExited) { Fail "Prozess endete direkt nach Fensteranzeige (ExitCode=$($p.ExitCode))" $logPath }

    if (-not $AllowConsole) {
        foreach ($h in [WVWin]::VisibleForPid([uint32]$p.Id)) {
            if ([WVWin]::Class($h) -eq "ConsoleWindowClass") { Fail "Sichtbares Konsolenfenster fuer Wingvox gefunden" $logPath }
        }
        foreach ($h in [WVWin]::VisibleByClass("ConsoleWindowClass")) {
            if (-not $consoleBefore.ContainsKey($h.ToInt64())) { Fail "Neues sichtbares Konsolenfenster waehrend des Starts gefunden" $logPath }
        }
    }

    for ($i = 0; $i -lt $AliveSeconds; $i++) {
        Start-Sleep -Seconds 1
        $p.Refresh()
        if ($p.HasExited) { Fail "Prozess wurde nach $i s unerwartet beendet (ExitCode=$($p.ExitCode))" $logPath }
    }
    if (-not [WVWin]::Responsive($main)) { $p.Kill(); Fail "Nachrichtenschleife antwortet nicht (SendMessageTimeout)" $logPath }
    if (-not (Test-Path -LiteralPath $logPath)) { $p.Kill(); Fail "startup.log wurde nicht angelegt: $logPath" "" }
    $logText = Get-Content -LiteralPath $logPath -Raw -Encoding UTF8
    foreach ($needle in @("=== Wingvox Start ===", "GUI: Konfigurationspfad=", "GUI: Oberflaeche verbunden", "GUI: Nachrichtenschleife gestartet", "Version=1.5.32")) {
        if ($logText -notmatch [regex]::Escape($needle)) { $p.Kill(); Fail "startup.log enthaelt nicht: $needle" $logPath }
    }
    if ($ExpectError) {
        if ($logText -notmatch "Konfiguration konnte nicht gelesen werden") { $p.Kill(); Fail "erwarteter Konfigurationsfehler fehlt im Protokoll" $logPath }
    } elseif ($RunIndex -eq 1) {
        if ($logText -match "\[ERROR\]") { $p.Kill(); Fail "unerwarteter ERROR im Protokoll" $logPath }
    }
    if ($ExpectDiagnose) {
        foreach ($needle in @("Diagnosemodus aktiv", "[STEP] runGUI: Start")) {
            if ($logText -notmatch [regex]::Escape($needle)) { $p.Kill(); Fail "Diagnoseeintrag fehlt im Protokoll: $needle" $logPath }
        }
    }

    if ($Foto) {
        try {
            Add-Type -AssemblyName System.Windows.Forms, System.Drawing
            $g = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
            $bild = New-Object System.Drawing.Bitmap $g.Width, $g.Height
            [System.Drawing.Graphics]::FromImage($bild).CopyFromScreen(0, 0, 0, 0, $bild.Size)
            New-Item -ItemType Directory -Force -Path dist | Out-Null
            $bild.Save((Join-Path (Resolve-Path dist).Path "fenster.png"))
        } catch { Write-Host "Kein Bildschirmfoto: $_" }
    }

    # Minimiert muessen alle Prozesse von WebView2 verschwinden und danach wiederkommen.
    if ($Sparsam) {
        $offen = Get-Speicher $p.Id
        foreach ($runde in 1..2) {
            [void][WVWin]::ShowWindow($main, 6) # SW_MINIMIZE
            $klein = $offen
            $deadline = (Get-Date).AddSeconds(50)
            while ((Get-Date) -lt $deadline -and $klein.Prozesse -gt 1) { Start-Sleep -Seconds 1; $klein = Get-Speicher $p.Id }
            if ($klein.Prozesse -ne 1) { $p.Kill(); Fail "Minimiert laufen noch $($klein.Prozesse) Prozesse" $logPath }
            [void][WVWin]::ShowWindow($main, 9) # SW_RESTORE
            $deadline = (Get-Date).AddSeconds(30)
            do {
                Start-Sleep -Milliseconds 300
                $n = ([regex]::Matches((Get-Content -LiteralPath $logPath -Raw -Encoding UTF8), "GUI: Oberflaeche verbunden")).Count
            } while ((Get-Date) -lt $deadline -and $n -le $runde)
            if ($n -le $runde) { $p.Kill(); Fail "Seite kam nach dem Minimieren nicht wieder" $logPath }
        }
        Write-Host ("SPEICHER offen {0:N0} MB, minimiert {1:N0} MB" -f $offen.MB, $klein.MB)
    }

    # Kontrolliert schliessen: Ohne verbundene Crew endet Wingvox mit dem Fenster.
    [void][WVWin]::PostMessage($main, 0x0010, [IntPtr]::Zero, [IntPtr]::Zero)
    if (-not $p.WaitForExit(15000)) {
        $p.Kill()
        Fail "Programm liess sich nicht kontrolliert schliessen" $logPath
    }
    if ($p.ExitCode -ne 0) { Fail "ExitCode=$($p.ExitCode) statt 0" $logPath }
    $finalLog = Get-Content -LiteralPath $logPath -Raw -Encoding UTF8
    if ($finalLog -notmatch "Nachrichtenschleife beendet: Code=0 \(closing=true\)") { Fail "Nachrichtenschleife nicht regulaer beendet" $logPath }
    if ($finalLog -notmatch "Aufraeumen abgeschlossen") { Fail "Aufraeumen nach Schliessen fehlt im Protokoll" $logPath }
    Write-Host "OK: $Name (Laufzeit bis Fenster $([math]::Round($sw.Elapsed.TotalSeconds,1))s, ExitCode=0)"
}

$validConfig = '{"anbieter":"gemini","schluessel":"","modell":"","begleiterName":"","bildschirmAnsehen":false,"warteSekunden":300,"sprache":"de","nichtMehrFragen":true,"minimierenTray":false,"klassischeOberflaeche":true,"dunkelModus":true}'

# 1) Frischer Start ohne config.json (kein Schluessel, kein Ollama, kein Spiel, GPU-Abfrage im Hintergrund, kein Internet)
Invoke-Szenario -Name "frisch-ohne-config" -ConfigContent "__DELETE__" -RunIndex 1 -Foto -Sparsam
# 2) Vorhandene Konfiguration einer alten Version, die noch das klassische Fenster eingestellt hatte
Invoke-Szenario -Name "vorhandene-config" -ConfigContent $validConfig
# 3) Beschaedigte Konfiguration: Fenster muss trotzdem erscheinen, Fehler im Protokoll
Invoke-Szenario -Name "defekte-config" -ConfigContent "{ das ist kein json" -ExpectError
# 4) Wiederholter Start mit derselben Programmdatei (frisch, ohne config, Protokoll wird fortgeschrieben)
Invoke-Szenario -Name "wiederholter-start" -ConfigContent "__DELETE__" -RunIndex 2
# 5) Start mit -diagnose: ausfuehrliche Startschritte im Protokoll
Invoke-Szenario -Name "diagnose-flag" -ConfigContent "__DELETE__" -RunIndex 1 -AppArgs @("-diagnose") -ExpectDiagnose

# 6) So startet es bei Nutzern: Fenster da, aber keine einzige Protokolldatei
$stillDir = Join-Path $root "ohne-protokoll"
$stillLocal = Join-Path $root "LocalOhne"
New-Item -ItemType Directory -Force -Path $stillDir, $stillLocal | Out-Null
$stillExe = Join-Path $stillDir "Wingvox.exe"
Copy-Item -LiteralPath $exePath -Destination $stillExe
# Alte Protokolle muessen beim Start verschwinden, anderes bleibt
New-Item -ItemType Directory -Force -Path (Join-Path $stillLocal "WingVox") | Out-Null
foreach ($n in "wingvox-protokoll.txt", "wingvox-protokoll.alt", "wingvox-fehler.txt", "spielmitschnitt-20261230-122500.123.txt", "notiz.txt") {
    Set-Content -LiteralPath (Join-Path $stillDir $n) -Value "alt"
}
Set-Content -LiteralPath (Join-Path $stillLocal "WingVox\startup.log") -Value "alt"
$psi = New-Object System.Diagnostics.ProcessStartInfo
$psi.FileName = $stillExe
$psi.WorkingDirectory = $stillDir
$psi.UseShellExecute = $false
$psi.Arguments = "-diagnose"
$psi.EnvironmentVariables["LOCALAPPDATA"] = $stillLocal
$psi.EnvironmentVariables["APPDATA"] = $appDataDir
$psi.EnvironmentVariables["GALAXY_SPAR_OLLAMA"] = (Join-Path $root "gibt-es-nicht\ollama.exe")
$psi.EnvironmentVariables["GALAXY_SPAR_SPIEL_LAEUFT"] = "0"
$psi.EnvironmentVariables["HTTPS_PROXY"] = "http://127.0.0.1:9"
$psi.EnvironmentVariables["HTTP_PROXY"] = "http://127.0.0.1:9"
$psi.EnvironmentVariables.Remove("WINGVOX_STARTTEST")
$p = [System.Diagnostics.Process]::Start($psi)
$main = [IntPtr]::Zero
$deadline = (Get-Date).AddSeconds(60)
while ((Get-Date) -lt $deadline -and $main -eq [IntPtr]::Zero) {
    if ($p.HasExited) { Fail "Ohne Protokoll: Prozess endete vor dem Fenster (ExitCode=$($p.ExitCode))" "" }
    foreach ($h in [WVWin]::VisibleForPid([uint32]$p.Id)) {
        if ([WVWin]::Class($h) -eq "WingvoxFenster") { $main = $h; break }
    }
    Start-Sleep -Milliseconds 150
}
if ($main -eq [IntPtr]::Zero) { $p.Kill(); Fail "Ohne Protokoll: kein Fenster innerhalb von 60 s" "" }
Start-Sleep -Seconds 5
[void][WVWin]::PostMessage($main, 0x0010, [IntPtr]::Zero, [IntPtr]::Zero)
if (-not $p.WaitForExit(15000)) { $p.Kill(); Fail "Ohne Protokoll: Programm liess sich nicht schliessen" "" }
$logs = @(Get-ChildItem -LiteralPath $stillDir, $stillLocal -Recurse -File -Include "startup.log*", "wingvox-protokoll*", "wingvox-fehler*", "spielmitschnitt*" -ErrorAction SilentlyContinue)
if ($logs.Count -gt 0) { Fail "Ohne Protokoll: Dateien vorhanden: $($logs.FullName -join ', ')" "" }
if (-not (Test-Path -LiteralPath (Join-Path $stillDir "notiz.txt"))) { Fail "Ohne Protokoll: fremde Datei geloescht" "" }
$script:ScenarioNr++
Write-Host "OK: ohne-protokoll"

Write-Host "STARTTEST BESTANDEN: $Label ($($script:ScenarioNr) Szenarien)"
