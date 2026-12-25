// Package config verwaltet die lokale Konfigurationsdatei (config.json) des
// Wingvox. Sie liegt neben der Programmdatei. Der API-Schluessel
// wird nur lokal gespeichert und niemals protokolliert.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// dateiMutex schuetzt Laden und Speichern innerhalb des Prozesses. Unter
// Windows wuerde ein gleichzeitiges Umbenennen und Lesen sonst gelegentlich an
// Dateisperren scheitern.
var dateiMutex sync.RWMutex

// DateiName ist der Standardname der Konfigurationsdatei.
const DateiName = "config.json"

// StandardWarteSekunden ist der Standard fuer wait seconds=... (Fallback,
// wenn wait continuous=true nicht geht). In den Mehr-Einstellungen aenderbar.
const StandardWarteSekunden = 300

// Redseligkeit: wie oft sich Begleiter ungefragt melden duerfen.
const (
	RedenAnfrage = "anfrage" // nur antworten, wenn der Spieler spricht
	RedenSelten  = "selten"  // Standard: Gefahr und Wichtiges, sonst still
	RedenNormal  = "normal"  // gespraechig, braucht mehr Anfragen
)

// Config ist die gespeicherte Einstellung. Die JSON-Namen sind deutsch und
// stabil, damit Anleitung und Oberflaeche dieselben Begriffe nutzen.
type Config struct {
	Anbieter                string            `json:"anbieter"`           // Preset-Kennung, z. B. "gemini", "openrouter", "custom", "ollama"
	Schluessel              string            `json:"schluessel"`         // API-Schluessel (nur lokal, nie ins Protokoll)
	Modell                  string            `json:"modell"`             // Modellname; leer = Standard des Presets
	BasisURL                string            `json:"basisUrl,omitempty"` // nur fuer "custom" (freier OpenAI-kompatibler Endpunkt)
	Weitere                 [7]string         `json:"weitere"`
	BegleiterName           string            `json:"begleiterName"`           // Name des Begleiters, wie im Spiel angelegt
	BildschirmAnsehen       bool              `json:"bildschirmAnsehen"`       // look-Schalter, Standard AUS
	WarteSekunden           int               `json:"warteSekunden"`           // Fallback-Wartezeit fuer wait seconds=...
	AnfragenDatum           string            `json:"anfragenDatum,omitempty"` // Tag (JJJJ-MM-TT) des OpenRouter-Zaehlers
	AnfragenHeute           int               `json:"anfragenHeute,omitempty"` // OpenRouter-Anfragen am AnfragenDatum
	GrakaSchonen            string            `json:"grakaSchonen,omitempty"`  // "ausgewogen" (Standard, GPU) oder "leise" (nur CPU, num_gpu=0)
	SpielOrdner             string            `json:"spielOrdner,omitempty"`   // von Hand gewaehlter Spielordner
	EinfuehrungZu           bool              `json:"einfuehrungZu,omitempty"` // gefuehrter Start eingeklappt
	Sprache                 string            `json:"sprache,omitempty"`       // "de" (Standard) oder "en"
	NichtMehrFragen         bool              `json:"nichtMehrFragen,omitempty"`
	MinimierenTray          bool              `json:"minimierenTray,omitempty"`        // gemerkte X-Auswahl: true = Infobereich, false = beenden
	AutostartSpiel          bool              `json:"autostartSpiel,omitempty"`        // Begleiter automatisch starten, wenn das Spiel startet
	LokalEingerichtet       bool              `json:"lokalEingerichtet,omitempty"`     // Lokale KI wurde erfolgreich eingerichtet
	AutoUpdate              bool              `json:"autoUpdate"`                      // Automatische Updates laden und einspielen (Standard AN)
	SparModus               bool              `json:"sparModus,omitempty"`             // Extra sparsam: kuerzerer Verlauf (6 Nachrichten, 280 Zeichen)
	Redselig                string            `json:"redselig,omitempty"`              // "anfrage", "selten" (Standard) oder "normal"
	KlassischeOberflaeche   bool              `json:"klassischeOberflaeche,omitempty"` // altes Windows-Fenster statt der neuen Oberflaeche
	AnfragenJe              map[string]int    `json:"anfragenJe,omitempty"`            // Anfragen am AnfragenDatum je Dienst (ausser OpenRouter)
	GrakaUmgestellt         bool              `json:"grakaUmgestellt,omitempty"`       // einmalig vom Prozessor zurueck auf die Grafikkarte
	StimmeTippZu            bool              `json:"stimmeTippZu,omitempty"`          // Hinweis auf die Stimme des Spiels weggeklickt
	GrosseSchrift           bool              `json:"grosseSchrift,omitempty"`         // bis v1.5.1, siehe Normalize
	Schriftstufe            int               `json:"schriftstufe,omitempty"`          // 0 normal, 1 gross, 2 sehr gross
	SchluesselAblage        map[string]string `json:"schluesselAblage,omitempty"`      // Schluessel der anderen Anbieter (geschuetzt wie Schluessel)
	FallbackLokal           bool              `json:"fallbackLokal,omitempty"`         // Bei Tageslimit automatisch auf lokale KI wechseln
	DunkelModus             bool              `json:"dunkelModus,omitempty"`           // Dunkles Design (Dark Mode)
	StorytellerAktiv        bool              `json:"storytellerAktiv,omitempty"`      // Erzähler (Storyteller) ebenfalls mit KI verbinden
	OnboardingAbgeschlossen bool              `json:"onboardingAbgeschlossen"`
	OnboardingSchritt       int               `json:"onboardingSchritt"`
	SpracheGewaehlt         bool              `json:"spracheGewaehlt"`
}

// Default liefert die Standardwerte: Gemini als Anbieter, look AN,
// 300 Sekunden Wartezeit, leerer Begleiter-Name.
func Default() Config {
	return Config{
		Anbieter:          "gemini",
		Modell:            "",
		Schluessel:        "",
		BasisURL:          "",
		BegleiterName:     "",
		BildschirmAnsehen: true,
		WarteSekunden:     StandardWarteSekunden,
		GrakaSchonen:      "ausgewogen",
		Sprache:           "de",
		AutoUpdate:        true,
	}
}

// Normalize korrigiert unplausible Werte (z. B. Wartezeit 0 oder negativ).
func (c *Config) Normalize() {
	c.Anbieter = strings.ToLower(strings.TrimSpace(c.Anbieter))
	c.Schluessel = strings.TrimSpace(c.Schluessel)
	c.Modell = strings.TrimSpace(c.Modell)
	c.BasisURL = strings.TrimSpace(c.BasisURL)
	c.BegleiterName = strings.TrimSpace(c.BegleiterName)
	c.SpielOrdner = strings.TrimSpace(c.SpielOrdner)
	if c.Anbieter == "" {
		c.Anbieter = "gemini"
	}
	if c.GrosseSchrift {
		c.GrosseSchrift, c.Schriftstufe = false, max(c.Schriftstufe, 1)
	}
	c.Schriftstufe = min(max(c.Schriftstufe, 0), 2)
	if c.WarteSekunden <= 0 {
		c.WarteSekunden = StandardWarteSekunden
	}
	if c.WarteSekunden > 3600 {
		c.WarteSekunden = 3600
	}
	c.GrakaSchonen = strings.ToLower(strings.TrimSpace(c.GrakaSchonen))
	if c.GrakaSchonen != "leise" {
		c.GrakaSchonen = "ausgewogen"
	}
	c.Sprache = strings.ToLower(strings.TrimSpace(c.Sprache))
	if c.Sprache != "en" {
		c.Sprache = "de"
	}
	c.Redselig = strings.ToLower(strings.TrimSpace(c.Redselig))
	if c.Redselig != RedenAnfrage && c.Redselig != RedenNormal {
		c.Redselig = RedenSelten
	}
	if c.AnfragenHeute < 0 {
		c.AnfragenHeute = 0
	}
}

// DefaultPath liefert den Ort der config.json: neben der .exe bzw. im
// Programmordner. Mit GALAXY_SPAR_CONFIG laesst sich der Pfad fuer Tests
// oder Hand-Eingabe ueberschreiben. Bei "go run" liegt die exe in einem
// temporaeren go-build-Ordner; dann wird der aktuelle Arbeitsordner genutzt.
func DefaultPath() string {
	if p := strings.TrimSpace(os.Getenv("GALAXY_SPAR_CONFIG")); p != "" {
		return p
	}
	if exe, err := os.Executable(); err == nil {
		if real, e := filepath.EvalSymlinks(exe); e == nil {
			exe = real
		}
		dir := filepath.Dir(exe)
		tmp := filepath.Clean(os.TempDir())
		if dir != "" && !strings.Contains(dir, "go-build") && !strings.HasPrefix(filepath.Clean(dir), tmp+string(filepath.Separator)) {
			return filepath.Join(dir, DateiName)
		}
	}
	if wd, err := os.Getwd(); err == nil {
		return filepath.Join(wd, DateiName)
	}
	return DateiName
}

// Load liest die Konfiguration. Fehlt die Datei, kommen die Standardwerte
// zurueck (kein Fehler). Eine kaputte Datei liefert einen verstaendlichen Fehler.
func Load(path string) (Config, error) {
	if strings.TrimSpace(path) == "" {
		path = DefaultPath()
	}
	dateiMutex.RLock()
	defer dateiMutex.RUnlock()
	return readConfig(path)
}
func readConfig(path string) (Config, error) {
	cfg := Default()
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("Die Einstellungsdatei konnte nicht gelesen werden (%s). Was du jetzt tust: Pruefe, ob der Ordner beschreibbar ist.", filepath.Base(path))
	}
	daten, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	_ = f.Close()
	if err != nil {
		return cfg, fmt.Errorf("Die Einstellungsdatei konnte nicht gelesen werden (%s). Was du jetzt tust: Pruefe, ob der Ordner beschreibbar ist.", filepath.Base(path))
	}
	if len(daten) > 1<<20 {
		return Default(), fmt.Errorf("Die Einstellungsdatei %s ist beschaedigt (zu gross). Was du jetzt tust: Datei loeschen oder umbenennen, das Programm legt dann eine neue an.", filepath.Base(path))
	}
	if len(strings.TrimSpace(string(daten))) == 0 {
		return cfg, nil
	}
	if err := json.Unmarshal(daten, &cfg); err != nil {
		return Default(), fmt.Errorf("Die Einstellungsdatei %s ist beschaedigt (kein gueltiges JSON). Was du jetzt tust: Datei loeschen oder umbenennen, das Programm legt dann eine neue an.", filepath.Base(path))
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(daten, &fields) == nil {
		// Bestehende Konfigurationen aus Versionen vor dem Onboarding gelten
		// als eingerichtet; nur ein wirklich frischer Start zeigt das Onboarding.
		_, hatAbgeschlossen := fields["onboardingAbgeschlossen"]
		_, hatSchritt := fields["onboardingSchritt"]
		_, hatSpracheFlag := fields["spracheGewaehlt"]
		if !hatAbgeschlossen && !hatSchritt && !hatSpracheFlag {
			for _, k := range []string{"schluessel", "begleiterName", "sprache", "modell", "weitere", "lokalEingerichtet", "basisUrl", "spielOrdner"} {
				if _, ok := fields[k]; ok {
					cfg.OnboardingAbgeschlossen = true
					break
				}
			}
		}
		if _, hat := fields["spracheGewaehlt"]; !hat {
			if _, ok := fields["sprache"]; ok {
				cfg.SpracheGewaehlt = true
			}
		}
	}
	cfg.Normalize()
	key, err := secret(cfg.Schluessel, false)
	if err != nil {
		return Default(), err
	}
	cfg.Schluessel = key
	if cfg.SchluesselAblage, err = ablage(cfg.SchluesselAblage, false); err != nil {
		return Default(), err
	}
	return cfg, nil
}

// Save schreibt die Konfiguration mit Rechten 0600 (nur der eigene Benutzer).
func Save(path string, cfg Config) error {
	if strings.TrimSpace(path) == "" {
		path = DefaultPath()
	}
	dateiMutex.Lock()
	defer dateiMutex.Unlock()
	old, err := readConfig(path)
	if err != nil {
		return err
	}
	if old.AnfragenDatum > cfg.AnfragenDatum || old.AnfragenDatum == cfg.AnfragenDatum && old.AnfragenHeute > cfg.AnfragenHeute {
		cfg.AnfragenDatum = old.AnfragenDatum
		cfg.AnfragenHeute = old.AnfragenHeute
	}
	if old.AnfragenDatum == cfg.AnfragenDatum {
		cfg.AnfragenJe = old.AnfragenJe
	} else {
		cfg.AnfragenJe = nil
	}
	return writeConfig(path, cfg)
}

// ZaehleDienst zaehlt eine Anfrage an einen Dienst mit und liefert den Stand von heute.
func ZaehleDienst(path, day, dienst string) (int, error) {
	dateiMutex.Lock()
	defer dateiMutex.Unlock()
	c, err := readConfig(path)
	if err != nil {
		return 0, err
	}
	if c.AnfragenDatum != day {
		c.AnfragenDatum, c.AnfragenHeute, c.AnfragenJe = day, 0, nil
	}
	if dienst == "openrouter" {
		c.AnfragenHeute++
		return c.AnfragenHeute, writeConfig(path, c)
	}
	if c.AnfragenJe == nil {
		c.AnfragenJe = map[string]int{}
	}
	c.AnfragenJe[dienst]++
	return c.AnfragenJe[dienst], writeConfig(path, c)
}

func Reserve(path, day string, limit int) (int, error) {
	if path == "" {
		path = DefaultPath()
	}
	dateiMutex.Lock()
	defer dateiMutex.Unlock()
	c, err := readConfig(path)
	if err != nil {
		return 0, err
	}
	if c.AnfragenDatum != day {
		c.AnfragenDatum = day
		c.AnfragenHeute = 0
		c.AnfragenJe = nil
	}
	if c.AnfragenHeute >= limit {
		return 0, fmt.Errorf("OpenRouter: Tageslimit von %d Anfragen erreicht.", limit)
	}
	c.AnfragenHeute++
	return c.AnfragenHeute, writeConfig(path, c)
}

// ablage schuetzt bzw. entschluesselt die abgelegten Schluessel in einer Kopie.
func ablage(m map[string]string, encrypt bool) (map[string]string, error) {
	if len(m) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		w, err := secret(v, encrypt)
		if err != nil {
			return nil, err
		}
		out[k] = w
	}
	return out, nil
}

func writeConfig(path string, cfg Config) error {
	cfg.Normalize()
	key, err := secret(cfg.Schluessel, true)
	if err != nil {
		return err
	}
	cfg.Schluessel = key
	if cfg.SchluesselAblage, err = ablage(cfg.SchluesselAblage, true); err != nil {
		return err
	}
	daten, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	daten = append(daten, '\n')
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("Einstellungsordner konnte nicht angelegt werden: %w", err)
		}
	}
	// Eindeutige Temporärdatei: Controller (Tageszähler) und Oberfläche können
	// gleichzeitig speichern; ein fester Name ".tmp" würde sich gegenseitig
	// überschreiben.
	tmpf, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("Einstellungen konnten nicht gespeichert werden: %w", err)
	}
	tmp := tmpf.Name()
	erfolg := false
	defer func() {
		if !erfolg {
			_ = os.Remove(tmp)
		}
	}()
	if err := tmpf.Chmod(0o600); err != nil {
		_ = tmpf.Close()
		return fmt.Errorf("Einstellungen konnten nicht gespeichert werden: %w", err)
	}
	if _, err := tmpf.Write(daten); err != nil {
		_ = tmpf.Close()
		return fmt.Errorf("Einstellungen konnten nicht gespeichert werden: %w", err)
	}
	if err := tmpf.Close(); err != nil {
		return fmt.Errorf("Einstellungen konnten nicht gespeichert werden: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("Einstellungen konnten nicht gespeichert werden: %w", err)
	}
	erfolg = true
	_ = os.Chmod(path, 0o600)
	return nil
}

func (c Config) Crew() ([]string, error) {
	var names []string
	for _, n := range append([]string{c.BegleiterName}, c.Weitere[:]...) {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		for _, old := range names {
			if strings.EqualFold(old, n) {
				return nil, fmt.Errorf("Name doppelt vergeben: %s", n)
			}
		}
		names = append(names, n)
	}
	if strings.TrimSpace(c.BegleiterName) == "" {
		return nil, errors.New("Bitte den ersten Begleiter unter Einrichtung benennen.")
	}
	if c.StorytellerAktiv {
		hatStory := false
		for _, old := range names {
			if strings.EqualFold(old, "Storyteller") || strings.EqualFold(old, "Erzähler") {
				hatStory = true
				break
			}
		}
		if !hatStory {
			names = append(names, "Storyteller")
		}
	}
	return names, nil
}

// OnboardingNoetig meldet, ob beim Start noch das Onboarding-Fenster faellig ist.
func (c Config) OnboardingNoetig() bool { return !c.OnboardingAbgeschlossen }

// OnboardingFortschritt merkt sich den zuletzt erreichten Schritt (0..6).
func (c *Config) OnboardingFortschritt(schritt int) {
	if schritt < 0 {
		schritt = 0
	}
	if schritt > 6 {
		schritt = 6
	}
	c.OnboardingSchritt = schritt
}

// OnboardingAbschliessen setzt das Flag und leert den Fortschritt.
func (c *Config) OnboardingAbschliessen() {
	c.OnboardingAbgeschlossen = true
	c.OnboardingSchritt = 0
}

// OnboardingNeuStarten setzt Fortschritt und Abschluss zurueck.
func (c *Config) OnboardingNeuStarten() {
	c.OnboardingAbgeschlossen = false
	c.OnboardingSchritt = 0
	c.SpracheGewaehlt = false
}
