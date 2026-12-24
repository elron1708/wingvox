package protokoll

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSchreibeUndBereinige(t *testing.T) {
	dir := t.TempDir()
	pfad := Pfad(dir)
	l := Neu(pfad)
	if err := l.Schreibe("Schlüssel: sk-abcdefghijklmnop1234567890 wurde abgelehnt"); err != nil {
		t.Fatal(err)
	}
	if err := l.Schreibe("Authorization: Bearer ABCDEFGHIJKLMNOP"); err != nil {
		t.Fatal(err)
	}
	inhalt, err := Lies(pfad)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(inhalt, "sk-abcdefghijklmnop") || strings.Contains(inhalt, "ABCDEFGHIJKLMNOP") {
		t.Fatalf("Geheimnis nicht entfernt: %q", inhalt)
	}
	if !strings.Contains(inhalt, geheimErsatz) {
		t.Fatalf("Ersatztext fehlt: %q", inhalt)
	}
	if !strings.Contains(inhalt, "wurde abgelehnt") {
		t.Fatalf("Normale Meldung fehlt: %q", inhalt)
	}
}

func TestRotationBeiEinemMegabyte(t *testing.T) {
	dir := t.TempDir()
	pfad := Pfad(dir)
	l := Neu(pfad)
	block := strings.Repeat("x", 4000)
	for i := 0; i < 262; i++ { // etwas mehr als 1 MB
		if err := l.Schreibe(block); err != nil {
			t.Fatal(err)
		}
	}
	st, err := os.Stat(pfad)
	if err != nil {
		t.Fatal(err)
	}
	if st.Size() > MaxGroesse {
		t.Fatalf("Datei nicht rotiert: %d Bytes", st.Size())
	}
	rot := filepath.Join(dir, "wingvox-protokoll.alt")
	rst, err := os.Stat(rot)
	if err != nil {
		t.Fatalf("Rotationsdatei fehlt: %v", err)
	}
	if rst.Size() > MaxGroesse {
		t.Fatalf("Rotationsdatei zu gross: %d", rst.Size())
	}
}

func TestLetzteZeilen(t *testing.T) {
	dir := t.TempDir()
	pfad := Pfad(dir)
	l := Neu(pfad)
	for _, s := range []string{"eins", "zwei", "drei"} {
		if err := l.Schreibe(s); err != nil {
			t.Fatal(err)
		}
	}
	got, err := LetzteZeilen(pfad, 2)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "eins") || !strings.Contains(got, "zwei") || !strings.Contains(got, "drei") {
		t.Fatalf("falsche Zeilen: %q", got)
	}
}

func TestBereinigeZuweisungenUndUnicode(t *testing.T) {
	for _, roh := range []string{
		`{"apiKey":"geheim mit leerzeichen","x":1}`,
		`api_key='geheim mit leerzeichen'`,
		`Authorization: Bearer ABCDEFGHIJKLMNOP`,
	} {
		out := Bereinige(roh)
		if strings.Contains(out, "geheim") || strings.Contains(out, "ABCDEFGHIJKLMNOP") {
			t.Fatalf("Geheimnis nicht vollstaendig entfernt: %q -> %q", roh, out)
		}
		if !strings.Contains(out, geheimErsatz) {
			t.Fatalf("Marke fehlt: %q -> %q", roh, out)
		}
	}
	// Kappung darf kein UTF-8-Zeichen zerteilen.
	dir := t.TempDir()
	pfad := Pfad(dir)
	l := Neu(pfad)
	if err := l.Schreibe(strings.Repeat("ü", MaxEintrag)); err != nil {
		t.Fatal(err)
	}
	roh, err := os.ReadFile(pfad)
	if err != nil {
		t.Fatal(err)
	}
	if !utf8.Valid(roh) {
		t.Fatal("Protokoll enthaelt ungueltiges UTF-8")
	}
}
