package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func testSchema() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]}`)
}

func testRequest() Request {
	return Request{
		System:      "System",
		Messages:    []Message{{Role: "user", Content: "Hallo"}},
		Tools:       []ToolDef{{Name: "say", Description: "Sagt etwas", Schema: testSchema()}},
		Temperature: StandardTemperatur,
		MaxTokens:   StandardMaxTokens,
	}
}

func TestOpenRouterFilter(t *testing.T) {
	roh := []byte(`{"data":[
		{"id":"bezahlt/teuer","name":"Teuer","pricing":{"prompt":"0.000001","completion":"0.000002"},"supported_parameters":["tools"]},
		{"id":"bezahlt/halb","name":"Halb","pricing":{"prompt":"0","completion":"0.000001"},"supported_parameters":["tools"]},
		{"id":"frei/b:free","name":"Frei B","pricing":{"prompt":"0","completion":"0"},"supported_parameters":["tools"],"architecture":{"input_modalities":["text","image"]}},
		{"id":"frei/a:free","name":"Frei A","pricing":{"prompt":"0","completion":"0"},"supported_parameters":["tools","temperature"],"architecture":{"modality":"text+image->text"}},
		{"id":"frei/ohne:free","name":"Ohne Tools","pricing":{"prompt":"0","completion":"0"},"supported_parameters":["temperature"],"architecture":{"input_modalities":["text","image"]}},
		{"id":"frei/text:free","name":"Nur Text","pricing":{"prompt":"0","completion":"0"},"supported_parameters":["tools"],"architecture":{"input_modalities":["text"]}},
		{"id":"frei/bild:free","name":"Bild","pricing":{"prompt":"0","completion":"0"},"supported_parameters":["tools"],"architecture":{"output_modalities":["image"]}}
	]}`)
	modelle, err := ParseOpenRouterModelle(roh)
	if err != nil {
		t.Fatal(err)
	}
	if len(modelle) != 7 {
		t.Fatalf("7 Rohmodelle erwartet, kamen %d", len(modelle))
	}
	frei := FiltereFreieModelle(modelle)
	if len(frei) != 3 {
		t.Fatalf("3 freie Chat-Modelle erwartet, kamen %d: %+v", len(frei), frei)
	}
	// Tool-faehige zuerst, dann stabile alphabetische Reihenfolge.
	erwartet := []string{"frei/a:free", "frei/b:free", "frei/ohne:free"}
	for i, id := range erwartet {
		if frei[i].ID != id {
			t.Fatalf("Position %d: %s statt %s (Liste: %+v)", i, frei[i].ID, id, frei)
		}
		if !frei[i].Free {
			t.Fatalf("%s muss als kostenlos markiert sein", id)
		}
	}
	if !frei[0].SupportsTools || !frei[1].SupportsTools || frei[2].SupportsTools {
		t.Fatalf("Tool-Kennzeichnung falsch: %+v", frei)
	}
	for _, m := range frei {
		if strings.Contains(m.ID, "bezahlt") || strings.Contains(m.ID, "bild") || strings.Contains(m.ID, "text") {
			t.Fatalf("gesperrtes Modell durchgerutscht: %s", m.ID)
		}
	}
}

func TestOpenRouterRequestGebuehrAuchOhneTokenPreise(t *testing.T) {
	mitGebuehr := OpenRouterModell{ID: "frei/mit-gebuehr:free"}
	mitGebuehr.Pricing.Request = json.RawMessage(`"0.0001"`)
	if IstFreiesChatModell(mitGebuehr) {
		t.Fatalf("Modell mit Anfrage-Gebuehr darf ohne Token-Preise nicht als frei gelten")
	}
	ohneGebuehr := OpenRouterModell{ID: "frei/ohne-gebuehr:free"}
	ohneGebuehr.Pricing.Request = json.RawMessage(`"0"`)
	if !IstFreiesChatModell(ohneGebuehr) {
		t.Fatalf(":free-Modell ohne Gebuehr muss frei sein")
	}
}

func TestOpenRouterWechselUndHarteRegel(t *testing.T) {
	var mu sync.Mutex
	var pfade []string
	var bodies []string
	var auths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		pfade = append(pfade, r.URL.Path)
		bodies = append(bodies, string(body))
		auths = append(auths, r.Header.Get("Authorization"))
		mu.Unlock()
		switch r.URL.Path {
		case "/models":
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"data":[
				{"id":"bezahlt/teuer","pricing":{"prompt":"0.000001","completion":"0.000002"},"supported_parameters":["tools"]},
				{"id":"frei/eins:free","name":"Eins","pricing":{"prompt":"0","completion":"0"},"supported_parameters":["tools"],"architecture":{"input_modalities":["text","image"]}},
				{"id":"frei/zwei:free","name":"Zwei","pricing":{"prompt":"0","completion":"0"},"supported_parameters":["tools"],"architecture":{"input_modalities":["text","image"]}}
			]}`)
		case "/chat/completions":
			var anf struct {
				Model string `json:"model"`
			}
			_ = json.Unmarshal(body, &anf)
			if anf.Model == "frei/eins:free" {
				w.WriteHeader(http.StatusTooManyRequests)
				io.WriteString(w, `{"error":{"message":"rate limit reached"}}`)
				return
			}
			if anf.Model == "frei/zwei:free" {
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, `{"model":"frei/zwei:free","choices":[{"message":{"role":"assistant","content":null,"tool_calls":[{"id":"call_1","type":"function","function":{"name":"say","arguments":"{\"text\":\"Hallo\"}"}}]}}],"usage":{"prompt_tokens":10,"completion_tokens":5}}`)
				return
			}
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":{"message":"unerwartetes Modell"}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var logMu sync.Mutex
	var logs []string
	c := newOpenRouterClient(srv.URL, "sk-or-test", srv.Client(), func(s string) {
		logMu.Lock()
		logs = append(logs, s)
		logMu.Unlock()
	})
	resp, err := c.Chat(context.Background(), testRequest())
	if err != nil {
		t.Fatalf("Chat fehlgeschlagen: %v", err)
	}
	if len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "say" {
		t.Fatalf("Antwort falsch: %+v", resp)
	}
	mu.Lock()
	defer mu.Unlock()
	// Erst /models, dann genau zwei Chat-Aufrufe: eins (429), zwei (ok).
	var chatModelle []string
	for i, p := range pfade {
		if p == "/chat/completions" {
			var a struct {
				Model string `json:"model"`
			}
			_ = json.Unmarshal([]byte(bodies[i]), &a)
			chatModelle = append(chatModelle, a.Model)
		}
		if p == "/chat/completions" && auths[i] != "Bearer sk-or-test" {
			t.Fatalf("Authorization fehlt: %q", auths[i])
		}
	}
	if len(chatModelle) != 2 || chatModelle[0] != "frei/eins:free" || chatModelle[1] != "frei/zwei:free" {
		t.Fatalf("Modellfolge falsch: %v (Pfade %v)", chatModelle, pfade)
	}
	for _, m := range chatModelle {
		if strings.Contains(m, "bezahlt") {
			t.Fatalf("kostenpflichtiges Modell wurde benutzt: %s", m)
		}
	}
	if c.ActiveModel() != "frei/zwei:free" {
		t.Fatalf("aktives Modell nach Wechsel: %s", c.ActiveModel())
	}
	logMu.Lock()
	defer logMu.Unlock()
	if len(logs) != 1 || !strings.Contains(logs[0], "frei/eins:free") || !strings.Contains(logs[0], "frei/zwei:free") {
		t.Fatalf("Wechsel nicht im Protokoll: %v", logs)
	}
	if !strings.Contains(bodies[1], "max_tokens") || !strings.Contains(bodies[1], "temperature") {
		t.Fatalf("Spar-Parameter fehlen: %s", bodies[1])
	}
}

func TestOpenRouterNurBezahlteModelle(t *testing.T) {
	var posts int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			io.WriteString(w, `{"data":[{"id":"bezahlt/teuer","pricing":{"prompt":"0.000001","completion":"0.000002"},"supported_parameters":["tools"]}]}`)
			return
		}
		posts++
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	c := newOpenRouterClient(srv.URL, "sk-or-test", srv.Client(), nil)
	_, err := c.Chat(context.Background(), testRequest())
	if err == nil {
		t.Fatal("Fehler erwartet, wenn nur bezahlte Modelle verfuegbar sind")
	}
	if posts != 0 {
		t.Fatalf("es darf kein Chat-Aufruf passieren, kamen %d", posts)
	}
}

func TestRequireTools(t *testing.T) {
	raw, err := ParseOpenRouterModelle([]byte(`{"data":[{"id":"a:free","pricing":{"prompt":"0","completion":"0"},"supported_parameters":["temperature"],"architecture":{"input_modalities":["text","image"]}}]}`))
	c := &OpenRouterClient{roh: raw}
	if err != nil || len(c.kandidaten(false)) != 1 || len(c.kandidaten(true)) != 0 {
		t.Fatal(err)
	}
}

func TestNvidiaFallback(t *testing.T) {
	var tried []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		tried = append(tried, req.Model)
		w.Header().Set("Content-Type", "application/json")
		if req.Model == "model-a" {
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, `{"error":{"message":"Function not found"}}`)
			return
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}]}`)
	}))
	defer srv.Close()

	c := &openAIClient{
		presetID:     "nvidia",
		anbieterName: "NVIDIA NIM",
		baseURL:      srv.URL,
		apiKey:       "nvapi-test",
		model:        "model-a",
		alternativen: []string{"model-b"},
		hc:           srv.Client(),
	}
	resp, err := c.Chat(context.Background(), testRequest())
	if err != nil || resp == nil || resp.Text != "ok" {
		t.Fatalf("expected fallback to succeed, got resp=%v err=%v", resp, err)
	}
	if c.ActiveModel() != "model-b" || len(tried) != 2 {
		t.Fatalf("unexpected fallback state: model=%s tried=%v", c.ActiveModel(), tried)
	}
}

func TestOpenRouterReasoningFallback(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			if body["reasoning"] == nil {
				t.Fatalf("expected reasoning on first call")
			}
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":{"message":"unknown field reasoning"}}`)
			return
		}
		if body["reasoning"] != nil {
			t.Fatalf("expected reasoning to be omitted on retry")
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}]}`)
	}))
	defer srv.Close()

	resp, err := openAIChat(context.Background(), srv.Client(), srv.URL, map[string]string{}, "test/free", "max_tokens", "OpenRouter", "openrouter", testRequest())
	if err != nil || resp == nil || resp.Text != "ok" || calls != 2 {
		t.Fatalf("unexpected result: resp=%v err=%v calls=%d", resp, err, calls)
	}
}

func TestGeminiFlashThinkingFallback(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		gen, _ := body["generationConfig"].(map[string]any)
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			if gen == nil || gen["thinkingConfig"] == nil {
				t.Fatalf("expected thinkingConfig on first call")
			}
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":{"message":"unknown field thinkingConfig"}}`)
			return
		}
		if gen != nil && gen["thinkingConfig"] != nil {
			t.Fatalf("expected thinkingConfig to be omitted on retry")
		}
		io.WriteString(w, `{"candidates":[{"content":{"parts":[{"text":"ok"}]}}]}`)
	}))
	defer srv.Close()

	c := &geminiClient{
		baseURL:      srv.URL,
		apiKey:       "test-key",
		model:        "gemini-3.8-flash",
		hc:           srv.Client(),
		anbieterName: "Gemini",
	}
	resp, err := c.Chat(context.Background(), testRequest())
	if err != nil || resp == nil || resp.Text != "ok" || calls != 2 {
		t.Fatalf("unexpected result: resp=%v err=%v calls=%d", resp, err, calls)
	}
}

func TestGroqReasoningEffortFallback(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			if body["reasoning_effort"] != "low" {
				t.Fatalf("expected reasoning_effort=low on first call, got %v", body["reasoning_effort"])
			}
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":{"message":"unknown field reasoning_effort"}}`)
			return
		}
		if body["reasoning_effort"] != nil {
			t.Fatalf("expected reasoning_effort to be omitted on retry")
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}]}`)
	}))
	defer srv.Close()

	resp, err := openAIChat(context.Background(), srv.Client(), srv.URL, map[string]string{}, "openai/gpt-oss-120b", "max_tokens", "Groq", "groq", testRequest())
	if err != nil || resp == nil || resp.Text != "ok" || calls != 2 {
		t.Fatalf("unexpected result: resp=%v err=%v calls=%d", resp, err, calls)
	}
}

func TestCloudflareFactoryKeyParsing(t *testing.T) {
	if _, err := New(Settings{Preset: "cloudflare", APIKey: "nur-ein-token"}); err == nil {
		t.Fatalf("expected error when account ID is missing")
	}
	cm, err := New(Settings{Preset: "cloudflare", APIKey: "acc123:tok456"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	oc, ok := cm.(*openAIClient)
	if !ok {
		t.Fatalf("expected *openAIClient, got %T", cm)
	}
	if oc.baseURL != "https://api.cloudflare.com/client/v4/accounts/acc123/ai/v1" {
		t.Fatalf("unexpected baseURL: %q", oc.baseURL)
	}
	if oc.apiKey != "tok456" {
		t.Fatalf("unexpected apiKey: %q", oc.apiKey)
	}
}
