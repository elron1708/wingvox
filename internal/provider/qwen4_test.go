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

func TestQwen4Anfrage(t *testing.T) {
	var roh string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		roh = string(b)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"ja"}}]}`)
	}))
	defer srv.Close()
	c := NewQwen4Client(srv.URL+"/v1", "x")
	frage := func(r Request) string {
		r.Messages = []Message{{Role: "user", Content: "na?"}}
		if a, err := c.Chat(context.Background(), r); err != nil || a.Text != "ja" {
			t.Fatal(a, err)
		}
		return roh
	}
	if s := frage(Request{Denken: true}); strings.Contains(s, "enable_thinking") || !strings.Contains(s, `"temperature":0.1`) || !strings.Contains(s, `"max_tokens":3000`) {
		t.Error("frei:", s)
	}
	if s := frage(Request{Format: json.RawMessage(`{"type":"object"}`), MaxTokens: 90, Eindeutig: true}); !strings.Contains(s, `"enable_thinking":false,"reasoning_effort":"off"`) || !strings.Contains(s, `"schema":{"type":"object"}`) || !strings.Contains(s, `"max_tokens":90`) {
		t.Error("gefuehrt:", s)
	}
	if s := frage(Request{Format: json.RawMessage(`{"type":"object"}`), MaxTokens: 90}); strings.Contains(s, "enable_thinking") || !strings.Contains(s, `"max_tokens":590`) {
		t.Error("Figur:", s)
	}
}
