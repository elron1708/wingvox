package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
)

// openAIClient spricht die OpenAI-kompatible Chat-Completions-API
// (/chat/completions mit tools, temperature, max_tokens).
type openAIClient struct {
	mu             sync.Mutex
	presetID       string
	anbieterName   string
	baseURL        string
	apiKey         string
	model          string
	maxTokensFeld  string // "max_tokens" oder "max_completion_tokens"
	extraHeaders   map[string]string
	titel          string // optionaler X-Title-Header (OpenRouter)
	hc             *http.Client
	logf           func(string)
	alternativen   []string
	kostenlosFlag  bool
	keinSchluessel bool
}

// ActiveModel liefert den Namen des aktiven Modells.
func (c *openAIClient) ActiveModel() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.model
}

// Models liefert das aktive Modell und die Alternativen als einfache Liste.
func (c *openAIClient) Models() []ModelInfo {
	c.mu.Lock()
	m := c.model
	c.mu.Unlock()
	return modelleAus(m, c.alternativen)
}

// Chat fuehrt einen Chat-Completions-Aufruf aus.
func (c *openAIClient) Chat(ctx context.Context, req Request) (*Response, error) {
	headers := map[string]string{
		"Accept": "application/json",
	}
	if c.apiKey != "" {
		headers["Authorization"] = "Bearer " + c.apiKey
	}
	for k, v := range c.extraHeaders {
		headers[k] = v
	}
	if c.titel != "" {
		headers["X-Title"] = c.titel
	}
	url := strings.TrimRight(c.baseURL, "/") + "/chat/completions"
	c.mu.Lock()
	aktuellesModell := c.model
	c.mu.Unlock()
	antwort, err := openAIChat(ctx, c.hc, url, headers, aktuellesModell, c.maxTokensFeld, c.anbieterName, c.presetID, req)
	if err != nil && strings.EqualFold(strings.TrimSpace(c.presetID), "nvidia") && len(c.alternativen) > 0 {
		if ae, ok := err.(*APIError); ok && (ae.Art == "model" || ae.Art == "server" || ae.Art == "bad_request" || ae.Status == http.StatusNotFound) {
			for _, alt := range c.alternativen {
				alt = strings.TrimSpace(alt)
				if alt == "" || alt == aktuellesModell {
					continue
				}
				altResp, altErr := openAIChat(ctx, c.hc, url, headers, alt, c.maxTokensFeld, c.anbieterName, c.presetID, req)
				if altErr == nil {
					c.mu.Lock()
					c.model = alt
					c.mu.Unlock()
					return altResp, nil
				}
			}
		}
	}
	if err != nil {
		// Schluessel sicherheitshalber aus Fehlermeldungen entfernen.
		if ae, ok := err.(*APIError); ok {
			ae.Nachricht = Redact(ae.Nachricht, c.apiKey)
		}
		return nil, err
	}
	return antwort, nil
}

type oaReasoning struct {
	Effort string `json:"effort,omitempty"`
}

type oaAnfrage struct {
	Model               string       `json:"model"`
	Messages            []oaMsg      `json:"messages"`
	Tools               []oaTool     `json:"tools,omitempty"`
	ToolChoice          string       `json:"tool_choice,omitempty"`
	Temperature         *float64     `json:"temperature,omitempty"`
	MaxTokens           int          `json:"max_tokens,omitempty"`
	MaxCompletionTokens int          `json:"max_completion_tokens,omitempty"`
	Reasoning           *oaReasoning `json:"reasoning,omitempty"`
	ReasoningEffort     string       `json:"reasoning_effort,omitempty"`
	Stream              bool         `json:"stream"`
}

type oaMsg struct {
	Role       string       `json:"role"`
	Content    any          `json:"content"`
	ToolCalls  []oaToolCall `json:"tool_calls,omitempty"`
	ToolCallID string       `json:"tool_call_id,omitempty"`
	Name       string       `json:"name,omitempty"`
}

type oaToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type oaTool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string          `json:"name"`
		Description string          `json:"description,omitempty"`
		Parameters  json.RawMessage `json:"parameters"`
	} `json:"function"`
}

type oaAntwort struct {
	Model   string `json:"model"`
	Choices []struct {
		Message struct {
			Content   json.RawMessage `json:"content"`
			ToolCalls []struct {
				ID       string `json:"id"`
				Type     string `json:"type"`
				Function struct {
					Name      string          `json:"name"`
					Arguments json.RawMessage `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		InputTokens      int `json:"input_tokens"`
		OutputTokens     int `json:"output_tokens"`
	} `json:"usage"`
}

// openAIChat ist der gemeinsame Aufruf fuer alle OpenAI-kompatiblen Anbieter
// (inkl. OpenRouter). presetID steuert nur die temperature-Regel.
func openAIChat(ctx context.Context, hc *http.Client, url string, headers map[string]string, modell, maxTokensFeld, anbieter, presetID string, req Request) (*Response, error) {
	body := oaAnfrage{
		Model:  modell,
		Stream: false,
	}
	if strings.TrimSpace(req.System) != "" {
		body.Messages = append(body.Messages, oaMsg{Role: "system", Content: req.System})
	}
	for _, m := range req.Messages {
		switch m.Role {
		case "system":
			// Der feste Systemtext kommt aus req.System; System-Notizen im
			// Verlauf (z. B. die Sammelzeile) gehen als Nutzerhinweis mit.
			if strings.TrimSpace(m.Content) != "" {
				body.Messages = append(body.Messages, oaMsg{Role: "user", Content: m.Content})
			}
		case "assistant":
			om := oaMsg{Role: "assistant", Content: m.Content}
			for i, tc := range m.ToolCalls {
				var otc oaToolCall
				otc.ID = tc.ID
				if otc.ID == "" {
					otc.ID = fmt.Sprintf("call_%d", i+1)
				}
				otc.Type = "function"
				otc.Function.Name = tc.Name
				otc.Function.Arguments = tc.Arguments
				if strings.TrimSpace(otc.Function.Arguments) == "" {
					otc.Function.Arguments = "{}"
				}
				om.ToolCalls = append(om.ToolCalls, otc)
			}
			body.Messages = append(body.Messages, om)
		case "tool":
			body.Messages = append(body.Messages, oaMsg{Role: "tool", Content: m.Content, ToolCallID: m.ToolCallID, Name: m.Name})
		case "user":
			if m.Image != "" {
				body.Messages = append(body.Messages, oaMsg{Role: "user", Content: []any{map[string]string{"type": "text", "text": m.Content}, map[string]any{"type": "image_url", "image_url": map[string]string{"url": "data:" + m.MIME + ";base64," + m.Image}}}})
				continue
			}
			body.Messages = append(body.Messages, oaMsg{Role: "user", Content: m.Content})
		default:
			// Unbekannte Rolle wie Nutzertext behandeln, damit nichts verloren geht.
			body.Messages = append(body.Messages, oaMsg{Role: "user", Content: m.Content})
		}
	}
	for _, t := range req.Tools {
		var ot oaTool
		ot.Type = "function"
		ot.Function.Name = t.Name
		ot.Function.Description = t.Description
		ot.Function.Parameters = schemaOderLeer(t.Schema)
		body.Tools = append(body.Tools, ot)
	}
	if len(body.Tools) > 0 {
		body.ToolChoice = "auto"
	}
	if req.Temperature > 0 && hatTemperatur(presetID, modell) {
		temp := req.Temperature
		body.Temperature = &temp
	}
	tokens := req.MaxTokens
	if tokens <= 0 {
		tokens = StandardMaxTokens
	}
	if maxTokensFeld == "max_completion_tokens" {
		body.MaxCompletionTokens = tokens
	} else {
		body.MaxTokens = tokens
	}
	switch strings.ToLower(strings.TrimSpace(presetID)) {
	case "openrouter":
		body.Reasoning = &oaReasoning{Effort: "low"}
	case "groq", "cerebras":
		body.ReasoningEffort = "low"
	}

	status, respHeader, antwortBody, err := doJSON(ctx, hc, http.MethodPost, url, headers, body, anbieter)
	if err != nil {
		return nil, err
	}
	if status == http.StatusBadRequest && (body.Reasoning != nil || body.ReasoningEffort != "") {
		body.Reasoning = nil
		body.ReasoningEffort = ""
		status, respHeader, antwortBody, err = doJSON(ctx, hc, http.MethodPost, url, headers, body, anbieter)
		if err != nil {
			return nil, err
		}
	}
	if status < 200 || status >= 300 {
		return nil, fehlerAusAntwort(anbieter, status, respHeader, antwortBody)
	}
	var out oaAntwort
	if err := json.Unmarshal(antwortBody, &out); err != nil {
		return nil, &APIError{Anbieter: anbieter, Status: status, Art: "parse", Nachricht: "Antwort des Anbieters war kein gueltiges JSON."}
	}
	if len(out.Choices) == 0 {
		return nil, &APIError{Anbieter: anbieter, Status: status, Art: "parse", Nachricht: "Anbieter hat keine Antwort (choices) geliefert."}
	}
	choice := out.Choices[0]
	erg := &Response{
		Text:         parseOAContent(choice.Message.Content),
		FinishReason: choice.FinishReason,
		Model:        modell,
	}
	if out.Usage.PromptTokens > 0 {
		erg.Usage.InputTokens = out.Usage.PromptTokens
	} else {
		erg.Usage.InputTokens = out.Usage.InputTokens
	}
	if out.Usage.CompletionTokens > 0 {
		erg.Usage.OutputTokens = out.Usage.CompletionTokens
	} else {
		erg.Usage.OutputTokens = out.Usage.OutputTokens
	}
	for i, tc := range choice.Message.ToolCalls {
		name := strings.TrimSpace(tc.Function.Name)
		if name == "" {
			continue
		}
		id := tc.ID
		if id == "" {
			id = fmt.Sprintf("call_%d", i+1)
		}
		args := roheArgumente(tc.Function.Arguments)
		erg.ToolCalls = append(erg.ToolCalls, ToolCall{ID: id, Name: name, Arguments: args})
	}
	return erg, nil
}

// parseOAContent liest content als Text, als Liste von Textteilen oder null.
func parseOAContent(raw json.RawMessage) string {
	roh := strings.TrimSpace(string(raw))
	if roh == "" || roh == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var teile []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &teile) == nil {
		var b strings.Builder
		for _, t := range teile {
			if t.Text != "" {
				b.WriteString(t.Text)
			}
		}
		return b.String()
	}
	var obj struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		return obj.Text
	}
	return ""
}

// roheArgumente bringt arguments (String oder Objekt) in eine JSON-Textform.
func roheArgumente(raw json.RawMessage) string {
	roh := strings.TrimSpace(string(raw))
	if roh == "" || roh == "null" {
		return "{}"
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if strings.TrimSpace(s) == "" {
			return "{}"
		}
		return s
	}
	var v any
	if json.Unmarshal(raw, &v) == nil {
		if daten, err := json.Marshal(v); err == nil {
			return string(daten)
		}
	}
	return "{}"
}
