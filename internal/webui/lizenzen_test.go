package webui

import (
	"os"
	"strings"
	"testing"
)

// Jedes Modul aus go.mod muss mit seinem Lizenztext im Programm stehen, genau in
// der Form, die tools/lizenzen schreibt.
func TestLizenzenVollstaendig(t *testing.T) {
	b, err := dateien.ReadFile("seite/LIZENZEN.txt")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(b), "\r\n", "\n") // Git unter Windows
	mod, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	// Nur beim Bauen benutzt, nicht im Programm.
	aussen := map[string]bool{"github.com/akavel/rsrc": true, "github.com/jchv/go-winloader": true}
	for _, z := range strings.Split(string(mod), "\n") {
		f := strings.Fields(z)
		if !strings.HasPrefix(z, "\t") || len(f) < 2 || aussen[f[0]] {
			continue
		}
		if !strings.Contains(text, "\n"+f[0]+"\n\n") {
			t.Errorf("Lizenz von %s fehlt: go run ./tools/lizenzen", f[0])
		}
	}
	for _, s := range []string{"The Go Authors", "SIL OPEN FONT LICENSE", "GNU GENERAL PUBLIC LICENSE", "END OF TERMS AND CONDITIONS"} {
		if !strings.Contains(text, s) {
			t.Errorf("%q fehlt", s)
		}
	}
}

// Was „Datenschutz ansehen“ oeffnet, steckt im Programm und nennt jede Stelle,
// mit der sich Wingvox verbindet.
func TestDatenschutzVollstaendig(t *testing.T) {
	for _, datei := range []string{"DATENSCHUTZ.txt", "DATENSCHUTZ-EN.txt"} {
		b, err := dateien.ReadFile("seite/" + datei)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range []string{"OpenRouter", "GitHub", "Hugging Face", "config.json", "gelernt.json", "18"} {
			if !strings.Contains(string(b), s) {
				t.Errorf("%s: %q fehlt", datei, s)
			}
		}
	}
}
