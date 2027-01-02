//go:build windows

package lokal

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

var kernelDLL = windows.NewLazySystemDLL("kernel32.dll")

// FreierRAM sagt, wie viel Arbeitsspeicher frei ist, in GiB.
func FreierRAM() (float64, bool) { return ramWert(1) }

// GesamterRAM ist der Arbeitsspeicher, den Windows nutzen kann, in GiB.
func GesamterRAM() (float64, bool) { return ramWert(0) }

func ramWert(nr int) (float64, bool) {
	var l struct {
		laenge, prozent uint32
		werte           [7]uint64
	}
	l.laenge = uint32(unsafe.Sizeof(l))
	r, _, _ := kernelDLL.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&l)))
	return float64(l.werte[nr]) / (1 << 30), r != 0
}

// FreierPlatz sagt, wie viel auf dem Laufwerk frei ist, in GB.
func FreierPlatz(ordner string) (float64, bool) {
	p, err := windows.UTF16PtrFromString(ordner)
	if err != nil {
		return 0, false
	}
	var frei uint64
	err = windows.GetDiskFreeSpaceEx(p, &frei, nil, nil)
	return float64(frei) / 1e9, err == nil
}

// spielVorrang bittet Windows, das Spiel auf der Grafikkarte zuerst zu bedienen.
// Erst aufrufen, wenn das Programm die Karte schon benutzt. Ob der Treiber sich bei
// CUDA daran haelt, ist nicht zugesichert; zurueck kommt, was Windows jetzt meldet.
func spielVorrang(p *os.Process) string {
	h, err := windows.OpenProcess(windows.PROCESS_SET_INFORMATION|windows.PROCESS_QUERY_INFORMATION, false, uint32(p.Pid))
	if err != nil {
		return err.Error()
	}
	defer windows.CloseHandle(h)
	gdi := windows.NewLazySystemDLL("gdi32.dll")
	setze, lies := gdi.NewProc("D3DKMTSetProcessSchedulingPriorityClass"), gdi.NewProc("D3DKMTGetProcessSchedulingPriorityClass")
	if setze.Find() != nil || lies.Find() != nil {
		return "von diesem Windows nicht angeboten"
	}
	const niedriger = 1 // 0 wartet, bis die Karte sonst nichts tut, 2 ist normal
	r, _, _ := setze.Call(uintptr(h), niedriger)
	stufe := uint32(99)
	r2, _, _ := lies.Call(uintptr(h), uintptr(unsafe.Pointer(&stufe)))
	return fmt.Sprintf("Stufe %d (gesetzt %#x, gelesen %#x)", stufe, uint32(r), uint32(r2))
}

var gruppe windows.Handle

// mitsterben beendet llama-server auch dann, wenn jemand das Fenster schliesst.
func mitsterben(p *os.Process) {
	if gruppe == 0 {
		h, err := windows.CreateJobObject(nil, nil)
		if err != nil {
			return
		}
		info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
		info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
		if _, err := windows.SetInformationJobObject(h, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
			_ = windows.CloseHandle(h)
			return
		}
		gruppe = h
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(p.Pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	_ = windows.AssignProcessToJobObject(gruppe, h)
}
