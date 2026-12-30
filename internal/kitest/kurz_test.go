package kitest

import (
	"context"
	"testing"

	"galaxyspar/internal/config"
	"galaxyspar/internal/provider"
)

type feste struct{ a *provider.Response }

func (feste) ActiveModel() string          { return "fest" }
func (feste) Models() []provider.ModelInfo { return nil }
func (f feste) Chat(context.Context, provider.Request) (*provider.Response, error) {
	return f.a, nil
}

func TestKurz(t *testing.T) {
	ruf := func(args string) *provider.Response {
		return &provider.Response{ToolCalls: []provider.ToolCall{{Name: "order", Arguments: args}}}
	}
	for _, f := range []struct {
		a      *provider.Response
		befehl bool
	}{
		{ruf(`{"ship":7,"order":"follow","target":99}`), true},
		{ruf(`{"ship":12,"order":"follow","target":99}`), false},
		{&provider.Response{Text: "Mache ich."}, false},
	} {
		p, err := Kurz(context.Background(), feste{f.a})
		if err != nil || p.Befehl != f.befehl || !p.Antwort {
			t.Errorf("%+v: %+v %v", f.a, p, err)
		}
	}
}

func TestKurzLokal(t *testing.T) {
	b, err := KurzLokal(context.Background(), "muster", musterschueler{}, config.Default(), ersatzBefehle, t.TempDir())
	if err != nil || len(b.Ergebnisse) != kurzAufgaben || b.Treffer() != kurzAufgaben {
		t.Fatalf("%v\n%s", err, b.Zeilen())
	}
}
