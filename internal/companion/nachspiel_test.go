//go:build go1.25

package companion

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/mitschnitt"
	"galaxyspar/internal/provider"
)

// Nachspielen: Ein Mitschnitt aus dem echten Spiel laeuft noch einmal durch Wingvox,
// als Cloud mit und ohne „Token sparen“ und lokal. Danach steht da, was das Spiel
// geschickt hat und keine Anfrage an die KI enthielt.
//
//	WINGVOX_MITSCHNITT=spielmitschnitt.txt go test -run TestNachspiel -v ./internal/companion

type aufnahme struct {
	wer      string
	tools    []mcp.Tool
	meldung  []string            // Antworten auf wait
	zeit     []time.Time         // wann sie kamen
	auskunft map[string][]string // Aufruf -> Antworten in Reihenfolge
}

// liesMitschnitt trennt nach Verbindung: Jeder Begleiter hat seine eigene.
func liesMitschnitt(roh []byte) []*aufnahme {
	leitungen := map[string]*aufnahme{}
	letzte := map[string]string{}
	var folge []*aufnahme
	var werkzeuge []mcp.Tool // die gleiche Liste steht nur einmal in der Aufnahme
	lies := bufio.NewScanner(bytes.NewReader(roh))
	lies.Buffer(nil, 64<<20)
	for lies.Scan() {
		var z struct {
			Art, Was, Zeit string
			Leitung        json.Number
			Gesendet       struct {
				Name      string
				Arguments json.RawMessage
			}
			Antwort json.RawMessage
		}
		ok := json.Unmarshal(lies.Bytes(), &z) == nil
		if ok && z.Art == "start" { // die Leitungen zaehlen nach jedem Start wieder ab eins
			leitungen, letzte = map[string]*aufnahme{}, map[string]string{}
		}
		if !ok || z.Art != "spiel" || len(z.Antwort) == 0 {
			continue
		}
		a := leitungen[z.Leitung.String()]
		if a == nil {
			a = &aufnahme{auskunft: map[string][]string{}, tools: werkzeuge}
			leitungen[z.Leitung.String()] = a
			folge = append(folge, a)
		}
		if z.Was == "tools/list" {
			var liste struct{ Tools []mcp.Tool }
			if json.Unmarshal(z.Antwort, &liste) == nil && len(liste.Tools) > 0 {
				a.tools, werkzeuge = liste.Tools, liste.Tools
			}
			continue
		}
		name := z.Gesendet.Name
		if z.Was != "tools/call" || name == "" {
			continue
		}
		ruf := name + string(z.Gesendet.Arguments)
		text := letzte[ruf]
		if string(z.Antwort) != `"(wie beim letzten Mal)"` {
			var antwort struct {
				Content []struct{ Text json.RawMessage }
			}
			if json.Unmarshal(z.Antwort, &antwort) != nil || len(antwort.Content) == 0 {
				continue
			}
			text = string(antwort.Content[0].Text)
			var wort string
			var frei any
			if json.Unmarshal([]byte(text), &wort) == nil {
				text = wort // kein verpacktes JSON
			} else if json.Unmarshal([]byte(text), &frei) == nil {
				text = kurzJSON(frei) // Umlaute ausgeschrieben
			}
			letzte[ruf] = text
		}
		switch name {
		case "wait":
			a.meldung = append(a.meldung, text)
			zeit, _ := time.Parse("2006-01-02 15:04:05.000", z.Zeit)
			a.zeit = append(a.zeit, zeit)
		case "take_pilot":
			if strings.HasPrefix(text, `{"error"`) {
				continue // das Spiel war noch nicht so weit
			}
			var args struct{ Pilot string }
			_ = json.Unmarshal(z.Gesendet.Arguments, &args)
			a.wer = args.Pilot
			fallthrough
		default:
			a.auskunft[name] = append(a.auskunft[name], text)
		}
	}
	return slices.DeleteFunc(folge, func(a *aufnahme) bool { return len(a.meldung) == 0 || len(a.auskunft["take_pilot"]) == 0 })
}

// aufnahmeSpiel antwortet wie das Spiel in der Aufnahme.
type aufnahmeSpiel struct {
	*aufnahme
	nr   int
	ende context.CancelFunc
	z    *zuhoerer
}

func (s *aufnahmeSpiel) ListTools(context.Context) ([]mcp.Tool, error) { return s.tools, nil }
func (s *aufnahmeSpiel) CallTool(ctx context.Context, name string, _ map[string]any) (*mcp.ToolResult, error) {
	if name == "wait" {
		if s.nr >= len(s.meldung) {
			s.ende()
			return nil, ctx.Err()
		}
		if s.nr > 0 && s.nr < len(s.zeit) {
			// Nur kurz schlafen: Die Uhr im Test springt sofort weiter. Naechte dazwischen zaehlen nicht.
			time.Sleep(min(max(s.zeit[s.nr].Sub(s.zeit[s.nr-1]), 0), 10*time.Minute))
		}
		s.nr++
		if satz := satzDesSpielers(s.meldung[s.nr-1]); satz != "" {
			if s.z.offen != "" {
				s.z.taub = append(s.z.taub, s.z.offen)
			}
			s.z.offen = satz
		}
		return textErgebnis(s.meldung[s.nr-1]), nil
	}
	antworten := s.auskunft[name]
	if len(antworten) == 0 || name == "say" || name == "order" || name == "act" {
		return textErgebnis(`{"ok":true}`), nil
	}
	return textErgebnis(antworten[min(s.nr, len(antworten)-1)]), nil
}

// zuhoerer merkt sich alles, was die KI zu lesen bekommt.
type zuhoerer struct {
	gelesen  strings.Builder
	anfragen int
	zeichen  int
	offen    string   // gerade gesagt, noch keine Anfrage dazu
	gehoert  []string // Saetze des Spielers bisher
	kennt    [2]int   // von den letzten zehn standen so viele im Verlauf, von so vielen
	taub     []string // Saetze, die in der Anfrage danach fehlten
}

// satzDesSpielers ist, was der Spieler dem Begleiter in dieser Meldung sagt.
func satzDesSpielers(raw string) string {
	var doc struct {
		Events []struct{ Event, From, Text string }
	}
	_ = json.Unmarshal([]byte(raw), &doc)
	for _, e := range doc.Events {
		if e.Event == "chat" && e.From == "the player" {
			return e.Text
		}
	}
	return ""
}

func (z *zuhoerer) ActiveModel() string          { return "x" }
func (z *zuhoerer) Models() []provider.ModelInfo { return nil }
func (z *zuhoerer) Chat(_ context.Context, r provider.Request) (*provider.Response, error) {
	z.anfragen++
	neu := r.System
	for _, m := range r.Messages {
		neu += "\n" + m.Content
	}
	z.zeichen += len(neu)
	z.gelesen.WriteString(neu + "\n")
	if z.offen == "" || r.Format != nil {
		return &provider.Response{}, nil
	}
	steht := func(satz string) bool {
		return strings.Contains(neu, satz) || strings.Contains(neu, strings.Trim(kurzJSON(satz), `"`))
	}
	if !steht(z.offen) {
		z.taub = append(z.taub, z.offen)
	}
	for _, satz := range z.gehoert[max(0, len(z.gehoert)-10):] {
		if z.kennt[1]++; steht(satz) {
			z.kennt[0]++
		}
	}
	z.gehoert, z.offen = append(z.gehoert, z.offen), ""
	id := fmt.Sprint("c", z.anfragen)
	return &provider.Response{ToolCalls: []provider.ToolCall{{ID: id, Name: "say", Arguments: `{"text":"Verstanden."}`}, {ID: id + "w", Name: "wait", Arguments: `{}`}}}, nil
}

// blaetter zerlegt eine Meldung in ihre einzelnen Angaben. Zahlen allein beweisen
// nichts, verglichen werden darum nur Texte.
func blaetter(v any, pfad string, out map[string]string) {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			blaetter(e, strings.TrimPrefix(pfad+"."+k, "."), out)
		}
	case []any:
		for _, e := range x {
			blaetter(e, pfad+"[]", out)
		}
	case string:
		if strings.TrimSpace(x) != "" {
			out[x] = pfad
		}
	}
}

func fehlendes(meldungen []string, gelesen string) (von int, fehlt map[string][]string) {
	fehlt = map[string][]string{}
	gesehen := map[string]bool{}
	for _, raw := range meldungen {
		var doc any
		if json.Unmarshal([]byte(raw), &doc) != nil {
			continue
		}
		b := map[string]string{}
		blaetter(doc, "", b)
		for text, pfad := range b {
			if gesehen[pfad+text] {
				continue
			}
			gesehen[pfad+text] = true
			von++
			if verpackt := strings.Trim(kurzJSON(text), `"`); !strings.Contains(gelesen, text) && !strings.Contains(gelesen, verpackt) {
				fehlt[pfad] = append(fehlt[pfad], text)
			}
		}
	}
	return von, fehlt
}

func spieleNach(t *testing.T, a *aufnahme, cfg config.Config) *zuhoerer {
	t.Helper()
	t.Setenv("GALAXY_SPAR_CONFIG", t.TempDir()+"/config.json")
	z := &zuhoerer{}
	cfg.BegleiterName, cfg.Modell, cfg.Sprache = a.wer, "x", "de"
	pfad := t.TempDir() + "/config.json"
	synctest.Test(t, func(t *testing.T) {
		ctx, ende := context.WithCancel(context.Background())
		defer ende()
		c, err := New(cfg, &aufnahmeSpiel{aufnahme: a, ende: ende, z: z}, z)
		if err != nil {
			t.Fatal(err)
		}
		c.SetzeKonfigurationspfad(pfad)
		if err := c.Start(ctx); err != nil {
			t.Fatal(err)
		}
		c.Warte()
	})
	return z
}

func TestNachspiel(t *testing.T) {
	pfad := os.Getenv("WINGVOX_MITSCHNITT")
	if pfad == "" {
		t.Skip("braucht einen Mitschnitt")
	}
	roh, err := os.ReadFile(pfad)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range liesMitschnitt(roh) {
		for _, art := range []struct {
			name string
			cfg  config.Config
		}{
			{"Cloud ohne Sparen", config.Config{Anbieter: "deepseek", Schluessel: "k"}},
			{"Cloud mit Sparen", config.Config{Anbieter: "deepseek", Schluessel: "k", SparModus: true}},
			{"Lokal", config.Config{Anbieter: "ollama"}},
		} {
			z := spieleNach(t, a, art.cfg)
			von, fehlt := fehlendes(append(slices.Clone(a.meldung), a.auskunft["take_pilot"]...), z.gelesen.String())
			n := 0
			var pfade []string
			for p, l := range fehlt {
				n += len(l)
				pfade = append(pfade, p)
			}
			sort.Slice(pfade, func(i, j int) bool { return len(fehlt[pfade[i]]) > len(fehlt[pfade[j]]) })
			t.Logf("%s, %s: %d Meldungen, %d Anfragen, %d Zeichen, %d von %d Angaben fehlen", a.wer, art.name, len(a.meldung), z.anfragen, z.zeichen, n, von)
			t.Logf("   Gespräch: %d Sätze des Spielers, %d ohne Anfrage an die KI %q, von den letzten zehn Sätzen noch bekannt: %d von %d", len(z.gehoert)+len(z.taub), len(z.taub), z.taub, z.kennt[0], z.kennt[1])
			for _, p := range pfade {
				t.Logf("   %4d  %s, z. B. %s", len(fehlt[p]), p, kurzText(fmt.Sprintf("%q", fehlt[p][0]), 160))
			}
		}
	}
}

// Ohne „Token sparen“ darf der KI nichts fehlen, was das Spiel geschickt hat, auch
// nicht aus Meldungen, die Wingvox zusammenfasst.
func TestOhneSparenFehltDerKINichts(t *testing.T) {
	lang := strings.Repeat("Ein langer Satz aus dem Funk. ", 40) + "Ende."
	a := &aufnahme{wer: "Nova",
		tools: []mcp.Tool{{Name: "take_pilot"}, {Name: "wait"}, {Name: "say"}, {Name: "order"}, {Name: "state"}},
		meldung: []string{
			`{"ok":true,"events":[{"event":"trust","talk":"normal","note":"set you to speak now and then"}],"log":["Autohändler 2 verkauft Eis"],"then":"Call wait again at once."}`,
			`{"ok":true,"events":[{"event":"sector","ship":7,"sector_name":"Merialis"}],"led_ships":[{"id":7,"name":"Magpie","doing":"Baut Eis ab"}],"then":"Call wait again at once."}`,
			`{"ok":true,"events":[{"event":"chat","from":"RED","to":"Ada","text":"` + lang + `"}],"overheard":[{"from":"the player","to":"RED","text":"Red, was machst du?"}]}`,
			`{"ok":true,"events":[{"event":"player_under_fire","ship":1305,"shield":40,"by":"Black Comet"}]}`,
			`{"ok":true,"events":[{"event":"personality","personality":"Mürrisch und knapp","how_to_talk":"kurz angebunden"}]}`,
			`{"ok":true,"events":[{"event":"situation","note":"only if you have a reason to","their_logbook_lately":["Sprung nach Ostukar."],"missions":[{"title":"Eis holen"}]}]}`,
			`{"ok":true,"events":[{"event":"chat","from":"the player","text":"Was gibt es Neues?"}]}`,
		},
		auskunft: map[string][]string{"take_pilot": {`{"ok":true,"pilot":"Nova","personality":"Locker","how_to_talk":"kurz","how_to_think":"BRAIN on","orders":[{"order":"dock","does":"Dock there","example":"dock at 217"}],"state":{"player":{"credits_text":"viel Geld"}},"extra":{"rule":"Never lie"}}`}}}
	z := spieleNach(t, a, config.Config{Anbieter: "deepseek", Schluessel: "k"})
	if _, fehlt := fehlendes(append(slices.Clone(a.meldung), a.auskunft["take_pilot"]...), z.gelesen.String()); len(fehlt) > 0 {
		t.Errorf("fehlt: %q", fehlt)
	}
}

// Was der Mitschnitt schreibt, liest das Nachspielen wieder ein.
func TestMitschnittLaesstSichNachspielen(t *testing.T) {
	pfad := t.TempDir() + "/m.txt"
	if err := mitschnitt.Beginne(pfad, "test"); err != nil {
		t.Fatal(err)
	}
	defer mitschnitt.Ende()
	ruf := func(name string, args map[string]any, text string) {
		antwort, _ := json.Marshal(map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}})
		mitschnitt.Spiel(3, "tools/call", map[string]any{"name": name, "arguments": args}, antwort, nil, 0)
	}
	mitschnitt.Spiel(3, "tools/list", nil, json.RawMessage(`{"tools":[{"name":"wait","inputSchema":{"type":"object"}},{"name":"take_pilot"}]}`), nil, 0)
	ruf("take_pilot", map[string]any{"pilot": "Nova"}, `{"ok":true,"how_to_talk":"kurz"}`)
	chat := `{"ok":true,"events":[{"event":"chat","from":"the player","text":"Moin"}]}`
	ruf("wait", nil, chat)
	ruf("wait", nil, chat)
	ruf("state", nil, "nur Text")
	roh, err := os.ReadFile(pfad)
	if err != nil {
		t.Fatal(err)
	}
	l := liesMitschnitt(roh)
	if len(l) != 1 || l[0].wer != "Nova" || len(l[0].tools) != 2 || len(l[0].meldung) != 2 || l[0].meldung[0] != l[0].meldung[1] || l[0].auskunft["state"][0] != "nur Text" {
		t.Fatalf("%+v", l)
	}
	for _, cfg := range []config.Config{{Anbieter: "deepseek", Schluessel: "k"}, {Anbieter: "ollama"}} {
		if z := spieleNach(t, l[0], cfg); z.anfragen == 0 || !strings.Contains(z.gelesen.String(), "Moin") {
			t.Errorf("%s: %d Anfragen", cfg.Anbieter, z.anfragen)
		}
	}
}
