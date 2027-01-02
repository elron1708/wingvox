package spielsim

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// sucher sucht immer weiter; folgsam antwortet er, sobald der Hinweis kommt.
type sucher struct {
	folgsam bool
	n       int
	suchen  int
	gesagt  bool
}

func (*sucher) ActiveModel() string          { return "sucher" }
func (*sucher) Models() []provider.ModelInfo { return nil }
func (s *sucher) Chat(_ context.Context, r provider.Request) (*provider.Response, error) {
	gefragt, hinweis := false, false
	for _, m := range r.Messages {
		gefragt = gefragt || strings.Contains(m.Content, "lohnt sich so ein")
		hinweis = hinweis || strings.Contains(m.Content, "Such nicht weiter")
	}
	ruf := func(name, arg string) (*provider.Response, error) {
		s.n++
		return &provider.Response{ToolCalls: []provider.ToolCall{{ID: fmt.Sprint("r", s.n), Name: name, Arguments: arg}}}, nil
	}
	switch {
	case !gefragt || s.gesagt:
		return ruf("wait", `{}`)
	case hinweis && s.folgsam:
		s.gesagt = true
		return ruf("say", `{"text":"Das weiß ich nicht genau."}`)
	}
	s.suchen++
	return ruf("handbook", fmt.Sprintf(`{"search":"Station %d"}`, s.n))
}

func TestSucheImHandbuchHoertAuf(t *testing.T) {
	var tools []mcp.Tool
	for _, liste := range [][]mcp.Tool{amtswerkzeuge(), {{Name: "handbook"}}} {
		for _, w := range liste {
			if w.Name != "handbook" || len(tools) > 0 && tools[len(tools)-1].Name != "handbook" {
				tools = append(tools, w)
			}
		}
	}
	for _, folgsam := range []bool{true, false} {
		m := &sucher{folgsam: folgsam}
		r := Runde{Name: "Suche", Vorher: func(w *Welt) { w.CEO = true }, Schritte: []Schritt{
			satz("nur Frage", "lohnt sich so ein Außenposten?", func(l Lage) string {
				if m.suchen < 3 || m.suchen > 6 || l.Gesagt == "" {
					return fmt.Sprintf("%d Suchen, gesagt: %q", m.suchen, l.Gesagt)
				}
				return ""
			})}}
		err := SpieleFrei(context.Background(), r, m, "x", t.TempDir(), &Einladung{Tools: tools}, func(e Ergebnis) {
			if e.Fehler != "" {
				t.Errorf("folgsam %v: %s", folgsam, e)
			}
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
