package mitschnitt

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKIAnfrageVollstaendig(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), DateiName)
	if err := Beginne(pfad, "test"); err != nil {
		t.Fatal(err)
	}
	defer Ende()
	// Reihenfolge, Leerzeichen und verpacktes JSON muessen genau so bleiben.
	spiel := `{"role":"tool","content":"{ \"z\": 1, \"a\": \"<x>\" }"}`
	bild := `{"role":"user","content":[{"image_url":{"url":"data:image/png;base64,` + strings.Repeat("A", 3000) + `"}}]}`
	ctx := MitHerkunft(context.Background(), "Nova", "werkzeuge", 2)
	erste := `{"model":"m","messages":[` + spiel + `],"tools":[{"z":1,"a":2}],"max_tokens":5}`
	KIAnfrage(ctx, "https://nutzer:pass@host/v1/chat/completions?key=ganzgeheim", []byte(erste), "mein-schluessel")(200, []byte("{\"text\":\n \"mein-schluessel\"}"), nil)
	KIAnfrage(ctx, "http://host/api/chat", []byte(`{"messages":[`+spiel+`,`+bild+`]}`), "mein-schluessel")(0, nil, errors.New("Zeit um"))
	KIAnfrage(ctx, "http://host/api/chat", []byte(`{"messages":[]}`))(502, []byte("<html>kaputt"), nil)
	zeilen(t, pfad) // jede Zeile ist gueltiges JSON

	b, _ := os.ReadFile(pfad)
	roh := string(b)
	for _, noetig := range []string{`"inhalt":` + spiel + "}", `"inhalt":{"z":1,"a":2}`, `"begleiter":"Nova","zweck":"werkzeuge","runde":2`, `"model":"m","messages":["#`, `"max_tokens":5`,
		"(Bild oder Binärdaten, 3022 Zeichen)", "Zeit um", "<html>kaputt", "https://host/v1/chat/completions"} {
		if !strings.Contains(roh, noetig) {
			t.Errorf("fehlt: %s", noetig)
		}
	}
	for _, verboten := range []string{"mein-schluessel", "ganzgeheim", "pass@", "AAAA"} {
		if strings.Contains(roh, verboten) {
			t.Errorf("%q darf nicht in der Datei stehen", verboten)
		}
	}
	if n := strings.Count(roh, spiel); n != 1 {
		t.Errorf("Wiederholtes soll einmal dastehen: %d", n)
	}
}

func TestNeueDateiIstFuerSichLesbar(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), DateiName)
	if err := Beginne(pfad, "test"); err != nil {
		t.Fatal(err)
	}
	defer Ende()
	anfrage := []byte(`{"messages":[{"role":"user","content":"hallo"}]}`)
	KIAnfrage(context.Background(), "http://h/api/chat", anfrage)
	offen.groesse = maxGroesse
	KIAnfrage(context.Background(), "http://h/api/chat", anfrage)
	if b, _ := os.ReadFile(pfad); !strings.Contains(string(b), "hallo") {
		t.Errorf("Teil fehlt in der neuen Datei: %s", b)
	}
}
