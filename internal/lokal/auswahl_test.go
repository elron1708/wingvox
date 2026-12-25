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

// Der Normalfall: 12 bis 16 GB Grafikspeicher. Die Karte gehoert dem Spiel.
func TestUeblicheGrafikkarten(t *testing.T) {
	alt := arbeitsspeicherGB
	defer func() { arbeitsspeicherGB = alt }()
	for _, vram := range []int{8, 12, 16} {
		for ram, soll := range map[int]string{16: LeichtModell().ID, 32: StandardModell().ID} {
			arbeitsspeicherGB = func() int { return ram }
			e := EmpfehlungFuer(vram, true)
			if e.Modell.ID != soll || e.GrakaSchonen != "leise" || GrakaReicht(vram, true) {
				t.Errorf("%d GB VRAM, %d GB RAM: %s/%s", vram, ram, e.Modell.ID, e.GrakaSchonen)
			}
			if n := len(Auswahl(func(string) bool { return false })); n != 2 {
				t.Errorf("%d GB RAM: %d Modelle zur Auswahl, erwartet 2", ram, n)
			}
		}
	}
}
