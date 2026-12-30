package provider

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// openAINachbau spielt Anmeldung, Erneuern und Responses-Schnittstelle nach.
type openAINachbau struct {
	*httptest.Server
	key                  *rsa.PrivateKey
	nonce, sub, rechte   string
	erneuert, abgemeldet atomic.Int32
	mu                   sync.Mutex
	anfragen             []map[string]any
	antwort              func(n int, w http.ResponseWriter)
	weg                  bool // Erneuerungsschluessel gilt nicht mehr
}

func b64(v any) string {
	b, _ := json.Marshal(v)
	return base64.RawURLEncoding.EncodeToString(b)
}

func (o *openAINachbau) ausweis(aud string) string {
	roh := b64(map[string]string{"alg": "RS256", "kid": "k1"}) + "." + b64(map[string]any{"iss": o.URL, "sub": o.sub, "aud": []string{aud}, "nonce": o.nonce, "exp": time.Now().Add(time.Hour).Unix(), "email": "wer@example.com"})
	h := sha256.Sum256([]byte(roh))
	s, _ := rsa.SignPKCS1v15(rand.Reader, o.key, crypto.SHA256, h[:])
	return roh + "." + base64.RawURLEncoding.EncodeToString(s)
}

func neuerNachbau(t *testing.T) (*openAINachbau, *chatGPTKonto) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	o := &openAINachbau{key: key, sub: "konto-1", rechte: "openid " + chatGPTRecht}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/jwks.json", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]string{"kid": "k1", "kty": "RSA",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())}}})
	})
	mux.HandleFunc("/api/accounts/oauth/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		n := o.erneuert.Add(1)
		if o.weg {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"invalid_grant"}`)
			return
		}
		out := map[string]any{"access_token": fmt.Sprintf("zugriff-%d", n), "refresh_token": fmt.Sprintf("neu-%d", n), "expires_in": 3600}
		if r.Form.Get("grant_type") == "authorization_code" {
			out["id_token"], out["scope"] = o.ausweis(r.Form.Get("client_id")), o.rechte
		} else if r.Form.Get("refresh_token") != fmt.Sprintf("neu-%d", n-1) {
			t.Errorf("alter Erneuerungsschluessel %q beim Aufruf %d", r.Form.Get("refresh_token"), n)
		}
		_ = json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("/api/accounts/oauth/revoke", func(http.ResponseWriter, *http.Request) { o.abgemeldet.Add(1) })
	mux.HandleFunc("/v1/models", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"models":[{"slug":"gpt-gross","visibility":"list"},{"slug":"gpt-geheim","visibility":"hide"},{"slug":"gpt-luna","visibility":"list"}]}`)
	})
	mux.HandleFunc("/v1/responses", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer zugriff-") {
			t.Errorf("Schluessel fehlt")
		}
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		o.mu.Lock()
		o.anfragen = append(o.anfragen, b)
		n := len(o.anfragen)
		o.mu.Unlock()
		o.antwort(n, w)
	})
	o.Server = httptest.NewServer(mux)
	t.Cleanup(o.Close)
	k := &chatGPTKonto{aussteller: o.URL, basis: o.URL + "/v1"}
	if err := k.lade(filepath.Join(t.TempDir(), "zugang.txt"), func(s string, zu bool) (string, error) {
		if zu {
			return "zu:" + base64.StdEncoding.EncodeToString([]byte(s)), nil
		}
		b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(s, "zu:"))
		return string(b), err
	}); err != nil {
		t.Fatal(err)
	}
	return o, k
}

func (o *openAINachbau) anmelden(t *testing.T, k *chatGPTKonto, kennung string) (url.Values, error) {
	t.Helper()
	a, err := k.neueAnmeldung("http://127.0.0.1:5123/anmeldung")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(a.URL())
	q := u.Query()
	o.nonce = q.Get("nonce")
	if !a.Passt(q.Get("state")) || a.Passt("falsch") {
		t.Fatal("state wird nicht geprueft")
	}
	return q, a.Einloesen(context.Background(), url.Values{"code": {"c"}, "client_id": {kennung}})
}

func strom(w io.Writer, ereignisse ...string) {
	for _, e := range ereignisse {
		_, _ = fmt.Fprintf(w, "event: x\ndata: %s\n\n", e)
	}
}

func TestChatGPTAnmeldung(t *testing.T) {
	o, k := neuerNachbau(t)
	q, err := o.anmelden(t, k, "oaiapp_1")
	if err != nil {
		t.Fatal(err)
	}
	if q.Get("client_id") != chatGPTErstanmelder || q.Get("agent_name_hint") != "Wingvox" || q.Get("redirect_uri") != "http://127.0.0.1:5123/anmeldung" || q.Get("code_challenge_method") != "S256" {
		t.Fatalf("Adresse: %v", q)
	}
	b, _ := os.ReadFile(k.pfad)
	if !strings.HasPrefix(string(b), "zu:") {
		t.Fatal("Zugang liegt offen in der Datei")
	}
	klar, _ := k.schutz(string(b), false)
	if strings.Contains(klar, "example.com") || !strings.Contains(klar, "neu-1") {
		t.Fatalf("gespeichert: %s", klar)
	}
	// Nach einem Neustart ist man noch angemeldet, und dieselbe Kennung gilt weiter.
	k2 := &chatGPTKonto{aussteller: o.URL, basis: k.basis}
	if err := k2.lade(k.pfad, k.schutz); err != nil || !k2.angemeldet() {
		t.Fatal("Zugang ging verloren", err)
	}
	if q, err = o.anmelden(t, k2, ""); err != nil || q.Get("client_id") != "oaiapp_1" || q.Get("agent_name_hint") != "" {
		t.Fatalf("Wiederanmeldung: %v %v", err, q)
	}
	// Ein anderes Konto darf den Zugang nicht still ersetzen, danach geht es neu.
	o.sub = "konto-2"
	if _, err = o.anmelden(t, k2, ""); err == nil {
		t.Fatal("fremdes Konto uebernommen")
	}
	if q, err = o.anmelden(t, k2, "oaiapp_2"); err != nil || q.Get("client_id") != chatGPTErstanmelder {
		t.Fatalf("neues Konto: %v", err)
	}
	if err := k2.abmelden(context.Background()); err != nil || k2.angemeldet() || o.abgemeldet.Load() != 1 {
		t.Fatalf("Abmelden: %v", err)
	}
	klar, _ = func() (string, error) { b, _ := os.ReadFile(k.pfad); return k.schutz(string(b), false) }()
	if strings.Contains(klar, "zugriff-") || strings.Contains(klar, "neu-") {
		t.Fatalf("nach dem Abmelden noch da: %s", klar)
	}
}

func TestChatGPTAnmeldungAbgelehnt(t *testing.T) {
	o, k := neuerNachbau(t)
	a, _ := k.neueAnmeldung("http://127.0.0.1:1/anmeldung")
	if a.Einloesen(context.Background(), url.Values{"error": {"access_denied"}}) == nil {
		t.Error("Ablehnung uebersehen")
	}
	o.rechte = "openid"
	if _, err := o.anmelden(t, k, "oaiapp_1"); err == nil || k.angemeldet() {
		t.Error("ohne Recht am Abo angemeldet")
	}
	o.rechte = chatGPTRecht
	a, _ = k.neueAnmeldung("http://127.0.0.1:1/anmeldung")
	o.nonce = "fremd"
	if a.Einloesen(context.Background(), url.Values{"code": {"c"}, "client_id": {"oaiapp_1"}}) == nil || k.angemeldet() {
		t.Error("fremder Ausweis angenommen")
	}
	a, _ = k.neueAnmeldung("http://127.0.0.1:1/anmeldung")
	o.nonce = a.nonce
	andere, _ := rsa.GenerateKey(rand.Reader, 2048)
	echt := o.key
	o.key = andere
	if a.Einloesen(context.Background(), url.Values{"code": {"c"}, "client_id": {"oaiapp_1"}}) == nil || k.angemeldet() {
		t.Error("falsche Unterschrift angenommen")
	}
	o.key = echt
}

func TestChatGPTErneuern(t *testing.T) {
	o, k := neuerNachbau(t)
	if _, err := o.anmelden(t, k, "oaiapp_1"); err != nil {
		t.Fatal(err)
	}
	k.z.Bis = time.Now()
	var wg sync.WaitGroup
	for range 8 { // Crew und Storyteller fragen zugleich
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s, err := k.schluessel(context.Background(), ""); err != nil || s != "zugriff-2" {
				t.Errorf("%q %v", s, err)
			}
		}()
	}
	wg.Wait()
	if o.erneuert.Load() != 2 {
		t.Fatalf("%d Aufrufe statt 2", o.erneuert.Load())
	}
	o.weg, k.z.Bis = true, time.Now()
	_, err := k.schluessel(context.Background(), "")
	if ae, ok := AsAPIError(err); !ok || ae.Grund != GrundChatGPTAnmelden || k.angemeldet() {
		t.Fatalf("abgelaufener Zugang: %v", err)
	}
}

func TestChatGPTChat(t *testing.T) {
	o, k := neuerNachbau(t)
	if _, err := o.anmelden(t, k, "oaiapp_1"); err != nil {
		t.Fatal(err)
	}
	o.antwort = func(n int, w http.ResponseWriter) {
		switch n {
		case 1:
			strom(w, `{"type":"response.output_item.done","item":{"type":"reasoning","id":"r1","encrypted_content":"xyz"}}`,
				`{"type":"response.output_item.done","item":{"type":"function_call","call_id":"c1","name":"look","arguments":"{\"a\":1}"}}`,
				`{"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":100,"output_tokens":7,"input_tokens_details":{"cached_tokens":60}}}}`)
		case 2:
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"encrypted content"}}`)
		case 3:
			strom(w, `{"type":"response.output_item.done","item":{"type":"message","content":[{"type":"output_text","text":"Alles klar."}]}}`, `{"type":"response.completed","response":{}}`)
		case 4:
			strom(w, `{"type":"response.failed","response":{"error":{"code":"subscription_sharing_usage_limit_exceeded","message":"limit"}}}`)
		case 5:
			strom(w, `{"type":"response.output_item.done","item":{"type":"message","content":[{"type":"output_text","text":"halb"}]}}`)
		default:
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"error":{"code":"subscription_sharing_user_not_eligible","message":"no"}}`)
		}
	}
	c := &chatGPTClient{k: k, hc: o.Client()}
	req := Request{System: "Du bist Nova.", Temperature: 0.2, MaxTokens: 50, Tools: []ToolDef{{Name: "look", Schema: json.RawMessage(`{"type":"object"}`)}}, Messages: []Message{{Role: "user", Content: "Schau", Image: "QUJD", MIME: "image/png"}}}
	listen[ChatGPT] = modellListe{}
	r, err := c.Chat(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if r.Model != "gpt-luna" || len(r.ToolCalls) != 1 || r.ToolCalls[0].Arguments != `{"a":1}` || r.Spur == nil || r.Usage.CachedTokens != 60 {
		t.Fatalf("%+v", r)
	}
	b, _ := json.Marshal(o.anfragen[0])
	for _, s := range []string{`"store":false`, `"stream":true`, `"type":"additional_tools"`, `"strict":false`, `data:image/png;base64,QUJD`, `"instructions":"Du bist Nova."`} {
		if !strings.Contains(string(b), s) {
			t.Errorf("%s fehlt in %s", s, b)
		}
	}
	for _, s := range []string{"temperature", "max_output_tokens"} { // lehnt OpenAI hier ab
		if o.anfragen[0][s] != nil {
			t.Errorf("%s mitgeschickt", s)
		}
	}
	req.Messages = append(req.Messages, Message{Role: "assistant", ToolCalls: r.ToolCalls, Spur: r.Spur}, Message{Role: "tool", ToolCallID: "c1", Content: "nichts"})
	if r, err = c.Chat(context.Background(), req); err != nil || r.Text != "Alles klar." {
		t.Fatalf("%+v %v", r, err)
	}
	mit, _ := json.Marshal(o.anfragen[1])
	ohne, _ := json.Marshal(o.anfragen[2])
	if !strings.Contains(string(mit), "xyz") || strings.Contains(string(ohne), "xyz") || !strings.Contains(string(ohne), `"function_call_output"`) {
		t.Errorf("Denkspur: %s / %s", mit, ohne)
	}
	frage := Request{Messages: []Message{{Role: "user", Content: "Hallo"}}}
	for _, grund := range []string{GrundChatGPTLimit, "", GrundChatGPTAbo} {
		_, err = c.Chat(context.Background(), frage)
		if ae, ok := AsAPIError(err); !ok || ae.Grund != grund || k.limit != (grund == GrundChatGPTLimit) {
			t.Errorf("%q: %v", grund, err)
		}
	}
}
