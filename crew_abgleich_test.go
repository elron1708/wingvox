package main

import (
	"context"
	"errors"
	"galaxyspar/internal/companion"
	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"slices"
	"strings"
	"testing"
	"time"
)

func testCrew(t *testing.T, namen ...string) (*crewGroup, context.Context, *[]string) {
	t.Helper()
	h := mockPilot{make(chan string, 32)}
	var meldungen []string
	g := &crewGroup{crew: &companion.Crew{}, fehlte: map[string]bool{}}
	g.baue = func(_ context.Context, name string, _ []string) (*companion.Controller, *mcp.Client, error) {
		if name == "Kaputt" {
			return nil, nil, errors.New("keine Leitung")
		}
		c := config.Default()
		c.BegleiterName = name
		p, err := companion.New(c, h, mockBrain{})
		if err == nil {
			p.SetzeKonfigurationspfad(t.TempDir() + "/config.json")
		}
		return p, nil, err
	}
	g.geaendert = func(dazu, weg []string) {
		for _, n := range dazu {
			meldungen = append(meldungen, "+"+n)
		}
		for _, n := range weg {
			meldungen = append(meldungen, "-"+n)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	t.Cleanup(g.Stop)
	for _, n := range namen {
		p, _, err := g.baue(ctx, n, nil)
		if err != nil {
			t.Fatal(err)
		}
		g.pilots = append(g.pilots, p)
		if err := p.Start(ctx); err != nil {
			t.Fatal(err)
		}
	}
	return g, ctx, &meldungen
}

func sitze(namen ...string) (out []spielSitz) {
	for _, n := range namen {
		out = append(out, spielSitz{Name: n, Frei: true, Waere: "be the player's companion: lead what they entrust to you, beside them"})
	}
	return
}

func erwarte(t *testing.T, g *crewGroup, m *[]string, crew, meldung string) {
	t.Helper()
	if ist := strings.Join(g.namen(), " "); ist != crew {
		t.Fatalf("Crew %q statt %q", ist, crew)
	}
	if ist := strings.Join(*m, " "); ist != meldung {
		t.Fatalf("Meldungen %q statt %q", ist, meldung)
	}
	*m = nil
}

func TestEingeladenUndEntlassenSofort(t *testing.T) {
	g, ctx, m := testCrew(t, "Nova")
	g.abgleichen(ctx, sitze("Nova"), true)
	erwarte(t, g, m, "Nova", "")
	g.abgleichen(ctx, sitze("Nova", "RED"), true)
	erwarte(t, g, m, "Nova RED", "+RED")
	g.abgleichen(ctx, sitze("Nova", "RED"), true)
	erwarte(t, g, m, "Nova RED", "")
	g.abgleichen(ctx, sitze("RED"), true)
	erwarte(t, g, m, "RED", "-Nova")
	g.abgleichen(ctx, sitze("RED", "Nova"), true)
	erwarte(t, g, m, "RED Nova", "+Nova")
	g.abgleichen(ctx, sitze("RED", "Kaputt", "Kim"), true)
	erwarte(t, g, m, "RED Kim", "+Kim -Nova")
}

func TestAbgleichLaesstDieCrewInRuhe(t *testing.T) {
	g, ctx, m := testCrew(t, "Nova", "RED")
	g.abgleichen(ctx, nil, false) // kein Spielstand geladen
	g.abgleichen(ctx, sitze(), true)
	erwarte(t, g, m, "Nova RED", "")
	// Ein abwesender Mitspieler und ein besetzter Platz sind keine neue Crew.
	fremd := append(sitze("Nova", "RED"), spielSitz{Name: "Gast", Frei: true, Waere: "fly for Gast while they are away"}, spielSitz{Name: "Besetzt"})
	g.abgleichen(ctx, fremd, true)
	erwarte(t, g, m, "Nova RED", "")
}

func TestStorytellerNurWennGewuenscht(t *testing.T) {
	g, ctx, m := testCrew(t, "Nova")
	g.ohneErzaehler = true // in Wingvox abgewaehlt: kommt nie dazu, auch nicht nach dem Laden
	g.abgleichen(ctx, sitze("Nova"), true)
	g.abgleichen(ctx, sitze("Nova", "Storyteller"), true)
	g.abgleichen(ctx, sitze("Nova", "Storyteller"), true)
	erwarte(t, g, m, "Nova", "")
	g.ohneErzaehler = false
	g.abgleichen(ctx, sitze("Nova", "Storyteller"), true)
	erwarte(t, g, m, "Nova Storyteller", "+Storyteller")
}

func TestLetzterEntlassenWartetAufDenNaechsten(t *testing.T) {
	g, ctx, m := testCrew(t, "Nova")
	g.abgleichen(ctx, sitze("Nova"), true)
	g.pilots[0].Stop()
	g.abgleichen(ctx, nil, true)
	if s := g.Snapshot(); !s.Laeuft || !strings.Contains(s.StatusText, "kein Begleiter") {
		t.Fatalf("Wingvox muss verbunden bleiben: %+v", s)
	}
	g.abgleichen(ctx, sitze("Nova"), true)
	erwarte(t, g, m, "Nova", "+Nova")
	g.pilots[0].Stop()
	g.abgleichen(ctx, nil, true)
	g.abgleichen(ctx, sitze("RED"), true)
	g.abgleichen(ctx, sitze("RED"), true)
	erwarte(t, g, m, "RED", "+RED -Nova")
}

func TestHoechstensAchtBegleiter(t *testing.T) {
	g, ctx, _ := testCrew(t, "a")
	g.abgleichen(ctx, sitze("a", "b", "c", "d", "e", "f", "g", "h", "i"), true)
	if n := len(g.namen()); n != hoechstensBegleiter {
		t.Fatal(n)
	}
}

func TestLeseSitze(t *testing.T) {
	s, ok := leseSitze(`{"ok":true,"galaxy":"x","pilots":[{"name":"Nova","seat":11,"free_to_take":true,"you_would":"be the player's companion"}]}`)
	if !ok || !slices.Equal(s, []spielSitz{{"Nova", true, "be the player's companion"}}) {
		t.Fatal(s, ok)
	}
	for _, kaputt := range []string{"", `{"ok":false,"pilots":[]}`, `{"ok":true}`, `{"ok":true,"pilots":[]}`} {
		if _, ok := leseSitze(kaputt); ok {
			t.Fatal(kaputt)
		}
	}
}

func TestMitBegleiter(t *testing.T) {
	c := config.Config{BegleiterName: "Nova"}
	if !c.MitBegleiter("RED") || c.MitBegleiter("red") || c.Weitere[0] != "RED" || !c.MitBegleiter("Storyteller") || !c.StorytellerAktiv {
		t.Fatalf("%+v", c)
	}
}

func TestStopWaehrendAbgleich(t *testing.T) {
	g, ctx, _ := testCrew(t, "Nova")
	fertig := make(chan struct{})
	go func() {
		defer close(fertig)
		for i := range 40 {
			g.abgleichen(ctx, sitze([]string{"Nova", "RED", "Kim"}[:1+i%3]...), true)
			_ = g.Snapshot()
		}
	}()
	time.Sleep(3 * time.Millisecond)
	g.Stop()
	<-fertig
	for _, p := range g.alle() {
		if p.Snapshot().Laeuft {
			t.Fatal("laeuft nach Stop weiter")
		}
	}
}
