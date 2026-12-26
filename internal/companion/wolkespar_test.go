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
	lang := strings.Repeat("x", ToolErgebnisMaxZeichen+1)
	h := wolkenRueckblick([]provider.Message{{Role: "user", Content: "frueher"}, {Role: "tool", Content: lang}, {Role: "user", Content: "jetzt"},
		{Role: "tool", Content: lang}, {Role: "tool", Content: "kurz"}}, "jetzt", "eben")
	if h[1].Content != lang || h[2].Content != "eben" || h[3].Content != veraltet || h[4].Content != "kurz" {
		t.Errorf("%+v", h)
	}
}

func TestWolkenWerkzeuge(t *testing.T) {
	tools := []mcp.Tool{{Name: "pilots"}, {Name: "release_pilot"},
		{Name: "order", InputSchema: json.RawMessage(`{"type":"object","properties":{"pilot":{"type":"string"},"ship":{"type":"string"}},"required":["ship"],"additionalProperties":false}`)},
		{Name: "take", InputSchema: json.RawMessage(`{"type":"object","properties":{"pilot":{"type":"string"}},"required":["pilot"]}`)}}
	got := wolkenWerkzeuge(ohneSitzwechsel(tools), false)
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	nennt(t, string(got[0].Schema), `"ship"`, `"required":["ship"]`)
	verschweigt(t, string(got[0].Schema), "pilot", "additionalProperties")
	nennt(t, string(got[1].Schema), `"pilot"`)
}
