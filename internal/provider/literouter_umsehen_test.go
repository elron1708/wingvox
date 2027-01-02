package provider

import (
	"strings"
	"testing"
)

// Aeltere Ergebnisse duerfen schrumpfen, aber nicht spurlos verschwinden.
func TestLiteRouterVergisstNachgesehenesNicht(t *testing.T) {
	req := Request{System: strings.Repeat("Regel. ", 3000), Messages: []Message{{Role: "user", Content: "AUFTRAG GESUCHT"}}}
	for _, was := range []string{"moment", "player", "sector", "hulls", "diplomacy", "station"} {
		req.Messages = append(req.Messages, Message{Role: "assistant", ToolCalls: []ToolCall{{Name: "see", Arguments: was}}}, Message{Role: "tool", Name: "see", Content: was + strings.Repeat(" ö", 4000)})
	}
	got := fuerLiteRouter(req)
	text := got.Messages[0].Content
	for _, was := range []string{"AUFTRAG GESUCHT", "aufgerufen: moment", "aufgerufen: player", "see: moment", "see: station"} {
		if !strings.Contains(text, was) {
			t.Errorf("%q fehlt", was)
		}
	}
	if n := len(got.System) + len(text); n > lrEingabe {
		t.Errorf("zu lang: %d", n)
	}
}
