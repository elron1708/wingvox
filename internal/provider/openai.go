package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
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
		if ae, ok := err.(*APIError); ok && (ae.Art == "model" || ae.Art == "server" || ae.Art == "bad_request" || ae.Art == "balance" ||
			ae.Status == http.StatusForbidden || ae.Status == http.StatusNotFound || ae.Status == http.StatusGone) {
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

// zusatzAbgelehnt merkt sich Dienst+Modell, die unsere Denk-Einstellungen
// ablehnen. Sonst kostet jede Anfrage dort einen zweiten Versuch und damit
// doppelt vom Tageskontingent.
var zusatzAbgelehnt sync.Map

// ohneDenken stellt langes Nachdenken ab oder kurz. Begleiter sollen schnell
// antworten; Denk-Token zaehlen zur Antwortlaenge und fressen sie sonst auf.
func (b *oaAnfrage) ohneDenken(presetID, modell string) {
	m := strings.ToLower(modell)
	if i := strings.LastIndex(m, "/"); i >= 0 {
		m = m[i+1:]
	}
	switch strings.ToLower(strings.TrimSpace(presetID)) {
	case "openrouter":
		b.Reasoning = &oaReasoning{Effort: "low"}
	case "openai", "opencode", "opencode-go":
		// GPT-6 nimmt Werkzeuge ueber chat/completions nur mit "none" an.
		if strings.HasPrefix(m, "gpt-6") || strings.HasPrefix(m, "gpt-5") {
			b.ReasoningEffort = "none"
		} else if strings.HasPrefix(m, "deepseek") {
			b.Thinking = &oaThinking{Type: "disabled"}
		}
	case "deepseek":
		// Denken ist dort Standard und verlangt sonst den Denktext zurueck.
		b.Thinking = &oaThinking{Type: "disabled"}
	case "nvidia":
		if strings.HasPrefix(m, "qwen") {
			b.ChatTemplateKwargs = map[string]any{"enable_thinking": false}
		} else if strings.HasPrefix(m, "glm") || strings.HasPrefix(m, "gpt-oss") {
			b.ReasoningEffort = "low"
		}
	case "groq", "cerebras", "huggingface":
		b.ReasoningEffort = "low"
		if strings.HasPrefix(m, "qwen") {
			b.ReasoningEffort = "none"
		}
	}
}

func (b *oaAnfrage) hatDenkZusatz() bool {
	return b.Reasoning != nil || b.ReasoningEffort != "" || b.Thinking != nil || b.ChatTemplateKwargs != nil
}

func (b *oaAnfrage) ohneDenkZusatz() {
	b.Reasoning, b.ReasoningEffort, b.Thinking, b.ChatTemplateKwargs = nil, "", nil, nil
}

// fuerMistral erfuellt zwei Eigenheiten: Aufruf-Kennungen haben genau neun
// Buchstaben oder Ziffern, und nach einem Werkzeug-Ergebnis muss erst der
// Assistent sprechen, bevor wieder der Nutzer kommt.
func fuerMistral(msgs []oaMsg) []oaMsg {
	out := make([]oaMsg, 0, len(msgs)+4)
	for _, m := range msgs {
		if m.Role == "user" && len(out) > 0 && out[len(out)-1].Role == "tool" {
			out = append(out, oaMsg{Role: "assistant", Content: "OK."})
		}
		if m.ToolCallID != "" {
			m.ToolCallID = kurzKennung(m.ToolCallID)
		}
		for i := range m.ToolCalls {
			m.ToolCalls[i].ID = kurzKennung(m.ToolCalls[i].ID)
		}
		out = append(out, m)
	}
	return out
}

func kurzKennung(id string) string {
	if len(id) == 9 && strings.IndexFunc(id, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
	}) < 0 {
		return id
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(id))
	return fmt.Sprintf("%016x", h.Sum64())[:9]
}

type oaThinking struct {
	Type string `json:"type"`
}

type oaReasoning struct {
	Effort string `json:"effort,omitempty"`
}

type oaAnfrage struct {
	Model               string         `json:"model"`
	Messages            []oaMsg        `json:"messages"`
	Tools               []oaTool       `json:"tools,omitempty"`
	ToolChoice          string         `json:"tool_choice,omitempty"`
	Temperature         *float64       `json:"temperature,omitempty"`
	MaxTokens           int            `json:"max_tokens,omitempty"`
	MaxCompletionTokens int            `json:"max_completion_tokens,omitempty"`
	Reasoning           *oaReasoning   `json:"reasoning,omitempty"`
	ReasoningEffort     string         `json:"reasoning_effort,omitempty"`
	Thinking            *oaThinking    `json:"thinking,omitempty"`
	ChatTemplateKwargs  map[string]any `json:"chat_template_kwargs,omitempty"`
	Stream              bool           `json:"stream"`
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
		CacheHit         int `json:"prompt_cache_hit_tokens"` // DeepSeek
		Details          struct {
			Cached int `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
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
	if presetID == "mistral" {
		body.Messages = fuerMistral(body.Messages)
	}
	merker := url + "|" + presetID + "|" + modell
	if _, abgelehnt := zusatzAbgelehnt.Load(merker); !abgelehnt {
		body.ohneDenken(presetID, modell)
	}

	status, respHeader, antwortBody, err := doJSON(ctx, hc, http.MethodPost, url, headers, body, anbieter)
	if err != nil {
		return nil, err
	}
	if (status == http.StatusBadRequest || status == http.StatusUnprocessableEntity) && body.hatDenkZusatz() {
		body.ohneDenkZusatz()
		status, respHeader, antwortBody, err = doJSON(ctx, hc, http.MethodPost, url, headers, body, anbieter)
		if err != nil {
			return nil, err
		}
		if status >= 200 && status < 300 {
			zusatzAbgelehnt.Store(merker, true)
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
	erg.Usage.CachedTokens = max(out.Usage.Details.Cached, out.Usage.CacheHit)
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
