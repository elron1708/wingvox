//go:build windows

package startuplog

import (
	"fmt"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var (
	user32          = syscall.NewLazyDLL("user32.dll")
	procMessageBoxW = user32.NewProc("MessageBoxW")
	dialogAktiv     atomic.Bool
)

const (
	mbOK            = 0x00000000
	mbIconError     = 0x00000010
	mbSetForeground = 0x00010000
	mbTopmost       = 0x00040000
)

// ZeigeFehlerdialog zeigt einen nativen Windows-Fehlerdialog. Rekursive oder
// doppelte Aufrufe waehrend eines offenen Dialogs werden ignoriert.
func ZeigeFehlerdialog(titel, text string) {
	if !dialogAktiv.CompareAndSwap(false, true) {
		return
	}
	defer dialogAktiv.Store(false)
	t, err := syscall.UTF16PtrFromString(titel)
	if err != nil {
		return
	}
	m, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	_, _, _ = procMessageBoxW.Call(
		uintptr(unsafe.Pointer(m)),
		uintptr(unsafe.Pointer(t)),
		uintptr(mbOK|mbIconError|mbSetForeground|mbTopmost),
	)
}

// FehlerDialog zeigt einen Standarddialog mit Ursache und Protokollpfad.
func FehlerDialog(kurz string, err error) {
	if err == nil {
		err = fmt.Errorf("%s", kurz)
	}
	text := fmt.Sprintf("%s\n\nUrsache: %v\n\nProtokoll: %s\nFehlerdatei: %s",
		kurz, err, Path(), ErrorPath())
	ZeigeFehlerdialog("Wingvox – Fehler", text)
}
