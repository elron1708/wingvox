package companion

import "testing"

func TestWoIstEineStation(t *testing.T) {
	for frage, art := range map[string]string{
		"wo ist die nächste Werft?":                       "Werft",
		"Nova, wo gibt's hier ne Werft?":                  "Werft",
		"Wo liegt der nächste Außenposten":                "Außenposten",
		"where is the nearest shipyard?":                  "shipyard",
		"wo finde ich eine Handelsstation in der Nähe":    "Handelsstation",
		"wo ist die Werft von Falke gebaut worden?":       "",
		"wo ist Falke?":                                   "",
		"Wo kann ich in der Werft mein Schiff verkaufen?": "",
	} {
		ist := ""
		if m := reStationGesucht.FindStringSubmatch(frage); m != nil {
			ist = m[1]
		}
		if ist != art {
			t.Errorf("%q: %q statt %q", frage, ist, art)
		}
	}
}

func TestWoKlickenFragtNachDemMenue(t *testing.T) {
	for frage, soll := range map[string]bool{
		"wo muss ich klicken um meine Einnahmen zu sehen?": true,
		"Was muss ich drücken, um anzudocken?":             true,
		"auf welcher Seite stehen meine Gewinne?":          true,
		"what do I press to dock?":                         true,
		"was haben meine Händler eingenommen?":             false,
		"wie viel Gewinn machen wir?":                      false,
	} {
		if (&Controller{frage: frage}).themaZu("profit") == "game" != soll {
			t.Errorf("%q falsch eingeordnet", frage)
		}
	}
}

func TestNichtGefundenIstKeineAuskunft(t *testing.T) {
	c := &Controller{}
	for text, soll := range map[string]bool{
		"Ich finde den Sektornamen nicht im Handbuch.": true,
		"Dazu finde ich nichts.":                       true,
		"Ich sehe hier keine Andockpunkte.":            true,
		"I can't find that in the handbook.":           true,
		"Die Werft findest du im Sektor Lundre.":       false,
		"Falke hat keine Raketen mehr.":                false,
	} {
		if c.ohneAuskunft(text) != soll {
			t.Errorf("%q falsch", text)
		}
	}
}
