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

func TestStichwortseite(t *testing.T) {
	var seiten []Seite
	for i := 0; i < 70; i++ {
		seiten = append(seiten, Seite{"Kapitel", "Seite", "Das Schiff und die Station."})
	}
	seiten = append(seiten, Seite{"Fliegen", "Dein Bildschirm", "Rote Markierungen auf dem Radar sind Feinde."})
	if i := Stichwortseite(seiten, "Was heißen die Punkte auf dem Radar?"); i != 70 {
		t.Errorf("Radar steht auf Seite 70, nicht %d", i)
	}
	if i := Stichwortseite(seiten, "Wie zähme ich ein Pferd auf dem Schiff?"); i != -1 {
		t.Errorf("dazu steht nichts im Handbuch, gewählt: %d", i)
	}
}
