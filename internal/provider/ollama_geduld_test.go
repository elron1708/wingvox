package provider

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Eine zu langsame oder gestoerte lokale KI gilt als Aussetzer. Frueher kam
// ein unbekannter Fehler zurueck, und der beendete die ganze Sitzung.
func TestOllamaStoerungIstEinAussetzer(t *testing.T) {
	alt := ollamaGeduld
	ollamaGeduld = 30 * time.Millisecond
	defer func() { ollamaGeduld = alt }()
	langsam := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(300 * time.Millisecond):
		}
	}))
	defer langsam.Close()
	voll := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "out of memory", http.StatusInternalServerError)
	}))
	defer voll.Close()
	for url, art := range map[string]string{langsam.URL: "network", voll.URL: "server", "http://127.0.0.1:1": "network"} {
		_, err := NewOllamaClient(url, "m", false, nil).Chat(context.Background(), testRequest())
		var ae *APIError
		if !errors.As(err, &ae) || ae.Art != art {
			t.Errorf("%s: %v, erwartet Art %s", url, err, art)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewOllamaClient(langsam.URL, "m", false, nil).Chat(ctx, testRequest()); !errors.Is(err, context.Canceled) {
		t.Errorf("Abbruch durch den Nutzer: %v", err)
	}
}
