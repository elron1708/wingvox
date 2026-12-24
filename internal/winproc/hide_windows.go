//go:build windows

// Package winproc versteckt Konsolenfenster von Hintergrundprozessen, die
// aus dem GUI-Prozess gestartet werden.
package winproc

import (
	"context"
	"os/exec"
	"syscall"
	"time"
)

const createNoWindow = 0x08000000

// Hide sorgt dafuer, dass der Prozess ohne sichtbares Konsolenfenster startet.
func Hide(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}

// HideDefault setzt Hide fuer ein Kommando und liefert es zurueck.
func HideDefault(cmd *exec.Cmd) *exec.Cmd {
	Hide(cmd)
	return cmd
}

// OutputMitTimeout fuehrt ein verstecktes Kommando mit Zeitlimit aus.
func OutputMitTimeout(d time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	Hide(cmd)
	return cmd.Output()
}
