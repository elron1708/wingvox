package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOnboardingErsterStartFortschrittUndAbschluss(t *testing.T) {
	dir := t.TempDir()
	pfad := filepath.Join(dir, "config.json")
	cfg, err := Load(pfad)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.OnboardingNoetig() {
		t.Fatal("fehlende Konfiguration muss Onboarding zeigen")
	}
	cfg.OnboardingFortschritt(2)
	cfg.Sprache = "en"
	cfg.SpracheGewaehlt = true
	if err := Save(pfad, cfg); err != nil {
		t.Fatal(err)
	}
	geladen, err := Load(pfad)
	if err != nil {
		t.Fatal(err)
	}
	if !geladen.OnboardingNoetig() || geladen.OnboardingSchritt != 2 {
		t.Fatalf("Fortschritt nach Abbruch verloren: %+v", geladen)
	}
	geladen.OnboardingAbschliessen()
	if err := Save(pfad, geladen); err != nil {
		t.Fatal(err)
	}
	fertig, err := Load(pfad)
	if err != nil {
		t.Fatal(err)
	}
	if fertig.OnboardingNoetig() || fertig.OnboardingSchritt != 0 {
		t.Fatalf("Abschluss nicht gespeichert: %+v", fertig)
	}
	fertig.OnboardingNeuStarten()
	if err := Save(pfad, fertig); err != nil {
		t.Fatal(err)
	}
	neu, _ := Load(pfad)
	if !neu.OnboardingNoetig() || neu.OnboardingSchritt != 0 {
		t.Fatalf("Erneutes Aufrufen aus Einstellungen nicht moeglich: %+v", neu)
	}
}

func TestOnboardingMigrationAlteKonfiguration(t *testing.T) {
	dir := t.TempDir()
	pfad := filepath.Join(dir, "config.json")
	if err := os.WriteFile(pfad, []byte(`{"anbieter":"groq","schluessel":"x","begleiterName":"Ada","sprache":"en"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(pfad)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.OnboardingNoetig() {
		t.Fatal("bestehende Konfiguration aus v1.2.0 darf nicht als erster Start gelten")
	}
	if !cfg.SpracheGewaehlt {
		t.Fatal("vorhandene Sprache muss als gewaehlt gelten")
	}
}
