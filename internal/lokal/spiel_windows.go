//go:build windows

package lokal

import (
	"os"
	"time"

	"galaxyspar/internal/winproc"
	"strings"
)

// SpielLaeuft erkennt unter Windows, ob der Spiel-Prozess laeuft (tasklist).
// GALAXY_SPAR_SPIEL_LAEUFT=1/true simuliert ein laufendes Spiel (auch fuer Tests).
func SpielLaeuft() bool {
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("GALAXY_SPAR_SPIEL_LAEUFT"))); v == "1" || v == "true" || v == "ja" {
		return true
	}
	out, err := winproc.OutputMitTimeout(4*time.Second, "tasklist", "/FO", "CSV", "/NH")
	if err != nil {
		return false
	}
	for _, zeile := range strings.Split(string(out), "\n") {
		zeile = strings.ToLower(zeile)
		// Galaxy Unwritten bzw. dessen Prozessnamen.
		if strings.Contains(zeile, "galaxy") && strings.Contains(zeile, "unwritten") {
			return true
		}
	}
	return false
}
