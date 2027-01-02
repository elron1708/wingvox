package lokal

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestSparprogrammAuspacken(t *testing.T) {
	ordner := t.TempDir()
	archiv, ziel := filepath.Join(ordner, "a.zip"), filepath.Join(ordner, sparName)
	f, err := os.Create(archiv)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for _, n := range []string{"build/", "build/llama-server.exe", "../../boese.dll"} {
		w, err := z.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if n != "build/" {
			_, _ = w.Write([]byte("x"))
		}
	}
	if z.Close() != nil || f.Close() != nil {
		t.Fatal("Archiv")
	}
	if sparDaIn(ordner) {
		t.Error("noch nichts ausgepackt")
	}
	if err := packeFlachAus(archiv, ziel); err != nil {
		t.Fatal(err)
	}
	if !sparDaIn(ordner) || !istDatei(filepath.Join(ziel, "boese.dll")) || istDatei(ziel+".teil") {
		t.Error("nicht alles im Ordner")
	}
}
