package main

import (
	"testing"

	"galaxyspar/internal/provider"
	"galaxyspar/internal/texte"
)

// Alles, was die Seite zu einem Dienst zeigt, gibt es auch auf Englisch.
func TestDiensteAufEnglisch(t *testing.T) {
	for _, p := range provider.Presets() {
		for _, s := range []string{p.KostenSatz, p.KontoHinweis} {
			if s != "" && texte.T("en", s) == s {
				t.Errorf("%s: %q", p.ID, s)
			}
		}
	}
}
