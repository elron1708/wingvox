package provider

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Gemini ueber den eigenen Endpunkt: Die Signatur aus extra_content muss beim
// naechsten Zug zurueck, aber nie zu einem anderen Dienst.
func TestEigenerEndpunktGibtZusatzZurueck(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"","tool_calls":[{"id":"a","type":"function","function":{"name":"say","arguments":"{}"},"extra_content":{"google":{"thought_signature":"SIG"}}}]}}]}`)
	}))
	defer srv.Close()
	frag := func(preset string, req Request) *Response {
		t.Helper()
		r, err := openAIChat(context.Background(), srv.Client(), srv.URL, nil, "m", "max_tokens", "X", preset, req)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := frag("custom", testRequest())
	req := testRequest()
	req.Messages = append(req.Messages, Message{Role: "assistant", ToolCalls: r.ToolCalls}, Message{Role: "tool", ToolCallID: "a", Name: "say", Content: "ok"})
	if frag("custom", req); !strings.Contains(body, `"thought_signature":"SIG"`) {
		t.Fatalf("Signatur fehlt: %s", body)
	}
	if frag("deepseek", req); strings.Contains(body, "extra_content") {
		t.Fatalf("Signatur an fremden Dienst geschickt: %s", body)
	}
}
