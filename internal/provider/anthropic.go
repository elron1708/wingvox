package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// anthropicVersion ist die von Anthropic verlangte API-Version (Header
// anthropic-version). Stand laut offizieller Messages-API-Doku.
const anthropicVersion = "2026-10-21"

// anthropicClient spricht die Anthropic Messages-API (/v1/messages) mit
// Werkzeugen. Schluessel im Header x-api-key, Version im Header anthropic-version.
type anthropicClient struct {
	baseURL      string
	apiKey       string
	model        string
	alternativen []string
	hc           *http.Client
	anbieterName string
}

// ActiveModel liefert den Namen des aktiven Modells.
func (c *anthropicClient) ActiveModel() string { return c.model }

// Models liefert das aktive Modell und die Alternativen als einfache Liste.
func (c *anthropicClient) Models() []ModelInfo {
	return modelleAus(c.model, c.alternativen)
}

type anAnfrage struct {
	Model     string      `json:"model"`
	MaxTokens int         `json:"max_tokens"`
	System    []anBlock   `json:"system,omitempty"`
	Messages  []anMsg     `json:"messages"`
	Tools     []anTool    `json:"tools,omitempty"`
	Thinking  *oaThinking `json:"thinking,omitempty"`
	Stream    bool        `json:"stream"`
}

// anCacheControl markiert einen Cache-Bruchpunkt (Prompt-Caching der
// Anthropic Messages-API).
type anCacheControl struct {
	Type string `json:"type"`
}

type anMsg struct {
	Role    string    `json:"role"`
	Content []anBlock `json:"content"`
}

type anBlock struct {
	Source       map[string]string `json:"source,omitempty"`
	Type         string            `json:"type"`
	Text         string            `json:"text,omitempty"`
	ID           string            `json:"id,omitempty"`
	Name         string            `json:"name,omitempty"`
	Input        json.RawMessage   `json:"input,omitempty"`
	ToolUseID    string            `json:"tool_use_id,omitempty"`
	Content      string            `json:"content,omitempty"`
	CacheControl *anCacheControl   `json:"cache_control,omitempty"`
}

type anTool struct {
	Name         string          `json:"name"`
	Description  string          `json:"description,omitempty"`
	InputSchema  json.RawMessage `json:"input_schema"`
	CacheControl *anCacheControl `json:"cache_control,omitempty"`
}

type anAntwort struct {
	Content []struct {
		Type  string          `json:"type"`
		Text  string          `json:"text"`
		ID    string          `json:"id"`
		Name  string          `json:"name"`
		Input json.RawMessage `json:"input"`
	} `json:"content"`
	StopReason string `json:"stop_reason"`
	Usage      struct {
		InputTokens  int `json:"input_tokens"` // ohne den Cache
		OutputTokens int `json:"output_tokens"`
		CacheRead    int `json:"cache_read_input_tokens"`
		CacheWrite   int `json:"cache_creation_input_tokens"`
	} `json:"usage"`
}

func messagesURL(base string) string {
	b := strings.TrimRight(strings.TrimSpace(base), "/")
	if strings.HasSuffix(b, "/v1") {
		return b + "/messages"
	}
	return b + "/v1/messages"
}

// merkeBisHier setzt den Bruchpunkt fuer den Prompt-Cache hinter den Verlauf, der
// gleich bleibt. Die laufende Meldung kommt nicht hinein: Sie wird danach gekuerzt,
// und Schreiben in den Cache kostet mehr als normales Lesen.
func merkeBisHier(msgs []anMsg) {
	if len(msgs) == 0 {
		return
	}
	bloecke := msgs[len(msgs)-1].Content
	if b := &bloecke[len(bloecke)-1]; b.Type == "text" || b.Type == "tool_result" || b.Type == "tool_use" {
		b.CacheControl = &anCacheControl{Type: "ephemeral"}
	}
}

// Chat fuehrt einen Messages-API-Aufruf aus.
func (c *anthropicClient) Chat(ctx context.Context, req Request) (*Response, error) {
	body := anAnfrage{
		Model:    c.model,
		Stream:   false,
		Messages: []anMsg{},
	}
	if strings.TrimSpace(req.System) != "" {
		body.System = []anBlock{{
			Type:         "text",
			Text:         req.System,
			CacheControl: &anCacheControl{Type: "ephemeral"},
		}}
	}
	tokens := req.MaxTokens
	if tokens <= 0 {
		tokens = StandardMaxTokens
	}
	body.MaxTokens = tokens

	anfuegen := func(rolle string, bloecke []anBlock) {
		if len(bloecke) == 0 {
			return
		}
		if n := len(body.Messages); n > 0 && body.Messages[n-1].Role == rolle {
			body.Messages[n-1].Content = append(body.Messages[n-1].Content, bloecke...)
			return
		}
		body.Messages = append(body.Messages, anMsg{Role: rolle, Content: bloecke})
	}

	for i, m := range req.Messages {
		if i > 0 && i == req.Fertig {
			merkeBisHier(body.Messages)
		}
		switch m.Role {
		case "system":
			if strings.TrimSpace(m.Content) != "" {
				anfuegen("user", []anBlock{{Type: "text", Text: m.Content}})
			}
		case "user":
			if m.Image != "" {
				anfuegen("user", []anBlock{{Type: "image", Source: map[string]string{"type": "base64", "media_type": m.MIME, "data": m.Image}}})
				continue
			}
			anfuegen("user", []anBlock{{Type: "text", Text: m.Content}})
		case "assistant":
			var bloecke []anBlock
			if strings.TrimSpace(m.Content) != "" {
				bloecke = append(bloecke, anBlock{Type: "text", Text: m.Content})
			}
			for i, tc := range m.ToolCalls {
				id := tc.ID
				if id == "" {
					id = fmt.Sprintf("toolu_%d", i+1)
				}
				eingabe := json.RawMessage("{}")
				var probe map[string]any
				if json.Unmarshal([]byte(tc.Arguments), &probe) == nil && probe != nil {
					eingabe = json.RawMessage(tc.Arguments)
				}
				bloecke = append(bloecke, anBlock{Type: "tool_use", ID: id, Name: tc.Name, Input: eingabe})
			}
			anfuegen("assistant", bloecke)
		case "tool":
			anfuegen("user", []anBlock{{
				Type:      "tool_result",
				ToolUseID: m.ToolCallID,
				Content:   m.Content,
			}})
		default:
			anfuegen("user", []anBlock{{Type: "text", Text: m.Content}})
		}
	}
	if len(body.Messages) == 0 {
		return nil, &APIError{Anbieter: c.anbieterName, Art: "bad_request", Nachricht: "Keine Nachrichten fuer das Modell vorhanden."}
	}
	for _, t := range req.Tools {
		body.Tools = append(body.Tools, anTool{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: schemaOderLeer(t.Schema),
		})
	}
	if n := len(body.Tools); n > 0 {
		body.Tools[n-1].CacheControl = &anCacheControl{Type: "ephemeral"}
	}
	// temperature gibt es ab API-Version 2026-10-21 nicht mehr. Claude 5 denkt
	// von sich aus nach; fuer kurze Funksprueche schalten wir das ab.
	merker := "anthropic|" + c.model
	if _, abgelehnt := zusatzAbgelehnt.Load(merker); !abgelehnt && !strings.Contains(c.model, "-4-") {
		body.Thinking = &oaThinking{Type: "disabled"}
	}

	headers := map[string]string{
		"x-api-key":         c.apiKey,
		"anthropic-version": anthropicVersion,
		"Accept":            "application/json",
	}
	status, respHeader, antwortBody, err := doJSON(ctx, c.hc, http.MethodPost, messagesURL(c.baseURL), headers, body, c.anbieterName)
	if err != nil {
		return nil, err
	}
	if status == http.StatusBadRequest && body.Thinking != nil {
		body.Thinking = nil
		body.MaxTokens = max(body.MaxTokens, 2000) // Denken zaehlt zur Antwortlaenge
		status, respHeader, antwortBody, err = doJSON(ctx, c.hc, http.MethodPost, messagesURL(c.baseURL), headers, body, c.anbieterName)
		if err != nil {
			return nil, err
		}
		if status >= 200 && status < 300 {
			zusatzAbgelehnt.Store(merker, true)
		}
	}
	if status < 200 || status >= 300 {
		ae := fehlerAusAntwort(c.anbieterName, status, respHeader, antwortBody)
		ae.Nachricht = Redact(ae.Nachricht, c.apiKey)
		return nil, ae
	}
	var out anAntwort
	if err := json.Unmarshal(antwortBody, &out); err != nil {
		return nil, &APIError{Anbieter: c.anbieterName, Status: status, Art: "parse", Nachricht: "Antwort des Anbieters war kein gueltiges JSON."}
	}
	erg := &Response{
		FinishReason: out.StopReason,
		Model:        c.model,
		Usage: Usage{
			InputTokens:  out.Usage.InputTokens + out.Usage.CacheRead + out.Usage.CacheWrite,
			OutputTokens: out.Usage.OutputTokens,
			CachedTokens: out.Usage.CacheRead,
		},
	}
	var text strings.Builder
	for i, block := range out.Content {
		switch block.Type {
		case "text":
			text.WriteString(block.Text)
		case "tool_use":
			if strings.TrimSpace(block.Name) == "" {
				continue
			}
			id := block.ID
			if id == "" {
				id = fmt.Sprintf("toolu_%d", i+1)
			}
			args := "{}"
			if len(block.Input) > 0 && string(block.Input) != "null" {
				args = string(block.Input)
			}
			erg.ToolCalls = append(erg.ToolCalls, ToolCall{ID: id, Name: block.Name, Arguments: args})
		}
	}
	erg.Text = text.String()
	return erg, nil
}
