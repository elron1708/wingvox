package companion

import (
	"context"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/config"
)

func lagebildProbe(t *testing.T) *Controller {
	t.Helper()
	c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: "Kim"}, &customCallHost{}, &drehbuchModell{})
	if err != nil {
		t.Fatal(err)
	}
	c.buch.spieler = map[string]any{"id": 99.0, "name": "Komet", "sector_name": "Ostheim"}
	c.buch.schiffe = map[string]map[string]any{
		"1": {"id": 1.0, "name": "Luchs", "class": "Jäger", "order": "escort", "doing": "Folgt dem Spieler", "hull": 40.0, "missiles": 0.0, "sector_name": "Ostheim"},
		"2": {"id": 2.0, "name": "Miner 7", "class": "Miner", "order": "hold", "doing": "Hält Position", "hull": 100.0, "cargo_free_m3": 300.0, "sector_name": "Ostheim"},
	}
	c.buch.gegendMerken([]any{map[string]any{"sector": map[string]any{"name": "Ostheim", "owner": "Nebelbund"},
		"stations": []any{map[string]any{"name": "Ostheim Außenposten"}}, "ships": []any{map[string]any{"name": "Räuber", "stance": "hostile"}}}})
	return c
}

func TestGesamtlageZaehltUndVergleicht(t *testing.T) {
	c := lagebildProbe(t)
	text := c.gesamtlage(context.Background(), nil)
	for _, da := range []string{"Du führst 2 Schiffe, mit dem Schiff des Spielers sind es 3", "Ohne Aufgabe, warten nur (1): Miner 7", "Am stärksten beschädigt: Luchs mit 40",
		"Keine Raketen mehr (1): Luchs", "Am meisten freien Laderaum: Miner 7 mit 300", "gehört: Nebelbund", "Feinde in Sicht (1): Räuber"} {
		if !strings.Contains(text, da) {
			t.Errorf("%q fehlt in:\n%s", da, text)
		}
	}
}

func TestVerlaufNenntErstenUndLetzte(t *testing.T) {
	c := lagebildProbe(t)
	for _, s := range []string{"eins", "zwei", "drei", "vier", "fünf", "sechs", "sieben", "acht"} {
		c.frage = "Satz " + s
		c.merkeGesagtes("gut", time.Now())
	}
	text := c.verlauf(time.Now())
	if !strings.Contains(text, "als Erstes. Spieler: „Satz eins") || !strings.Contains(text, "gerade eben. Spieler: „Satz acht") || strings.Contains(text, "Satz zwei") {
		t.Fatal(text)
	}
}

func TestHaltRegeln(t *testing.T) {
	for satz, soll := range map[string]string{
		"Miner 7, genug gefaulenzt":              "auto_mine",
		"Miner 7, bleib stehen":                  "hold",
		"Miner 7, warte am Außenposten auf mich": "dock Ostheim Außenposten",
		"Miner 7 bleibt am Außenposten":          "hold",
		"Miner 7, Schluss mit der Arbeit":        "hold",
	} {
		c := lagebildProbe(t)
		c.angebot = []befehlsart{{wort: "dock"}, {wort: "fly_to"}, {wort: "auto_mine"}}
		c.frage = satz
		d := &deutung{art: artBefehl, auftraege: []auftrag{{c.buch.schiffe["2"], "hold", ""}}}
		c.haltRegeln(d)
		if hat := strings.TrimSpace(d.auftraege[0].befehl + " " + d.auftraege[0].was); hat != soll {
			t.Errorf("%s: %s statt %s", satz, hat, soll)
		}
	}
}

func TestStehtHerum(t *testing.T) {
	for satz, fragt := range map[string]bool{"Miner 7 döst schon wieder": true, "Luchs war mal mein bestes Schiff": false, "Was macht Miner 7?": false} {
		c := lagebildProbe(t)
		c.frage = satz
		if n := c.stehtHerum(&deutung{art: artPlausch}); (n != nil) != fragt {
			t.Errorf("%s: %v", satz, n)
		}
	}
}

func TestRechnungen(t *testing.T) {
	if r := rechnungen("wenn ich 8.000 ausgebe", "Konto 48.250 Credits"); !strings.Contains(r+" ", " 40250 ") {
		t.Fatal(r)
	}
}
