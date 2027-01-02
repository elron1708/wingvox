package companion

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
)

func TestAuftragBeginntErstNachDemJa(t *testing.T) {
	for antwort, soll := range map[string]bool{
		`"choice":1,"answer":"Annehmen"`:                     true,
		`"choice":2,"answer":"Ablehnen"`:                     false,
		`"answer":"Ja, mach ich.","in_their_own_words":true`: true,
		`"answer":"Nein, jetzt nicht."`:                      false,
		`"answer":"Erzählen Sie mir mehr."`:                  false,
		`"answer":"none, in time"`:                           false,
	} {
		var gesendet []string
		c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: "Storyteller"}, &customCallHost{callFn: func(_ string, args map[string]any) (*mcp.ToolResult, error) {
			gesendet = append(gesendet, fmt.Sprint(args))
			return textErgebnis(`{"ok":true,"results":[{"do":"mission","ok":true}]}`), nil
		}}, &drehbuchModell{})
		if err != nil {
			t.Fatal(err)
		}
		c.erz.missionen.karte = true
		ctx, tools := context.Background(), []mcp.Tool{{Name: "act"}}
		neu := func() map[string]any {
			return map[string]any{"actions": []any{map[string]any{"do": "mission", "title": "Lagebild", "person": "st222_dock", "text": "Sieh dich um.",
				"reward": map[string]any{"credits": 3000.0}, "steps": []any{map[string]any{"goto": map[string]any{"sector": 9.0}}}}}}
		}
		args := neu()
		if p := c.richteRegie(ctx, tools, args); p != "" {
			t.Fatal(p)
		}
		frage := args["actions"].([]any)[0].(map[string]any)
		if frage["do"] != "call" || frage["person"] != "st222_dock" || fmt.Sprint(frage["choices"]) != "[Annehmen Ablehnen]" || !strings.Contains(fmt.Sprint(frage["text"]), "3000") {
			t.Fatalf("keine Frage: %v", frage)
		}
		c.bringeAngebot(ctx, tools[0], args, `{"ok":true,"results":[{"do":"call","message":128,"ok":true}]}`)
		if c.richteRegie(ctx, tools, neu()) == "" {
			t.Error("zweites Angebot, obwohl der Spieler noch überlegt")
		}
		c.beantworteAngebot(ctx, tools, `{"events":[{"event":"answered","message":"127","choice":1}]}`, time.Now())
		if len(gesendet) != 0 {
			t.Fatalf("fremde Antwort zählt nicht: %v", gesendet)
		}
		c.beantworteAngebot(ctx, tools, `{"events":[{"event":"answered","message":"128",`+antwort+`}]}`, time.Now())
		if (len(gesendet) == 1 && strings.Contains(gesendet[0], "do:mission")) != soll {
			t.Errorf("%s: %v", antwort, gesendet)
		}
		if antwort == `"answer":"Erzählen Sie mir mehr."` {
			if c.erz.missionen.angebot == nil {
				t.Error("Rückfrage verwirft das Angebot")
			}
			continue
		}
		if c.zuViel("Nächster", time.Now()) == "" {
			t.Errorf("%s: sofort der nächste Auftrag", antwort)
		}
	}
}

func angebotsSpiel(t *testing.T, antworten ...string) (*Controller, *[]string) {
	t.Helper()
	gesendet := &[]string{}
	c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: "Storyteller"}, &customCallHost{callFn: func(_ string, args map[string]any) (*mcp.ToolResult, error) {
		*gesendet = append(*gesendet, fmt.Sprint(args))
		return textErgebnis(antworten[min(len(*gesendet), len(antworten))-1]), nil
	}}, &drehbuchModell{})
	if err != nil {
		t.Fatal(err)
	}
	c.erz.missionen.karte = true
	return c, gesendet
}

// Dieselbe Figur spricht in der Szene schon: ein Funkspruch statt zweier. Nimmt
// das Spiel gerade keinen Anruf an, kommt das Angebot als Nachricht.
func TestFigurBietetAuftragAn(t *testing.T) {
	c, gesendet := angebotsSpiel(t, `{"ok":false,"error":"there is nobody with the key"}`, `{"ok":true,"results":[{"do":"message","message":5,"ok":true}]}`)
	ctx, act := context.Background(), mcp.Tool{Name: "act"}
	args := map[string]any{"actions": []any{
		map[string]any{"do": "call", "person": "mira", "text": "Hier Mira. Mein Frachter ist überfällig."},
		map[string]any{"do": "mission", "title": "Der verlorene Frachter", "text": "x", "steps": []any{map[string]any{"goto": map[string]any{"sector": 9.0}}}},
	}}
	if p := c.richteRegie(ctx, []mcp.Tool{act}, args); p != "" {
		t.Fatal(p)
	}
	liste := args["actions"].([]any)
	frage := liste[0].(map[string]any)
	if len(liste) != 1 || frage["person"] != "mira" || !strings.Contains(fmt.Sprint(frage["text"]), "überfällig. ") || strings.Contains(fmt.Sprint(frage["text"]), "verlorene") {
		t.Fatalf("%v", liste)
	}
	if !c.bringeAngebot(ctx, act, args, `{"ok":false,"error":"the player wants calls out of the blue only so often"}`) {
		t.Fatal("kam nicht an")
	}
	if len(*gesendet) != 2 || !strings.Contains((*gesendet)[1], "do:message") || c.erz.missionen.angebot.nachricht != "5" {
		t.Errorf("%v %+v", *gesendet, c.erz.missionen.angebot)
	}
}

// Lehnt das Spiel den Auftrag nach dem Ja ab, verbessert ihn das Modell, und der
// Spieler wird nicht noch einmal gefragt.
func TestZusageGiltAuchNachKorrektur(t *testing.T) {
	c, _ := angebotsSpiel(t, `{"ok":false,"error":"no ship hull called Späher"}`)
	ctx, tools := context.Background(), []mcp.Tool{{Name: "act"}}
	neu := func() map[string]any {
		return map[string]any{"actions": []any{map[string]any{"do": "mission", "title": "Jagd", "steps": []any{map[string]any{"goto": map[string]any{"sector": 9.0}}}}}}
	}
	args := neu()
	_ = c.richteRegie(ctx, tools, args)
	c.bringeAngebot(ctx, tools[0], args, `{"ok":true,"results":[{"ok":true,"message":3}]}`)
	if c.beantworteAngebot(ctx, tools, `{"events":[{"event":"answered","message":"3","choice":1}]}`, time.Now()) {
		t.Error("das Modell erfährt nichts von der Absage")
	}
	nennt(t, c.missionsLage(`{}`), "no ship hull called")
	args = neu()
	_ = c.richteRegie(ctx, tools, args)
	if args["actions"].([]any)[0].(map[string]any)["do"] != "mission" {
		t.Errorf("fragt noch einmal: %v", args)
	}
}

// Dan, 2.1.2027: Dreimal schrieb die KI denselben Satz neu, weil das Spiel gerade
// keinen Anruf annahm. Jetzt geht er ohne neue Anfrage als Nachricht hinaus.
func TestAnrufWirdGleichZurNachricht(t *testing.T) {
	c, gesendet := angebotsSpiel(t, `{"ok":true,"results":[{"do":"message","message":5,"ok":true}]}`)
	ctx, act := context.Background(), mcp.Tool{Name: "act"}
	args := map[string]any{"actions": []any{map[string]any{"do": "call", "person": "mira", "text": "Gut gemacht."}}}
	absage := `{"ok":false,"results":[{"do":"call","ok":false,"error":"the player wants calls out of the blue only so often (calls): the next may come in 415 seconds"}]}`
	if _, da := c.stattAnruf(ctx, act, args, absage); !da || len(*gesendet) != 1 || !strings.Contains((*gesendet)[0], "do:message") || !strings.Contains((*gesendet)[0], "Gut gemacht.") {
		t.Errorf("%v", *gesendet)
	}
	if time.Until(c.erz.missionen.anrufAb) < 400*time.Second {
		t.Error("die Pause ist nicht gemerkt")
	}
	if _, da := c.stattAnruf(ctx, act, args, `{"ok":false,"error":"there is nobody with the key"}`); da {
		t.Error("auch bei einer anderen Absage gesendet")
	}
}

func TestFortsetzungBringtNeues(t *testing.T) {
	r := &gefuehrteRegie{faden: &faden{anlaesse: []string{"Jemand hat gestern zwei Ankerplanken abgemeldet, und niemand kennt die Unterschrift."}}}
	if !r.wiederholt("Jemand hat zwei Ankerplanken abgemeldet, niemand kennt die Unterschrift.", "Tarsis") {
		t.Error("die alte Erzählung gilt als neu")
	}
	if r.wiederholt("Die Unterschrift stammt von einem Händler, der heute Nacht geflohen ist.", "Tarsis") {
		t.Error("eine echte Fortsetzung wurde verworfen")
	}
}
