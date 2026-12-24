package updater

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParsePruefsummeUndPruefe(t *testing.T) {
	dir := t.TempDir()
	datei := filepath.Join(dir, "Wingvox.exe")
	if err := os.WriteFile(datei, []byte("inhalt"), 0o644); err != nil {
		t.Fatal(err)
	}
	summe := sha256Von(t, datei)
	for _, inhalt := range []string{
		summe + "  Wingvox.exe\n",
		strings.ToUpper(summe) + " *Wingvox.exe\n",
		"Kommentar\n" + summe + "  Wingvox.exe\n",
	} {
		if err := PruefePruefsumme(datei, inhalt); err != nil {
			t.Fatalf("gueltige Pruefsumme abgelehnt: %v", err)
		}
	}
	if err := PruefePruefsumme(datei, strings.Repeat("x", 64)+"  Wingvox.exe\n"); err == nil {
		t.Fatal("Nicht-Hex-Zeile wurde als Pruefsumme akzeptiert")
	}
	if err := PruefePruefsumme(datei, "\\"+summe+"  Wingvox.exe\n"); err != nil {
		t.Fatalf("GNU-Escape vor Pruefsumme abgelehnt: %v", err)
	}
	if err := PruefePruefsumme(datei, strings.Repeat("0", 64)+"  Wingvox.exe\n"); err == nil {
		t.Fatal("falsche Pruefsumme wurde akzeptiert")
	}
}

func TestRaeumeAlteSicherungUndTausche(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "Wingvox.exe")
	alt := exe + SicherungEndung
	if err := os.WriteFile(exe, []byte("neu"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(alt, []byte("alt"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !RaeumeAlteSicherungAuf(exe, nil) {
		t.Fatal("alte Sicherung sollte als aufgeraeumt gemeldet werden")
	}
	if _, err := os.Stat(alt); !os.IsNotExist(err) {
		t.Fatalf("Sicherung nicht entfernt: %v", err)
	}
	neu := filepath.Join(dir, "neu.exe")
	if err := os.WriteFile(neu, []byte("version-2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Tausche(exe, neu, nil); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(exe)
	if err != nil || string(got) != "version-2" {
		t.Fatalf("Tausch fehlgeschlagen: %q %v", got, err)
	}
	altInhalt, err := os.ReadFile(alt)
	if err != nil || string(altInhalt) != "neu" {
		t.Fatalf("Sicherung fehlt: %q %v", altInhalt, err)
	}
	if rest, _ := filepath.Glob(filepath.Join(dir, ".wingvox-neu-*")); len(rest) != 0 {
		t.Fatalf("Staging-Datei blieb liegen: %v", rest)
	}
}

func sha256Von(t *testing.T, pfad string) string {
	t.Helper()
	d, err := os.ReadFile(pfad)
	if err != nil {
		t.Fatal(err)
	}
	s := sha256.Sum256(d)
	return hex.EncodeToString(s[:])
}
