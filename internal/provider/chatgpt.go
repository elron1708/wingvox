package provider

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"galaxyspar/internal/mitschnitt"
)

// chatGPTClient spricht die Responses-Schnittstelle, die einzige, die OpenAI fuer
// das ChatGPT-Abo oeffnet. Laenge, Temperatur und ein Speichern beim Dienst
// (store) gibt es dort nicht.
type chatGPTClient struct {
	k     *chatGPTKonto
	hc    *http.Client
	mu    sync.Mutex
	model string // leer = automatisch
}

func (c *chatGPTClient) ActiveModel() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.model
}

func (c *chatGPTClient) Models() []ModelInfo {
	return modelleAus(c.ActiveModel(), modelleVon(ChatGPT))
}

// chatGPTModelle fragt, welche Modelle dieses Konto benutzen darf.
func (k *chatGPTKonto) modelle(ctx context.Context, hc *http.Client) ([]string, error) {
	ctx, ab := context.WithTimeout(ctx, 15*time.Second)
	defer ab()
	status, kopf, body, err := k.frage(ctx, hc, http.MethodGet, "/models", nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, chatGPTFehler(status, kopf, body)
	}
	var liste struct {
		Models []struct {
			Slug       string `json:"slug"`
			Visibility string `json:"visibility"`
		} `json:"models"`
	}
	if json.Unmarshal(body, &liste) != nil {
		return nil, &APIError{Anbieter: "ChatGPT", Art: "parse", Nachricht: "Die Modellliste war nicht lesbar."}
	}
	var namen []string
	for _, m := range liste.Models {
		if m.Slug != "" && m.Visibility == "list" {
			namen = append(namen, m.Slug)
		}
	}
	return namen, nil
}

// sparsamZuerst stellt das kleinste Modell nach vorn, es schont das Limit.
func sparsamZuerst(namen []string) []string {
	out := slices.Clone(namen)
	slices.SortStableFunc(out, func(a, b string) int {
		rang := func(s string) int {
			if strings.Contains(s, "luna") {
				return 0
			}
			return 1
		}
		return rang(a) - rang(b)
	})
	return out
}

// frage schickt eine Anfrage mit gueltigem Schluessel, bei 401 einmal mit neuem.
func (k *chatGPTKonto) frage(ctx context.Context, hc *http.Client, methode, pfad string, inhalt any) (status int, kopf http.Header, body []byte, err error) {
	abgelehnt := ""
	for range 2 {
		var key string
		if key, err = k.schluessel(ctx, abgelehnt); err != nil {
			return 0, nil, nil, err
		}
		status, kopf, body, err = doJSON(ctx, hc, methode, k.basis+pfad, map[string]string{"Authorization": "Bearer " + key}, inhalt, "ChatGPT")
		if err != nil || status != http.StatusUnauthorized {
			return status, kopf, body, err
		}
		abgelehnt = key
	}
	return status, kopf, body, err
}

type rsAnfrage struct {
	Model        string `json:"model"`
	Instructions string `json:"instructions,omitempty"`
	Input        []any  `json:"input"`
	Reasoning    any    `json:"reasoning,omitempty"`
	Store        bool   `json:"store"`
	Stream       bool   `json:"stream"`
}

type rsWerkzeug struct {
	Type        string          `json:"type"`
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters"`
	Strict      bool            `json:"strict"`
}

type rsTeil struct {
	Type      string `json:"type"`
	Name      string `json:"name"`
	CallID    string `json:"call_id"`
	Arguments string `json:"arguments"`
	Content   []struct {
		Type    string `json:"type"`
		Text    string `json:"text"`
		Refusal string `json:"refusal"`
	} `json:"content"`
}

type rsAntwort struct {
	Status string            `json:"status"`
	Output []json.RawMessage `json:"output"`
	Error  *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Usage struct {
		Input   int `json:"input_tokens"`
		Output  int `json:"output_tokens"`
		Details struct {
			Cached int `json:"cached_tokens"`
		} `json:"input_tokens_details"`
	} `json:"usage"`
}

// rsEingabe uebersetzt Werkzeuge und Verlauf. Eigene Werkzeuge nimmt OpenAI hier
// nur als Eintrag im Verlauf an, nicht im Feld "tools".
func rsEingabe(req Request, merker string, mitSpur bool) []any {
	ein := []any{}
	if len(req.Tools) > 0 {
		var w []rsWerkzeug
		for _, t := range req.Tools {
			w = append(w, rsWerkzeug{Type: "function", Name: t.Name, Description: t.Description, Parameters: schemaOderLeer(t.Schema)})
		}
		ein = append(ein, map[string]any{"type": "additional_tools", "role": "developer", "tools": w})
	}
	for _, m := range req.Messages {
		switch m.Role {
		case "assistant":
			if mitSpur && m.Spur != nil && m.Spur.Von == merker {
				var teile []json.RawMessage
				if json.Unmarshal(m.Spur.Roh, &teile) == nil {
					for _, t := range teile {
						ein = append(ein, t)
					}
				}
			}
			if strings.TrimSpace(m.Content) != "" {
				ein = append(ein, map[string]any{"role": "assistant", "content": m.Content})
			}
			for i, tc := range m.ToolCalls {
				id, args := tc.ID, tc.Arguments
				if id == "" {
					id = fmt.Sprintf("call_%d", i+1)
				}
				if strings.TrimSpace(args) == "" {
					args = "{}"
				}
				ein = append(ein, map[string]any{"type": "function_call", "call_id": id, "name": tc.Name, "arguments": args})
			}
		case "tool":
			ein = append(ein, map[string]any{"type": "function_call_output", "call_id": m.ToolCallID, "output": m.Content})
		default:
			if m.Image != "" {
				ein = append(ein, map[string]any{"role": "user", "content": []any{map[string]string{"type": "input_text", "text": m.Content},
					map[string]string{"type": "input_image", "image_url": "data:" + m.MIME + ";base64," + m.Image}}})
			} else if strings.TrimSpace(m.Content) != "" {
				ein = append(ein, map[string]any{"role": "user", "content": m.Content})
			}
		}
	}
	return ein
}

func (c *chatGPTClient) Chat(ctx context.Context, req Request) (*Response, error) {
	modell := c.ActiveModel()
	if modell == "" {
		namen := modelleVon(ChatGPT)
		if len(namen) == 0 {
			var err error
			if namen, err = c.k.modelle(ctx, c.hc); err != nil {
				return nil, err
			}
		}
		if len(namen) == 0 {
			return nil, &APIError{Anbieter: "ChatGPT", Art: "model", Grund: GrundChatGPTAbo, Nachricht: "Dieses Konto hat keine Modelle fuer Wingvox."}
		}
		modell = sparsamZuerst(namen)[0]
		c.mu.Lock()
		c.model = modell
		c.mu.Unlock()
	}
	antwort, err := c.anfrage(ctx, modell, req, true)
	if ae, ok := AsAPIError(err); ok && ae.Art == "bad_request" && slices.ContainsFunc(req.Messages, func(m Message) bool { return m.Spur != nil }) {
		// Das fruehere Nachgedachte passt nicht mehr, etwa nach einem Kontowechsel.
		antwort, err = c.anfrage(ctx, modell, req, false)
	}
	ae, ok := AsAPIError(err)
	c.k.setzeLimit(ok && ae.Grund == GrundChatGPTLimit)
	return antwort, err
}

func (c *chatGPTClient) anfrage(ctx context.Context, modell string, req Request, mitSpur bool) (*Response, error) {
	merker := ChatGPT + "|" + modell
	aufwand := "low"
	if req.Denken {
		aufwand = "medium"
	}
	inhalt := rsAnfrage{Model: modell, Instructions: req.System, Input: rsEingabe(req, merker, mitSpur), Reasoning: oaReasoning{Effort: aufwand}, Stream: true}
	roh, err := json.Marshal(inhalt)
	if err != nil {
		return nil, &APIError{Anbieter: "ChatGPT", Art: "bad_request", Nachricht: "Anfrage konnte nicht vorbereitet werden."}
	}
	notiere := mitschnitt.KIAnfrage(ctx, c.k.basis+"/responses", roh)
	status, kopf, body, err := c.k.frage(ctx, c.hc, http.MethodPost, "/responses", inhalt)
	if err != nil {
		notiere(status, nil, err)
		return nil, err
	}
	if status != http.StatusOK {
		notiere(status, body, nil)
		return nil, chatGPTFehler(status, kopf, body)
	}
	fertig, teile, voll := liesStrom(body)
	if kurzform, err := json.Marshal(map[string]any{"output": teile, "usage": fertig.Usage, "error": fertig.Error}); err == nil {
		notiere(status, kurzform, nil)
	}
	if fertig.Error != nil {
		return nil, chatGPTFehlerCode(status, fertig.Error.Code, fertig.Error.Message)
	}
	if !voll {
		return nil, &APIError{Anbieter: "ChatGPT", Art: "server", Nachricht: "Die Antwort brach mittendrin ab."}
	}
	ende := "stop"
	if fertig.Status == "incomplete" {
		ende = "length"
	}
	erg := &Response{Model: modell, FinishReason: ende, Usage: Usage{InputTokens: fertig.Usage.Input, OutputTokens: fertig.Usage.Output, CachedTokens: fertig.Usage.Details.Cached}}
	var spur []json.RawMessage
	for _, t := range teile {
		var e rsTeil
		if json.Unmarshal(t, &e) != nil {
			continue
		}
		switch e.Type {
		case "reasoning":
			spur = append(spur, t)
		case "message":
			for _, s := range e.Content {
				erg.Text += s.Text + s.Refusal
			}
		case "function_call":
			erg.FinishReason = "tool_calls"
			erg.ToolCalls = append(erg.ToolCalls, ToolCall{ID: e.CallID, Name: e.Name, Arguments: cmp.Or(strings.TrimSpace(e.Arguments), "{}")})
		}
	}
	if len(spur) > 0 {
		if b, err := json.Marshal(spur); err == nil {
			erg.Spur = &Denkspur{Von: merker, Feld: "responses", Roh: b}
		}
	}
	return erg, nil
}

// liesStrom sammelt aus dem Ereignisstrom die fertigen Teile. voll ist erst wahr,
// wenn OpenAI das Ende gemeldet hat; vorher ist nichts verlaesslich.
func liesStrom(body []byte) (fertig rsAntwort, teile []json.RawMessage, voll bool) {
	for _, zeile := range bytes.Split(body, []byte("\n")) {
		daten, ok := bytes.CutPrefix(bytes.TrimSpace(zeile), []byte("data:"))
		if !ok {
			continue
		}
		var e struct {
			Type     string          `json:"type"`
			Item     json.RawMessage `json:"item"`
			Response json.RawMessage `json:"response"`
			Code     string          `json:"code"`
			Message  string          `json:"message"`
		}
		if json.Unmarshal(daten, &e) != nil {
			continue
		}
		switch e.Type {
		case "response.output_item.done":
			teile = append(teile, e.Item)
		case "response.completed", "response.incomplete", "response.failed":
			_ = json.Unmarshal(e.Response, &fertig)
			voll = e.Type != "response.failed"
			if !voll && fertig.Error == nil {
				fertig.Error = &struct {
					Code    string `json:"code"`
					Message string `json:"message"`
				}{Message: "Unbekannter Fehler"}
			}
		case "error":
			fertig.Error = &struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			}{e.Code, e.Message}
		}
	}
	if len(teile) == 0 {
		teile = fertig.Output
	}
	return fertig, teile, voll
}

func chatGPTFehler(status int, kopf http.Header, body []byte) *APIError {
	var f struct {
		Error struct {
			Code any `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &f)
	code, _ := f.Error.Code.(string)
	ae := chatGPTFehlerCode(status, code, "")
	voll := fehlerAusAntwort("ChatGPT", status, kopf, body)
	ae.Nachricht = voll.Nachricht
	if ae.Grund == "" {
		ae.Art = voll.Art
	}
	if voll.RetryAfter > 0 {
		ae.RetryAfter = voll.RetryAfter
	}
	return ae
}

func chatGPTFehlerCode(status int, code, text string) *APIError {
	ae := &APIError{Anbieter: "ChatGPT", Status: status, Art: "server", Nachricht: kurz(textSaeubern(text), maxFehlerText)}
	if ae.Nachricht == "" {
		ae.Nachricht = code
	}
	switch {
	case strings.HasSuffix(code, "usage_limit_exceeded"):
		// Das Limit gilt ueber Stunden, staendiges Nachfragen bringt nichts.
		ae.Art, ae.Grund, ae.RetryAfter = "rate_limit", GrundChatGPTLimit, 10*time.Minute
	case strings.HasSuffix(code, "usage_unavailable"):
		ae.Art, ae.Grund = "server", GrundChatGPTPause
	case strings.HasSuffix(code, "user_not_eligible"), status == http.StatusForbidden:
		ae.Art, ae.Grund = "auth", GrundChatGPTAbo
	case strings.HasSuffix(code, "invalid_user"), status == http.StatusUnauthorized:
		ae.Art, ae.Grund = "auth", GrundChatGPTAnmelden
	case strings.HasSuffix(code, "unsupported_capability"), code == "invalid_request_error", code == "invalid_prompt":
		ae.Art = "bad_request"
	case code == "rate_limit_exceeded":
		ae.Art = "rate_limit"
	}
	return ae
}
