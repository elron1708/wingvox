package companion

import (
	"strings"
	"testing"

	"galaxyspar/internal/provider"
)

// Dans Runde: Gideon hatte einen Auftrag und verriet nicht, welchen.
func TestFigurNenntIhrenAuftrag(t *testing.T) {
	wer := `"who":{"person":"gideon","name":"Gideon N. Kepler","nature":"Calm."}`
	hallo := `{"events":[{"event":"hailed","ship":3744,"they_say":"hi","offers_a_job":"Mit Aurora nach Tyialan Fields fliegen (Sprünge: 3), for 15000 credits: they tell the player of it in their own way; take_job when the player agrees",` + wer + `}]}`
	sagt := func(s string) string {
		return `{"events":[{"event":"answered","they_were_asked":"Fliegst du mit?","answer":"` + s + `",` + wer + `}]}`
	}
	for satz, soll := range map[string]string{"Ja, mach ich.": `"do":"take_job"`, "Klar, warum nicht?": `"do":"take_job"`, "Ja was muss ich erledigen? Was muss ich für den Auftrag tun?": "",
		"Warum steht an deinem Schiff Auftrag C?": "", "Welcher Auftrag ist das denn?": "", "Nein, keine Zeit.": ""} {
		m := &drehbuchModell{antworten: []*provider.Response{{Text: `{"rede":"Hallo Alex."}`}, {Text: `{"rede":"Machst du das, Alex?"}`}}}
		alles := strings.Join(erzaehle(t, m, gut, hallo, sagt(satz)), "\n")
		if (soll != "") != strings.Contains(alles, `"do":"take_job"`) || soll != "" && !strings.Contains(alles, `"ship":3744`) {
			t.Errorf("%s: %s", satz, alles)
		}
		var texte []string
		for _, a := range m.anfragen {
			for _, n := range a.Messages {
				texte = append(texte, n.Content)
			}
		}
		if soll == "" && !strings.Contains(satz, "Nein") {
			nennt(t, alles, "Tyialan Fields", "15000 Credits") // auch wenn das Modell es vergisst
		}
		nennt(t, strings.Join(texte, "\n"), "Tyialan Fields", "15000 Credits")
	}
}

// Schiffe ohne Auftrag sagen das klar, statt darum herumzureden.
func TestFigurOhneAuftragSagtDas(t *testing.T) {
	m := &drehbuchModell{}
	erzaehle(t, m, gut, `{"events":[{"event":"hailed","ship":2927,"they_say":"Hast du mir den Auftrag gestellt, dich zu begleiten?","who":{"person":"bence","name":"Bence C. Mbeki","nature":"Proud."}}]}`)
	nennt(t, m.anfragen[0].Messages[0].Content, "keinen Auftrag gegeben", "Missionsbretter")
}
