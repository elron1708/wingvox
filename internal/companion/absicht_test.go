package companion

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
)

var marktDabei bool

// flotteBei baut einen Begleiter mit Kampfschiff, Miner und Haendler.
func flotteBei(t *testing.T, antworten map[string]string, deutungen ...string) (*Controller, *[]string, *[]string, func(string) string) {
	t.Helper()
	var befehle, gesagt []string
	warner.wer, warner.bis = nil, time.Time{}
	c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: "Nova"}, &customCallHost{callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
		switch name {
		case "say":
			gesagt = append(gesagt, fmt.Sprint(args["text"]))
		case "order":
			befehle = append(befehle, fmt.Sprint(args["order"], " ", args["ship"]))
		case "options":
			name = fmt.Sprint(args["about"])
		}
		if a := antworten[name]; a != "" {
			return textErgebnis(a), nil
		}
		return textErgebnis(`{"ok":true}`), nil
	}}, &drehbuchModell{deutungen: deutungen})
	if err != nil {
		t.Fatal(err)
	}
	c.SetzeKonfigurationspfad(t.TempDir() + "/config.json")
	c.buch.lerne(`{"led_ships":[{"id":1,"name":"Miner 1","sector_name":"Varna"},{"id":2,"name":"Autohändler 1","order":"Auto-Handel","doing":"Nach Varna: kauft 59 Eis"},{"id":3,"name":"Kestrel","sector_name":"Varna","shield":40}],"player_ship":{"id":99,"name":"Tempest 1","sector_name":"Ostukar"}}`)
	tools := []mcp.Tool{{Name: "say"}, {Name: "state"}, {Name: "map"}, spielOrderGanz, {Name: "options", Description: "about: finance, ship_orders"}}
	if marktDabei {
		tools = append(tools, mcp.Tool{Name: "market"})
		tools[3].InputSchema = []byte(`{"type":"object","properties":{"order":{"type":"string"},"ship":{"type":"integer"},"station":{"type":"integer"},"ware":{"type":"string"},"amount":{"type":"integer"},"after":{"type":"boolean"}},"required":["order"]}`)
	}
	return c, &befehle, &gesagt, func(satz string) string {
		vorher := len(gesagt)
		c.frage, c.aktuelleAnfrageChat, c.lastEvent, c.gegeben, c.deut, c.sprueche = satz, true, time.Now().Add(50*time.Millisecond), nil, nil, 0
		// Die Uhr von Windows steht zwischen zwei Saetzen sonst still, und der zweite gilt als Wiederholung.
		c.beantworte(context.Background(), tools, `{"events":[{"event":"chat"}]}`)
		return strings.Join(gesagt[vorher:], "|")
	}
}

const alleHandeln = `{"sinn":"mehr verdienen","art":"order","thema":"other","orders":[{"ship":"Miner 1","order":"auto_trade"},{"ship":"Autohändler 1","order":"auto_trade"}]}`

func TestJederVerdientMitSeinerArbeit(t *testing.T) {
	_, befehle, _, sag := flotteBei(t, nil, alleHandeln)
	sag("holt raus was geht")
	if fmt.Sprint(*befehle) != "[auto_mine 1]" { // der Haendler handelt schon
		t.Errorf("%v", *befehle)
	}
}

func TestFliehenUndHerkommen(t *testing.T) {
	_, befehle, gesagt, sag := flotteBei(t, nil, `{"sinn":"fliehen","art":"order","thema":"other","orders":[{"ship":"Kestrel","order":"retreat"}]}`)
	sag("nichts wie weg und dann zu mir")
	if fmt.Sprint(*befehle) != "[follow 3]" || !strings.Contains(fmt.Sprint(*gesagt), "Kestrel ist noch in Varna") {
		t.Errorf("%v %q", *befehle, *gesagt)
	}
}

func TestFrageIstKeinBefehl(t *testing.T) {
	_, befehle, _, sag := flotteBei(t, nil, `{"sinn":"herkommen","art":"order","thema":"other","orders":[{"ship":"all","order":"herkommen"}]}`)
	sag("sind alle Mann bei mir?")
	if len(*befehle) != 0 {
		t.Errorf("%v", *befehle)
	}
}

func TestFragtNachUndMerktSichDieAntwort(t *testing.T) {
	unklar := `{"sinn":"?","art":"order","thema":"other","orders":[{"ship":"Kestrel","order":"attack"}]}`
	c, befehle, _, sag := flotteBei(t, nil, unklar, `{"sinn":"beschützen","art":"order","thema":"other","orders":[{"ship":"Kestrel","order":"protect"}]}`, unklar)
	if got := sag("Kestrel zeig mal Zähne"); got != "Meinst du, die Schiffe sollen angreifen?" || len(*befehle) != 0 {
		t.Fatalf("%q %v", got, *befehle)
	}
	sag("nein, beschützen")
	if fmt.Sprint(*befehle) != "[protect 3]" {
		t.Fatalf("%v", *befehle)
	}
	if g, _ := c.gelerntZu("Kestrel zeig mal Zähne"); g.Befehl != "protect" {
		t.Fatalf("nicht gelernt: %+v", g)
	}
	sag("Kestrel zeig mal Zähne")
	if fmt.Sprint(*befehle) != "[protect 3 protect 3]" {
		t.Errorf("fragt noch einmal: %v", *befehle)
	}
	c, befehle, _, sag = flotteBei(t, nil, unklar)
	sag("Kestrel zeig mal Zähne")
	if got := sag("nein"); got != "Gut, dann ändere ich nichts." || len(*befehle) != 0 {
		t.Errorf("%q %v", got, *befehle)
	}
	if c.nachhaken != nil {
		t.Error("fragt ewig weiter")
	}
}

func TestStationFuerRaketenUndNachfrage(t *testing.T) {
	karte := map[string]string{"map": `{"map":{"sectors":[{"id":1,"name":"Ostukar","jumps":0,"stations":[{"id":7,"name":"Ostukar Außenposten"}]},{"id":2,"name":"Varna","jumps":1,"stations":[{"id":8,"name":"Varna-Werft"}]}]}}`}
	_, _, _, sag := flotteBei(t, karte)
	for _, s := range []string{"wo kann ich in der nähe raketen kaufen", "ja welche station", "WELCHE?"} {
		if got := sag(s); !strings.Contains(got, "Varna-Werft im Sektor Varna") {
			t.Errorf("%s: %q", s, got)
		}
	}
}

func TestGewinnUndSchiffsbau(t *testing.T) {
	_, _, _, sag := flotteBei(t, map[string]string{
		"finance":     `{"ok":true,"finance":{"hours":6,"ships":[{"ship":2,"name":"Autohändler 1","earned":52000,"spent":30500,"an_hour":3583}]}}`,
		"ship_orders": `{"ok":true,"ship_orders":[{"class":"Kestrel","percent":40,"missing":{"hull_parts":12},"seconds_left":600}]}`,
	})
	for satz, soll := range map[string]string{
		"profit?":                              "Autohändler 1: eingenommen 52.000, ausgegeben 30.500, Gewinn 21.500, je Stunde 3.583",
		"wie viel habt ihr schon eingenommen?": "Gewinn 21.500",
		"wie weit sind die schiffe im bau?":    "Kestrel: 40 Prozent fertig",
	} {
		if got := sag(satz); !strings.Contains(got, soll) {
			t.Errorf("%s: %q", satz, got)
		}
	}
	_, _, _, sag = flotteBei(t, map[string]string{"finance": `{"ok":false,"error":"no"}`})
	if got := sag("profit?"); strings.Contains(got, "Gewinn") {
		t.Errorf("erfunden: %q", got)
	}
}

func TestBeiBeschussFliehen(t *testing.T) {
	c, befehle, gesagt, sag := flotteBei(t, nil)
	schuss := `{"events":[{"event":"under_fire","ship":1,"name":"Miner 1"}]}`
	tools := []mcp.Tool{{Name: "say"}, spielOrderGanz}
	c.aktuelleAnfrageChat = false
	c.fliehtVorBeschuss(context.Background(), tools, schuss, time.Now())
	sag("wenn ihr angegriffen werdet immer fliehen")
	c.aktuelleAnfrageChat = false
	c.fliehtVorBeschuss(context.Background(), tools, schuss, time.Now())
	c.fliehtVorBeschuss(context.Background(), tools, schuss, time.Now())
	if fmt.Sprint(*befehle) != "[retreat 1]" || !strings.Contains(fmt.Sprint(*gesagt), "Miner 1 wird beschossen") {
		t.Errorf("%v %q", *befehle, *gesagt)
	}
	sag("bei beschuss nicht mehr immer fliehen")
	if c.flieht {
		t.Error("gilt weiter")
	}
}

func TestFesteMeldungenNurEinmal(t *testing.T) {
	c, _, gesagt, _ := flotteBei(t, nil)
	d, _, auch, _ := flotteBei(t, nil)
	d.cfg.BegleiterName = "RED"
	crew := NeueCrew()
	c.crew, d.crew = crew, crew
	ev := `{"events":[{"id":285,"title":"Lage melden","ended":"done","reward":"3.000 Cr","event":"mission_over"}]}`
	weg := `{"events":[{"ship":3,"name":"Kestrel","event":"ship_lost"},{"taken_back":[{"ship":99}],"event":"trust"}]}`
	for _, e := range []string{ev, weg} {
		for _, x := range []*Controller{c, d} {
			if !x.meldeFest(context.Background(), []mcp.Tool{{Name: "say"}}, e, time.Now()) {
				t.Error("nicht erledigt")
			}
		}
	}
	if got := strings.Join(*gesagt, "|"); got != "Der Auftrag „Lage melden“ ist geschafft, Belohnung: 3.000 Credits.|Wir haben verloren: Kestrel." || len(*auch) != 0 {
		t.Errorf("%q %q", got, *auch)
	}
}

func TestZuVieleAnrufeWerdenNachrichten(t *testing.T) {
	c, _, _, _ := flotteBei(t, nil)
	if c.missionsHinweis(`the player wants calls out of the blue only so often (calls): the next may come in 408 seconds. Write it (message)`) == "" || time.Until(c.erz.missionen.anrufAb) < 400*time.Second {
		t.Fatal("Pause nicht gemerkt")
	}
	if n := c.alsNachricht(map[string]any{"do": "call", "person": "x", "text": "Hallo", "regard_by": 3}); n["do"] != "message" || n["text"] != "Hallo" {
		t.Errorf("%v", n)
	}
}

// Funde aus dem nachgestellten Spiel: Deckung heisst fliehen, „ihr“ meint alle
// Arbeitsschiffe, und nach dem Verkauf geht die Arbeit weiter.
func TestSinnregeln(t *testing.T) {
	falke := map[string]any{"id": 11.0, "name": "Falke"}
	miner := map[string]any{"id": 21.0, "name": "Miner 1"}
	haendler := map[string]any{"id": 32.0, "name": "Autohändler 2"}
	alle := []map[string]any{falke, miner, haendler}
	for _, f := range []struct {
		satz   string
		rein   map[string]string
		raus   string
		danach bool
	}{
		{"scheiße, die anderen Frachter sofort in Deckung!", map[string]string{"11": "protect", "21": "protect", "32": "protect"}, "21:retreat 32:retreat", false},
		{"Falke, geh in Deckung", map[string]string{"11": "protect"}, "11:retreat", false},
		{"gebt mir alle Deckung", map[string]string{"11": "protect", "21": "protect", "32": "protect"}, "11:protect", false},
		{"ich brauch Geld, seht zu dass ihr was reinholt", map[string]string{"32": "auto_trade"}, "21:auto_mine 32:auto_trade", false},
		{"Autohändler 2 soll handeln", map[string]string{"32": "auto_trade"}, "32:auto_trade", false},
		{"dann mach ihn leer und lass ihn weiterarbeiten", map[string]string{"21": "sell"}, "21:sell", true},
		{"mach ihn leer und lass ihn weiterarbeiten", map[string]string{"11": "continue", "21": "sell", "32": "auto_trade"}, "21:sell", true},
		{"dann mach ihn leer und lass ihn weiterarbeiten", map[string]string{"21": "auto_trade"}, "21:auto_mine", false},
		{"der Miner soll ab jetzt handeln", map[string]string{"21": "auto_trade"}, "21:auto_trade", false},
		{"gut, Falke, hol ihn dir", map[string]string{"11": "collect"}, "11:attack", false},
		{"Falke, hol die Kiste da", map[string]string{"11": "collect"}, "11:collect", false},
		{"nee lass, komm zurück zu mir", map[string]string{"11": "follow", "21": "follow", "32": "follow"}, "11:follow", false},
		{"alle zu mir außer den Händlern", map[string]string{"11": "follow", "21": "follow", "32": "hold"}, "11:follow 21:follow", false},
		{"kommt alle zurück zu mir", map[string]string{"11": "follow", "21": "follow", "32": "follow"}, "11:follow 21:follow 32:follow", false},
	} {
		c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: "Kim"}, &customCallHost{}, &drehbuchModell{})
		if err != nil {
			t.Fatal(err)
		}
		c.buch.schiffe = map[string]map[string]any{"11": falke, "21": miner, "32": haendler}
		c.frage, c.besprochen = f.satz, "11"
		d := &deutung{art: artBefehl}
		for _, s := range alle {
			if b := f.rein[fmt.Sprint(s["id"])]; b != "" {
				d.auftraege = append(d.auftraege, auftrag{s, b, ""})
			}
		}
		d = c.passeAn(d)
		var ist []string
		for _, a := range d.auftraege {
			ist = append(ist, fmt.Sprint(a.schiff["id"])+":"+a.befehl)
		}
		slices.Sort(ist)
		if strings.Join(ist, " ") != f.raus || d.danachArbeit != f.danach {
			t.Errorf("%s: %v %v", f.satz, ist, d.danachArbeit)
		}
	}
}

func TestAusserDenHaendlern(t *testing.T) {
	b := &bordbuch{schiffe: map[string]map[string]any{"11": {"id": 11.0, "name": "Falke"}, "21": {"id": 21.0, "name": "Miner 1"}, "31": {"id": 31.0, "name": "Autohändler 1"}, "32": {"id": 32.0, "name": "Autohändler 2"}}}
	for satz, soll := range map[string]string{"alle zu mir außer den Händlern": "Falke Miner 1", "alle zu mir außer Autohändler 1": "Falke Miner 1 Autohändler 2", "alle zu mir": "Falke Miner 1 Autohändler 1 Autohändler 2"} {
		var ist []string
		for _, s := range b.genannte(satz) {
			ist = append(ist, fmt.Sprint(s["name"]))
		}
		if strings.Join(ist, " ") != soll {
			t.Errorf("%s: %v", satz, ist)
		}
	}
	if istFrage("und keiner greift irgendwen an, klar?") || !nurVerbot("und keiner greift irgendwen an, klar?") || !istFrage("ist das klar?") {
		t.Error("„klar?“ am Ende ist keine Frage")
	}
	if !reNurWarum.MatchString("wieso das denn?") || !reNurWarum.MatchString("warum denn das jetzt?") || reNurWarum.MatchString("warum macht der Miner nix?") {
		t.Error("blankes Warum")
	}
}
