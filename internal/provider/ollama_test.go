package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestOllamaAnfrageWerteUndFormat(t *testing.T) {
	var body map[string]any
	var entladen map[string]any
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/chat":
			_ = json.NewDecoder(r.Body).Decode(&body)
			_, _ = w.Write([]byte(`{"model":"qwen3.5:4b-q4_K_M","message":{"role":"assistant","content":"{\"tool\":\"say\",\"arguments\":{\"text\":\"Hallo\"}}"},"done_reason":"stop"}`))
		case "/api/generate":
			entladen = map[string]any{}
			_ = json.NewDecoder(r.Body).Decode(&entladen)
			_, _ = w.Write([]byte(`{"done":true}`))
		}
	}))
	defer ts.Close()

	c := NewOllamaClient(ts.URL, "qwen3.5:4b-q4_K_M", true, ts.Client())
	resp, err := c.Chat(context.Background(), Request{
		System:   "System fest",
		Messages: []Message{{Role: "user", Content: "Ereignis"}},
		Tools: []ToolDef{{
			Name:        "say",
			Description: "sagt etwas",
			Schema:      json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}}}`),
		}},
		MaxTokens:   2000,
		Temperature: 0.7,
	})
	if err != nil {
		t.Fatal(err)
	}
	opts := body["options"].(map[string]any)
	if opts["num_ctx"].(float64) != OllamaNumCtxCPU || opts["num_predict"].(float64) != OllamaNumPredict ||
		opts["temperature"].(float64) != OllamaTemperatur || opts["presence_penalty"].(float64) != OllamaPresencePen {
		t.Fatalf("feste Anfragewerte falsch: %v", opts)
	}
	if opts["num_gpu"].(float64) != 0 {
		t.Fatalf("leise: num_gpu nicht 0: %v", opts)
	}
	if opts["num_batch"].(float64) != OllamaNumBatch {
		t.Fatalf("num_batch fehlt, Ollama laedt dann neu: %v", opts)
	}
	if body["think"] != false || body["keep_alive"] != "30m" || body["stream"] != false {
		t.Fatalf("think/keep_alive/stream falsch: %v", body)
	}
	if _, ok := body["format"]; ok {
		t.Fatalf("format darf bei nativen Ollama-Tools nicht gesetzt sein: %v", body["format"])
	}
	if tools, ok := body["tools"].([]any); !ok || len(tools) != 1 {
		t.Fatalf("native tools fehlen: %v", body["tools"])
	}
	if len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "say" || resp.ToolCalls[0].Arguments != `{"text":"Hallo"}` {
		t.Fatalf("Tool-Aufruf nicht erkannt: %+v", resp.ToolCalls)
	}
	if err := c.Entlade(context.Background()); err != nil {
		t.Fatal(err)
	}
	if entladen["keep_alive"].(float64) != 0 || entladen["model"] != "qwen3.5:4b-q4_K_M" {
		t.Fatalf("Entladen falsch: %v", entladen)
	}

	// ausgewogen: kein num_gpu=0
	body = nil
	c2 := NewOllamaClient(ts.URL, "qwen3.5:4b-q4_K_M", false, ts.Client())
	if _, err := c2.Chat(context.Background(), Request{Messages: []Message{{Role: "user", Content: "Hi"}}}); err != nil {
		t.Fatal(err)
	}
	if _, hat := body["options"].(map[string]any)["num_gpu"]; hat {
		t.Fatalf("ausgewogen darf num_gpu nicht auf 0 setzen: %v", body["options"])
	}
}

func TestOllamaRettetAbgeschnittenesSay(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"model":"qwen3.5:4b-q4_K_M","message":{"role":"assistant","content":"{\"arguments\":{\"text\":\"Die Flotte läuft weiter.\"},\"tool"},"done_reason":"length"}`))
	}))
	defer ts.Close()

	c := NewOllamaClient(ts.URL, "qwen3.5:4b-q4_K_M", false, ts.Client())
	resp, err := c.Chat(context.Background(), Request{
		Messages: []Message{{Role: "user", Content: "Ereignis"}},
		Tools:    []ToolDef{{Name: "say", Description: "say"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "say" {
		t.Fatalf("abgeschnittenes say nicht gerettet: %+v (text=%q)", resp.ToolCalls, resp.Text)
	}
	if resp.ToolCalls[0].Arguments != `{"text":"Die Flotte läuft weiter."}` {
		t.Fatalf("unerwartete Argumente: %q", resp.ToolCalls[0].Arguments)
	}
}

func TestOllamaSemaphor(t *testing.T) {
	var mu sync.Mutex
	aktiv, maxAktiv := 0, 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		aktiv++
		if aktiv > maxAktiv {
			maxAktiv = aktiv
		}
		mu.Unlock()
		time.Sleep(40 * time.Millisecond)
		mu.Lock()
		aktiv--
		mu.Unlock()
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"ok"}}`))
	}))
	defer ts.Close()
	c := NewOllamaClient(ts.URL, "m", false, ts.Client())
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = c.Chat(context.Background(), Request{Messages: []Message{{Role: "user", Content: "Hi"}}})
		}()
	}
	wg.Wait()
	if maxAktiv != 1 {
		t.Fatalf("mehr als eine Anfrage gleichzeitig: %d", maxAktiv)
	}
}

func TestFabrikOllamaNutztEigenenPort(t *testing.T) {
	c, err := New(Settings{Preset: "ollama", Model: "qwen3.5:4b-q4_K_M", GrakaSchonen: "leise", BaseURL: "http://127.0.0.1:11434/v1"})
	if err != nil {
		t.Fatal(err)
	}
	oc, ok := c.(*OllamaClient)
	if !ok {
		t.Fatalf("kein OllamaClient: %T", c)
	}
	if oc.baseURL != "http://127.0.0.1:11435" || !oc.leise {
		t.Fatalf("Basis-URL/leise falsch: %s %v", oc.baseURL, oc.leise)
	}
}
