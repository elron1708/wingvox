//go:build !windows

package lokal

import "os"

// FreierRAM und FreierPlatz sind nur unter Windows messbar.
func FreierRAM() (float64, bool)         { return 0, false }
func GesamterRAM() (float64, bool)       { return 0, false }
func FreierPlatz(string) (float64, bool) { return 0, false }
func mitsterben(*os.Process)             {}
func spielVorrang(*os.Process) string    { return "" }
