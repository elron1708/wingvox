package lokal

import (
	"slices"
	"testing"
)

func TestEigeneModelle(t *testing.T) {
	m, _ := ModellNachID(AllesModell24ID)
	got := EigeneModelle([]string{"qwen9:7b", m.ID, m.Quelle, "nomic-embed-text:latest", "a-modell:latest", "qwen9:7b"})
	if !slices.Equal(got, []string{"a-modell:latest", "qwen9:7b"}) {
		t.Fatal(got)
	}
}
