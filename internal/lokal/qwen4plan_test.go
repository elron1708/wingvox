package lokal

import "testing"

func TestQwen4PlanLaesstPlatz(t *testing.T) {
	for _, karte := range []float64{0, 2, 3.8, 4, 5.3, 8, 12, 13.4, 24} {
		for _, ram := range []float64{0, 3, 5.5, 6, 10, 16, 40} {
			p := PlaneQwen4(karte, ram)
			if !p.Geht {
				continue
			}
			if p.KarteBedarf > karte-luftKarte+1e-9 || p.RAMBedarf > ram-luftRAM+1e-9 {
				t.Errorf("%v/%v: %+v braucht zu viel", karte, ram, p)
			}
			if p.AufKarte > 0 && p.KarteBedarf > karte-luftExperten+1e-9 {
				t.Errorf("%v/%v: %+v laesst dem Spiel zu wenig Karte", karte, ram, p)
			}
			if aufKarte := float64(p.AufKarte) * qwen4Schicht; !p.VonSSD && aufKarte+p.CacheGB < 9.5-1e-9 {
				t.Errorf("%v/%v: es fehlen Experten: %+v", karte, ram, p)
			}
		}
	}
}

func TestQwen4NachKarteUndArbeitsspeicher(t *testing.T) {
	for _, karte := range []float64{8, 12, 16, 24} {
		for _, ram := range []float64{16, 32} {
			p := SchaetzeQwen4(karte, ram)
			t.Logf("%2.0f GB Karte, %2.0f GB RAM: %+v", karte, ram, p)
			if p.Geht != (karte >= 16 && ram == 32) {
				t.Errorf("%v/%v unerwartet: %+v", karte, ram, p)
			}
		}
	}
	if p := SchaetzeQwen4(24, 32); p.AufKarte < 30 || p.VonSSD {
		t.Errorf("auf 24 GB soll fast alles auf die Karte: %+v", p)
	}
}
