# Wingvox bauen

So baust du aus dem Quellcode selbst eine `Wingvox.exe`. Du brauchst dafür keinen Windows-Rechner – der Bau funktioniert auch unter Linux als Cross-Build.

## 1. Go installieren

Installiere [Go](https://go.dev/dl/) (mindestens Version 1.22, passend zu `go.mod`). Prüfe danach im Terminal:

```bash
go version
```

## 2. Quellcode holen

Wechsle in den Projektordner (dort liegen `go.mod`, `main.go` und die Ordner `internal/` und `tools/`). Lade einmalig die benötigten Go-Module:

```bash
go mod download
```

## 3. Icon und Manifest einbetten (rsrc-Schritt)

Der Ordner enthält bereits die fertige `rsrc_windows_amd64.syso` (Icon + Manifest). Wenn du Icon oder Manifest geändert hast, erzeugst du sie mit dem eingebauten Generator neu (nutzt `github.com/akavel/rsrc`):

```bash
go run ./tools/mkwinres
```

## 4. Windows-EXE bauen

Ein Befehl erzeugt die GUI-EXE ohne Konsolenfenster (`-H=windowsgui`):

```bash
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-H=windowsgui -s -w" -o Wingvox.exe .
```

Fertig: `Wingvox.exe` liegt im Projektordner und kann per Doppelklick gestartet werden.

## Kurz prüfen (optional)

Unter Linux lassen sich Tests und Selbsttest weiter ausführen:

```bash
go test ./...
go build -o /tmp/wingvox .
/tmp/wingvox --selftest --selftest-log /tmp/selbsttest.log
```
