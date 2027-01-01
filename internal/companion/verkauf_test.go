package companion

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

func verkaufsCrew(t *testing.T, frage string) (*Controller, *[]string) {
	var rufe []string
	c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: "Nova"}, &customCallHost{callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
		rufe = append(rufe, fmt.Sprint(name, args))
		if name == "market" {
			return textErgebnis(`{"ok":true,"market":{"buyers":[{"station":221,"price":90}]}}`), nil
		}
		return textErgebnis(`{"ok":true}`), nil
	}}, &drehbuchModell{})
	if err != nil {
		t.Fatal(err)
	}
	c.buch.lerne(`{"led_ships":[{"id":1,"name":"DU Magpie 1","order":"Auto-Bergbau"},{"id":2,"name":"Autohändler 1","cargo":{"utility_tools":154}},{"id":3,"name":"Autohändler 2"}]}`)
	c.aktuelleAnfrageChat, c.frage = true, frage
	return c, &rufe
}

func TestVerkaufNimmtDieLadungUndFragtNachPreisen(t *testing.T) {
	c, rufe := verkaufsCrew(t, "Dann soll der Autohändler 1 Platz machen und seine Waren verkaufen.")
	tools := []mcp.Tool{{Name: "say"}, {Name: "order"}, {Name: "market"}}
	gib := func(a string) string {
		return c.fuehreToolAus(context.Background(), provider.ToolCall{ID: "x", Name: "order", Arguments: a}, tools, nil)
	}
	if got := gib(`{"order":"sell","ship":2,"ware":"plasma","amount":50}`); !strings.Contains(got, "221") {
		t.Fatalf("Preise fehlen: %s", got)
	}
	gib(`{"order":"sell","ship":2,"ware":"plasma","amount":50,"station":221}`)
	if len(*rufe) != 2 || (*rufe)[1] != "ordermap[amount:154 order:sell ship:2 station:221 ware:utility_tools]" {
		t.Errorf("%q", *rufe)
	}
	c.spielFehler = "No such ware"
	gib(`{"order":"attack","ship":2,"target":99}`)
	gib(`{"order":"patrol","ship":2,"sector":4}`)
	if len(*rufe) != 2 {
		t.Errorf("Ersatzbefehl ging ins Spiel: %q", *rufe)
	}
	c.frage = "Greif den Piraten an"
	gib(`{"order":"attack","ship":2,"target":99}`)
	if len(*rufe) != 3 {
		t.Errorf("gewuenschter Angriff fehlt: %q", *rufe)
	}
}

func TestSaetzeAusDemMitschnitt(t *testing.T) {
	for frage, soll := range map[string]string{
		"Also Schiffe wieder steuern und Arbeit wieder aufnehmen.": "arbeit 3",
		"Schick die Händler wieder auf die Handelsroute.":          "auto_trade 2",
		"Schick mal einen Händler wieder auf die Handelsroute.":    " 0",
		"Magpie soll Eis abbauen und Autohändler 2 mir folgen.":    " 0",
		"Du sollst Geld verdienen.":                                "arbeit 3",
		"Besort einfach Geld verdienen.":                           "arbeit 3",
		"Wie kann ich hier Geld verdienen?":                        " 0",
		"Wann nehmen die Schiffe ihre Arbeit wieder auf?":          " 0",
	} {
		c, _ := verkaufsCrew(t, frage)
		b, s := c.netzBefehl()
		if got := fmt.Sprint(b, " ", len(s)); got != soll {
			t.Errorf("%q: %s statt %s", frage, got, soll)
		}
	}
}

func TestPreiseStehenBeiDerFrageDabei(t *testing.T) {
	c, rufe := verkaufsCrew(t, "Wo verkaufe ich meine Werkzeuge am besten?")
	tools := []mcp.Tool{{Name: "say"}, {Name: "order"}, {Name: "market"}}
	if got := c.preise(context.Background(), tools); !strings.Contains(got, "221") || len(*rufe) != 1 {
		t.Errorf("Preise fehlen: %q, %q", got, *rufe)
	}
	c.frage = "Verkauf die Werkzeuge"
	if got := c.preise(context.Background(), tools); got != "" {
		t.Errorf("Befehl ist keine Preisfrage: %q", got)
	}
}

func TestModulBefehle(t *testing.T) {
	c, rufe := verkaufsCrew(t, "Autohändler 1, reparier dein Triebwerk")
	gib := func(a string) string {
		return c.fuehreToolAus(context.Background(), provider.ToolCall{ID: "x", Name: "order", Arguments: a}, []mcp.Tool{{Name: "order"}}, nil)
	}
	gib(`{"order":"repair","ship":2}`)
	if len(*rufe) != 1 || !strings.Contains((*rufe)[0], "repair_modules") {
		t.Errorf("%q", *rufe)
	}
	c.frage = "Bau beim Autohändler 1 einen besseren Schild ein"
	if got := gib(`{"order":"fit_module","ship":2,"slot":"shield_1"}`); !strings.Contains(got, "module") || len(*rufe) != 1 {
		t.Errorf("Einbau ohne Modulnamen: %q, %q", got, *rufe)
	}
}

func TestNurGenannteSchiffeBekommenBefehle(t *testing.T) {
	c, rufe := verkaufsCrew(t, "Magpie 1 baut Eis ab und Autohändler 1 beschützt mich")
	for _, a := range []string{`{"order":"auto_mine","ship":1}`, `{"order":"protect","ship":2,"target":99}`, `{"order":"auto_mine","ship":3}`} {
		c.fuehreToolAus(context.Background(), provider.ToolCall{ID: "x", Name: "order", Arguments: a}, []mcp.Tool{{Name: "order"}}, nil)
	}
	if len(*rufe) != 2 || strings.Contains(fmt.Sprint(*rufe), "ship:3") {
		t.Errorf("%q", *rufe)
	}
	c.buch.lerne(`{"led_ships":[{"id":2,"name":"Autohändler 1","hull":41}]}`)
	c.frage = "Wie geht es Autohändler 1?"
	if got := c.befinden(); !strings.Contains(got, "Autohändler 1") {
		t.Errorf("Stand fehlt: %q", got)
	}
}

func TestZweitesSchiffWirdNichtVergessen(t *testing.T) {
	for frage, soll := range map[string]int{
		"Magpie 1 und Autohändler 1 sollen mir beide folgen":          2,
		"Magpie 1 soll mir folgen und Autohändler 1 soll Eis abbauen": 1,
	} {
		c, rufe := verkaufsCrew(t, frage)
		tools := []mcp.Tool{{Name: "order"}}
		c.fuehreToolAus(context.Background(), provider.ToolCall{ID: "x", Name: "order", Arguments: `{"order":"follow","ship":2,"target":99}`}, tools, nil)
		c.ergaenzeFlotte(context.Background(), tools)
		if len(*rufe) != soll {
			t.Errorf("%s: %q", frage, *rufe)
		}
	}
}

func TestFehlendesSchiffIstDasNochOffene(t *testing.T) {
	c, rufe := verkaufsCrew(t, "Magpie 1 soll Eis abbauen und Autohändler 1 soll mich beschützen")
	tools := []mcp.Tool{{Name: "order", InputSchema: []byte(`{"type":"object","properties":{"ship":{"type":"integer"},"order":{"type":"string"}}}`)}}
	for _, a := range []string{`{"order":"protect","ship":2,"target":99}`, `{"order":"auto_mine"}`} {
		c.fuehreToolAus(context.Background(), provider.ToolCall{ID: "x", Name: "order", Arguments: a}, tools, nil)
	}
	if len(*rufe) != 2 || !strings.Contains((*rufe)[1], "ship:1") {
		t.Errorf("%q", *rufe)
	}
}

const verkaufsMarkt = `{"ok":true,"market":{"sold_at":[{"station":302,"name":"Scannerfabrik","price":295}],"bought_at":[{"station":217,"name":"Werft","price":388},{"station":139,"name":"Skyhook","price":412}]}}`

// Ein voller Haendler verkauft erst und handelt danach weiter, statt nur abzusagen.
func TestVollerHaendlerVerkauftZuerst(t *testing.T) {
	c, _ := verkaufsCrew(t, "Autohändler 1 soll wieder handeln")
	var rufe []string
	c.host = &customCallHost{callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
		if name == "market" {
			return textErgebnis(verkaufsMarkt), nil
		}
		rufe = append(rufe, fmt.Sprint(args))
		if args["order"] == "auto_trade" && args["after"] == nil {
			return textErgebnis(`{"ok":false,"error":"Auto-Trade benötigt 5 m³ freien Container-Speicherplatz."}`), nil
		}
		return textErgebnis(`{"ok":true}`), nil
	}}
	tools := []mcp.Tool{spielOrderGanz, {Name: "market"}, {Name: "say"}}
	tools[0].InputSchema = []byte(`{"type":"object","properties":{"order":{"type":"string"},"ship":{"type":"integer"},"station":{"type":"integer"},"ware":{"type":"string"},"amount":{"type":"integer"},"after":{"type":"boolean"}},"required":["order"]}`)
	schiff := c.buch.beimNamen("Autohändler 1")
	gut, absagen, ok := c.gibBefehle(context.Background(), tools, "", "auto_trade", "", schiff)
	if !ok || len(absagen) > 0 || len(gut) != 1 || !strings.Contains(gut[0], "Skyhook") {
		t.Fatalf("%q %q %v", gut, absagen, ok)
	}
	soll := []string{"map[order:auto_trade ship:2]", "map[amount:154 order:sell ship:2 station:139 ware:utility_tools]", "map[after:true order:auto_trade ship:2]"}
	if fmt.Sprint(rufe) != fmt.Sprint(soll) {
		t.Errorf("%q", rufe)
	}
	if k := besterKaeufer(c.kaeufer(context.Background(), tools, "x"), "verkauf das an der Werft", ""); k.name != "Werft" {
		t.Errorf("genannte Station gilt: %+v", k)
	}
	if gut, _, ok := c.mitAuswahl(context.Background(), tools, "sell", "420 Energiezellen", schiff); !ok || len(gut) != 1 {
		t.Errorf("Autohändler 1 ist keine Menge: %q", gut)
	}
	c.frage = "Autohändler 1 soll 50 davon verkaufen"
	if _, _, ok := c.mitAuswahl(context.Background(), tools, "sell", "", schiff); ok {
		t.Error("eine bestimmte Menge ist nicht alles")
	}
}

func TestZweiFragen(t *testing.T) {
	for frage, soll := range map[string]bool{
		"Wo kann ich mal ein Schiff reparieren lassen, und was kostet mich ein Mining-Schiff?": true,
		"How do I dock and what does a ship cost?":                                             true,
		"Wie baue ich Eis und Erz ab?":                                                         false,
	} {
		if got := reZweiFragen.MatchString(frage); got != soll {
			t.Errorf("%s: %v", frage, got)
		}
	}
}
