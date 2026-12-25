package provider

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Gemma-artige Modelle verstehen Befehle, schreiben sie aber oft als Satz auf,
// statt das Werkzeug aufzurufen. Deshalb fuellen sie hier eine feste Form aus:
// {"calls":[{"tool":"order","args":{...}}]}. Ollama laesst nichts anderes zu.

type planRuf struct {
	Tool string          `json:"tool"`
	Args json.RawMessage `json:"args"`
}

type plan struct {
	Calls []planRuf `json:"calls"`
}

const planHoechstens = 6

// planForm ist das JSON-Schema der Antwort: je Werkzeug eine erlaubte Form.
func planForm(tools []ToolDef) json.RawMessage {
	formen := make([]any, 0, len(tools))
	for _, t := range tools {
		formen = append(formen, map[string]any{
			"type": "object",
			"properties": map[string]any{
				"tool": map[string]any{"type": "string", "enum": []string{t.Name}},
				"args": schemaOderLeer(t.Schema),
			},
			"required": []string{"tool", "args"},
		})
	}
	b, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{"calls": map[string]any{
			"type": "array", "minItems": 1, "maxItems": planHoechstens, "items": map[string]any{"anyOf": formen},
		}},
		"required": []string{"calls"},
	})
	return b
}

// planHinweis nennt dem Modell die Werkzeuge, die es sonst ueber die Vorlage saehe.
func planHinweis(tools []ToolDef) string {
	var b strings.Builder
	b.WriteString("\n\nTools (JSON schema of args):\n")
	for _, t := range tools {
		schema, _ := json.Marshal(schemaOderLeer(t.Schema))
		fmt.Fprintf(&b, "- %s: %s %s\n", t.Name, t.Description, schema)
	}
	b.WriteString(`Answer only with JSON: {"calls":[{"tool":"NAME","args":{...}}]}. Every order is its own call of the tool order, with the ship's id. Never describe an order in the text of say; say holds only the spoken words. If you do not know something, call the tool that tells you instead of say.`)
	return b.String()
}

// planVerlauf schreibt fruehere Aufrufe und Ergebnisse in derselben Form auf.
func planVerlauf(messages []Message) []Message {
	out := make([]Message, 0, len(messages))
	for _, m := range messages {
		switch {
		case m.Role == "tool":
			m = Message{Role: "user", Content: "Result of " + m.Name + ": " + m.Content}
		case len(m.ToolCalls) > 0:
			var p plan
			for _, tc := range m.ToolCalls {
				args := json.RawMessage(tc.Arguments)
				if !json.Valid(args) {
					args = json.RawMessage("{}")
				}
				p.Calls = append(p.Calls, planRuf{tc.Name, args})
			}
			b, _ := json.Marshal(p)
			m = Message{Role: "assistant", Content: string(b)}
		}
		if n := len(out); n > 0 && m.Role == "user" && out[n-1].Role == "user" && out[n-1].Image == "" && m.Image == "" {
			out[n-1].Content += "\n" + m.Content
			continue
		}
		out = append(out, m)
	}
	return out
}

// planRufe liest die ausgefuellte Form.
func planRufe(text string) []ToolCall {
	var p plan
	if json.Unmarshal([]byte(text), &p) != nil {
		return nil
	}
	var out []ToolCall
	for _, r := range p.Calls {
		args := strings.TrimSpace(string(r.Args))
		if r.Tool == "" {
			continue
		}
		if args == "" || args == "null" {
			args = "{}"
		}
		out = append(out, ToolCall{ID: fmt.Sprintf("ollama-%d", len(out)), Name: r.Tool, Arguments: args})
	}
	return out
}
