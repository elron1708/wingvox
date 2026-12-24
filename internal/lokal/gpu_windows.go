//go:build windows

package lokal

import (
	"strconv"
	"strings"
	"time"

	"galaxyspar/internal/winproc"
)

// GrafikspeicherGB erkennt den Grafikspeicher unter Windows:
// bevorzugt nvidia-smi --query-gpu=memory.total, sonst WMI Win32_VideoController.
func GrafikspeicherGB() (int, bool) {
	// 1. nvidia-smi (Ausgabe in MiB).
	if out, err := winproc.OutputMitTimeout(2*time.Second, "nvidia-smi", "--query-gpu=memory.total", "--format=csv,noheader,nounits"); err == nil {
		best := 0
		for _, zeile := range strings.Split(string(out), "\n") {
			zeile = strings.TrimSpace(zeile)
			if zeile == "" {
				continue
			}
			// Bei mehreren GPUs kann "1234" pro Zeile stehen.
			if idx := strings.IndexAny(zeile, ", "); idx >= 0 {
				zeile = zeile[:idx]
			}
			if mib, err := strconv.Atoi(zeile); err == nil && mib > best {
				best = mib
			}
		}
		if best > 0 {
			gb := (best + 1023) / 1024
			return gb, true
		}
	}
	// 2. WMI Win32_VideoController (AdapterRAM in Bytes).
	if out, err := winproc.OutputMitTimeout(3*time.Second, "powershell", "-NoProfile", "-NonInteractive", "-Command",
		"Get-CimInstance Win32_VideoController | Select-Object -ExpandProperty AdapterRAM"); err == nil {
		best := int64(0)
		for _, zeile := range strings.Split(string(out), "\n") {
			zeile = strings.TrimSpace(zeile)
			if zeile == "" {
				continue
			}
			if b, err := strconv.ParseInt(zeile, 10, 64); err == nil && b > best {
				best = b
			}
		}
		if best > 0 {
			gb := int((best + (1 << 30) - 1) >> 30)
			return gb, true
		}
	}
	return 0, false
}
