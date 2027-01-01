package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// auftragsSpiel spielt die Regeln des Spiels nach: Ein Auftrag ohne Brett beginnt
// sofort, ein Anruf mit choices wird beantwortet, ein Schritt ohne Ort hat keine
// Autoroute, und am Ziel endet der Schritt.
type auftragsSpiel struct {
	regieSpiel
	antwort string           // was der Spieler auf ein Angebot drueckt, leer: er reagiert nicht
	laufend []map[string]any // angenommene Auftraege
	angebot []map[string]any
	zuFrueh bool
	gesagt  bool
}

func (s *auftragsSpiel) CallTool(ctx context.Context, name string, args map[string]any) (*mcp.ToolResult, error) {
	if name == "see" && args["what"] == "map" {
		return textErgebnis(`{"ok":true,"sectors":[{"id":53,"name":"Zeneven"},{"id":88,"name":"Tyoris"}]}`), nil
	}
	if name != "act" {
		return s.regieSpiel.CallTool(ctx, name, args)
	}
	roh, _ := json.Marshal(args)
	s.akte = append(s.akte, string(roh))
	var akt struct{ Actions []map[string]any }
	_ = json.Unmarshal(roh, &akt)
	var erg []map[string]any
	for _, a := range akt.Actions {
		r := map[string]any{"do": a["do"], "ok": true}
		switch a["do"] {
		case "mission":
			s.zuFrueh = s.zuFrueh || !s.gesagt
			s.laufend = append(s.laufend, a)
		case "call", "message":
			if a["choices"] == nil {
				break
			}
			s.angebot = append(s.angebot, a)
			r["message"] = 40 + len(s.angebot)
			wahl := map[string]string{"Annehmen": "1", "Ablehnen": "2"}[s.antwort]
			ev := fmt.Sprintf(`{"ok":true,"events":[{"event":"answered","message":"%d","choice":%s,"answer":"%s"}]}`, 40+len(s.angebot), wahl, s.antwort)
			if wahl == "" {
				ev = `{"ok":true,"events":[{"event":"sector","name":"Zeneven"}]}`
			}
			s.gesagt = s.antwort == "Annehmen"
			s.mu.Lock()
			s.ereignisse = append([]string{ev}, s.ereignisse...)
			s.mu.Unlock()
		}
		erg = append(erg, r)
	}
	text, _ := json.Marshal(map[string]any{"ok": true, "results": erg})
	return textErgebnis(string(text)), nil
}

// Der ganze Weg eines Auftrags in der echten Schleife: Die Figur fragt, der Spieler
// entscheidet, und jeder Schritt hat ein Ziel fuer die Autoroute.
func TestAuftragVomAngebotBisZumZiel(t *testing.T) {
	for _, sparen := range []bool{false, true} {
		for _, antwort := range []string{"Annehmen", "Ablehnen", ""} {
			t.Setenv("GALAXY_SPAR_CONFIG", t.TempDir()+"/config.json")
			s := &auftragsSpiel{antwort: antwort, regieSpiel: regieSpiel{vollesSpiel: vollesSpiel{ereignisse: []string{missionFehlt}, fertig: make(chan struct{})}}}
			m := &merkModell{antworten: []*provider.Response{{ToolCalls: []provider.ToolCall{
				tcRuf("1", "act", `{"actions":[{"do":"mission","title":"Statusbericht erstatten","person":"st222_dock","text":"Sieh in Tyoris nach dem Rechten.","steps":[{"goto":{"sector":"Tyoris"}},{"task":"Statusbericht erstatten"}]}]}`), tcRuf("2", "wait", `{}`)}}}}
			c, err := New(config.Config{Anbieter: "custom", BasisURL: "http://127.0.0.1:1/v1", Modell: "x", BegleiterName: "Storyteller", SparModus: sparen}, s, m)
			if err != nil {
				t.Fatal(err)
			}
			if err := c.Start(context.Background()); err != nil {
				t.Fatal(err)
			}
			select {
			case <-s.fertig:
			case <-time.After(5 * time.Second):
				t.Fatal("Schleife kam nicht ans Ende")
			}
			c.Stop()
			if s.zuFrueh {
				t.Errorf("%q: Auftrag begann ohne Zusage: %q", antwort, s.akte)
			}
			if len(s.angebot) != 1 || s.angebot[0]["person"] != "st222_dock" {
				t.Errorf("%q: kein Angebot von der Figur: %v", antwort, s.angebot)
			}
			if soll := map[string]int{"Annehmen": 1}[antwort]; len(s.laufend) != soll {
				t.Fatalf("%q: %d Aufträge statt %d: %q", antwort, len(s.laufend), soll, s.akte)
			}
			for _, a := range s.laufend {
				for i, schritt := range a["steps"].([]any) {
					if b, _ := json.Marshal(schritt); !strings.Contains(string(b), `"sector":88`) && (i == 0 || !strings.Contains(string(b), `"wait":`)) {
						// Ein wait endet am Ziel davor von selbst, alles andere braucht einen Ort.
						t.Errorf("Schritt %d hat kein Ziel für die Autoroute: %s", i+1, b)
					}
				}
			}
		}
	}
}
