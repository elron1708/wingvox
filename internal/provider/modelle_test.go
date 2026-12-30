package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type umleiten struct{ ziel string }

func (u umleiten) RoundTrip(r *http.Request) (*http.Response, error) {
	neu, err := http.NewRequestWithContext(r.Context(), r.Method, u.ziel+r.URL.Path, nil)
	if err != nil {
		return nil, err
	}
	return http.DefaultTransport.RoundTrip(neu)
}

func ladeModelle(t *testing.T, id string, status int, namen ...string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"data":[{"id":"` + strings.Join(namen, `"},{"id":"`) + `"}]}`))
	}))
	defer srv.Close()
	t.Cleanup(func() { listenMu.Lock(); delete(listen, id); listenMu.Unlock() })
	AktualisiereModelle(context.Background(), &http.Client{Transport: umleiten{srv.URL}}, id, "k")
}

func TestAbgeschalteteModelleFliegenRaus(t *testing.T) {
	alt, _ := Preset("cerebras")
	ladeModelle(t, "cerebras", 200, "gpt-oss-120b", "ganz-neu")
	p, _ := Preset("cerebras")
	if p.StandardModell != "gpt-oss-120b" || len(p.Alternativen) != 0 {
		t.Fatalf("%s %v", p.StandardModell, p.Alternativen)
	}
	if !ModellAbgeschaltet("cerebras", alt.StandardModell) || ModellAbgeschaltet("cerebras", "gpt-oss-120b") || ModellAbgeschaltet("deepseek", "irgendwas") {
		t.Fatal("ModellAbgeschaltet")
	}
}

func TestModellListeUnbrauchbar(t *testing.T) {
	alt, _ := Preset("huggingface")
	ladeModelle(t, "huggingface", 500, "openai/gpt-oss-120b")
	ladeModelle(t, "huggingface", 200, "etwas/ganz-anderes")
	if p, _ := Preset("huggingface"); p.StandardModell != alt.StandardModell || len(p.Alternativen) != len(alt.Alternativen) {
		t.Fatalf("%+v", p)
	}
}
