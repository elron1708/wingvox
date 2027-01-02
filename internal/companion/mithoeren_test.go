package companion

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// funkspiel beantwortet Werkzeuge auch, waehrend wait offen ist.
type funkspiel struct {
	schlange chan string
	mu       sync.Mutex
	gesagt   []string
	besetzt  int // so viele say lehnt es wegen eines Funkgespraechs ab
}

func (f *funkspiel) ListTools(context.Context) ([]mcp.Tool, error) {
	return []mcp.Tool{{Name: "take_pilot"}, {Name: "wait"}, {Name: "say"}, {Name: "order"}}, nil
}

func (f *funkspiel) CallTool(ctx context.Context, name string, args map[string]any) (*mcp.ToolResult, error) {
	text := `{"ok":true}`
	switch name {
	case "wait":
		select {
		case text = <-f.schlange:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	case "say":
		f.mu.Lock()
		if f.besetzt > 0 {
			f.besetzt--
			text = `{"ok":false,"error":"The player is talking with Ada on the radio: it was not said."}`
		} else {
			f.gesagt = append(f.gesagt, args["text"].(string))
		}
		f.mu.Unlock()
	}
	return &mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: text}}}, nil
}

func (f *funkspiel) spruch() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.gesagt, "|")
}

// gruebler denkt ueber alles ewig nach, was der Spieler nicht gesagt hat.
type gruebler struct {
	eineAntwort
	gruebelt chan struct{}
}

func (g *gruebler) Chat(ctx context.Context, r provider.Request) (*provider.Response, error) {
	if !strings.Contains(r.Messages[len(r.Messages)-1].Content, "the player") {
		g.gruebelt <- struct{}{}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return &provider.Response{ToolCalls: []provider.ToolCall{{ID: "s", Name: "say", Arguments: `{"text":"Bin da."}`}}}, nil
}

type eineAntwort struct{}

func (eineAntwort) Models() []provider.ModelInfo { return nil }
func (eineAntwort) ActiveModel() string          { return "x" }

func freierBegleiter(t *testing.T, f *funkspiel, m provider.ChatModel) {
	t.Helper()
	cfg := config.Default()
	cfg.Anbieter, cfg.Modell, cfg.BegleiterName, cfg.LokalFrei, cfg.StorytellerAktiv = "custom", "x", "Kim", true, false
	c, err := New(cfg, f, m)
	if err != nil {
		t.Fatal(err)
	}
	c.SetzeKonfigurationspfad(t.TempDir() + "/config.json")
	if err := c.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Stop)
}

func wartenBis(t *testing.T, was string, ok func() bool) {
	t.Helper()
	for ende := time.Now().Add(5 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(ende) {
			t.Fatal(was)
		}
	}
}

const funkspruchAnIhn = `{"events":[{"event":"chat","from":"the player","to":"you","text":"Schütz mich","may_command":true}]}`

func TestFunkspruchUnterbrichtGruebeln(t *testing.T) {
	f := &funkspiel{schlange: make(chan string, 4)}
	g := &gruebler{gruebelt: make(chan struct{}, 9)}
	freierBegleiter(t, f, g)
	f.schlange <- `{"events":[{"event":"order_done","ship":7}]}`
	<-g.gruebelt
	f.schlange <- funkspruchAnIhn
	wartenBis(t, "der Funkspruch blieb liegen", func() bool { return f.spruch() == "Bin da." })
}

func TestAntwortNachDemFunkgespraech(t *testing.T) {
	alt := gespraechTakt
	gespraechTakt = 10 * time.Millisecond
	t.Cleanup(func() { gespraechTakt = alt })
	f := &funkspiel{schlange: make(chan string, 4), besetzt: 3}
	freierBegleiter(t, f, &gruebler{gruebelt: make(chan struct{}, 9)})
	f.schlange <- funkspruchAnIhn
	wartenBis(t, "die Antwort ging verloren", func() bool { return f.spruch() == "Bin da." })
}

func TestVerbundeneEreignisse(t *testing.T) {
	alt := `{"events":[{"event":"situation"},{"event":"docked","ship":12345678901}],"led_ships":[1],"overheard":[{"text":"a"}]}`
	neu := `{"events":[{"event":"situation","changed":["x"]}],"led_ships":[2],"overheard":[{"text":"b"}]}`
	s, ok := verbindeEreignisse(alt, neu)
	if !ok || strings.Count(s, "situation") != 1 || !strings.Contains(s, "12345678901") || !strings.Contains(s, `"led_ships":[2]`) || !strings.Contains(s, `"a"`) || !strings.Contains(s, `"b"`) {
		t.Errorf("%v %s", ok, s)
	}
	if _, ok := verbindeEreignisse(funkspruchAnIhn, funkspruchAnIhn); ok {
		t.Error("zwei Funksprüche zusammengelegt")
	}
}

func TestRoutineUndMitgehoertes(t *testing.T) {
	c := &Controller{}
	c.cfg.LokalFrei, c.cfg.BegleiterName = true, "Kim"
	c.SetzeKollegen([]string{"Ada"})
	flotte := `"led_ships":[{"id":1,"automation":{"range":3}},{"id":2}]`
	for raw, soll := range map[string]bool{
		`{"events":[{"event":"docked","ship":1},{"event":"sector","ship":1}],` + flotte + `}`:     true,
		`{"events":[{"event":"docked","ship":2}],` + flotte + `}`:                                 false,
		`{"events":[{"event":"docked","ship":1},{"event":"under_fire","ship":1}],` + flotte + `}`: false,
		`{"events":[]}`: false,
	} {
		if c.nurRoutine(raw) != soll {
			t.Errorf("Routine %v: %s", !soll, raw)
		}
	}
	if s := c.sprachMit(`{"overheard":[{"from":"the player","to":"Ada","may_command":false,"text":"repariere dich"}]}`); s != "Ada" {
		t.Errorf("mitgehört: %q", s)
	}
	if s := c.sprachMit(`{"overheard":[{"from":"the player","to":"Ada","may_command":false,"text":"mir nach alle"}]}`); s != "Ada" {
		t.Error("gilt nur Adas Schiffen")
	}
	if s := c.sprachMit(`{"overheard":[{"from":"Ada","may_command":false,"text":"x"}]}`); s != "" {
		t.Errorf("Ada sprach selbst: %q", s)
	}
}

type vertroester struct {
	eineAntwort
	runde int
}

func (v *vertroester) Chat(context.Context, provider.Request) (*provider.Response, error) {
	if v.runde++; v.runde == 1 {
		return &provider.Response{ToolCalls: []provider.ToolCall{
			{ID: "s", Name: "say", Arguments: `{"text":"Ich sehe nach."}`}, {ID: "n", Name: "state", Arguments: `{}`}}}, nil
	}
	return &provider.Response{Text: "Raketen gibt es in der Fabrik."}, nil
}

// Auf die Frage nach Raketen schrieb Qwen4 die Antwort sechsmal nur als Text.
func TestAntwortNurAlsTextNachDemNachsehen(t *testing.T) {
	f := &funkspiel{schlange: make(chan string, 4)}
	v := &vertroester{}
	freierBegleiter(t, f, v)
	f.schlange <- funkspruchAnIhn
	wartenBis(t, "die Antwort blieb ungesagt", func() bool { return f.spruch() == "Ich sehe nach.|Raketen gibt es in der Fabrik." })
	if v.runde != 2 {
		t.Errorf("%d Anfragen statt 2", v.runde)
	}
}
