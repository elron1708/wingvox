package companion

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
)

// Bei „Ab und zu“ verstummte der Begleiter ganz.
func TestAbUndZuSagtWichtiges(t *testing.T) {
	c, _ := verkaufsCrew(t, "")
	c.aktuelleAnfrageChat, c.spielerWill = false, false
	werkzeuge := []mcp.Tool{{Name: "say"}}
	jetzt := time.Now().Add(-time.Hour)
	melde := func(ereignis string, spaeter time.Duration) string {
		c.sprueche, c.letzterSpruch = 0, ""
		jetzt = jetzt.Add(spaeter)
		c.letztesSayZeit = jetzt.Add(-spaeter)
		if !c.meldeBeobachtung(context.Background(), werkzeuge, ereignis, jetzt) {
			t.Fatal("kein Alltag:", ereignis)
		}
		return c.letzterSpruch
	}
	schritt := func(s string) string {
		return `{"events":[{"event":"situation","player":{"hull":100},"changed":["mission 7 (Transporter schützen): ` + s + ` - flown by the player (was: Andocken - flown by the player)"]}]}`
	}
	for _, f := range []struct{ ereignis, soll string }{
		{`{"events":[{"event":"situation","changed":["hostile ships near the player: two or three (was: none)"]}]}`, "Achtung, zwei oder drei feindliche"},
		{schritt("Transporter eskortieren: 0:00 / 6:38 (innerhalb von 8 km bleiben)"), "Nächster Schritt für „Transporter schützen“: Transporter eskortieren."},
		{`{"events":[{"event":"situation","changed":["the player's hull is: badly damaged (was: damaged)"],"player":{"hull":31}}]}`, "Deine Hülle ist schwer beschädigt, nur noch 31 Prozent."},
	} {
		if got := melde(f.ereignis, 100*time.Second); !strings.HasPrefix(got, f.soll) {
			t.Errorf("%q statt %q", got, f.soll)
		}
	}
	if got := melde(schritt("Transporter eskortieren: 0:12 / 6:38 (innerhalb von 8 km bleiben)"), 100*time.Second); got != "" {
		t.Error("die Uhr ist keine Neuigkeit:", got)
	}
	if got := melde(schritt("Zurück zur Station"), 30*time.Second); got != "" {
		t.Error("zu frueh:", got)
	}
	if got := melde(`{"events":[{"event":"situation"}]}`, 91*time.Second); !strings.Contains(got, "Zurück zur Station") {
		t.Error("nach der Pause vergessen:", got)
	}
	c.nurAufAnfrage = true
	if got := melde(`{"events":[{"event":"situation","changed":["hostile ships near the player: one (was: none)"]}]}`, time.Hour); got != "" {
		t.Error("nur auf Anfrage heisst still:", got)
	}
}

func TestLaufendeArbeitWirdNichtNeuBefohlen(t *testing.T) {
	c, _ := verkaufsCrew(t, "Autohändler noch am Handel.")
	c.buch.lerne(`{"led_ships":[{"id":2,"name":"Autohändler 1","order":"Auto-Handel","doing":"Sucht Arbeit"},{"id":3,"name":"Autohändler 2","order":"Auto-Handel","doing":"Bringt 84 Waffenkomponenten nach Varna"}]}`)
	laeuft, rest := c.schonDabei(gruppe{"auto_trade", "", c.buch.beimNamen("Autohändler 1 und Autohändler 2")})
	if len(rest) != 1 || rest[0]["name"] != "Autohändler 1" || len(laeuft) != 1 || laeuft[0] != "Autohändler 2 bringt 84 Waffenkomponenten nach Varna." {
		t.Error(laeuft, rest)
	}
	if laeuft, _ := c.schonDabei(gruppe{"auto_mine", "", c.buch.beimNamen("Autohändler 2")}); len(laeuft) > 0 {
		t.Error("andere Arbeit ist ein neuer Befehl")
	}
	c.frage = "Wo befindet sich Autohändler 2?"
	c.buch.lerne(`{"led_ships":[{"id":3,"name":"Autohändler 2","order":"Auto-Handel","sector":5,"sector_name":"Verlan Deep","doing":"Nach Munitionsfabrik: kauft 9 Raketen"}]}`)
	if got := c.schiffsbericht(); !strings.HasPrefix(got, "Autohändler 2 ist jetzt im Sektor Verlan Deep. Es ist unterwegs nach Munitionsfabrik") {
		t.Error(got)
	}
}

func TestAutohandelFragtNurNachHaendlern(t *testing.T) {
	c, _ := verkaufsCrew(t, "Läuft der Autohandel noch normal?")
	c.buch.lerne(`{"led_ships":[{"id":1,"name":"DU Magpie 1","order":"Auto-Bergbau","doing":"Bringt 9 Eis nach Varna"},{"id":2,"name":"Autohändler 1","order":"Auto-Handel","doing":"Bringt 7 Stahl nach Varna"},{"id":3,"name":"Autohändler 2","order":"Halten","doing":"Wartet"}]}`)
	got := c.schiffsbericht()
	if got != "Ja, das läuft.\nAutohändler 1 bringt 7 Stahl nach Varna." {
		t.Error(got)
	}
	if c.untreu("Autohändler 1 hat den Stahl nach Varna gebracht.", got) == "" {
		t.Error("unterwegs ist noch nicht angekommen")
	}
}

func TestNochDabeiIstEineFrage(t *testing.T) {
	for satz, soll := range map[string]bool{"Autohändler noch am Handel.": true, "Magpie noch unterwegs": true, "Schick alle Schiffe her": false, "Bleib noch hier": false, "Autohändler 2 soll handeln": false} {
		if reNochDabei.MatchString(satz) != soll {
			t.Error(satz)
		}
	}
	if gemeinteArbeit("Autohändler noch am Handel.") != "auto_trade" || gemeinteArbeit("Was macht Autohändler 2?") != "" {
		t.Error("gemeinte Arbeit")
	}
}

func TestBildschirmLesen(t *testing.T) {
	c, _ := verkaufsCrew(t, "Warum ist der Knopf da grau?")
	h := &customCallHost{callFn: func(name string, _ map[string]any) (*mcp.ToolResult, error) {
		return textErgebnis(`{"ok":true,"where":"docked","page":"trade","buttons":[{"text":"Verkaufen","grey":true,"reason":"Laderaum leer"}],"texts":["Markt","Eis 12 Cr"]}`), nil
	}}
	c.host = h
	werkzeuge := []mcp.Tool{{Name: "look"}}
	c.cfg.BildschirmAnsehen = true
	got := c.bildschirm(context.Background(), werkzeuge)
	for _, teil := range []string{"page: trade", "reason: Laderaum leer", "Markt | Eis 12 Cr"} {
		if !strings.Contains(got, teil) {
			t.Errorf("%q fehlt in %s", teil, got)
		}
	}
	c.cfg.BildschirmAnsehen = false
	if got := c.bildschirm(context.Background(), werkzeuge); !strings.Contains(got, "nicht ansehen") {
		t.Error(got)
	}
	for satz, soll := range map[string]bool{"Was steht auf meinem Bildschirm?": true, "Warum ist der Knopf grau?": true, "Was siehst du?": true, "Was steht im Auftrag?": false, "Drück den Knopf": false} {
		if reBildschirm.MatchString(satz) != soll {
			t.Error(satz)
		}
	}
}

func TestStorytellerNachDerSitzung(t *testing.T) {
	c, err := New(config.Config{BegleiterName: "Storyteller", Anbieter: "ollama", Modell: "x"}, &fakeHost{}, &plapperModell{})
	if err != nil {
		t.Fatal(err)
	}
	c.erz.lerne(`{"players_name":"Kim","people":[{"key":"a","name":"Ada Brandt"},{"key":"b","name":"Bo Lind"}]}`)
	c.erz.lerne(`{"events":[{"event":"ship_destroyed","their_fate":"dead with their ship","who":{"person":"a","name":"Ada Brandt"}}]}`)
	if l := c.erz.bekannteFiguren(); len(l) != 1 || l[0].name != "Bo Lind" {
		t.Fatal("die Tote spricht noch")
	}
	auftrag := c.ruhigeAufgabe(context.Background(), nil, map[string]any{"event": "mission_completed", "title": "Eis liefern"}, nil)
	if !strings.Contains(auftrag, "Bo Lind") || !strings.Contains(auftrag, "lobt Kim") {
		t.Error(auftrag)
	}
	args := map[string]any{}
	_ = json.Unmarshal([]byte(`{"actions":[{"do":"order","ship":5,"order":"follow","target":"Kim"}]}`), &args)
	c.richteAktionen(args)
	if a := args["actions"].([]any)[0].(map[string]any); a["target"] != "player" {
		t.Error(a)
	}
	if got := eigeneErlebnisse(`{"happened_newest_first":["[2 min] sector_owner_changed: Saradun","[1 min] docked: Varna"]}`); got != "newest first: docked: Varna" {
		t.Error(got)
	}
	if !strings.Contains(antwortAbsicht("Du wirst drauf gehen."), "droht") {
		t.Error("Drohung nicht erkannt")
	}
}

func TestLangsameKIWirdErkannt(t *testing.T) {
	jetzt := time.Now()
	t.Cleanup(func() { merkeTempo(time.Second, 100, jetzt) })
	if !merkeTempo(10*time.Second, 50, jetzt) || !kiIstLangsam(jetzt) || merkeTempo(10*time.Second, 50, jetzt) {
		t.Error("langsame KI nicht erkannt oder doppelt gemeldet")
	}
	if merkeTempo(time.Second, 60, jetzt); kiIstLangsam(jetzt) {
		t.Error("wieder schnell")
	}
}
