# Wingvox bauen

So baust du aus dem Quellcode selbst eine `Wingvox.exe`. Du brauchst dafür keinen Windows-Rechner – der Bau funktioniert auch unter Linux als Cross-Build. Für reproduzierbare Binärdateien (siehe `pruefsumme.txt` im Release) wird Go **1.27.5** mit `-trimpath -buildvcs=false` verwendet.

## 1. Go installieren

Installiere [Go](https://go.dev/dl/) (mindestens Version 1.22, passend zu `go.mod`; die Release-Prüfsumme wurde mit Go 1.27.5 erzeugt). Prüfe danach im Terminal:

```bash
go version
```

## 2. Quellcode holen

Wechsle in den Projektordner (dort liegen `go.mod`, `main.go` und die Ordner `internal/` und `tools/`). Lade einmalig die benötigten Go-Module:

```bash
go mod download
```

## 3. Icon, Manifest und Versionsinformationen einbetten

Der Ordner enthält bereits die fertige `rsrc_windows_amd64.syso` (Icon, Manifest mit Common Controls 6 / asInvoker / DPI und Windows-Versionsressource). Wenn du Icon, Manifest oder Version geändert hast, erzeugst du sie mit dem eingebauten Generator neu (nutzt `github.com/akavel/rsrc`):

```bash
go run ./tools/mkwinres
```

Pflichtprüfungen für das Manifest (lxn/walk braucht Common Controls Version 6), das Icon und die sauberen Windows-Versionsinformationen:

```bash
go run ./tools/checkpe -exe dist/Wingvox.exe
```

## 4. Windows-EXE bauen

Ein Befehl erzeugt die GUI-EXE ohne Konsolenfenster (`-H=windowsgui`) und ohne sichtbare Konsolenfenster von Hintergrundprozessen:

```bash
mkdir -p dist
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-H=windowsgui -s -w" -o dist/Wingvox.exe .
go run ./tools/checkpe -exe dist/Wingvox.exe
sha256sum dist/Wingvox.exe
```

Eine **Testversion** schreibt zusätzlich mit, was zwischen Spiel und Wingvox sowie zwischen Wingvox und der KI hin und her geht (`spielmitschnitt.txt` neben `config.json`). Bei jedem Start und nach 20 MB wird die Datei zu `spielmitschnitt-DATUM.txt`, die letzten 30 bleiben liegen. Alle 5 Sekunden kommt eine Zeile `system` dazu: Prozessor, Arbeitsspeicher und Grafikkarte, getrennt nach Spiel, KI und Wingvox, dazu unter `bilder` die Bilder pro Sekunde des Spiels, das längste Standbild und die Ruckler über 50 ms mit Uhrzeit (`internal/systemwerte`). Dafür kommt `-X main.mitschneiden=test7` in die `-ldflags`; der Name steht dann im Fenster. Die Datei bleibt auf dem PC, verschickt wird nichts. Veröffentlichte Versionen werden ohne diese Angabe gebaut und schreiben keinen Mitschnitt.

Für die Diagnose kann zuerst ein Konsolen-Build ohne `-H=windowsgui` gebaut werden:

```bash
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -o dist/Wingvox-console.exe .
```

Zwei Builds mit denselben Einstellungen müssen dieselbe SHA-256 ergeben (der CI-Workflow prüft das).

## 5. Tests und Selbsttest

```bash
gofmt -l .
go vet ./...
go test ./...
go build -trimpath -buildvcs=false -o dist/wingvox-linux .
./dist/wingvox-linux -selftest -selftest-log dist/selbsttest-linux.log
```

## 6. Windows-Starttest und Release-Sperre (GitHub Actions)

Der Workflow `.github/workflows/windows-release.yml` läuft auf `windows-latest` und Linux:

1. Linux: gofmt, go vet, Go-Tests, Selbsttest, Ressourcen erzeugen, Windows-EXE cross-bauen, Manifest/Icon/Version prüfen (`tools/checkpe`), Reproduzierbarkeit prüfen.
2. Windows nativ: Abhängigkeiten, go vet, Go-Tests, Ressourcen, Konsolen-Diagnosebuild mit Selbsttest und Starttest, Release-Build mit `checkpe`, Starttest der GUI-EXE.
3. Windows mit der Linux-Cross-Release-EXE: Prüfsumme, `checkpe` und Starttest.
4. Der Release-Job (nur bei Tags `v*`) hängt per `needs` von allen drei Jobs ab. Schlägt der Windows-Starttest fehl, wird kein Release veröffentlicht.

Der Starttest (`.github/scripts/starttest.ps1`) prüft u. a.: frischer Start ohne `config.json`, vorhandene Konfiguration, beschädigte Konfiguration, wiederholter Start, `-diagnose`, sichtbares Hauptfenster, lebender Prozess, antwortende Nachrichtenschleife, **kein sichtbares Konsolenfenster**, `startup.log` und kontrolliertes Beenden mit Exit-Code 0. Getestet wird in einem Pfad mit Leerzeichen und Umlauten, ohne API-Schlüssel, ohne Ollama, ohne Spiel und mit blockiertem Internet-Proxy.

## 7. Startdiagnose

Veröffentlichte Versionen schreiben keine Protokolldateien. Testversionen (`-X main.mitschneiden=…`) und Starts mit der Umgebungsvariable `WINGVOX_STARTTEST=1` (nur für den Starttest) schreiben `wingvox-protokoll.txt`, `%LOCALAPPDATA%\WingVox\startup.log` und `wingvox-fehler.txt`, mit `-diagnose` ausführlicher. Schlüssel werden vor dem Schreiben entfernt. Nach einem Absturz erscheint immer ein Fenster mit der Ursache.
