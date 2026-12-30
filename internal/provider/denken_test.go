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

func denkDienst(t *testing.T, antworten ...string) (string, *[]map[string]any, *[]http.Header) {
	t.Helper()
	var bodies []map[string]any
	var koepfe []http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		bodies, koepfe = append(bodies, b), append(koepfe, r.Header.Clone())
		a := antworten[min(len(bodies), len(antworten))-1]
		if strings.HasPrefix(a, `{"error"`) {
			w.WriteHeader(http.StatusBadRequest)
		}
		_, _ = io.WriteString(w, a)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, &bodies, &koepfe
}

const oaAufruf = `{"choices":[{"message":{"content":"","reasoning_content":"erst schauen","tool_calls":[{"id":"a","type":"function","function":{"name":"state","arguments":"{}"}}]}}]}`

func denkAnfrage(m ...Message) Request {
	return Request{Messages: append([]Message{{Role: "user", Content: "los"}}, m...), Tools: []ToolDef{{Name: "state"}}, MaxTokens: 1500, Denken: true}
}

func TestDeepSeekDenktUndBekommtDenktextZurueck(t *testing.T) {
	url, b, _ := denkDienst(t, oaAufruf)
	c := &openAIClient{presetID: "deepseek", baseURL: url, model: "deepseek-flash", maxTokensFeld: "max_tokens", hc: http.DefaultClient}
	a, err := c.Chat(context.Background(), denkAnfrage())
	if err != nil || a.Spur == nil || a.OhneDenken {
		t.Fatalf("%+v %v", a, err)
	}
	if (*b)[0]["thinking"] != nil || (*b)[0]["max_tokens"] != float64(denkMaxTokens) {
		t.Errorf("Denken gebremst: %v", (*b)[0])
	}
	_, err = c.Chat(context.Background(), denkAnfrage(Message{Role: "assistant", ToolCalls: a.ToolCalls, Spur: a.Spur},
		Message{Role: "tool", ToolCallID: "a", Content: "{}"}, Message{Role: "assistant", Content: "ohne Denken entstanden"}, Message{Role: "user", Content: "weiter"}))
	if err != nil {
		t.Fatal(err)
	}
	msgs := (*b)[1]["messages"].([]any)
	if msgs[1].(map[string]any)["reasoning_content"] != "erst schauen" {
		t.Errorf("Denktext fehlt: %v", msgs[1])
	}
	if s, da := msgs[3].(map[string]any)["reasoning_content"]; !da || s != "" {
		t.Errorf("leeres Feld fehlt: %v", msgs[3])
	}
}

// Lehnt der Dienst ab, geht es wie beim Sparen weiter statt gar nicht.
func TestDenkenAbgelehnt(t *testing.T) {
	url, b, _ := denkDienst(t, `{"error":{"message":"nein"}}`, oaAufruf)
	c := &openAIClient{presetID: "deepseek", baseURL: url, model: "deepseek-flash", maxTokensFeld: "max_tokens", hc: http.DefaultClient}
	for i := 0; i < 2; i++ {
		a, err := c.Chat(context.Background(), denkAnfrage())
		if err != nil || !a.OhneDenken {
			t.Fatalf("%+v %v", a, err)
		}
	}
	if len(*b) != 3 || (*b)[2]["thinking"] == nil || (*b)[2]["max_tokens"] != float64(1500) {
		t.Errorf("%d Anfragen, letzte %v", len(*b), (*b)[len(*b)-1])
	}
}

// Wer spart, denkt weiter kurz.
func TestSparenDenktNicht(t *testing.T) {
	url, b, _ := denkDienst(t, oaAufruf)
	c := &openAIClient{presetID: "opencode", baseURL: url, model: "deepseek-v4.1-flash", maxTokensFeld: "max_tokens", hc: http.DefaultClient}
	r := denkAnfrage()
	r.Denken = false
	if _, err := c.Chat(context.Background(), r); err != nil || (*b)[0]["thinking"] == nil {
		t.Errorf("%v %v", err, (*b)[0])
	}
}
