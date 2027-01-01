//go:build go1.25

package spielsim

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"galaxyspar/internal/provider"
)

// Die echten Antworten des Storytellers aus einem Mitschnitt laufen noch einmal
// durch Wingvox, diesmal im nachgestellten Spiel: Der Spieler nimmt jedes Angebot
// an und drueckt danach auf Autoroute.
//
//	WINGVOX_MITSCHNITT=spielmitschnitt.txt go test -run RegieNachspiel -v ./internal/spielsim

type regieszene struct {
	wann      time.Time
	ereignis  map[string]any
	antworten []*provider.Response
}

func liesRegie(roh []byte, r *Regie) (szenen []*regieszene) {
	lies := bufio.NewScanner(bytes.NewReader(roh))
	lies.Buffer(nil, 64<<20)
	leitung := ""
	for lies.Scan() {
		var z struct {
			Art, Was, Zeit, Begleiter, Zweck string
			Leitung                          json.Number
			Gesendet                         struct {
				Name      string
				Arguments map[string]any
			}
			Antwort json.RawMessage
		}
		if json.Unmarshal(lies.Bytes(), &z) != nil {
			continue
		}
		wann, _ := time.Parse("2006-01-02 15:04:05.000", z.Zeit)
		if z.Art == "ki-antwort" && z.Begleiter == "Storyteller" && z.Zweck == "erzählen" && len(szenen) > 0 {
			var a struct {
				Choices []struct {
					Message struct {
						Content   string
						ToolCalls []struct {
							ID       string
							Function struct{ Name, Arguments string }
						} `json:"tool_calls"`
					}
				}
			}
			if json.Unmarshal(z.Antwort, &a) != nil || len(a.Choices) == 0 {
				continue
			}
			m := a.Choices[0].Message
			p := &provider.Response{Text: m.Content}
			for _, t := range m.ToolCalls {
				p.ToolCalls = append(p.ToolCalls, provider.ToolCall{ID: t.ID, Name: t.Function.Name, Arguments: t.Function.Arguments})
			}
			s := szenen[len(szenen)-1]
			s.antworten = append(s.antworten, p)
		}
		if z.Art != "spiel" || z.Was != "tools/call" {
			continue
		}
		if z.Gesendet.Name == "take_pilot" && z.Gesendet.Arguments["pilot"] == "Storyteller" {
			leitung = z.Leitung.String()
		}
		if z.Leitung.String() != leitung {
			continue
		}
		var a struct {
			Content []struct{ Text json.RawMessage }
		}
		if json.Unmarshal(z.Antwort, &a) != nil || len(a.Content) == 0 {
			continue
		}
		text := a.Content[0].Text
		var wort string
		if json.Unmarshal(text, &wort) == nil {
			text = json.RawMessage(wort)
		}
		var doc map[string]any
		if json.Unmarshal(text, &doc) != nil {
			continue
		}
		switch z.Gesendet.Name {
		case "take_pilot":
			if doc["actions"] != nil {
				r.Anweisung = doc
			}
			r.lerne(doc, "")
		case "wait":
			r.lerne(doc, "")
			if doc["events"] != nil {
				szenen = append(szenen, &regieszene{wann: wann, ereignis: doc})
			}
		default:
			r.lerne(doc, "")
		}
	}
	return szenen
}

// lerne liest Orte, Stationen und Figuren aus den Antworten des Spiels.
func (r *Regie) lerne(v any, feld string) {
	switch x := v.(type) {
	case string:
		if m := regexp.MustCompile(`^(\d+)\s+(.+?)\s+\(`).FindStringSubmatch(x); m != nil && feld == "sectors" {
			r.Orte[ganz(m[1])] = m[2]
		}
	case []any:
		for _, el := range x {
			r.lerne(el, feld)
		}
	case map[string]any:
		for _, h := range alsAny(x["hulls"]) {
			n, _, _ := strings.Cut(fmt.Sprint(h), ":")
			r.Klassen = append(r.Klassen, n)
		}
		if s, _ := x["sector_name"].(string); s != "" {
			r.Orte[ganz(x["sector"])] = s
		}
		name, _ := x["name"].(string)
		if x["event"] == "sector_entered" {
			r.Orte[ganz(x["sector"])] = name
		}
		if n := ganz(x["station"]); n > 0 && name != "" && x["sector"] != nil {
			r.Stationen[n] = Amt{Sektor: ganz(x["sector"]), Name: name}
		}
		if n := ganz(x["id"]); n > 0 && (feld == "docked_at" || feld == "stations") && x["sector"] != nil {
			r.Stationen[n] = Amt{Sektor: ganz(x["sector"]), Name: name}
		}
		if p, _ := x["person"].(string); p != "" && name != "" && !reStationsfigur.MatchString(p) {
			r.Figuren[p] = name
		}
		if p, _ := x["key"].(string); p != "" && name != "" && !reStationsfigur.MatchString(p) {
			r.Figuren[p] = name
		}
		for k, el := range x {
			r.lerne(el, k)
		}
	}
}

func alsAny(v any) []any { l, _ := v.([]any); return l }

func TestRegieNachspiel(t *testing.T) {
	pfad := os.Getenv("WINGVOX_MITSCHNITT")
	if pfad == "" {
		t.Skip("braucht einen Mitschnitt")
	}
	roh, err := os.ReadFile(pfad)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GALAXY_SPAR_CONFIG", t.TempDir()+"/config.json")
	r := NeueRegie()
	r.Orte, r.Stationen = map[int]string{}, map[int]Amt{}
	r.Begleiter = []string{"Nova", "RED"}
	szenen := liesRegie(roh, r)
	// Leute einer Station kommen im Mitschnitt oft nur mit ihrer Nummer vor.
	for _, m := range regexp.MustCompile(`st(\d+)_(?:dock|control|chief)`).FindAllSubmatch(roh, -1) {
		if n := ganz(string(m[1])); r.Stationen[n].Name == "" {
			r.Stationen[n] = Amt{Sektor: -1, Name: fmt.Sprintf("Station %d", n)}
		}
	}
	for _, m := range regexp.MustCompile(`docked at (\d+) ([\p{L} ]+?) (?:Außenposten|Werft)`).FindAllSubmatch(roh, -1) {
		for id, n := range r.Orte {
			if n == string(m[2]) {
				r.Stationen[ganz(string(m[1]))] = Amt{Sektor: id, Name: n + " Außenposten"}
			}
		}
	}
	ordner := t.TempDir()
	synctest.Test(t, func(t *testing.T) { spieleSzenen(t, r, szenen, ordner) })
}

type recorder struct{ jetzt []*provider.Response }

func (*recorder) ActiveModel() string          { return "x" }
func (*recorder) Models() []provider.ModelInfo { return nil }
func (m *recorder) Chat(context.Context, provider.Request) (*provider.Response, error) {
	if len(m.jetzt) == 0 {
		return &provider.Response{ToolCalls: []provider.ToolCall{{ID: "w", Name: "wait", Arguments: "{}"}}}, nil
	}
	a := m.jetzt[0]
	m.jetzt = m.jetzt[1:]
	return a, nil
}

func spieleSzenen(t *testing.T, r *Regie, szenen []*regieszene, ordner string) {
	m := &recorder{}
	r.schlange = make(chan string, 64) // in der gestellten Zeit
	wartet := make(chan struct{}, 64)
	ende, c := starteRegie(t, r, m, ordner, wartet)
	defer ende()
	<-wartet
	schlecht, gesamt, abgelehnt := 0, 0, 0
	zeige := func(wie string, bis int) {
		r.mu.Lock()
		neu := append([]Akt(nil), r.Akte[bis:]...)
		r.mu.Unlock()
		for _, a := range neu {
			gesamt++
			if a.Fehler != "" {
				abgelehnt++
			}
			if a.Do() != "note" && a.Do() != "recap" && a.Do() != "thread" && a.Do() != "chronicle" {
				t.Logf("      %.420s", a)
			}
		}
		for _, v := range r.Verstoesse(neu) {
			schlecht++
			t.Logf("   FALSCH %s: %s", wie, v)
		}
	}
	for i, s := range szenen {
		if i > 0 {
			time.Sleep(min(max(s.wann.Sub(szenen[i-1].wann), 0), 10*time.Minute))
		}
		bis := len(r.Akte)
		m.jetzt = nil
		// Auftraege der Geschichte fuehrt jetzt das nachgestellte Spiel.
		var evs, namen []any
		for _, el := range s.ereignis["events"].([]any) {
			ev := el.(map[string]any)
			if strings.HasPrefix(fmt.Sprint(ev["event"]), "mission_") && (ev["mod"] == "@story" || ev["event"] == "mission_needed" && r.Auftrag != nil) || ev["event"] == "answered" {
				continue
			}
			evs, namen = append(evs, ev), append(namen, fmt.Sprint(ev["event"], " ", ev["name"]))
		}
		if mo, _ := s.ereignis["moment"].(map[string]any); mo != nil {
			r.Sektor = ganz(mo["sector"])
		}
		if r.Auftrag != nil { // seit der letzten Szene hingeflogen
			titel := r.Auftrag.Titel
			if err := r.Autoroute(); err != nil {
				schlecht++
				t.Logf("   FALSCH: %v", err)
				r.GibtAuf()
			} else {
				t.Logf("      Autoroute: „%s“ erledigt", titel)
			}
			<-wartet
			bis = len(r.Akte)
			if mo, _ := s.ereignis["moment"].(map[string]any); mo != nil {
				r.Sektor = ganz(mo["sector"])
			}
		}
		if len(evs) == 0 {
			if len(s.antworten) == 0 {
				continue
			}
			evs = append(evs, map[string]any{"event": "moment", "note": "quiet"})
		}
		t.Logf("%s %v, %d Antworten der KI", s.wann.Format("15:04:05"), namen, len(s.antworten))
		s.ereignis["events"] = evs
		b, _ := json.Marshal(s.ereignis)
		m.jetzt = s.antworten
		r.schlange <- string(b)
		<-wartet
		zeige("Szene", bis)
		if f := r.Frage(); f != nil {
			bis = len(r.Akte)
			auftrag := strings.Contains(fmt.Sprint(f.Tat["choices"]), "Annehmen")
			_ = r.Antworte(1)
			<-wartet
			zeige("Antwort", bis)
			if auftrag {
				if r.Auftrag == nil {
					schlecht++
					t.Logf("   FALSCH: nach dem Ja läuft kein Auftrag")
				}
			}
		}
	}
	_ = c
	t.Logf("%d Aktionen, %d vom Spiel abgelehnt, %d Fehler, erledigt: %q", gesamt, abgelehnt, schlecht, r.Erledigt)
}
