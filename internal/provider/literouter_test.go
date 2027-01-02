package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func lrTestClient(t *testing.T, key string, h http.HandlerFunc) *openAIClient {
	t.Helper()
	alt := lrPause
	lrPause = 30 * time.Millisecond
	t.Cleanup(func() { lrPause = alt })
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	return &openAIClient{presetID: literouter, anbieterName: "LiteRouter", baseURL: s.URL, apiKey: key, model: "a:free", alternativen: []string{"b:free"}, maxTokensFeld: "max_tokens", hc: s.Client()}
}

const lrGut = `{"choices":[{"message":{"content":"ok"}}]}`

func TestLiteRouterPasstInDieGrenzen(t *testing.T) {
	system := strings.Repeat("Eine Zeile der Anleitung.\n", 1300) + "LETZTE REGEL"
	msgs := []Message{{Role: "user", Content: "ALTES " + strings.Repeat("x", 9000)}}
	for range 20 {
		msgs = append(msgs, Message{Role: "assistant", ToolCalls: []ToolCall{{ID: "1", Name: "act", Arguments: `{"do":"call"}`}}}, Message{Role: "tool", ToolCallID: "1", Name: "act", Content: "gut"})
	}
	msgs = append(msgs, Message{Role: "user", Content: "NEUES"})
	r := fuerLiteRouter(Request{System: system, Messages: msgs, Tools: []ToolDef{{Name: "act"}}})
	if len(r.System) > lrAnweisung || len(r.Messages) != 1 || len(r.System)+len(r.Messages[0].Content) > lrEingabe || len(r.Tools) != 1 {
		t.Fatalf("passt nicht: %d, %d Nachrichten, %d", len(r.System), len(r.Messages), len(r.Messages[0].Content))
	}
	text := r.Messages[0].Content
	for _, muss := range []string{"LETZTE REGEL", "SPIEL: NEUES", "DU hast act aufgerufen", "ERGEBNIS act: gut"} {
		if !strings.Contains(text, muss) {
			t.Errorf("fehlt: %s", muss)
		}
	}
	if strings.Count(text, "x") > 5000 || !strings.Contains(text, "ALTES") {
		t.Error("der aelteste Teil soll gekuerzt stehen bleiben")
	}
	if n := strings.Count(r.System+text, "Eine Zeile der Anleitung."); n != 1300 {
		t.Errorf("Anleitung unvollstaendig: %d Zeilen", n)
	}
	kurz := Request{System: "kurz", Messages: []Message{{Role: "user", Content: "hallo"}}}
	if k := fuerLiteRouter(kurz); k.System != "kurz" || k.Messages[0].Content != "hallo" {
		t.Error("eine kurze Anfrage soll bleiben, wie sie ist")
	}
}

func TestLiteRouterNurEineAnfrageZugleichMitPause(t *testing.T) {
	var offen, zuviel, n atomic.Int32
	c := lrTestClient(t, "k-tor", func(w http.ResponseWriter, _ *http.Request) {
		if offen.Add(1) > 1 {
			zuviel.Add(1)
		}
		time.Sleep(10 * time.Millisecond)
		n.Add(1)
		offen.Add(-1)
		io.WriteString(w, lrGut)
	})
	start, fertig := time.Now(), make(chan error, 3)
	for range 3 {
		go func() {
			_, err := c.Chat(context.Background(), Request{Messages: []Message{{Role: "user", Content: "x"}}})
			fertig <- err
		}()
	}
	for range 3 {
		if err := <-fertig; err != nil {
			t.Fatal(err)
		}
	}
	if zuviel.Load() > 0 || n.Load() != 3 || time.Since(start) < 60*time.Millisecond {
		t.Fatalf("zugleich %d, Anfragen %d, Dauer %s", zuviel.Load(), n.Load(), time.Since(start))
	}
}

func TestLiteRouterWechseltDasModell(t *testing.T) {
	var gefragt []string
	c := lrTestClient(t, "k-wechsel", func(w http.ResponseWriter, r *http.Request) {
		var a struct{ Model string }
		json.NewDecoder(r.Body).Decode(&a)
		gefragt = append(gefragt, a.Model)
		if a.Model == "a:free" {
			w.WriteHeader(403)
			io.WriteString(w, `{"error":{"message":"Daily free credits exhausted"}}`)
			return
		}
		io.WriteString(w, lrGut)
	})
	for range 2 {
		if _, err := c.Chat(context.Background(), Request{Messages: []Message{{Role: "user", Content: "x"}}}); err != nil {
			t.Fatal(err)
		}
	}
	if s := strings.Join(gefragt, " "); s != "a:free b:free b:free" {
		t.Fatal(s)
	}
}

func TestLiteRouterUnbestaetigtesKontoWirdGemeldet(t *testing.T) {
	n := 0
	c := lrTestClient(t, "k-verif", func(w http.ResponseWriter, _ *http.Request) {
		n++
		w.WriteHeader(403)
		io.WriteString(w, `{"error":{"message":"Email verification required"}}`)
	})
	if _, err := c.Chat(context.Background(), Request{Messages: []Message{{Role: "user", Content: "x"}}}); err == nil || n != 1 {
		t.Fatal(err, n)
	}
}
