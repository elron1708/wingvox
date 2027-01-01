package main

import (
	"encoding/json"
	"testing"

	"galaxyspar/internal/config"
	"galaxyspar/internal/lokal"
)

// Lokal denken nur Helfer und Begleiter, der Storyteller braucht einen eigenen Zugang.
func TestStorytellerNebenLokalerCrew(t *testing.T) {
	c := config.Default()
	c.Anbieter, c.Modell, c.FallbackLokal = "ollama", "klein", true
	if _, ok := fuerErzaehler(c); ok {
		t.Fatal("ohne Zugang gibt es keinen Dienst")
	}
	c, err := wendePatchAn(c, json.RawMessage(`{"erzaehlerAnbieter":"cerebras","erzaehlerSchluessel":"csk-x"}`), false, lokal.Empfehlung{})
	if err != nil {
		t.Fatal(err)
	}
	e, ok := fuerErzaehler(c)
	if !ok || e.Anbieter != "cerebras" || e.Schluessel != "csk-x" || e.Modell != "" || e.FallbackLokal {
		t.Fatalf("%v %+v", ok, e)
	}
	if c.Anbieter != "ollama" || c.Modell != "klein" || c.Schluessel != "" {
		t.Error("die Crew muss lokal bleiben")
	}
	if r := reserveDienste(c); len(r) != 0 {
		t.Errorf("der Zugang gehoert dem Storyteller, nicht der Crew: %v", r)
	}
	if w := webEinstellungen(c); !w.ErzaehlerBereit {
		t.Error("die Oberflaeche zeigt den Zugang nicht")
	}
	for _, falsch := range []string{"ollama", "gibtsnicht"} {
		if _, err := wendePatchAn(c, json.RawMessage(`{"erzaehlerAnbieter":"`+falsch+`"}`), false, lokal.Empfehlung{}); err == nil {
			t.Error(falsch)
		}
	}
	if _, err := wendePatchAn(c, json.RawMessage(`{"erzaehlerModell":"x"}`), true, lokal.Empfehlung{}); err == nil {
		t.Error("waehrend des Spiels gesperrt")
	}
	if !nurErzaehler(json.RawMessage(`{"erzaehlerAnbieter":"deepseek"}`)) || nurErzaehler(json.RawMessage(`{"erzaehlerAnbieter":"deepseek","modell":"x"}`)) {
		t.Error("nurErzaehler")
	}
	c.Anbieter = "openrouter" // denkt die Crew im Internet, denkt der Storyteller mit
	if _, ok := fuerErzaehler(c); ok {
		t.Error("eigener Zugang nur neben lokaler Crew")
	}
}

// Ein grosses Modell fuer alles nur, wenn es neben das Spiel auf die Karte passt.
func TestEinModellNurMitGenugGrafikspeicher(t *testing.T) {
	c := config.Default()
	c.Anbieter, c.Modell, c.ErzaehlerAnbieter, c.BegleiterName = "ollama", "klein", config.ErzaehlerPC, "Nova"
	c.StorytellerAktiv = true
	for _, f := range []struct {
		modell  string
		gb      int
		bekannt bool
		will    bool
	}{{"", 32, true, true}, {"", 24, true, false}, {"", 16, true, false}, {"", 32, false, false},
		{lokal.AllesModell24ID, 24, true, true}, {lokal.AllesModell24ID, 32, true, true}, {lokal.AllesModell24ID, 16, true, false}} {
		c, gross := c, lokal.ErzaehlerModellID
		if c.ErzaehlerModell = f.modell; f.modell != "" {
			gross = f.modell
		}
		n, ja := einModell(c, f.gb, f.bekannt)
		if ja != f.will || ja && (n.Modell != gross || n.Anbieter != "ollama") || !ja && n.Modell != "klein" {
			t.Errorf("%+v: %v %q", f, ja, n.Modell)
		}
		if e, ok := fuerErzaehler(n); !ok || e.Anbieter != "custom" || e.Modell != gross {
			t.Errorf("%+v: der Storyteller verliert sein Modell: %+v", f, e)
		}
	}
	ohne := c
	ohne.StorytellerAktiv = false
	if _, ja := einModell(ohne, 32, true); ja {
		t.Error("ohne Storyteller genügt der Crew das kleine Modell")
	}
	netz := c
	netz.ErzaehlerAnbieter = "cerebras"
	if _, ja := einModell(netz, 32, true); ja {
		t.Error("der Storyteller denkt im Internet")
	}
}

// Dan hatte einen Dienst fuer den Storyteller eingetragen und konnte nicht mehr
// zur KI der Crew zurueck.
func TestStorytellerZurueckZurCrewKI(t *testing.T) {
	c := config.Default()
	c.Anbieter, c.BasisURL, c.ErzaehlerAnbieter, c.ErzaehlerModell = "ollama", "https://a.example/v1", "custom", "gross"
	if _, ok := fuerErzaehler(c); !ok {
		t.Fatal("der eigene Dienst gilt nicht")
	}
	c, err := wendePatchAn(c, json.RawMessage(`{"erzaehlerAnbieter":""}`), false, lokal.Empfehlung{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := fuerErzaehler(c); ok || c.ErzaehlerAnbieter != "" {
		t.Fatalf("Storyteller läuft weiter über %q", c.ErzaehlerAnbieter)
	}
}
