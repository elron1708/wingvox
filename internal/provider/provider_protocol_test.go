package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestAnthropicProtokoll(t *testing.T) {
	var pfad, key, version, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		pfad = r.URL.Path
		key = r.Header.Get("x-api-key")
		version = r.Header.Get("anthropic-version")
		body = string(b)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-4-6","content":[{"type":"text","text":"Ich sage Hallo."},{"type":"tool_use","id":"toolu_9","name":"say","input":{"text":"Hallo"}}],"stop_reason":"tool_use","usage":{"input_tokens":4,"cache_read_input_tokens":8,"output_tokens":7}}`)
	}))
	defer srv.Close()
	c := &anthropicClient{baseURL: srv.URL, apiKey: "sk-ant-test", model: "claude-sonnet-4-6", hc: srv.Client(), anbieterName: "Anthropic"}
	req := testRequest()
	req.Messages = verlaufFuerProtokoll()
	req.Fertig = len(req.Messages) - 1
	resp, err := c.Chat(context.Background(), req)
	if err != nil {
		t.Fatalf("Anthropic Chat: %v", err)
	}
	if pfad != "/v1/messages" || key != "sk-ant-test" || version != anthropicVersion {
		t.Fatalf("Pfad/Header falsch: %s %q %q", pfad, key, version)
	}
	var anf struct {
		Model     string   `json:"model"`
		MaxTokens int      `json:"max_tokens"`
		Temp      *float64 `json:"temperature"`
		System    []struct {
			Type         string `json:"type"`
			Text         string `json:"text"`
			CacheControl *struct {
				Type string `json:"type"`
			} `json:"cache_control"`
		} `json:"system"`
		Tools []struct {
			Name         string          `json:"name"`
			Description  string          `json:"description"`
			InputSchema  json.RawMessage `json:"input_schema"`
			CacheControl *struct {
				Type string `json:"type"`
			} `json:"cache_control"`
		} `json:"tools"`
		Messages []struct {
			Role    string `json:"role"`
			Content []struct {
				Type      string          `json:"type"`
				Text      string          `json:"text"`
				ID        string          `json:"id"`
				Name      string          `json:"name"`
				Input     json.RawMessage `json:"input"`
				ToolUseID string          `json:"tool_use_id"`
				Content   string          `json:"content"`
				Cache     *struct {
					Type string `json:"type"`
				} `json:"cache_control"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(body), &anf); err != nil {
		t.Fatalf("Anthropic-Body kein JSON: %v", err)
	}
	if anf.Model != "claude-sonnet-4-6" || anf.MaxTokens != 800 || len(anf.System) == 0 || anf.System[0].Text == "" {
		t.Fatalf("Model/Token/System falsch: %+v", anf)
	}
	if anf.System[0].CacheControl == nil || anf.System[0].CacheControl.Type != "ephemeral" {
		t.Fatalf("System-Block ohne cache_control ephemeral: %+v", anf.System[0])
	}
	if anf.Tools[len(anf.Tools)-1].CacheControl == nil || anf.Tools[len(anf.Tools)-1].CacheControl.Type != "ephemeral" {
		t.Fatalf("Letzter Tool-Block ohne cache_control ephemeral: %+v", anf.Tools[len(anf.Tools)-1])
	}
	if anf.Temp != nil {
		t.Fatalf("API-Version 2026-10-21 lehnt temperature ab, gesendet: %v", *anf.Temp)
	}
	if len(anf.Tools) != 1 || anf.Tools[0].Name != "say" || len(anf.Tools[0].InputSchema) == 0 {
		t.Fatalf("Tools falsch: %+v", anf.Tools)
	}
	// Zwei aufeinanderfolgende user-Nachrichten muessen verschmolzen werden.
	if len(anf.Messages) != 3 || anf.Messages[0].Role != "user" || anf.Messages[1].Role != "assistant" || anf.Messages[2].Role != "user" {
		t.Fatalf("Rollenfolge falsch: %+v", anf.Messages)
	}
	if anf.Messages[1].Content[0].Type != "tool_use" || anf.Messages[1].Content[0].ID != "call_1" || anf.Messages[1].Content[0].Name != "say" {
		t.Fatalf("tool_use falsch: %+v", anf.Messages[1])
	}
	// Zwischengespeichert wird bis zum Ende des Verlaufs, der gleich bleibt, nicht die laufende Meldung.
	if b := anf.Messages[2].Content; b[0].Cache == nil || b[len(b)-1].Cache != nil {
		t.Fatalf("Cache-Bruchpunkt an der falschen Stelle: %+v", b)
	}
	if anf.Messages[2].Content[0].Type != "tool_result" || anf.Messages[2].Content[0].ToolUseID != "call_1" || anf.Messages[2].Content[1].Type != "text" {
		t.Fatalf("tool_result/text falsch: %+v", anf.Messages[2])
	}
	if resp.Text != "Ich sage Hallo." || len(resp.ToolCalls) != 1 || resp.ToolCalls[0].ID != "toolu_9" || resp.ToolCalls[0].Name != "say" {
		t.Fatalf("Antwort falsch: %+v", resp)
	}
	if resp.Usage.InputTokens != 12 || resp.Usage.CachedTokens != 8 || resp.Usage.OutputTokens != 7 {
		t.Fatalf("Usage falsch: %+v", resp.Usage)
	}
}

func TestGeminiProtokoll(t *testing.T) {
	var pfad, key, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		pfad = r.URL.Path
		key = r.Header.Get("x-goog-api-key")
		body = string(b)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"candidates":[{"content":{"role":"model","parts":[{"text":"Ich sage Hallo."},{"functionCall":{"name":"say","args":{"text":"Hallo"}}}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":20,"candidatesTokenCount":9},"modelVersion":"gemini-3.6-flash"}`)
	}))
	defer srv.Close()
	c := &geminiClient{baseURL: srv.URL + "/v1beta", apiKey: "gm-test", model: "gemini-3.6-flash", hc: srv.Client(), anbieterName: "Gemini"}
	req := testRequest()
	req.Messages = verlaufFuerProtokoll()
	resp, err := c.Chat(context.Background(), req)
	if err != nil {
		t.Fatalf("Gemini Chat: %v", err)
	}
	if !strings.HasSuffix(pfad, "/v1beta/models/gemini-3.6-flash:generateContent") || key != "gm-test" {
		t.Fatalf("Pfad/Header falsch: %s %q", pfad, key)
	}
	var anf struct {
		SystemInstruction *struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"systemInstruction"`
		Contents []struct {
			Role  string `json:"role"`
			Parts []struct {
				Text         string `json:"text"`
				FunctionCall *struct {
					Name string `json:"name"`
				} `json:"functionCall"`
				FunctionResponse *struct {
					Name     string         `json:"name"`
					Response map[string]any `json:"response"`
				} `json:"functionResponse"`
			} `json:"parts"`
		} `json:"contents"`
		Tools []struct {
			FunctionDeclarations []struct {
				Name       string          `json:"name"`
				Parameters json.RawMessage `json:"parameters"`
			} `json:"functionDeclarations"`
		} `json:"tools"`
		GenerationConfig struct {
			Temperature     *float64 `json:"temperature"`
			MaxOutputTokens int      `json:"maxOutputTokens"`
		} `json:"generationConfig"`
	}
	if err := json.Unmarshal([]byte(body), &anf); err != nil {
		t.Fatalf("Gemini-Body kein JSON: %v", err)
	}
	if anf.SystemInstruction == nil || len(anf.SystemInstruction.Parts) == 0 {
		t.Fatalf("systemInstruction fehlt")
	}
	if len(anf.Contents) != 3 || anf.Contents[0].Role != "user" || anf.Contents[1].Role != "model" || anf.Contents[2].Role != "user" {
		t.Fatalf("Rollenfolge falsch: %+v", anf.Contents)
	}
	if anf.Contents[1].Parts[0].FunctionCall == nil || anf.Contents[1].Parts[0].FunctionCall.Name != "say" {
		t.Fatalf("functionCall im Verlauf fehlt: %+v", anf.Contents[1])
	}
	if anf.Contents[2].Parts[0].FunctionResponse == nil || anf.Contents[2].Parts[0].FunctionResponse.Name != "say" {
		t.Fatalf("functionResponse fehlt: %+v", anf.Contents[2])
	}
	if len(anf.Tools) != 1 || len(anf.Tools[0].FunctionDeclarations) != 1 || anf.Tools[0].FunctionDeclarations[0].Name != "say" {
		t.Fatalf("functionDeclarations falsch: %+v", anf.Tools)
	}
	if anf.GenerationConfig.Temperature == nil || *anf.GenerationConfig.Temperature != 0.2 || anf.GenerationConfig.MaxOutputTokens < 1600 {
		t.Fatalf("generationConfig falsch: %+v", anf.GenerationConfig)
	}
	if resp.Text != "Ich sage Hallo." || len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "say" {
		t.Fatalf("Antwort falsch: %+v", resp)
	}
	if resp.ToolCalls[0].ID == "" {
		t.Fatalf("Funktionsaufruf braucht eine ID fuer den Verlauf")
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
