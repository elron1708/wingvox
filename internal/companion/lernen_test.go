package companion

import (
	"context"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/wissen"
	"os"
	"strings"
	"testing"
	"time"
)

func lernCrew(t *testing.T) *Controller {
	t.Helper()
	c, _ := verkaufsCrew(t, "")
	c.SetzeKonfigurationspfad(t.TempDir() + "/config.json")
	return c
}

func (c *Controller) hoere(satz, art, befehl, thema string, jetzt time.Time) {
	c.frage = satz
	c.lern.gehoert++
	d := &deutung{art: art, thema: thema}
	if befehl != "" {
		d.auftraege = []auftrag{{schiff: c.gefuehrteListe()[0], befehl: befehl}}
	}
	c.lerneAusKorrektur(d, jetzt)
}

func TestLerntAusKorrektur(t *testing.T) {
	c := lernCrew(t)
	jetzt := time.Now()
	c.hoere("Schick die Händler los", artBefehl, "fly_to", "", jetzt)
	c.hoere("Nein, die sollen handeln", artBefehl, "auto_trade", "", jetzt.Add(20*time.Second))

	// Nach einem Neustart steht es in der Datei.
	d := lernCrew(t)
	d.SetzeKonfigurationspfad(c.konfigurationspfad())
	d.frage = "Schick mal die Händler los"
	if h := d.lernHinweis(d.frage); !strings.Contains(h, "auto_trade") {
		t.Fatalf("kein Hinweis: %q", h)
	}
	got := d.wendeGelerntesAn(&deutung{art: artPlausch})
	if got.art != artBefehl || len(got.auftraege) == 0 || got.auftraege[0].befehl != "auto_trade" {
		t.Errorf("gelernter Befehl gilt nicht: %+v", got)
	}
	for _, anders := range []string{"Schick die Händler nicht los", "Wann schickst du die Händler los?", "Alle Schiffe sofort zu mir", "Schick die Piraten in die Hölle"} {
		if g, note := d.gelerntZu(anders); note >= aehnlichGenug {
			t.Errorf("%q gilt faelschlich als %+v (%.2f)", anders, g, note)
		}
	}

	if got := d.wendeGelerntesAn(nil); got == nil || got.art != artBefehl {
		t.Error("auch was das Modell nicht versteht, gilt nach dem Lernen")
	}

	d.frage = "Vergiss alles, was du gelernt hast"
	if _, gemeint := d.vergissGelerntes(); !gemeint || len(d.lern.liste) != 0 {
		t.Error("nicht vergessen")
	}
	if _, err := os.Stat(d.gelerntPfad()); !os.IsNotExist(err) {
		t.Error("Datei ist noch da")
	}
}

func TestLerntNurBeiKlarerKorrektur(t *testing.T) {
	jetzt := time.Now()
	for name, f := range map[string]func(c *Controller){
		"umentschieden": func(c *Controller) {
			c.hoere("Schick die Händler los", artBefehl, "auto_trade", "", jetzt)
			c.hoere("Nein, die sollen doch lieber anhalten", artBefehl, "hold", "", jetzt)
		},
		"zu spaet": func(c *Controller) {
			c.hoere("Schick die Händler los", artBefehl, "hold", "", jetzt)
			c.hoere("Nein, die sollen handeln", artBefehl, "auto_trade", "", jetzt.Add(5*time.Minute))
		},
		"anderer Satz dazwischen": func(c *Controller) {
			c.hoere("Schick die Händler los", artBefehl, "hold", "", jetzt)
			c.lern.gehoert++ // ein Knopf, den Wingvox ohne die KI ausgefuehrt hat
			c.hoere("Nein, die sollen handeln", artBefehl, "auto_trade", "", jetzt)
		},
		"kein Widerspruch": func(c *Controller) {
			c.hoere("Schick die Händler los", artBefehl, "hold", "", jetzt)
			c.hoere("Magpie soll handeln", artBefehl, "auto_trade", "", jetzt)
		},
		"schon richtig verstanden": func(c *Controller) {
			c.hoere("Schick die Händler los", artBefehl, "auto_trade", "", jetzt)
			c.hoere("Nein, beide sollen handeln", artBefehl, "auto_trade", "", jetzt)
		},
		"Ort gehoert dazu": func(c *Controller) {
			c.hoere("Bring sie weg", artBefehl, "hold", "", jetzt)
			c.hoere("Nein, die sollen nach Varna", artBefehl, "fly_to", "", jetzt)
		},
	} {
		c := lernCrew(t)
		if f(c); len(c.lern.liste) != 0 {
			t.Errorf("%s: gelernt %+v", name, c.lern.liste)
		}
	}
}

func TestErklaerungImZweitenAnlaufUndWiderspruch(t *testing.T) {
	c := lernCrew(t)
	jetzt := time.Now()
	c.hoere("Lasst es krachen", artBefehl, "attack", "", jetzt)
	c.hoere("Nein, falsch", artPlausch, "", "", jetzt)
	c.hoere("Ich meinte, ihr sollt Erz abbauen", artBefehl, "auto_mine", "", jetzt)
	if len(c.lern.liste) != 1 || c.lern.liste[0].Befehl != "auto_mine" {
		t.Fatalf("Erklaerung im zweiten Anlauf verloren: %+v", c.lern.liste)
	}
	c.hoere("Lasst es krachen", artBefehl, "auto_mine", "", jetzt)
	c.hoere("Falsch, ihr sollt warten", artBefehl, "hold", "", jetzt)
	if len(c.lern.liste) != 0 {
		t.Errorf("Widerspruch muss das Gelernte loeschen: %+v", c.lern.liste)
	}
}

func TestFigurHatImmerEtwasZuErzaehlen(t *testing.T) {
	c := lernCrew(t)
	c.merkeNeuigkeiten(nil, []map[string]any{{"event": "sector_owner_changed", "name": "Sarynos", "new": "Axiom"}},
		map[string]any{"enemies_within_40_km": 2.0, "sector_name": "Braiasha"})
	f := &figur{name: "Kira"}
	a := c.antwortPlan(map[string]any{}, f, "Was weißt du?")
	b := c.antwortPlan(map[string]any{}, f, "Was weißt du noch? Erzähl!")
	nennt(t, a+b, "Sarynos", "Braiasha")
	if a == b {
		t.Error("zweimal dieselbe Neuigkeit")
	}
	if !strings.Contains(c.antwortPlan(map[string]any{}, f, "Was weißt du?"), "nichts Neues") {
		t.Error("ohne Neuigkeit muss sie es zugeben")
	}
}

func TestSpielregelOderLage(t *testing.T) {
	for frage, regel := range map[string]bool{
		"Was passiert, wenn ich einen Auftrag versemmel?": true, "Wie kapere ich ein Schiff?": true, "Wie benutz ich den Laser?": true, "Wann muss ich meine Leute bezahlen?": true,
		"Welche Aufträge gibt es hier?": false, "Wie lange habe ich noch?": false, "Wie viel hab ich geladen?": false, "Wie geht es den Schiffen?": false, "Was ist mit meinem Schiff los?": false,
	} {
		if reSpielregel.MatchString(frage) != regel {
			t.Errorf("%s: %v", frage, !regel)
		}
	}
	if reAnDich.MatchString("Gibts nen Autopiloten, der für mich landet?") || !reAnDich.MatchString("Kannst du handeln?") {
		t.Error("Anrede falsch erkannt")
	}
	if got := gesprochen("Stationen: Abdocken:\nKlicke auf Abdocken.\nFertig: Du fliegst."); got != "Klicke auf Abdocken.\nFertig: Du fliegst." {
		t.Errorf("Ueberschrift bleibt stehen: %q", got)
	}
}

func TestOhneKorrekturwort(t *testing.T) {
	for satz, soll := range map[string]string{
		"Das meinte ich nicht, ihr sollt euch zurückziehen": "ihr sollt euch zurückziehen",
		"Nein, die sollen handeln":                          "die sollen handeln",
		"Nein, falsch":                                      "Nein, falsch",
		"No trading today please":                           "No trading today please",
		"Ich meinte ihr sollt anhalten":                     "ihr sollt anhalten",
		"Nebel zieht auf, Leute":                            "Nebel zieht auf, Leute",
	} {
		if got := ohneKorrekturwort(satz); got != soll {
			t.Errorf("%q: %q", satz, got)
		}
	}
}

func TestSiehNaechsteSeite(t *testing.T) {
	c, _ := verkaufsCrew(t, "Wie kapere ich ein Schiff?")
	c.model = &drehbuchModell{antworten: antwortenSatz(`{"seiten":[1]}`)}
	c.seiten = []wissen.Seite{{Kapitel: "Crew", Titel: "Kapern", Text: "Größere Schiffe nimmst du durch Entern: siehe nächste Seite."}, {Kapitel: "Crew", Titel: "Entern", Text: "Schalte den Schild aus und schicke Marines."}}
	got := c.handbuchText(context.Background(), nil)
	nennt(t, got, "durch Entern.", "Marines")
	if strings.Contains(got, "nächste Seite") {
		t.Errorf("Verweis steht noch da: %s", got)
	}
}

func TestErfundeneVerneinungWirdWiederholt(t *testing.T) {
	c, _ := verkaufsCrew(t, "Wo stelle ich den Preis ein?")
	c.gelesen = []wissen.Seite{{Titel: "Preise"}}
	runden := 0
	antwort, _ := c.beantworteSpielfrage(context.Background(), nil, "Auf dem Handelsreiter legst du den Preis fest.", func(string) string {
		runden++
		if runden == 1 {
			return "Der Preis ist nicht einstellbar."
		}
		return "Auf dem Handelsreiter."
	})
	if runden != 2 || antwort != "Auf dem Handelsreiter." {
		t.Errorf("%d Runden: %s", runden, antwort)
	}
}

func TestTastenlisteWirdNieVorgelesen(t *testing.T) {
	liste := "Überblick:\nmap: \"Karte\", key [M] missions: \"Missionen\", key [J] empire: \"Imperium\", key [P]"
	if got := gesprochen(liste); got != "" {
		t.Errorf("vorgelesen: %s", got)
	}
	if got := gesprochen("Karte:\nDrücke [M]."); got != "Drücke [M]." {
		t.Errorf("zu viel weggelassen: %s", got)
	}
}

func TestRatIstKeinBefehl(t *testing.T) {
	for satz, rat := range map[string]bool{
		"Sollen wir den Piraten angreifen?": true, "Nova, soll ich verkaufen?": true, "Should we attack?": true,
		"Sollen die Händler anhalten?": false, "Magpie soll angreifen": false, "Greif den Piraten an": false,
	} {
		if got := reSollenWir.MatchString(satz); got != rat {
			t.Errorf("%q als Rat erkannt: %v", satz, got)
		}
	}
	for satz, einbau := range map[string]bool{"Bau bei Magpie einen besseren Schild ein": true, "Tausch das Triebwerk aus": true, "Kestrel, reparier dein Triebwerk": false} {
		if got := reEinbauen.MatchString(satz) && !reReparieren.MatchString(satz); got != einbau {
			t.Errorf("%q als Einbau erkannt: %v", satz, got)
		}
	}
}

func TestFrageWasDasSpielErlaubt(t *testing.T) {
	for frage, thema := range map[string]string{"Kann ich Fracht über Bord werfen?": "game", "Kann ich noch was laden?": "own", "Wie voll ist mein Tank?": "own", "Mein Laser ist zu heiß, was tun?": "game", "Wie viel Ladung hab ich?": "own", "Wie stoße ich überflüssige Ladung ab?": "game", "My turrets are not shooting, why?": "game", "Woher weiß ich, welches Material der Werft fehlt?": "game", "Woran liegt das, dass mein Laser nicht schießt?": "game"} {
		c, _ := verkaufsCrew(t, frage)
		if got := c.themaZu("own"); got != thema {
			t.Errorf("%s: %s", frage, got)
		}
	}
}

func TestSacheStehtImText(t *testing.T) {
	text := "Drücke 1, um Andockerlaubnis zu bekommen. Fracht wirfst du im All ab."
	for frage, da := range map[string]bool{"Kann ich auf Planeten landen?": false, "Kann ich Fracht abwerfen?": true, "Can i drop it?": true} {
		if nenntSache(text, frage) != da {
			t.Errorf("%s: %v", frage, !da)
		}
	}
}

func TestBeschwerdeIstKeinReparaturauftrag(t *testing.T) {
	deutung := `{"sinn":"Waffe geht nicht","art":"order","thema":"ships","orders":[{"ship":"DU Magpie 1","order":"repair_modules","what":"Waffe"}]}`
	for frage, art := range map[string]string{"Die Türme an meiner Fregatte ballern einfach nicht los": artFrage, "Der Antrieb geht nicht, reparier ihn": artBefehl} {
		c, _ := verkaufsCrew(t, frage)
		c.model = &drehbuchModell{deutungen: []string{deutung}}
		if d := c.deute(context.Background(), []mcp.Tool{spielOrderGanz}); d == nil || d.art != art {
			t.Errorf("%s: %+v", frage, d)
		}
	}
}

func TestWozuFrageIstKeinePlauderei(t *testing.T) {
	c := &Controller{frage: "Wozu ist die Ehre gut?"}
	if thema := c.themaZu("other"); thema != "game" {
		t.Errorf("Thema = %q, erwartet game", thema)
	}
	for _, satz := range []string{"Meine Raketen sind alle, was mach ich?", "Der Laser ist aus, was nun?"} {
		if !reWasTun.MatchString(satz) {
			t.Errorf("nicht als Bitte um Rat erkannt: %s", satz)
		}
	}
	if reWasTun.MatchString("Magpie, mach was ich sage") {
		t.Error("Befehl als Bitte um Rat gelesen")
	}
}
