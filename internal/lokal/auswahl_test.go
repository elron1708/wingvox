package lokal

import "testing"

func TestUeberholteModelleNurWennInstalliert(t *testing.T) {
	alt := "qwen3:8b-q4_K_M"
	hat := func(liste []Modell) bool {
		for _, m := range liste {
			if m.ID == alt {
				return true
			}
		}
		return false
	}
	if hat(Auswahl(func(string) bool { return false })) {
		t.Error("ueberholtes Modell wird neuen Nutzern angeboten")
	}
	if !hat(Auswahl(func(id string) bool { return id == alt })) {
		t.Error("schon geladenes Modell fehlt in der Auswahl")
	}
	if StandardModell().Veraltet {
		t.Error("empfohlenes Modell ist als ueberholt markiert")
	}
}

func TestAuswahlBleibtUebersichtlich(t *testing.T) {
	if n := len(Auswahl(func(string) bool { return false })); n != 4 {
		t.Errorf("%d Modelle zur Auswahl, erwartet 4", n)
	}
}

// Kleine Karten bekommen das kleine Nemotron, und es braucht dort am wenigsten Platz.
func TestKleinesNemotron(t *testing.T) {
	m := StandardModell()
	if m.ID != nemotronKleinID || m.Vorlage != "gemma4" || m.Quelle == "" || !FesteBestaetigung(m.ID) || FesteBestaetigung(nemotronID) {
		t.Errorf("%+v", m)
	}
	for _, k := range Katalog[1:] {
		if BedarfGB(k.ID) <= BedarfGB(m.ID) {
			t.Errorf("%s braucht weniger als %s", k.ID, m.ID)
		}
	}
}
