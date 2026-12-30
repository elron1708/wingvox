package provider

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTageslimit(t *testing.T) {
	for _, f := range []struct {
		status         int
		body           string
		limit, benutzt int
		ok             bool
	}{
		{200, `{"data":{"free_model_daily_requests":{"used":1004,"limit":1000,"remaining":0}}}`, 1000, 1004, true},
		{200, `{"data":{"label":"x"}}`, 0, 0, false},
		{200, `{"data":{"free_model_daily_requests":{"used":3,"limit":0}}}`, 0, 0, false},
		{401, `{"error":{}}`, 0, 0, false},
		{200, `kaputt`, 0, 0, false},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer k" {
				t.Error("Schluessel fehlt")
			}
			w.WriteHeader(f.status)
			_, _ = io.WriteString(w, f.body)
		}))
		if l, b, ok := tageslimit(context.Background(), srv.Client(), srv.URL, "k"); l != f.limit || b != f.benutzt || ok != f.ok {
			t.Errorf("%s: %d %d %v", f.body, l, b, ok)
		}
		srv.Close()
	}
}

func TestBekannterDienst(t *testing.T) {
	for basis, soll := range map[string]string{"https://api.openai.com/v1": "openai", "https://api.mistral.ai/v1": "mistral", "https://a.example/v1": "custom"} {
		if ist := bekannterDienst(basis); ist != soll {
			t.Errorf("%s: %s", basis, ist)
		}
	}
}
