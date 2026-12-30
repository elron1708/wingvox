package companion

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// Der Erzaehler mit einem kleinen lokalen Modell. Eine eigene Handlung erfindet er
// nicht: Das Spiel ueberlaesst sie der KI, und ein kleines Modell schrieb nur
// Unsinn (gemessen am 28.12.2026). Darum laeuft er neben einer lokalen Crew ueber
// einen Dienst im Internet (fuerErzaehler in web_daten.go). Hier landet er nur, wenn bei
// einer Cloud-Crew die lokale KI einspringt.

// merkeVergabe: Wer dem Spieler einen Auftrag gegeben hat, weiss das auch.
func (c *Controller) merkeVergabe(ereignisse []map[string]any) {
	for _, ev := range ereignisse {
		typ, titel := textFeld(ev, "event"), textFeld(ev, "title")
		for _, f := range c.erz.figuren {
			if f.vergibt != "" && f.vergibt == titel && (typ == "mission_completed" || typ == "mission_failed") {
				f.vergibt = ""
			}
		}
		if f := c.sprecher(ev); f != nil && typ == "mission_accepted" {
			f.vergibt = titel
		}
	}
}

// ---------- Auftraege, die ein Schiff anbietet ----------

// angebot: „Mit Aurora nach X fliegen, for 15000 credits: they tell …“
type angebot struct {
	schiff  any
	text    string
	lohn    string
	nennen  bool // jetzt gehoeren Ziel und Lohn in den Funkspruch
	genannt bool
}

var (
	reAuftragsangebot = regexp.MustCompile(`^(.+?)(?:, for ([\d.,]+) credits)?(?:: they tell.*)?$`)
	reAuftragJa       = regexp.MustCompile(`(?i)\b(?:ja|jo|jep|klar|okay|ok|gern\w*|gerne|abgemacht|einverstanden|geht klar|mach\w* ich|ich mach\w*|übernehm\w*|nehm\w* (?:ich|den|ihn|an)|bin dabei|deal|yes|yeah|sure|i'?ll (?:do|take)|agreed|accept)\b`)
	reNachAuftrag     = regexp.MustCompile(`(?i)auftrag|job|worum|wohin|\bziel|lohn|zahl|bekomm|credits|mission|where|what|pay`)
	reDoppeltNein     = regexp.MustCompile(`(?i)\bkein(?:e)? (?:problem|thema|frage)\b|\bwarum nicht\b|\bnichts dagegen\b|\bno problem\b|\bwhy not\b`)
	reAuftragNein     = regexp.MustCompile(`(?i)\b(?:nein|nee|nicht|kein\w*|später|no|not|don'?t|later|never)\b`)
)

func (c *Controller) merkeAngebot(ev map[string]any, f *figur) {
	m := reAuftragsangebot.FindStringSubmatch(textFeld(ev, "offers_a_job"))
	if m == nil || f == nil {
		return
	}
	if f.angebot != nil && f.angebot.schiff == ev["ship"] {
		return
	}
	text := m[1]
	if m[2] != "" {
		text += c.t(", Lohn %s Credits", m[2])
	}
	f.angebot = &angebot{schiff: ev["ship"], text: text, lohn: m[2]}
}

// angebotsPlan sagt, wie die Figur ueber ihren Auftrag spricht, und nimmt ihn
// fuer den Spieler an, sobald er zusagt.
func (c *Controller) angebotsPlan(ctx context.Context, tools []mcp.Tool, ev map[string]any, f *figur, worte string) string {
	a, name := f.angebot, c.erz.nameDesSpielers()
	if a == nil {
		return ""
	}
	klar := reDoppeltNein.ReplaceAllString(worte, " ja ") // „kein Problem“ ist eine Zusage
	if textFeld(ev, "event") == "answered" && (!istFrage(worte) || klar != worte) {
		switch {
		case reAuftragNein.MatchString(klar):
			f.angebot = nil
			return c.t("%s lehnt ihren Auftrag ab. Sie nimmt es in ihrer Art hin.", name)
		case reAuftragJa.MatchString(klar):
			if c.handle(ctx, tools, map[string]any{"do": "take_job", "ship": a.schiff}) {
				f.angebot = nil
				return c.t("%s hat ihren Auftrag angenommen: „%s“. Sie bestätigt das und freut sich.", name, a.text)
			}
			return c.t("Sie sagt, dass es mit dem Auftrag gerade nicht klappt.")
		}
	}
	a.nennen = !a.genannt || reNachAuftrag.MatchString(worte)
	return c.t("Sie sucht jemanden für ihren Auftrag und bietet ihn %s an: „%s“. Sie nennt Ziel und Lohn und fragt, ob %s ihn übernimmt. Noch hat niemand zugesagt.", name, a.text, name)
}

// reAuftragsfrage: „Welchen Auftrag hast du für mich?“, „Hast du mich um Begleitschutz gebeten?“
var reAuftragsfrage = regexp.MustCompile(`(?i)\bauftr[aä]g|\bjobs?\b|\bmission|begleitschutz|eskort|\bescort|(?:hast|habt|gibt es|gibt's) (?:du |ihr )?(?:\S+ )?(?:arbeit|was zu tun|etwas zu tun)|any work`)

// auftragsAuskunft: Ohne diese Tatsache redete eine Figur um den heissen Brei
// herum, statt zu sagen, dass sie gar keinen Auftrag hat.
func (c *Controller) auftragsAuskunft(f *figur, worte string) string {
	if !reAuftragsfrage.MatchString(worte) {
		return ""
	}
	name := c.erz.nameDesSpielers()
	if f.vergibt != "" {
		return c.t("Sie bestätigt, dass %s für sie gerade den Auftrag „%s“ erledigt.", name, f.vergibt)
	}
	return c.t("Sie hat %s keinen Auftrag gegeben und hat auch keinen zu vergeben. Das sagt sie klar und verweist auf die Missionsbretter an den Außenposten.", name)
}

// mitAngebot: Vergisst das Modell, worum es geht, sagt Wingvox es an seiner Stelle.
func (c *Controller) mitAngebot(f *figur, text string) (spruch string, fest bool) {
	a := f.angebot
	if a == nil || !a.nennen {
		return text, false
	}
	nochmal := a.genannt
	a.nennen, a.genannt = false, true
	if a.lohn != "" && strings.Contains(nurZiffern(text), nurZiffern(a.lohn)) {
		return text, false
	}
	if nochmal {
		return c.t("Es geht um das hier: %s. Machst du das für mich?", a.text), true
	}
	return c.t("%s, ich hätte einen Auftrag für dich: %s. Übernimmst du ihn?", c.erz.nameDesSpielers(), a.text), true
}

func nurZiffern(s string) string {
	return strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}
		return r
	}, s)
}

// handle schickt eine Aktion ans Spiel. true heisst: angenommen.
func (c *Controller) handle(ctx context.Context, tools []mcp.Tool, aktion map[string]any) bool {
	b, err := json.Marshal(map[string]any{"actions": []any{aktion}})
	if err != nil {
		return false
	}
	c.erz.abgelehnt = true // merkeSzene liest die Antwort des Spiels
	c.fuehreToolAus(ctx, provider.ToolCall{ID: "auto-act", Name: "act", Arguments: string(b)}, tools, nil)
	return !c.erz.abgelehnt
}
