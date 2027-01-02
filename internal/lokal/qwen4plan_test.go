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
	p := PlaneQwen4(8.5, 16, false)
	if p.CacheGB != 1 || p.VonSSD || !slices.Contains(p.Schalter(), "1024") || !slices.Contains(p.Schalter(), "--cpu-moe") {
		t.Errorf("%+v %v", p, p.Schalter())
	}
	if p := PlaneQwen4(7.8, 14, false); !p.Geht || p.CacheGB != 0.5 || !p.VonSSD {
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

func TestQwen4MerktSichDieCrew(t *testing.T) {
	if s := PlaneQwen4(9.7, 19.3, false).Schalter(); s[slices.Index(s, "-cram")+1] != "3072" {
		t.Errorf("viel Arbeitsspeicher: %v", s)
	}
	if s := PlaneQwen4(8, 8, false).Schalter(); s[slices.Index(s, "-cram")+1] != "1024" || Qwen4Schalter[slices.Index(Qwen4Schalter, "-cram")+1] != "1024" {
		t.Errorf("wenig Arbeitsspeicher: %v", s)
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
	if p := PlaneQwen4(5.6, 18, true); p.CacheGB != 0 || p.Klein || slices.Contains(p.Schalter(), "--moe-cache-mib") {
		t.Errorf("AMD mit weniger Platz: %+v", p)
	}
}

// 20 Sekunden Wartezeit sind zu lang, dann lieber Nemotron.
func TestQwen4NichtVonDerSSDUeberlastet(t *testing.T) {
	if p := PlaneQwen4(8, 7, false); p.Geht {
		t.Errorf("zu wenig Arbeitsspeicher: %+v", p)
	}
	if p := PlaneQwen4(8, 10, true); p.Geht {
		t.Errorf("auf AMD nicht gemessen: %+v", p)
	}
}

// Dans Plan: Karte, Arbeitsspeicher, SSD. Mit 8 GB frei gemessen.
func TestQwen4InDreiStufen(t *testing.T) {
	p := PlaneQwen4(8, 8, false)
	s := p.Schalter()
	i := slices.Index(s, "--moe-cache-host-mib")
	if !p.Stufen || p.CacheGB != 0.5 || i < 0 || s[i+1] != "4096" || !slices.Contains(s, "400") {
		t.Errorf("%+v %v", p, s)
	}
	if p := PlaneQwen4(8, 13, false); !p.Geht || p.Stufen || slices.Contains(p.Schalter(), "--moe-cache-host-mib") {
		t.Errorf("mit genug Arbeitsspeicher ist das andere Programm schneller: %+v", p)
	}
}

// In beiden Mitschnitten blieben im engsten Moment ohne KI noch 5,8 GB Karte frei.
func TestQwen4LaesstDemSpielLuft(t *testing.T) {
	for frei, mindestens := range map[float64]float64{7.4: 2, 8.0: 2, 8.5: 1.5} {
		if rest := 5.8 - PlaneQwen4(frei, 16, false).KarteBedarf; rest < mindestens {
			t.Errorf("bei %.1f GB bleiben im engsten Moment nur %.1f GB", frei, rest)
		}
	}
}

func TestQwen4WirdKleiner(t *testing.T) {
	p, stufen := PlaneQwen4(10, 16, false), 0
	for {
		k, geht := p.Kleiner()
		if !geht {
			break
		}
		if k.KarteBedarf >= p.KarteBedarf || k.Langsam() && !p.Langsam() {
			t.Errorf("%+v -> %+v", p, k)
		}
		p, stufen = k, stufen+1
	}
	if stufen != 2 || !p.Klein {
		t.Errorf("%d Stufen, am Ende %+v", stufen, p)
	}
}
