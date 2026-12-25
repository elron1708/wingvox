package companion

import (
	"fmt"
	"strings"
	"testing"

	"galaxyspar/internal/config"
	"galaxyspar/internal/provider"
)

const evDreiSchiffe = `{"ok":true,"events":[{"event":"situation","credits":48250,"led_ships":[{"id":7,"name":"Magpie","class":"miner","hull":100},{"id":12,"name":"Kestrel","class":"fighter","hull":41},{"id":15,"name":"Iron Duke","class":"freighter","hull":90}]}]}`

func flottenbuch() bordbuch {
	b := bordbuch{}
	b.lerne(evDreiSchiffe)
	return b
}

func TestWenDerSpielerMeint(t *testing.T) {
	for frage, soll := range map[string]string{
		"Kestrel, folge mir":                          "[12]",
		"Kestrell, komm mit":                          "[12]",
		"Magpei soll Eis holen":                       "[7]",
		"iron duke, dock an":                          "[15]",
		"Der Jäger soll angreifen":                    "[12]",
		"Schick den Frachter nach Varna":              "[15]",
		"Greif den Jäger an":                          "[]", // ein Feind
		"Miner, bau Eis ab":                           "[7]",
		"Alle Schiffe anhalten":                       "[12 15 7]",
		"Alle außer Kestrel sollen mir folgen":        "[15 7]",
		"Alle bis auf Kestrel und Magpie zurück":      "[15]",
		"Everyone except Magpie follow me":            "[12 15]",
		"Magpie soll alle Container einsammeln":       "[7]",
		"Greif alle Piraten an":                       "[]",
		"Wo verkaufe ich Eis am besten?":              "[]",
		"Reicht das Geld für einen Frachter?":         "[]",
		"Magpie und Kestrel, folgt mir":               "[12 7]",
		"Das ist ja wie im Märchen, kesseln wir ein?": "[]",
	} {
		b := flottenbuch()
		ids := []string{}
		for _, s := range b.genannte(frage) {
			ids = append(ids, fmt.Sprint(s["id"]))
		}
		if ist := fmt.Sprint(ids); ist != soll {
			t.Errorf("%q: ist %s, soll %s", frage, ist, soll)
		}
	}
}

func TestVerbotUndBedingung(t *testing.T) {
	for frage, soll := range map[string]bool{
		"Kestrel, greif auf keinen Fall an!":              true,
		"Kestrel, do not attack":                          true,
		"Kestrel, greif nicht an, sondern folge mir":      false,
		"Vergiss nicht, Kestrel zur Reparatur zu bringen": false,
		"Kestrel, folge mir":                              false,
		"Wenn du nicht folgen kannst, bleib stehen":       false,
		"Warum greifst du nicht an?":                      false,
	} {
		if ist := nurVerbot(frage); ist != soll {
			t.Errorf("%q: ist %v, soll %v", frage, ist, soll)
		}
	}
	for frage, soll := range map[string]bool{
		"Kestrel, folge mir":                          true,
		"Wenn Piraten kommen, soll Kestrel angreifen": false,
		"Kestrel, greif nicht an":                     false,
		"Alle Schiffe anhalten":                       true,
	} {
		c := Controller{frage: frage, buch: flottenbuch()}
		if ist := c.istBefehl(); ist != soll {
			t.Errorf("Befehl %q: ist %v, soll %v", frage, ist, soll)
		}
	}
}

func TestRechnung(t *testing.T) {
	for frage, soll := range map[string]string{
		"Reicht unser Geld für einen Frachter, der 60000 Credits kostet?": "fehlen 11750",
		"Können wir uns das für 12.500 Credits leisten?":                  "bleiben 35750",
		"Reichen unsere Credits für 45k?":                                 "bleiben 3250",
		"Haben wir genug Geld für 1,5 Millionen?":                         "fehlen 1451750",
		"Wie viel Geld haben wir?":                                        "",
		"Kestrel, greif Nummer 3100 an":                                   "",
	} {
		c := Controller{frage: frage, buch: flottenbuch()}
		c.cfg.Sprache = "de"
		if ist := c.rechnung(); (soll == "") != (ist == "") || !strings.Contains(ist, soll) {
			t.Errorf("%q: %q", frage, ist)
		}
	}
}

func TestZusammenhangUndAusnahmen(t *testing.T) {
	folge := func(id string) provider.ToolCall {
		return ruf("order", `{"ship":`+id+`,"action":"follow_player"}`)
	}
	sag := func(s string) provider.ToolCall { return ruf("say", `{"text":"`+s+`"}`) }
	for _, f := range []struct {
		name      string
		fragen    []string
		antworten []*provider.Response
		soll      string
	}{
		{"sie ist das zuletzt besprochene Schiff", []string{"Wie geht es Kestrel?", "Dann soll sie mir folgen"},
			[]*provider.Response{antwort(sag("Hülle 41 Prozent.")), antwort(folge("7"), sag("Sie folgt."))},
			`say{"text":"Hülle 41 Prozent."}|state|order{"action":"follow_player","ship":12}|say{"text":"Sie folgt."}`},
		{"ausgenommenes Schiff bleibt", []string{"Alle außer Kestrel sollen mir folgen"},
			[]*provider.Response{antwort(folge("12"), folge("7"), folge("15"), sag("Wir folgen."))},
			`order{"action":"follow_player","ship":7}|order{"action":"follow_player","ship":15}|say{"text":"Wir folgen."}`},
		{"Verbot haelt den Befehl auf", []string{"Kestrel, greif auf keinen Fall an!"},
			[]*provider.Response{antwort(ruf("order", `{"ship":12,"action":"attack"}`)), antwort(sag("Verstanden."))},
			`say{"text":"Verstanden."}`},
		{"Anhalten geht trotz Verbot", []string{"Kestrel, greif nicht weiter an!"},
			[]*provider.Response{antwort(ruf("order", `{"ship":12,"action":"stop"}`), sag("Ich breche ab."))},
			`order{"action":"stop","ship":12}|say{"text":"Ich breche ab."}`},
	} {
		t.Run(f.name, func(t *testing.T) {
			m := &drehbuchModell{antworten: append([]*provider.Response{{Text: "STILL"}}, f.antworten...)}
			ereignisse := []string{evDreiSchiffe}
			for _, frage := range f.fragen {
				ereignisse = append(ereignisse, evSpieler(frage))
			}
			_, rufe := spiele(t, config.Config{Anbieter: "ollama"}, m, nil, ereignisse...)
			if got := strings.TrimPrefix(strings.Join(rufe, "|"), "state|"); got != f.soll {
				t.Errorf("\n ist  %s\n soll %s", got, f.soll)
			}
		})
	}
}

func TestGemerktesBleibt(t *testing.T) {
	c := Controller{frage: "Merk dir: Treffpunkt ist Port Ossian", buch: flottenbuch()}
	c.merkeGespraech()
	if !strings.Contains(c.buch.text("de"), "Port Ossian") {
		t.Fatal("Notiz fehlt in der Lage")
	}
	for i := range 10 {
		c.frage = fmt.Sprintf("Merk dir Nummer %d", i)
		c.merkeGespraech()
	}
	if len(c.buch.notizen) != 6 {
		t.Fatalf("hoechstens sechs Notizen: %d", len(c.buch.notizen))
	}
}

func TestSchadensstandUndSprache(t *testing.T) {
	c := Controller{frage: "Wenn Kestrel beschädigt ist, schick sie zur Reparatur", buch: flottenbuch()}
	c.cfg.Sprache = "de"
	if ist := c.absicht(); !strings.Contains(ist, "Bedingung") || !strings.Contains(ist, "nur noch 41 Prozent") {
		t.Error(ist)
	}
	c.frage = "Wenn Magpie beschädigt ist, soll sie warten"
	if ist := c.absicht(); !strings.Contains(ist, "Magpie ist unbeschädigt") {
		t.Error(ist)
	}
	if en := c.buch.text("en"); !strings.Contains(en, "damaged, only 41 % hull") || strings.Contains(en, "beschädigt") {
		t.Error(en)
	}
}
