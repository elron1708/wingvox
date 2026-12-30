//go:build !windows

package lokal

import (
	"os"
	"strings"
)

// SpielLaeuft liefert auf Linux/macOS nur die Test-Simulation per Umgebungsvariable.
func SpielLaeuft() bool {
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("GALAXY_SPAR_SPIEL_LAEUFT"))); v == "1" || v == "true" || v == "ja" {
		return true
	}
	return false
}
