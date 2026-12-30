// Package provider enthaelt die Anbieter-Schicht des Wingvoxs:
// fertige Anbieter-Presets, einen OpenAI-kompatiblen Client, Ollama und den
// vollwertigen OpenRouter-Anbieter
// (nur kostenlose Modelle, automatischer Wechsel bei 429/Modellfehler).
// Nur Go-Standardbibliothek.
package provider

import (
	"context"
	"encoding/json"
	"time"
)

// Message ist eine Nachricht im anbieterneutralen Format.
type Message struct {
	Image      string     `json:"-"`
	MIME       string     `json:"-"`
	Role       string     `json:"role"` // "user", "assistant", "tool" (System steht getrennt in Request.System)
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Name       string     `json:"name,omitempty"` // Werkzeugname bei role "tool"
	Spur       *Denkspur  `json:"-"`
}

// Denkspur ist das Nachgedachte zu einer Antwort, genau so, wie der Dienst es
// geliefert hat. Er braucht es im Verlauf zurueck, sonst verliert das Modell
// zwischen zwei Werkzeugaufrufen den Faden oder die Anfrage wird abgelehnt.
type Denkspur struct {
	Von  string // Dienst und Modell; andere koennen damit nichts anfangen
	Feld string // Feld, in dem es stand
	Roh  json.RawMessage
}

// ToolCall ist ein Werkzeugaufruf des Modells.
type ToolCall struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"` // JSON-Objekt als Text
	// Zusatz ist "extra_content" eines eigenen Endpunkts (Gemini legt dort seine
	// Signatur ab). Nur der Dienst in ZusatzVon bekommt es zurueck.
	Zusatz    json.RawMessage `json:"-"`
	ZusatzVon string          `json:"-"`
}

// ToolDef beschreibt ein Werkzeug fuer das Modell (Name, Beschreibung, JSON-Schema).
type ToolDef struct {
	Name        string
	Description string
	Schema      json.RawMessage
}

// Request ist eine Modellanfrage.
type Request struct {
	System      string
	Messages    []Message
	Tools       []ToolDef
	Format      json.RawMessage // JSON-Schema der Antwort, nur Ollama
	Temperature float64         // 0 = Standard (Companion setzt 0.2)
	Denken      bool            // das Modell darf nachdenken, wie es der Dienst vorsieht
	DenkKurz    bool            // beim Token-Sparen: DeepSeek denkt kurz statt gar nicht
	Eindeutig   bool            // ohne Zufall antworten, nur Ollama
	MaxTokens   int             // 0 = Standard (800)
	Fertig      int             // so viele Nachrichten vorn bleiben auch naechstes Mal gleich (Prompt-Cache)
}

// Usage sind die gemeldeten Token-Zahlen (nur zur Anzeige, nie Pflicht).
type Usage struct {
	InputTokens  int `json:"inputTokens,omitempty"`
	OutputTokens int `json:"outputTokens,omitempty"`
	CachedTokens int `json:"cachedTokens,omitempty"` // Teil der Eingabe, den der Dienst guenstiger berechnet hat
}

// Response ist die Modellantwort.
type Response struct {
	Text         string
	ToolCalls    []ToolCall
	FinishReason string
	Usage        Usage
	Model        string // tatsaechlich benutztes Modell (bei OpenRouter nach Wechsel)
	Messung      *Messung
	Spur         *Denkspur
	OhneDenken   bool // Request.Denken hat der Dienst abgelehnt
}

// Messung: was ein lokales Modell ueber die eine Anfrage verraet.
type Messung struct {
	KontextGrenze            int
	Laden, Lesen, Schreiben  time.Duration
	ModellBytes, GrafikBytes int64 // 0: diesmal nicht nachgesehen
}

// ModelInfo beschreibt ein verfuegbares Modell (v. a. OpenRouter).
type ModelInfo struct {
	ID             string `json:"id"`
	Name           string `json:"name,omitempty"`
	Free           bool   `json:"free"`
	SupportsTools  bool   `json:"supportsTools"`
	SupportsVision bool   `json:"supportsVision,omitempty"`
	ContextLength  int    `json:"contextLength,omitempty"`
}

// modelleAus liefert das aktive Modell und die Alternativen als einfache Liste.
func modelleAus(aktiv string, alternativen []string) []ModelInfo {
	out := []ModelInfo{{ID: aktiv, Name: aktiv, SupportsTools: true, SupportsVision: true}}
	for _, a := range alternativen {
		if a != "" && a != aktiv {
			out = append(out, ModelInfo{ID: a, Name: a, SupportsTools: true, SupportsVision: true})
		}
	}
	return out
}

// ChatModel ist die gemeinsame Schnittstelle aller Anbieter-Clients.
// Das Paket C (Oberflaeche) und die Begleiter-Schleife sprechen nur hierueber.
type ChatModel interface {
	Chat(ctx context.Context, req Request) (*Response, error)
	ActiveModel() string
	Models() []ModelInfo
}
