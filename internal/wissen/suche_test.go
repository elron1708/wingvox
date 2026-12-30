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

func TestStichwortseiten(t *testing.T) {
	var seiten []Seite
	for i := 0; i < 70; i++ {
		seiten = append(seiten, Seite{"Kapitel", "Seite", "Das Schiff und die Station."})
	}
	seiten = append(seiten, Seite{"Fliegen", "Dein Bildschirm", "Rote Markierungen auf dem Radar sind Feinde."})
	if got := Stichwortseiten(seiten, "Was heißen die Punkte auf dem Radar?"); len(got) != 1 || got[0].Titel != "Dein Bildschirm" {
		t.Errorf("Radar steht unter Dein Bildschirm: %v", got)
	}
	if got := Stichwortseiten(seiten, "Wie zähme ich ein Pferd auf dem Schiff?"); len(got) != 0 {
		t.Errorf("dazu steht nichts im Handbuch, gewählt: %v", got)
	}
}

func TestStellenUndTasten(t *testing.T) {
	seiten := []Seite{
		{Titel: "Dein Bildschirm", Text: "Unten links ist dein Schiff. Wenn der Rumpf aufgebraucht ist, ist das Schiff verloren.\nF12: Steuerungshilfe"},
		{Titel: "Ziele", Text: "Erfasse einen Feind.\nR: Nächster Feind\nSHIFT + A: Autopilot\nLinke Maustaste: Feuern"},
		{Titel: "Handel", Text: "Kaufe Waren billig.\nR: Nächster Feind\nMerke: Preise schwanken."},
	}
	if got := Tasten(seiten); len(got) != 4 {
		t.Errorf("Tasten: %q", got)
	}
	for i := 0; i < 60; i++ {
		seiten = append(seiten, Seite{Text: "Hier steht etwas ganz anderes über ein Schiff."})
	}
	got := Stellen(seiten, "Was passiert, wenn der Rumpf von meinem Schiff verloren geht?", 2)
	if len(got) == 0 || !strings.Contains(got[0], "Rumpf aufgebraucht") {
		t.Errorf("Stellen: %q", got)
	}
}
