package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
)

// frage schickt eine Anfrage an einen nachgestellten Dienst und liefert den Body.
func frage(t *testing.T, dienst, modell string, req Request) map[string]any {
	t.Helper()
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		io.WriteString(w, `{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}]}`)
	}))
	defer srv.Close()
	if _, err := openAIChat(context.Background(), srv.Client(), srv.URL, nil, modell, "max_tokens", dienst, dienst, req); err != nil {
		t.Fatal(err)
	}
	return body
}

func TestDenkenJeDienst(t *testing.T) {
	aus := map[string]any{"type": "disabled"}
	for _, f := range []struct {
		dienst, modell, feld string
		soll                 any
	}{
		{"openai", "gpt-6-luna", "reasoning_effort", "none"},
		{"opencode", "gpt-6-luna", "reasoning_effort", "none"},
		{"opencode", "deepseek-v4.1-flash", "thinking", aus},
		{"deepseek", "deepseek-flash", "thinking", aus},
		{"nvidia", "qwen/qwen4-35b-a3b", "chat_template_kwargs", map[string]any{"enable_thinking": false}},
		{"nvidia", "z-ai/glm-5.3-flash", "reasoning_effort", "low"},
		{"groq", "openai/gpt-oss-120b", "reasoning_effort", "low"},
		{"groq", "qwen/qwen3.8-27b", "reasoning_effort", "none"},
		{"custom", "irgendwas", "reasoning_effort", nil},
		{"mistral", "mistral-small-latest", "reasoning_effort", nil},
	} {
		ist, _ := json.Marshal(frage(t, f.dienst, f.modell, testRequest())[f.feld])
		soll, _ := json.Marshal(f.soll)
		if string(ist) != string(soll) {
			t.Errorf("%s/%s: %s = %s, erwartet %s", f.dienst, f.modell, f.feld, ist, soll)
		}
	}
}

func TestMistralKennungenUndReihenfolge(t *testing.T) {
	req := testRequest()
	req.Messages = []Message{
		{Role: "user", Content: "Hallo"},
		{Role: "assistant", ToolCalls: []ToolCall{{ID: "call_abc-123456789", Name: "say", Arguments: "{}"}}},
		{Role: "tool", ToolCallID: "call_abc-123456789", Name: "say", Content: "ok"},
		{Role: "user", Content: "Weiter"},
	}
	body := frage(t, "mistral", "mistral-small-latest", req)
	var aufruf, ergebnis, vorher string
	for _, roh := range body["messages"].([]any) {
		m := roh.(map[string]any)
		rolle, _ := m["role"].(string)
		if rolle == "user" && vorher == "tool" {
			t.Fatal("user direkt nach tool")
		}
		if a, ok := m["tool_calls"].([]any); ok {
			aufruf, _ = a[0].(map[string]any)["id"].(string)
		}
		if rolle == "tool" {
			ergebnis, _ = m["tool_call_id"].(string)
		}
		vorher = rolle
	}
	if aufruf != ergebnis || !regexp.MustCompile(`^[a-zA-Z0-9]{9}$`).MatchString(aufruf) {
		t.Fatalf("Kennungen passen nicht: %q %q", aufruf, ergebnis)
	}
	if req.Messages[1].ToolCalls[0].ID != "call_abc-123456789" {
		t.Fatal("Verlauf wurde veraendert")
	}
}

// Lehnt ein Dienst die Denk-Einstellung ab, kostet das nur einmal einen
// zweiten Versuch und nicht bei jeder Anfrage.
func TestAblehnungWirdGemerkt(t *testing.T) {
	aufrufe := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		aufrufe++
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["reasoning_effort"] != nil {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":{"message":"reasoning_effort"}}`)
			return
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}]}`)
	}))
	defer srv.Close()
	for i := 0; i < 5; i++ {
		if _, err := openAIChat(context.Background(), srv.Client(), srv.URL, nil, "m", "max_tokens", "Groq", "groq", testRequest()); err != nil {
			t.Fatal(err)
		}
	}
	if aufrufe != 6 {
		t.Fatalf("%d Aufrufe fuer 5 Anfragen, erwartet 6", aufrufe)
	}
}

func TestGeminiDenkStufe(t *testing.T) {
	for modell, soll := range map[string]string{"gemini-3.8-flash": "low", "gemini-4-argon": "low", "gemini-3.6-flash": "minimal", "gemini-3.5-flash-lite": "minimal"} {
		if d := denkStufe(modell); d == nil || d.ThinkingLevel != soll || d.ThinkingBudget != nil {
			t.Errorf("%s: %+v", modell, d)
		}
	}
	if d := denkStufe("gemini-2.5-flash"); d == nil || d.ThinkingBudget == nil || d.ThinkingLevel != "" {
		t.Errorf("2.5: %+v", d)
	}
}
