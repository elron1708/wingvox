package companion

import (
	"strings"
	"testing"

	"galaxyspar/internal/config"
	"galaxyspar/internal/provider"
)

const evZwei = `{"ok":true,"events":[{"event":"situation","led_ships":[{"id":7,"name":"Magpie","hull":100},{"id":12,"name":"Kestrel","hull":41}]}]}`

func evSpieler(text string) string {
	return `{"ok":true,"events":[{"event":"chat","from":"the player","text":"` + text + `"}]}`
}

func TestAbsicherungKleinerModelle(t *testing.T) {
	folge := func(id string) provider.ToolCall {
		return ruf("order", `{"ship":`+id+`,"action":"follow_player"}`)
	}
	sag := func(s string) provider.ToolCall { return ruf("say", `{"text":"`+s+`"}`) }
	faelle := []struct {
		name, frage string
		antworten   []*provider.Response
		soll        string
	}{
		{"falsches Schiff wird berichtigt", "Kestrel, folge mir", []*provider.Response{antwort(folge("7"), sag("Kestrel folgt."))},
			`order{"action":"follow_player","ship":12}|say{"text":"Kestrel folgt."}`},
		{"Zusage ueber ein Schiff ohne Befehl", "Magpie, folge mir", []*provider.Response{antwort(sag("Magpie folgt dir.")), antwort(folge("7"), sag("Magpie folgt dir."))},
			`order{"action":"follow_player","ship":7}|say{"text":"Magpie folgt dir."}`},
		{"Zusage als blosser Text", "Magpie, folge mir", []*provider.Response{{Text: "Magpie folgt dir."}, antwort(folge("7"), sag("Erledigt."))},
			`order{"action":"follow_player","ship":7}|say{"text":"Erledigt."}`},
		{"zweites Schiff vergessen", "Magpie und Kestrel sollen folgen", []*provider.Response{antwort(folge("7"), sag("Beide folgen.")), antwort(folge("12"), sag("Beide folgen."))},
			`order{"action":"follow_player","ship":7}|order{"action":"follow_player","ship":12}|say{"text":"Beide folgen."}`},
		{"Mahnung zur Zusage und zum zweiten Schiff", "Magpie und Kestrel sollen folgen", []*provider.Response{antwort(sag("Machen wir.")), antwort(folge("7")), antwort(sag("Magpie folgt.")), antwort(folge("12"), sag("Beide folgen dir."))},
			`order{"action":"follow_player","ship":7}|order{"action":"follow_player","ship":12}|say{"text":"Beide folgen dir."}`},
		{"Rat statt Tat", "Sollen wir den Piraten angreifen?", []*provider.Response{antwort(ruf("order", `{"ship":12,"action":"attack"}`)), antwort(sag("Lieber nicht, Kestrel ist angeschlagen. Still"))},
			`say{"text":"Lieber nicht, Kestrel ist angeschlagen."}`},
		{"hoefliche Frage bleibt ein Befehl", "Kannst du Magpie folgen lassen?", []*provider.Response{antwort(folge("7"), sag("Magpie folgt."))},
			`order{"action":"follow_player","ship":7}|say{"text":"Magpie folgt."}`},
		{"kein Befehl nach Danke", "Danke, Magpie!", []*provider.Response{antwort(folge("7")), antwort(sag("Gern. Der Pirat ist noch da. Pass auf."))},
			`say{"text":"Gern. Der Pirat ist noch da."}`},
		{"Bestaetigung bleibt knapp", "Magpie, folge mir", []*provider.Response{antwort(folge("7"), sag("Magpie folgt dir ab jetzt. Kestrel wartet. Alles im Griff."))},
			`order{"action":"follow_player","ship":7}|say{"text":"Magpie folgt dir ab jetzt."}`},
		{"Bemerkung ist kein Befehl", "Magpie sieht gut aus", []*provider.Response{antwort(sag("Frisch poliert."))},
			`say{"text":"Frisch poliert."}`},
	}
	for _, f := range faelle {
		t.Run(f.name, func(t *testing.T) {
			m := &drehbuchModell{antworten: append([]*provider.Response{{Text: "STILL"}}, f.antworten...)}
			_, rufe := spiele(t, config.Config{Anbieter: "ollama"}, m, nil, evZwei, evSpieler(f.frage))
			if got := strings.TrimPrefix(strings.Join(rufe, "|"), "state|"); got != f.soll {
				t.Errorf("\n ist  %s\n soll %s", got, f.soll)
			}
		})
	}
}

func TestAbsichtBlockiertKeineBefehle(t *testing.T) {
	for frage, soll := range map[string][2]bool{ // nur Dank, nur Frage
		"Danke, das war gut.":                          {true, false},
		"Super, dann los":                              {false, false},
		"Perfekt, mach das":                            {false, false},
		"Klasse, auf nach Varna Station":               {false, false},
		"Danke, und jetzt greif an":                    {false, false},
		"Sollen wir angreifen?":                        {false, true},
		"Welche Schiffe sind frei? Schick eins zu mir": {false, false},
		"Kannst du Magpie folgen lassen?":              {false, false},
	} {
		if ist := [2]bool{nurDank(frage), nurFrage(frage)}; ist != soll {
			t.Errorf("%q: ist %v, soll %v", frage, ist, soll)
		}
	}
}

func TestAufrufAlsTextWirdNichtVorgelesen(t *testing.T) {
	for roh, soll := range map[string]string{
		`say "Gern geschehen."`:           "Gern geschehen.",
		`say("Kestrel wird repariert.")`:  "Kestrel wird repariert.",
		`say "Magpie folgt." Still`:       "Magpie folgt.",
		`Sag "Hallo" zu Magpie.`:          `Sag "Hallo" zu Magpie.`,
		`Say what you want, I fly there.`: `Say what you want, I fly there.`,
	} {
		if got := saubererFunkspruch(roh, "Nova", 600); got != soll {
			t.Errorf("%s: ist %q, soll %q", roh, got, soll)
		}
	}
}

func TestLageOhneFremdeSchiffe(t *testing.T) {
	const lage = `{"credits":5,"contacts":[{"name":"Pirate Raider"}]}`
	if got := ohneUmgebung(lage); got != `{"credits":5}` {
		t.Error(got)
	}
	if !reGefahrFrage.MatchString("Greif den Piraten an") || reGefahrFrage.MatchString("Wie viel Geld haben wir?") {
		t.Error("Gefahrfrage falsch erkannt")
	}
	b := &bordbuch{}
	b.lerne(evZwei)
	if s := b.text("de"); strings.Count(s, "beschädigt") != 1 {
		t.Errorf("nur Kestrel ist beschaedigt: %s", s)
	}
}
