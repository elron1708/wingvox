package selftest

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"galaxyspar/internal/anschluss"
	"galaxyspar/internal/mcp"
)

// pruefeAnschluss startet die eigene Programmdatei als Anschluss und spielt
// selbst das Spiel, das eine Frage aus in/ liest und in out/ antwortet.
func pruefeAnschluss(basis, selfExe string) error {
	for _, d := range []string{"in", "out"} {
		if err := os.MkdirAll(filepath.Join(basis, d), 0o755); err != nil {
			return err
		}
	}
	bereit, _ := json.Marshal(map[string]any{"protocol": 1, "pid": os.Getpid()})
	for name, inhalt := range map[string][]byte{"ready.json": bereit, anschluss.WerkzeugDatei: []byte(`{"tools":[{"name":"pilots"}]}`)} {
		if err := os.WriteFile(filepath.Join(basis, name), inhalt, 0o644); err != nil {
			return err
		}
	}
	ctx, ende := context.WithTimeout(context.Background(), 20*time.Second)
	defer ende()
	go func() {
		for ctx.Err() == nil {
			fragen, _ := filepath.Glob(filepath.Join(basis, "in", "*.json"))
			for _, f := range fragen {
				if os.Remove(f) == nil {
					aus := filepath.Join(basis, "out", filepath.Base(f))
					_ = os.WriteFile(aus+".tmp", []byte(`{"ok":true,"pilots":[{"name":"Nova"}]}`), 0o644)
					_ = os.Rename(aus+".tmp", aus)
				}
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	c, err := mcp.Start(ctx, mcp.Config{Command: selfExe, Args: []string{anschluss.Schalter, basis}, Env: map[string]string{"GU_PILOT_DIR": basis}})
	if err != nil {
		return err
	}
	defer c.Close()
	if _, err := c.Initialize(ctx); err != nil {
		return err
	}
	tools, err := c.ListTools(ctx)
	if err != nil || len(tools) != 1 {
		return fmt.Errorf("Werkzeuge: %d, %v", len(tools), err)
	}
	r, err := c.CallTool(ctx, "pilots", nil)
	if err != nil {
		return err
	}
	if !strings.Contains(r.Text(), "Nova") {
		return fmt.Errorf("unerwartete Antwort: %s", r.Text())
	}
	return nil
}
