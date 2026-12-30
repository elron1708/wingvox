package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

const (
	storyStart = `{"ok":true,"how_to_tell":"You are the hidden storyteller.","companions_here":["Nova"],"actions":[{"do":"call","needs":"person, text"}],
		"book":{"the_player_asked_for":{"players_name":"Alex","language":"German (de)","combat":"some"},
		"people":[{"key":"st1_dock","name":"Ida M. Berg","title":"Dockmaster","nature":"Dry.","regard_for_player":14}]}}`
	angedockt = `{"ok":true,"companions_here":["Nova"],"events":[{"event":"docked","name":"Außenposten","station":2,"who":{"person":"st2_dock","name":"Bo B. Rask","title":"Dockmaster","nature":"A joker.","regard_for_strangers":-43}}],
		"moment":{"in_flight":false,"next_call_out_of_the_blue_in_seconds":0,"sector":49,"sector_name":"Merialis"}}`
	angerufen = `{"ok":true,"events":[{"event":"hailed","text":"Hallo, darf ich landen?","asks_for_a_berth":true,"who":{"person":"st2_dock","name":"Bo B. Rask","title":"Dockmaster"}}],
		"moment":{"in_flight":true,"next_call_out_of_the_blue_in_seconds":400,"sector":49}}`
)

// erzaehle spielt Ereignisse durch und liefert die act-Aufrufe, die ankamen.
func erzaehle(t *testing.T, m *drehbuchModell, antwort func(string) string, ereignisse ...string) []string {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var rufe []string
	i := 0
	host := &customCallHost{callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
		switch name {
		case "wait":
			if i >= len(ereignisse) {
				cancel()
				return nil, context.Canceled
			}
			i++
			return textErgebnis(ereignisse[i-1]), nil
		case "take_pilot":
			return textErgebnis(storyStart), nil
		case "act":
			b, _ := json.Marshal(args)
			rufe = append(rufe, string(b))
			return textErgebnis(antwort(string(b))), nil
		}
		return textErgebnis(`{"ok":true}`), nil
	}}
	c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: "Storyteller"}, host, m)
	if err != nil {
		t.Fatal(err)
	}
	c.SetzeKonfigurationspfad(t.TempDir() + "/config.json")
	if err := c.schleifeFuerTest(ctx, []mcp.Tool{{Name: "wait"}, {Name: "take_pilot"}, {Name: "act"}, {Name: "see"}, {Name: "story"}}); err != nil {
		t.Fatal(err)
	}
	return rufe
}

func gut(string) string { return `{"ok":true,"results":[{"do":"call","ok":true}]}` }

func TestErzaehlerPacktVerschachtelteAktionenAus(t *testing.T) {
	m := &drehbuchModell{antworten: []*provider.Response{antwort(ruf("act",
		`{"actions":[{"do":"call","needs":{"person":"Rask","text":"Willkommen, the player.","remember":"The player's ship is new.","regard_by":25}}]}`))}}
	rufe := erzaehle(t, m, gut, angerufen)
	if len(rufe) != 1 {
		t.Fatalf("Aufrufe: %v", rufe)
	}
	for _, soll := range []string{`"person":"st2_dock"`, `"text":"Willkommen, Alex."`, `"remember":"Alex' ship is new."`, `"regard_by":10`} {
		if !strings.Contains(strings.ReplaceAll(rufe[0], `\u0026`, "&"), soll) && !strings.Contains(rufe[0], strings.ReplaceAll(soll, "Alex'", "Alexs")) {
			t.Errorf("%s fehlt in %s", soll, rufe[0])
		}
	}
	if strings.Contains(rufe[0], "needs") {
		t.Errorf("noch verschachtelt: %s", rufe[0])
	}
	frage := m.anfragen[0].Messages[0].Content
	for _, soll := range []string{"Alex", "Bo B. Rask"} {
		if !strings.Contains(frage, soll) {
			t.Errorf("%q fehlt im Auftrag:\n%s", soll, frage)
		}
	}
	if !strings.Contains(m.anfragen[0].System, "Deutsch") {
		t.Error("Sprache der Geschichte fehlt")
	}
}

func TestErzaehlerAntwortetImmerWennDerSpielerSpricht(t *testing.T) {
	// Der Text kommt ohne Werkzeug: Wer angesprochen ist, steht fest.
	m := &drehbuchModell{antworten: []*provider.Response{{Text: "Plattform zwei ist frei, Alex."}, {Text: "Ich sagte doch: Plattform zwei."}}}
	rufe := erzaehle(t, m, gut, angerufen, strings.Replace(angerufen, "darf ich landen", "wirklich", 1))
	if len(rufe) != 2 || !strings.Contains(rufe[0], `"person":"st2_dock"`) {
		t.Fatalf("Aufrufe: %v", rufe)
	}
	if len(m.anfragen[0].Tools) != 0 || !strings.Contains(rufe[0], `"clearance":"granted"`) {
		t.Error("Hinweis auf die Landeerlaubnis fehlt")
	}
	if !strings.Contains(m.anfragen[1].Messages[0].Content, "Plattform zwei ist frei") {
		t.Error("Das Gespräch wird nicht mitgegeben")
	}
}

func TestErzaehlerGibtNachZweiGleichenFehlernAuf(t *testing.T) {
	a := antwort(ruf("act", `{"actions":[{"do":"call","person":"st2_dock","text":"Hallo Captain."}]}`))
	m := &drehbuchModell{antworten: []*provider.Response{a, a, a, a}}
	rufe := erzaehle(t, m, func(string) string {
		return `{"ok":true,"failed":1,"results":[{"do":"call","ok":false,"error":"too early"}]}`
	}, angerufen)
	if len(rufe) != 2 {
		t.Fatalf("zwei Versuche erwartet: %v", rufe)
	}
}

// Kommen mehrere Dinge auf einmal, geht keines verloren.
func TestErzaehlerArbeitetAllesAb(t *testing.T) {
	alles := `{"ok":true,"events":[{"event":"keep_the_book"},{"event":"moment","note":"Make something happen now"},
		{"event":"hailed","text":"Hallo?","who":{"person":"st1_dock","name":"Ida M. Berg"}},{"event":"player_wrote","text":"Danke dir!","who":{"person":"st2_dock","name":"Bo B. Rask"}}],
		"moment":{"next_call_out_of_the_blue_in_seconds":300,"sector":49}}`
	m := &drehbuchModell{antworten: []*provider.Response{{Text: "Ja, Alex?"}, {Text: "Gern geschehen, Alex."}, {Text: "Alex war in Merialis."}}}
	rufe := erzaehle(t, m, gut, alles)
	if len(rufe) != 3 {
		t.Fatalf("%d statt 3: %v", len(rufe), rufe)
	}
	for i, soll := range []string{`"person":"st1_dock"`, `"person":"st2_dock"`, `"do":"recap"`} {
		if !strings.Contains(rufe[i], soll) {
			t.Errorf("%d: %s fehlt in %s", i, soll, rufe[i])
		}
	}
}

func TestErzaehlerVerdrehteRollenUndBegleiter(t *testing.T) {
	m := &drehbuchModell{antworten: []*provider.Response{
		antwort(ruf("act", `{"actions":[{"do":"call","person":"st2_dock","text":"Guten Tag, Dockmaster. Ich will landen."}]}`)),
		antwort(ruf("act", `{"actions":[{"do":"person","name":"Nova","key":"Nova"},{"do":"call","person":"st2_dock","text":"Na endlich, Captain."}]}`)),
	}}
	rufe := erzaehle(t, m, gut, angerufen)
	if len(rufe) != 1 || strings.Contains(rufe[0], "Nova") || !strings.Contains(rufe[0], "Na endlich") {
		t.Fatalf("Aufrufe: %v", rufe)
	}
}

func TestCloudErzaehlerKenntFiguren(t *testing.T) {
	b := extrahiereTakePilotBriefing(storyStart, 11000)
	for _, soll := range []string{"st1_dock", "Alex", "call(person, text)", "ERLAUBTE AKTIONEN"} {
		if !strings.Contains(b, soll) {
			t.Errorf("%q fehlt:\n%s", soll, b)
		}
	}
}

const spielstart = `{"ok":true,"brain":true,"personality":"frech","how_to_talk":"Short.","how_to_think":"Lang.","talk":"talkative",
	"orders":[{"order":"follow","needs":"target (ship)","does":"Fly with the ship"},{"order":"neuer_befehl","does":"Kam mit einem Update"}]}`

func TestBegleiterBriefingBehaeltAlleBefehle(t *testing.T) {
	b := begleiterBriefing(spielstart, "de")
	for _, soll := range []string{"frech", "follow [target (ship)]", "neuer_befehl", "BRAIN"} {
		if !strings.Contains(b, soll) {
			t.Errorf("%q fehlt:\n%s", soll, b)
		}
	}
}

var spielOrder = mcp.Tool{Name: "order", InputSchema: json.RawMessage(`{"type":"object","properties":{"order":{"type":"string","enum":["follow","hold","protect","fly_to","dock"]},"ship":{"type":"integer"},"station":{"type":"integer"},"sector":{"type":"integer"},"target":{"type":"integer"}},"required":["order"]}`)}

func flottenController(t *testing.T) *Controller {
	c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: "Nova"}, &customCallHost{}, &drehbuchModell{})
	if err != nil {
		t.Fatal(err)
	}
	c.buch.lerne(`{"led_ships":[{"id":1,"name":"DU Magpie 1","order":"Auto-Bergbau"},{"id":2,"name":"Autohändler 1"},{"id":3,"name":"Autohändler 2"}],"player_ship":{"id":99,"name":"Wayfarer","sector_name":"Merialis"}}`)
	c.aktuelleAnfrageChat = true
	return c
}

func TestFolgeMirBekommtDasSpielerschiff(t *testing.T) {
	for frage, schiff := range map[string]any{"Magpie, folge mir": 1.0, "Autohändler zwei, komm und folge mir": 3.0} {
		c := flottenController(t)
		c.frage = frage
		args := map[string]any{"order": "follow", "target": "player"}
		if p := c.pruefeArgumente(spielOrder, args); p != "" {
			t.Fatal(p)
		}
		if halt := c.pruefeBefehl(spielOrder, args); halt != "" || args["ship"] != schiff || args["target"] != 99.0 {
			t.Errorf("%s: %v %s", frage, args, halt)
		}
	}
}

func TestRufnamen(t *testing.T) {
	c := flottenController(t)
	for text, n := range map[string]int{"Was macht die Magpie?": 1, "Die Autohändler sollen halten": 2, "Der Autohändler soll halten": 0, "Autohändler eins, stopp": 1, "Die Magpies sollen folgen": 1} {
		if z := c.buch.genannte(text); len(z) != n {
			t.Errorf("%s: %v", text, z)
		}
	}
}

func TestLagebildUndSchlankesEreignis(t *testing.T) {
	c := flottenController(t)
	lage := c.lagebild(`{"state":{"missions":[{"title":"Fracht","objective":"Andocken"}],"places":[{"ships":[{"id":31,"name":"Raider","stance":"hostile","distance":9},{"id":32,"name":"Camel","stance":"neutral"}],"stations":[{"id":201,"name":"Varna","distance":4}]}]}}`, "Sind Feinde da?")
	if !strings.Contains(lage, "id 31") || !strings.Contains(lage, "id 201") || strings.Contains(lage, "Camel") {
		t.Error(lage)
	}
	kurz := c.schlankesFunkereignis(`{"events":[{"event":"chat","text":"Hi"}],"led_ships":[{"id":1}],"player_ship":{"id":99},"then":"x"}`)
	if !strings.Contains(kurz, "Hi") || strings.Contains(kurz, "led_ships") || strings.Contains(kurz, "then") {
		t.Error(kurz)
	}
}

func TestSayAlsTextWirdUngefragtGesprochen(t *testing.T) {
	m := &drehbuchModell{antworten: []*provider.Response{{Text: `say "Hier ist es ja stockfinster! 😎"`}}}
	_, rufe := spiele(t, config.Config{Anbieter: "ollama"}, m, nil, `{"ok":true,"events":[{"event":"mission_completed","name":"x"}]}`)
	alle := strings.Join(rufe, " ")
	if !strings.Contains(alle, `say{"text":"Hier ist es ja stockfinster!"}`) {
		t.Fatal(alle)
	}
}

func TestErzaehlerLaesstNurDieAngesprocheneFigurReden(t *testing.T) {
	c := &Controller{}
	c.cfg.BegleiterName, c.cfg.Anbieter = "Storyteller", "ollama"
	c.erz.lerne(`{"people":[{"key":"st1_dock","name":"Ole Brand"},{"key":"st2_dock","name":"Ida Kern"}]}`)
	raw := `{"events":[{"event":"hailed","text":"Wer ist denn da am Funk?","who":{"person":"st1_dock","name":"Ole Brand","last_words_newest_last":["[3 min] me: Willkommen an Bord, Captain."]}}]}`
	c.erz.lerne(raw)
	auftrag := c.erzaehlauftrag(context.Background(), nil, raw, time.Now())
	if !strings.Contains(auftrag, "Ole Brand: Willkommen an Bord") {
		t.Fatalf("letzte Worte fehlen: %s", auftrag)
	}
	funk := func(text string) (map[string]any, string) {
		a := map[string]any{"do": "call", "person": "st2_dock", "to": "player", "text": text}
		return a, c.richteAktionen(map[string]any{"actions": []any{a}})
	}
	if a, p := funk("Ole hier, was gibt es?"); p != "" || a["person"] != "st1_dock" || a["to"] != nil {
		t.Fatalf("falsche Figur: %v %q", a, p)
	}
	for _, alt := range []string{"Wer ist denn da am Funk?", "Willkommen an Bord, Captain!"} {
		if _, p := funk(alt); p == "" {
			t.Errorf("Wiederholung %q durchgelassen", alt)
		}
	}
}

func TestErzaehlerLaesstTotenIhreRuhe(t *testing.T) {
	c := &Controller{}
	c.cfg.BegleiterName, c.cfg.Anbieter = "Storyteller", "ollama"
	raw := `{"events":[{"event":"attacked","ship":7,"who":{"person":"p7","name":"Kai Roth"}},{"event":"ship_destroyed","ship":7,"who":{"person":"p7","name":"Kai Roth"}}]}`
	if a := c.erzaehlauftrag(context.Background(), nil, raw, time.Now()); a != "" {
		t.Fatalf("zerstörtes Schiff soll funken: %s", a)
	}
}

func TestZuMirEndetBeimSpieler(t *testing.T) {
	c := flottenController(t)
	c.frage = "Kannst du Magpie 1 mal zu mir schicken?"
	if !c.istBefehl() {
		t.Error("eine höfliche Bitte ist ein Befehl")
	}
	args := map[string]any{"order": "fly_to", "sector": 49.0, "ship": 1.0}
	c.folgeDemSpieler(spielOrder, args)
	if args["order"] != "follow" || args["target"] != 99.0 || args["sector"] != nil {
		t.Errorf("im Flug: %v", args)
	}
	c.buch.lerne(`{"player":{"ship":99,"ship_name":"Wayfarer","docked_at":"221 Handelsstation"}}`)
	c.buch.lerne(`{"player_ship":{"id":99,"name":"Wayfarer","doing":"Angedockt an Handelsstation"}}`)
	args = map[string]any{"order": "fly_to", "sector": 49.0, "ship": 1.0}
	c.folgeDemSpieler(spielOrder, args)
	if args["order"] != "dock" || args["station"] != 221.0 {
		t.Errorf("angedockt: %v (Spieler %v)", args, c.buch.spieler)
	}
}

func TestAlleSchiffeGenauEinmal(t *testing.T) {
	var befehle []string
	ereignisse := []string{
		`{"events":[{"event":"chat","from":"the player","may_command":true,"text":"Sag mir, wie lang du brauchst, oder hol mal alle meine Schiffe hierher."}],"led_ships":[{"id":1,"name":"DU Magpie 1"},{"id":2,"name":"Autohändler 1"},{"id":3,"name":"Autohändler 2"}],"player_ship":{"id":99,"name":"Wayfarer"}}`,
	}
	ctx, stopp := context.WithCancel(context.Background())
	defer stopp()
	host := &customCallHost{callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
		text := `{"ok":true}`
		switch name {
		case "wait":
			if len(ereignisse) == 0 {
				stopp()
				return nil, ctx.Err()
			}
			text, ereignisse = ereignisse[0], ereignisse[1:]
		case "order":
			befehle = append(befehle, fmt.Sprint(args["order"], args["ship"], args["target"]))
		}
		return &mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: text}}}, nil
	}}
	aufruf := provider.ToolCall{ID: "1", Name: "order", Arguments: `{"order":"fly_to","sector":49,"ship":2}`}
	m := &drehbuchModell{antworten: []*provider.Response{{Text: "Alle kommen.", ToolCalls: []provider.ToolCall{aufruf, aufruf}}, {ToolCalls: []provider.ToolCall{aufruf}}}}
	c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: "Nova"}, host, m)
	if err != nil {
		t.Fatal(err)
	}
	c.SetzeKonfigurationspfad(t.TempDir() + "/config.json")
	if err := c.schleifeFuerTest(ctx, []mcp.Tool{{Name: "wait"}, {Name: "take_pilot"}, {Name: "say"}, spielOrder}); err != nil {
		t.Fatal(err)
	}
	sort.Strings(befehle)
	if fmt.Sprint(befehle) != "[follow1 99 follow2 99 follow3 99]" {
		t.Errorf("Befehle: %q", befehle)
	}
}

// Der Spieler lenkt fremde Schiffe im Gespraech. Den Befehl gibt Wingvox, das
// Modell liefert nur die Worte dazu.
func TestFremdeSchiffeFolgenEinerZusage(t *testing.T) {
	ev := func(worte string, meinung int) string {
		return fmt.Sprintf(`{"ok":true,"events":[{"event":"answered","answer":"%s","person":"st2_dock","ship":77,"they_were_asked":"Was willst du?","who":{"person":"st2_dock","name":"Bo B. Rask","regard_for_player":%d}}],"moment":{"in_flight":true,"sector":49}}`, worte, meinung)
	}
	for _, f := range []struct {
		worte   string
		meinung int
		soll    string
	}{
		{"Dann folge mir!", 0, `"order":"follow","ship":77,"target":"player"`},
		{"Hau ab!", -40, `"order":"leave","ship":77`},
		{"Folge mir!", -40, ""},
		{"Wie geht es dir?", 0, ""},
		{"Bist du eigentlich eine KI?", 0, `"out_of_story":true`},
	} {
		m := &drehbuchModell{antworten: []*provider.Response{{Text: "Alles klar, Alex."}}}
		rufe := erzaehle(t, m, gut, ev(f.worte, f.meinung))
		if len(rufe) != 1 || f.soll != "" && !strings.Contains(rufe[0], f.soll) || f.soll == "" && strings.Contains(rufe[0], `"do":"order"`) {
			t.Errorf("%s: %v", f.worte, rufe)
		}
	}
}
