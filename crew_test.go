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
	g.Stop()
	if g.Snapshot().Laeuft {
		t.Fatal("still running")
	}
}
