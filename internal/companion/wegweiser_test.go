package companion

import (
	"strings"
	"testing"
	"time"
)

const auftragSektor7 = `{"actions":[{"do":"mission","title":"Sichere Basis erreichen","difficulty":"medium","as":"@basis","time":600,"steps":[{"goto":{"sector":7}}]}]}`

// Nachgestellt aus Dans Runde vom 1.1., 02:01 Uhr.
func TestVersprochenerWegpunktWirdGesetzt(t *testing.T) {
	zusage := `{"actions":[{"do":"call","person":"st217_dock","text":"Gut, dass Sie zugestimmt haben. Ich habe den Wegpunkt für Sie gesetzt. Fliegen Sie los."}]}`
	s, _, _ := spieleMissionen(t, false, []string{missionFehlt, `{"ok":true,"events":[{"message":"117","person":"st217_dock","answer":"Ja, sofort."}]}`}, auftragSektor7, zusage)
	if len(s.akte) != 2 {
		t.Fatalf("%q", s.akte)
	}
	nennt(t, s.akte[0], `"difficulty":"normal"`, `"time":1200`, `"as":"basis"`)
	nennt(t, s.akte[1], `"do":"guide"`, `"sector":7`, `"label":"Sichere Basis erreichen"`)
}

func TestGotoAlsAktionWirdWegweiser(t *testing.T) {
	for _, akt := range []string{
		`{"actions":[{"do":"goto","sector":7}]}`,
		`{"actions":[{"do":"goto","goto":{"sector":7}}]}`,
		`{"actions":[{"do":"goto"}]}`,
		`{"actions":"[{\"do\": \"guide\", \"place\": {\"sector\": 7}, \"label\": \"Caldera Forge\"}"}`,
	} {
		s, _, _ := spieleMissionen(t, false, []string{missionFehlt, `{"ok":true,"events":[{"message":"1","answer":"Ja"}]}`}, auftragSektor7, akt)
		if len(s.akte) != 2 {
			t.Fatalf("%s: %q", akt, s.akte)
		}
		nennt(t, s.akte[1], `"do":"guide"`, `"sector":7`)
	}
}

func TestWegwortNurWennVersprochen(t *testing.T) {
	c := &Controller{}
	c.erz.missionen.ziel = geschichtsziel{titel: "x", orte: []map[string]any{{"station": 5.0}}}
	for text, soll := range map[string]bool{
		"Ich trage dir das Ziel ein.":                        true,
		"Ich trag es dir als Ziel ein.":                      true,
		"Die Koordinaten habe ich dir übertragen.":           true,
		"I have set a waypoint for you.":                     true,
		"Your destination is marked.":                        true,
		"Ich kann keinen Wegpunkt setzen, flieg nach Gefühl": false,
		"Willkommen an der Werft. Was ist dein Ziel?":        false,
		"Der Kurs der Credits fällt.":                        false,
	} {
		neu := c.haelteWegwort([]any{map[string]any{"do": "call", "text": text}})
		if (len(neu) == 2) != soll {
			t.Errorf("%q: %v", text, neu)
		}
	}
	c.erz.missionen.merkeMissionen(strings.Replace(schrittGeschafft, `"step":2`, `"step":1`, 1))
	if c.erz.missionen.ziel.ort() != nil {
		t.Error("erledigter Schritt gilt noch als Ziel")
	}
}

func TestStorytellerSprichtNichtAlsBegleiter(t *testing.T) {
	c := &Controller{}
	c.SetzeKollegen([]string{"Nova", "Storyteller"})
	for akt, soll := range map[string]string{"message": "Nova", "person": "", "mission": ""} {
		if wer := c.spieltBegleiter(map[string]any{"do": akt, "person": "nova"}); !strings.EqualFold(wer, soll) {
			t.Errorf("%s: %q", akt, wer)
		}
	}
	if c.spieltBegleiter(map[string]any{"do": "person", "name": "Nova"}) == "" || c.spieltBegleiter(map[string]any{"do": "call", "person": "st7_dock"}) != "" {
		t.Error("falsche Figur")
	}
}

func TestVersprocheneSchiffe(t *testing.T) {
	ruf := func(text string) any { return map[string]any{"do": "call", "text": text} }
	if !versprichtSchiffe([]any{ruf("Ich schicke Verstärkung - zwei Caldera-Jäger begleiten Sie.")}) || !versprichtSchiffe([]any{ruf("Backup is on its way.")}) {
		t.Error("Versprechen uebersehen")
	}
	if versprichtSchiffe([]any{ruf("Ich schicke Verstärkung."), map[string]any{"do": "spawn"}}) || versprichtSchiffe([]any{ruf("Jäger der Rhakhar greifen an. Ich schicke Ihnen einen Brief.")}) {
		t.Error("falscher Alarm")
	}
}

func TestMissionsdrangInDerPause(t *testing.T) {
	c, jetzt := &Controller{}, time.Now()
	if c.ohneMissionsdrang(missionFehlt, jetzt) != missionFehlt {
		t.Error("ohne Pause bleibt der Text")
	}
	c.erz.missionen.takt.zuletzt = jetzt
	if s := c.ohneMissionsdrang(missionFehlt, jetzt); strings.Contains(s, "give the next now") || !strings.Contains(s, "pause") {
		t.Error(s)
	}
}

func TestHilfeKommtOderWirdNichtVersprochen(t *testing.T) {
	versprechen := `{"actions":[{"do":"call","person":"st7_control","text":"Halten Sie die Stellung. Ich schicke Verstärkung, zwei Caldera-Jäger begleiten Sie. Bleiben Sie wachsam."}]}`
	s, anfragen, _ := spieleMissionen(t, false, []string{missionFehlt, `{"ok":true,"events":[{"message":"1","answer":"Hilfe!"}]}`}, versprechen, versprechen)
	if len(s.akte) != 1 || strings.Contains(s.akte[0], "Verstärkung") {
		t.Fatalf("%q", s.akte)
	}
	nennt(t, s.akte[0], "Halten Sie die Stellung.", "Bleiben Sie wachsam.")
	nennt(t, alleNachrichten(anfragen[1]), "verspricht Schiffe")
	mit := strings.Replace(versprechen, `"actions":[`, `"actions":[{"do":"spawn","faction":"Caldera","class":"Kestrel","count":2,"sector":2},`, 1)
	if s, _, _ = spieleMissionen(t, false, []string{missionFehlt}, mit); len(s.akte) != 1 || !strings.Contains(s.akte[0], "Verstärkung") {
		t.Fatalf("%q", s.akte)
	}
}
