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

type drehbuchModell struct {
	antworten []*provider.Response
	fehler    []error
	anfragen  []provider.Request
	deutungen []string // Antworten des Verstehens-Schritts; ohne sie gilt der alte Weg
}

func (m *drehbuchModell) Chat(_ context.Context, r provider.Request) (*provider.Response, error) {
	if strings.Contains(string(r.Format), `"thema"`) {
		if len(m.deutungen) == 0 {
			return &provider.Response{}, nil
		}
		d := m.deutungen[0]
		m.deutungen = m.deutungen[1:]
		return &provider.Response{Text: d}, nil
	}
	if strings.HasPrefix(r.System, "Beschreibe in drei") {
		return &provider.Response{Text: "trocken, knapp"}, nil
	}
	i := len(m.anfragen)
	r.Messages = append([]provider.Message(nil), r.Messages...)
	m.anfragen = append(m.anfragen, r)
	if i < len(m.fehler) && m.fehler[i] != nil {
		return nil, m.fehler[i]
	}
	if i < len(m.antworten) && m.antworten[i] != nil {
		return m.antworten[i], nil
	}
	return &provider.Response{Text: "STILL"}, nil
}
func (m *drehbuchModell) ActiveModel() string          { return "drehbuch" }
func (m *drehbuchModell) Models() []provider.ModelInfo { return nil }

func ruf(name, args string) provider.ToolCall {
	return provider.ToolCall{ID: name, Name: name, Arguments: args}
}

func antwort(rufe ...provider.ToolCall) *provider.Response {
	return &provider.Response{ToolCalls: rufe}
}

var orderTool = mcp.Tool{Name: "order", InputSchema: json.RawMessage(`{"type":"object","properties":{
	"ship":{"type":"integer"},"action":{"type":"string","enum":["follow_player","attack","dock","stop"]}},"required":["ship","action"]}`)}

// spiele laesst eine Schleife ueber die Ereignisse laufen und liefert alle
// Werkzeugaufrufe, die das Spiel erreicht haben.
func spiele(t *testing.T, cfg config.Config, m provider.ChatModel, h *Haushalt, ereignisse ...string) (*Controller, []string) {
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
			return textErgebnis(`{"ok":true,"personality":"trocken"}`), nil
		case "state":
			rufe = append(rufe, "state")
			return textErgebnis(`{"ok":true,"credits":1200}`), nil
		}
		b, _ := json.Marshal(args)
		rufe = append(rufe, name+string(b))
		return textErgebnis(`{"ok":true}`), nil
	}}
	cfg.BegleiterName, cfg.Modell = "Nova", "x"
	c, err := New(cfg, host, m)
	if err != nil {
		t.Fatal(err)
	}
	c.SetzeKonfigurationspfad(t.TempDir() + "/config.json")
	c.SetzeHaushalt(h)
	if err := c.schleifeFuerTest(ctx, []mcp.Tool{{Name: "wait"}, {Name: "take_pilot"}, {Name: "say"}, {Name: "state"}, orderTool}); err != nil {
		t.Fatalf("Schleife brach ab: %v", err)
	}
	return c, rufe
}

const (
	evFlotte = `{"ok":true,"events":[{"event":"situation","led_ships":[{"id":7,"name":"Magpie","sector_name":"Quelinos","hull":100}]}]}`
	evBefehl = `{"ok":true,"events":[{"event":"chat","from":"the player","text":"Magpie, folge mir"}]}`
)

// Das kleine Modell verspricht erst nur, nennt dann den Schiffsnamen statt der
// Nummer und schreibt den Befehl anders. Am Ende muss trotzdem genau das
// passieren, was ein Cloud-Modell tut: Befehl, dann Bestaetigung.
func TestLokalHaeltWort(t *testing.T) {
	m := &drehbuchModell{antworten: []*provider.Response{
		antwort(ruf("say", `{"text":"Verstanden, ich folge dir."}`)),
		antwort(ruf("order", `{"Ship":"magpie","action":"fly_away"}`)),
		antwort(ruf("order", `{"Ship":"magpie","action":"Follow Player"}`), ruf("say", `{"text":"Ich folge dir. Kann ich sonst noch helfen?"}`)),
	}}
	c, rufe := spiele(t, config.Config{Anbieter: "ollama"}, m, nil, evFlotte, evBefehl)
	soll := `state|order{"action":"follow_player","ship":7}|say{"text":"Ich folge dir."}`
	if got := strings.Join(rufe, "|"); got != soll {
		t.Fatalf("Aufrufe im Spiel:\n ist  %s\n soll %s", got, soll)
	}
	if len(m.anfragen) != 3 {
		t.Fatalf("%d Anfragen, erwartet 3", len(m.anfragen))
	}
	letzte := m.anfragen[0].Messages
	text := letzte[len(letzte)-1].Content
	for _, s := range []string{"Magpie", "Quelinos", "credits"} {
		if !strings.Contains(text, s) {
			t.Errorf("dem Modell fehlt %q in der Lage: %s", s, text)
		}
	}
	if !strings.Contains(letzte[0].Content, "Nova") || !strings.Contains(letzte[0].Content, "trocken") {
		t.Errorf("Rolle fehlt am Anfang: %s", letzte[0].Content)
	}
	if strings.Contains(m.anfragen[0].System, "Nova") {
		t.Error("der System-Text muss fuer die ganze Crew gleich sein")
	}
	if len(c.buch.befehle) != 1 {
		t.Errorf("Befehl nicht gemerkt: %v", c.buch.befehle)
	}
}

func TestAussetzerBeendetDenAbendNicht(t *testing.T) {
	m := &drehbuchModell{
		fehler:    []error{&provider.APIError{Art: "server", Status: 503}},
		antworten: []*provider.Response{nil, antwort(ruf("say", `{"text":"Bin wieder da."}`))},
	}
	_, rufe := spiele(t, config.Config{Anbieter: "nvidia"}, m, nil, evChat,
		`{"ok":true,"events":[{"event":"chat","from":"the player","text":"Hörst du mich jetzt?"}]}`)
	if len(rufe) != 2 || !strings.Contains(rufe[0], "gleich wieder") || !strings.Contains(rufe[1], "wieder da") {
		t.Fatalf("Aufrufe: %v", rufe)
	}
}

// 50 Gratis-Anfragen am Tag, vier Begleiter, vier Stunden: Das Kontingent darf
// nie durch ungefragte Meldungen leer werden.
func TestHaushaltReichtVierStunden(t *testing.T) {
	start := time.Now()
	h := NeuerHaushalt(50, start)
	ungefragt, letzte := 0, 0
	for s := 0; s < SpielStunden*3600; s += 20 {
		jetzt := start.Add(time.Duration(s) * time.Second)
		if h.darfUngefragt(s%600 == 0, jetzt) {
			h.zaehle(true)
			ungefragt++
			letzte = s
		}
		if s == 1800 && ungefragt > 12 {
			t.Errorf("nach einer halben Stunde schon %d ungefragte Anfragen", ungefragt)
		}
	}
	t.Logf("%d ungefragte Anfragen in %d Stunden, die letzte nach %d Minuten; %d bleiben fuer den Spieler", ungefragt, SpielStunden, letzte/60, 50-ungefragt)
	if ungefragt > 20 || letzte < 9000 {
		t.Fatalf("schlecht verteilt: %d Anfragen, letzte bei %d s", ungefragt, letzte)
	}
	if !NeuerHaushalt(0, start).darfUngefragt(false, start) {
		t.Fatal("ohne Tageslimit wird nichts eingeteilt")
	}
}

func TestIstTageslimit(t *testing.T) {
	if !IstTageslimit(fmt.Errorf("OpenRouter: Tageslimit von 50 Anfragen erreicht.")) || IstTageslimit(&provider.APIError{Art: "rate_limit", Nachricht: "too many requests"}) {
		t.Fatal("Tageslimit falsch erkannt")
	}
}
