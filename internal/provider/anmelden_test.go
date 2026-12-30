package provider

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestAnmeldung(t *testing.T) {
	a, err := NeueAnmeldung()
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(a.URL("http://localhost:5123/anmeldung"))
	q := u.Query()
	if u.Host != "openrouter.ai" || q.Get("callback_url") != "http://localhost:5123/anmeldung" || !a.Passt(q.Get("state")) || a.Passt("falsch") {
		t.Fatalf("Adresse falsch: %s", u)
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]string
		_ = json.NewDecoder(r.Body).Decode(&b)
		h := sha256.Sum256([]byte(b["code_verifier"]))
		if b["code"] != "abc" || base64.RawURLEncoding.EncodeToString(h[:]) != q.Get("code_challenge") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(`{"key":"sk-or-v1-neu"}`))
	}))
	defer s.Close()
	if key, err := a.einloesen(context.Background(), s.URL, "abc"); err != nil || key != "sk-or-v1-neu" {
		t.Fatalf("%q %v", key, err)
	}
	if _, err := a.einloesen(context.Background(), s.URL, "falsch"); err == nil {
		t.Fatal("falscher Code muss scheitern")
	}
}

func TestErkenneDienst(t *testing.T) {
	x := strings.Repeat("a1B2", 12)
	for key, soll := range map[string]string{
		"sk-or-v1-" + x: "openrouter", " nvapi-" + x + "\n": "nvidia", "gsk_" + x: "groq", "sk-ant-api03-" + x: "anthropic",
		"sk-proj-" + x: "openai", "AIza" + x: "gemini", "sk-" + x: "", "Hallo Welt": "", "nvapi-" + x + " noch Text": "",
	} {
		if ist := ErkenneDienst(key); ist != soll {
			t.Errorf("%q: %q statt %q", key, ist, soll)
		}
	}
}
