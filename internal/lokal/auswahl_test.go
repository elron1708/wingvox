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
	if StandardModell().Veraltet || LeichtModell().Veraltet {
		t.Error("empfohlenes Modell ist als ueberholt markiert")
	}
}

func TestAuswahlBleibtUebersichtlich(t *testing.T) {
	if n := len(Auswahl(func(string) bool { return false })); n != 3 {
		t.Errorf("%d Modelle zur Auswahl, erwartet 3", n)
	}
}
