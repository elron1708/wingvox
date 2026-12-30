//go:build go1.25

package companion

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// TestNachspielCrew spielt die lokale Crew mit allen Begleitern zugleich nach, zu
// den Zeiten aus der Aufnahme. Verstanden wird, was die KI damals verstand; die
// Antworten stehen in Wingvox' eigenen Worten. Danach steht da, wer was gesagt und
// befohlen haette.
//
//	WINGVOX_MITSCHNITT=spielmitschnitt.txt go test -run TestNachspielCrew -v ./internal/companion

type crewBuehne struct {
	mu     sync.Mutex
	beginn time.Time // Uhrzeit der Aufnahme
	start  time.Time // Uhrzeit im Test
	zeilen []string
	sprach time.Time
}

func (b *crewBuehne) schreibe(wer, text string) {
	b.zeilen = append(b.zeilen, b.beginn.Add(time.Since(b.start)).Format("15:04:05")+" "+wer+" "+text)
}

type crewSpiel struct {
	*aufnahme
	ende    context.CancelFunc
	b       *crewBuehne
	nr      int
	gefragt bool
}

func (s *crewSpiel) ListTools(context.Context) ([]mcp.Tool, error) { return s.tools, nil }
func (s *crewSpiel) CallTool(ctx context.Context, name string, args map[string]any) (*mcp.ToolResult, error) {
	switch name {
	case "wait":
		if s.nr >= len(s.meldung) {
			s.ende()
			<-ctx.Done()
			return nil, ctx.Err()
		}
		time.Sleep(time.Until(s.b.start.Add(s.zeit[s.nr].Sub(s.b.beginn))))
		s.nr++
		satz := satzDesSpielers(s.meldung[s.nr-1])
		if s.gefragt = satz != ""; s.gefragt {
			s.b.mu.Lock()
			s.b.schreibe(s.wer, "HÖRT "+satz)
			s.b.mu.Unlock()
		}
		return textErgebnis(s.meldung[s.nr-1]), nil
	case "say":
		s.b.mu.Lock()
		defer s.b.mu.Unlock()
		if !s.gefragt && time.Since(s.b.sprach) < 8*time.Second { // wie das Spiel: einer nach dem anderen
			return textErgebnis(`{"ok":false,"error":"You spoke on your own 5 seconds ago. Unasked, one line in 20 seconds"}`), nil
		}
		s.b.sprach = time.Now()
		s.b.schreibe(s.wer, "SAGT "+fmt.Sprint(args["text"]))
		return textErgebnis(`{"ok":true}`), nil
	case "order":
		s.b.mu.Lock()
		defer s.b.mu.Unlock()
		b, _ := json.Marshal(args)
		s.b.schreibe(s.wer, "BEFIEHLT "+string(b))
		return textErgebnis(`{"ok":true}`), nil
	}
	if a := s.auskunft[name]; len(a) > 0 {
		return textErgebnis(a[min(s.nr, len(a)-1)]), nil
	}
	return textErgebnis(`{"ok":true}`), nil
}

var reSpielerSagt = regexp.MustCompile(`Der Spieler sagt: „(.*)“`)

// crewModell versteht die Saetze so wie in der Aufnahme.
type crewModell struct{ verstanden map[string]string }

func (m *crewModell) ActiveModel() string          { return "x" }
func (m *crewModell) Models() []provider.ModelInfo { return nil }
func (m *crewModell) Chat(_ context.Context, r provider.Request) (*provider.Response, error) {
	time.Sleep(time.Second)
	if n := len(r.Messages); n > 0 && r.Format != nil && strings.Contains(string(r.Format), `"orders"`) {
		if s := reSpielerSagt.FindStringSubmatch(r.Messages[n-1].Content); s != nil {
			return &provider.Response{Text: m.verstanden[s[1]]}, nil
		}
	}
	return &provider.Response{}, nil
}

func TestNachspielCrew(t *testing.T) {
	pfad := os.Getenv("WINGVOX_MITSCHNITT")
	if pfad == "" {
		t.Skip("braucht einen Mitschnitt")
	}
	roh, err := os.ReadFile(pfad)
	if err != nil {
		t.Fatal(err)
	}
	m := &crewModell{map[string]string{}}
	lies := bufio.NewScanner(bytes.NewReader(roh))
	lies.Buffer(nil, 64<<20)
	for lies.Scan() {
		var z struct {
			Art, Zweck, Gelesen string
			Text                json.RawMessage
		}
		if json.Unmarshal(lies.Bytes(), &z) == nil && z.Art == "ki" && z.Zweck == "verstehen" {
			if s := reSpielerSagt.FindStringSubmatch(z.Gelesen); s != nil {
				m.verstanden[s[1]] = string(z.Text)
			}
		}
	}
	t.Setenv("GALAXY_SPAR_CONFIG", t.TempDir()+"/config.json")
	b := &crewBuehne{}
	var spiele []*crewSpiel
	var namen []string
	for _, a := range liesMitschnitt(roh) {
		if IstStorytellerName(a.wer) {
			continue
		}
		if b.beginn.IsZero() || a.zeit[0].Before(b.beginn) {
			b.beginn = a.zeit[0]
		}
		spiele, namen = append(spiele, &crewSpiel{aufnahme: a, b: b}), append(namen, a.wer)
	}
	if len(spiele) == 0 {
		t.Skip("keine Begleiter in der Aufnahme")
	}
	synctest.Test(t, func(t *testing.T) {
		b.start = time.Now()
		crew := NeueCrew()
		var alle []*Controller
		for _, s := range spiele {
			c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: s.wer}, s, m)
			if err != nil {
				t.Fatal(err)
			}
			c.SetzeKollegen(namen)
			c.SetzeCrew(crew)
			ctx, ende := context.WithCancel(context.Background())
			defer ende()
			s.ende = ende
			if err := c.Start(ctx); err != nil {
				t.Fatal(err)
			}
			alle = append(alle, c)
		}
		for _, c := range alle {
			c.Warte()
			t.Log(c.Status())
		}
	})
	sort.SliceStable(b.zeilen, func(i, j int) bool { return b.zeilen[i][:8] < b.zeilen[j][:8] })
	t.Logf("%d Zeilen\n%s", len(b.zeilen), strings.Join(b.zeilen, "\n"))
}
