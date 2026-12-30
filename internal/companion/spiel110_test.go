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

func lokalerBegleiter(t *testing.T, befehle *[]string, gesagt *[]string) *Controller {
	t.Helper()
	warner.wer, warner.bis = nil, time.Time{}
	c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: "Nova"}, &customCallHost{callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
		switch name {
		case "say":
			*gesagt = append(*gesagt, fmt.Sprint(args["text"]))
		case "order":
			*befehle = append(*befehle, fmt.Sprintf("%v %v %v", args["order"], args["ship"], args["target"]))
		case "state":
			return textErgebnis(`{"ships":[{"id":50,"name":"Raider","stance":"hostile","distance":4}]}`), nil
		}
		return textErgebnis(`{"ok":true}`), nil
	}}, &drehbuchModell{})
	if err != nil {
		t.Fatal(err)
	}
	c.buch.lerne(`{"led_ships":[{"id":1,"name":"Magpie","sector":5},{"id":3,"name":"Kestrel","sector":5}],"player_ship":{"id":99,"name":"Wayfarer","sector":5}}`)
	return c
}

// Wie der Befehl in 1.1.0 heisst, ist nicht bekannt. Es zaehlt die Beschreibung.
func TestNeueBefehleDesSpiels(t *testing.T) {
	var befehle, gesagt []string
	c := lokalerBegleiter(t, &befehle, &gesagt)
	c.merkeBefehlsarten(`{"orders":[{"order":"attack","needs":"target (ship)","does":"Attack a hostile ship"},
		{"order":"cripple_ship","needs":"target (ship)","does":"Shoot out guns and main drive of a hostile ship, spare the hull"},
		{"order":"weld","needs":"target (ship)","does":"Repair another ship"},
		{"order":"scatter","does":"Fly apart"},
		{"order":"smuggle","needs":"ware, station","does":"Smuggle goods"}]}`)
	if got := fmt.Sprint(c.neueBefehle); got != "map[cripple_ship:feind scatter:ohne weld:freund]" || c.lahmlegen != "cripple_ship" {
		t.Fatalf("%s, lahmlegen %q", got, c.lahmlegen)
	}
	sinn := ""
	for _, a := range c.befehlsarten(nil) {
		if a.wort == "cripple_ship" {
			sinn = a.sinn
		}
	}
	if !strings.Contains(sinn, "lahmlegen") {
		t.Errorf("Beschreibung: %q", sinn)
	}
	tools := []mcp.Tool{{Name: "say"}, {Name: "state"}, {Name: "order", InputSchema: json.RawMessage(`{"type":"object","properties":{"order":{"type":"string"},"ship":{"type":"integer"},"target":{"type":"integer"}}}`)}}
	kestrel := c.buch.beimNamen("Kestrel")
	c.gibBefehle(context.Background(), tools, `{}`, "cripple_ship", "Raider", kestrel)
	c.gibBefehle(context.Background(), tools, `{}`, "weld", "Magpie", kestrel)
	c.gibBefehle(context.Background(), tools, `{}`, "weld", "", kestrel)
	c.gibBefehle(context.Background(), tools, `{}`, "scatter", "", kestrel)
	if got := strings.Join(befehle, ", "); got != "cripple_ship 3 50, weld 3 1, weld 3 99, scatter 3 <nil>" {
		t.Error(got)
	}
	c.merkeBefehlsarten(`{"orders":[{"order":"hold","does":"Stop and stay"}]}`)
	if len(c.neueBefehle) != 0 || c.lahmlegen != "" {
		t.Error("alte Spielversion bekommt neue Befehle")
	}
}

func TestSchwerGetroffenesSchiffZiehtAb(t *testing.T) {
	var befehle, gesagt []string
	c := lokalerBegleiter(t, &befehle, &gesagt)
	tools := []mcp.Tool{{Name: "say"}, {Name: "order"}}
	jetzt := time.Now()
	melde := func(huelle int, stand string, nach time.Duration) int {
		vorher := len(befehle)
		c.rettetSchiffe(context.Background(), tools, fmt.Sprintf(`{"events":[{"event":"situation"}],"led_ships":[{"id":3,"name":"Kestrel","hull":%d,"order":"%s"}]}`, huelle, stand), jetzt.Add(nach))
		return len(befehle) - vorher
	}
	melde(60, "Angreifen", 0)
	if melde(30, "Angreifen", time.Second) != 0 {
		t.Error("ohne BRAIN eigenmächtig gehandelt")
	}
	c.hatBrain = true
	if melde(29, "Position halten", 2*time.Second) != 0 {
		t.Error("Schiff verließ die Stellung")
	}
	if melde(29, "Angreifen", 3*time.Second) != 0 {
		t.Error("Rückzug ohne neuen Treffer")
	}
	if melde(20, "Angreifen", 4*time.Second) != 1 || befehle[0] != "retreat 3 <nil>" || len(gesagt) != 1 || !strings.Contains(gesagt[0], "20 Prozent") {
		t.Errorf("%q %q", befehle, gesagt)
	}
	if melde(15, "Angreifen", time.Minute) != 0 {
		t.Error("überstimmt den Spieler")
	}
	c.gegeben, c.zuletztBefohlen, c.befohlen = nil, nil, nil // so beginnt jede neue Meldung
	if melde(10, "Angreifen", 6*time.Minute) != 1 {
		t.Error("später nicht mehr gerettet")
	}
}

func TestStorytellerBehaeltSeinenPlan(t *testing.T) {
	c := &Controller{}
	runde := func(i int, args string) []provider.Message {
		return []provider.Message{{Role: "user", Content: fmt.Sprintf("Ereignis %d", i)},
			{Role: "assistant", ToolCalls: []provider.ToolCall{{ID: "a", Name: "act", Arguments: args}}}, {Role: "tool", ToolCallID: "a", Content: "ok"}}
	}
	verlauf := runde(0, `{"do":"plan","aim":"Findet den Verräter"}`)
	for i := 1; i < 12; i++ {
		verlauf = append(verlauf, runde(i, `{"do":"call","person":"gideon"}`)...)
	}
	for n := 0; n < 2; n++ { // auch nach dem zweiten Kuerzen
		verlauf = c.kuerzeGespraech(verlauf, 9)
		if anzahl := strings.Count(fmt.Sprint(verlauf), "Findet den Verräter"); anzahl != 1 {
			t.Fatalf("Durchgang %d: Plan steht %d-mal da", n, anzahl)
		}
		for i := 20; i < 26; i++ {
			verlauf = append(verlauf, runde(i, `{"do":"call","person":"gideon"}`)...)
		}
	}
}
