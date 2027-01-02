//go:build windows

package lokal

import (
	"os"
	"testing"
)

// Ohne Grafikkarte zaehlt nur, dass der Aufruf heil zurueckkommt.
func TestSpielVorrangStuerztNichtAb(t *testing.T) {
	p, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if text := spielVorrang(p); text == "" {
		t.Error("keine Auskunft")
	} else {
		t.Log(text)
	}
}
