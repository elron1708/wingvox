package companion

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// Ereignisse nach Dans Protokoll vom 30.12.2026.
const (
	eskorteAngenommen = `{"ok":true,"events":[{"mission":2000038,"kind":"Escort","title":"Mit Mammoth nach Martov Korvath Hüllenplattenwerk fliegen (Sprünge: 5)","giver":"Caldera","reward":75000,"who":{"person":"gustav_u_thorne","name":"Gustav U. Thorne","title":"CAL Mammoth 33106"},"event":"mission_accepted"}]}`
	missionFehlt      = `{"ok":true,"events":[{"their_mission":"none, and the player should always have one: give the next now (mission), with steps the game can check.","event":"mission_needed"}]}`
	inZeneven         = `{"ok":true,"events":[{"sector":53,"name":"Zeneven","owner":"Meridian","from":49,"event":"sector"}]}`
	aufgegeben        = `{"ok":true,"events":[{"mission":226,"kind":"Scripted","title":"Rhakhar-Anomalie in Tyoris","reason":"given up","mod":"@story","event":"mission_failed"}]}`
	schrittGeschafft  = `{"ok":true,"events":[{"mission":225,"script_id":"rhakhar-jagd","mod":"@story","step":2,"event":"mission_step"}]}`
)

// missionsSpiel lehnt Orte ab wie das echte Spiel.
type missionsSpiel struct {
	regieSpiel
	angeboten string
}

func (s *missionsSpiel) CallTool(ctx context.Context, name string, args map[string]any) (*mcp.ToolResult, error) {
	if name == "see" && args["what"] == "map" {
		return textErgebnis(`{"ok":true,"sectors":[{"id":53,"name":"Zeneven"},{"id":88,"name":"Tyoris"},{"id":37,"name":"Toriatov Expanse"},{"id":121,"name":"Braiasha"}]}`), nil
	}
	if b, _ := json.Marshal(args); name == "act" && strings.Contains(string(b), `"sector 49"`) {
		return textErgebnis(`{"ok":false,"error":"step 1: no sector called sector 49"}`), nil
	}
	if name == "act" && s.nimmtAn(args) {
		return textErgebnis(`{"ok":true,"results":[{"ok":true,"message":9},{"ok":true,"message":9},{"ok":true,"message":9}]}`), nil
	}
	if b, _ := json.Marshal(args); name == "act" && s.angeboten != "" && strings.Contains(string(b), `"do":"mission"`) && !strings.Contains(string(b), "Späher") {
		auftrag, _ := json.Marshal(args["actions"].([]any)[0])
		s.akte[len(s.akte)-1] = strings.Replace(s.akte[len(s.akte)-1], s.angeboten, string(auftrag), 1)
		s.angeboten = ""
		return textErgebnis(`{"ok":true,"results":[{"do":"mission","ok":true}]}`), nil
	}
	if name == "act" {
		s.angeboten = ""
	}
	return s.regieSpiel.CallTool(ctx, name, args)
}

// nimmtAn: Der Spieler sagt zu jedem Angebot sofort Ja. In akte steht danach der
// Auftrag an der Stelle der Frage.
func (s *missionsSpiel) nimmtAn(args map[string]any) bool {
	liste, _ := args["actions"].([]any)
	for _, el := range liste {
		a, _ := el.(map[string]any)
		frage, _ := json.Marshal(a)
		if !strings.Contains(string(frage), `"choices":["Annehmen","Ablehnen"]`) {
			continue
		}
		alles, _ := json.Marshal(args)
		s.akte = append(s.akte, string(alles))
		s.angeboten = string(frage)
		s.mu.Lock()
		s.ereignisse = append([]string{`{"ok":true,"events":[{"event":"answered","message":"9","choice":1,"answer":"Annehmen"}]}`}, s.ereignisse...)
		s.mu.Unlock()
		return true
	}
	return false
}

func spieleMissionen(t *testing.T, sparen bool, ereignisse []string, akte ...string) (*missionsSpiel, []provider.Request, *Controller) {
	t.Helper()
	t.Setenv("GALAXY_SPAR_CONFIG", t.TempDir()+"/config.json")
	s := &missionsSpiel{regieSpiel: regieSpiel{vollesSpiel: vollesSpiel{ereignisse: ereignisse, fertig: make(chan struct{})}}}
	m := &merkModell{}
	for _, a := range akte {
		name := "act"
		if vorn, hinten, ok := strings.Cut(a, "|"); ok {
			name, a = vorn, hinten
		}
		m.antworten = append(m.antworten, &provider.Response{ToolCalls: []provider.ToolCall{tcRuf("1", name, a), tcRuf("2", "wait", `{}`)}})
	}
	c, err := New(config.Config{Anbieter: "nvidia", Schluessel: "k", Modell: "x", BegleiterName: "Storyteller", SparModus: sparen}, s, m)
	if err != nil {
		t.Fatal(err)
	}
	crew := NeueCrew()
	crew.schiffDesSpielers(map[string]any{"name": "Tempest 1", "class": "Tempest"})
	c.SetzeCrew(crew)
	if err := c.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-s.fertig:
	case <-time.After(5 * time.Second):
		t.Fatal("Schleife kam nicht ans Ende")
	}
	c.Stop()
	return s, m.anfragen, c
}

func alleNachrichten(r provider.Request) (out string) {
	for _, x := range r.Messages {
		out += x.Content + "\n"
	}
	return
}

func TestMissionBekommtWegpunktUndEnde(t *testing.T) {
	for _, sparen := range []bool{false, true} {
		s, _, _ := spieleMissionen(t, sparen, []string{missionFehlt},
			`{"actions":[{"do":"mission","title":"Rhakhar-Anomalie in Tyoris","steps":[{"task":"Untersuche das Rhakhar-Tor in Tyoris"}]}]}`)
		if len(s.akte) != 1 {
			t.Fatalf("%q", s.akte)
		}
		nennt(t, s.akte[0], `"goto":{"sector":88}`, `"wait":20`)
		if strings.Contains(s.akte[0], `"task"`) {
			t.Error("Untersuchung endet weiter nie:", s.akte[0])
		}
	}
}

func TestDoppelterAuftragGehtNichtHinaus(t *testing.T) {
	s, anfragen, _ := spieleMissionen(t, true, []string{eskorteAngenommen, missionFehlt},
		`{"actions":[{"do":"note","text":"a"}]}`,
		`{"actions":[{"do":"mission","title":"Mammoth nach Braiasha escorten","text":"Escorte den CAL Mammoth 33106 nach Braiasha.","steps":[{"goto":"sector:121"}]}]}`,
		`{"actions":[{"do":"mission","title":"Rhakhar-Jagd","steps":[{"destroy":{"faction":"Rhakhar","class":"RhakharZhar","count":3,"sector":"sector:37"}}]}]}`)
	if len(s.akte) != 2 || strings.Contains(strings.Join(s.akte, ""), "Mammoth") {
		t.Fatalf("%q", s.akte)
	}
	nennt(t, s.akte[1], `"sector":37`)
	nennt(t, alleNachrichten(anfragen[1]), "gehören nicht dir: „Mit Mammoth")
	nennt(t, alleNachrichten(anfragen[2]), "wurde nicht angelegt")
}

func TestOrteInDerFormDesSpiels(t *testing.T) {
	s, _, _ := spieleMissionen(t, false, []string{inZeneven},
		`{"actions":[{"do":"mission","title":"a","steps":[{"goto":"sector 49"},{"goto":"sector:134"},{"dock":"station 147"},{"goto":{"sector":"Zeneven"}},{"goto":"Zeneven"},{"goto":"sector:Merialis"}]}]}`)
	if len(s.akte) != 1 {
		t.Fatalf("%q", s.akte)
	}
	nennt(t, s.akte[0], `{"goto":{"sector":49}}`, `{"goto":{"sector":134}}`, `{"dock":{"station":147}}`, `{"goto":{"sector":53}},{"goto":{"sector":53}}`, `sector:Merialis`)
	s, _, _ = spieleMissionen(t, false, []string{inZeneven}, `{"actions":[{"do":"call","person":"x","text":"Wayfarer, hier Zeneven."}]}`)
	nennt(t, s.akte[0], "Tempest 1, hier Zeneven.")
}

func TestStorytellerErfaehrtWasGalt(t *testing.T) {
	s, anfragen, _ := spieleMissionen(t, true, []string{aufgegeben, schrittGeschafft},
		`note|{"text":"Buch"}`, `{"actions":[{"do":"mission","title":"Bericht","steps":[{"task":"Berichte dem Captain"}]}]}`, `{"actions":[{"do":"news","text":"b"}]}`)
	nennt(t, alleNachrichten(anfragen[0]), "abgebrochen: „Rhakhar-Anomalie in Tyoris“")
	nennt(t, alleNachrichten(anfragen[1]), "mission_step")
	nennt(t, alleNachrichten(anfragen[2]), "gerade erst einen abgelehnt oder abgebrochen") // er hat eben einen abgebrochen
	if len(s.akte) != 2 {
		t.Fatalf("%q", s.akte)
	}
	nennt(t, s.akte[0], `"do":"note"`, "Buch")

	_, anfragen, _ = spieleMissionen(t, true, []string{schrittGeschafft},
		`{"actions":[{"do":"mission","title":"Bericht","steps":[{"task":"Berichte dem Captain"}]}]}`, `{"actions":[{"do":"news","text":"b"}]}`)
	nennt(t, alleNachrichten(anfragen[1]), "hat keinen Ort")
}

// Lokale Begleiter und andere Auftraege bleiben, wie sie sind.
func TestAndereAuftraegeBleiben(t *testing.T) {
	s, _, _ := spieleMissionen(t, true, []string{eskorteAngenommen},
		`{"actions":[{"do":"mission","title":"Erz für Merialis","steps":[{"goto":{"sector":49}},{"task":"Sprich mit dem Dockmeister"}]}]}`)
	if len(s.akte) != 1 {
		t.Fatalf("%q", s.akte)
	}
	nennt(t, s.akte[0], `"task":"Sprich mit dem Dockmeister"`, `{"goto":{"sector":49}}`)
}

func TestEntlassenerBegleiter(t *testing.T) {
	const entlassen = `{"ok":false,"error":"The player has sent you away","released":true,"events":[]}`
	const ohneRED = `{"ok":true,"galaxy":"single player","player":"the player","pilots":[{"seat":11,"name":"Storyteller","status":"x"}]}`
	const mitNova = `{"ok":true,"galaxy":"single player","player":"the player","pilots":[{"seat":11,"name":"Nova","status":"x"}]}`
	const nurRED = `{"ok":true,"galaxy":"single player","player":"the player","pilots":[{"seat":11,"name":"Storyteller","status":"x"},{"seat":12,"name":"RED","status":"x"}]}`
	for _, f := range []struct {
		warten, uebernahme, liste, status string
		entlassen                         bool
	}{
		{entlassen, `{"ok":true}`, ohneRED, "Im Spiel entlassen.", true},
		{entlassen, `{"ok":true}`, mitNova, "Im Spiel getrennt.", false},
		{ohneRED, `{"ok":true}`, ohneRED, "Im Spiel entlassen.", true},
		{entlassen, `{"ok":false,"error":"no pilot called Nova"}`, ohneRED, "Im Spiel entlassen.", false}, // fremder Spielstand: niemand aus der Crew ist da
		{entlassen, `{"ok":false,"error":"no pilot called Nova"}`, nurRED, "Im Spiel entlassen.", true},
	} {
		c, rufe := sitzung(t, func(name string) string {
			switch name {
			case "wait":
				return f.warten
			case "take_pilot":
				return f.uebernahme
			case "pilots":
				return f.liste
			}
			return `{"ok":true}`
		}, "Nova", "RED", "Storyteller")
		s := c.Snapshot()
		if s.StatusText != f.status || s.Entlassen != f.entlassen || s.Fehler != "" || rufe["take_pilot"] != 1 || rufe["say"] > 0 {
			t.Errorf("%+v: %q entlassen=%v fehler=%q %v", f, s.StatusText, s.Entlassen, s.Fehler, rufe)
		}
		ohneFehler(t, c)
	}
}

// Zwei Saetze aus Dans Runde, die die lokale KI falsch ausfuehrte.
func TestGeleitschutzUndAngriff(t *testing.T) {
	befehl := func(frage, deutung string) *deutung {
		c, _ := verkaufsCrew(t, frage)
		c.cfg.BegleiterName = "Nova"
		c.model = &drehbuchModell{deutungen: []string{deutung}}
		return c.deute(context.Background(), []mcp.Tool{spielOrderGanz})
	}
	folgen := `{"sinn":"Schiffe sollen begleiten","art":"order","thema":"other","orders":[{"ship":"Autohändler 1","order":"follow","what":"Nova"}]}`
	if d := befehl("Nova gibt mir ein Geleitschutz.", folgen); d == nil || len(d.auftraege) != 1 || d.auftraege[0].befehl != "protect" || d.auftraege[0].was != "" {
		t.Errorf("%+v", d)
	}
	if d := befehl("Nova, folge mir.", folgen); d == nil || d.auftraege[0].befehl != "follow" {
		t.Errorf("%+v", d)
	}
	leer := `{"sinn":"angreifen","art":"order","thema":"enemies","orders":[]}`
	if d := befehl("Nova, Angriff.", leer); d == nil || len(d.auftraege) == 0 || !d.einBefehl() || d.auftraege[0].befehl != "attack" {
		t.Errorf("%+v", d)
	}
	if d := befehl("Mach irgendwas.", leer); d != nil {
		t.Errorf("%+v", d)
	}
}
