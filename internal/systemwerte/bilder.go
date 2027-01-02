package systemwerte

import (
	"sync"
	"time"
)

// rucklerAb: So lange stand ein Bild, das man als Ruckler sieht. Bei 60 Bildern je
// Sekunde sind es sonst 17 ms.
const rucklerAb = 50 * time.Millisecond

// bilder sammelt zwischen zwei Messungen, wie fluessig das Spiel laeuft.
type bilder struct {
	mu       sync.Mutex
	nummer   uint32
	letztes  time.Time // wann sich die Nummer zuletzt aenderte
	gezaehlt uint32
	dauer    time.Duration
	laengste time.Duration
	ruckler  []string // wann sie endeten, hoechstens zehn
	anzahl   int
}

// stand meldet die laufende Bildnummer, alle paar Millisekunden.
func (b *bilder) stand(nummer uint32, jetzt time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.letztes.IsZero() {
		b.nummer, b.letztes = nummer, jetzt
		return
	}
	if nummer == b.nummer {
		return
	}
	stand := jetzt.Sub(b.letztes)
	b.gezaehlt += nummer - b.nummer
	b.dauer += stand
	b.laengste = max(b.laengste, stand)
	if stand >= rucklerAb {
		if b.anzahl++; len(b.ruckler) < 10 {
			b.ruckler = append(b.ruckler, jetzt.Format("15:04:05.000"))
		}
	}
	b.nummer, b.letztes = nummer, jetzt
}

// pause vergisst den Anfang: Im Hintergrund zeichnet das Spiel weniger, das ist
// kein Ruckler.
func (b *bilder) pause() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.letztes = time.Time{}
}

// hole nennt die Werte seit dem letzten Mal. Steht das Bild gerade, zaehlt das mit.
func (b *bilder) hole(jetzt time.Time) map[string]any {
	b.mu.Lock()
	defer b.mu.Unlock()
	laengste := b.laengste
	if !b.letztes.IsZero() {
		if steht := jetzt.Sub(b.letztes); steht >= rucklerAb {
			laengste = max(laengste, steht)
		}
	}
	if b.dauer == 0 && laengste == 0 {
		return nil
	}
	z := map[string]any{"laengstes_ms": laengste.Milliseconds(), "ruckler": b.anzahl}
	if b.dauer > 0 {
		z["je_sekunde"] = rund(float64(b.gezaehlt) / b.dauer.Seconds())
	}
	if len(b.ruckler) > 0 {
		z["ruckler_um"] = b.ruckler
	}
	b.gezaehlt, b.dauer, b.laengste, b.ruckler, b.anzahl = 0, 0, 0, nil, 0
	return z
}
