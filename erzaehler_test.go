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
