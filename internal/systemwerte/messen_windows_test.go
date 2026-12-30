//go:build windows

package systemwerte

import (
	"encoding/json"
	"testing"
	"time"
)

func TestMisstDiesenPC(t *testing.T) {
	m := neuerMesser()
	defer m.schliesse()
	g := m.geraet()
	for ende := time.Now().Add(1200 * time.Millisecond); time.Now().Before(ende); { // etwas Last erzeugen
	}
	z := m.miss(true)
	a, _ := json.Marshal(g)
	b, err := json.Marshal(z)
	t.Logf("%s\n%s", a, b)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := z["cpu"].(float64); !ok || z["ram_mb"].(uint64) == 0 || g["ram_mb"].(uint64) == 0 {
		t.Fatalf("Prozessor oder Speicher fehlen: %s", b)
	}
	ich := z["programme"].(map[string]map[string]float64)[wingvox]
	if ich["ram_mb"] <= 0 || ich["cpu"] <= 0 || ich["cpu"] > 110 {
		t.Fatalf("eigener Verbrauch fehlt oder ist unglaubwuerdig: %s", b)
	}
}
