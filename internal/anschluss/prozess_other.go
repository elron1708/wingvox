//go:build !windows

package anschluss

import (
	"errors"
	"syscall"
)

func laeuft(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
