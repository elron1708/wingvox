//go:build windows

package lokal

import (
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	pdh             = syscall.NewLazyDLL("pdh.dll")
	pdhOeffnen      = pdh.NewProc("PdhOpenQueryW")
	pdhZaehler      = pdh.NewProc("PdhAddEnglishCounterW")
	pdhSammeln      = pdh.NewProc("PdhCollectQueryData")
	pdhWerte        = pdh.NewProc("PdhGetFormattedCounterArrayW")
	pdhSchliessen   = pdh.NewProc("PdhCloseQuery")
	pdhAlleProzesse = `\GPU Adapter Memory(*)\Dedicated Usage`
)

const (
	Ganzzahl     = 0x400      // PDH_FMT_LARGE
	Kommazahl    = 0x8200     // PDH_FMT_DOUBLE | PDH_FMT_NOCAP100, Bits eines float64
	pdhMehrDaten = 0x800007D2 // PDH_MORE_DATA
)

// pdhWert entspricht PDH_FMT_COUNTERVALUE_ITEM_W mit 64-Bit-Wert.
type pdhWert struct {
	name   *uint16
	status uint32
	_      uint32
	wert   int64
}

// Zaehler ist eine offene Abfrage der Windows-Leistungszaehler. Auslastungen
// gelten immer fuer die Zeit seit dem letzten Sammeln.
type Zaehler struct {
	abfrage uintptr
	nr      []uintptr
}

// NeueZaehler oeffnet die Zaehler unter ihren englischen Pfaden. Ein Zaehler, den
// es auf diesem PC nicht gibt, liefert spaeter keine Werte.
func NeueZaehler(pfade ...string) *Zaehler {
	z := &Zaehler{nr: make([]uintptr, len(pfade))}
	if pdhZaehler.Find() != nil {
		return nil
	}
	if r, _, _ := pdhOeffnen.Call(0, 0, uintptr(unsafe.Pointer(&z.abfrage))); r != 0 {
		return nil
	}
	for i, p := range pfade {
		if pfad, err := syscall.UTF16PtrFromString(p); err == nil {
			if r, _, _ := pdhZaehler.Call(z.abfrage, uintptr(unsafe.Pointer(pfad)), 0, uintptr(unsafe.Pointer(&z.nr[i]))); r != 0 {
				z.nr[i] = 0
			}
		}
	}
	return z
}

func (z *Zaehler) Sammle() bool {
	r, _, _ := pdhSammeln.Call(z.abfrage)
	return r == 0
}

func (z *Zaehler) Schliesse() { _, _, _ = pdhSchliessen.Call(z.abfrage) }

// Werte ruft jede gueltige Instanz des i-ten Zaehlers mit ihrem Namen auf.
func (z *Zaehler) Werte(i int, format uint32, nimm func(name string, roh int64)) {
	if z.nr[i] == 0 {
		return
	}
	var bytes, anzahl uint32
	r, _, _ := pdhWerte.Call(z.nr[i], uintptr(format), uintptr(unsafe.Pointer(&bytes)), uintptr(unsafe.Pointer(&anzahl)), 0)
	groesse := uint32(unsafe.Sizeof(pdhWert{}))
	if uint32(r) != pdhMehrDaten || bytes < groesse {
		return
	}
	// Hinter den Eintraegen liegen im selben Puffer auch die Namen.
	puffer := make([]pdhWert, bytes/groesse+1)
	bytes = uint32(len(puffer)) * groesse
	if r, _, _ = pdhWerte.Call(z.nr[i], uintptr(format), uintptr(unsafe.Pointer(&bytes)), uintptr(unsafe.Pointer(&anzahl)), uintptr(unsafe.Pointer(&puffer[0]))); r != 0 {
		return
	}
	for _, w := range puffer[:min(int(anzahl), len(puffer))] {
		if w.status <= 1 { // PDH_CSTATUS_VALID_DATA, PDH_CSTATUS_NEW_DATA
			nimm(windows.UTF16PtrToString(w.name), w.wert)
		}
	}
	runtime.KeepAlive(puffer)
}

// GrafikBelegtGB liest, wie viel Speicher auf der Grafikkarte belegt ist. Der
// Zaehler kommt von Windows (ab Version 1709) und gilt fuer NVIDIA, AMD und
// Intel. Bei mehreren Karten zaehlt die am staerksten belegte, das ist neben
// einem laufenden Spiel die des Spiels.
func GrafikBelegtGB() (float64, bool) {
	z := NeueZaehler(pdhAlleProzesse)
	if z == nil {
		return 0, false
	}
	defer z.Schliesse()
	if !z.Sammle() {
		return 0, false
	}
	var meist int64
	z.Werte(0, Ganzzahl, func(_ string, wert int64) { meist = max(meist, wert) })
	return float64(meist) / (1 << 30), meist > 0
}
