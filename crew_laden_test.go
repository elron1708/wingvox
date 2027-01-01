package main

import (
	"context"
	"errors"
	"galaxyspar/internal/companion"
	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"testing"
	"time"
)

// ladeSpiel spielt ein Spiel nach, in dem gerade ein Spielstand geladen wird.
type ladeSpiel struct {
	mockPilot
	ende chan struct{}
}

func (h ladeSpiel) CallTool(ctx context.Context, n string, args map[string]any) (*mcp.ToolResult, error) {
	if n == "wait" {
		select {
		case <-h.ende:
			return nil, errors.New("No game on this computer wants an AI now.")
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return h.mockPilot.CallTool(ctx, n, args)
}

func TestNachDemLadenKommenAlleZurueck(t *testing.T) {
	g, ctx, _ := testCrew(t, "Nova")
	h := ladeSpiel{mockPilot{make(chan string, 8)}, make(chan struct{}, 1)}
	c := config.Default()
	c.BegleiterName = "RED"
	red, err := companion.New(c, h, mockBrain{})
	if err != nil {
		t.Fatal(err)
	}
	red.SetzeKonfigurationspfad(t.TempDir() + "/config.json")
	g.pilots = append(g.pilots, red)
	if err := red.Start(ctx); err != nil {
		t.Fatal(err)
	}
	warte := func(p *companion.Controller, ok func(companion.Snapshot) bool) {
		t.Helper()
		for ende := time.Now().Add(3 * time.Second); !ok(p.Snapshot()); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(ende) {
				t.Fatalf("%+v", p.Snapshot())
			}
		}
	}
	wartet := func(s companion.Snapshot) bool { return s.Laeuft && s.Status == companion.StatusWartet }
	nova := g.pilots[0]
	warte(nova, wartet)
	warte(red, wartet)
	<-h.taken
	besetzt := sitze("Nova", "RED")
	besetzt[0].Frei, besetzt[1].Frei = false, false
	g.abgleichen(ctx, besetzt, true)

	// Das Laden beendet RED, Nova wartet weiter auf den alten Spielstand.
	h.ende <- struct{}{}
	warte(red, func(s companion.Snapshot) bool { return !s.Laeuft })
	g.abgleichen(ctx, nil, false)
	stand := nova.Revision()
	for range freiBisNeu {
		g.abgleichen(ctx, sitze("Nova", "RED"), true)
	}
	select {
	case <-h.taken:
	case <-time.After(3 * time.Second):
		t.Fatal("RED blieb draussen")
	}
	if nova.Revision() == stand {
		t.Error("Nova wartet noch auf den alten Spielstand")
	}
	warte(nova, wartet)
}
