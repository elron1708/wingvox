package companion

import (
	"encoding/json"
	"sort"
	"strings"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

type toolSchema struct {
	Type       string                     `json:"type"`
	Properties map[string]json.RawMessage `json:"properties"`
	Required   []string                   `json:"required"`
}

func leseSchema(t mcp.Tool) (toolSchema, bool) {
	var s toolSchema
	raw := strings.TrimSpace(string(t.InputSchema))
	if raw == "" || raw == "null" || raw == "{}" {
		return s, false
	}
	if err := json.Unmarshal(t.InputSchema, &s); err != nil {
		return toolSchema{}, false
	}
	return s, true
}

// FindeTool sucht ein Werkzeug nach Namen (ohne Gross-/Kleinschreibung).
func FindeTool(tools []mcp.Tool, name string) (mcp.Tool, bool) {
	for _, t := range tools {
		if strings.EqualFold(strings.TrimSpace(t.Name), name) {
			return t, true
		}
	}
	return mcp.Tool{}, false
}

// TakePilotArgumentName ermittelt den Argumentnamen fuer take_pilot aus dem
// Schema von tools/list. Bevorzugt den ueblichen Namen "pilot"; fehlt er,
// wird das Schema ausgewertet (required, dann einzige Eigenschaft).
func TakePilotArgumentName(tool mcp.Tool) string {
	kandidaten := []string{"pilot", "name", "pilotName", "pilot_name", "character", "companion"}
	schema, ok := leseSchema(tool)
	if !ok || len(schema.Properties) == 0 {
		return "pilot"
	}
	hat := func(k string) bool {
		for p := range schema.Properties {
			if strings.EqualFold(p, k) {
				return true
			}
		}
		return false
	}
	for _, k := range kandidaten {
		if hat(k) {
			if schema.Required != nil {
				for _, r := range schema.Required {
					if strings.EqualFold(r, k) {
						return exakterSchluessel(schema.Properties, k)
					}
				}
			}
		}
	}
	// Nichts Bevorzugtes: required-Feld, sonst die einzige Eigenschaft.
	if len(schema.Required) == 1 {
		return exakterSchluessel(schema.Properties, schema.Required[0])
	}
	for _, r := range schema.Required {
		for _, k := range kandidaten {
			if strings.EqualFold(r, k) {
				return exakterSchluessel(schema.Properties, r)
			}
		}
	}
	if len(schema.Properties) == 1 {
		for p := range schema.Properties {
			return p
		}
	}
	for _, k := range kandidaten {
		if hat(k) {
			return exakterSchluessel(schema.Properties, k)
		}
	}
	return "pilot"
}

func exakterSchluessel(props map[string]json.RawMessage, name string) string {
	for p := range props {
		if strings.EqualFold(p, name) {
			return p
		}
	}
	return name
}

// WaitHatContinuous sagt, ob wait den Schalter continuous annimmt. Ist kein
// Schema vorhanden, wird es vorsichtig versucht (der Aufruf hat einen Fallback).
func WaitHatContinuous(tool mcp.Tool) bool {
	schema, ok := leseSchema(tool)
	if !ok || len(schema.Properties) == 0 {
		return true
	}
	for p := range schema.Properties {
		if strings.EqualFold(p, "continuous") {
			return true
		}
	}
	return false
}

// WaitSekundenName liefert den Argumentnamen fuer die Wartezeit in Sekunden.
func WaitSekundenName(tool mcp.Tool) string {
	kandidaten := []string{"seconds", "duration", "timeout", "wait_seconds"}
	schema, ok := leseSchema(tool)
	if !ok || len(schema.Properties) == 0 {
		return "seconds"
	}
	for _, k := range kandidaten {
		for p := range schema.Properties {
			if strings.EqualFold(p, k) {
				return p
			}
		}
	}
	return "seconds"
}

// SayArgumentName bevorzugt den ueblichen Namen "text" fuer das say-Werkzeug.
func SayArgumentName(tool mcp.Tool) string {
	props := []string{"text", "message", "content", "speech", "antwort"}
	schema, ok := leseSchema(tool)
	if ok && len(schema.Properties) > 0 {
		for _, k := range props {
			for p := range schema.Properties {
				if strings.EqualFold(p, k) {
					return p
				}
			}
		}
		for p := range schema.Properties {
			return p
		}
	}
	// Ohne Schema: uebliche Namen der Reihe nach probieren.
	return ""
}

// LokalesNachschlagenTool ist das feste lokale Werkzeug fuer das Handbuch.
// Das gleichnamige Spiel-Werkzeug "handbook" wird dem Modell nicht angeboten.
func LokalesNachschlagenTool() mcp.Tool {
	return mcp.Tool{
		Name:        "nachschlagen",
		Description: "Sucht ein Stichwort im lokalen Handbuch und liefert nur den passenden Abschnitt.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"stichwort":{"type":"string","description":"Gesuchtes Stichwort oder Thema"}},"required":["stichwort"]}`),
	}
}

// ErlaubteTools filtert die Werkzeugliste fuer normale Begleiter, entfernt
// das Spiel-Werkzeug handbook sowie Storyteller-Werkzeuge und haengt das lokale
// Werkzeug nachschlagen an.
func ErlaubteTools(tools []mcp.Tool, lookErlaubt bool) []mcp.Tool {
	return ErlaubteToolsFuerRolle(tools, lookErlaubt, false)
}

// ErlaubteToolsFuerRolle filtert die Werkzeugliste passend zur Rolle
// (normaler Begleiter vs. Storyteller). Fuer normale Begleiter werden neben
// wait, take_pilot und handbook auch die reinen Storyteller-Werkzeuge
// (story, see, act) entfernt. Fuer den Storyteller bleiben ausschliesslich
// story, see und act erlaubt (kein say, kein order, kein nachschlagen).
func ErlaubteToolsFuerRolle(tools []mcp.Tool, lookErlaubt, istStoryteller bool) []mcp.Tool {
	return ErlaubteToolsFuerRolleUndShow(tools, lookErlaubt, istStoryteller, true)
}

// ErlaubteToolsFuerRolleUndShow filtert zusaetzlich "show" heraus, wenn der
// Begleiter im Spiel nicht als "Dein Assistent" (how_to_help) geschaltet ist,
// damit Flotten-Piloten nicht ungefragt Karte oder Menues einblenden.
func ErlaubteToolsFuerRolleUndShow(tools []mcp.Tool, lookErlaubt, istStoryteller, showErlaubt bool) []mcp.Tool {
	out := make([]mcp.Tool, 0, len(tools)+1)
	for _, t := range tools {
		name := strings.ToLower(strings.TrimSpace(t.Name))
		if istStoryteller {
			if name == "story" || name == "see" || name == "act" {
				out = append(out, t)
			}
			continue
		}
		if !lookErlaubt && name == "look" {
			continue
		}
		if !showErlaubt && name == "show" {
			continue
		}
		if name == "wait" || name == "take_pilot" || name == "handbook" || name == "nachschlagen" {
			continue
		}
		if name == "story" || name == "see" || name == "act" {
			continue
		}
		out = append(out, t)
	}
	if !istStoryteller {
		out = append(out, LokalesNachschlagenTool())
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out
}

// KompakteTools behaelt nur die Werkzeuge, die ein Begleiter fuer Funk und
// Befehle braucht. Jede Werkzeugbeschreibung kostet bei jeder Anfrage Token,
// und kleine Modelle waehlen aus wenigen Werkzeugen deutlich sicherer.
func KompakteTools(tools []mcp.Tool) []mcp.Tool {
	out := make([]mcp.Tool, 0, len(tools))
	for _, t := range tools {
		switch strings.ToLower(strings.TrimSpace(t.Name)) {
		case "say", "order", "options", "state", "missions", "show", "nachschlagen":
			out = append(out, t)
		}
	}
	return out
}

// ToolNamen liefert die Namen in stabiler (sortierter) Reihenfolge.
func ToolNamen(tools []mcp.Tool) []string {
	namen := make([]string, 0, len(tools))
	for _, t := range tools {
		namen = append(namen, t.Name)
	}
	sort.Strings(namen)
	return namen
}

// AlsProviderTools uebersetzt die MCP-Werkzeuge in die Anbieter-Schnittstelle.
// Lange Tool-Beschreibungen werden deterministisch gekuerzt (Prefix-Caching bleibt
// stabil), waehrend Name und Parameter-Schema vollstaendig erhalten bleiben.
func AlsProviderTools(tools []mcp.Tool) []provider.ToolDef {
	return AlsProviderToolsMit(tools, 180)
}

// befehlsBeschreibung: In order und options erklaert das Spiel, was Schiffe
// koennen. Gekuerzt fielen neue Befehle nach einem Spiel-Update weg.
const befehlsBeschreibung = 1200

// AlsProviderToolsMit erlaubt eine andere Laenge der Beschreibungen.
func AlsProviderToolsMit(tools []mcp.Tool, maxZeichen int) []provider.ToolDef {
	out := make([]provider.ToolDef, 0, len(tools))
	for _, t := range tools {
		schema := t.InputSchema
		grenze := maxZeichen
		if n := strings.TrimSpace(t.Name); strings.EqualFold(n, "order") || strings.EqualFold(n, "options") {
			grenze = max(maxZeichen, befehlsBeschreibung)
		}
		if len(strings.TrimSpace(string(schema))) == 0 {
			schema = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		out = append(out, provider.ToolDef{
			Name:        t.Name,
			Description: komprimiereToolBeschreibung(t.Description, grenze),
			Schema:      schema,
		})
	}
	return out
}

func komprimiereToolBeschreibung(desc string, maxRunes int) string {
	sauber := strings.Join(strings.Fields(strings.TrimSpace(desc)), " ")
	runes := []rune(sauber)
	if len(runes) <= maxRunes {
		return sauber
	}
	gekuerzt := string(runes[:maxRunes])
	for _, ende := range []string{". ", "! ", "? "} {
		if idx := strings.LastIndex(gekuerzt, ende); idx >= 60 {
			return strings.TrimSpace(gekuerzt[:idx+1])
		}
	}
	return strings.TrimSpace(string(runes[:maxRunes-3])) + "..."
}

// argumentAlsMap wandelt die Argumente eines Werkzeugaufrufs in eine Map.
// Kaputtes JSON oder Nicht-Objekte ergeben eine leere Map.
func argumentAlsMap(roh string) map[string]any {
	roh = strings.TrimSpace(roh)
	if roh == "" {
		return map[string]any{}
	}
	var m map[string]any
	if json.Unmarshal([]byte(roh), &m) != nil || m == nil {
		return map[string]any{}
	}
	return m
}
