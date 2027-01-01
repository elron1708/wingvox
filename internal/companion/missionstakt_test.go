package companion

import (
	"context"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
)

const (
	auftragEins = `{"actions":[{"do":"mission","title":"Riss in Pyrialan","steps":[{"goto":{"sector":53}}]}]}`
	auftragZwei = `{"actions":[{"do":"mission","title":"Jagd in Tyoris","steps":[{"goto":{"sector":88}}]}]}`
	inStation   = `{"ok":true,"events":[{"event":"docked","station":411}]}`
	fertigEins  = `{"ok":true,"events":[{"mission":225,"title":"Riss in Pyrialan","mod":"@story","event":"mission_completed"}]}`
)

func TestStorytellerGibtNurEinenAuftrag(t *testing.T) {
	s, anfragen, _ := spieleMissionen(t, true, []string{missionFehlt, inStation}, auftragEins, auftragZwei, `{"actions":[{"do":"note","text":"a"}]}`)
	akte := strings.Join(s.akte, "")
	if !strings.Contains(akte, "Pyrialan") || strings.Contains(akte, "Tyoris") {
		t.Fatalf("%q", s.akte)
	}
	nennt(t, alleNachrichten(anfragen[len(anfragen)-1]), "hat noch deinen Auftrag „Riss in Pyrialan“")
}

func TestImmerEinAuftrag(t *testing.T) {
	// Kaum fertig, verlangt das Spiel den naechsten: Er kommt sofort.
	s, anfragen, c := spieleMissionen(t, true, []string{missionFehlt, fertigEins, missionFehlt}, auftragEins, `{"actions":[{"do":"news","text":"b"}]}`, auftragZwei)
	if !strings.Contains(strings.Join(s.akte, ""), "Tyoris") {
		t.Fatalf("%d Anfragen, %q", len(anfragen), s.akte)
	}
	// Wer ablehnt oder abbricht, hat kurz Ruhe.
	jetzt := time.Now()
	c.erz.missionen.takt.offen, c.erz.missionen.takt.zuletzt = nil, jetzt
	if c.zuViel("x", jetzt) == "" || c.zuViel("x", jetzt.Add(missionsPause+time.Second)) != "" {
		t.Error("Pause stimmt nicht")
	}
}

func TestZweiAuftraegeInEinerSzene(t *testing.T) {
	s, _, _ := spieleMissionen(t, false, []string{missionFehlt},
		`{"actions":[{"do":"mission","title":"Riss in Pyrialan","steps":[{"goto":{"sector":53}}]},{"do":"mission","title":"Jagd in Tyoris","steps":[{"goto":{"sector":88}}]},{"do":"news","text":"b"}]}`)
	if len(s.akte) != 1 || strings.Contains(s.akte[0], "Tyoris") {
		t.Fatalf("%q", s.akte)
	}
	nennt(t, s.akte[0], "Pyrialan", "news")
}

// Dans Saetze vom 30.12., 16:19 bis 16:20 Uhr.
func TestWoReparieren(t *testing.T) {
	const lage = `{"ok":true,"state":{"places":[{"sector":53,"stations":[{"id":7,"name":"Zeneven Steuerdüsenwerk","kind":"Fabrik","distance":4},{"id":411,"name":"Zeneven Außenposten","kind":"Außenposten","distance":22.4}]}]}}`
	const karte = `{"ok":true,"sectors":[{"id":53,"name":"Zeneven","jumps":0,"stations":[{"id":411,"name":"Zeneven Außenposten"}]},{"id":49,"name":"Merialis","jumps":2,"stations":[{"id":90,"name":"Merialis Werft"}]}]}`
	frage := func(satz string, state, karte string) string {
		m := &drehbuchModell{}
		c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: "Nova"}, &customCallHost{callFn: func(name string, _ map[string]any) (*mcp.ToolResult, error) {
			return textErgebnis(map[string]string{"state": state, "map": karte, "say": `{"ok":true}`}[name]), nil
		}}, m)
		if err != nil {
			t.Fatal(err)
		}
		c.aktuelleAnfrageChat, c.frage = true, satz
		text, fertig := c.beantworte(context.Background(), []mcp.Tool{{Name: "say"}, {Name: "order"}, {Name: "state"}, {Name: "map"}}, `{"events":[{"event":"chat","text":"x"}]}`)
		if !fertig {
			t.Errorf("%q nicht beantwortet", satz)
		}
		return text
	}
	for _, satz := range []string{
		"Wo kann ich mein Schiff reparieren lassen hier in der Nähe?",
		"An welcher Station kann ich es reparieren lassen?",
		"Nenn mir eine Station in der Nähe, wo ich mein Schiff reparieren lassen kann.",
		"Auf welchen Stationsarten kann ich denn mein Schiff reparieren lassen?",
	} {
		nennt(t, frage(satz, lage, karte), "Zeneven Außenposten, hier im Sektor, 22 km", "Seite Schiff", "Merialis Werft im Sektor Merialis, Sprünge: 2")
	}
	nennt(t, frage("Wo kann ich reparieren?", `{"ok":false}`, `{"ok":false}`), "an einem Außenposten", "Werft oder ein Ausrüstungsdock.")
	for _, satz := range []string{"Schick deine Schiffe mal zum reparieren.", "Red, lass deine Schiffe reparieren.", "Wayfarer, repariere dich an der Station."} {
		c := &Controller{frage: satz}
		if c.fragtNachReparatur() {
			t.Errorf("%q ist ein Befehl", satz)
		}
	}
}

func TestGibtMirGeleitschutz(t *testing.T) {
	c, _ := verkaufsCrew(t, "")
	c.cfg.BegleiterName = "Nova"
	for satz, soll := range map[string]string{
		"Nova gibt mir Gleitschutz.":         "Nova gib mir Geleitschutz.",
		"Nova gibt mir Geleitschutz.":        "Nova gib mir Geleitschutz.",
		"Gibt mir Deckung":                   "gib mir Deckung",
		"Wer gibt mir den Auftrag":           "Wer gibt mir den Auftrag",
		"Das gibt mir zu denken.":            "Das gibt mir zu denken.",
		"Nova gibt mir jemand Geleitschutz?": "Nova gibt mir jemand Geleitschutz?",
	} {
		if ist := c.gibStattGibt(satz); ist != soll {
			t.Errorf("%q wurde %q", satz, ist)
		}
	}
	c.frage = "Nova gib mir Geleitschutz."
	c.model = &drehbuchModell{deutungen: []string{`{"sinn":"fragt nach Geleitring","art":"question","thema":"game","orders":[]}`}}
	d := c.deute(context.Background(), []mcp.Tool{spielOrderGanz})
	if d == nil || d.art != artBefehl || len(d.auftraege) != 3 || d.auftraege[0].befehl != "protect" {
		t.Errorf("%+v", d)
	}
}
