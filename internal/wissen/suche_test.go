package wissen

import (
	"strings"
	"testing"
)

func TestDeutscheFrageFindetEnglischesHandbuch(t *testing.T) {
	h := &Index{}
	h.Einlesen("# Trade\nSell cargo at a station market. The price depends on demand.\n# Boarding\nBoarding a ship needs marines and a broken shield. What was it, die, war.")
	for frage, soll := range map[string]string{
		"Wie kann ich hier meine Fracht verkaufen?": "Sell cargo", "Was muss ich beim Entern beachten?": "marines"} {
		if treffer := h.Durchsuchen(frage); !strings.Contains(treffer, soll) {
			t.Errorf("%s -> %q", frage, treffer)
		}
	}
	if b := Suchbegriffe("Wie geht das denn?"); b != "" {
		t.Errorf("Fuellwoerter bleiben uebrig: %q", b)
	}
}
