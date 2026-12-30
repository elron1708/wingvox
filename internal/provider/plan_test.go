package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBoltFuelltWerkzeugformAus(t *testing.T) {
	var gesendet struct {
		Tools    []any
		Format   json.RawMessage
		Messages []struct{ Role, Content string }
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gesendet)
		b, _ := json.Marshal(map[string]any{"message": map[string]any{"content": `{"calls":[{"tool":"order","args":{"order":"follow","ship":7}},{"tool":"say","args":{"text":"Magpie kommt."}}]}`}})
		_, _ = w.Write(b)
	}))
	defer ts.Close()
	c := NewOllamaClient("", "wingvox-nemotron-bolt:e4b", false, nil)
	c.baseURL = ts.URL
	antwort, err := c.Chat(context.Background(), Request{
		System: "Du bist Nova.",
		Messages: []Message{
			{Role: "user", Content: "Wo ist Magpie?"},
			{Role: "assistant", ToolCalls: []ToolCall{{ID: "1", Name: "state", Arguments: "{}"}}},
			{Role: "tool", Name: "state", ToolCallID: "1", Content: "Quelinos"},
			{Role: "user", Content: "Magpie, folge mir"},
		},
		Tools: []ToolDef{{Name: "order", Schema: json.RawMessage(`{"type":"object"}`)}, {Name: "say"}, {Name: "state"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(antwort.ToolCalls) != 2 || antwort.ToolCalls[0].Name != "order" || antwort.Text != "" ||
		antwort.ToolCalls[1].Arguments != `{"text":"Magpie kommt."}` {
		t.Fatalf("Aufrufe: %+v, Text %q", antwort.ToolCalls, antwort.Text)
	}
	if len(gesendet.Tools) != 0 || !strings.Contains(string(gesendet.Format), `"enum":["order"]`) {
		t.Errorf("Form fehlt: tools %v format %s", gesendet.Tools, gesendet.Format)
	}
	m := gesendet.Messages
	if len(m) != 4 || !strings.Contains(m[0].Content, "- order:") || !strings.Contains(m[2].Content, `"tool":"state"`) || !strings.HasPrefix(m[3].Content, "Result of state: Quelinos\nMagpie") {
		t.Errorf("Verlauf: %+v", m)
	}
}
