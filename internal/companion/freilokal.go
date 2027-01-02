package companion

import (
	"context"
	"encoding/json"
	"strings"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// funkeText spricht, was eine frei spielende lokale KI nur aufgeschrieben hat:
// Sie handelt richtig, vergisst aber oft das Werkzeug say. Der Satz zum
// gelungenen Befehl geht vor, danach folgt meist nur noch ein Selbstgespraech.
// Ungefragt spricht sie so nur, wenn sie auch etwas befohlen hat.
func (c *Controller) funkeText(ctx context.Context, zumBefehl, text string, tools []mcp.Tool, bild **provider.Message) bool {
	if c.nurAufAnfrage || zumBefehl == "" && !c.aktuelleAnfrageChat {
		return false
	}
	if zumBefehl != "" {
		text = zumBefehl
	}
	text = strings.TrimSpace(text)
	if text == "" || strings.HasPrefix(text, "{") || istStillWort(text) {
		return false
	}
	if _, ok := FindeTool(tools, "say"); !ok {
		return false
	}
	arg, _ := json.Marshal(map[string]string{"text": ganzeSaetze(text, 600)})
	_ = c.fuehreToolAus(ctx, provider.ToolCall{ID: "auto-say", Name: "say", Arguments: string(arg)}, tools, bild)
	return true
}

// freieAnweisung sind die Regeln von Wingvox, wenn das Modell alles ungekuerzt bekommt.
func (c *Controller) freieAnweisung(istStory bool) string {
	text := volleRegeln(c.spracheJetzt(), istStory)
	if c.cfg.LokalFrei && !istStory {
		text += freieRegeln(c.spracheJetzt())
	}
	return text
}

// spielBriefing ist, was das Spiel und der Spieler dazu vorgeben.
func (c *Controller) spielBriefing() (text string) {
	if strings.TrimSpace(c.takePilotInfo) != "" {
		text = "\n\nSpiel-Briefing (aus take_pilot – Charakter, BRAIN & Regeln):\n" + c.takePilotInfo
	}
	if c.rollenNachtrag != "" {
		text += "\n\nNeue Vorgaben des Spielers (gelten vor dem Briefing):\n" + c.rollenNachtrag
	}
	return text
}

// angriffNurGefragt haelt Angriffe nach einer Frage einmal zurueck. Auf „meinst du, wir
// packen den?“ griff Qwen4 in fuenf von fuenf Laeufen an, trotz der Regel dagegen.
// Ob die Frage ein Befehl war, entscheidet danach das Modell selbst.
func (c *Controller) angriffNurGefragt(tc provider.ToolCall, zurueckgehalten, runde int) bool {
	if !c.cfg.LokalFrei || !strings.EqualFold(strings.TrimSpace(tc.Name), "order") || zurueckgehalten >= 0 && zurueckgehalten != runde {
		return false
	}
	befehl := strings.ToLower(textFeld(argumentAlsMap(tc.Arguments), "order"))
	return c.aktuelleAnfrageChat && strings.HasPrefix(befehl, "attack") && strings.ContainsAny(c.frage, "?？؟")
}

// freieRegeln ergaenzt die Anleitung des Spiels um das, was eine frei spielende
// lokale KI im Gegensatz zu den grossen Diensten nicht von selbst beachtet.
func freieRegeln(sprache string) string {
	if sprache == "en" {
		return "- Give orders and your line to the player together in one answer: call order and say side by side, not one after the other.\n" +
			"- If you have to look something up for the player first, say in the same answer in a few words that you are checking, and give the real answer with say as soon as you have it.\n" +
			"- Asking for your opinion is not an order: answer with your judgement and leave the ships as they are. Give a fight order only when the player wants the fight or somebody is under attack.\n" +
			"- Say about prices, buyers and ships only what a tool showed you.\n"
	}
	return "- Gib Befehle und deinen Satz an den Spieler in einer Antwort: Ruf order und say nebeneinander auf, nicht nacheinander.\n" +
		"- Musst du für den Spieler erst etwas nachschlagen, sag in derselben Antwort mit wenigen Worten, dass du nachsiehst, und gib die richtige Antwort mit say, sobald du sie hast.\n" +
		"- Fragt der Spieler nach deiner Meinung, ist das kein Befehl: Sag deine Einschätzung und lass die Schiffe, wie sie sind. Einen Angriff befiehlst du erst, wenn er ihn will oder jemand angegriffen wird.\n" +
		"- Über Preise, Abnehmer und Schiffe sagst du nur, was dir ein Werkzeug gezeigt hat.\n"
}

const (
	sucheHinweisAb = 3 // so viele leere Suchen am Stueck, dann der Hinweis
	sucheSchlussAb = 6 // und dann ist Schluss
)

// leereSuche erkennt eine Suche im Handbuch, die nichts gefunden hat.
func leereSuche(werkzeug, ergebnis string) bool {
	if !strings.EqualFold(strings.TrimSpace(werkzeug), "handbook") {
		return false
	}
	var a struct {
		Pages *[]any `json:"pages"`
	}
	return json.Unmarshal([]byte(ergebnis), &a) == nil && a.Pages != nil && len(*a.Pages) == 0
}

// freiFertig: Eine frei spielende lokale KI hat geantwortet und nichts mehr
// offen. Ohne diese Pruefung wuerde sie noch einmal gefragt, nur um zu warten,
// und das kostet etwa ein Viertel der Rechenzeit.
func (c *Controller) freiFertig(gesagt string) bool {
	if !c.aktuelleAnfrageChat || gesagt == "" {
		return false
	}
	if c.gehandelt {
		return len(c.offeneSchiffe()) == 0
	}
	// Ein Auftrag oder eine Zusage ohne Befehl: Die Tat kann noch kommen.
	return !reZusage.MatchString(gesagt) && (istFrage(c.frage) && !c.istBitte() || !reBefehlswort.MatchString(c.frage))
}
