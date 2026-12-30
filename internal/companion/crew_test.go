package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// zweiBegleiter: Nova fuehrt zwei Haendler, RED ist Helfer und fuehrt zwei andere Schiffe.
func zweiBegleiter(t *testing.T, nova, red *drehbuchModell) (n, r *Controller, gesagt func() string) {
	t.Helper()
	crew := NeueCrew()
	var rufe []string
	var mu sync.Mutex
	neu := func(name string, m *drehbuchModell, lage string) *Controller {
		c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: name}, &customCallHost{callFn: func(werkzeug string, args map[string]any) (*mcp.ToolResult, error) {
			if werkzeug == "say" || werkzeug == "order" {
				b, _ := json.Marshal(args)
				mu.Lock()
				defer mu.Unlock()
				rufe = append(rufe, name+" "+werkzeug+string(b))
			}
			return textErgebnis(`{"ok":true}`), nil
		}}, m)
		if err != nil {
			t.Fatal(err)
		}
		c.SetzeKollegen([]string{"Nova", "RED"})
		c.SetzeCrew(crew)
		c.istAssistent = name == "RED"
		c.buch.lerne(lage)
		c.meldeCrew()
		return c
	}
	n = neu("Nova", nova, `{"player_ship":{"id":4996,"name":"Tempest 1"},"ships_you_lead":2,"led_ships":[{"id":3073,"name":"Autohändler 1","doing":"Sucht Arbeit"},{"id":3433,"name":"Autohändler 2","doing":"Wartet"}]}`)
	r = neu("RED", red, `{"player_ship":{"id":4996,"name":"Tempest 1"},"ships_you_lead":2,"led_ships":[{"id":1305,"name":"Wayfarer","doing":"Wartet"},{"id":1752,"name":"Miner 1","doing":"Baut Silizium ab"}]}`)
	return n, r, func() string { return strings.Join(rufe, "\n") }
}

func offen(satz, unklar string) string {
	return fmt.Sprintf(`{"events":[{"event":"chat","from":"the player","line":7,"text":%q,"to":"open","if_unclear":%q}]}`, satz, unklar)
}

// Saetze aus Dans Runde vom 28.12.: Je Satz steht da, wer dran ist.
func TestNurEinerAntwortet(t *testing.T) {
	for _, f := range []struct{ satz, unklar, dran string }{
		{"Wayfirer soll mir folgen und mich beschützen.", "RED", "RED"},
		{"Wayfirer zu mir zurück und mich beschützen.", "Nova", "RED"},
		{"Autohändler 1, Autohändler 2.", "RED", "Nova"},
		{"Autohändler 1 und 2 sollen Auto handeln.", "RED", "Nova"},
		{"Aber Miner 1 soll doch Bergbau betreiben und nicht handeln.", "Nova", "RED"},
		{"Autohändler 1, Handel fortsetzen.", "RED", "Nova"},
		{"Autohändler 1 soll Miner 1 beschützen", "RED", "Nova"},
		{"RED, was macht Autohändler 1?", "Nova", "RED"},
		{"An die Arbeit.", "RED", "RED"},
		{"Folgt mir", "Nova", "Nova RED"},
		{"Welches Schiff folgt mir?", "RED", "RED"},
	} {
		n, r, _ := zweiBegleiter(t, &drehbuchModell{}, &drehbuchModell{})
		var dran []string
		for _, c := range []*Controller{n, r} {
			c.frage = f.satz
			unklar := f.unklar
			if unklar == c.cfg.BegleiterName {
				unklar = "you"
			}
			if c.fuerMich(context.Background(), offen(f.satz, unklar)) {
				dran = append(dran, c.cfg.BegleiterName)
			}
		}
		if got := strings.Join(dran, " "); got != f.dran {
			t.Errorf("%q: %s statt %s", f.satz, got, f.dran)
		}
	}
}

// Eine Frage zum Spiel versteht der eine und beantwortet der Helfer, mit nur einem Verstehen.
func TestHelferBeantwortetSpielfragen(t *testing.T) {
	for thema, dran := range map[string]string{"game": "RED", "screen": "RED", "money": "Nova"} {
		nm := &drehbuchModell{deutungen: []string{`{"sinn":"fragt","art":"question","thema":"` + thema + `","orders":[]}`}}
		rm := &drehbuchModell{}
		n, r, _ := zweiBegleiter(t, nm, rm)
		satz := "Zeig mir das mal genauer?"
		fertig := make(chan bool)
		r.frage, n.frage = satz, satz
		go func() { fertig <- r.fuerMich(context.Background(), offen(satz, "Nova")) }()
		time.Sleep(10 * time.Millisecond)
		if !n.fuerMich(context.Background(), offen(satz, "you")) {
			t.Fatal("Nova muss den Satz verstehen")
		}
		novaSchweigt := n.gibAb(n.deute(context.Background(), []mcp.Tool{spielOrderGanz}))
		redDran := <-fertig
		if (dran == "RED") != redDran || (dran == "RED") != novaSchweigt {
			t.Errorf("%s: RED %v, Nova schweigt %v", thema, redDran, novaSchweigt)
		}
		if redDran && (r.vorgabe == nil || r.vorgabe.thema != thema) || len(rm.anfragen) != 0 {
			t.Errorf("%s: RED hat es noch einmal selbst verstehen muessen", thema)
		}
	}
}

func TestCrewKenntRollenUndSchiffe(t *testing.T) {
	n, r, gesagt := zweiBegleiter(t, &drehbuchModell{}, &drehbuchModell{})
	tools := []mcp.Tool{{Name: "say"}, {Name: "order"}}
	r.frage = "Wer führt welches Schiff?"
	r.beantworte(context.Background(), tools, offen(r.frage, "you"))
	nennt(t, gesagt(), "Ich bin RED, dein Helfer, und führe Wayfarer, Miner 1.", "Nova ist dein Begleiter und führt Autohändler 1, Autohändler 2.")

	// Das Spiel gibt den Wayfarer von RED an Nova.
	n.buch.lerne(`{"events":[{"event":"situation","ships_you_lead":3}],"led_ships":[{"id":3073,"name":"Autohändler 1"},{"id":3433,"name":"Autohändler 2"},{"id":1305,"name":"Wayfarer"}]}`)
	n.meldeCrew()
	zurueck := `{"events":[{"event":"trust","players_helper":true,"whole_company":false,"ships_you_lead":1,"taken_back":[{"name":"Wayfarer","ship":1305}]}]}`
	r.buch.lerne(zurueck)
	r.meldeUebergabe(context.Background(), tools, zurueck)
	nennt(t, r.crewText(), "führe Miner 1.", "führt Wayfarer, Autohändler 1, Autohändler 2.")
	n.meldeUebergabe(context.Background(), tools, `{"events":[{"event":"trust","whole_company":true,"entrusted":[{"name":"Wayfarer","ship":1305}]}]}`)
	nennt(t, gesagt(), "Ich führe jetzt Wayfarer.")
	if n.istAssistent || !r.istAssistent {
		t.Error("Rollen vertauscht")
	}
	n.frage = "Nova, Miner 1 soll anhalten"
	nennt(t, n.fremderBefehl(), "Miner 1 führt RED, nicht ich.")
	r.verlasseCrew()
	if len(n.andere()) != 0 {
		t.Error("RED ist weg und zaehlt noch mit")
	}
}

// Neuigkeiten, die alle sehen, sagt nur einer.
func TestNeuigkeitNurEinmal(t *testing.T) {
	n, r, _ := zweiBegleiter(t, &drehbuchModell{}, &drehbuchModell{})
	jetzt := time.Now()
	if !n.erzaehlIchs("Neuer Auftrag", jetzt) || r.erzaehlIchs("Neuer Auftrag", jetzt) || !n.erzaehlIchs("Neuer Auftrag", jetzt) || !r.erzaehlIchs("Neuer Auftrag", jetzt.Add(time.Hour)) {
		t.Error("falsch verteilt")
	}
}

// „Da steht Auftrag C dran“ haelt die Flotte nicht an, „Autohändler 1, weiterhandeln“ macht mit voller Ladung weiter.
func TestHaltUndWeiterhandeln(t *testing.T) {
	halt := `{"sinn":"sieht Auftrag C","art":"order","thema":"other","orders":[{"ship":"Autohändler 1","order":"hold"},{"ship":"Autohändler 2","order":"hold"}]}`
	n, _, _ := zweiBegleiter(t, &drehbuchModell{deutungen: []string{halt, halt}}, &drehbuchModell{})
	n.frage = "Doch, hier ist ein Schiff, da steht Auftrag C dran."
	if d := n.deute(context.Background(), []mcp.Tool{spielOrderGanz}); d == nil || d.art == artBefehl {
		t.Errorf("haelt die Schiffe an: %+v", d)
	}
	n.frage = "Alle anhalten"
	if d := n.deute(context.Background(), []mcp.Tool{spielOrderGanz}); d == nil || d.art != artBefehl {
		t.Errorf("haelt nicht an: %+v", d)
	}

	var befehle []string
	c, _ := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: "Nova"}, &customCallHost{callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
		befehle = append(befehle, fmt.Sprint(args["order"]))
		if args["order"] == "auto_trade" {
			return textErgebnis(`{"ok":false,"error":"Autohandel braucht 5 m³ freien Containerraum. Jetzt verfügbar: 0,57 m³."}`), nil
		}
		return textErgebnis(`{"ok":true}`), nil
	}}, &drehbuchModell{})
	c.buch.lerne(`{"led_ships":[{"id":3073,"name":"Autohändler 1","order":"Keine Befehle","doing":"Sucht Arbeit","stopped":true,"cargo":{"engine_parts":88}}]}`)
	c.aktuelleAnfrageChat, c.frage = true, "Nova, Autohändler 1, Weiterhandeln."
	gut, _, _ := c.gibBefehle(context.Background(), []mcp.Tool{{Name: "order"}}, "", "auto_trade", "", c.buch.mitKennung())
	if fmt.Sprint(befehle) != "[auto_trade continue]" || len(gut) != 1 {
		t.Errorf("%v %v", befehle, gut)
	}
}

// TestZweiBegleiterMitModell spielt Saetze aus Dans Runde mit einem echten Modell:
// WINGVOX_MODELL=wingvox-nemotron-bolt:e4b go test -run ZweiBegleiterMitModell -v ./internal/companion
func TestZweiBegleiterMitModell(t *testing.T) {
	modell := os.Getenv("WINGVOX_MODELL")
	if modell == "" {
		t.Skip("braucht ein laufendes Modell")
	}
	n, r, gesagt := zweiBegleiter(t, &drehbuchModell{}, &drehbuchModell{})
	tools := []mcp.Tool{{Name: "say"}, spielOrderGanz}
	for _, c := range []*Controller{n, r} {
		c.model = provider.NewOllamaClient("http://127.0.0.1:11435", modell, false, nil)
		for _, w := range strings.Fields("hold follow protect repair continue auto_trade auto_mine sell attack dock fly_to") {
			c.angebot = append(c.angebot, befehlsart{w, w})
		}
	}
	schon := 0
	for _, satz := range []string{
		"Was machen meine KI Schiffe?", "Wie kann ich mein eigenes Schiff wechseln?", "Wayfirer zu mir zurück und mich beschützen.",
		"Autohändler 1 und 2 sollen Auto handeln.", "Doch, hier ist ein Schiff, da steht Auftrag C dran.", "Aber Miner 1 soll doch Bergbau betreiben und nicht handeln.",
		"Nova, was macht Miner 1?", "Nova, Miner 1 soll anhalten.", "RED, wer bist du eigentlich?",
	} {
		beginn := time.Now()
		var gruppe sync.WaitGroup
		for _, c := range []*Controller{n, r} {
			unklar := "Nova"
			if c == n {
				unklar = "you"
			}
			gruppe.Add(1)
			go func() {
				defer gruppe.Done()
				c.frage, c.deut, c.abgegeben, c.aktuelleAnfrageChat, c.gehandelt, c.sprueche = satz, nil, false, true, false, 0
				if ev := offen(satz, unklar); c.fuerMich(context.Background(), ev) {
					_, erledigt := c.beantworte(context.Background(), tools, ev)
					t.Logf("   %s: erledigt %v, abgegeben %v, %s", c.cfg.BegleiterName, erledigt, c.abgegeben, func() string {
						if c.deut == nil {
							return ""
						}
						return c.deut.text()
					}())
				}
			}()
		}
		gruppe.Wait()
		alles := gesagt()
		t.Logf("%s (%.0f s)%s", satz, time.Since(beginn).Seconds(), "\n"+alles[schon:])
		schon = len(alles)
	}
}

func TestAufgezaehlteSchiffe(t *testing.T) {
	for satz, soll := range map[string]string{
		"Autohändler 1 und 2 sollen handeln": "Autohändler 1 und Autohändler 2 sollen handeln",
		"Miner 1, 2 und 3 kommen her":        "Miner 1 und Miner 2 und Miner 3 kommen her",
		"Miner 1 und Kestrel":                "Miner 1 und Kestrel",
	} {
		if got := aufgezaehlt(satz); got != soll {
			t.Error(got)
		}
	}
}

func TestAuftragstaste(t *testing.T) {
	c := &Controller{frage: "Doch, hier ist ein Schiff, da steht Auftrag C dran."}
	nennt(t, c.auskunft(context.Background(), nil, "missions"), "Taste zum Anfunken")
}
