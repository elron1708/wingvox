package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"galaxyspar/internal/mitschnitt"
)

// Jeder Dienst landet im Mitschnitt, der Schluessel nie.
func TestMitschnittJederDienstOhneSchluessel(t *testing.T) {
	const key = "ganz-eigener-schluessel-4711"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"bad key ` + r.Header.Get("Authorization") + r.Header.Get("x-api-key") + r.Header.Get("x-goog-api-key") + `"}}`))
	}))
	defer srv.Close()
	hc := &http.Client{Transport: umleitung(strings.TrimPrefix(srv.URL, "http://"))}
	for _, preset := range []string{"custom", "deepseek", "cerebras", "ollama"} {
		pfad := filepath.Join(t.TempDir(), mitschnitt.DateiName)
		if err := mitschnitt.Beginne(pfad, "test"); err != nil {
			t.Fatal(err)
		}
		var m ChatModel
		var err error
		switch preset {
		case "ollama":
			m = NewOllamaClient(srv.URL, "x", false, nil)
		default:
			m, err = New(Settings{Preset: preset, BaseURL: srv.URL, APIKey: key, Model: "x", HTTPClient: hc})
		}
		if err != nil {
			t.Fatal(preset, err)
		}
		_, _ = m.Chat(context.Background(), Request{System: "Anleitung hier", Messages: []Message{{Role: "user", Content: "Funkspruch hier"}}})
		mitschnitt.Ende()
		b, _ := os.ReadFile(pfad)
		roh := string(b)
		if strings.Contains(roh, key) {
			t.Errorf("%s: Schluessel im Mitschnitt", preset)
		}
		for _, noetig := range []string{"Anleitung hier", "Funkspruch hier", "ki-anfrage", "ki-antwort", `"status":401`} {
			if !strings.Contains(roh, noetig) {
				t.Errorf("%s: %q fehlt: %.600s", preset, noetig, roh)
			}
		}
	}
}

// umleitung schickt jede Anfrage an den Testserver, auch bei fester Adresse.
type umleitung string

func (u umleitung) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host = "http", string(u)
	return http.DefaultTransport.RoundTrip(r)
}
