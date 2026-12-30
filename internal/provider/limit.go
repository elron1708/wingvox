package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"
)

const openRouterSchluesselURL = "https://openrouter.ai/api/v1/key"

// OpenRouterTageslimit fragt OpenRouter, wie viele kostenlose Anfragen dieses
// Konto am Tag hat und wie viele davon weg sind. Der Tag wechselt um 0 Uhr UTC.
func OpenRouterTageslimit(ctx context.Context, hc *http.Client, key string) (limit, benutzt int, ok bool) {
	return tageslimit(ctx, hc, openRouterSchluesselURL, key)
}

func tageslimit(ctx context.Context, hc *http.Client, url, key string) (limit, benutzt int, ok bool) {
	ctx, ab := context.WithTimeout(ctx, 6*time.Second)
	defer ab()
	if hc == nil {
		hc = defaultHTTPClient()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, 0, false
	}
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := hc.Do(req)
	if err != nil {
		return 0, 0, false
	}
	defer resp.Body.Close()
	var antwort struct {
		Data struct {
			Frei *struct {
				Used  int `json:"used"`
				Limit int `json:"limit"`
			} `json:"free_model_daily_requests"`
		} `json:"data"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&antwort) != nil {
		return 0, 0, false
	}
	f := antwort.Data.Frei
	if f == nil || f.Limit <= 0 || f.Used < 0 {
		return 0, 0, false
	}
	return f.Limit, f.Used, true
}
