package main

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/lokal"
)

func TestWebPatch(t *testing.T) {
	emp := lokal.EmpfehlungFuer(12, true)
	c := config.Default()
	c.Anbieter, c.Schluessel, c.Modell = "groq", "gsk-geheim", "openai/gpt-oss-20b"
	c.Normalize()
	mach := func(c config.Config, s string, laeuft bool) (config.Config, error) {
		return wendePatchAn(c, json.RawMessage(s), laeuft, emp)
	}
	neu, err := mach(c, `{"anbieter":"nvidia"}`, false)
	if err != nil || neu.Schluessel != "" || neu.Modell != "" {
		t.Fatalf("fremder Schluessel darf nicht zum neuen Dienst wandern: %q %q %v", neu.Schluessel, neu.Modell, err)
	}
	neu.Schluessel = "nvapi-x"
	zurueck, _ := mach(neu, `{"anbieter":"groq"}`, false)
	if zurueck.Schluessel != "gsk-geheim" || zurueck.SchluesselAblage["nvidia"] != "nvapi-x" {
		t.Fatalf("Schluesselablage falsch: %+v", zurueck.SchluesselAblage)
	}
	pfad := filepath.Join(t.TempDir(), "config.json")
	if err := config.Save(pfad, zurueck); err != nil {
		t.Fatal(err)
	}
	if geladen, err := config.Load(pfad); err != nil || geladen.SchluesselAblage["nvidia"] != "nvapi-x" || geladen.Redselig != config.RedenSelten {
		t.Fatalf("nach dem Laden: %+v %v", geladen, err)
	}
	lok, _ := mach(c, `{"anbieter":"ollama"}`, false)
	if lok.Modell != emp.Modell.ID || lok.GrakaSchonen != emp.GrakaSchonen || lok.Schluessel != "" {
		t.Fatalf("lokal: %+v", lok)
	}
	crew, err := mach(c, `{"crew":["","Nova"," Sam ","","","","",""]}`, false)
	if err != nil || crew.BegleiterName != "Nova" || crew.Weitere[0] != "Sam" {
		t.Fatalf("Crew: %q %q %v", crew.BegleiterName, crew.Weitere, err)
	}
	if _, err := mach(c, `{"crew":["Nova","nova"]}`, false); err == nil {
		t.Fatal("doppelter Name muss abgelehnt werden")
	}
	if _, err := mach(c, `{"anbieter":"gemini"}`, true); err == nil {
		t.Fatal("Dienst darf im Betrieb nicht wechseln")
	}
	if x, err := mach(c, `{"redselig":"normal"}`, true); err != nil || x.Redselig != "normal" {
		t.Fatalf("Redseligkeit muss im Betrieb gehen: %v", err)
	}
}

func TestReservenUndFreieAnfragen(t *testing.T) {
	jetzt := time.Now()
	c := config.Default()
	c.Anbieter, c.SchluesselAblage = "openrouter", map[string]string{"groq": "x"}
	c.AnfragenDatum, c.AnfragenHeute, c.AnfragenJe = jetzt.Format("2006-01-02"), 20, map[string]int{"groq": 10}
	if n := freieAnfragen(c, c, jetzt); n != 30+90 {
		t.Fatalf("frei: %d", n)
	}
	if n := freieAnfragen(c, c, jetzt.Add(48*time.Hour)); n != 150 {
		t.Fatalf("neuer Tag: %d", n)
	}
	c.SchluesselAblage["nvidia"] = "y"
	if r := reserveDienste(c); len(r) != 2 || r[0] != "nvidia" || freieAnfragen(c, c, jetzt) != 0 {
		t.Fatalf("Reserven: %v", r)
	}
}

func TestZerlegeLogText(t *testing.T) {
	for _, f := range [][3]string{
		{"[Nova] Begleiter sagt: Kurs liegt an.", "Nova", "Kurs liegt an."},
		{"[Sam] Werkzeug order benutzt.", "Sam", "Werkzeug order benutzt."},
		{"Begleiter gestoppt.", "", "Begleiter gestoppt."},
	} {
		if p, r := zerlegeLogText(f[0]); p != f[1] || r != f[2] {
			t.Errorf("%q -> %q %q", f[0], p, r)
		}
	}
}
