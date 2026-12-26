package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// geminiClient spricht die Google-Gemini-API (generateContent mit
// functionDeclarations). Der Schluessel geht als Header x-goog-api-key mit,
// nicht in die URL (damit er nicht in Protokollen oder Fehlermeldungen landet).
type geminiClient struct {
	baseURL      string
	apiKey       string
	model        string
	alternativen []string
	hc           *http.Client
	anbieterName string
}

// ActiveModel liefert den Namen des aktiven Modells.
func (c *geminiClient) ActiveModel() string { return c.model }

// Models liefert das aktive Modell und die Alternativen als einfache Liste.
func (c *geminiClient) Models() []ModelInfo {
	return modelleAus(c.model, c.alternativen)
}

type gmAnfrage struct {
	Contents          []gmContent   `json:"contents"`
	SystemInstruction *gmInhalt     `json:"systemInstruction,omitempty"`
	Tools             []gmToolGroup `json:"tools,omitempty"`
	GenerationConfig  *gmGenConfig  `json:"generationConfig,omitempty"`
}

type gmInhalt struct {
	Parts []gmPart `json:"parts"`
}

type gmContent struct {
	Role  string   `json:"role,omitempty"`
	Parts []gmPart `json:"parts"`
}

type gmPart struct {
	Inline           map[string]string   `json:"inlineData,omitempty"`
	Text             string              `json:"text,omitempty"`
	FunctionCall     *gmFunctionCall     `json:"functionCall,omitempty"`
	FunctionResponse *gmFunctionResponse `json:"functionResponse,omitempty"`
	ThoughtSignature string              `json:"thoughtSignature,omitempty"`
	Thought          bool                `json:"thought,omitempty"`
}

type gmFunctionCall struct {
	Name string         `json:"name"`
	Args map[string]any `json:"args,omitempty"`
}

type gmFunctionResponse struct {
	Name     string         `json:"name"`
	Response map[string]any `json:"response"`
}

type gmToolGroup struct {
	FunctionDeclarations []gmFunctionDecl `json:"functionDeclarations"`
}

type gmFunctionDecl struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
}

type gmThinkingConfig struct {
	ThinkingBudget *int   `json:"thinkingBudget,omitempty"`
	ThinkingLevel  string `json:"thinkingLevel,omitempty"`
}

type gmGenConfig struct {
	Temperature     *float64          `json:"temperature,omitempty"`
	MaxOutputTokens int               `json:"maxOutputTokens,omitempty"`
	ThinkingConfig  *gmThinkingConfig `json:"thinkingConfig,omitempty"`
}

type gmAntwort struct {
	Candidates []struct {
		Content      gmContentAntwort `json:"content"`
		FinishReason string           `json:"finishReason"`
	} `json:"candidates"`
	PromptFeedback *struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
	UsageMetadata struct {
		PromptTokenCount        int `json:"promptTokenCount"`
		CandidatesTokenCount    int `json:"candidatesTokenCount"`
		CachedContentTokenCount int `json:"cachedContentTokenCount"`
		TotalTokenCount         int `json:"totalTokenCount"`
	} `json:"usageMetadata"`
	ModelVersion string `json:"modelVersion"`
}

type gmContentAntwort struct {
	Role  string   `json:"role"`
	Parts []gmPart `json:"parts"`
}

// denkStufe waehlt die kleinste Denkstufe, die das Modell annimmt.
func denkStufe(modell string) *gmThinkingConfig {
	m := strings.TrimPrefix(strings.ToLower(modell), "models/")
	switch {
	case strings.HasPrefix(m, "gemini-2.5-flash"):
		null := 0
		return &gmThinkingConfig{ThinkingBudget: &null}
	case strings.HasPrefix(m, "gemini-2"), strings.HasPrefix(m, "gemma"):
		return nil
	case strings.Contains(m, "flash-lite"), strings.HasPrefix(m, "gemini-3.6-flash"), strings.HasPrefix(m, "gemini-3-flash"):
		return &gmThinkingConfig{ThinkingLevel: "minimal"}
	}
	return &gmThinkingConfig{ThinkingLevel: "low"}
}

// ersatzSignatur laesst Gemini Aufrufe im Verlauf gelten, die ein anderer
// Dienst gemacht hat (nach dem Einspringen einer Reserve).
const ersatzSignatur = "skip_thought_signature_validator"

func generateContentURL(base, modell string) string {
	b := strings.TrimRight(strings.TrimSpace(base), "/")
	if !strings.HasSuffix(b, "/v1beta") && !strings.HasSuffix(b, "/v1") {
		b += "/v1beta"
	}
	m := strings.TrimPrefix(strings.TrimSpace(modell), "models/")
	return b + "/models/" + url.PathEscape(m) + ":generateContent"
}

// Chat fuehrt einen generateContent-Aufruf aus.
func (c *geminiClient) Chat(ctx context.Context, req Request) (*Response, error) {
	anfrage := gmAnfrage{Contents: []gmContent{}}
	// Aufeinanderfolgende user-Teile (z. B. Werkzeug-Ergebnis + naechstes
	// Ereignis) teilen sich einen user-Turn.
	anhang := func(rolle string, parts ...gmPart) {
		if n := len(anfrage.Contents); n > 0 && rolle == "user" && anfrage.Contents[n-1].Role == "user" {
			anfrage.Contents[n-1].Parts = append(anfrage.Contents[n-1].Parts, parts...)
			return
		}
		anfrage.Contents = append(anfrage.Contents, gmContent{Role: rolle, Parts: parts})
	}
	if strings.TrimSpace(req.System) != "" {
		anfrage.SystemInstruction = &gmInhalt{Parts: []gmPart{{Text: req.System}}}
	}
	for _, m := range req.Messages {
		switch m.Role {
		case "system":
			if strings.TrimSpace(m.Content) != "" {
				anhang("user", gmPart{Text: m.Content})
			}
		case "user":
			if m.Image != "" {
				anhang("user", gmPart{Inline: map[string]string{"mimeType": m.MIME, "data": m.Image}})
				continue
			}
			anhang("user", gmPart{Text: m.Content})
		case "assistant":
			parts := []gmPart{}
			if strings.TrimSpace(m.Content) != "" {
				parts = append(parts, gmPart{Text: m.Content})
			}
			for i, tc := range m.ToolCalls {
				if i == 0 && tc.ThoughtSignature == "" && !strings.Contains(c.model, "gemini-2") {
					tc.ThoughtSignature = ersatzSignatur
				}
				args := map[string]any{}
				if err := json.Unmarshal([]byte(tc.Arguments), &args); err != nil || args == nil {
					args = map[string]any{}
				}
				parts = append(parts, gmPart{
					FunctionCall:     &gmFunctionCall{Name: tc.Name, Args: args},
					ThoughtSignature: tc.ThoughtSignature,
				})
			}
			if len(parts) > 0 {
				anfrage.Contents = append(anfrage.Contents, gmContent{Role: "model", Parts: parts})
			}
		case "tool":
			anhang("user", gmPart{FunctionResponse: &gmFunctionResponse{
				Name:     m.Name,
				Response: map[string]any{"result": m.Content},
			}})
		default:
			anhang("user", gmPart{Text: m.Content})
		}
	}
	if len(anfrage.Contents) == 0 {
		return nil, &APIError{Anbieter: c.anbieterName, Art: "bad_request", Nachricht: "Keine Nachrichten fuer das Modell vorhanden."}
	}

	if len(req.Tools) > 0 {
		dekls := make([]gmFunctionDecl, 0, len(req.Tools))
		for _, t := range req.Tools {
			dekls = append(dekls, gmFunctionDecl{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  schemaOderLeer(t.Schema),
			})
		}
		anfrage.Tools = []gmToolGroup{{FunctionDeclarations: dekls}}
	}

	tokens := req.MaxTokens
	if tokens <= 0 {
		tokens = StandardMaxTokens
	}
	gen := &gmGenConfig{MaxOutputTokens: tokens}
	if req.Temperature > 0 && hatTemperatur("gemini", c.model) {
		temp := req.Temperature
		gen.Temperature = &temp
	}
	merker := "gemini|" + c.model
	if _, abgelehnt := zusatzAbgelehnt.Load(merker); !abgelehnt {
		gen.ThinkingConfig = denkStufe(c.model)
	}
	if gen.ThinkingConfig == nil || gen.ThinkingConfig.ThinkingLevel != "" {
		gen.MaxOutputTokens = max(tokens, 1600) // Denken zaehlt zur Antwortlaenge
	}
	anfrage.GenerationConfig = gen

	headers := map[string]string{
		"x-goog-api-key": c.apiKey,
		"Accept":         "application/json",
	}
	status, respHeader, antwortBody, err := doJSON(ctx, c.hc, http.MethodPost, generateContentURL(c.baseURL, c.model), headers, anfrage, c.anbieterName)
	if err != nil {
		return nil, err
	}
	if status == http.StatusBadRequest && gen.ThinkingConfig != nil {
		gen.ThinkingConfig = nil
		status, respHeader, antwortBody, err = doJSON(ctx, c.hc, http.MethodPost, generateContentURL(c.baseURL, c.model), headers, anfrage, c.anbieterName)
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
	var out gmAntwort
	if err := json.Unmarshal(antwortBody, &out); err != nil {
		return nil, &APIError{Anbieter: c.anbieterName, Status: status, Art: "parse", Nachricht: "Antwort des Anbieters war kein gueltiges JSON."}
	}
	if out.PromptFeedback != nil && out.PromptFeedback.BlockReason != "" {
		return nil, &APIError{
			Anbieter:  c.anbieterName,
			Status:    status,
			Art:       "blocked",
			Nachricht: "Der Anbieter hat die Anfrage blockiert (Grund: " + out.PromptFeedback.BlockReason + ").",
		}
	}
	erg := &Response{
		Model: c.model,
		Usage: Usage{
			InputTokens:  out.UsageMetadata.PromptTokenCount,
			OutputTokens: out.UsageMetadata.CandidatesTokenCount,
			CachedTokens: out.UsageMetadata.CachedContentTokenCount,
		},
	}
	if out.ModelVersion != "" {
		erg.Model = out.ModelVersion
	}
	if len(out.Candidates) == 0 {
		return erg, nil
	}
	kand := out.Candidates[0]
	erg.FinishReason = kand.FinishReason
	var text strings.Builder
	nr := 0
	for _, teil := range kand.Content.Parts {
		if teil.FunctionCall != nil {
			if strings.TrimSpace(teil.FunctionCall.Name) == "" {
				continue
			}
			nr++
			args := "{}"
			if teil.FunctionCall.Args != nil {
				if b, err := json.Marshal(teil.FunctionCall.Args); err == nil {
					args = string(b)
				}
			}
			erg.ToolCalls = append(erg.ToolCalls, ToolCall{
				ID:               fmt.Sprintf("call_%d_%s", nr, teil.FunctionCall.Name),
				Name:             teil.FunctionCall.Name,
				Arguments:        args,
				ThoughtSignature: teil.ThoughtSignature,
			})
			continue
		}
		// Denk-Teile (thought=true) sind keine sichtbare Antwort.
		if teil.Text != "" && !teil.Thought {
			text.WriteString(teil.Text)
		}
	}
	erg.Text = text.String()
	return erg, nil
}
