package companion

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Ein Zuschauer schrieb: Wer die Figuren anspricht und um etwas bittet, erlebt mehr.
// Die Pause zwischen zwei Auftraegen gilt nur fuer ungefragte. Redet der Spieler
// selbst mit einer Figur und will etwas von ihr, darf sie sofort handeln. Das Ja
// zum Auftrag braucht es trotzdem, siehe angebot.go.

var (
	reArbeitsbitte = regexp.MustCompile(`(?i)auftr[aä]g|arbeit|mission|\bjobs?\b|\b(?:work|contract|task|gig)s?\b|(?:etwas|was|anything|something)\b.{0,30}(?:\btun\b|zu erledigen|\bto do\b)|(?:kann|können|soll|darf|can|could|shall)\b.{0,25}\b(?:helfen|help|tun|do)\b`)
	reWunschNein   = regexp.MustCompile(`(?i)^\s*(?:nein|nö|nicht|no|nope)\b|\b(?:keine?n?|kein interesse|nicht|no|not|don't|sp[aä]ter|later)\b.{0,25}(?:zeit|lust|interesse|auftr[aä]g|arbeit|mission|jobs?|work|time|now|jetzt)|in time`)
)

// willArbeit: Der Spieler bittet eine Figur um etwas zu tun.
func willArbeit(ev map[string]any) bool {
	switch textFeld(ev, "event") {
	case "answered", "hailed", "player_wrote", "asked", "spoken_to":
	default:
		return false
	}
	worte := spielerWorte(ev)
	return reArbeitsbitte.MatchString(worte) && !reWunschNein.MatchString(worte)
}

// merkeWunsch hebt die Pause auf, wenn der Spieler selbst nach Arbeit fragt.
func (c *Controller) merkeWunsch(raw string) {
	var doc map[string]any
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return
	}
	b := &c.erz.missionen
	for _, el := range alsListe(doc["events"]) {
		ev, _ := el.(map[string]any)
		if ev == nil || !willArbeit(ev) || len(b.takt.offen) > 0 || b.angebot != nil {
			continue
		}
		b.takt.zuletzt = b.takt.zuletzt.Add(-missionsPause)
		b.nachtrag = strings.TrimSpace(b.nachtrag + " " + c.t("Der Spieler bittet selbst um etwas zu tun. Gib ihm jetzt mit mission einen Auftrag dieser Figur, die Pause gilt dafür nicht."))
	}
}
