//go:build !windows

package main

import (
	"fmt"
	"os"
)

// runGUI gibt es nur unter Windows. Unter Linux laufen Selbsttest und Tests.
func runGUI(version string) int {
	fmt.Fprintln(os.Stderr, "Die Oberflaeche laeuft nur unter Windows. Selbsttest: -selftest")
	return 1
}
