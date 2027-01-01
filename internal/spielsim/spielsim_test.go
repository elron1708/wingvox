package spielsim

import (
	"context"
	"errors"
	"testing"

	"galaxyspar/internal/provider"
)

// stumm ist eine lokale KI, die nie antwortet.
type stumm struct{}

func (stumm) ActiveModel() string { return "stumm" }

func (stumm) Models() []provider.ModelInfo { return nil }

func (stumm) Chat(context.Context, provider.Request) (*provider.Response, error) {
	return nil, errors.New("keine Antwort")
}

// Gefahr darf nicht an der KI haengen: Diese Schritte muessen ohne sie klappen.
func TestGefahrBrauchtKeineKI(t *testing.T) {
	for _, r := range Runden {
		var nur []Schritt
		for _, s := range r.Schritte {
			if s.OhneKI {
				nur = append(nur, s)
			}
		}
		if nur == nil {
			continue
		}
		r.Schritte = nur
		if err := Spiele(context.Background(), r, stumm{}, "stumm", t.TempDir(), func(e Ergebnis) {
			if e.Fehler != "" {
				t.Error(e)
			}
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWeltLehntAbWieDasSpiel(t *testing.T) {
	w := Neu()
	ruf := func(args map[string]any) bool {
		r, err := w.CallTool(context.Background(), "order", args)
		return err == nil && !r.IsError
	}
	for _, f := range []struct {
		args map[string]any
		ok   bool
	}{
		{map[string]any{"ship": 11, "order": "repair"}, false},
		{map[string]any{"ship": 12, "order": "repair"}, true},
		{map[string]any{"ship": 21, "order": "protect", "target": Spielerschiff}, false},
		{map[string]any{"ship": 21, "order": "sell", "ware": "ice", "station": 202}, true},
		{map[string]any{"ship": 21, "order": "sell", "ware": "ice", "station": 202}, false},
		{map[string]any{"ship": 11, "order": "attack", "target": 801}, false},
	} {
		if ruf(f.args) != f.ok {
			t.Errorf("%v: soll %v", f.args, f.ok)
		}
	}
}
