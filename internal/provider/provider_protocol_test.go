package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func verlaufFuerProtokoll() []Message {
	return []Message{
		{Role: "user", Content: "Ereignis 1"},
		{Role: "assistant", ToolCalls: []ToolCall{{ID: "call_1", Name: "say", Arguments: `{"text":"Hallo"}`}}},
		{Role: "tool", ToolCallID: "call_1", Name: "say", Content: "gesagt"},
		{Role: "user", Content: "Ereignis 2"},
	}
}

func TestOpenAIKompatibelProtokoll(t *testing.T) {
	var pfad, auth, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		pfad = r.URL.Path
		auth = r.Header.Get("Authorization")
		body = string(b)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"model":"test-model","choices":[{"message":{"role":"assistant","content":"Hallo","tool_calls":[{"id":"call_7","type":"function","function":{"name":"say","arguments":"{\"text\":\"Hallo\"}"}}]}}],"usage":{"prompt_tokens":11,"completion_tokens":4}}`)
	}))
	defer srv.Close()
	m, err := New(Settings{Preset: "custom", BaseURL: srv.URL + "/v1", APIKey: "sk-frei", Model: "test-model", HTTPClient: srv.Client()})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	req := testRequest()
	req.Messages = verlaufFuerProtokoll()
	resp, err := m.Chat(context.Background(), req)
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if pfad != "/v1/chat/completions" || auth != "Bearer sk-frei" {
		t.Fatalf("Pfad/Header falsch: %s %q", pfad, auth)
	}
	var anf struct {
		Model       string   `json:"model"`
		Temperature *float64 `json:"temperature"`
		MaxTokens   int      `json:"max_tokens"`
		Messages    []struct {
			Role       string `json:"role"`
			Content    any    `json:"content"`
			ToolCallID string `json:"tool_call_id"`
			ToolCalls  []any  `json:"tool_calls"`
		} `json:"messages"`
		Tools []struct {
			Type     string `json:"type"`
			Function struct {
				Name string `json:"name"`
			} `json:"function"`
		} `json:"tools"`
	}
	if err := json.Unmarshal([]byte(body), &anf); err != nil {
		t.Fatalf("OpenAI-Body kein JSON: %v", err)
	}
	if anf.Model != "test-model" || anf.MaxTokens != 800 || anf.Temperature == nil || *anf.Temperature != 0.2 {
		t.Fatalf("Parameter falsch: %+v", anf)
	}
	if len(anf.Messages) != 5 || anf.Messages[0].Role != "system" || anf.Messages[2].Role != "assistant" || len(anf.Messages[2].ToolCalls) != 1 {
		t.Fatalf("Nachrichten falsch: %+v", anf.Messages)
	}
	if anf.Messages[3].Role != "tool" || anf.Messages[3].ToolCallID != "call_1" {
		t.Fatalf("Tool-Ergebnis falsch: %+v", anf.Messages[3])
	}
	if len(anf.Tools) != 1 || anf.Tools[0].Type != "function" || anf.Tools[0].Function.Name != "say" {
		t.Fatalf("Tools falsch: %+v", anf.Tools)
	}
	if resp.Text != "Hallo" || len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Arguments != `{"text":"Hallo"}` {
		t.Fatalf("Antwort falsch: %+v", resp)
	}
}
