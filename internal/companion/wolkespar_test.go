package companion

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// zurueck macht aus Tabellen wieder Listen, damit sich pruefen laesst, dass nichts fehlt.
func zurueck(v any) any {
	switch x := v.(type) {
	case []any:
		for i := range x {
			x[i] = zurueck(x[i])
		}
	case map[string]any:
		felder, istTabelle := x["fields"].([]any)
		if !istTabelle {
			for k := range x {
				x[k] = zurueck(x[k])
			}
			return x
		}
		var out []any
		for _, z := range x["rows"].([]any) {
			m := map[string]any{}
			for i, w := range z.([]any) {
				if w != nil {
					m[felder[i].(string)] = zurueck(w)
				}
			}
			if same, ok := x["same"].(map[string]any); ok {
				for k, w := range same {
					m[k] = zurueck(w)
				}
			}
			out = append(out, m)
		}
		return out
	}
	return v
}

func lies(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("%v: %s", err, s)
	}
	return v
}

func TestTabelleVerliertNichts(t *testing.T) {
	var zeilen []string
	for i := 0; i < 5; i++ {
		zeilen = append(zeilen, fmt.Sprintf(`{"id":%d,"name":"Schiff %d","hull":100,"cargo":{"ice":%d},"crew":[{"n":"a%d","r":1},{"n":"b","r":1},{"n":"c","r":2}]}`, i, i, i*10+1, i))
	}
	zeilen = append(zeilen, `{"id":9,"name":"Allein","hull":100,"extra":"nur hier"}`)
	raw := `{"ships":[` + strings.Join(zeilen, ",") + `],"wer":"R & B"}`
	got := schlankesJSON(raw)
	if len(got) >= len(raw) || !strings.Contains(got, `"fields"`) || !strings.Contains(got, "R & B") {
		t.Errorf("nicht gespart: %s", got)
	}
	if !reflect.DeepEqual(zurueck(lies(t, got)), lies(t, raw)) {
		t.Errorf("etwas fehlt: %s", got)
	}
}

func TestWolkenEreignisSagtNichtsDoppelt(t *testing.T) {
	c := &Controller{}
	raw := `{"ok":true,"log":[],"then":"Call wait again.","events":[{"event":"situation","player":{"ship":7,"hull":80,"x":1.234,"y":2,"z":3},"your_ships":[{"id":1}],"missions":[{"title":"Eis holen"}],"their_logbook_lately":["A","B","A"]}],"led_ships":[{"id":1}],"player_ship":{"id":7,"hull":80,"x":1,"y":2,"z":3,"cargo":{"ice":4}}}`
	voll, kurz := c.wolkenEreignis(raw)
	nennt(t, voll, "Eis holen", `"player_ship":{"cargo":{"ice":4},"id":7}`, `"led_ships"`, `"A (2x)"`, `"x":1.2`)
	verschweigt(t, voll, "your_ships", "Call wait", `"ok"`)
	nennt(t, kurz, "situation", `"A (2x)"`)
	verschweigt(t, kurz, "led_ships", "player_ship", "Eis holen")
	nennt(t, c.wolkenZusatz(), "Call wait again.")
	nennt(t, c.wolkeEben, "Eis holen")

	// Bekannte Logbuchzeilen kommen nicht noch einmal, ein neuer Satz des Spiels schon.
	voll, _ = c.wolkenEreignis(strings.Replace(strings.Replace(raw, `"A","B","A"`, `"B","C"`, 1), "Call wait again.", "Neu.", 1))
	nennt(t, voll, `["C"]`, "Neu.")

	// Ohne Ort in der Meldung bleibt der Ort des Schiffs stehen.
	voll, _ = c.wolkenEreignis(`{"events":[{"event":"x","player":{"ship":7}}],"player_ship":{"id":7,"x":5}}`)
	nennt(t, voll, `"x":5`)
}

func verschweigt(t *testing.T, text string, woerter ...string) {
	t.Helper()
	for _, w := range woerter {
		if strings.Contains(text, w) {
			t.Errorf("%q steht noch in %s", w, text)
		}
	}
}

func TestRueckblickKuerztNurDieAlteRunde(t *testing.T) {
	lang := strings.Repeat("x", wolkeBehalten+1)
	h := wolkenRueckblick([]provider.Message{{Role: "user", Content: "frueher"}, {Role: "tool", Content: lang}, {Role: "user", Content: "jetzt"},
		{Role: "tool", Content: lang}, {Role: "tool", Content: "kurz"}}, "jetzt", "eben")
	if h[1].Content != lang || h[2].Content != "eben" || h[3].Content != veraltet || h[4].Content != "kurz" {
		t.Errorf("%+v", h)
	}
}

func TestLeereRundenVerdraengenDenSpielerNicht(t *testing.T) {
	ruf := func(n string) provider.Message {
		return provider.Message{Role: "assistant", ToolCalls: []provider.ToolCall{{Name: n}}}
	}
	u := func(s string) provider.Message { return provider.Message{Role: "user", Content: s} }
	got := ohneLeereRunden([]provider.Message{u("bleib stehen"), ruf("order"), {Role: "tool"}, u("Sektor"), ruf("wait"), {Role: "tool"}, u("Sektor"), {Role: "assistant"}, u("jetzt")})
	if len(got) != 4 || got[0].Content != "bleib stehen" || got[3].Content != "jetzt" {
		t.Errorf("%+v", got)
	}
}

func TestWolkenWerkzeuge(t *testing.T) {
	tools := []mcp.Tool{{Name: "pilots"}, {Name: "release_pilot"},
		{Name: "order", InputSchema: json.RawMessage(`{"type":"object","properties":{"pilot":{"type":"string"},"ship":{"type":"string"}},"required":["ship"],"additionalProperties":false}`)},
		{Name: "take", InputSchema: json.RawMessage(`{"type":"object","properties":{"pilot":{"type":"string"}},"required":["pilot"]}`)}}
	got := wolkenWerkzeuge(ohneSitzwechsel(tools))
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	nennt(t, string(got[0].Schema), `"ship"`, `"required":["ship"]`)
	verschweigt(t, string(got[0].Schema), "pilot", "additionalProperties")
	nennt(t, string(got[1].Schema), `"pilot"`)
}

// Was der Spieler frueher sagte, ueberlebt das Kuerzen als eine Zeile, auch mehrfach.
func TestFruehereSaetzeBleiben(t *testing.T) {
	c, _ := verkaufsCrew(t, "")
	chat := func(satz string) provider.Message {
		return provider.Message{Role: "user", Content: "Neues Ereignis aus dem Spiel:\n" + `{"events":[{"event":"chat","from":"the player","text":"` + satz + `"}]}` + "\nInzwischen passiert (nur zur Kenntnis):\n{}"}
	}
	say := provider.Message{Role: "assistant", ToolCalls: []provider.ToolCall{{ID: "1", Name: "say", Arguments: `{"text":"Bleibt stehen."}`}}}
	h := []provider.Message{chat("Autohändler 1 wartet, bis ich es sage"), say, {Role: "tool"}, chat("zwei"), say, {Role: "tool"}, chat("drei"), say, {Role: "tool"}}
	h = c.kuerzeGespraech(h, 3)
	h = c.kuerzeGespraech(append(h, chat("vier"), say, provider.Message{Role: "tool"}), 3)
	if len(h) != 3 || !strings.Contains(h[0].Content, "vier") {
		t.Fatalf("%+v", h)
	}
	nennt(t, h[0].Content, "Autohändler 1 wartet, bis ich es sage / Du: Bleibt stehen.", "zwei", "drei")
	if n := strings.Count(h[0].Content, "Autohändler 1"); n != 1 {
		t.Errorf("doppelt: %d", n)
	}
}

// Eine Lage nennt nur, was seit der vorigen neu ist. Faellt eine aus, bleibt das stehen.
func TestAusgelasseneLageVerliertNichtsNeues(t *testing.T) {
	c, _ := verkaufsCrew(t, "")
	c.cfg.Anbieter, c.cfg.SparModus = "deepseek", true
	for _, neu := range []string{"new - mission 91", "hull is: damaged", "hull is: damaged", "the player is in: Ostukar"} {
		c.merkeAusgelassen(klasseLage, `{"events":[{"event":"situation","changed":["`+neu+`"]}]}`)
	}
	jetzt, _ := c.nachtrag(600)
	nennt(t, jetzt, "new - mission 91", "hull is: damaged", "Ostukar")
	if n := strings.Count(jetzt, "hull is"); n != 1 {
		t.Errorf("doppelt: %d", n)
	}
	if jetzt, _ = c.nachtrag(600); jetzt != "" {
		t.Errorf("bleibt stehen: %q", jetzt)
	}
}
