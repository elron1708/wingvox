package companion

import "testing"

func TestVersprechenUndBitte(t *testing.T) {
	sagt := func(s string) bool {
		return versprichtSchiffe([]any{map[string]any{"do": "call", "text": s}})
	}
	for _, s := range []string{"Zwei Jäger sind unterwegs. Sie sind in Kürze bei dir.", "Ich schicke sie. Sie sind auf dem Weg zu dir.", "Wir schicken euch welche!"} {
		if !sagt(s) {
			t.Errorf("Versprechen übersehen: %s", s)
		}
	}
	for _, s := range []string{"Ich schicke Ihnen die Koordinaten der Station.", "Die Jäger sind gerade nicht verfügbar.", "Sie sind auf dem Weg nach Tarsis, richtig?"} {
		if sagt(s) {
			t.Errorf("kein Versprechen: %s", s)
		}
	}
	for s, will := range map[string]bool{
		"Ja. Bitte schickt mir zwei Jäger als Verstärkung.": true, "Könnt ihr mir Jäger mitgeben?": true, "Can you send some fighters?": true,
		"Wo kann ich Schiffe kaufen?": false, "Was kostet das Eis?": false, "Hast du die Jäger gesehen?": false,
	} {
		if reWillSchiffe.MatchString(s) != will {
			t.Errorf("Bitte um Schiffe %q: nicht %v", s, will)
		}
	}
}
