//go:build !windows

package lokal

// ArbeitsspeicherGB ist nur unter Windows bekannt.
func ArbeitsspeicherGB() int { return 0 }
