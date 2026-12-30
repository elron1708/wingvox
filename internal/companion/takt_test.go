package companion

import (
	"context"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// Bei „Oft“ bittet das Spiel in ruhigen Minuten um eine Bemerkung.
func TestBemerkungInRuhigerMinute(t *testing.T) {
	c, _ := verkaufsCrew(t, "")
	c.aktuelleAnfrageChat, c.spielerWill = false, true
	m := c.model.(*drehbuchModell)
	m.antworten = []*provider.Response{{Text: "Merialis wirkt heute friedlich."}, {Text: "Merialis wirkt heute friedlich."}}
	ruhig := `{"events":[{"event":"situation","player":{"sector_name":"Merialis","hull":100},"note":"a quiet moment is yours to fill"}]}`
	c.meldeBeobachtung(context.Background(), []mcp.Tool{{Name: "say"}}, ruhig, time.Now())
	if !strings.Contains(c.letzterSpruch, "Merialis") {
		t.Errorf("Bemerkung erwartet, kam %q", c.letzterSpruch)
	}
	c.letzterSpruch, c.spielerWill = "", false
	c.meldeBeobachtung(context.Background(), []mcp.Tool{{Name: "say"}}, ruhig, time.Now())
	if c.letzterSpruch != "" {
		t.Errorf("bei „Ab und zu“ bleibt es still, kam %q", c.letzterSpruch)
	}
}

// Ohne BRAIN handelt ein Begleiter nicht von allein: Meldet das Spiel, dass sich
// nichts geaendert hat, kostet das beim Token-Sparen keine Anfrage.
func TestNichtsZuTunNurOhneBrain(t *testing.T) {
	c, err := New(config.Config{Anbieter: "openrouter", Modell: "x", BegleiterName: "Mira", SparModus: true}, &customCallHost{}, &drehbuchModell{})
	if err != nil {
		t.Fatal(err)
	}
	c.klasse = klasseLage
	nichts := `{"events":[{"event":"situation","note":"Nothing of weight changed since the last one: act or speak only if you have a reason to"}]}`
	if !c.nichtsZuTun(nichts) || c.nichtsZuTun(`{"events":[{"event":"situation"}]}`) {
		t.Error("nur die Lage ohne Aenderung wartet")
	}
	if c.hatBrain = true; c.nichtsZuTun(nichts) {
		t.Error("mit BRAIN entscheidet die KI selbst")
	}
	c.hatBrain = false
	if c.SetzeSparen(false); c.nichtsZuTun(nichts) {
		t.Error("ohne Sparen geht jede Meldung an die KI")
	}
}

func TestLetzteNachrichtenBeginnenBeimSpieler(t *testing.T) {
	h := []provider.Message{{Role: "user", Content: "a"}, {Role: "assistant"}, {Role: "user", Content: "b"}, {Role: "assistant"}, {Role: "tool"}}
	if got := letzteNachrichten(h, 2); len(got) != 3 || got[0].Content != "b" {
		t.Errorf("%+v", got)
	}
	if got := letzteNachrichten(h, 9); len(got) != 5 {
		t.Errorf("%+v", got)
	}
}

// Nach einem Neustart schickt das Spiel „Meldet sich“ nicht eigens, der Hinweis
// in der ruhigen Meldung muss reichen.
func TestRedewunschAusRuhigerMeldung(t *testing.T) {
	c := &Controller{}
	c.merkeRedewunsch(`{"events":[{"event":"situation","note":"The player set you to speak often: a quiet moment is yours to fill"}]}`)
	if c.stufe() != redenOft {
		t.Fatal("„Oft“ nicht aus der Meldung uebernommen")
	}
	c.merkeRedewunsch(`{"event":"trust","talk":"normal"}`)
	if c.stufe() != redenSelten {
		t.Fatal("Umschalten auf „Ab und zu“ nicht uebernommen")
	}
}
