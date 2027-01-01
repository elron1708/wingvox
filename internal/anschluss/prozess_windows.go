//go:build windows

package anschluss

import (
	"errors"
	"syscall"
)

const (
	nurAuskunft = 0x1000 // PROCESS_QUERY_LIMITED_INFORMATION
	nochAktiv   = 259    // STILL_ACTIVE
)

func laeuft(pid int) bool {
	h, err := syscall.OpenProcess(nurAuskunft, false, uint32(pid))
	if err != nil {
		return errors.Is(err, syscall.ERROR_ACCESS_DENIED)
	}
	defer syscall.CloseHandle(h)
	var code uint32
	return syscall.GetExitCodeProcess(h, &code) != nil || code == nochAktiv
}
