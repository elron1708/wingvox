//go:build windows

package lokal

import (
	"os"
	"strings"
	"syscall"
	"unsafe"
)

// SpielLaeuft erkennt, ob der Spiel-Prozess laeuft. Die Prozessliste kommt
// direkt von Windows; frueher startete dafuer alle paar Sekunden tasklist.exe.
// GALAXY_SPAR_SPIEL_LAEUFT=1/true simuliert ein laufendes Spiel (auch fuer Tests).
func SpielLaeuft() bool {
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("GALAXY_SPAR_SPIEL_LAEUFT"))); v == "1" || v == "true" || v == "ja" {
		return true
	}
	liste, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer func() { _ = syscall.CloseHandle(liste) }()
	var p syscall.ProcessEntry32
	p.Size = uint32(unsafe.Sizeof(p))
	for err = syscall.Process32First(liste, &p); err == nil; err = syscall.Process32Next(liste, &p) {
		if istSpielProzess(syscall.UTF16ToString(p.ExeFile[:])) {
			return true
		}
	}
	return false
}

// istSpielProzess erkennt Galaxy Unwritten sowohl am Launcher-Namen
// ("Galaxy Unwritten.exe") als auch an der Unreal-Engine-Hauptdatei
// ("SpaceFreelancer-Win64-Shipping.exe").
func istSpielProzess(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "galaxy") && strings.Contains(n, "unwritten") || strings.Contains(n, "spacefreelancer")
}
