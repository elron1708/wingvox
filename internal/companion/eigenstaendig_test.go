package companion

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/mcp"
)

var orderMitDanach = mcp.Tool{Name: "order", InputSchema: []byte(`{"type":"object","properties":{"order":{"type":"string"},"ship":{"type":"integer"},"station":{"type":"integer"},"ware":{"type":"string"},"amount":{"type":"integer"},"after":{"type":"boolean"}},"required":["order"]}`)}

func bergmann(t *testing.T, order, tut string) (*Controller, *[]string, []mcp.Tool) {
	c, _ := verkaufsCrew(t, "du sollst eigenständig agieren")
	rufe := &[]string{}
	c.host = &customCallHost{callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
		if name == "market" {
			return textErgebnis(verkaufsMarkt), nil
		}
		*rufe = append(*rufe, fmt.Sprint(args))
		return textErgebnis(`{"ok":true}`), nil
	}}
	c.buch.lerne(fmt.Sprintf(`{"led_ships":[{"id":7,"name":"Miner 1","cargo":{"ice":985},"order":%q,"doing":%q}]}`, order, tut))
	return c, rufe, []mcp.Tool{orderMitDanach, {Name: "market"}, {Name: "say"}}
}

const vollerBauch = "Frachtraum voll - an einer Station verkaufen, die es ankauft"

// Dan am 2.1.2027: „du sollst eigenständig agieren“ brach den Verkauf ab, der gerade
// lief, und das Schiff stand wieder voll herum.
func TestArbeitBrichtDenVerkaufNichtAb(t *testing.T) {
	c, rufe, tools := bergmann(t, "Handel · Tarsis Bioverarbeitung", "Unterwegs nach Tarsis Bioverarbeitung")
	c.gibBefehle(context.Background(), tools, "", "auto_mine", "", c.buch.beimNamen("Miner 1"))
	if fmt.Sprint(*rufe) != "[map[after:true order:auto_mine ship:7]]" {
		t.Errorf("%q", *rufe)
	}
	c, rufe, tools = bergmann(t, "Auto-Bergbau", vollerBauch)
	c.gibBefehle(context.Background(), tools, "", "auto_mine", "", c.buch.beimNamen("Miner 1"))
	if len(*rufe) != 2 || !strings.Contains((*rufe)[0], "order:sell") || (*rufe)[1] != "map[after:true order:auto_mine ship:7]" {
		t.Errorf("%q", *rufe)
	}
}

func TestNachDemVerkaufGehtDieArbeitWeiter(t *testing.T) {
	c, rufe, tools := bergmann(t, "Auto-Bergbau", vollerBauch)
	c.frage = "verkaufen"
	gut, _, _ := c.mitAuswahl(context.Background(), tools, "sell", "", c.buch.beimNamen("Miner 1"))
	if len(*rufe) != 2 || (*rufe)[1] != "map[after:true order:auto_mine ship:7]" || len(gut) != 1 || !strings.Contains(gut[0], "danach geht die Arbeit weiter") {
		t.Errorf("%q %q", gut, *rufe)
	}
	if got := c.fehlendes([]any{map[string]any{"ware": "scanning_arrays", "lacks": 3.0}}); !strings.HasPrefix(got, "3 ") || strings.Contains(got, "_") {
		t.Error(got)
	}
}

func TestMitBrainKuemmertErSich(t *testing.T) {
	c, rufe, tools := bergmann(t, "Auto-Bergbau", vollerBauch)
	if got := c.kuemmertSich(context.Background(), tools, time.Now()); got != "" || len(*rufe) != 0 {
		t.Errorf("ohne BRAIN handelt er nicht: %q %q", got, *rufe)
	}
	c.hatBrain = true
	got := c.kuemmertSich(context.Background(), tools, time.Now())
	if got != "Miner 1 war voll: zuerst verkauft 985 Eis an Skyhook. Danach geht die Arbeit weiter." || len(*rufe) != 2 {
		t.Errorf("%q %q", got, *rufe)
	}
	if got := c.kuemmertSich(context.Background(), tools, time.Now()); got != "" {
		t.Errorf("zweimal: %q", got)
	}
}

func TestRaketenNichtDortWoErSteht(t *testing.T) {
	c, _ := verkaufsCrew(t, "in der station gibt es keine raketen")
	c.host = &customCallHost{callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
		if name == "map" {
			return textErgebnis(`{"map":{"sectors":[{"name":"Lundre","jumps":0,"stations":[{"id":511,"name":"Lundre Eisextraktor","kind":"Fabrik"},{"id":512,"name":"Lundre Schmelze","kind":"Fabrik"}]},{"name":"Tarsis","jumps":1,"stations":[{"id":211,"name":"Tarsis-Außenposten","kind":"Außenposten"},{"id":212,"name":"Tarsis-Werft","kind":"Werft"}]}]}}`), nil
		}
		return textErgebnis(`{"ok":true}`), nil
	}}
	c.buch.lerne(`{"player":{"ship":99,"ship_name":"Sturmvogel","docked_at":511}}`)
	got := c.stationsAuskunft(context.Background(), []mcp.Tool{{Name: "map"}}, time.Now())
	if strings.Contains(got, "Eisextraktor") || !strings.Contains(got, "Tarsis-Werft") {
		t.Error(got)
	}
	c.buch.lerne(`{"player":{"ship":99,"ship_name":"Sturmvogel","docked_at":212}}`)
	if got = c.stationsAuskunft(context.Background(), []mcp.Tool{{Name: "map"}}, time.Now()); strings.Contains(got, "Eisextraktor") || strings.Contains(got, "Werft") {
		t.Error(got)
	}
}

func TestMitBrainLaedtErNach(t *testing.T) {
	c, rufe, tools := bergmann(t, "Auto-Bergbau", "Unterwegs zu einem Eis-Feld")
	lage := func(feinde int) {
		c.buch.lerne(fmt.Sprintf(`{"player":{"id":99,"ship":99,"ship_name":"Sturmvogel","hostile_ships_near":%d},"led_ships":[{"id":8,"name":"Falke","missiles":0,"hull":100,"order":"Schützen · Sturmvogel","doing":"Schützt"},{"id":9,"name":"Habicht","hull":40,"order":"Schützen · Sturmvogel","doing":"Schützt"}]}`, feinde))
	}
	lage(2)
	if got := c.kuemmertSich(context.Background(), tools, time.Now()); got != "" || len(*rufe) != 0 {
		t.Errorf("ohne BRAIN: %q %q", got, *rufe)
	}
	c.hatBrain = true
	if got := c.kuemmertSich(context.Background(), tools, time.Now()); got != "" || len(*rufe) != 0 {
		t.Errorf("bei Gefahr bleibt er: %q %q", got, *rufe)
	}
	lage(0)
	got := c.kuemmertSich(context.Background(), tools, time.Now())
	if got != "Falke hat keine Raketen mehr und fliegt nachladen." || len(*rufe) != 2 || (*rufe)[0] != "map[order:rearm ship:8]" || !strings.Contains((*rufe)[1], "after:true order:protect") {
		t.Errorf("%q %q", got, *rufe)
	}
}

// Dans Runde vom 2.1.2027: Die Warnung kam erst, als die Feinde schon weg waren.
func TestAlteFeindwarnungFaelltWeg(t *testing.T) {
	nachholTakt = time.Millisecond
	defer func() { nachholTakt = time.Second }()
	for _, weg := range []bool{false, true} {
		c, _ := verkaufsCrew(t, "")
		gesagt := make(chan string, 2)
		c.host = &customCallHost{callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
			gesagt <- fmt.Sprint(args)
			return textErgebnis(`{"ok":true}`), nil
		}}
		c.spielFehler = "say it in 40 seconds"
		if !c.holeNach(context.Background(), []mcp.Tool{{Name: "say"}}, c.t(feindeNah["four or more"])) {
			t.Fatal("holt nicht nach")
		}
		if weg {
			c.aenderung(map[string]any{"changed": []any{"hostile ships near the player: none (was: four or more)"}}, func(string) bool { return true }, time.Now())
		}
		select {
		case s := <-gesagt:
			if weg {
				t.Error("veraltet: " + s)
			}
		case <-time.After(300 * time.Millisecond):
			if !weg {
				t.Error("nicht nachgeholt")
			}
		}
	}
}

// Dan am 2.1.2027: Mit BRAIN sollen Kampfschiffe kaempfen und fliehen, wenn es aussichtslos ist.
func TestMitBrainKaempfenSie(t *testing.T) {
	c, rufe, tools := bergmann(t, "Auto-Bergbau", "Unterwegs zu einem Eis-Feld")
	lage := func(feinde, huelle int, order string) string {
		raw := fmt.Sprintf(`{"player":{"id":99,"ship":99,"ship_name":"Sturmvogel","sector":5,"hostile_ships_near":%d},"led_ships":[{"id":8,"name":"Falke","sector":5,"hull":%d,"order":%q},{"id":7,"name":"Miner 1","sector":5,"hull":100,"order":"Auto-Bergbau"},{"id":9,"name":"Habicht","sector":6,"hull":100,"order":"Keine Befehle"}]}`, feinde, huelle, order)
		c.buch.lerne(raw)
		return raw
	}
	c.aktuelleAnfrageChat = false
	jetzt := time.Now()
	lage(3, 100, "Mir folgen")
	c.stehtBei(context.Background(), tools, jetzt)
	if len(*rufe) != 0 {
		t.Fatalf("ohne BRAIN: %q", *rufe)
	}
	c.hatBrain = true
	c.spielerWort = map[string]time.Time{"8": jetzt}
	c.stehtBei(context.Background(), tools, jetzt)
	if len(*rufe) != 0 {
		t.Fatalf("gegen sein eben gesagtes Wort: %q", *rufe)
	}
	jetzt = jetzt.Add(2 * time.Minute)
	c.stehtBei(context.Background(), tools, jetzt)
	c.stehtBei(context.Background(), tools, jetzt)
	if len(*rufe) != 2 || (*rufe)[0] != "map[order:protect ship:8 target:99]" || !strings.Contains((*rufe)[1], "Ich greife ein: Falke") {
		t.Fatalf("%q", *rufe)
	}
	for _, f := range []struct{ feinde, rufe int }{{2, 0}, {6, 2}} {
		*rufe = nil
		c.huellen, c.rueckzug = nil, nil
		c.bedroht = map[string]bedrohung{"8": {"", jetzt, f.feinde}}
		c.rettetSchiffe(context.Background(), tools, lage(f.feinde, 90, "Schützen · Sturmvogel"), jetzt)
		c.rettetSchiffe(context.Background(), tools, lage(f.feinde, 55, "Schützen · Sturmvogel"), jetzt)
		if len(*rufe) != f.rufe || f.rufe > 0 && ((*rufe)[0] != "map[order:retreat ship:8]" || !strings.Contains((*rufe)[1], "zu viele")) {
			t.Errorf("%d Feinde: %q", f.feinde, *rufe)
		}
	}
}
