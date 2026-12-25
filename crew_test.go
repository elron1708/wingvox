package main

import (
	"context"
	"fmt"
	"galaxyspar/internal/companion"
	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
	"testing"
	"time"
)

type mockPilot struct{ taken chan string }

func (h mockPilot) ListTools(context.Context) ([]mcp.Tool, error) {
	return []mcp.Tool{{Name: "take_pilot", InputSchema: []byte(`{"properties":{"name":{"type":"string"}}}`)}, {Name: "wait"}}, nil
}
func (h mockPilot) CallTool(ctx context.Context, n string, args map[string]any) (*mcp.ToolResult, error) {
	if n == "take_pilot" {
		h.taken <- fmt.Sprint(args["name"])
		return &mcp.ToolResult{}, nil
	}
	<-ctx.Done()
	return nil, ctx.Err()
}

type mockBrain struct{ provider.ChatModel }

func (mockBrain) ActiveModel() string { return "mock" }
func TestCrewLifecycle(t *testing.T) {
	g := &crewGroup{}
	h := mockPilot{make(chan string, 8)}
	for i := 0; i < 8; i++ {
		c := config.Default()
		c.BegleiterName = fmt.Sprint(i)
		p, err := companion.New(c, h, mockBrain{})
		if err != nil {
			t.Fatal(err)
		}
		p.SetzeKonfigurationspfad(t.TempDir() + "/config.json")
		g.pilots = append(g.pilots, p)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := g.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer g.Stop()
	seen := map[string]bool{}
	for range 8 {
		select {
		case n := <-h.taken:
			seen[n] = true
		case <-ctx.Done():
			t.Fatal("missing pilot")
		}
	}
	if len(seen) != 8 || !g.Snapshot().Laeuft {
		t.Fatal(seen)
	}
	if liste := g.StatusListe(); len(liste) != 8 {
		t.Fatalf("expected 8 status entries, got %d", len(liste))
	}
	g.Stop()
	if g.Snapshot().Laeuft {
		t.Fatal("still running")
	}
}

func TestExtrahiereBegleiterName(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{`Nova`, "Nova"},
		{`take_pilot(pilot="Spark")`, "Spark"},
		{`{"pilot": "Raven"}`, "Raven"},
		{"Companion: Vega\nRole: Fighter", "Vega"},
		{`- If you have the tools of "Galaxy Unwritten AI pilot" (take_pilot, story, see, act, wait), use them: take_pilot with pilot "Storyteller".`, "Storyteller"},
		{`- If you have the tools of "Galaxy Unwritten AI pilot" (pilots, take_pilot, wait, order, say), use them: take_pilot with pilot "Nova".`, "Nova"},
		{`"D:\SteamLibrary\steamapps\common\Galaxy Unwritten\gu_modder.com" pilot guide "Storyteller"`, "Storyteller"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := ExtrahiereBegleiterName(tc.in); got != tc.want {
			t.Errorf("ExtrahiereBegleiterName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

type okBrain struct{}

func (okBrain) ActiveModel() string { return "qwen3.5:2b-q4_K_M" }
func (okBrain) Models() []provider.ModelInfo {
	return nil
}
func (okBrain) Chat(context.Context, provider.Request) (*provider.Response, error) {
	return &provider.Response{Text: "ok", Model: "qwen3.5:2b-q4_K_M"}, nil
}

func TestKetteWechseltUndKehrtZurueck(t *testing.T) {
	uhr := time.Now()
	haupt := &wechselBrain{err: &provider.APIError{Art: "rate_limit", Status: 429, Nachricht: "Rate limit exceeded: free-models-per-day"}}
	gewechselt := []string{}
	k := neueKette(haupt, "Dienst A", []*kettenGlied{
		{name: "kaputt", bauen: func(context.Context) (provider.ChatModel, error) { return nil, fmt.Errorf("nicht eingerichtet") }},
		{name: "Dienst B", bauen: func(context.Context) (provider.ChatModel, error) { return okBrain{}, nil }},
	})
	k.jetzt = func() time.Time { return uhr }
	k.warte = func(context.Context, time.Duration) {}
	k.onWechsel = func(n string) { gewechselt = append(gewechselt, n) }
	frage := func() string {
		r, err := k.Chat(context.Background(), provider.Request{})
		if err != nil {
			t.Fatal(err)
		}
		return r.Text
	}
	if frage() != "ok" || k.ActiveModel() != "qwen3.5:2b-q4_K_M" || haupt.n != 1 {
		t.Fatalf("kein Wechsel auf die Reserve: %v, %d Versuche", gewechselt, haupt.n)
	}
	frage()
	if haupt.n != 1 {
		t.Fatal("gesperrter Dienst darf nicht weiter gefragt werden")
	}
	haupt.err = nil
	uhr = uhr.Add(4 * time.Hour)
	if frage() != "haupt" || fmt.Sprint(gewechselt) != "[Dienst B Dienst A]" {
		t.Fatalf("nach der Sperre muss der bevorzugte Dienst zurueckkommen: %v", gewechselt)
	}
}

func TestKetteWartetKurzStattZuWechseln(t *testing.T) {
	haupt := &wechselBrain{err: &provider.APIError{Art: "rate_limit", Status: 429, Nachricht: "too many requests"}, einmal: true}
	k := neueKette(haupt, "A", []*kettenGlied{{name: "B", bauen: func(context.Context) (provider.ChatModel, error) { return okBrain{}, nil }}})
	k.warte = func(context.Context, time.Duration) {}
	if r, err := k.Chat(context.Background(), provider.Request{}); err != nil || r.Text != "haupt" {
		t.Fatalf("%v %v", r, err)
	}
	haupt.err, haupt.einmal = &provider.APIError{Art: "bad_request", Status: 400}, false
	if _, err := k.Chat(context.Background(), provider.Request{}); err == nil {
		t.Fatal("fehlerhafte Anfrage darf nicht zur Reserve wandern")
	}
}

type wechselBrain struct {
	err    error
	einmal bool
	n      int
}

func (b *wechselBrain) ActiveModel() string          { return "haupt" }
func (b *wechselBrain) Models() []provider.ModelInfo { return nil }
func (b *wechselBrain) Chat(context.Context, provider.Request) (*provider.Response, error) {
	b.n++
	if err := b.err; err != nil {
		if b.einmal {
			b.err = nil
		}
		return nil, err
	}
	return &provider.Response{Text: "haupt"}, nil
}
