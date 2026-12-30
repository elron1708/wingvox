package mitschnitt

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func zeilen(t *testing.T, pfad string) []map[string]any {
	t.Helper()
	b, err := os.ReadFile(pfad)
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	for _, z := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(z), &m); err != nil {
			t.Fatalf("%v: %s", err, z)
		}
		out = append(out, m)
	}
	return out
}

func TestAusTutNichts(t *testing.T) {
	Spiel(1, "tools/call", nil, json.RawMessage(`{}`), nil, 0)
	Notiz("ki", map[string]any{"text": "x"})
	if Pfad() != "" {
		t.Fatal("ohne Beginne wird nichts geschrieben")
	}
}

func TestMitschnitt(t *testing.T) {
	heim := t.TempDir()
	t.Setenv("HOME", heim)
	t.Setenv("USERPROFILE", heim)
	pfad := filepath.Join(t.TempDir(), DateiName)
	if err := Beginne(pfad, "test"); err != nil {
		t.Fatal(err)
	}
	defer Ende()
	state := map[string]any{"name": "state", "arguments": map[string]any{}}
	antwort, _ := json.Marshal(map[string]any{"content": []any{
		map[string]any{"type": "text", "text": `{"ok":true,"id":9007199254740993,"session_token":"geheim123","save":"` + filepath.ToSlash(heim) + `/save"}`},
		map[string]any{"type": "image", "data": strings.Repeat("A", 5000)}}})
	Spiel(1, "tools/call", state, antwort, nil, 12*time.Millisecond)
	Spiel(1, "tools/call", state, antwort, nil, 0)
	Spiel(1, "tools/call", map[string]any{"name": "wait"}, nil, errors.New("Zeit um"), 0)
	for range 3 {
		Spiel(2, "tools/list", nil, json.RawMessage(`{"tools":[]}`), nil, 0)
	}
	Notiz("ki", map[string]any{"text": "Schlüssel sk-abcdefghijklmnop"})

	z := zeilen(t, pfad)
	if len(z) != 6 { // start, state, state gleich, wait, eine Werkzeugliste, ki
		t.Fatalf("%d Zeilen: %v", len(z), z)
	}
	roh, _ := os.ReadFile(pfad)
	for _, verboten := range []string{"geheim123", "sk-abcdef", filepath.ToSlash(heim), "AAAA"} {
		if strings.Contains(string(roh), verboten) {
			t.Errorf("%q darf nicht in der Datei stehen", verboten)
		}
	}
	for _, noetig := range []string{`"id":9007199254740993`, "~/save", "(Bild, 5000 Zeichen)", "(wie beim letzten Mal)", "Zeit um"} {
		if !strings.Contains(string(roh), noetig) {
			t.Errorf("%q fehlt", noetig)
		}
	}
}

func TestVolleDateiWirdAbgelegt(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), DateiName)
	if err := os.WriteFile(pfad, make([]byte, maxGroesse), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Beginne(pfad, "test"); err != nil {
		t.Fatal(err)
	}
	defer Ende()
	if z := zeilen(t, pfad); len(z) != 1 {
		t.Fatalf("neue Datei erwartet: %d Zeilen", len(z))
	}
	alte, _ := filepath.Glob(strings.TrimSuffix(pfad, ".txt") + "-2*.txt")
	if len(alte) != 1 {
		t.Fatalf("alte Datei fehlt: %v", alte)
	}
	if st, err := os.Stat(alte[0]); err != nil || st.Size() != maxGroesse {
		t.Fatal("alte Datei unvollstaendig")
	}
}
