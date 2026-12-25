package companion

import (
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/mcp"
)

func TestBeobachtungNenntNurTatsachen(t *testing.T) {
	c, _ := verkaufsCrew(t, "")
	c.aktuelleAnfrageChat = false
	c.buch.lerne(`{"led_ships":[{"id":1,"name":"DU Magpie 1","doing":"Unterwegs"},{"id":2,"name":"Autohändler 1","doing":"Sucht Arbeit"},{"id":3,"name":"Autohändler 2","doing":"Bringt 84 Waffenkomponenten nach Meridian Bloom Werkzeugwerk"}]}`)
	ev, ok := nurAlltag(`{"events":[{"event":"situation","missions":[{"id":91,"title":"Patrouille in Braiasha","seconds_left":991}]}]}`)
	if !ok {
		t.Fatal("Lagebericht nicht erkannt")
	}
	jetzt := time.Now()
	if got := c.beobachtung(ev, jetzt); !strings.HasPrefix(got, "Autohändler 1 hat gerade nichts zu tun") {
		t.Error(got)
	}
	if got := c.beobachtung(ev, jetzt); got != "" {
		t.Errorf("ungebeten gesprächig: %s", got)
	}
	c.spielerWill = true
	for _, soll := range []string{"Für „Patrouille in Braiasha“ hast du noch 16 Minuten.", "Autohändler 2: Bringt 84 Waffenkomponenten nach Meridian Bloom Werkzeugwerk.", ""} {
		if got := c.beobachtung(ev, jetzt); got != soll {
			t.Errorf("%q statt %q", got, soll)
		}
	}
	if _, ok := nurAlltag(`{"events":[{"event":"mission_completed"}]}`); ok {
		t.Error("Missionserfolg ist kein Alltag")
	}
}

func TestFehlendesSchiffWirdGenannt(t *testing.T) {
	c, _ := verkaufsCrew(t, "Lass jemanden patrouillieren")
	tool := mcp.Tool{Name: "order", InputSchema: []byte(`{"type":"object","properties":{"order":{"type":"string"},"ship":{"type":"integer"}}}`)}
	if got := c.pruefeBefehl(tool, map[string]any{"order": "patrol"}); !strings.Contains(got, "DU Magpie 1 = 1") {
		t.Error(got)
	}
	c.frage = "Autohändler 2 soll patrouillieren"
	args := map[string]any{"order": "patrol"}
	if got := c.pruefeBefehl(tool, args); got != "" || args["ship"] != 3.0 {
		t.Error(got, args)
	}
}
