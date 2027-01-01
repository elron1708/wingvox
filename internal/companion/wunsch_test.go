package companion

import "testing"

func TestWillArbeit(t *testing.T) {
	for satz, will := range map[string]bool{
		"Hast du vielleicht Arbeit für mich?":      true,
		"Gibt es was für mich zu tun?":             true,
		"Kann ich dir irgendwie helfen?":           true,
		"Got any jobs for a pilot?":                true,
		"Ich suche einen neuen Auftrag.":           true,
		"Nein, ich will gerade keinen Auftrag.":    false,
		"Ich habe keine Zeit für noch eine Arbeit": false,
		"Schönes Wetter heute.":                    false,
		"none, in time":                            false,
	} {
		if willArbeit(map[string]any{"event": "answered", "answer": satz}) != will {
			t.Errorf("%q: erwartet %v", satz, will)
		}
	}
	if willArbeit(map[string]any{"event": "companions_talk", "text": "Hast du Arbeit?"}) {
		t.Error("nur Worte des Spielers zaehlen")
	}
}
