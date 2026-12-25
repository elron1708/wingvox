package companion

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

func neuerFunk(stufe string) *Controller {
	c := &Controller{cfg: config.Config{BegleiterName: "Nova", Anbieter: "ollama"}, nurAufAnfrage: stufe == redenAnfrage, spielerWill: stufe == redenOft}
	c.SetzeKollegen([]string{"Nova", "Sam"})
	return c
}

func TestSaubererFunkspruch(t *testing.T) {
	faelle := []struct{ roh, soll string }{
		{"Kann ich dir helfen?", ""},
		{"Wie kann ich dir helfen?", ""},
		{"Kann ich sonst noch etwas für dich tun?", ""},
		{"Hallo! Wie kann ich dir heute helfen?", "Hallo!"},
		{"Schild ist wieder oben. Brauchst du noch etwas?", "Schild ist wieder oben."},
		{"Sag einfach Bescheid, wenn du was brauchst. Der Frachter ist angekommen.", "Der Frachter ist angekommen."},
		{"Frachter ist da. Lass mich wissen, ob ich helfen kann! Melde dich jederzeit.", "Frachter ist da."},
		{"Nova: Zwei Piraten im Anflug.", "Zwei Piraten im Anflug."},
		{"<think>Der Spieler will was</think>Kurs liegt an.", "Kurs liegt an."},
		{"*lächelt* Kurs liegt an. Kurs liegt an.", "Kurs liegt an."},
		{"Dock is clear. Is there anything else I can help you with?", "Dock is clear."},
		{"How can I assist you today?", ""},
		// Echte Rueckfragen und Meldungen muessen erhalten bleiben.
		{"Soll ich den Piraten angreifen?", "Soll ich den Piraten angreifen?"},
		{"Brauchst du mehr Treibstoff für den Sprung?", "Brauchst du mehr Treibstoff für den Sprung?"},
		{"Ich kann dir helfen, den Frachter zu eskortieren.", "Ich kann dir helfen, den Frachter zu eskortieren."},
		{"Wir haben 3.5 Tonnen Eis geladen.", "Wir haben 3.5 Tonnen Eis geladen."},
		{"Willst du was verkaufen, bevor wir abdocken?", "Willst du was verkaufen, bevor wir abdocken?"},
	}
	for _, f := range faelle {
		if ist := saubererFunkspruch(f.roh, "Nova", 600); ist != f.soll {
			t.Errorf("%q\n  ist  %q\n  soll %q", f.roh, ist, f.soll)
		}
	}
}

const (
	evLage   = `{"ok":true,"events":[{"event":"situation","time":%d,"led_ships":[{"id":1,"name":"Magpie","hull":100,"doing":"Eis"}]}],"then":"say your line first"}`
	evChat   = `{"ok":true,"events":[{"event":"chat","from":"the player","text":"Wie ist die Lage?"}]}`
	evSam    = `{"ok":true,"events":[{"event":"chat","from":"Sam","text":"Alles ruhig, Nova?"}]}`
	evGefahr = `{"ok":true,"events":[{"event":"under_attack","by":"Pirat %d"}]}`
)

func TestKlassifizieren(t *testing.T) {
	c := neuerFunk(redenSelten)
	faelle := []struct {
		raw  string
		soll ereignisKlasse
	}{
		{`{"ok":true,"events":[]}`, klasseLeer},
		{`{"ok":true,"then":"wait again"}`, klasseLeer},
		{fmt.Sprintf(evLage, 1), klasseLage},
		{evChat, klasseSpieler},
		{evSam, klasseKollege},
		{fmt.Sprintf(evGefahr, 1), klasseGefahr},
		{`{"events":[{"event":"situation","enemies":["Pirat"]}]}`, klasseGefahr},
		{`{"events":[{"event":"mission_done"}]}`, klasseWichtig},
		{`{"events":[{"event":"trust","how_to_talk":"kurz"}]}`, klasseRolle},
		{`{"events":[{"event":"situation"},{"event":"chat","from":"the player","text":"Hi"}]}`, klasseSpieler},
		{"Ein Fremder grüßt dich.", klasseUnbekannt},
	}
	for _, f := range faelle {
		if ist := c.klassifiziere(f.raw); ist != f.soll {
			t.Errorf("%s: Klasse %d, soll %d", f.raw, ist, f.soll)
		}
	}
}

// Eine nachgestellte Stunde: Lagebericht alle 30 s, dazu Funk von Sam,
// Angriffe und sechs Fragen des Spielers.
func TestAnfragenProStunde(t *testing.T) {
	zaehle := func(stufe string) (gesamt, spieler, ereignisse int) {
		c := neuerFunk(stufe)
		start := time.Now()
		for s := 0; s < 3600; s += 10 {
			var raw string
			switch {
			case s%600 == 310:
				raw = evChat
			case s%900 == 440:
				raw = fmt.Sprintf(evGefahr, s)
			case s%120 == 50:
				raw = evSam
			case s%30 == 0:
				raw = fmt.Sprintf(evLage, s)
			default:
				continue
			}
			ereignisse++
			k := c.klassifiziere(raw)
			jetzt := start.Add(time.Duration(s) * time.Second)
			if c.darfAnfragen(k, raw, jetzt) {
				c.letzteAnfrage = jetzt
				gesamt++
				if k == klasseSpieler {
					spieler++
				}
			}
		}
		return
	}
	for _, f := range []struct {
		stufe string
		max   int
	}{{redenAnfrage, 6}, {redenSelten, 20}, {redenOft, 70}} {
		n, spieler, ereignisse := zaehle(f.stufe)
		t.Logf("%s: %d Anfragen pro Stunde bei %d Ereignissen", f.stufe, n, ereignisse)
		if spieler != 6 {
			t.Errorf("%s: Spieler wurde nur %d von 6 Mal beantwortet", f.stufe, spieler)
		}
		if n > f.max {
			t.Errorf("%s: %d Anfragen, hoechstens %d erwartet", f.stufe, n, f.max)
		}
	}
}

type plapperModell struct {
	antworten []string
	anfragen  []provider.Request
}

func (m *plapperModell) Chat(_ context.Context, r provider.Request) (*provider.Response, error) {
	text := m.antworten[len(m.anfragen)%len(m.antworten)]
	r.Messages = append([]provider.Message(nil), r.Messages...)
	m.anfragen = append(m.anfragen, r)
	return &provider.Response{ToolCalls: []provider.ToolCall{{ID: "1", Name: "say", Arguments: sayArgumente("text", text)}}}, nil
}
func (m *plapperModell) ActiveModel() string          { return "plapper" }
func (m *plapperModell) Models() []provider.ModelInfo { return nil }

// Ein Modell, das staendig Hilfe anbietet, darf im Spiel nicht nerven, und
// sein Verlauf darf die Floskeln nicht enthalten.
func TestPlapperndesModellImBetrieb(t *testing.T) {
	var gesagt []string
	ereignisse := []string{
		fmt.Sprintf(evLage, 1), fmt.Sprintf(evLage, 2), evSam, evChat, fmt.Sprintf(evLage, 3), fmt.Sprintf(evLage, 4),
		`{"ok":true,"events":[{"event":"chat","from":"the player","text":"Hallo Nova"}]}`,
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	i := 0
	h := &customCallHost{callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
		switch name {
		case "wait":
			if i >= len(ereignisse) {
				cancel()
				return nil, context.Canceled
			}
			i++
			return textErgebnis(ereignisse[i-1]), nil
		case "say":
			gesagt = append(gesagt, fmt.Sprint(args["text"]))
		}
		return textErgebnis(`{"ok":true}`), nil
	}}
	m := &plapperModell{antworten: []string{
		"Kann ich dir helfen?",
		"Alles ruhig, Hülle bei 100 Prozent. Kann ich dir helfen?",
		"Wie kann ich dir helfen?",
	}}
	c, err := New(config.Config{BegleiterName: "Nova", Anbieter: "ollama", Modell: "x"}, h, m)
	if err != nil {
		t.Fatal(err)
	}
	c.SetzeKonfigurationspfad(t.TempDir() + "/config.json")
	c.SetzeKollegen([]string{"Nova", "Sam"})
	_ = c.schleifeFuerTest(ctx, []mcp.Tool{{Name: "wait"}, {Name: "take_pilot"}, {Name: "say"}, {Name: "market"}})
	if got := strings.Join(gesagt, "|"); got != "Ich höre.|Alles ruhig, Hülle bei 100 Prozent." {
		t.Fatalf("gesprochen: %q", got)
	}
	if len(m.anfragen) != 2 {
		t.Fatalf("%d Modellanfragen fuer 7 Ereignisse, erwartet 2", len(m.anfragen))
	}
	for _, msg := range m.anfragen[1].Messages {
		for _, tc := range msg.ToolCalls {
			if strings.Contains(tc.Arguments, "helfen") {
				t.Fatalf("Floskel steht noch im Verlauf: %s", tc.Arguments)
			}
		}
	}
	hatMarkt := false
	for _, tool := range m.anfragen[0].Tools {
		hatMarkt = hatMarkt || tool.Name == "market"
	}
	if !hatMarkt {
		t.Fatalf("ein lokales Modell soll dieselben Werkzeuge bekommen wie ein Cloud-Modell")
	}
	if s := c.Snapshot(); s.Geschwiegen != 2 { // zwei weitere sind reine Zeitstempel-Doppel
		t.Fatalf("Geschwiegen=%d, erwartet 2", s.Geschwiegen)
	}
}

func TestUngefragtNichtZweimalDasselbe(t *testing.T) {
	c := neuerFunk(redenOft)
	c.klasse = klasseLage
	t0 := time.Now()
	text, grund := c.pruefeFunkspruch("Der Frachter Magpie sammelt weiter Eis im Gürtel.", t0)
	if grund != "" {
		t.Fatal(grund)
	}
	c.merkeSpruch(text, t0)
	c.sprueche = 0
	if _, grund = c.pruefeFunkspruch("Der Frachter Magpie sammelt immer weiter Eis im Gürtel!", t0.Add(3*time.Minute)); grund == "" {
		t.Fatal("Wiederholung wurde gesprochen")
	}
	if _, grund = c.pruefeFunkspruch("Laderaum ist voll, ich fliege zur Station.", t0.Add(3*time.Minute)); grund != "" {
		t.Fatalf("neue Meldung blockiert: %s", grund)
	}
}

func TestNeueRolleBleibtErhalten(t *testing.T) {
	c := neuerFunk(redenSelten)
	c.merkeRolle(`{"events":[{"event":"trust","personality":"mürrischer Mechaniker"}]}`)
	if !strings.Contains(c.rollenNachtrag, "mürrischer Mechaniker") {
		t.Fatalf("Rolle nicht uebernommen: %q", c.rollenNachtrag)
	}
}

func (c *Controller) schleifeFuerTest(ctx context.Context, tools []mcp.Tool) error {
	c.host = werkzeugHost{c.host, tools}
	return c.schleife(ctx)
}

type werkzeugHost struct {
	Host
	tools []mcp.Tool
}

func (h werkzeugHost) ListTools(context.Context) ([]mcp.Tool, error) { return h.tools, nil }
