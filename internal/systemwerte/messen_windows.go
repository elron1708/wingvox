//go:build windows

package systemwerte

import (
	"math"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"galaxyspar/internal/lokal"
	"galaxyspar/internal/mitschnitt"
	"galaxyspar/internal/startuplog"
)

const (
	takt       = 5 * time.Second
	nvidiaTakt = 6 // jede sechste Messung, dafuer startet jedes Mal ein Programm
)

var (
	kernel32       = windows.NewLazySystemDLL("kernel32.dll")
	ramLage        = kernel32.NewProc("GlobalMemoryStatusEx")
	prozessRAM     = kernel32.NewProc("K32GetProcessMemoryInfo")
	nvidiaFelder   = "temperature.gpu,power.draw,utilization.gpu,clocks.gr,clocks.mem"
	nvidiaNamen    = []string{"grad", "watt", "auslastung", "takt_mhz", "speichertakt_mhz"}
	zaehlerPfade   = []string{`\Processor Information(_Total)\% Processor Utility`, `\GPU Engine(*)\Utilization Percentage`, `\GPU Process Memory(*)\Dedicated Usage`, `\GPU Process Memory(*)\Shared Usage`}
	prozessorPfad  = `HARDWARE\DESCRIPTION\System\CentralProcessor\0`
	windowsVersion = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`
)

// speicherlage entspricht MEMORYSTATUSEX.
type speicherlage struct {
	laenge, prozent                                   uint32
	gesamt, frei, dateiGesamt, dateiFrei, virt, virtF uint64
	erweitert                                         uint64
}

// prozessSpeicher entspricht PROCESS_MEMORY_COUNTERS.
type prozessSpeicher struct {
	laenge, fehler                               uint32
	hoechst, belegt, hs1, s1, hs2, s2, datei, hd uintptr
}

// Beginne misst alle paar Sekunden, bis ende aufgerufen wird.
func Beginne() (ende func()) {
	stopp := make(chan struct{})
	var einmal sync.Once
	b := &bilder{}
	startuplog.SafeGo("Bilder", func() { b.verfolge(stopp) })
	startuplog.SafeGo("Systemwerte", func() {
		m := neuerMesser()
		defer m.schliesse()
		mitschnitt.Notiz("system-start", m.geraet())
		t := time.NewTicker(takt)
		defer t.Stop()
		for nr := 0; ; nr++ {
			select {
			case <-stopp:
				return
			case <-t.C:
				z := m.miss(nr%nvidiaTakt == 0)
				if f := b.hole(time.Now()); f != nil {
					z["bilder"] = f
				}
				mitschnitt.Notiz("system", z)
			}
		}
	})
	return func() { einmal.Do(func() { close(stopp) }) }
}

type messer struct {
	zaehler  *lokal.Zaehler
	zeit     map[uint32]time.Duration // verbrauchte Prozessorzeit je Prozess
	zuletzt  time.Time
	ohneSmi  bool // keine NVIDIA-Karte
	eigenPID uint32
}

func neuerMesser() *messer {
	m := &messer{zaehler: lokal.NeueZaehler(zaehlerPfade...), zeit: map[uint32]time.Duration{}, eigenPID: uint32(os.Getpid())}
	m.miss(false) // Auslastungen brauchen einen Anfangswert
	return m
}

func (m *messer) schliesse() {
	if m.zaehler != nil {
		m.zaehler.Schliesse()
	}
}

// geraet beschreibt den PC, ohne etwas ueber seinen Besitzer zu verraten.
func (m *messer) geraet() map[string]any {
	z := map[string]any{"kerne": runtime.NumCPU(), "takt_s": takt.Seconds()}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, prozessorPfad, registry.QUERY_VALUE); err == nil {
		if s, _, err := k.GetStringValue("ProcessorNameString"); err == nil {
			z["prozessor"] = strings.TrimSpace(s)
		}
		_ = k.Close()
	}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, windowsVersion, registry.QUERY_VALUE); err == nil {
		if s, _, err := k.GetStringValue("CurrentBuildNumber"); err == nil {
			z["windows_build"] = s
		}
		_ = k.Close()
	}
	if l, ok := ram(); ok {
		z["ram_mb"] = mb(l.gesamt)
	}
	if s := lokal.NvidiaSmi("name,driver_version,memory.total,power.limit"); s != "" {
		z["grafikkarte"] = s
	} else {
		m.ohneSmi = true
		if gb, ok := lokal.GrafikspeicherGB(); ok {
			z["grafikspeicher_gb"] = gb
		}
	}
	return z
}

func ram() (l speicherlage, ok bool) {
	l.laenge = uint32(unsafe.Sizeof(l))
	r, _, _ := ramLage.Call(uintptr(unsafe.Pointer(&l)))
	return l, r != 0
}

func prozesse() (out []prozess) {
	liste, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer func() { _ = windows.CloseHandle(liste) }()
	var p windows.ProcessEntry32
	p.Size = uint32(unsafe.Sizeof(p))
	for err = windows.Process32First(liste, &p); err == nil; err = windows.Process32Next(liste, &p) {
		out = append(out, prozess{p.ProcessID, p.ParentProcessID, windows.UTF16ToString(p.ExeFile[:])})
	}
	return out
}

// verbrauch liefert die Prozessorzeit und den Arbeitsspeicher eines Prozesses.
func verbrauch(pid uint32) (zeit time.Duration, speicher uint64, ok bool) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return 0, 0, false
	}
	defer func() { _ = windows.CloseHandle(h) }()
	var start, ende, kern, nutzer windows.Filetime
	if windows.GetProcessTimes(h, &start, &ende, &kern, &nutzer) != nil {
		return 0, 0, false
	}
	dauer := func(f windows.Filetime) time.Duration {
		return time.Duration(int64(f.HighDateTime)<<32|int64(f.LowDateTime)) * 100
	}
	var s prozessSpeicher
	s.laenge = uint32(unsafe.Sizeof(s))
	_, _, _ = prozessRAM.Call(uintptr(h), uintptr(unsafe.Pointer(&s)), uintptr(s.laenge))
	return dauer(kern) + dauer(nutzer), uint64(s.belegt), true
}

func (m *messer) miss(mitNvidia bool) map[string]any {
	z := map[string]any{}
	liste := prozesse()
	g := gruppen(liste, m.eigenPID, lokal.IstSpielProzess)
	teile := map[string]map[string]float64{}
	dazu := func(wer, was string, wert float64) {
		if teile[wer] == nil {
			teile[wer] = map[string]float64{}
		}
		teile[wer][was] += wert
	}

	jetzt := time.Now()
	spanne := jetzt.Sub(m.zuletzt).Seconds() * float64(runtime.NumCPU())
	zeit := map[uint32]time.Duration{}
	for pid, wer := range g {
		t, speicher, ok := verbrauch(pid)
		if !ok {
			continue
		}
		zeit[pid] = t
		dazu(wer, "ram_mb", float64(mb(speicher)))
		if vorher, da := m.zeit[pid]; da && !m.zuletzt.IsZero() {
			dazu(wer, "cpu", max(0, (t-vorher).Seconds())*100/spanne)
		}
	}
	m.zeit, m.zuletzt = zeit, jetzt

	if m.zaehler != nil && m.zaehler.Sammle() {
		m.zaehler.Werte(0, lokal.Kommazahl, func(_ string, roh int64) { z["cpu"] = rund(math.Float64frombits(uint64(roh))) })
		m.zaehler.Werte(1, lokal.Kommazahl, func(name string, roh int64) {
			pid, art := instanz(name)
			if wert := math.Float64frombits(uint64(roh)); wert > 0 {
				dazu(gruppe(g, pid), "gpu_"+strings.ToLower(strings.ReplaceAll(art, " ", "_")), wert)
			}
		})
		for i, was := range []string{"grafik_mb", "ausgelagert_mb"} { // ausgelagert: passt nicht mehr auf die Karte
			m.zaehler.Werte(2+i, lokal.Ganzzahl, func(name string, roh int64) {
				pid, _ := instanz(name)
				dazu(gruppe(g, pid), was, float64(mb(uint64(max(0, roh)))))
			})
		}
	}
	for _, werte := range teile {
		for k, v := range werte {
			werte[k] = rund(v)
		}
	}
	z["programme"] = teile
	if gb, ok := lokal.GrafikBelegtGB(); ok {
		z["grafik_mb"] = int(gb * 1024)
	}
	if l, ok := ram(); ok {
		z["ram_mb"], z["ram_frei_mb"], z["auslagerung_mb"] = mb(l.gesamt-l.frei), mb(l.frei), mb(l.dateiGesamt-l.dateiFrei)
	}
	if mitNvidia && !m.ohneSmi {
		if n := nvidia(lokal.NvidiaSmi(nvidiaFelder), nvidiaNamen); len(n) > 0 {
			z["nvidia"] = n
		}
	}
	return z
}
