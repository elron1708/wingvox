package lokal

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestQwen4Fehlt(t *testing.T) {
	ordner := t.TempDir()
	ganz := Qwen4Dateien[0].Bytes + Qwen4Dateien[1].Bytes
	if n := Qwen4Fehlt(ordner); n != ganz {
		t.Error(n)
	}
	if err := os.WriteFile(filepath.Join(ordner, Qwen4Dateien[0].Name), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ordner, Qwen4Dateien[1].Name+".teil"), []byte("1234"), 0o600); err != nil {
		t.Fatal(err)
	}
	if n := Qwen4Fehlt(ordner); n != Qwen4Dateien[1].Bytes-4 {
		t.Error(n)
	}
}

func TestQwen4ServerOhneStart(t *testing.T) {
	s := &Qwen4Server{}
	s.Stop()
	if s.Laeuft() {
		t.Error("laeuft ohne Start")
	}
	ctx, ende := context.WithCancel(context.Background())
	ende()
	if bereit(ctx) {
		t.Error("bereit trotz Abbruch")
	}
}
