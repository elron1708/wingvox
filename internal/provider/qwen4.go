package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

const qwen4Dienst = "qwen4"

// qwen4Kontext: llama-server fasst 32768 Token. Der Rest bleibt fuer Einladung,
// Auskuenfte der laufenden Runde und die Antwort.
const qwen4Kontext = 26000

// Qwen4Client spricht mit dem Qwen4, das Wingvox selbst auf dem PC startet.
type Qwen4Client struct{ *openAIClient }

// Qwen4Pause haelt Anfragen auf, solange das Modell neu startet.
var Qwen4Pause sync.RWMutex

// NewQwen4Client braucht die Adresse mit /v1.
func NewQwen4Client(basis, modell string) *Qwen4Client {
	return &Qwen4Client{&openAIClient{presetID: qwen4Dienst, anbieterName: "Qwen4", baseURL: basis, model: modell, maxTokensFeld: "max_tokens", hc: &http.Client{Timeout: qwen4Zeitlimit}}}
}

// Auf schwachen PCs dauert allein das erste Lesen der Einladung Minuten.
const qwen4Zeitlimit = 10 * time.Minute

// Models nennt auch, wie viel es sich merken kann.
func (c *Qwen4Client) Models() []ModelInfo {
	return []ModelInfo{{ID: c.ActiveModel(), SupportsTools: true, ContextLength: qwen4Kontext}}
}

// Chat laesst es kaum wuerfeln: Ein Befehl soll jedes Mal gleich ausfallen.
func (c *Qwen4Client) Chat(ctx context.Context, req Request) (*Response, error) {
	if req.Temperature <= 0 || req.Eindeutig {
		req.Temperature = 0.1
	}
	if !req.Denken && !req.Eindeutig && req.MaxTokens > 0 {
		req.MaxTokens += qwen4Denkplatz
	}
	Qwen4Pause.RLock()
	defer Qwen4Pause.RUnlock()
	return c.openAIClient.Chat(ctx, req)
}

// Vorwaermen laesst es die Anleitung lesen, bevor der Spieler etwas sagt. Auf
// langsamen PCs dauert das Minuten, die er sonst nach seinem ersten Satz wartet.
func (c *Qwen4Client) Vorwaermen(ctx context.Context, req Request) error {
	req.MaxTokens = 1
	Qwen4Pause.RLock()
	defer Qwen4Pause.RUnlock()
	_, err := c.openAIClient.Chat(ctx, req)
	return err
}

// qwen4Denkplatz kommt zu kurzen Antworten dazu: Gedacht wird hoechstens 400 Token.
const qwen4Denkplatz = 500

// fuerQwen4: Wo es nur eine richtige Antwort gibt, geht es ohne Nachdenken. Was
// eine Figur sagt oder will, geriet ohne Nachdenken holprig oder passte nicht.
func (b *oaAnfrage) fuerQwen4(req Request) {
	if req.Eindeutig {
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
