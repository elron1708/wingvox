// Package game findet das Spiel "Galaxy Unwritten" und den passenden
// MCP-Anschluss (eine .mcpb-Erweiterung oder ein Kommandozeilen-Programm).
package game

import "fmt"

// UserError ist ein Fehler mit einer fertigen, einfachen Erklaerung fuer die
// Oberflaeche: Titel, "Was das bedeutet" und "Was du jetzt tust".
type UserError struct {
	Titel string
	Was   string
	Jetzt string
	Grund error
}

func (e *UserError) Error() string {
	if e.Was != "" {
		return fmt.Sprintf("%s: %s Was du jetzt tust: %s", e.Titel, e.Was, e.Jetzt)
	}
	return fmt.Sprintf("%s Was du jetzt tust: %s", e.Titel, e.Jetzt)
}

func (e *UserError) Unwrap() error { return e.Grund }
