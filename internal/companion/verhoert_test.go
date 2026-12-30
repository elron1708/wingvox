package companion

import (
	"context"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/mcp"
)

// Saetze aus Dans Runde vom 29.12., so wie die Spracherkennung sie schrieb.
func TestVerhoerteSchiffsnamen(t *testing.T) {
	n, r, _ := zweiBegleiter(t, &drehbuchModell{}, &drehbuchModell{})
	for _, f := range []struct{ satz, soll string }{
		{"Weihfeier an mir dran bleiben.", "Wayfarer an mir dran bleiben."},
		{"Wifire zu mir mit Schützen.", "Wayfarer zu mir mit Schützen."},
		{"Wayfarer, beschütz mich bitte.", ""},
		{"Autohändler 1, Autohandel", ""},
		{"Wofür brauche ich meinen Reiseantrieb?", ""},
		{"Wovor muss ich aufpassen?", ""},
		{"Meiner Meinung nach fahren wir weiter vor.", ""},
		{"Feuer frei auf den vierten Frachter!", ""},
		{"Wie viele Waffen hat dein Schiff?", ""},
		{"Wer fährt vorne?", ""},
		{"Red, greif mein Ziel an und warte auf Verstärkung.", ""},
	} {
		if f.soll == "" {
			f.soll = f.satz
		}
		for _, c := range []*Controller{n, r} {
			if got := c.richtigGehoert(f.satz); got != f.soll {
				t.Errorf("%s: %q statt %q", c.cfg.BegleiterName, got, f.soll)
			}
		}
	}
	// Danach ist RED dran, nicht Nova, auch wenn das Spiel Nova vorschlaegt.
	for c, dran := range map[*Controller]bool{n: false, r: true} {
		c.aktuelleAnfrageChat, c.frage = true, c.richtigGehoert("Wifire zu mir mit Schützen.")
		unklar := "Nova"
		if c == n {
			unklar = "you"
		}
		if c.fuerMich(context.Background(), offen(c.frage, unklar)) != dran {
			t.Errorf("%s: falsch zugeteilt", c.cfg.BegleiterName)
		}
	}
}

func TestGeraeuscheBleibenOhneAntwort(t *testing.T) {
	n, r, _ := zweiBegleiter(t, &drehbuchModell{}, &drehbuchModell{})
	for satz, still := range map[string]bool{"Ja, ja, ja.": true, "Tch.": true, "Okay.": true, "Miner 1": false, "Danke.": false, "Ja, greif an!": false, "Red?": false} {
		n.frage = satz
		if got := n.nurGeraeusch(offen(satz, "you")); got != still {
			t.Errorf("%q: %v", satz, got)
		}
	}
	n.frage = "Ja, ja."
	if n.nurGeraeusch(`{"events":[{"event":"chat","from":"the player","text":"Ja, ja.","to":"you"}]}`) {
		t.Error("direkt angesprochen und trotzdem still")
	}
	r.crew.merke(crewFrage, "RED", time.Now())
	if n.nurGeraeusch(offen("Ja, ja.", "you")) {
		t.Error("Antwort auf eine Frage überhört")
	}
	// „Okay, der Storyteller.“ wiederholte den Befehl, der schon lief.
	r.frage, r.laufend = "Okay, der Storyteller.", map[string]string{"1305": `{"order":"protect","ship":"1305"}`}
	d := &deutung{art: artBefehl, auftraege: []auftrag{{schiff: map[string]any{"id": 1305.0}, befehl: "protect"}}}
	if !r.nurZugestimmt(d) {
		t.Error("bloße Zustimmung als Befehl genommen")
	}
	d.auftraege[0].befehl = "hold"
	if r.nurZugestimmt(d) {
		t.Error("neuer Befehl überhört")
	}
}

func TestWoBistDu(t *testing.T) {
	_, r, gesagt := zweiBegleiter(t, &drehbuchModell{}, &drehbuchModell{})
	r.aktuelleAnfrageChat, r.frage = true, "Red, wo bist du?"
	if _, ok := r.beantworte(context.Background(), []mcp.Tool{{Name: "say"}, {Name: "order"}}, `{"events":[{"event":"chat","from":"the player","text":"Red, wo bist du?"}]}`); !ok {
		t.Fatal("nicht beantwortet")
	}
	if got := gesagt(); !strings.Contains(got, "Wayfarer") || strings.Contains(got, "Menü") {
		t.Error(got)
	}
}

// Beide Begleiter bekommen dieselbe Lage. Gefahr und Frist sagt nur einer.
func TestGemeinsameLageSagtNurEiner(t *testing.T) {
	n, r, gesagt := zweiBegleiter(t, &drehbuchModell{}, &drehbuchModell{})
	tools := []mcp.Tool{{Name: "say"}, {Name: "order"}}
	jetzt := time.Now()
	melde := func(c *Controller, feinde string, nach time.Duration) {
		c.sprueche = 0
		c.meldeBeobachtung(context.Background(), tools, `{"events":[{"event":"situation","changed":["hostile ships near the player: `+feinde+` (was: none)"]}]}`, jetzt.Add(nach))
	}
	melde(r, "two or three", 0)
	melde(n, "four or more", 2*time.Second)
	if got := gesagt(); strings.Count(got, "feindliche") != 1 {
		t.Errorf("doppelt gewarnt: %s", got)
	}
	auftrag := `{"events":[{"event":"situation","changed":["new - mission 208 (Reste beseitigen): Alle Schiffe zerstören - flown by the player"],"missions":[{"id":208,"title":"Reste beseitigen","seconds_left":300}]}]}`
	for i, c := range []*Controller{r, n, r, n} {
		c.sprueche = 0
		c.meldeBeobachtung(context.Background(), tools, auftrag, jetzt.Add(time.Duration(60+10*i)*time.Second))
		auftrag = strings.Replace(auftrag, `"seconds_left":300`, `"seconds_left":290`, 1)
	}
	if got := gesagt(); strings.Count(got, "Reste beseitigen") != 1 || strings.Count(got, "5 Minuten") != 1 {
		t.Errorf("Auftrag und Frist: %s", got)
	}
}

func TestUebergabeMitNeuerLage(t *testing.T) {
	n, _, gesagt := zweiBegleiter(t, &drehbuchModell{}, &drehbuchModell{})
	if !n.meldeUebergabe(context.Background(), []mcp.Tool{{Name: "say"}}, `{"events":[{"event":"trust","entrusted":[{"name":"Miner 1","ship":1752}]},{"event":"situation","changed":["ships you lead: 3 (was: 2)"]}]}`) {
		t.Fatal("ging ans Modell")
	}
	if !strings.Contains(gesagt(), "Ich führe jetzt Miner 1") {
		t.Error(gesagt())
	}
}

func TestAndereSchiffsnummer(t *testing.T) {
	n, r, _ := zweiBegleiter(t, &drehbuchModell{}, &drehbuchModell{})
	for satz, soll := range map[string]string{
		"Red, Miner 2.":                       "Miner 2 führt keiner von uns.",
		"Red, Miner zwei soll abbauen.":       "Miner 2 führt keiner von uns.",
		"Nova, Miner 1 soll anhalten":         "Miner 1 führt RED",
		"Nova, Miner soll 20 Eis holen":       "Miner 1 führt RED",
		"Nova, Miner 500 Eis abbauen":         "Miner 1 führt RED",
		"Nova, Autohändler 1 und 2 anhalten.": "",
	} {
		c := n
		if strings.HasPrefix(satz, "Red") {
			c = r
		}
		c.frage = satz
		if got := c.fremderBefehl(); (soll == "") != (got == "") || !strings.Contains(got, soll) {
			t.Errorf("%q: %q", satz, got)
		}
	}
}

// Schiffe und Begleiter benennt jeder Spieler selbst.
func TestBeliebigeNamen(t *testing.T) {
	for _, f := range []struct{ name, satz string }{
		{"Donnervogel", "Donnerfogel zu mir."},
		{"Nachtfalke", "Nachtfalge, greif mein Ziel an."},
		{"Sturmfänger", "Sturmfenger folge mir."},
		{"Millennium", "Milenium folge mir."},
		{"Eisbär", "Eisber folge mir."},
		{"Kestrel", "Kästrel folge mir."},
		{"Black Pearl", "Bleck Pörl, folge mir."},
		{"Rostige Zora", "Kannst du Rostike Sora zu mir schicken"},
		{"Falke 4", "Falke vier folge mir."},
	} {
		n, r, _ := zweiBegleiter(t, &drehbuchModell{}, &drehbuchModell{})
		n.cfg.BegleiterName, r.cfg.BegleiterName = "Lotte", "Brummbär"
		for _, c := range []*Controller{n, r} {
			c.SetzeKollegen([]string{"Lotte", "Brummbär"})
		}
		n.crew.leute = map[string]kollege{}
		// Nur ein Schiff der Liste, unterwegs umbenannt: Der alte Name gilt nicht mehr.
		r.buch.lerne(`{"led_ships":[{"id":1305,"name":"` + f.name + `"}]}`)
		n.meldeCrew()
		r.meldeCrew()
		meine, fremde := n.genannteSchiffe(n.richtigGehoert(f.satz))
		if len(meine) > 0 || len(fremde) != 1 || fremde[0].name != "Brummbär" || textFeld(fremde[0].schiffe[0], "name") != f.name {
			t.Errorf("%s: %q, %v %v", f.name, n.richtigGehoert(f.satz), meine, fremde)
		}
		if meine, _ := r.genannteSchiffe("Wayfarer, folge mir"); len(meine) > 0 {
			t.Errorf("%s: hört noch auf den alten Namen", f.name)
		}
	}
}
