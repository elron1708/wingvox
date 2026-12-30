//go:build windows

package lokal

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"

	"galaxyspar/internal/winproc"
)

// GrafikspeicherGB erkennt den Grafikspeicher unter Windows:
// 1. nvidia-smi --query-gpu=memory.total (NVIDIA)
// 2. Windows-Registry HardwareInformation.qwMemorySize (alle GPUs, auch >4 GB, <1 ms)
// 3. WMI Win32_VideoController (AdapterRAM in Bytes, 6s Timeout).
func GrafikspeicherGB() (int, bool) {
	// 1. nvidia-smi (Ausgabe in MiB).
	best := 0
	for _, zeile := range strings.Split(NvidiaSmi("memory.total"), "\n") {
		if mib, err := strconv.Atoi(strings.TrimSpace(zeile)); err == nil && mib > best {
			best = mib
		}
	}
	if best > 0 {
		return (best + 1023) / 1024, true
	}

	// 2. Windows-Registry (funktioniert fuer NVIDIA, AMD und Intel auch ueber 4 GB).
	if gb, ok := grafikspeicherAusRegistry(); ok {
		return gb, true
	}

	// 3. WMI Win32_VideoController (AdapterRAM in Bytes).
	if out, err := winproc.OutputMitTimeout(6*time.Second, "powershell", "-NoProfile", "-NonInteractive", "-Command",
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

// NvidiaSmi fragt den Treiber von NVIDIA, eine Zeile je Karte. Ohne eine solche
// Karte bleibt die Antwort leer.
func NvidiaSmi(felder string) string {
	kandidaten := []string{"nvidia-smi"}
	if sysRoot := strings.TrimSpace(os.Getenv("SystemRoot")); sysRoot != "" {
		kandidaten = append(kandidaten, filepath.Join(sysRoot, "System32", "nvidia-smi.exe"))
	}
	if progFiles := strings.TrimSpace(os.Getenv("ProgramFiles")); progFiles != "" {
		kandidaten = append(kandidaten, filepath.Join(progFiles, "NVIDIA Corporation", "NVSMI", "nvidia-smi.exe"))
	}
	for _, cmd := range kandidaten {
		if out, err := winproc.OutputMitTimeout(3*time.Second, cmd, "--query-gpu="+felder, "--format=csv,noheader,nounits"); err == nil && len(strings.TrimSpace(string(out))) > 0 {
			return strings.TrimSpace(string(out))
		}
	}
	return ""
}

func grafikspeicherAusRegistry() (int, bool) {
	const basisPfad = `SYSTEM\ControlSet001\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}`
	root, err := registry.OpenKey(registry.LOCAL_MACHINE, basisPfad, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return 0, false
	}
	defer root.Close()
	subkeys, err := root.ReadSubKeyNames(-1)
	if err != nil {
		return 0, false
	}
	var best uint64
	for _, sub := range subkeys {
		k, err := registry.OpenKey(root, sub, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		for _, wertName := range []string{"HardwareInformation.qwMemorySize", "HardwareInformation.MemorySize"} {
			if v, _, err := k.GetIntegerValue(wertName); err == nil && v > best {
				best = v
				continue
			}
			if raw, _, err := k.GetBinaryValue(wertName); err == nil {
				var v uint64
				if len(raw) == 8 {
					v = binary.LittleEndian.Uint64(raw)
				} else if len(raw) == 4 {
					v = uint64(binary.LittleEndian.Uint32(raw))
				}
				if v > best {
					best = v
				}
			}
		}
		_ = k.Close()
	}
	if best == 0 {
		return 0, false
	}
	gb := int((best + (1 << 30) - 1) >> 30)
	if gb <= 0 {
		return 0, false
	}
	return gb, true
}
