package lokal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIncompletePull(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"status":"pulling","completed":40,"total":100}`))
	}))
	defer s.Close()
	i := NeueInstanz()
	i.BasisURL = s.URL
	if i.Pull(context.Background(), "test", nil) == nil {
		t.Fatal("partial pull reported success")
	}
}

func TestModelleNurVonHuggingFace(t *testing.T) {
	gefragt := false
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gefragt = gefragt || r.URL.Path == "/api/pull"
		w.Write([]byte(`{"status":"success"}`))
	}))
	defer s.Close()
	i := NeueInstanz()
	i.BasisURL = s.URL
	if err := i.Hole(context.Background(), Modell{ID: "a", Quelle: "modelscope.cn/a/b"}, nil); err == nil || gefragt {
		t.Fatalf("fremde Quelle: %v", err)
	}
	for _, d := range Qwen4Dateien {
		if d.Bytes == 0 || d.SHA256 == "" {
			t.Errorf("%s ohne Prüfsumme", d.Name)
		}
	}
}
