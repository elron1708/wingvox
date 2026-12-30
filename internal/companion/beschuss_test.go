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

// Der Ablauf aus Dans Mitschnitt: Das Schiff ging verloren, und Nova schwieg.
func TestWarnungUnterBeschuss(t *testing.T) {
	warner.wer, warner.bis = nil, time.Time{}
	var gesagt, befehle []string
	neu := func(name string) *Controller {
		c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: name}, &customCallHost{callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
			if name == "say" {
				gesagt = append(gesagt, fmt.Sprint(args["text"]))
				return textErgebnis(`{"ok":true}`), nil
			}
			befehle = append(befehle, fmt.Sprint(args["order"], args["ship"], args["target"]))
			if args["ship"] == 2.0 {
				return textErgebnis(`{"ok":false,"error":"Unbewaffnet"}`), nil
			}
			return textErgebnis(`{"ok":true}`), nil
		}}, &drehbuchModell{})
		if err != nil {
			t.Fatal(err)
		}
		c.buch.lerne(`{"led_ships":[{"id":1,"name":"Magpie","sector":5},{"id":2,"name":"Autohändler 1","sector":121},{"id":3,"name":"Kestrel","sector":121}],"player_ship":{"id":1305,"name":"Wayfarer","sector":121}}`)
		return c
	}
	nova, sam := neu("Nova"), neu("Sam")
	tools := []mcp.Tool{{Name: "say"}, {Name: "order"}}
	jetzt := time.Now()
	for i, lage := range [][2]int{{100, 62}, {95, 0}, {88, 0}, {84, 0}, {54, 0}, {20, 0}} {
		ev := fmt.Sprintf(`{"events":[{"event":"player_under_fire","hull":%d,"shield":%d,"ship":1305}]}`, lage[0], lage[1])
		for _, c := range []*Controller{nova, sam} {
			if !c.warneBeiBeschuss(context.Background(), tools, ev, jetzt.Add(time.Duration(i)*8*time.Second)) {
				t.Fatal("Beschuss nicht behandelt")
			}
		}
	}
	nova.warneBeiBeschuss(context.Background(), tools, `{"events":[{"event":"ship_lost","ship":1305}]}`, jetzt.Add(50*time.Second))
	if len(gesagt) != 5 || !strings.Contains(gesagt[0], "Kestrel kommt") || !strings.Contains(gesagt[2], "54 Prozent") || !strings.Contains(gesagt[4], "Umschalt und A") {
		t.Errorf("%d: %q", len(gesagt), gesagt)
	}
	if fmt.Sprint(befehle) != "[protect2 1305 protect3 1305]" && fmt.Sprint(befehle) != "[protect21305 protect31305]" {
		t.Errorf("%q", befehle)
	}
	if nova.warneBeiBeschuss(context.Background(), tools, `{"events":[{"event":"docked","ship":2}]}`, jetzt) {
		t.Error("harmloses Ereignis abgefangen")
	}
}

func TestSpielSeitenBeantwortenFragen(t *testing.T) {
	got := handbuchSeiten(`{"pages":[{"title":"Schiffswechsel","text":"Rechtsklicke eines deiner Schiffe."},{"title":"Schiffe kaufen","text":"An einer Werft."},{"title":"Bergbau","text":"x"}]}`)
	if got != "Schiffswechsel: Rechtsklicke eines deiner Schiffe.\nSchiffe kaufen: An einer Werft." {
		t.Error(got)
	}
}

func TestWichtigeMeldungWirdNachgeholt(t *testing.T) {
	warner.wer, warner.bis = nil, time.Time{}
	nachholTakt = time.Millisecond
	defer func() { nachholTakt = time.Second }()
	gesagt := make(chan string, 4)
	versuche := 0
	c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: "Nova"}, &customCallHost{callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
		versuche++
		if versuche == 1 {
			return textErgebnis(`{"ok":false,"error":"You spoke on your own 12 seconds ago. Unasked, one line in 20 seconds"}`), nil
		}
		gesagt <- fmt.Sprint(args["text"])
		return textErgebnis(`{"ok":true}`), nil
	}}, &drehbuchModell{})
	if err != nil {
		t.Fatal(err)
	}
	c.kampf.stufe, c.beschossen = 3, "99"
	if !c.warneBeiBeschuss(context.Background(), []mcp.Tool{{Name: "say"}}, `{"events":[{"event":"ship_lost","ship":99}]}`, time.Now()) {
		t.Fatal("Verlust nicht erkannt")
	}
	select {
	case s := <-gesagt:
		if !strings.Contains(s, "zerstört") {
			t.Error(s)
		}
	case <-time.After(3 * time.Second):
		t.Error("die abgelehnte Meldung ging verloren")
	}
}
