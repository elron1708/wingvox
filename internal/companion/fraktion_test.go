package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
	"galaxyspar/internal/wissen"
)

var ceoTools = []mcp.Tool{{Name: "say"}, {Name: "map"}, {Name: "state"}, {Name: "options"}, {Name: "look"},
	{Name: "order", InputSchema: []byte(`{"type":"object","properties":{"order":{"type":"string","enum":["hold","build","repair_ships","make_peace"]},"what":{"type":"string"},"sector":{"type":"integer"},"amount":{"type":"integer"},"id":{"type":"integer"},"ship":{"type":"integer"}}}`)},
	{Name: "show", InputSchema: []byte(`{"type":"object","properties":{"page":{"type":"string","enum":["map","missions","empire"]},"text":{"type":"string"},"station":{"type":"integer"},"course":{"type":"boolean"},"note":{"type":"string"}}}`)}}

const ceoLage = `{"state":{"led_ships":[{"id":7,"name":"Miner 1","doing":"Baut Eis ab"}],"you_lead":{"faction_as_ceo":true},"faction":{"name":"Nordbund","treasury":500000,"damaged_ships":[{"id":41}]}}}`

func ceo(t *testing.T, antworten ...string) (*Controller, *[]string) {
	c, _ := verkaufsCrew(t, "bau einen außenposten in tarsis")
	m := &drehbuchModell{}
	for _, a := range antworten {
		m.antworten = append(m.antworten, &provider.Response{Text: a})
	}
	c.model = m
	rufe := &[]string{}
	c.host = &customCallHost{callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
		switch name {
		case "state":
			return textErgebnis(ceoLage), nil
		case "map":
			return textErgebnis(`{"map":{"sectors":[{"id":30,"name":"Tarsis","jumps":1,"stations":[{"id":212,"name":"Tarsis-Werft","kind":"Werft"}]}]}}`), nil
		case "options":
			return textErgebnis(`{"ok":true,"cost":120000}`), nil
		case "look":
			return textErgebnis(`{"ok":true,"page":"empire","buttons":["Finanzen","Annehmen (grey: zu teuer)"]}`), nil
		}
		b, _ := json.Marshal(args)
		*rufe = append(*rufe, name+string(b))
		return textErgebnis(`{"ok":true}`), nil
	}}
	c.cfg.BildschirmAnsehen = true
	c.buch.lerne(ceoLage)
	return c, rufe
}

func TestCeoNenntKostenUndWartetAufJa(t *testing.T) {
	ctx := context.Background()
	c, rufe := ceo(t, `{"befehl":"build"}`, `{"what":"outpost","sector":"30","amount":"","id":""}`)
	got := c.ceoAuftrag(ctx, ceoTools, time.Now())
	if !strings.Contains(got, "120000") || !strings.Contains(got, "Soll ich das machen?") || len(*rufe) != 0 {
		t.Fatalf("%q %q", got, *rufe)
	}
	c.frage = "ja mach"
	c.ceoBestaetigt(ctx, ceoTools, time.Now())
	if fmt.Sprint(*rufe) != `[order{"order":"build","sector":30,"what":"outpost"}]` {
		t.Errorf("%q", *rufe)
	}
	c, rufe = ceo(t, `{"befehl":"build"}`, `{"what":"outpost","sector":"30","amount":"","id":""}`)
	c.ceoAuftrag(ctx, ceoTools, time.Now())
	c.frage = "ja, aber warte noch"
	c.ceoBestaetigt(ctx, ceoTools, time.Now())
	c.frage = "ja"
	if c.ceoBestaetigt(ctx, ceoTools, time.Now()) != "" || len(*rufe) != 0 {
		t.Errorf("abgelehnt ist abgelehnt: %q", *rufe)
	}
}

func TestCeoErfindetKeinenOrt(t *testing.T) {
	c, rufe := ceo(t, `{"befehl":"build"}`, `{"what":"outpost","sector":"999","amount":"","id":""}`)
	if got := c.ceoAuftrag(context.Background(), ceoTools, time.Now()); !strings.Contains(got, "finde ich nicht") || c.ceoPlan != nil || len(*rufe) != 0 {
		t.Errorf("%q %q", got, *rufe)
	}
}

func TestNurDerCeoFuehrtDieFraktion(t *testing.T) {
	c, rufe := ceo(t)
	if got := c.pflegtFraktion(context.Background(), ceoTools, time.Now()); got == "" || fmt.Sprint(*rufe) != `[order{"order":"repair_ships"}]` {
		t.Errorf("%q %q", got, *rufe)
	}
	if got := c.pflegtFraktion(context.Background(), ceoTools, time.Now()); got != "" {
		t.Errorf("zweimal: %q", got)
	}
	if !strings.Contains(c.fraktionsText(500), "treasury 500000") {
		t.Error(c.fraktionsText(500))
	}
	c.buch.lerne(`{"you_lead":{"faction_as_ceo":false}}`)
	if c.ceoBefehle(ceoTools) != nil || c.fraktionsText(500) != "" {
		t.Error("abgesetzt, führt aber weiter")
	}
}

func TestHelferLeuchtetDenWeg(t *testing.T) {
	for _, f := range []struct{ antwort, wahl, soll string }{
		{"Drück J, dann bist du auf der Seite Missionen.", `{"seite":"missions","knopf":""}`, `"page":"missions"`},
		{"Klick auf Finanzen.", `{"seite":"keine","knopf":"Finanzen"}`, `"text":"Finanzen"`},
		{"Das geht mit der Maus.", "", ""},
		{"Öffne die Karte.", `{"seite":"missions","knopf":""}`, ""}, // davon war nie die Rede
	} {
		c, rufe := ceo(t, f.wahl)
		c.istAssistent, c.frage = true, "Wie geht das?"
		c.seiten = []wissen.Seite{{Titel: "Menü", Text: "map: \"Karte\", key [M]\nmissions: \"Missionen\", key [J]\nempire: \"Imperium\", key [P]"}}
		c.zeigeWeg(context.Background(), ceoTools, f.antwort)
		if got := strings.Join(*rufe, " "); f.soll == "" && got != "" || !strings.Contains(got, f.soll) {
			t.Errorf("%q: %q", f.antwort, got)
		}
		c.istAssistent = false
		*rufe = nil
		c.zeigeWeg(context.Background(), ceoTools, f.antwort)
		if len(*rufe) != 0 {
			t.Error("nur der Helfer darf zeigen")
		}
	}
	c, rufe := ceo(t)
	c.istAssistent, c.frage = true, "Wo ist die nächste Werft?"
	c.zeigeWeg(context.Background(), ceoTools, "Die nächste ist Tarsis-Werft.")
	if got := strings.Join(*rufe, " "); !strings.Contains(got, `"station":212`) || !strings.Contains(got, `"course":true`) {
		t.Error(got)
	}
}
