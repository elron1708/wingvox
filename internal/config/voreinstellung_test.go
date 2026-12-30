package config

import (
	"path/filepath"
	"slices"
	"testing"
)

// Herausgenommene Dienste verschwinden beim Laden samt Schluessel. Nur wer sie
// wirklich eingerichtet hatte, bekommt den Hinweis.
func TestEntfernteDienste(t *testing.T) {
	or := map[string]string{"nvidia": "nvapi-x", "openrouter": "sk-or-x"}
	for _, f := range []struct {
		name                string
		vorher              func(*Config)
		anbieter, schluess  string
		erzaehler, entfernt string
	}{
		{"Voreinstellung bis v1.5.6", func(c *Config) { c.Anbieter = "gemini" }, "openrouter", "", "", ""},
		{"eingerichtet", func(c *Config) { c.Anbieter, c.Schluessel, c.Modell = "groq", "gsk-x", "m" }, "openrouter", "", "", "groq"},
		{"nur Reserve", func(c *Config) { c.Schluessel, c.SchluesselAblage = "sk-or-y", or }, "openrouter", "sk-or-y", "", "nvidia"},
		{"anderer Zugang da", func(c *Config) { c.Anbieter, c.SchluesselAblage = "nvidia", or }, "openrouter", "sk-or-x", "", "nvidia"},
		{"Storyteller neben lokaler Crew", func(c *Config) {
			c.Anbieter, c.Modell, c.ErzaehlerAnbieter, c.SchluesselAblage = "ollama", "klein", "nvidia", or
		}, "ollama", "", "", "nvidia"},
		{"eigene KI bleibt", func(c *Config) {
			c.Anbieter, c.Schluessel, c.BasisURL, c.Modell = "custom", "k", "https://a.example/v1", "m"
		}, "custom", "k", "", ""},
		{"erlaubter Dienst bleibt", func(c *Config) { c.Anbieter, c.Schluessel, c.ErzaehlerAnbieter = "deepseek", "k", "literouter" }, "deepseek", "k", "literouter", ""},
	} {
		pfad := filepath.Join(t.TempDir(), "config.json")
		c := Default()
		f.vorher(&c)
		if err := Save(pfad, c); err != nil {
			t.Fatal(err)
		}
		for range 2 { // auch nach dem Speichern bleibt der Hinweis, bis er gelesen ist
			g, err := Load(pfad)
			if err != nil || g.Anbieter != f.anbieter || g.Schluessel != f.schluess || g.ErzaehlerAnbieter != f.erzaehler || g.SchluesselAblage["nvidia"] != "" {
				t.Errorf("%s: %+v, %v", f.name, g, err)
			}
			if soll := f.entfernt; (soll == "") != (len(g.Entfernt) == 0) || soll != "" && !slices.Equal(g.Entfernt, []string{soll}) {
				t.Errorf("%s: Hinweis %v", f.name, g.Entfernt)
			}
			if err := Save(pfad, g); err != nil {
				t.Fatal(err)
			}
		}
	}
}
