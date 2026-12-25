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

type limitBrain struct{ err error }

func (b limitBrain) ActiveModel() string { return "cloud" }
func (b limitBrain) Models() []provider.ModelInfo {
	return nil
}
func (b limitBrain) Chat(context.Context, provider.Request) (*provider.Response, error) {
	return nil, b.err
}

type okBrain struct{}

func (okBrain) ActiveModel() string { return "qwen3.5:2b-q4_K_M" }
func (okBrain) Models() []provider.ModelInfo {
	return nil
}
func (okBrain) Chat(context.Context, provider.Request) (*provider.Response, error) {
	return &provider.Response{Text: "ok", Model: "qwen3.5:2b-q4_K_M"}, nil
}

func TestFallbackModel(t *testing.T) {
	switched := ""
	fb := &fallbackModel{
		primary: limitBrain{err: &provider.APIError{Art: "rate_limit", Status: 429, Nachricht: "limit"}},
		buildLokal: func(context.Context) (provider.ChatModel, error) {
			return okBrain{}, nil
		},
		onSwitch: func(m string) { switched = m },
	}
	resp, err := fb.Chat(context.Background(), provider.Request{})
	if err != nil || resp == nil || resp.Text != "ok" {
		t.Fatalf("expected fallback response, got resp=%v err=%v", resp, err)
	}
	if !fb.istLokalAktiv() || switched != "qwen3.5:2b-q4_K_M" || fb.ActiveModel() != "qwen3.5:2b-q4_K_M" {
		t.Fatalf("fallback state not updated: aktiv=%v switched=%q active=%q", fb.istLokalAktiv(), switched, fb.ActiveModel())
	}
}
