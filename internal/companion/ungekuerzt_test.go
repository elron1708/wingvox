package companion

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

type vollesSpiel struct {
	mu         sync.Mutex
	ereignisse []string
	rufe       []string
	fertig     chan struct{}
}

func (s *vollesSpiel) ListTools(context.Context) ([]mcp.Tool, error) {
	return []mcp.Tool{{Name: "take_pilot"}, {Name: "wait"}, {Name: "say"}, {Name: "order"}, {Name: "state"}, {Name: "show"}, {Name: "look"}, {Name: "handbook"}, {Name: "pilots"}}, nil
}

func (s *vollesSpiel) CallTool(ctx context.Context, name string, args map[string]any) (*mcp.ToolResult, error) {
	s.mu.Lock()
	text := `{"ok":true}`
	switch name {
	case "take_pilot":
		text = `{"ok":true,"how_to_talk":"kurz","orders":[{"order":"dock","does":"Dock"}],"crew":[{"a":1,"b":1},{"a":2,"b":1},{"a":3,"b":1}]}`
	case "state":
		text = `{ "ok": true, "leer": "", "log": "` + strings.Repeat("x", 900) + `" }`
	case "wait":
		if len(s.ereignisse) == 0 {
			s.mu.Unlock()
			close(s.fertig)
			<-ctx.Done()
			return nil, ctx.Err()
		}
		text, s.ereignisse = s.ereignisse[0], s.ereignisse[1:]
	case "say", "order":
		b, _ := json.Marshal(args)
		if args["ship"] == "voll" {
			text = `{"ok":false,"error":"Not enough free cargo space."}`
		}
		s.rufe = append(s.rufe, name+string(b))
	}
	s.mu.Unlock()
	return &mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: text}}}, nil
}

func tcRuf(id, name, args string) provider.ToolCall {
	return provider.ToolCall{ID: id, Name: name, Arguments: args}
}

// spieleVoll laesst die ganze Schleife ohne „Token sparen“ laufen.
func spieleVoll(t *testing.T, ereignisse []string, antworten ...*provider.Response) (*vollesSpiel, []provider.Request) {
	t.Helper()
	return spieleCloud(t, false, ereignisse, antworten...)
}

func spieleCloud(t *testing.T, sparen bool, ereignisse []string, antworten ...*provider.Response) (*vollesSpiel, []provider.Request) {
	t.Helper()
	t.Setenv("GALAXY_SPAR_CONFIG", t.TempDir()+"/config.json")
	s := &vollesSpiel{ereignisse: ereignisse, fertig: make(chan struct{})}
	m := &merkModell{antworten: antworten}
	c, err := New(config.Config{Anbieter: "deepseek", Schluessel: "k", Modell: "x", BegleiterName: "Nova", SparModus: sparen}, s, m)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-s.fertig:
	case <-time.After(5 * time.Second):
		t.Error("Schleife kam nicht ans Ende")
	}
	c.Stop()
	return s, m.anfragen
}

type merkModell struct {
	antworten []*provider.Response
	anfragen  []provider.Request
}

func (m *merkModell) ActiveModel() string          { return "x" }
func (m *merkModell) Models() []provider.ModelInfo { return nil }
func (m *merkModell) Chat(_ context.Context, r provider.Request) (*provider.Response, error) {
	r.Messages = append([]provider.Message(nil), r.Messages...)
	m.anfragen = append(m.anfragen, r)
	if len(m.antworten) == 0 {
		return &provider.Response{}, nil
	}
	a := m.antworten[0]
	m.antworten = m.antworten[1:]
	return a, nil
}

const vollChat = `{"ok":true,"events":[{"event":"chat","from":"the player","text":"Schick die Magpie heim"}],"log":[],"then":"say your line first, then act"}`

// „Say your line first, then act“: Nach dem ersten Satz geht die Runde weiter.
func TestOhneSparenDarfNachDemSatzGehandeltWerden(t *testing.T) {
	spur := &provider.Denkspur{Von: "x", Feld: "reasoning_content", Roh: json.RawMessage(`"hm"`)}
	s, anfragen := spieleVoll(t, []string{vollChat, `{"events":[{"event":"sector"}]}`},
		&provider.Response{ToolCalls: []provider.ToolCall{tcRuf("1", "say", `{"text":"Mach ich."}`)}, Spur: spur},
		&provider.Response{ToolCalls: []provider.ToolCall{tcRuf("2", "state", `{}`)}},
		&provider.Response{ToolCalls: []provider.ToolCall{tcRuf("3", "order", `{"order":"dock"}`), tcRuf("4", "wait", `{}`)}},
		&provider.Response{})
	if len(s.rufe) != 2 || !strings.HasPrefix(s.rufe[1], "order") {
		t.Fatalf("Satz und Befehl erwartet: %q", s.rufe)
	}
	if len(anfragen) != 4 {
		t.Fatalf("wait beendet die Runde ohne weitere Anfrage: %d Anfragen", len(anfragen))
	}
	letzte := anfragen[3]
	if !letzte.Denken || letzte.Temperature != 0 {
		t.Errorf("das Modell darf nicht gebremst werden: %+v", letzte.Denken)
	}
	var alles strings.Builder
	for _, m := range letzte.Messages {
		alles.WriteString(m.Content + "\n")
	}
	nennt(t, alles.String(), vollChat, `{ "ok": true, "leer": "", "log": "`+strings.Repeat("x", 900))
	if letzte.Messages[1].Spur != spur {
		t.Error("das Nachgedachte fehlt im Verlauf")
	}
	var namen []string
	for _, w := range letzte.Tools {
		namen = append(namen, w.Name)
	}
	if got := strings.Join(namen, " "); got != "handbook nachschlagen order say show state wait" {
		t.Errorf("Werkzeuge: %s", got)
	}
	nennt(t, letzte.System, `[{"a":1,"b":1},{"a":2,"b":1},{"a":3,"b":1}]`, "wait")
	verschweigt(t, letzte.System, "Tabelle", `"rows"`)
}

// Lehnt das Spiel den Befehl ab, beendet ein wait in derselben Antwort die Runde nicht.
func TestAbsageBeendetDieRundeNicht(t *testing.T) {
	for _, sparen := range []bool{false, true} {
		s, anfragen := spieleCloud(t, sparen, []string{vollChat},
			&provider.Response{ToolCalls: []provider.ToolCall{tcRuf("1", "say", `{"text":"Mach ich."}`), tcRuf("2", "order", `{"order":"auto_trade","ship":"voll"}`), tcRuf("3", "wait", `{}`)}},
			&provider.Response{ToolCalls: []provider.ToolCall{tcRuf("4", "order", `{"order":"sell","ship":"3"}`), tcRuf("5", "wait", `{}`)}})
		if len(s.rufe) != 3 || !strings.Contains(s.rufe[2], "sell") {
			t.Errorf("sparen=%v: zweiter Befehl erwartet: %q", sparen, s.rufe)
		}
		if len(anfragen) != 2 {
			t.Fatalf("sparen=%v: %d Anfragen", sparen, len(anfragen))
		}
		if anfragen[0].DenkKurz != sparen {
			t.Errorf("sparen=%v: DenkKurz %v", sparen, anfragen[0].DenkKurz)
		}
	}
}

func TestImGedaechtnis(t *testing.T) {
	var h []provider.Message
	for i := 0; i < 20; i++ {
		h = append(h, provider.Message{Role: "user", Content: strings.Repeat("e", 100)}, provider.Message{Role: "assistant"}, provider.Message{Role: "tool", Content: strings.Repeat("t", 100)})
	}
	if got := imGedaechtnis(h, 4000); len(got) != len(h) {
		t.Errorf("passt noch, wurde aber gekuerzt: %d", len(got))
	}
	got := imGedaechtnis(h, 3900)
	if len(got) != 27 || got[0].Role != "user" {
		t.Errorf("aeltere Haelfte soll am Anfang einer Meldung wegfallen: %d %s", len(got), got[0].Role)
	}
	if got := imGedaechtnis(h[:3], 50); len(got) != 3 {
		t.Errorf("die laufende Meldung bleibt immer: %d", len(got))
	}
}
