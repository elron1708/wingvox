package lokal

import (
	"slices"
	"testing"
)

func TestQwen4PlanLaesstPlatz(t *testing.T) {
	for karte := 0.0; karte < 30; karte += 0.5 {
		for ram := 0.0; ram < 40; ram += 0.5 {
			for _, vulkan := range []bool{false, true} {
				p := PlaneQwen4(karte, ram, vulkan)
				if p.Geht && (p.KarteBedarf > max(0, karte-luftKlein)+1e-9 || p.RAMBedarf > ram-luftRAM+1e-9) {
					t.Errorf("%v/%v: %+v braucht zu viel", karte, ram, p)
				}
			}
		}
	}
}

func TestQwen4NachKarteUndArbeitsspeicher(t *testing.T) {
	for _, karte := range []float64{8, 12, 16, 24, 32} {
		for _, ram := range []float64{16, 32} {
			p := SchaetzeQwen4(karte, ram)
			t.Logf("%2.0f GB Karte, %2.0f GB RAM: %+v", karte, ram, p)
			if p.Geht != (ram == 32) {
				t.Errorf("%v/%v unerwartet: %+v", karte, ram, p)
			}
		}
	}
}

// Die Werte aus der Runde mit Spiel auf der 16-GB-Karte.
func TestQwen4NebenDemSpiel(t *testing.T) {
	p := PlaneQwen4(6.3, 16, false)
	if p.CacheGB != 1 || p.VonSSD || !slices.Contains(p.Schalter(), "1024") || !slices.Contains(p.Schalter(), "--cpu-moe") {
		t.Errorf("%+v %v", p, p.Schalter())
	}
	if p := PlaneQwen4(5.2, 14, false); !p.Geht || p.CacheGB != 0.5 || !p.VonSSD {
		t.Errorf("wenig Platz: %+v", p)
	}
	if p := PlaneQwen4(4.2, 16, false); !p.Klein || p.CacheGB != 0.25 || !slices.Contains(p.Schalter(), "256") || !slices.Contains(p.Schalter(), "512") {
		t.Errorf("kleine Karte: %+v %v", p, p.Schalter())
	}
	if p := PlaneQwen4(3, 16, false); !p.Halb || !slices.Contains(p.Schalter(), "20") || slices.Contains(p.Schalter(), "99") || slices.Contains(Qwen4Schalter, "20") {
		t.Errorf("sehr kleine Karte: %+v %v", p, p.Schalter())
	}
	if p := PlaneQwen4(20, 15, false); !p.Ganz || slices.Contains(p.Schalter(), "--cpu-moe") {
		t.Errorf("grosse Karte: %+v", p)
	}
}

func TestQwen4OhnePlatzAufDerKarte(t *testing.T) {
	p := PlaneQwen4(0, 16, false)
	if !p.Prozessor || !p.Langsam() || p.Baustein() != "" || !slices.Contains(p.Schalter(), "none") || !slices.Contains(p.Schalter(), "150") {
		t.Errorf("ohne Karte: %+v %v", p, p.Schalter())
	}
	if p := PlaneQwen4(2, 16, false); !p.Prozessor || p.Baustein() != "cuda_v13" || slices.Contains(p.Schalter(), "none") {
		t.Errorf("fast ohne Karte: %+v %v", p, p.Schalter())
	}
}

func TestQwen4Vulkan(t *testing.T) {
	if p := PlaneQwen4(7, 18, true); p.CacheGB != 1.5 || p.Baustein() != "vulkan" || p.Langsam() {
		t.Errorf("AMD: %+v", p)
	}
	if p := PlaneQwen4(5.2, 18, true); p.CacheGB != 0 || p.Klein || slices.Contains(p.Schalter(), "--moe-cache-mib") {
		t.Errorf("AMD mit weniger Platz: %+v", p)
	}
}

// 20 Sekunden Wartezeit sind zu lang, dann lieber Nemotron.
func TestQwen4NichtVonDerSSDUeberlastet(t *testing.T) {
	if p := PlaneQwen4(8, 10, false); p.Geht {
		t.Errorf("zu wenig Arbeitsspeicher: %+v", p)
	}
}
