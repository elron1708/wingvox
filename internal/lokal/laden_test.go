package lokal

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLadeDatei(t *testing.T) {
	stille, pause := ladeStille, ladePause
	ladeStille, ladePause = 500*time.Millisecond, time.Millisecond
	defer func() { ladeStille, ladePause = stille, pause }()
	inhalt := bytes.Repeat([]byte("Wingvox "), 100_000)

	for name, fall := range map[string]struct {
		server func(nr int, w http.ResponseWriter, r *http.Request)
		fehler error
		rufe   int
	}{
		"reisst ab und geht weiter": {func(nr int, w http.ResponseWriter, r *http.Request) {
			w.Header().Set("ETag", `"a"`)
			if nr == 1 {
				w.Header().Set("Content-Length", "800000")
				_, _ = w.Write(inhalt[:300_000])
				return
			}
			if r.Header.Get("Range") == "" {
				t.Error("fängt von vorn an")
			}
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(inhalt))
		}, nil, 2},
		"bleibt stehen": {func(nr int, w http.ResponseWriter, r *http.Request) {
			w.Header().Set("ETag", `"a"`)
			if nr == 1 {
				w.Header().Set("Content-Length", "800000")
				_, _ = w.Write(inhalt[:300_000])
				w.(http.Flusher).Flush()
				<-r.Context().Done()
				return
			}
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(inhalt))
		}, nil, 2},
		"neue Fassung beim Server": {func(nr int, w http.ResponseWriter, r *http.Request) {
			if nr == 1 {
				w.Header().Set("ETag", `"alt"`)
				w.Header().Set("Content-Length", "900000")
				_, _ = w.Write(bytes.Repeat([]byte("x"), 300_000))
				return
			}
			w.Header().Set("ETag", `"neu"`)
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(inhalt))
		}, nil, 2},
		"gibt es nicht":  {func(_ int, w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) }, httpStatus(404), 1},
		"Server gestört": {func(_ int, w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) }, httpStatus(503), ladeVersuche},
	} {
		t.Run(name, func(t *testing.T) {
			rufe := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { rufe++; fall.server(rufe, w, r) }))
			defer srv.Close()
			f, err := os.Create(filepath.Join(t.TempDir(), "x"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			n, err := ladeDatei(context.Background(), srv.URL, f, func(int64, int64) {})
			if !errors.Is(err, fall.fehler) || rufe != fall.rufe {
				t.Fatalf("Fehler %v, %d Anfragen", err, rufe)
			}
			if fall.fehler == nil {
				da, _ := os.ReadFile(f.Name())
				if n != int64(len(inhalt)) || !bytes.Equal(da, inhalt) {
					t.Fatalf("Datei falsch zusammengesetzt, %d Bytes", n)
				}
			}
		})
	}
}
