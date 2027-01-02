//go:build windows

package lokal

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

var kernelDLL = windows.NewLazySystemDLL("kernel32.dll")

// FreierRAM sagt, wie viel Arbeitsspeicher frei ist, in GiB.
func FreierRAM() (float64, bool) {
	var l struct {
		laenge, prozent uint32
		werte           [7]uint64
	}
	l.laenge = uint32(unsafe.Sizeof(l))
	r, _, _ := kernelDLL.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&l)))
	return float64(l.werte[1]) / (1 << 30), r != 0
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
