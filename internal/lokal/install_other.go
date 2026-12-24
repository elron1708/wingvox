//go:build !windows

package lokal

import "context"

// InstalliereOllamaFallsNoetig prueft auf Nicht-Windows-Systemen nur,
// ob Ollama bereits vorhanden ist.
func InstalliereOllamaFallsNoetig(_ context.Context, _ func(Fortschritt)) error {
	_, err := FindeOllamaProgramm()
	return err
}
