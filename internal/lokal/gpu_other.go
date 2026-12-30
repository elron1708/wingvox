//go:build !windows

package lokal

// GrafikspeicherGB liefert auf Linux/macOS unbekannt.
func GrafikspeicherGB() (int, bool) {
	return 0, false
}
