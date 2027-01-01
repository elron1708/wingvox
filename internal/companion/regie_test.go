package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// regieSpiel nimmt act an wie das echte Spiel (Antworten aus Dans Mitschnitt).
type regieSpiel struct {
	vollesSpiel
	akte []string
}

func (s *regieSpiel) ListTools(context.Context) ([]mcp.Tool, error) {
	return []mcp.Tool{{Name: "take_pilot"}, {Name: "wait"}, {Name: "act"}, {Name: "see"}, {Name: "story"}}, nil
}

func (s *regieSpiel) CallTool(ctx context.Context, name string, args map[string]any) (*mcp.ToolResult, error) {
	if name != "act" {
		return s.vollesSpiel.CallTool(ctx, name, args)
	}
	b, _ := json.Marshal(args)
	s.akte = append(s.akte, string(b))
	if strings.Contains(string(b), "Späher") {
		return textErgebnis(`{"ok":false,"error":"step 2: destroy: no ship hull called Späher","results":[{"do":"mission","ok":false,"error":"step 2: destroy: no ship hull called Späher"}]}`), nil
	}
	return textErgebnis(`{"ok":true,"status":"done","results":[{"do":"x","ok":true}]}`), nil
}

func TestStorytellerKenntSchiffUndGegner(t *testing.T) {
	for _, sparen := range []bool{false, true} {
		t.Setenv("GALAXY_SPAR_CONFIG", t.TempDir()+"/config.json")
		s := &missionsSpiel{regieSpiel: regieSpiel{vollesSpiel: vollesSpiel{ereignisse: []string{`{"ok":true,"events":[{"event":"mission_needed"}]}`, `{"ok":true,"events":[{"event":"docked"}]}`, `{"ok":true,"events":[{"event":"undocked"}]}`}, fertig: make(chan struct{})}}}
		m := &merkModell{antworten: []*provider.Response{
			{ToolCalls: []provider.ToolCall{tcRuf("1", "act", `{"actions":[{"do":"mission","title":"a","steps":[{"destroy":{"class":"Späher"}}]}]}`), tcRuf("1w", "wait", `{}`)}},
			{ToolCalls: []provider.ToolCall{tcRuf("2", "act", `{"actions":[{"do":"mission","title":"a","steps":[{"goto":{"sector":53}},{"task":"Zerstöre die Schiffe"}]}]}`), tcRuf("3", "wait", `{}`)}},
			{ToolCalls: []provider.ToolCall{tcRuf("4", "act", `{"actions":[{"do":"spawn","faction":"RedJackals","class":"Scrapjack"}]}`), tcRuf("5", "wait", `{}`)}},
			{ToolCalls: []provider.ToolCall{tcRuf("6", "act", `{"actions":[],"then_wait":30}`)}},
		}}
		c, err := New(config.Config{Anbieter: "deepseek", Schluessel: "k", Modell: "x", BegleiterName: "Storyteller", SparModus: sparen}, s, m)
		if err != nil {
			t.Fatal(err)
		}
		crew := NeueCrew()
		crew.schiffDesSpielers(map[string]any{"name": "Tempest 1", "class": "Tempest"})
		crew.leute["RED"] = kollege{name: "RED", schiffe: []map[string]any{{"name": "Wayfarer"}}}
		c.SetzeCrew(crew)
		if err := c.Start(context.Background()); err != nil {
			t.Fatal(err)
		}
		select {
		case <-s.fertig:
		case <-time.After(5 * time.Second):
			t.Fatal("Schleife kam nicht ans Ende")
		}
		snap := c.Snapshot()
		c.Stop()
		if len(s.akte) != 4 { // Frage, abgelehnter Auftrag, verbesserter Auftrag, Schiffe
			t.Fatalf("sparen=%v: leeres act ging ans Spiel oder etwas fehlt: %q", sparen, s.akte)
		}
		if len(m.anfragen) > 5 {
			t.Fatalf("sparen=%v: %d Anfragen", sparen, len(m.anfragen))
		}
		alles := func(r provider.Request) (out string) {
			for _, x := range r.Messages {
				out += x.Content + "\n"
			}
			return
		}
		nennt(t, m.anfragen[0].System, "mission_step", "1200")
		nennt(t, alles(m.anfragen[0]), "„Tempest 1“ (Tempest)", "RED führt: Wayfarer.")
		nennt(t, alles(m.anfragen[1]), "what: hulls")
		nennt(t, alles(m.anfragen[2]), "mit spawn herbei")
		if strings.Contains(fmt.Sprintf("%+v", snap), "hat einen Fehler gemeldet") {
			t.Error("Absage erscheint als Fehler")
		}
	}
}

// Die Zahlen stammen aus Dans Runde: Zurueckgerufen bei x 115, 19 Sekunden spaeter bei x 152.
func TestRueckrufWirdNachgeprueft(t *testing.T) {
	const ereignis = `{"events":[{"event":"%s"}],"led_ships":[{"id":1305,"name":"Wayfarer","sector":11,"x":%v,"y":-7,"z":0.3}],"player_ship":{"id":4996,"name":"Tempest 1","sector":11,"x":%v,"y":0.5,"z":0.4}}`
	tools := []mcp.Tool{{Name: "say"}, {Name: "order", InputSchema: json.RawMessage(`{"properties":{"order":{"enum":["follow","fly_to","hold"]},"after":{"type":"boolean"},"ship":{},"target":{},"x":{},"y":{},"z":{},"sector":{}}}`)}}
	neu := func() (*Controller, *[]string) {
		var befehle []string
		c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: "RED"}, &customCallHost{callFn: func(_ string, a map[string]any) (*mcp.ToolResult, error) {
			befehle = append(befehle, fmt.Sprint(a["order"], " ", a["x"], " ", a["after"]))
			return textErgebnis(`{"ok":true}`), nil
		}}, &drehbuchModell{})
		if err != nil {
			t.Fatal(err)
		}
		return c, &befehle
	}
	ruf := func(c *Controller, x, spieler float64) {
		ev := fmt.Sprintf(ereignis, "chat", x, spieler)
		c.buch.lerne(ev)
		c.aktuelleAnfrageChat, c.frage = true, "Red, mit deinen Schiffen zurück zu mir."
		if gut, _, ok := c.gibBefehle(context.Background(), tools, ev, kommHer, "", c.buch.mitKennung()); !ok || len(gut) != 1 {
			t.Fatal("Rückruf ging nicht hinaus")
		}
		c.aktuelleAnfrageChat, c.gegeben = false, nil
	}
	pruefe := func(c *Controller, x, spieler float64, nach time.Duration) {
		c.pruefeRueckrufe(context.Background(), tools, fmt.Sprintf(ereignis, "situation", x, spieler), time.Now().Add(nach))
	}

	c, befehle := neu()
	ruf(c, 115, 72)
	pruefe(c, 140, 80, 3*time.Second) // noch zu frueh
	pruefe(c, 152, 120, 19*time.Second)
	pruefe(c, 152, 121, 30*time.Second) // nur einmal
	if got := strings.Join(*befehle, ", "); got != "follow <nil> <nil>, fly_to 120 <nil>, follow <nil> true" {
		t.Error(got)
	}

	c, befehle = neu()
	ruf(c, 115, 72)
	pruefe(c, 90, 72, 12*time.Second) // kommt zurueck
	if len(*befehle) != 1 {
		t.Errorf("unnötig nachgerufen: %q", *befehle)
	}

	c, befehle = neu()
	ruf(c, 115, 72)
	ruf(c, 152, 120) // der Spieler ruft selbst noch einmal
	if got := strings.Join(*befehle, ", "); got != "follow <nil> <nil>, fly_to 120 <nil>, follow <nil> true" {
		t.Error(got)
	}
}
