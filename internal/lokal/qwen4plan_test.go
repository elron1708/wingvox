package lokal

import (
	"slices"
	"testing"
)

func TestQwen4PlanLaesstPlatz(t *testing.T) {
	for karte := 0.0; karte < 30; karte += 0.5 {
		for ram := 0.0; ram < 40; ram += 0.5 {
			p := PlaneQwen4(karte, ram)
			if p.Geht && (p.KarteBedarf > karte-luftKlein+1e-9 || p.RAMBedarf > ram-luftRAM+1e-9) {
				t.Errorf("%v/%v: %+v braucht zu viel", karte, ram, p)
			}
		}
	}
}

func TestQwen4NachKarteUndArbeitsspeicher(t *testing.T) {
	for _, karte := range []float64{8, 12, 16, 24, 32} {
		for _, ram := range []float64{16, 32} {
			p := SchaetzeQwen4(karte, ram)
			t.Logf("%2.0f GB Karte, %2.0f GB RAM: %+v", karte, ram, p)
			if p.Geht != (karte >= 16 && ram == 32) {
				t.Errorf("%v/%v unerwartet: %+v", karte, ram, p)
			}
		}
	}
}

// Die Werte aus der Runde mit Spiel auf der 16-GB-Karte.
func TestQwen4NebenDemSpiel(t *testing.T) {
	p := PlaneQwen4(6.3, 16)
	if p.CacheGB != 1 || p.VonSSD || !slices.Contains(p.Schalter(), "1024") || !slices.Contains(p.Schalter(), "--cpu-moe") {
		t.Errorf("%+v %v", p, p.Schalter())
	}
	if p := PlaneQwen4(5.2, 13); !p.Geht || p.CacheGB != 0.5 || !p.VonSSD {
		t.Errorf("wenig Platz: %+v", p)
	}
	if p := PlaneQwen4(4.2, 16); !p.Klein || p.CacheGB != 0.25 || !slices.Contains(p.Schalter(), "256") || !slices.Contains(p.Schalter(), "512") {
		t.Errorf("kleine Karte: %+v %v", p, p.Schalter())
	}
	if p := PlaneQwen4(3, 16); !p.Halb || !slices.Contains(p.Schalter(), "20") || slices.Contains(p.Schalter(), "99") || slices.Contains(Qwen4Schalter, "20") {
		t.Errorf("sehr kleine Karte: %+v %v", p, p.Schalter())
	}
	if p := PlaneQwen4(20, 15); !p.Ganz || slices.Contains(p.Schalter(), "--cpu-moe") {
		t.Errorf("grosse Karte: %+v", p)
	}
}
