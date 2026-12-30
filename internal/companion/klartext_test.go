package companion

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

var spielOrderGanz = mcp.Tool{Name: "order", InputSchema: []byte(`{"type":"object","properties":{"order":{"type":"string","enum":["hold","fly_to","dock","retreat","follow","protect","repair","rearm","continue","patrol","auto_trade","auto_mine","attack"]},"ship":{"type":"integer"},"target":{"type":"integer"},"station":{"type":"integer"},"sector":{"type":"integer"},"after":{"type":"boolean"}},"required":["order"]}`)}

// funke spielt einen Satz des Spielers durch und liefert Befehle und Antworten.
func funke(t *testing.T, m *drehbuchModell, satz, zusatz string) (befehle, gesagt []string) {
	t.Helper()
	ctx, stopp := context.WithCancel(context.Background())
	defer stopp()
	gewartet := false
	host := &customCallHost{callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
		switch name {
		case "wait":
			if gewartet {
				stopp()
				return nil, context.Canceled
			}
			gewartet = true
			return textErgebnis(`{"events":[{"event":"chat","from":"the player","may_command":true,"text":"` + satz + `"` + zusatz + `}],"led_ships":[{"id":1,"name":"DU Magpie 1"},{"id":2,"name":"Autohändler 1"},{"id":3,"name":"Autohändler 2"}],"player_ship":{"id":99,"name":"Wayfarer","doing":"Fliegt"}}`), nil
		case "state":
			return textErgebnis(`{"state":{"places":[{"ships":[{"id":50,"name":"Raider A","stance":"hostile","distance":9},{"id":51,"name":"Raider B","stance":"hostile","distance":3},{"id":52,"name":"Camel","stance":"neutral","distance":1}]}]}}`), nil
		case "order":
			befehle = append(befehle, strings.TrimSuffix(fmt.Sprint(args["order"], " ", args["ship"], " ", args["target"]), " <nil>"))
		case "say":
			gesagt = append(gesagt, fmt.Sprint(args["text"]))
		}
		return textErgebnis(`{"ok":true}`), nil
	}}
	c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: "Nova"}, host, m)
	if err != nil {
		t.Fatal(err)
	}
	c.SetzeKonfigurationspfad(t.TempDir() + "/config.json")
	if err := c.schleifeFuerTest(ctx, []mcp.Tool{{Name: "wait"}, {Name: "take_pilot"}, {Name: "say"}, {Name: "state"}, spielOrderGanz}); err != nil {
		t.Fatal(err)
	}
	sort.Strings(befehle)
	return befehle, gesagt
}

func TestKnoepfeImFunkfenster(t *testing.T) {
	for satz, soll := range map[string]string{
		"Mir folgen":                       "[follow 1 99 follow 2 99 follow 3 99]",
		"Beschütze mich":                   "[protect 1 99 protect 2 99 protect 3 99]",
		"Mein Ziel angreifen":              "[attack 1 51 attack 2 51 attack 3 51]",
		"Mein Ziel angreifen (Raider A)":   "[attack 1 50 attack 2 50 attack 3 50]",
		"Zurück zur Basis":                 "[retreat 1 retreat 2 retreat 3]",
		"Repariere und lade Munition nach": "[rearm 1 rearm 2 rearm 3 repair 1 repair 2 repair 3]",
		"Halte die Stellung":               "[hold 1 hold 2 hold 3]",
		"Hold your position":               "[hold 1 hold 2 hold 3]",
		"Nova, Autohändler zwei, folg mir": "[follow 3 99]",
		"Alle Schiffe sofort anhalten!":    "[hold 1 hold 2 hold 3]",
		"Kannst du Magpie 1, die Bergbaudrohne, mal zu mir schicken.":                 "[follow 1 99]",
		"Kannst du Magpie 1 mal zu mir schicken?":                                     "[follow 1 99]",
		"Besag mir, wie lang du brauchst, oder hol mal alle meine Schiffe nach hier.": "[follow 1 99 follow 2 99 follow 3 99]",
		"Schick den Autohändler eins wieder auf die Handelsroute.":                    "[auto_trade 2]",
	} {
		m := &drehbuchModell{}
		befehle, gesagt := funke(t, m, satz, "")
		if fmt.Sprint(befehle) != soll || len(gesagt) != 1 || len(m.anfragen) != 0 {
			t.Errorf("%s: %v, gesagt %q, %d KI-Anfragen", satz, befehle, gesagt, len(m.anfragen))
		}
	}
}

func TestAnDieArbeitUndEhrlicheAbsage(t *testing.T) {
	var befehle, gesagt []string
	c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: "Nova"}, &customCallHost{callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
		if name == "say" {
			gesagt = append(gesagt, fmt.Sprint(args["text"]))
		} else {
			befehle = append(befehle, fmt.Sprint(args["order"], args["ship"]))
			if args["ship"] == 2.0 {
				return textErgebnis(`{"ok":false,"error":"Der Laderaum ist voll."}`), nil
			}
		}
		return textErgebnis(`{"ok":true}`), nil
	}}, &drehbuchModell{})
	if err != nil {
		t.Fatal(err)
	}
	c.buch.lerne(`{"led_ships":[{"id":1,"name":"DU Magpie 1","order":"Auto-Bergbau"},{"id":2,"name":"Autohändler 1"},{"id":3,"name":"Kestrel"}]}`)
	c.buch.lerne(`{"led_ships":[{"id":1,"name":"DU Magpie 1","order":"Fliegen nach · Varna"}]}`)
	c.aktuelleAnfrageChat, c.frage = true, "Du sollst alle drei Raumschiffe wieder an die Arbeit schicken, damit sie mir Geld machen."
	_, erledigt := c.fuehreKlartextAus(context.Background(), []mcp.Tool{{Name: "say"}, {Name: "order"}}, `{"events":[{"event":"chat"}]}`, true)
	if !erledigt || fmt.Sprint(befehle) != "[auto_mine1 auto_trade2 continue3]" || len(gesagt) != 1 || !strings.Contains(gesagt[0], "Laderaum ist voll") {
		t.Errorf("%v %v %q", erledigt, befehle, gesagt)
	}
}

func TestKlartextLaesstUnklaresDemModell(t *testing.T) {
	for satz, zusatz := range map[string]string{
		"Folge mir nicht":              "",
		"Halte die Stellung bei Varna": "",
		"Alle außer Magpie, folgt mir": "",
		"Repariere das Schildmodul":    "",
		"Wie kann ich dir mal folgen?": "",
	} {
		m := &drehbuchModell{}
		if befehle, _ := funke(t, m, satz, zusatz); len(befehle) != 0 || len(m.anfragen) == 0 {
			t.Errorf("%s: %v", satz, befehle)
		}
	}
}

// Galt der Satz einem anderen Begleiter, schweigt dieser und fragt auch das Modell nicht.
func TestSatzFuerAnderenBegleiter(t *testing.T) {
	m := &drehbuchModell{}
	if befehle, gesagt := funke(t, m, "Halte die Stellung ", `,"to":"open","if_unclear":"RED"`); len(befehle)+len(gesagt)+len(m.anfragen) != 0 {
		t.Errorf("%v %v %d", befehle, gesagt, len(m.anfragen))
	}
}

func TestFalschesBefehlswortWirdBerichtigt(t *testing.T) {
	flug := `{"order":"fly_to","sector":49,"ship":3}`
	for satz, soll := range map[string]string{
		"Schick den Autohändler 2 wieder auf die Handelsroute": "[auto_trade 3]",
		"Flieg mit Autohändler 2 nach Merialis":                "[fly_to 3]",
	} {
		m := &drehbuchModell{antworten: []*provider.Response{{ToolCalls: []provider.ToolCall{ruf("order", flug), ruf("say", `{"text":"Mach ich."}`)}}}}
		if befehle, _ := funke(t, m, satz, ""); fmt.Sprint(befehle) != soll {
			t.Errorf("%s: %v", satz, befehle)
		}
	}
	if !nurFrage("Sag mir ungefähr die Ankunftszeit.") || nurFrage("Sag mir, wie lang du brauchst, oder hol mal alle meine Schiffe her.") {
		t.Error("„Sag mir“ falsch eingeordnet")
	}
}

func TestNachplappernUndAufgeben(t *testing.T) {
	alt := "Bis hier, sagt man. Aber ich bin noch nicht fertig mit meiner Runde!"
	m := &drehbuchModell{antworten: []*provider.Response{{Text: alt}, {Text: "Mir geht es gut, danke der Nachfrage, Captain."}}}
	c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: "Nova"}, &customCallHost{callFn: func(string, map[string]any) (*mcp.ToolResult, error) { return textErgebnis(`{"ok":true}`), nil }}, m)
	if err != nil {
		t.Fatal(err)
	}
	c.SetzeKonfigurationspfad(t.TempDir() + "/config.json")
	c.merkeSpruch(alt, time.Now())
	c.aktuelleAnfrageChat, c.frage = true, "Wie geht es dir?"
	verlauf := []provider.Message{{Role: "user", Content: "alt"}, {Role: "assistant", Content: alt}, {Role: "user", Content: "Wie geht es dir?"}}
	if _, err := c.modellTurn(context.Background(), verlauf, nil, []mcp.Tool{{Name: "say"}}); err != nil {
		t.Fatal(err)
	}
	if len(m.anfragen) != 2 || strings.Contains(fmt.Sprint(m.anfragen[1].Messages), "Bis hier") {
		t.Errorf("kein neuer Versuch ohne alten Spruch: %d Anfragen", len(m.anfragen))
	}

	falsch := &provider.Response{ToolCalls: []provider.ToolCall{ruf("order", `{"order":"dock","station":49,"ship":1}`)}}
	m = &drehbuchModell{antworten: []*provider.Response{falsch, falsch, falsch, falsch}}
	rufe := 0
	c, _ = New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: "Nova"}, &customCallHost{callFn: func(name string, _ map[string]any) (*mcp.ToolResult, error) {
		rufe++
		return textErgebnis(`{"ok":false,"error":"No such station"}`), nil
	}}, m)
	c.SetzeKonfigurationspfad(t.TempDir() + "/config.json")
	if _, err := c.modellTurn(context.Background(), []provider.Message{{Role: "user", Content: "Lage"}}, nil, []mcp.Tool{{Name: "say"}, spielOrderGanz}); err != nil {
		t.Fatal(err)
	}
	if rufe != 2 {
		t.Errorf("%d Versuche statt 2", rufe)
	}
}

func TestMissionsbrettStelltDenSpielerVorn(t *testing.T) {
	c := &Controller{}
	c.buch.lerne(`{"player":{"ship":99,"ship_name":"Wayfarer","sector":2,"sector_name":"Varna"}}`)
	c.frage = "Ich suche eine Mission für mich, hier in der Station."
	brett := c.missionsbrett(`{"missions":{"active":[],"boards":[{"docked_there":false,"name":"Fernposten","sector":1,"sector_name":"Ossian","station":10},{"docked_there":false,"name":"Varna-Posten","sector":2,"sector_name":"Varna","station":20}],
		"offers":[{"board":10,"id":1,"title":"Fracht","kind":"Lieferung","difficulty":"Leicht","reward":"90.000 Cr","reward_credits":90000},{"board":20,"id":2,"title":"Kleine Runde","kind":"Patrouille","difficulty":"Leicht","reward":"10.000 Cr","reward_credits":10000,"can_take_now":false},{"board":20,"id":3,"title":"Große Runde","kind":"Patrouille","difficulty":"Schwer","reward":"60.000 Cr","reward_credits":60000}]}}`)
	a, b, f := strings.Index(brett, "Große Runde"), strings.Index(brett, "Kleine Runde"), strings.Index(brett, "Fracht")
	if a < 0 || b < a || f < b || !strings.Contains(brett, "hier beim Spieler") || !strings.Contains(brett, "gerade nicht verfügbar") || !strings.Contains(brett, "Nenne nur einen") {
		t.Error(brett)
	}
}
