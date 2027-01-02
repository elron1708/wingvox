package systemwerte

import (
	"testing"
	"time"
)

func TestBilderUndRuckler(t *testing.T) {
	b, jetzt := &bilder{}, time.Date(2027, 1, 2, 18, 0, 0, 0, time.UTC)
	nr := uint32(4294967290) // laeuft ueber
	weiter := func(anzahl int, abstand time.Duration) {
		for range anzahl {
			jetzt = jetzt.Add(abstand)
			nr++
			b.stand(nr, jetzt)
			b.stand(nr, jetzt.Add(time.Millisecond)) // dasselbe Bild noch einmal gelesen
		}
	}
	if b.hole(jetzt) != nil {
		t.Error("noch nichts gemessen")
	}
	weiter(51, 20*time.Millisecond)
	if z := b.hole(jetzt); z["je_sekunde"] != 50.0 || z["ruckler"] != 0 || z["laengstes_ms"] != int64(20) {
		t.Errorf("fluessig: %v", z)
	}
	weiter(1, 120*time.Millisecond)
	if z := b.hole(jetzt); z["ruckler"] != 1 || z["laengstes_ms"] != int64(120) || len(z["ruckler_um"].([]string)) != 1 {
		t.Errorf("Ruckler: %v", z)
	}
	if z := b.hole(jetzt.Add(2 * time.Second)); z["laengstes_ms"] != int64(2000) {
		t.Errorf("haengt gerade: %v", z)
	}
	b.pause()
	jetzt = jetzt.Add(time.Minute)
	weiter(1, time.Millisecond)
	if z := b.hole(jetzt); z != nil {
		t.Errorf("die Pause im Hintergrund ist kein Ruckler: %v", z)
	}
}
