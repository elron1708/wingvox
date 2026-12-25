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
    public delegate bool EnumProc(IntPtr h, IntPtr l);
    [DllImport("user32.dll")] public static extern bool EnumWindows(EnumProc cb, IntPtr l);
    [DllImport("user32.dll")] public static extern bool EnumChildWindows(IntPtr p, EnumProc cb, IntPtr l);
    [DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr h, out uint pid);
    [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr h);
    [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern int GetWindowText(IntPtr h, StringBuilder sb, int max);
    [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern int GetClassName(IntPtr h, StringBuilder sb, int max);
    [DllImport("user32.dll")] public static extern IntPtr SendMessageTimeout(IntPtr h, uint msg, IntPtr w, IntPtr l, uint flags, uint timeout, out IntPtr res);
    [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint msg, IntPtr w, IntPtr l);
    [DllImport("user32.dll")] public static extern IntPtr SendMessage(IntPtr h, uint msg, IntPtr w, IntPtr l);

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
    public static bool ClickButton(IntPtr parent, string textPart) {
        bool clicked = false;
        EnumChildWindows(parent, (h, l) => {
            string cls = Class(h);
            string txt = Text(h);
            if (cls == "Button" && txt.IndexOf(textPart, StringComparison.OrdinalIgnoreCase) >= 0) {
                SendMessage(h, 0x00F5, IntPtr.Zero, IntPtr.Zero); // BM_CLICK
                clicked = true;
                return false;
            }
            return true;
        }, IntPtr.Zero);
        return clicked;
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

$script:ScenarioNr = 0

function Invoke-Szenario {
    param(
        [string]$Name,
        [string]$ConfigContent,
        [switch]$ExpectError,
        [int]$RunIndex = 1,
        [string[]]$AppArgs = @(),
        [switch]$ExpectDiagnose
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
    # Der Starttest prueft das klassische Fenster; die neue Oberflaeche hat unten ihr eigenes Szenario.
    $psi.EnvironmentVariables["WINGVOX_KLASSISCH"] = "1"
    $psi.EnvironmentVariables["HTTPS_PROXY"] = "http://127.0.0.1:9"
    $psi.EnvironmentVariables["HTTP_PROXY"] = "http://127.0.0.1:9"
    $psi.EnvironmentVariables["NO_PROXY"] = ""
    $psi.EnvironmentVariables.Remove("GEMINI_API_KEY")
    $psi.EnvironmentVariables.Remove("OPENROUTER_API_KEY")

    Write-Host "=== Szenario $Name (Versuch $RunIndex) ==="
    $sw = [System.Diagnostics.Stopwatch]::StartNew()
    $p = [System.Diagnostics.Process]::Start($psi)

    $main = [IntPtr]::Zero
    $deadline = (Get-Date).AddSeconds(25)
    while ((Get-Date) -lt $deadline) {
        if ($p.HasExited) { Fail "Prozess endete vor Anzeige des Hauptfensters (ExitCode=$($p.ExitCode))" $logPath }
        foreach ($h in [WVWin]::VisibleForPid([uint32]$p.Id)) {
            $t = [WVWin]::Text($h)
            if ($t -match "Wingvox") { $main = $h; break }
        }
        if ($main -ne [IntPtr]::Zero) { break }
        Start-Sleep -Milliseconds 150
    }
    if ($main -eq [IntPtr]::Zero) { $p.Kill(); Fail "Kein sichtbares Hauptfenster innerhalb von 25 s" $logPath }
    Write-Host ("Hauptfenster nach {0:N1}s: {1} | {2}" -f $sw.Elapsed.TotalSeconds, [WVWin]::Text($main), [WVWin]::Class($main))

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
    foreach ($needle in @("=== Wingvox Start ===", "GUI: Konfigurationspfad=", "GUI: Hauptfenster sichtbar", "GUI: Nachrichtenschleife gestartet", "Version=1.5.2")) {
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

    # Kontrolliert schliessen: WM_CLOSE; bei Erststart erscheint der Dialog mit "Beenden".
    [void][WVWin]::PostMessage($main, 0x0010, [IntPtr]::Zero, [IntPtr]::Zero)
    $closeDeadline = (Get-Date).AddSeconds(12)
    $clicked = $false
    while ((Get-Date) -lt $closeDeadline) {
        if ($p.HasExited) { break }
        if (-not $clicked) {
            foreach ($w in [WVWin]::VisibleForPid([uint32]$p.Id)) {
                if ($w -eq $main) { continue }
                if ([WVWin]::ClickButton($w, "Beenden")) { $clicked = $true; break }
                if ([WVWin]::ClickButton($w, "Quit")) { $clicked = $true; break }
            }
        }
        Start-Sleep -Milliseconds 150
    }
    if (-not $p.HasExited) {
        $p.Kill()
        Fail "Programm liess sich nicht kontrolliert schliessen (Dialog-Klick=$clicked)" $logPath
    }
    if ($p.ExitCode -ne 0) { Fail "ExitCode=$($p.ExitCode) statt 0" $logPath }
    $finalLog = Get-Content -LiteralPath $logPath -Raw -Encoding UTF8
    if ($finalLog -notmatch "Nachrichtenschleife beendet: Code=0 \(closing=true\)") { Fail "Nachrichtenschleife nicht regulaer beendet" $logPath }
    if ($finalLog -notmatch "Aufraeumen abgeschlossen") { Fail "Aufraeumen nach Schliessen fehlt im Protokoll" $logPath }
    Write-Host "OK: $Name (Laufzeit bis Fenster $([math]::Round($sw.Elapsed.TotalSeconds,1))s, ExitCode=0)"
}

$validConfig = '{"anbieter":"gemini","schluessel":"","modell":"","begleiterName":"","bildschirmAnsehen":false,"warteSekunden":300,"sprache":"de","nichtMehrFragen":true,"minimierenTray":false}'

# 1) Frischer Start ohne config.json (kein Schluessel, kein Ollama, kein Spiel, GPU-Abfrage im Hintergrund, kein Internet)
Invoke-Szenario -Name "frisch-ohne-config" -ConfigContent "__DELETE__" -RunIndex 1
# 2) Vorhandene gueltige Konfiguration, Schliessen ohne Dialog
Invoke-Szenario -Name "vorhandene-config" -ConfigContent $validConfig
# 3) Beschaedigte Konfiguration: Fenster muss trotzdem erscheinen, Fehler im Protokoll
Invoke-Szenario -Name "defekte-config" -ConfigContent "{ das ist kein json" -ExpectError
# 4) Wiederholter Start mit derselben Programmdatei (frisch, ohne config, Protokoll wird fortgeschrieben)
Invoke-Szenario -Name "wiederholter-start" -ConfigContent "__DELETE__" -RunIndex 2
# 5) Start mit -diagnose: ausfuehrliche Startschritte im Protokoll
Invoke-Szenario -Name "diagnose-flag" -ConfigContent "__DELETE__" -RunIndex 1 -AppArgs @("-diagnose") -ExpectDiagnose

# 6) Neue Oberflaeche: eigenes Programmfenster erscheint, Seite meldet sich, Schliessen beendet sauber
$logPath = Join-Path $localDir "WingVox\startup.log"
Remove-Item -LiteralPath $logPath, $configPath -ErrorAction SilentlyContinue
$psi = New-Object System.Diagnostics.ProcessStartInfo
$psi.FileName = $exeCopy
$psi.WorkingDirectory = $appDir
$psi.UseShellExecute = $false
$psi.EnvironmentVariables["LOCALAPPDATA"] = $localDir
$psi.EnvironmentVariables["APPDATA"] = $appDataDir
$psi.EnvironmentVariables["GALAXY_SPAR_SPIEL_LAEUFT"] = "0"
$psi.EnvironmentVariables["HTTPS_PROXY"] = "http://127.0.0.1:9"
$p = [System.Diagnostics.Process]::Start($psi)
$verbunden = $false
$fenster = [IntPtr]::Zero
for ($i = 0; $i -lt 80 -and -not $p.HasExited; $i++) {
    Start-Sleep -Milliseconds 500
    foreach ($h in [WVWin]::VisibleForPid([uint32]$p.Id)) { if ([WVWin]::Class($h) -eq "WingvoxFenster") { $fenster = $h } }
    if ((Test-Path -LiteralPath $logPath) -and ((Get-Content -LiteralPath $logPath -Raw -Encoding UTF8) -match "Neue Oberflaeche verbunden")) { $verbunden = $true; break }
}
if (-not $verbunden -or $fenster -eq [IntPtr]::Zero) {
    $beendet = $p.HasExited
    if (-not $beendet) { & taskkill /PID $p.Id /T /F | Out-Null }
    Fail "Neue Oberflaeche: verbunden=$verbunden, eigenes Fenster=$($fenster -ne [IntPtr]::Zero), Prozess beendet=$beendet" $logPath
}
Start-Sleep -Seconds 3
if (-not [WVWin]::Responsive($fenster)) { $p.Kill(); Fail "Neue Oberflaeche antwortet nicht" $logPath }
try {
    Add-Type -AssemblyName System.Windows.Forms, System.Drawing
    $g = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
    $bild = New-Object System.Drawing.Bitmap $g.Width, $g.Height
    [System.Drawing.Graphics]::FromImage($bild).CopyFromScreen(0, 0, 0, 0, $bild.Size)
    New-Item -ItemType Directory -Force -Path dist | Out-Null
    $bild.Save((Join-Path (Resolve-Path dist).Path "fenster.png"))
} catch { Write-Host "Kein Bildschirmfoto: $_" }
[void][WVWin]::PostMessage($fenster, 0x0010, [IntPtr]::Zero, [IntPtr]::Zero)
if (-not $p.WaitForExit(15000)) { $p.Kill(); Fail "Neue Oberflaeche liess sich nicht schliessen" $logPath }
if ($p.ExitCode -ne 0) { Fail "Neue Oberflaeche: ExitCode=$($p.ExitCode) statt 0" $logPath }
if ((Get-Content -LiteralPath $logPath -Raw -Encoding UTF8) -notmatch "Aufraeumen abgeschlossen") { Fail "Neue Oberflaeche: Aufraeumen fehlt im Protokoll" $logPath }
Write-Host "OK: neue-oberflaeche (eigenes Fenster)"

Write-Host "STARTTEST BESTANDEN: $Label ($($script:ScenarioNr) Szenarien)"
