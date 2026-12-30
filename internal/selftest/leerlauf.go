package selftest

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"galaxyspar/internal/companion"
	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// leerlaufModell wird im Leerlauf nie aufgerufen. Falls doch, beendet ein
// Fehler den Messlauf sofort sichtbar.
type leerlaufModell struct{}

func (leerlaufModell) Chat(ctx context.Context, req provider.Request) (*provider.Response, error) {
	return nil, fmt.Errorf("Leerlauf-Messmodus: Modellaufruf unerwartet")
}
func (leerlaufModell) ActiveModel() string          { return "leerlauf/fake" }
func (leerlaufModell) Models() []provider.ModelInfo { return nil }

// RunLeerlauf ist der schlanke Messmodus fuer den Leerlauf-Nachweis:
// Begleiter verbindet sich mit dem Fake-MCP-Server und wartet blockierend in
// wait (keine Ereignisse), bis SIGINT/SIGTERM kommt. Veraendert im
// Normalbetrieb nichts; nutzt ein temporaeres Verzeichnis fuer config/handbuch.
func RunLeerlauf(exe string, out io.Writer) error {
	tmp, err := os.MkdirTemp("", "wingvox-leerlauf-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	host, err := mcp.Start(context.Background(), mcp.Config{
		Command: exe,
		Args:    []string{"--fake-mcp"},
		Env:     map[string]string{"GALAXY_FAKE_WAIT_IDLE": "1"},
	})
	if err != nil {
		return err
	}
	defer host.Close()
	initCtx, initCancel := context.WithTimeout(context.Background(), 10*time.Second)
	_, err = host.Initialize(initCtx)
	initCancel()
	if err != nil {
		return fmt.Errorf("Fake-MCP initialize: %w", err)
	}

	cfg := config.Default()
	cfg.Anbieter = "openrouter"
	cfg.Modell = "test/free"
	cfg.BegleiterName = "Spar"
	cfg.WarteSekunden = 30

	ctrl, err := companion.New(cfg, host, leerlaufModell{})
	if err != nil {
		return err
	}
	ctrl.SetzeKonfigurationspfad(filepath.Join(tmp, "config.json"))
	if err := ctrl.Start(context.Background()); err != nil {
		return err
	}

	deadline := time.Now().Add(10 * time.Second)
	for {
		s := ctrl.Snapshot()
		if s.Status == companion.StatusWartet {
			break
		}
		if s.Fehler != "" {
			ctrl.Stop()
			return fmt.Errorf("Leerlauf nicht erreicht: %s %s", s.Fehler, s.WasTun)
		}
		if time.Now().After(deadline) {
			ctrl.Stop()
			return fmt.Errorf("Leerlauf nicht erreicht, Status: %s", s.Status)
		}
		time.Sleep(20 * time.Millisecond)
	}

	fmt.Fprintf(out, "LEERLAUF BEREIT pid=%d status=%s\n", os.Getpid(), ctrl.Status())
	if f, ok := out.(*os.File); ok {
		_ = f.Sync()
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)
	<-sig
	ctrl.Stop()
	return nil
}
