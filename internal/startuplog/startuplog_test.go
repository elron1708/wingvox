package startuplog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func resetFuerTest(t *testing.T) {
	t.Helper()
	mu.Lock()
	altLog, altErr, altVer, altDiag := logPfad, errPfad, version, diagnose
	logPfad, errPfad, version, diagnose = "", "", "", false
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		logPfad, errPfad, version, diagnose = altLog, altErr, altVer, altDiag
		mu.Unlock()
	})
}

func TestRedactEntferntSchluessel(t *testing.T) {
	faelle := []string{
		"Bearer abcdefghijklmnopqrstuvwxyz123456",
		"api_key=super-geheim-123456",
		"AIzaSyA1234567890abcdefghijklmnop",
		"sk-1234567890abcdefghijklmnop",
	}
	for _, f := range faelle {
		out := Redact(f)
		if strings.Contains(out, "super-geheim") || strings.Contains(out, "abcdefghijklmnop") || strings.Contains(out, "1234567890abc") {
			t.Fatalf("Schluessel nicht redigiert: %q -> %q", f, out)
		}
		if !strings.Contains(out, "redigiert") {
			t.Fatalf("keine Redigierungsmarke: %q -> %q", f, out)
		}
	}
}

func TestLogPfadUndDiagnose(t *testing.T) {
	resetFuerTest(t)
	t.Setenv("LOCALAPPDATA", t.TempDir())
	Init("1.1.0")
	Log("Start mit Token sk-1234567890abcdefghijklmnop")
	Diagnosef("Schritt nur im Diagnosemodus")
	SetDiagnose(true)
	Diagnosef("Schritt sichtbar")
	SetDiagnose(false)

	p := Path()
	if !strings.HasSuffix(strings.ToLower(p), "wingvox/startup.log") && !strings.HasSuffix(strings.ToLower(p), `wingvox\startup.log`) {
		t.Fatalf("unerwarteter Protokollpfad: %s", p)
	}
	roh, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	text := string(roh)
	if !strings.Contains(text, "=== Wingvox Start ===") && !strings.Contains(text, "Start mit Token") {
		t.Fatalf("Startmeldung fehlt: %s", text)
	}
	if strings.Contains(text, "sk-1234567890") {
		t.Fatalf("Schluessel im Protokoll: %s", text)
	}
	if strings.Contains(text, "Schritt nur im Diagnosemodus") {
		t.Fatalf("Diagnoseschritt ausserhalb des Diagnosemodus geschrieben")
	}
	if !strings.Contains(text, "Schritt sichtbar") {
		t.Fatalf("Diagnoseschritt im Diagnosemodus fehlt")
	}
}

func TestLogSystemUndFallbackName(t *testing.T) {
	resetFuerTest(t)
	Init("1.1.0")
	LogSystem("1.1.0", time.Now())
	p := Path()
	if p == "" {
		t.Fatal("kein Protokollpfad gesetzt")
	}
	if ErrorPath() == "" {
		t.Fatal("kein Fehlerprotokollpfad gesetzt")
	}
	if !strings.HasSuffix(strings.ToLower(ErrorPath()), "wingvox-fehler.txt") {
		t.Fatalf("unerwarteter Fehlerpfad: %s", ErrorPath())
	}
	roh, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(roh), "Version=1.1.0") {
		t.Fatalf("Version fehlt im Systemstart: %s", string(roh))
	}
}

func TestRedactZuweisungenMitAnfuehrungszeichen(t *testing.T) {
	for _, roh := range []string{
		`{"token": "geheim mit leerzeichen"}`,
		`Authorization: Basic dXNlcjpwYXNz`,
		`gsk_abcdefghijklmnopqrstuvwxyz`,
		`ghp_abcdefghijklmnopqrstuvwxyz0123456789`,
		`x-api-key: "schlussel-123456"`,
	} {
		out := Redact(roh)
		if strings.Contains(out, "geheim") || strings.Contains(out, "dXNlcjpwYXNz") || strings.Contains(out, "abcdefghijklmnop") || strings.Contains(out, "schlussel-123456") {
			t.Fatalf("Geheimnis nicht redigiert: %q -> %q", roh, out)
		}
		if !strings.Contains(out, "<redigiert>") {
			t.Fatalf("Redigierungsmarke fehlt: %q -> %q", roh, out)
		}
	}
}

func TestRotationErsetztAlteSicherung(t *testing.T) {
	dir := t.TempDir()
	datei := filepath.Join(dir, "startup.log")
	for i := 0; i < 2; i++ {
		if err := os.WriteFile(datei, make([]byte, maxLogBytes+16), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := schreibeZeile(datei, "Neue Zeile nach Rotation"); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(datei + ".alt"); err != nil {
			t.Fatalf("Rotation %d ohne Sicherung: %v", i+1, err)
		}
		st, err := os.Stat(datei)
		if err != nil || st.Size() > maxLogBytes {
			t.Fatalf("Rotation %d fehlgeschlagen: %v %v", i+1, st, err)
		}
	}
}
