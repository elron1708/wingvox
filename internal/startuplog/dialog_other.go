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

// FehlerDialog gibt einen Text mit der Ursache aus.
func FehlerDialog(kurz string, err error) {
	ZeigeFehlerdialog("Wingvox – Fehler", dialogText(kurz, err))
}
