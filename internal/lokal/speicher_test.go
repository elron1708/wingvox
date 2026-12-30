package lokal

import "testing"

func TestSpeicherlage(t *testing.T) {
	for _, f := range []struct {
		belegt, gesamt float64
		knapp, voll    bool
	}{
		{18, 20, true, false},   // Spieler mit 20 GB: Spiel allein belegt 90 %
		{12, 16, false, false},  // Dans Karte vor dem Laden
		{14.5, 16, true, false}, // Dans Karte mit geladenem Modell: laeuft gut
		{19.6, 20, true, true},  // Karte am Anschlag
		{3, 0, false, false},    // Kartengroesse unbekannt: nichts behaupten
	} {
		l := Speicherlage{f.belegt, f.gesamt}
		if l.Knapp(nemotronID) != f.knapp || l.Voll() != f.voll {
			t.Errorf("%+v: knapp %v, voll %v", l, l.Knapp(nemotronID), l.Voll())
		}
	}
}

// Die Messung darf nie abstuerzen, auch nicht auf Rechnern ohne Grafikkarte.
func TestGrafikBelegt(t *testing.T) {
	gb, ok := GrafikBelegtGB()
	t.Logf("belegt: %.2f GB, messbar: %v", gb, ok)
	if gb < 0 || gb > 1024 {
		t.Errorf("unmoeglicher Wert %v", gb)
	}
}
