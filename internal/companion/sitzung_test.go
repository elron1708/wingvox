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
	spiel := c.host
	c.host = &customCallHost{callFn: func(string, map[string]any) (*mcp.ToolResult, error) {
		return textErgebnis(`{"ok":false,"error":"You spoke on your own 12 seconds ago. Unasked, one line in 20 seconds: keep this one for when it matters, or let it go"}`), nil
	}}
	if got := melde(schritt("Zurück zur Station"), 30*time.Second); got != "" {
		t.Error("das Spiel hat abgelehnt:", got)
	}
	c.host = spiel
	if got := melde(`{"events":[{"event":"situation"}]}`, 20*time.Second); !strings.Contains(got, "Zurück zur Station") {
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

// Zwei Begleiter melden dasselbe: Das Spiel lehnt den zweiten Satz ab. Das ist
// kein Fehler, und der Satz darf danach nicht noch einmal versucht werden.
func TestGleicherSatzEinesAnderenBegleitersIstKeinFehler(t *testing.T) {
	const absage = `Nova has just said the same: "Hier in Merlan Expanse liegt dein Ziel". The player hears you both: do not repeat it - say only what is new`
	const ereignis = `{"events":[{"event":"situation","changed":["hostile ships near the player: one (was: none)"]}]}`
	werkzeuge := []mcp.Tool{{Name: "say"}}
	for _, anbieter := range []string{"ollama", "openrouter"} {
		for _, isError := range []bool{true, false} {
			c, _ := verkaufsCrew(t, "")
			c.cfg.Anbieter = anbieter
			c.aktuelleAnfrageChat = false
			versuche := 0
			c.host = &customCallHost{callFn: func(string, map[string]any) (*mcp.ToolResult, error) {
				versuche++
				if isError {
					return &mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: absage}}, IsError: true}, nil
				}
				b, _ := json.Marshal(map[string]any{"ok": false, "error": absage})
				return textErgebnis(string(b)), nil
			}}
			if anbieter == "ollama" {
				jetzt := time.Now()
				c.meldeBeobachtung(context.Background(), werkzeuge, ereignis, jetzt)
				c.sprueche = 0
				c.meldeBeobachtung(context.Background(), werkzeuge, `{"events":[{"event":"situation"}]}`, jetzt.Add(25*time.Second))
			} else if got := c.fuehreToolAus(context.Background(), provider.ToolCall{ID: "x", Name: "say", Arguments: `{"text":"Hier liegt dein Ziel."}`}, werkzeuge, nil); got != absage {
				t.Errorf("die Cloud soll den Hinweis des Spiels sehen: %q", got)
			}
			var fehler []string
			for _, e := range c.logs {
				if e.Art == "fehler" {
					fehler = append(fehler, e.Text)
				}
			}
			if versuche != 1 || len(fehler) > 0 || c.letzterSpruch != "" {
				t.Errorf("%s: %d Versuche, Fehler %q, gesagt %q", anbieter, versuche, fehler, c.letzterSpruch)
			}
		}
	}
}

const absageGleichzeitig = `Nova spoke 1 seconds ago: "Die ganze Firma hat 484965 zum Ausgeben". One of you at a time: if yours is the same news, let it go; if it adds something, say it in 11 seconds`

// Spricht gerade ein anderer, ist das kein Fehler. Eine Antwort an den Spieler
// kommt nach der Wartezeit, Ungefragtes und Doppeltes nicht.
func TestNurEinerSprichtZurZeit(t *testing.T) {
	nachholTakt = time.Millisecond
	defer func() { nachholTakt = time.Second }()
	for _, f := range []struct {
		anbieter, satz string
		gefragt, kommt bool
	}{
		{"ollama", "Verstanden, ich folge dir.", true, true},
		{"openrouter", "Verstanden, ich folge dir.", true, true},
		{"ollama", "Autohändler 2 ist jetzt in Merialis.", false, false},
		{"openrouter", "Autohändler 2 ist jetzt in Merialis.", false, false},
		{"ollama", "Die ganze Firma hat 484965 zum Ausgeben.", true, false},
	} {
		c, _ := verkaufsCrew(t, "")
		c.cfg.Anbieter, c.aktuelleAnfrageChat = f.anbieter, f.gefragt
		gesagt := make(chan string, 4)
		erster := true
		c.host = &customCallHost{callFn: func(_ string, args map[string]any) (*mcp.ToolResult, error) {
			if erster {
				erster = false
				return &mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: absageGleichzeitig}}, IsError: true}, nil
			}
			gesagt <- args["text"].(string)
			return textErgebnis(`{"ok":true}`), nil
		}}
		b, _ := json.Marshal(map[string]string{"text": f.satz})
		c.fuehreToolAus(context.Background(), provider.ToolCall{ID: "x", Name: "say", Arguments: string(b)}, []mcp.Tool{{Name: "say"}}, nil)
		kam := false
		select {
		case <-gesagt:
			kam = true
		case <-time.After(80 * time.Millisecond):
		}
		if kam != f.kommt {
			t.Errorf("%+v: nachgeholt=%v", f, kam)
		}
		c.mu.Lock()
		for _, e := range c.logs {
			if e.Art == "fehler" {
				t.Errorf("%+v: %s", f, e.Text)
			}
		}
		c.mu.Unlock()
	}
}

// sitzung spielt einen ganzen Ablauf vom Verbinden bis zum Ende durch.
func sitzung(t *testing.T, antworte func(name string) string, kollegen ...string) (*Controller, map[string]int) {
	t.Helper()
	rufe := map[string]int{}
	c, _ := verkaufsCrew(t, "")
	c.SetzeKonfigurationspfad(t.TempDir() + "/config.json")
	c.SetzeKollegen(kollegen)
	c.model = &drehbuchModell{antworten: []*provider.Response{{ToolCalls: []provider.ToolCall{{ID: "1", Name: "say", Arguments: `{"text":"Miner 1 gehört jetzt zu mir."}`}}}}}
	c.host = &sitzungHost{&customCallHost{callFn: func(name string, _ map[string]any) (*mcp.ToolResult, error) {
		rufe[name]++
		text := antworte(name)
		return &mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: text}}, IsError: strings.Contains(text, `"ok":false`)}, nil
	}}}
	if err := c.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	fertig := make(chan struct{})
	go func() { c.Warte(); close(fertig) }()
	select {
	case <-fertig:
	case <-time.After(5 * time.Second):
		c.Stop()
		t.Fatal("die Sitzung endet nicht")
	}
	return c, rufe
}

type sitzungHost struct{ *customCallHost }

func (h *sitzungHost) ListTools(context.Context) ([]mcp.Tool, error) {
	return []mcp.Tool{{Name: "take_pilot"}, {Name: "say"}, {Name: "wait", InputSchema: json.RawMessage(`{"properties":{"continuous":{"type":"boolean"},"seconds":{"type":"number"}}}`)}}, nil
}

func ohneFehler(t *testing.T, c *Controller) {
	t.Helper()
	s := c.Snapshot()
	for _, e := range s.Protokoll {
		if e.Art == "fehler" {
			t.Error("rote Meldung:", e.Text)
		}
	}
}

// Wer im Spiel auf „Disconnect“ klickt, will Ruhe: kein Fehler, kein Satz und
// vor allem kein eigenmaechtiges Zurueckkommen.
func TestTrennenImSpielGilt(t *testing.T) {
	const weg = `{"ok":false,"error":"The player disconnected this companion","released":true,"events":[]}`
	for _, beim := range []string{"wait", "say"} {
		c, rufe := sitzung(t, func(name string) string {
			switch {
			case name == beim:
				return weg
			case name == "wait":
				return `{"ok":true,"events":[{"event":"trust","entrusted":[{"ship":1752,"name":"Miner 1"}],"you_may_spend":484965}]}`
			}
			return `{"ok":true}`
		})
		if rufe["take_pilot"] != 1 || rufe["wait"] != 1 || beim == "wait" && rufe["say"] > 0 || beim == "say" && rufe["say"] != 1 {
			t.Error(beim, rufe)
		}
		if s := c.Snapshot(); s.Fehler != "" || s.Laeuft || s.StatusText != "Im Spiel getrennt." {
			t.Error(s.Fehler, s.StatusText)
		}
		ohneFehler(t, c)
	}
}

// Nach einem Neustart haelt das Spiel den alten Sitz noch fest.
func TestBesetzterSitzWirdAbgewartet(t *testing.T) {
	takt, geduld := sitzTakt, sitzGeduld
	defer func() { sitzTakt, sitzGeduld = takt, geduld }()
	sitzTakt = time.Millisecond
	n := 0
	host := func(frei int) func(string) string {
		n = 0
		return func(name string) string {
			switch name {
			case "take_pilot":
				if n++; n <= frei {
					return `{"ok":false,"error":"Another AI is Nova already"}`
				}
			case "wait":
				return `{"ok":false,"error":"The game has been closed","released":true}`
			}
			return `{"ok":true}`
		}
	}
	c, rufe := sitzung(t, host(3))
	if rufe["take_pilot"] != 4 || rufe["wait"] != 1 || !strings.Contains(c.Snapshot().Fehler, "noch kein Spielstand geladen") {
		t.Error(rufe, c.Snapshot().Fehler)
	}
	ohneFehler(t, c)
	sitzGeduld = 20 * time.Millisecond
	if c, _ = sitzung(t, host(1<<30)); !strings.Contains(c.Snapshot().Fehler, "anderen Sitzung verbunden") {
		t.Error("eine fremde KI muss gemeldet werden:", c.Snapshot().Fehler)
	}
}

func TestAusgaberahmenIstNichtDerKontostand(t *testing.T) {
	const trust = `{"ok":true,"events":[{"entrusted":[{"ship":1752,"name":"Miner 1"}],"whole_company":true,"you_may_spend":484965,"event":"trust"}]}`
	c, _ := verkaufsCrew(t, "")
	c.buch.lerne(`{"credits":930576,"player_ship":{"id":1305,"name":"Wayfarer"}}`)
	c.buch.lerne(trust)
	if got := c.schlankesFunkereignis(trust); strings.Contains(got, "484965") || !strings.Contains(got, "Miner 1") {
		t.Error(got)
	}
	if got := c.buch.text("de", false); strings.Contains(got, "484965") || !strings.Contains(got, "Kontostand des Spielers: 930576 Credits") {
		t.Error(got)
	}
	if got := c.buch.text("en", true); !strings.Contains(got, "spending limit for orders (not the account balance): 484965") || !strings.Contains(got, "The player's account balance: 930576") {
		t.Error(got)
	}
}

// Der Storyteller rief eine tote Figur in einer Szene dreimal hintereinander an.
func TestToteFigurWirdNurEinmalVersucht(t *testing.T) {
	var antworten []*provider.Response
	for range 6 {
		antworten = append(antworten, antwort(ruf("act", `{"actions":[{"do":"call","person":"st2_dock","text":"Hallo, Alex."}]}`)))
	}
	n := map[string]int{}
	erzaehle(t, &drehbuchModell{antworten: antworten}, func(akt string) string {
		if strings.Contains(akt, "st2_dock") {
			n["st2_dock"]++
			return `{"ok":true,"results":[{"do":"call","ok":false,"error":"Bo B. Rask is dead or gone and speaks no more (only if they got out after all)"}]}`
		}
		return gut(akt)
	}, angerufen)
	if n["st2_dock"] != 1 {
		t.Error("Versuche mit der toten Figur:", n["st2_dock"])
	}
}

// Ablauf aus Dans Protokoll: Schild 89, 59, 9, dann Funkgespraech und Verlust.
func TestWarnungenImKampfGehenNichtUnter(t *testing.T) {
	const besetzt = `{"ok":false,"error":"The player is talking with Brielle on the radio: it was not said. Keep silent until the talk is over"}`
	spiele := func(danach ...string) []string {
		warner.wer, warner.bis = nil, time.Time{}
		c, _ := verkaufsCrew(t, "")
		c.aktuelleAnfrageChat = false
		imGespraech := false
		var gesagt []string
		c.host = &customCallHost{callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
			if imGespraech {
				return textErgebnis(besetzt), nil
			}
			gesagt = append(gesagt, args["text"].(string))
			return textErgebnis(`{"ok":true}`), nil
		}}
		jetzt := time.Now()
		melde := func(raw string) {
			jetzt = jetzt.Add(5 * time.Second)
			c.sprueche = 0
			c.buch.lerne(raw)
			c.warneBeiBeschuss(context.Background(), []mcp.Tool{{Name: "say"}}, raw, jetzt)
		}
		for _, schild := range []string{"89", "59", "9"} {
			melde(`{"events":[{"event":"player_under_fire","ship":1305,"hull":100,"shield":` + schild + `}]}`)
		}
		imGespraech = true
		melde(`{"events":[{"event":"player_under_fire","ship":1305,"hull":0,"shield":0}]}`)
		melde(`{"events":[{"event":"ship_lost","ship":1305}]}`)
		imGespraech = false
		for _, raw := range danach {
			melde(raw)
		}
		return gesagt
	}
	alt := `{"events":[{"event":"situation","player":{"ship":1305,"ship_name":"Wayfarer"}}]}`
	neu := `{"events":[{"event":"situation","player":{"ship":1752,"ship_name":"Magpie 1"}}]}`
	if got := spiele(alt, alt); len(got) != 3 || !strings.Contains(got[1], "fast weg, nur noch 9 Prozent") || !strings.Contains(got[2], "zerstört") {
		t.Errorf("%q", got)
	}
	if got := spiele(neu, alt); len(got) != 2 {
		t.Errorf("er sitzt schon im naechsten Schiff: %q", got)
	}
}

func TestAndererSpielstandGeladen(t *testing.T) {
	c, rufe := sitzung(t, func(name string) string {
		if name == "wait" {
			return `{"ok":false,"error":"The player has loaded another game: see 'pilots', and take the seat again","released":true,"events":[]}`
		}
		return `{"ok":true}`
	})
	if rufe["wait"] != 1 || rufe["say"] > 0 || !strings.Contains(c.Snapshot().Fehler, "noch kein Spielstand geladen") {
		t.Error(rufe, c.Snapshot().Fehler)
	}
	ohneFehler(t, c)
}

func TestLangerAuftragsnameBleibtGanz(t *testing.T) {
	c, _ := verkaufsCrew(t, "")
	const titel = `Hiro "Grim" Halvorsen und die Black Comet Clan-Bande in Merialis zur Strecke bringen`
	ev := map[string]any{"changed": []any{"new - mission 166 (" + titel + "): Funkverkehr der Plünderer in Merialis triangulieren - flown by the player"}}
	if got, _ := c.aenderung(ev, func(string) bool { return true }, time.Now()); !strings.Contains(got, titel) || strings.Contains(got, "…") {
		t.Error(got)
	}
}

// Ein Begleiter ohne eigene Schiffe verstand gar nichts und las dann irgendeine
// Handbuchseite vor.
func TestMitWemSprecheIch(t *testing.T) {
	werkzeuge := []mcp.Tool{{Name: "say"}, {Name: "order"}}
	frage := func(satz string, m *drehbuchModell) (string, bool, *drehbuchModell) {
		c, _ := verkaufsCrew(t, satz)
		c.cfg.BegleiterName, c.buch.schiffe, c.model = "RED", nil, m
		text, ok := c.beantworte(context.Background(), werkzeuge, `{"events":[{"event":"chat","from":"the player","text":"`+satz+`"}]}`)
		return text, ok, m
	}
	text, ok, m := frage("Hallo mit wem spreche ich?", &drehbuchModell{antworten: []*provider.Response{{Text: `{"rede":"Hey, hier ist RED, dein Begleiter."}`}}})
	if !ok || !strings.Contains(text, "RED") || len(m.anfragen) != 1 || !strings.Contains(m.anfragen[0].Messages[0].Content, "deinen Namen") {
		t.Error(ok, text, len(m.anfragen))
	}
	if text, ok, _ = frage("Wer bist du?", &drehbuchModell{}); !ok || !strings.Contains(text, "RED") {
		t.Error("auch ohne brauchbare Antwort des Modells:", text)
	}
	text, ok, _ = frage("Na, alles gut bei dir?", &drehbuchModell{
		deutungen: []string{`{"sinn":"er plaudert","orders":[],"art":"talk","thema":"other"}`},
		antworten: []*provider.Response{{Text: `{"rede":"Bei mir läuft alles rund, danke."}`}}})
	if !ok || !strings.Contains(text, "rund") {
		t.Error("Plaudern ohne eigene Schiffe:", ok, text)
	}
	if fragtNachNamen("Wer bist du und warum greifen mich die Piraten in Merialis an?") || fragtNachNamen("Was machen meine Händler?") {
		t.Error("das will mehr wissen")
	}
}

// RED fuehrte nur Miner 1 und erzaehlte auf die Frage nach den Haendlern von ihm.
func TestFrageNachHaendlernDieErNichtFuehrt(t *testing.T) {
	const ein = `{"events":[{"event":"chat","from":"the player","text":"Was machen meine Händler?"}]}`
	frage := func(schiffe, rede string) string {
		c, _ := verkaufsCrew(t, "Was machen meine Händler?")
		c.buch = bordbuch{}
		c.buch.lerne(schiffe)
		c.model = &drehbuchModell{
			deutungen: []string{`{"sinn":"er fragt, was Miner 1 macht","orders":[],"art":"question","thema":"ships"}`},
			antworten: []*provider.Response{{Text: rede}, {Text: rede}}}
		text, _ := c.beantworte(context.Background(), []mcp.Tool{{Name: "say"}, {Name: "order"}}, ein)
		return text
	}
	const miner = `{"id":1752,"name":"Miner 1","class":"Miner","order":"Auto-Bergbau","doing":"Bringt 985 Eis nach Varna"}`
	if got := frage(`{"led_ships":[`+miner+`]}`, `{"rede":"Miner 1 bringt Eis nach Varna."}`); !strings.Contains(got, "keine Händler") || !strings.Contains(got, "Miner 1") {
		t.Error("nur ein Miner:", got)
	}
	if got := frage(`{"led_ships":[`+miner+`,{"id":2,"name":"Karl","order":"Auto-Handel","doing":"Bringt 7 Stahl nach Varna"}]}`, "{}"); !strings.Contains(got, "Karl bringt 7 Stahl") || strings.Contains(got, "Miner") {
		t.Error("nur die Händler:", got)
	}
}

func TestAnvertrautIstKeinAuftrag(t *testing.T) {
	c, _ := verkaufsCrew(t, "")
	for feld, soll := range map[string]string{"entrusted": "anvertraut, du führst sie ab jetzt für ihn: Miner 1.", "taken_back": "wieder selbst, du führst sie nicht mehr: Miner 1."} {
		kurz := c.schlankesFunkereignis(`{"ok":true,"events":[{"` + feld + `":[{"ship":1752,"name":"Miner 1"}],"ships_you_lead":1,"you_may_spend":663480,"event":"trust"}]}`)
		if got := c.komprimiereEreignisDelta(kurz); !strings.Contains(got, soll) || strings.Contains(got, "663480") {
			t.Error(got)
		}
	}
}
