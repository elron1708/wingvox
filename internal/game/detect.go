package game

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Anschluss-Arten.
const (
	KindMCPB = "mcpb"
	KindCLI  = "cli"
)

// CompanionPlaceholder wird in den Argumenten des CLI-Fallbacks durch den
// Begleiter-Namen ersetzt.
const CompanionPlaceholder = "{{BEGLEITER}}"

// Launch beschreibt, wie der MCP-Server des Spiels gestartet wird.
type Launch struct {
	Kind    string            // "mcpb" oder "cli"
	Command string            // Programm, das gestartet wird
	Args    []string          // Argumente (bei CLI mit CompanionPlaceholder)
	Env     map[string]string // zusaetzliche Umgebungsvariablen
	Dir     string            // Arbeitsordner des Prozesses
	Source  string            // gefundene .mcpb-Datei oder Programmdatei
	Name    string            // Name aus dem Manifest (falls vorhanden)
}

// Resolve setzt den Begleiter-Namen in die Argumente ein (nur CLI-Fallback).
func (l Launch) Resolve(begleiter string) Launch {
	if begleiter == "" {
		begleiter = "spar"
	}
	out := l
	out.Args = make([]string, len(l.Args))
	for i, a := range l.Args {
		out.Args[i] = strings.ReplaceAll(a, CompanionPlaceholder, begleiter)
	}
	if l.Env != nil {
		out.Env = make(map[string]string, len(l.Env))
		for k, v := range l.Env {
			out.Env[k] = v
		}
	}
	return out
}

// AnschlussFehltError ist die freundliche Meldung, wenn im Spielordner weder
// eine .mcpb noch ein passendes Kommandozeilen-Programm liegt.
func AnschlussFehltError(spielOrdner string) *UserError {
	return &UserError{
		Titel: "Kein Anschluss im Spielordner gefunden.",
		Was:   "Im Ordner \"" + spielOrdner + "\" liegt weder eine .mcpb-Datei noch ein Programm mit \"mcp\", \"pilot\" oder \"modder\" im Namen. Ohne diesen Anschluss kann der Begleiter nicht mit dem Spiel sprechen.",
		Jetzt: "Bring zuerst Wingvox und das Spiel auf den neuesten Stand, ältere Versionen passen oft nicht zueinander. Öffne dann in Steam das Spiel, klicke auf das Zahnrad und auf \"Installationsdateien\" -> \"Dateien überprüfen\". Starte das Spiel einmal und prüfe, ob der Ordner wirklich der Spielordner ist. Sonst gib den Spielordner von Hand erneut an.",
	}
}

type dateiEintrag struct {
	pfad  string
	name  string
	tiefe int
}

// sammleDateien durchsucht einen Ordner bis zur angegebenen Tiefe.
// Tiefe 0 = Datei liegt direkt im Ordner. Fehlende Leserechte werden uebersprungen.
func sammleDateien(wurzel string, maxTiefe int) []dateiEintrag {
	var ergebnis []dateiEintrag
	var walk func(ordner string, tiefe int)
	walk = func(ordner string, tiefe int) {
		eintraege, err := os.ReadDir(ordner)
		if err != nil {
			return
		}
		for _, e := range eintraege {
			name := e.Name()
			if strings.HasPrefix(name, ".") && name != "." {
				continue
			}
			pfad := filepath.Join(ordner, name)
			if e.IsDir() {
				if tiefe < maxTiefe {
					walk(pfad, tiefe+1)
				}
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			if info.Mode()&fs.ModeSymlink != 0 {
				if st, err := os.Stat(pfad); err != nil || st.IsDir() {
					continue
				}
			}
			if !info.Mode().IsRegular() && info.Mode()&fs.ModeSymlink == 0 {
				continue
			}
			ergebnis = append(ergebnis, dateiEintrag{pfad: pfad, name: name, tiefe: tiefe})
		}
	}
	walk(wurzel, 0)
	return ergebnis
}

// suchTiefe reicht bis zur Erweiterung des Spiels. Sie liegt seit 1.1.3 unter
// GalaxyUnwritten/Content/Data/AiPilot, also vier Ordner tief.
const suchTiefe = 8

// FindeMcpbDateien liefert alle *.mcpb im Spielordner, sortiert nach Tiefe und Name.
func FindeMcpbDateien(spielOrdner string) []string {
	var treffer []dateiEintrag
	for _, f := range sammleDateien(spielOrdner, suchTiefe) {
		if strings.EqualFold(filepath.Ext(f.name), ".mcpb") {
			treffer = append(treffer, f)
		}
	}
	sort.Slice(treffer, func(i, j int) bool {
		if treffer[i].tiefe != treffer[j].tiefe {
			return treffer[i].tiefe < treffer[j].tiefe
		}
		return strings.ToLower(treffer[i].pfad) < strings.ToLower(treffer[j].pfad)
	})
	out := make([]string, 0, len(treffer))
	for _, t := range treffer {
		out = append(out, t.pfad)
	}
	return out
}

// istGuModder: das Zusatzprogramm des Spiels, das selbst MCP spricht.
func istGuModder(name string) bool {
	return strings.EqualFold(name, "gu_modder.exe")
}

func cliRang(name string) int {
	n := strings.ToLower(name)
	switch {
	case n == "galaxymcp.exe" || n == "galaxyunwrittenmcp.exe":
		return 0
	case n == "galaxypilot.exe" || n == "galaxyunwrittenpilot.exe":
		return 1
	case n == "galaxymodder.exe" || n == "galaxyunwrittenmodder.exe":
		return 2
	case istGuModder(n):
		return 3
	}
	return -1
}

// FindeCliProgramm liefert das beste *.exe/*.com-Programm, dessen Name
// "mcp", "pilot" oder "modder" enthaelt (Rang: mcp, dann pilot, dann modder).
func FindeCliProgramm(spielOrdner string) string {
	var treffer []dateiEintrag
	for _, f := range sammleDateien(spielOrdner, suchTiefe) {
		ext := strings.ToLower(filepath.Ext(f.name))
		if ext != ".exe" && ext != ".com" {
			continue
		}
		if cliRang(f.name) >= 0 {
			treffer = append(treffer, f)
		}
	}
	if len(treffer) == 0 {
		return ""
	}
	sort.Slice(treffer, func(i, j int) bool {
		ri, rj := cliRang(treffer[i].name), cliRang(treffer[j].name)
		if ri != rj {
			return ri < rj
		}
		ni, nj := strings.ToLower(treffer[i].name), strings.ToLower(treffer[j].name)
		if ni != nj {
			return ni < nj
		}
		return treffer[i].pfad < treffer[j].pfad
	})
	return treffer[0].pfad
}

// Detect prueft einen Spielordner und liefert den passenden Anschluss:
//  1. *.mcpb (ZIP mit manifest.json) -> entpacken und Manifest auswerten
//  2. *.exe/*.com mit "mcp", "pilot" oder "modder" im Namen -> CLI-Fallback
//  3. nichts davon -> UserError mit "Was du jetzt tust"
func Detect(spielOrdner, entpackBasis string) (Launch, error) {
	ordner := strings.TrimSpace(spielOrdner)
	if ordner == "" {
		return Launch{}, GameDirError()
	}
	ordner = filepath.Clean(ordner)
	info, err := os.Stat(ordner)
	if err != nil || !info.IsDir() {
		return Launch{}, &UserError{
			Titel: "Spielordner nicht gefunden.",
			Was:   "Der Ordner \"" + ordner + "\" existiert nicht oder ist kein Ordner.",
			Jetzt: "Prüfe den Pfad und gib den Spielordner von Hand erneut ein. Du findest ihn in Steam über Rechtsklick auf das Spiel -> Verwalten -> Lokale Dateien durchsuchen.",
			Grund: err,
		}
	}
	if entpackBasis == "" {
		entpackBasis = StandardEntpackBasis()
	}

	var mcpbFehler []string
	for _, mcpb := range FindeMcpbDateien(ordner) {
		launch, err := ErkenneMcpb(mcpb, entpackBasis)
		if err == nil {
			return launch, nil
		}
		mcpbFehler = append(mcpbFehler, err.Error())
	}

	if prog := FindeCliProgramm(ordner); prog != "" {
		args := []string{"pilot", "guide", CompanionPlaceholder}
		if istGuModder(filepath.Base(prog)) {
			args = []string{"mcp", "pilot"}
		}
		return Launch{
			Kind:    KindCLI,
			Command: prog,
			Args:    args,
			Dir:     ordner,
			Source:  prog,
		}, nil
	}

	fehler := AnschlussFehltError(ordner)
	if len(mcpbFehler) > 0 {
		fehler.Was = "Es liegt eine .mcpb-Datei im Ordner, aber sie liess sich nicht auswerten: " + strings.Join(mcpbFehler, " | ") + " Ein passendes Programm mit \"mcp\", \"pilot\" oder \"modder\" im Namen wurde nicht gefunden."
	}
	return Launch{}, fehler
}
