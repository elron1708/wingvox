package main

import (
	"errors"
	"time"

	"golang.org/x/sys/windows"
)

// nurEinmal sorgt dafuer, dass Wingvox nur einmal laeuft, auch aus verschiedenen
// Ordnern: Zwei Fenster streiten sich sonst um dieselben Begleiter. Nach einem
// Update startet die neue Version, waehrend die alte noch schliesst; deshalb
// wartet sie kurz.
func nurEinmal(geduld time.Duration) (frei func(), allein bool) {
	name, err := windows.UTF16PtrFromString(`Local\Wingvox-laeuft`)
	if err != nil {
		return func() {}, true
	}
	for ende := time.Now().Add(geduld); ; time.Sleep(250 * time.Millisecond) {
		griff, err := windows.CreateMutex(nil, false, name)
		if err == nil {
			return func() { _ = windows.CloseHandle(griff) }, true
		}
		if !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			return func() {}, true // im Zweifel lieber starten
		}
		_ = windows.CloseHandle(griff)
		if time.Now().After(ende) {
			return func() {}, false
		}
	}
}
