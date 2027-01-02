package lokal

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHoleGrossSetztFort(t *testing.T) {
	inhalt := bytes.Repeat([]byte("Qwen"), 5000)
	summe := sha256.Sum256(inhalt)
	var bereich string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bereich = r.Header.Get("Range")
		http.ServeContent(w, r, "x", time.Time{}, bytes.NewReader(inhalt))
	}))
	defer srv.Close()
	ordner := t.TempDir()
	d := GrosseDatei{URL: srv.URL, Name: "modell.gguf", SHA256: hex.EncodeToString(summe[:]), Bytes: int64(len(inhalt))}
	if err := os.WriteFile(filepath.Join(ordner, d.Name+".teil"), inhalt[:7000], 0o644); err != nil {
		t.Fatal(err)
	}
	var zuletzt, gesamt int64
	if err := HoleGross(context.Background(), ordner, d, func(g, n int64) { zuletzt, gesamt = g, n }); err != nil {
		t.Fatal(err)
	}
	if bereich != "bytes=7000-" || zuletzt != d.Bytes || gesamt != d.Bytes {
		t.Fatalf("nicht fortgesetzt: %q, %d von %d", bereich, zuletzt, gesamt)
	}
	if b, _ := os.ReadFile(filepath.Join(ordner, d.Name)); !bytes.Equal(b, inhalt) {
		t.Fatal("Inhalt falsch")
	}
	d.Name, d.SHA256 = "kaputt.gguf", "00"
	if err := HoleGross(context.Background(), ordner, d, func(int64, int64) {}); err == nil {
		t.Fatal("falsche Prüfsumme angenommen")
	}
	if istDatei(filepath.Join(ordner, "kaputt.gguf")) || istDatei(filepath.Join(ordner, "kaputt.gguf.teil")) {
		t.Fatal("kaputte Datei blieb liegen")
	}
}
