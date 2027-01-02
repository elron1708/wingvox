package companion

import (
	"context"
	"strings"
	"testing"

	"galaxyspar/internal/provider"
)

func TestFreiesEreignisLaesstNurDoppeltesWeg(t *testing.T) {
	c := &Controller{}
	raw := `{"ok":true,"log":[],"then":"Answer \"at once\" & wait.","events":[{"event":"situation","player":{"ship":7,"hull":80,"x":1},"missions":[{"title":"Eis holen"}],` +
		`"your_ships":[{"id":1,"name":"Alba","hull":90,"x":3},{"id":2,"name":"Brise","hull":50,"enemy_near":"Korsar"},{"id":3,"name":"Cirrus"}]}],` +
		`"led_ships":[{"id":1,"name":"Alba","hull":90,"x":3.2,"automation":{"on":true}},{"id":2,"name":"Brise","hull":55}],"player_ship":{"id":7,"hull":80,"x":1.1,"cargo":{"ice":4}}}`
	eins := c.freiesEreignis(raw, nil)
	nennt(t, eins, "Eis holen", "at once", `"your_ships":[{"enemy_near":"Korsar","id":2,"name":"Brise"},{"id":3,"name":"Cirrus"}]`,
		`"player_ship":{"cargo":{"ice":4},"id":7}`, `"automation"`, `"hull":55`)
	verschweigt(t, eins, `"ok"`, `"log"`)

	// Der Satz kommt erst wieder, wenn er aus dem Verlauf gefallen ist.
	h := []provider.Message{{Role: "user", Content: "Meldung:\n" + eins}}
	verschweigt(t, c.freiesEreignis(raw, h), "at once")
	nennt(t, c.freiesEreignis(raw, h[:0]), "at once")

	if got := c.freiesEreignis("kein JSON", nil); got != "kein JSON" {
		t.Error(got)
	}
	nennt(t, c.freiesEreignis(`{"events":[{"event":"situation","your_ships":[{"id":1}]}]}`, nil), "your_ships")
}

type waermer struct {
	provider.ChatModel
	gelesen []provider.Request
}

func (w *waermer) Models() []provider.ModelInfo { return nil }
func (w *waermer) ActiveModel() string          { return "x" }
func (w *waermer) Vorwaermen(_ context.Context, r provider.Request) error {
	w.gelesen = append(w.gelesen, r)
	return nil
}

func TestKuerztInRuheUndLiestGleichVor(t *testing.T) {
	w := &waermer{}
	c := &Controller{model: w}
	c.cfg.Anbieter, c.cfg.LokalFrei, c.cfg.BegleiterName = "custom", true, "Alba"
	var h []provider.Message
	for range 10 {
		h = append(h, provider.Message{Role: "user", Content: strings.Repeat("x", gedaechtnisZeichen/12)}, provider.Message{Role: "assistant", Content: "gut"})
	}
	if got := c.kuerzeInRuhe(context.Background(), h[:12]); len(got) != 12 || len(w.gelesen) != 0 {
		t.Errorf("zu frueh gekuerzt: %d, %d", len(got), len(w.gelesen))
	}
	got := c.kuerzeInRuhe(context.Background(), h)
	if len(got) >= len(h) || got[0].Role != "user" || len(w.gelesen) != 1 {
		t.Fatalf("%d Nachrichten, %d gelesen", len(got), len(w.gelesen))
	}
	if r := w.gelesen[0].Messages; len(r) != len(got)+1 || r[0].Content != got[0].Content {
		t.Errorf("liest etwas anderes vor: %d statt %d", len(r), len(got)+1)
	}
}
