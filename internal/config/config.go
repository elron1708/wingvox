// Package config verwaltet die lokale Konfigurationsdatei (config.json) des
// Wingvox. Sie liegt neben der Programmdatei. Der API-Schluessel
// wird nur lokal gespeichert und niemals protokolliert.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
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

// Config ist die gespeicherte Einstellung. Die JSON-Namen sind deutsch und
// stabil, damit Anleitung und Oberflaeche dieselben Begriffe nutzen.
type Config struct {
	Anbieter          string `json:"anbieter"`                // Preset-Kennung, z. B. "gemini", "openrouter", "custom", "ollama"
	Schluessel        string `json:"schluessel"`              // API-Schluessel (nur lokal, nie ins Protokoll)
	Modell            string `json:"modell"`                  // Modellname; leer = Standard des Presets
	BasisURL          string `json:"basisUrl,omitempty"`      // nur fuer "custom" (freier OpenAI-kompatibler Endpunkt)
	BegleiterName     string `json:"begleiterName"`           // Name des Begleiters, wie im Spiel angelegt
	BildschirmAnsehen bool   `json:"bildschirmAnsehen"`       // look-Schalter, Standard AUS
	WarteSekunden     int    `json:"warteSekunden"`           // Fallback-Wartezeit fuer wait seconds=...
	AnfragenDatum     string `json:"anfragenDatum,omitempty"` // Tag (JJJJ-MM-TT) des OpenRouter-Zaehlers
	AnfragenHeute     int    `json:"anfragenHeute,omitempty"` // OpenRouter-Anfragen am AnfragenDatum
	GrakaSchonen      string `json:"grakaSchonen,omitempty"`  // "ausgewogen" (Standard, GPU) oder "leise" (nur CPU, num_gpu=0)
	SpielOrdner       string `json:"spielOrdner,omitempty"`   // von Hand gewaehlter Spielordner
	EinfuehrungZu     bool   `json:"einfuehrungZu,omitempty"` // gefuehrter Start eingeklappt
	Sprache           string `json:"sprache,omitempty"`       // "de" (Standard) oder "en"
	NichtMehrFragen   bool   `json:"nichtMehrFragen,omitempty"`
	MinimierenTray    bool   `json:"minimierenTray,omitempty"`    // gemerkte X-Auswahl: true = Infobereich, false = beenden
	AutostartSpiel    bool   `json:"autostartSpiel,omitempty"`    // Begleiter automatisch starten, wenn das Spiel startet
	LokalEingerichtet bool   `json:"lokalEingerichtet,omitempty"` // Lokale KI wurde erfolgreich eingerichtet
}

// Default liefert die Standardwerte: Gemini als Anbieter, look AUS,
// 300 Sekunden Wartezeit, leerer Begleiter-Name.
func Default() Config {
	return Config{
		Anbieter:          "gemini",
		Modell:            "",
		Schluessel:        "",
		BasisURL:          "",
		BegleiterName:     "",
		BildschirmAnsehen: false,
		WarteSekunden:     StandardWarteSekunden,
		GrakaSchonen:      "ausgewogen",
		Sprache:           "de",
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
	cfg := Default()
	daten, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("Die Einstellungsdatei konnte nicht gelesen werden (%s). Was du jetzt tust: Pruefe, ob der Ordner beschreibbar ist.", filepath.Base(path))
	}
	if len(strings.TrimSpace(string(daten))) == 0 {
		return cfg, nil
	}
	if err := json.Unmarshal(daten, &cfg); err != nil {
		return Default(), fmt.Errorf("Die Einstellungsdatei %s ist beschaedigt (kein gueltiges JSON). Was du jetzt tust: Datei loeschen oder umbenennen, das Programm legt dann eine neue an.", filepath.Base(path))
	}
	cfg.Normalize()
	return cfg, nil
}

// Save schreibt die Konfiguration mit Rechten 0600 (nur der eigene Benutzer).
func Save(path string, cfg Config) error {
	if strings.TrimSpace(path) == "" {
		path = DefaultPath()
	}
	dateiMutex.Lock()
	defer dateiMutex.Unlock()
	cfg.Normalize()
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
