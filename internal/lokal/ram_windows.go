//go:build windows

package lokal

import (
	"syscall"
	"unsafe"
)

// ArbeitsspeicherGB liefert den eingebauten Arbeitsspeicher in GB (0 = unbekannt).
func ArbeitsspeicherGB() int {
	var s struct {
		laenge     uint32
		auslastung uint32
		gesamt     uint64
		rest       [6]uint64
	}
	s.laenge = uint32(unsafe.Sizeof(s))
	ok, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&s)))
	if ok == 0 {
		return 0
	}
	return int((s.gesamt + 1<<29) >> 30)
}
