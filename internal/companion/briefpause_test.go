package companion

import (
	"testing"
	"time"
)

func TestFigurSchreibtNichtDauernd(t *testing.T) {
	b, jetzt, brief := &missionsbuch{}, time.Now(), map[string]any{"do": "message", "text": "x"}
	if !b.briefErlaubt(brief, jetzt) || b.briefErlaubt(brief, jetzt.Add(45*time.Second)) || !b.briefErlaubt(brief, jetzt.Add(4*time.Minute)) {
		t.Error("Pause stimmt nicht")
	}
	b.merkeAnlass(map[string]any{"event": "answered", "answer": "none, in time"})
	if b.briefErlaubt(brief, jetzt.Add(5*time.Minute)) {
		t.Error("keine Antwort ist kein Anlass")
	}
	b.merkeAnlass(map[string]any{"event": "answered", "answer": "Ja."})
	if !b.briefErlaubt(brief, jetzt.Add(5*time.Minute)) {
		t.Error("auf eine Antwort darf die Figur sofort antworten")
	}
}

func TestBriefNenntDieFigur(t *testing.T) {
	for text, soll := range map[string]string{
		"Gute Fahrt. Über und out.":           "Gute Fahrt.",
		"Sollen wir verstärken? Over and out": "Sollen wir verstärken?",
		"Über und unter uns ist nichts.":      "Über und unter uns ist nichts.",
	} {
		a := map[string]any{"do": "message", "from": "st211_control", "text": text}
		(&Controller{}).richteBrief(a)
		if a["person"] != "st211_control" || a["from"] != nil || a["text"] != soll {
			t.Errorf("%q: %v", text, a)
		}
	}
}

func TestEskorteErklaertDasZiel(t *testing.T) {
	c := &Controller{}
	c.sprache = "de"
	ev := map[string]any{"changed": []any{"mission 7 (Transporter nach Varna): Transporter eskortieren: 0:06 / 7:48 (innerhalb von 8 km bleiben) - flown by the player (was: Bei Varna zum Transporter stoßen (innerhalb von 3 km) - flown by the player)"}}
	text, _ := c.aenderung(ev, func(string) bool { return true }, time.Now())
	nennt(t, text, "Transporter eskortieren", "höchstens 8 km", "noch etwa 8 Minuten")
}
