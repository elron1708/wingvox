package main

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/kitest"
	"galaxyspar/internal/lokal"
	"galaxyspar/internal/provider"
	"galaxyspar/internal/webui"
)

func TestWebPatch(t *testing.T) {
	emp := lokal.EmpfehlungFuer(12, true)
	c := config.Default()
	c.Anbieter, c.Schluessel, c.Modell = "cerebras", "csk-geheim", "gpt-oss-120b"
	c.Normalize()
	mach := func(c config.Config, s string, laeuft bool) (config.Config, error) {
		return wendePatchAn(c, json.RawMessage(s), laeuft, emp)
	}
	neu, err := mach(c, `{"anbieter":"deepseek"}`, false)
	if err != nil || neu.Schluessel != "" || neu.Modell != "" {
		t.Fatalf("fremder Schluessel darf nicht zum neuen Dienst wandern: %q %q %v", neu.Schluessel, neu.Modell, err)
	}
	neu.Schluessel = "ds-x"
	zurueck, _ := mach(neu, `{"anbieter":"cerebras"}`, false)
	if zurueck.Schluessel != "csk-geheim" || zurueck.SchluesselAblage["deepseek"] != "ds-x" {
		t.Fatalf("Schluesselablage falsch: %+v", zurueck.SchluesselAblage)
	}
	pfad := filepath.Join(t.TempDir(), "config.json")
	if err := config.Save(pfad, zurueck); err != nil {
		t.Fatal(err)
	}
	if geladen, err := config.Load(pfad); err != nil || geladen.SchluesselAblage["deepseek"] != "ds-x" {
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
	if _, err := mach(c, `{"anbieter":"deepseek"}`, true); err == nil {
		t.Fatal("Dienst darf im Betrieb nicht wechseln")
	}
	if hoch, err := mach(c, `{"openrouterLimit":1000}`, false); err != nil || hoch.OpenRouterLimit != 1000 {
		t.Fatalf("Tageslimit: %d %v", hoch.OpenRouterLimit, err)
	}
	if an, err := mach(c, `{"sparModus":true}`, true); err != nil || !an.SparModus {
		t.Fatalf("Sparen muss auch im Betrieb gehen: %v", err)
	}
}

func TestPruefungMitErzaehler(t *testing.T) {
	c, d := config.Default(), provider.Profil{Kostenlos: true}
	if p := berichtCloud(c, d, kitest.Probe{Story: true, Werkzeug: true, Sekunden: 1}, nil, time.Now()); !p.Gut {
		t.Fatalf("Storyteller braucht keinen Schiffsbefehl: %+v", p)
	}
	if p := berichtCloud(c, d, kitest.Probe{Werkzeug: true, Sekunden: 1}, nil, time.Now()); p.Gut {
		t.Fatalf("die Crew schon: %+v", p)
	}
	gut, schlecht := webui.KiPruefung{Gut: true, Titel: "x", Zeilen: []webui.Befund{{Gut: true, Text: "a"}}}, webui.KiPruefung{Titel: "y", Zeilen: []webui.Befund{{Text: "b"}}}
	if p := mitErzaehler(gut, schlecht, "de"); p.Gut || p.Titel == "x" || len(p.Zeilen) != 2 || p.Zeilen[1].Text != "Storyteller: b" {
		t.Fatalf("%+v", p)
	}
	if p := mitErzaehler(schlecht, gut, "de"); p.Gut || p.Titel != "y" {
		t.Fatalf("%+v", p)
	}
	if p := mitErzaehler(gut, gut, "en"); !p.Gut || !strings.Contains(p.Titel, "storyteller") {
		t.Fatalf("%+v", p)
	}
}

func TestReservenUndFreieAnfragen(t *testing.T) {
	jetzt := time.Now()
	c := config.Default()
	c.Anbieter = "openrouter"
	c.AnfragenDatum, c.AnfragenHeute = jetzt.Format("2006-01-02"), 20
	if n := freieAnfragen(c, c, jetzt); n != 30 {
		t.Fatalf("frei: %d", n)
	}
	if n := freieAnfragen(c, c, jetzt.Add(48*time.Hour)); n != 50 {
		t.Fatalf("neuer Tag: %d", n)
	}
	c.OpenRouterLimit = 1000
	if n := freieAnfragen(c, c, jetzt); n != 980 {
		t.Fatalf("hoeheres Limit: %d", n)
	}
	c.OpenRouterLimit = config.OhneLimit
	if n := freieAnfragen(c, c, jetzt); n != 0 {
		t.Fatalf("ohne Limit: %d", n)
	}
	c.OpenRouterLimit = 0
	// Cerebras kostet nach dem Testguthaben und springt darum nie von selbst ein.
	c.SchluesselAblage = map[string]string{"cloudflare": "x", "cerebras": "y"}
	if r := reserveDienste(c); len(r) != 1 || r[0] != "cloudflare" || freieAnfragen(c, c, jetzt) != 0 {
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

// Herausgenommene Dienste stehen nicht zur Wahl, ihr Name erscheint aber im Hinweis.
func TestEntfernteDienste(t *testing.T) {
	c := config.Default()
	c.Entfernt = []string{"nvidia", "gemini", "groq", "mistral", "openai", "anthropic", "xai", "opencode", "opencode-go"}
	for _, a := range webAnbieter("de", lokal.Empfehlung{}, func(string) bool { return false }, nil) {
		if slices.Contains(c.Entfernt, a.ID) {
			t.Errorf("%s steht noch zur Wahl", a.ID)
		}
	}
	for _, id := range c.Entfernt {
		if _, err := wendePatchAn(c, json.RawMessage(`{"anbieter":"`+id+`"}`), false, lokal.Empfehlung{}); err == nil || erzaehlerDienst(id) {
			t.Errorf("%s laesst sich noch waehlen", id)
		}
	}
	if n := webEinstellungen(c).Entfernt; len(n) != 9 || n[0] != "NVIDIA" || slices.Contains(n, "") {
		t.Errorf("Namen im Hinweis: %v", n)
	}
	if c, _ = wendePatchAn(c, json.RawMessage(`{"entferntGelesen":true}`), true, lokal.Empfehlung{}); len(c.Entfernt) != 0 {
		t.Error("der Hinweis laesst sich nicht schliessen")
	}
}

// Gemeldet von einem Spieler: Mit einem OpenRouter-Schluessel sprang die Wahl
// immer zurueck auf „OpenRouter (nur kostenlose Modelle)“.
func TestGewaehlterDienstBleibt(t *testing.T) {
	or, groq := "sk-or-v1-"+strings.Repeat("a", 40), "gsk_"+strings.Repeat("b", 30)
	for _, f := range []struct{ schluessel, gewaehlt, dienst, fremd string }{
		{or, "custom", "custom", ""},
		{or, provider.OpenRouterBezahlt, provider.OpenRouterBezahlt, ""},
		{or, "openrouter", "openrouter", ""},
		{or, "groq", "groq", "openrouter"},
		{groq, provider.OpenRouterBezahlt, provider.OpenRouterBezahlt, "groq"},
		{groq, "", "groq", ""},
		{"irgendwas", "deepseek", "deepseek", ""},
	} {
		if d, fremd := provider.DienstFuer(f.schluessel, f.gewaehlt); d != f.dienst || fremd != f.fremd {
			t.Errorf("%s bei %q: %q, fremd %q", f.schluessel[:6], f.gewaehlt, d, fremd)
		}
	}
}

func TestOpenRouterBezahltNutztDenselbenSchluessel(t *testing.T) {
	c := config.Default()
	c.Anbieter, c.Schluessel, c.LokalTrotzdem = "openrouter", "sk-or-x", true
	c, err := wendePatchAn(c, json.RawMessage(`{"anbieter":"`+provider.OpenRouterBezahlt+`"}`), false, lokal.Empfehlung{})
	if err != nil || c.Schluessel != "sk-or-x" || c.LokalTrotzdem {
		t.Fatalf("Schluessel nicht uebernommen: %q %v", c.Schluessel, err)
	}
	if r := reserveDienste(c); len(r) != 1 || r[0] != "openrouter" {
		t.Fatalf("kostenlose Reserve fehlt: %v", r)
	}
	c.SchluesselAblage = nil // nur beim bezahlten Weg eingetragen
	if c, _ = wendePatchAn(c, json.RawMessage(`{"anbieter":"openrouter"}`), false, lokal.Empfehlung{}); c.Schluessel != "sk-or-x" {
		t.Fatal("Rueckweg ohne Schluessel")
	}
	if r := reserveDienste(c); len(r) != 0 {
		t.Fatalf("ein bezahlter Dienst darf nie von selbst einspringen: %v", r)
	}
}

func TestKiBericht(t *testing.T) {
	jetzt := time.Now()
	c := config.Default()
	c.Anbieter, c.AnfragenDatum, c.AnfragenHeute = "openrouter", jetzt.Format("2006-01-02"), 15
	p, _ := provider.Preset("openrouter")
	text := func(k webui.KiPruefung) string {
		s := k.Titel
		for _, z := range k.Zeilen {
			s += "\n" + z.Text
		}
		return s
	}
	gut := berichtCloud(c, p, kitest.Probe{Modell: "x:free", Sekunden: 2, Befehl: true}, nil, jetzt)
	if !gut.Gut || !strings.Contains(text(gut), "15 von etwa 50") || !strings.Contains(text(gut), "kein Abo") {
		t.Errorf("guter Fall:\n%s", text(gut))
	}
	if b := berichtCloud(c, p, kitest.Probe{Sekunden: 2}, nil, jetzt); b.Gut {
		t.Error("nicht verstandener Befehl gilt als gut")
	}
	limit := berichtCloud(c, p, kitest.Probe{}, errors.New("OpenRouter: Tageslimit von 50 Anfragen erreicht."), jetzt)
	if limit.Gut || !strings.Contains(limit.Titel, "aufgebraucht") {
		t.Errorf("Tageslimit:\n%s", text(limit))
	}
	c.Sprache = "en"
	for _, k := range []webui.KiPruefung{
		berichtCloud(c, p, kitest.Probe{Befehl: true, Sekunden: 30}, nil, jetzt),
		berichtLokal(c, kitest.Bericht{}, lokal.Speicherlage{BelegtGB: 18, GesamtGB: 20}, true),
		berichtLokal(c, kitest.Bericht{Ergebnisse: []kitest.Ergebnis{{Richtig: true, Sekunden: 1}}}, lokal.Speicherlage{BelegtGB: 12, GesamtGB: 16}, false),
	} {
		if s := text(k); strings.ContainsAny(s, "äöüß") {
			t.Errorf("nicht uebersetzt:\n%s", s)
		}
	}
}

// Eigene KI: Wechselt die Adresse zu einem anderen Rechner, geht der alte
// Schluessel nicht mit. Der Storyteller kann sie allein benutzen.
func TestEigeneKi(t *testing.T) {
	nimm := func(c config.Config, s string) config.Config {
		t.Helper()
		c, err := wendePatchAn(c, json.RawMessage(s), false, lokal.Empfehlung{})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	c := nimm(config.Default(), `{"anbieter":"custom","basisUrl":"https://a.example/v1","modell":"m","schluessel":"geheim"}`)
	if c.Schluessel != "geheim" || c.Modell != "m" || fehltZumStart(c) != "" {
		t.Fatalf("%+v", c)
	}
	if n := nimm(c, `{"basisUrl":"https://a.example/v2"}`); n.Schluessel != "geheim" {
		t.Error("gleicher Rechner, Schluessel verloren")
	}
	if n := nimm(c, `{"basisUrl":"https://b.example/v1"}`); n.Schluessel != "" {
		t.Error("Schluessel an fremden Rechner")
	}
	s := config.Default()
	s.Anbieter, s.Modell = "ollama", "klein"
	s = nimm(s, `{"erzaehlerAnbieter":"custom","basisUrl":"https://a.example/v1","erzaehlerModell":"gross","erzaehlerSchluessel":"k"}`)
	e, ok := fuerErzaehler(s)
	if !ok || e.Anbieter != "custom" || e.BasisURL != "https://a.example/v1" || e.Modell != "gross" || e.Schluessel != "k" || s.Anbieter != "ollama" {
		t.Fatalf("%v %+v", ok, e)
	}
	if n := nimm(s, `{"basisUrl":"https://b.example/v1"}`); schluesselFuer(n, "custom") != "" {
		t.Error("Schluessel des Storytellers an fremden Rechner")
	}
}

func TestQwen4Runde(t *testing.T) {
	c := config.Default()
	c.Anbieter, c.Modell = "ollama", lokal.Qwen4ID
	if !istQwen4(c) {
		t.Fatal("nicht erkannt")
	}
	c.ErzaehlerAnbieter = config.ErzaehlerPC
	r := qwen4Runde(c)
	if istQwen4(r) || !r.LokalFrei || r.Anbieter != "custom" || r.BasisURL != lokal.Qwen4Basis {
		t.Errorf("Crew: %+v", r)
	}
	e := qwen4Erzaehler(r)
	if _, eigener := fuerErzaehler(e); eigener || e.Anbieter != "ollama" || e.LokalFrei {
		t.Errorf("der Storyteller soll gefuehrt mit Qwen4 spielen: %+v", e)
	}
	c.Modell = "wingvox-nemotron-bolt:e4b"
	if istQwen4(c) || qwen4Erzaehler(c).ErzaehlerAnbieter != config.ErzaehlerPC {
		t.Error("Nemotron wird wie Qwen4 behandelt")
	}
}
