//go:build !windows

package lokal

// GrafikspeicherGB liefert auf Linux/macOS unbekannt.
func GrafikspeicherGB() (int, bool) {
	return 0, false
}

// NvidiaSmi gibt es nur unter Windows.
func NvidiaSmi(string) string { return "" }
