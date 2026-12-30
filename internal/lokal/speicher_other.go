//go:build !windows

package lokal

// GrafikBelegtGB ist nur unter Windows messbar.
func GrafikBelegtGB() (float64, bool) { return 0, false }
