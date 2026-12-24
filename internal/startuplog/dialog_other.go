//go:build !windows

package startuplog

import (
	"fmt"
	"os"
)

// ZeigeFehlerdialog gibt den Fehler auf stderr aus.
func ZeigeFehlerdialog(titel, text string) {
	fmt.Fprintf(os.Stderr, "%s: %s\n", titel, text)
}

// UnterdrueckeDialoge ist ausserhalb von Windows ein No-op.
func UnterdrueckeDialoge(an bool) {}

// FehlerDialog gibt einen Text mit Ursache und Pfaden aus.
func FehlerDialog(kurz string, err error) {
	ZeigeFehlerdialog("Wingvox – Fehler", fmt.Sprintf("%s\n\nUrsache: %v\n\nProtokoll: %s\nFehlerdatei: %s", kurz, err, Path(), ErrorPath()))
}
