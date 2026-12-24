package wissen

import (
	"strings"
	"testing"
)

func TestDurchsuchenCacheUndUmlaute(t *testing.T) {
	idx := &Index{Abschnitte: []Abschnitt{
		{Titel: "ÜBERSICHT", Text: "Der Begleiter hilft bei der Reise."},
		{Titel: "Triebwerke", Text: strings.Repeat("Ä"+"ö"+"ü", 30) + " Schubkraft."},
	}}
	if got := idx.Durchsuchen("begleiter"); !strings.Contains(got, "Reise") {
		t.Fatalf("Abschnitt nicht gefunden: %q", got)
	}
	// Einfuegen muss den Suchcache verwerfen.
	idx.Einlesen("# Neuer Abschnitt\n\nEin Sprungtriebwerk nutzt Wasserstoff.\n")
	if got := idx.Durchsuchen("wasserstoff"); !strings.Contains(got, "Sprungtriebwerk") {
		t.Fatalf("neuer Abschnitt nicht durchsuchbar: %q", got)
	}
	// Kuerzen darf nicht mitten in einem UTF-8-Zeichen schneiden.
	for _, r := range Kuerzen(strings.Repeat("ü", ErgebnisMaxZeichen+20), ErgebnisMaxZeichen) {
		if r == '\uFFFD' {
			t.Fatal("ungueltiges UTF-8-Zeichen im gekuerzten Text")
		}
	}
}

func TestUeberschriftMitUmlaut(t *testing.T) {
	if _, ok := alsUeberschrift("ÜBERSICHT"); !ok {
		t.Fatal("Grossschreibung mit Umlaut muss Ueberschrift sein")
	}
	if _, ok := alsUeberschrift("1. ERSTER SCHRITT"); ok {
		t.Fatal("nummerierte Zeile mit Punkt ist keine Ueberschrift")
	}
	idx := &Index{}
	idx.Einlesen("# Übersicht\nDer Text ohne Nummer ist ein Abschnitt.\n")
	if len(idx.Abschnitte) != 1 || idx.Abschnitte[0].Titel != "Übersicht" {
		t.Fatalf("unerwartete Abschnitte: %+v", idx.Abschnitte)
	}
}
