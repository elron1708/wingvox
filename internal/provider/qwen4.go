package provider

import (
	"context"
	"encoding/json"
)

const qwen4Dienst = "qwen4"

// qwen4Kontext: llama-server fasst 32768 Token. Der Rest bleibt fuer Einladung,
// Auskuenfte der laufenden Runde und die Antwort.
const qwen4Kontext = 26000

// Qwen4Client spricht mit dem Qwen4, das Wingvox selbst auf dem PC startet.
type Qwen4Client struct{ *openAIClient }

// NewQwen4Client braucht die Adresse mit /v1.
func NewQwen4Client(basis, modell string) *Qwen4Client {
	return &Qwen4Client{&openAIClient{presetID: qwen4Dienst, anbieterName: "Qwen4", baseURL: basis, model: modell, maxTokensFeld: "max_tokens", hc: defaultHTTPClient()}}
}

// Models nennt auch, wie viel es sich merken kann.
func (c *Qwen4Client) Models() []ModelInfo {
	return []ModelInfo{{ID: c.ActiveModel(), SupportsTools: true, ContextLength: qwen4Kontext}}
}

// Chat laesst es kaum wuerfeln: Ein Befehl soll jedes Mal gleich ausfallen.
func (c *Qwen4Client) Chat(ctx context.Context, req Request) (*Response, error) {
	if req.Temperature <= 0 || req.Eindeutig {
		req.Temperature = 0.1
	}
	return c.openAIClient.Chat(ctx, req)
}

// fuerQwen4: Gefuehrte Aufgaben haben eine feste Form und wenig Platz, da bliebe
// vor lauter Nachdenken keine Antwort uebrig.
func (b *oaAnfrage) fuerQwen4(req Request) {
	if !req.Denken {
		b.ChatTemplateKwargs = map[string]any{"enable_thinking": false, "reasoning_effort": "off"} // sonst beisst es sich mit dem Startwert
	}
	if len(req.Format) > 0 {
		b.ResponseFormat = &oaForm{Type: "json_schema"}
		b.ResponseFormat.Schema.Name, b.ResponseFormat.Schema.Schema = "antwort", req.Format
	}
}

type oaForm struct {
	Type   string `json:"type"`
	Schema struct {
		Name   string          `json:"name"`
		Schema json.RawMessage `json:"schema"`
	} `json:"json_schema"`
}
