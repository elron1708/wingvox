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
