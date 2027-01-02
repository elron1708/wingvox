package spielsim

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"galaxyspar/internal/mcp"
)

// Erfundene Befehle, als haette ein Update des Spiels sie gebracht: Die KI muss
// sie allein aus der Beschreibung des Spiels verstehen.
var updateBefehle = []any{
	map[string]any{"order": "disarm", "needs": "target (ship), part (turrets or engines)", "does": "Shoot single parts of a hostile ship to pieces and spare the hull"},
	map[string]any{"order": "go_dark", "does": "Power down and drift, sensors do not see the ship"},
}

func befehleMitUpdate(alt any) []any {
	var liste []any
	b, _ := json.Marshal(alt)
	_ = json.Unmarshal(b, &liste)
	return append(liste, updateBefehle...)
}

// mitUpdate traegt die Befehle auch in das Werkzeug order ein.
func mitUpdate(tools []mcp.Tool) []mcp.Tool {
	out := slices.Clone(tools)
	for i, t := range out {
		if t.Name != "order" {
			continue
		}
		var s map[string]any
		_ = json.Unmarshal(t.InputSchema, &s)
		felder, _ := s["properties"].(map[string]any)
		wort, _ := felder["order"].(map[string]any)
		if wort == nil {
			continue
		}
		wort = maps.Clone(wort)
		enum, _ := wort["enum"].([]any)
		for _, b := range updateBefehle {
			enum = append(enum, b.(map[string]any)["order"])
		}
		wort["enum"] = enum
		felder["order"] = wort
		felder["part"] = map[string]any{"type": "string", "enum": []string{"turrets", "engines"}, "description": "Which parts to shoot: disarm."}
		out[i].InputSchema, _ = json.Marshal(s)
	}
	return out
}

// teil prueft, welches Schiffsteil zerschossen werden soll.
func teil(soll string) func(Lage) string {
	return func(l Lage) string {
		for _, r := range l.Rufe {
			if r.Name == "order" && r.OK && r.Args["order"] == "disarm" && r.Args["part"] != soll {
				return fmt.Sprintf("Teil %v statt %s", r.Args["part"], soll)
			}
		}
		return ""
	}
}
