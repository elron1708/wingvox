package startuplog

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOhneInitEntstehtKeineDatei(t *testing.T) {
	resetFuerTest(t)
	basis := t.TempDir()
	t.Setenv("LOCALAPPDATA", basis)
	LogSystem("1.5.22", time.Now())
	Errorf("Fehler")
	LogPanic("Test", "kaputt", []byte("stapel"))
	if e, _ := os.ReadDir(basis); len(e) != 0 || Path() != "" || ErrorPath() != "" {
		t.Fatalf("trotzdem geschrieben: %v %q %q", e, Path(), ErrorPath())
	}
}

func TestLoescheAlteProtokolle(t *testing.T) {
	ordner, basis := filepath.Join(t.TempDir(), "Spiele [alt]"), t.TempDir()
	t.Setenv("LOCALAPPDATA", basis)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("TEMP", t.TempDir())
	t.Setenv("TMP", t.TempDir())
	lege := func(p string) string {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	var weg, bleibt []string
	for _, n := range []string{"wingvox-protokoll.txt", "wingvox-protokoll.alt", "wingvox-fehler.txt", "wingvox-fehler.txt.alt", "spielmitschnitt.txt", "spielmitschnitt-20261230-122500.123.txt"} {
		weg = append(weg, lege(filepath.Join(ordner, n)))
	}
	weg = append(weg, lege(filepath.Join(basis, "WingVox", "startup.log")), lege(filepath.Join(basis, "WingVox", "startup.log.alt")))
	for _, n := range []string{"config.json", "gelernt.json", "gedaechtnis.json", "chatgpt-zugang.txt", "ki-test.txt", "Wingvox.exe", "spielmitschnitt-notizen.txt", filepath.Join("Unterordner", "wingvox-protokoll.txt")} {
		bleibt = append(bleibt, lege(filepath.Join(ordner, n)))
	}
	LoescheAlteProtokolle(ordner, "", filepath.Join(ordner, "fehlt"))
	for _, p := range weg {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("nicht geloescht: %s", p)
		}
	}
	for _, p := range bleibt {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("faelschlich geloescht: %s", p)
		}
	}
}
