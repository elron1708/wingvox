package lokal

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func schreibe(t *testing.T, pfad, inhalt string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(pfad), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pfad, []byte(inhalt), 0o755); err != nil {
		t.Fatal(err)
	}
}

func neueAblage(t *testing.T) (wingvox, alt string) {
	t.Helper()
	wingvox, alt = t.TempDir(), t.TempDir()
	t.Setenv("OLLAMA_MODELS", alt)
	t.Setenv("LOCALAPPDATA", t.TempDir())
	t.Setenv("ProgramFiles", "")
	t.Setenv("PATH", "")
	t.Setenv(EnvOllamaProgramm, "")
	if err := SetzeAblage(wingvox); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ablage = "" })
	return wingvox, alt
}

func altesTestmodell(t *testing.T, alt, id string) {
	t.Helper()
	schreibe(t, filepath.Join(alt, "blobs", "sha256-aa"), "gewichte")
	schreibe(t, filepath.Join(alt, "blobs", "sha256-bb"), "{}")
	schreibe(t, filepath.Join(alt, manifestOrdner[0], strings.Replace(id, ":", "/", 1)), `{"config":{"digest":"sha256:bb","size":2},"layers":[{"digest":"sha256:aa","size":8}]}`)
}

func TestUmzugInDenWingvoxOrdner(t *testing.T) {
	wingvox, alt := neueAblage(t)
	id := StandardModell().ID
	altesTestmodell(t, alt, id)
	programm := filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Ollama")
	schreibe(t, ollamaDatei(programm), "programm")
	schreibe(t, filepath.Join(programm, "lib", "x.dll"), "bibliothek")
	if !ModellVorhanden(ModelleAufPlatte(), id) {
		t.Fatal("Modell aus der alten Ablage wird nicht angezeigt")
	}

	zuletzt := 0.0
	if err := Uebernimm(context.Background(), id, func(f Fortschritt) { zuletzt = f.Prozent }); err != nil {
		t.Fatal(err)
	}
	if zuletzt != 100 {
		t.Fatalf("Fortschritt endet bei %v", zuletzt)
	}
	neu := filepath.Join(wingvox, "KI", "Modelle")
	if b, _ := os.ReadFile(filepath.Join(neu, "blobs", "sha256-aa")); string(b) != "gewichte" || findeManifest(neu, id) == "" {
		t.Fatal("Modell fehlt im Wingvox-Ordner")
	}
	if findeManifest(alt, id) == "" || !istDatei(filepath.Join(alt, "blobs", "sha256-aa")) {
		t.Fatal("die alte Ablage muss unberuehrt bleiben")
	}
	if p, err := FindeOllamaProgramm(); err != nil || !strings.HasPrefix(p, wingvox) || !istDatei(filepath.Join(wingvox, "KI", "Ollama", "lib", "x.dll")) {
		t.Fatalf("Programm: %s %v", p, err)
	}
	if n := len(ModelleAufPlatte()); n != 1 {
		t.Fatalf("Modell doppelt gelistet: %d", n)
	}
}

func TestUnvollstaendigesModellKommtNichtMit(t *testing.T) {
	_, alt := neueAblage(t)
	id := StandardModell().ID
	altesTestmodell(t, alt, id)
	schreibe(t, filepath.Join(alt, "blobs", "sha256-aa"), "halb")
	if err := Uebernimm(context.Background(), id, nil); err == nil {
		t.Fatal("halbes Modell uebernommen")
	}
	if findeManifest(eigeneModelle(), id) != "" {
		t.Fatal("halbes Modell gilt als installiert")
	}
}

func TestKopiertWennVerknuepfenNichtGeht(t *testing.T) {
	quelle := "/dev/shm/wingvox-ablage-test"
	if err := os.WriteFile(quelle, []byte("inhalt"), 0o600); err != nil {
		t.Skip("kein zweites Laufwerk zum Testen")
	}
	defer os.Remove(quelle)
	ziel := filepath.Join(t.TempDir(), "a", "b")
	var n int64
	if err := uebernimmDatei(context.Background(), quelle, ziel, func(m int64) { n += m }); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(ziel); string(b) != "inhalt" || n != 6 || istDatei(ziel+".teil") {
		t.Fatalf("%q %d", b, n)
	}
	ab, stopp := context.WithCancel(context.Background())
	stopp()
	if uebernimmDatei(ab, quelle, ziel+"2", func(int64) {}) == nil || istDatei(ziel+"2") || istDatei(ziel+"2.teil") {
		t.Fatal("Abbruch hinterlaesst Reste")
	}
}

func TestOllamaBekommtDenEigenenOrdner(t *testing.T) {
	wingvox, _ := neueAblage(t)
	schreibe(t, ollamaDatei(filepath.Join(wingvox, "KI", "Ollama")), "programm")
	ctx, stopp := context.WithCancel(context.Background())
	inst := NeueInstanz()
	inst.BasisURL = "http://127.0.0.1:1"
	var umgebung []string
	inst.Starter = func(_ string, _, env []string) (Prozess, error) {
		umgebung = env
		stopp()
		return nil, os.ErrPermission
	}
	_ = inst.StarteMit(ctx, "", nil)
	if !strings.Contains(strings.Join(umgebung, "\n"), "OLLAMA_MODELS="+filepath.Join(wingvox, "KI", "Modelle")) {
		t.Fatalf("Umgebung: %v", umgebung)
	}
}

func TestOneDriveBleibtBeimAlten(t *testing.T) {
	wolke := t.TempDir()
	t.Setenv("OneDrive", wolke)
	if err := SetzeAblage(filepath.Join(wolke, "Desktop", "Wingvox")); err == nil {
		ablage = ""
		t.Fatal("Modelle wuerden in die Wolke geladen")
	}
	if err := SetzeAblage(wolke + "-daneben"); err != nil {
		t.Fatal(err)
	}
	ablage = ""
	_ = os.RemoveAll(wolke + "-daneben")
}
