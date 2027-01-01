package companion

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
)

// fernerSpielstand hat mehr Sektoren, als auf eine Karte passen.
func fernerSpielstand(t *testing.T) (*Controller, []mcp.Tool, *int) {
	karten := 0
	sektor := func(i int) string {
		return fmt.Sprintf(`{"id":%d,"name":"Ort %d","jumps":%d,"stations":[{"id":%d,"name":"Ort %d-Werk 1"}]}`, i, i, i-1, 1000+i, i)
	}
	host := &customCallHost{callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
		switch name {
		case "state":
			return textErgebnis(`{"ok":true,"state":{"player_ship":{"id":1,"name":"Komet","sector":1},"led_ships":[{"id":7,"name":"Falke (ex-BRV)","order":"Schützen · Komet","doing":"Schützt"},{"id":8,"name":"Zirkon (ex-BRV)","doing":"Patrouilliert","order":"Patrouille"}]}}`), nil
		case "map":
			karten++
			von := 1
			if args["from"] != nil {
				fmt.Sscan(fmt.Sprint(args["from"]), &von)
			}
			var s []string
			for i := von; i < von+60 && i <= 100; i++ {
				s = append(s, sektor(i))
			}
			return textErgebnis(fmt.Sprintf(`{"ok":true,"map":{"from":%d,"sectors":[%s],"sectors_total":100}}`, von, strings.Join(s, ","))), nil
		}
		return textErgebnis(`{"ok":true}`), nil
	}}
	c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: "Nova"}, host, &drehbuchModell{})
	if err != nil {
		t.Fatal(err)
	}
	tools := []mcp.Tool{{Name: "say"}, {Name: "order"}, {Name: "state"}, {Name: "map"}}
	c.frischeLage(context.Background(), tools)
	return c, tools, &karten
}

func TestOrteAuchWeitWeg(t *testing.T) {
	c, tools, karten := fernerSpielstand(t)
	ctx := context.Background()
	if id := c.sucheOrt(ctx, tools, "station", "Ort 90 Werk eins"); fmt.Sprint(id) != "1090" || *karten != 2 {
		t.Errorf("%v nach %d Karten", id, *karten)
	}
	if id := c.sucheOrt(ctx, tools, "station", "Ort 90-Werk 2"); id != nil {
		t.Errorf("falsche Station %v", id)
	}
	if *karten > 2+hoechstKarten {
		t.Errorf("%d Karten", *karten)
	}
	for frage, soll := range map[string]string{
		"In welchem System liegt Ort 90-Werk 1?":         "Ort 90-Werk 1 liegt im Sektor Ort 90.",
		"In welchem Sektor liegt Ort 3-Werk 1?":          "Ort 3-Werk 1 liegt im Sektor Ort 3. Das sind 2 Sprünge von dir.",
		"Gibt es ein System mit dem Namen Ort 5?":        "Den Sektor Ort 5 gibt es auf deiner Karte.",
		"Gibt es ein System mit dem Namen Wolkenheim?":   "„Wolkenheim“ finde ich auf der Karte nicht",
		"In welchem System liegt Ort 90-Werk 4?":         "„Ort 90-Werk 4“ finde ich auf der Karte nicht",
		"Wo ist Falke?":                                  "",
		"Wo ist eigentlich das Problem?":                 "",
		"Wo finde ich die Einstellungen für die Tasten?": "",
	} {
		c.frage = frage
		if ist := c.ortsAuskunft(ctx, tools); soll == "" && ist != "" || !strings.Contains(ist, soll) {
			t.Errorf("%q: %q", frage, ist)
		}
	}
}

func TestFrageUndWiderspruchSindKeinBefehl(t *testing.T) {
	c, tools, _ := fernerSpielstand(t)
	schiff := c.buch.beimNamen("Falke")
	if len(schiff) != 1 || len(c.buch.beimNamen("Was macht Zirkon (ex-BRV)? (BRV-1)")) != 1 {
		t.Fatal("Schiff mit Zusatz nicht gefunden")
	}
	for satz, befehl := range map[string]bool{
		"Wie geht's der Falke?":             false,
		"Was tut Falke (ex-BRV)? (BRV-167)": true,
		"Das ist teilweise falsch. Sie hat einen Undock Befehl, weil sie handelt.":       false,
		"Hast du aber nicht. Falke steht noch da.":                                       false,
		"Das ist falsch, Falke soll mich beschützen":                                     true,
		"Falke, beschütz mich":                                                           true,
		"Was macht Falke da, schick sie zu mir!":                                         true,
		"Wie wär's, wenn Falke mich beschützt?":                                          true,
		"Nur das falsche Ziel hast du ausgewählt, das falsche Schiff hast du geschickt.": false,
	} {
		if strings.HasPrefix(satz, "Was tut") {
			befehl = false
		}
		c.frage = satz
		d := c.nurGefragt(&deutung{art: artBefehl, auftraege: []auftrag{{schiff[0], "protect", ""}}})
		if (d.art == artBefehl) != befehl {
			t.Errorf("%q wurde %s", satz, d.art)
		}
	}
	c.frage, c.besprochen, c.besprochenAm = "Das stimmt nicht.", "7", time.Now()
	nennt(t, c.zweifelAntwort(context.Background(), tools, time.Now()), "Falke", "„Schützen · Komet“")
	c.besprochenAm = time.Now().Add(-time.Hour)
	if s := c.zweifelAntwort(context.Background(), tools, time.Now()); s != "" {
		t.Errorf("weiß nicht mehr, worum es ging: %q", s)
	}
	for frage, fremd := range map[string]bool{"Was macht Quarz?": true, "Was macht Falke?": false, "Was macht der Handel?": false, "Wie geht's dir?": false, "Was macht Komet?": false, "Was macht Nova?": false} {
		c.frage = frage
		if (c.unbekanntesSchiff() != "") != fremd {
			t.Errorf("%q: %q", frage, c.unbekanntesSchiff())
		}
	}
}

func TestStationStattSpielerSchuetzen(t *testing.T) {
	c, tools, _ := fernerSpielstand(t)
	schiff := c.buch.beimNamen("Falke")[0]
	pruefe := func(satz, was, befehl, rest, absage string) {
		c.frage = satz
		d := &deutung{art: artBefehl, auftraege: []auftrag{{schiff, "protect", was}}}
		text := c.klaereSchutz(context.Background(), tools, d)
		if absage != "" {
			nennt(t, text, absage)
			return
		}
		if a := d.auftraege[0]; text != "" || a.befehl != befehl || a.was != rest {
			t.Errorf("%q: %q %+v", satz, text, a)
		}
	}
	pruefe("Falke soll Ort 9-Werk 1 schützen", "Ort 9-Werk 1", "protect_station", "Ort 9-Werk 1", "")
	pruefe("Falke soll Ort 9-Werk 3 schützen", "Ort 9-Werk 3", "", "", "„Ort 9-Werk 3“ finde ich nicht")
	pruefe("Falke soll Ort 9-Werk 1 schützen", "", "protect_station", "Ort 9-Werk 1", "") // das Modell liess das Ziel weg
	pruefe("Falke soll Ort 9-Werk 3 schützen", "", "", "", "Diese Station finde ich nicht")
	pruefe("Falke soll Zirkon schützen", "Zirkon", "protect", "Zirkon", "")
	pruefe("Falke, schütz mich", "mich", "protect", "", "")
	pruefe("Falke, pass auf", "Spieler", "protect", "", "")
}

func TestAnfuehrungszeichenBleibenPaarweise(t *testing.T) {
	for ein, aus := range map[string]string{
		"„Quarz“ finde ich nicht.": "„Quarz“ finde ich nicht.",
		"„Wir fliegen los.“":       "Wir fliegen los.",
		"\"Wir fliegen los.\"":     "Wir fliegen los.",
	} {
		if r := ohneRandzeichen(ein); r != aus {
			t.Errorf("%s: %s", ein, r)
		}
	}
}

func TestFalschesZielWirdNichtBestaetigt(t *testing.T) {
	c, _, _ := fernerSpielstand(t)
	falke := c.buch.beimNamen("Falke")[0]
	pruefe := func(order, was string, zusatz map[string]any, falsch bool) {
		t.Helper()
		c.merkeEingetragen(`{"ok":true,"ship":{"id":7,"order":"` + order + `"}}`)
		if ist := c.falschesZiel(falke, was, zusatz); (ist != "") != falsch {
			t.Errorf("%s: %q", order, ist)
		}
	}
	station := map[string]any{"station": 1009.0}
	pruefe("Schützen · Komet", "Ort 9-Werk 1", station, true)
	pruefe("Station schützen · Ort 9-Werk 1", "Ort 9-Werk 1", station, false)
	pruefe("Schützen · Zirkon (ex-BRV)", "Ort 9-Werk 1", station, true)
	pruefe("Schützen · Komet", "", map[string]any{"target": 1.0}, false)
	pruefe("Patrouille", "", nil, false)
}
