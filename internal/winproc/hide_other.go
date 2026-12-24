//go:build !windows

package winproc

import (
	"context"
	"os/exec"
	"time"
)

// Hide ist ausserhalb von Windows ein No-op.
func Hide(cmd *exec.Cmd) {}

// HideDefault liefert das Kommando unveraendert zurueck.
func HideDefault(cmd *exec.Cmd) *exec.Cmd { return cmd }

// OutputMitTimeout fuehrt ein Kommando mit Zeitlimit aus.
func OutputMitTimeout(d time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	return cmd.Output()
}
