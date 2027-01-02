//go:build windows

package systemwerte

import (
	"encoding/binary"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"galaxyspar/internal/lokal"
)

// Windows zaehlt fuer jedes Programm die gezeigten Bilder. Das zu lesen braucht keine
// Administratorrechte und greift nicht ins Spiel ein.
var (
	gdi32         = windows.NewLazySystemDLL("gdi32.dll")
	kartenListe   = gdi32.NewProc("D3DKMTEnumAdapters2")
	karteZu       = gdi32.NewProc("D3DKMTCloseAdapter")
	kartenZaehler = gdi32.NewProc("D3DKMTQueryStatistics")
)

const (
	bilderTakt    = 4 * time.Millisecond
	jeProgramm    = 8 // D3DKMT_QUERYSTATISTICS_PROCESS_VIDPNSOURCE
	maxBildquelle = 16
)

// kartenEintrag entspricht D3DKMT_ADAPTERINFO.
type kartenEintrag struct {
	griff            uint32
	luid             windows.LUID
	quellen, genauer uint32
}

// quelle ist ein Bildschirm an einer Karte.
type quelle struct {
	luid windows.LUID
	nr   uint32
}

func quellen() (out []quelle) {
	if kartenListe.Find() != nil || kartenZaehler.Find() != nil || karteZu.Find() != nil {
		return nil
	}
	var liste [maxBildquelle]kartenEintrag
	frage := struct {
		anzahl uint32
		_      uint32
		liste  *kartenEintrag
	}{anzahl: uint32(len(liste)), liste: &liste[0]}
	if r, _, _ := kartenListe.Call(uintptr(unsafe.Pointer(&frage))); r != 0 {
		return nil
	}
	for _, k := range liste[:min(int(frage.anzahl), len(liste))] {
		for nr := range min(k.quellen, maxBildquelle) {
			out = append(out, quelle{k.luid, nr})
		}
		griff := k.griff
		_, _, _ = karteZu.Call(uintptr(unsafe.Pointer(&griff)))
	}
	return out
}

// bildNummer liest D3DKMT_QUERYSTATISTICS: Ergebnis ab Byte 24, Bildschirm bei 800.
func bildNummer(puffer *[512]uint64, h windows.Handle, q quelle) (uint32, bool) {
	b := unsafe.Slice((*byte)(unsafe.Pointer(puffer)), len(puffer)*8)
	clear(b[:808])
	binary.LittleEndian.PutUint32(b[0:], jeProgramm)
	binary.LittleEndian.PutUint32(b[4:], q.luid.LowPart)
	binary.LittleEndian.PutUint32(b[8:], uint32(q.luid.HighPart))
	binary.LittleEndian.PutUint64(b[16:], uint64(h))
	binary.LittleEndian.PutUint32(b[800:], q.nr)
	r, _, _ := kartenZaehler.Call(uintptr(unsafe.Pointer(puffer)))
	return binary.LittleEndian.Uint32(b[24:]), r == 0
}

// spielVorn liefert das Spiel, solange sein Fenster vorn ist.
func spielVorn() (pid uint32) {
	if _, err := windows.GetWindowThreadProcessId(windows.GetForegroundWindow(), &pid); err != nil || pid == 0 {
		return 0
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return 0
	}
	defer func() { _ = windows.CloseHandle(h) }()
	var name [windows.MAX_PATH]uint16
	n := uint32(len(name))
	if windows.QueryFullProcessImageName(h, 0, &name[0], &n) != nil {
		return 0
	}
	pfad := windows.UTF16ToString(name[:n])
	for i := len(pfad) - 1; i >= 0; i-- {
		if pfad[i] == '\\' {
			pfad = pfad[i+1:]
			break
		}
	}
	if !lokal.IstSpielProzess(pfad) {
		return 0
	}
	return pid
}

// verfolge zaehlt die Bilder des Spiels, bis stopp schliesst.
func (b *bilder) verfolge(stopp <-chan struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	puffer := new([512]uint64) // mehr als die 808 Byte der Struktur, falls Windows sie vergroessert
	alle := quellen()
	if len(alle) == 0 {
		return
	}
	var (
		pid      uint32
		h        windows.Handle
		aktiv    = -1 // der Bildschirm, auf dem das Spiel zeichnet
		vorige   = make([]uint32, len(alle))
		geprueft time.Time
	)
	zu := func() {
		if h != 0 {
			_ = windows.CloseHandle(h)
		}
		h, pid, aktiv = 0, 0, -1
		b.pause()
	}
	defer zu()
	for warte := time.Duration(0); ; {
		select {
		case <-stopp:
			return
		case <-time.After(warte):
		}
		warte = bilderTakt
		jetzt := time.Now()
		if jetzt.Sub(geprueft) >= time.Second || h == 0 {
			geprueft = jetzt
			neu := spielVorn()
			if neu != pid || neu == 0 {
				zu()
				if neu != 0 {
					if g, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION, false, neu); err == nil {
						h, pid = g, neu
						for i, q := range alle {
							vorige[i], _ = bildNummer(puffer, h, q)
						}
					}
				}
			}
			if h == 0 {
				warte = time.Second
				continue
			}
		}
		if aktiv < 0 {
			for i, q := range alle {
				if n, ok := bildNummer(puffer, h, q); ok && n != vorige[i] {
					aktiv = i
				}
			}
			continue
		}
		if n, ok := bildNummer(puffer, h, alle[aktiv]); ok {
			b.stand(n, time.Now())
		} else {
			zu()
		}
	}
}
