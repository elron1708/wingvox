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
		if istSpielProzessZeile(zeile) {
			return true
		}
	}
	return false
}

// istSpielProzessZeile erkennt Galaxy Unwritten sowohl am Launcher-Namen
// ("Galaxy Unwritten.exe") als auch an der Unreal-Engine-Hauptdatei
// ("SpaceFreelancer-Win64-Shipping.exe").
func istSpielProzessZeile(zeile string) bool {
	z := strings.ToLower(zeile)
	if strings.Contains(z, "galaxy") && strings.Contains(z, "unwritten") {
		return true
	}
	return strings.Contains(z, "spacefreelancer")
}
