package companion

import (
	"regexp"
	"strings"
	"time"
)

// Der Hafenmeister schrieb dem Spieler dreimal in 45 Sekunden fast dasselbe. Eine
// ungefragte Nachricht geht darum erst wieder hinaus, wenn der Spieler geantwortet
// hat, etwas geschehen ist oder etwas Zeit vergangen ist. Anrufe begrenzt das Spiel
// selbst.

const briefPause = 3 * time.Minute

var (
	reFunkfloskel = regexp.MustCompile(`(?i)[\s,.–-]*(?:über und (?:out|aus|ende)|over and out)[.!]?\s*$`)
	reAnlass      = regexp.MustCompile(`^(?:mission_(?:accepted|step|completed|failed|over)|attacked|ship_destroyed|ship_lost|player_under_fire|hailed|player_wrote|asked|spoken_to|which_answer)$`)
)

func (b *missionsbuch) merkeAnlass(ev map[string]any) {
	typ := textFeld(ev, "event")
	if reAnlass.MatchString(typ) || typ == "answered" && !strings.Contains(textFeld(ev, "answer"), "in time") {
		b.anlass = true
	}
}

// richteBrief: Steht unter „from“ der Schluessel einer Figur, sah der Spieler
// „st211_control“ statt ihres Namens.
func (c *Controller) richteBrief(a map[string]any) {
	if von := textFeld(a, "from"); von != "" && textFeld(a, "person") == "" {
		if f := c.erz.findeFigur(von); f != nil && strings.EqualFold(f.schluessel, strings.TrimPrefix(von, "@")) {
			a["person"] = f.schluessel
		} else if reStationsamt.MatchString(von) {
			a["person"] = von
		}
		if a["person"] != nil {
			delete(a, "from")
		}
	}
	alt := textFeld(a, "text")
	if ort := reFunkfloskel.FindStringIndex(alt); ort != nil && ort[0] > 0 {
		satzende := "."
		if rest := strings.TrimSpace(alt[ort[0]:]); rest == "" {
			satzende = ""
		}
		if vorn := alt[:ort[0]]; strings.HasSuffix(vorn, "?") || strings.HasSuffix(vorn, "!") {
			satzende = ""
		}
		a["text"] = alt[:ort[0]] + satzende
	}
}

func (b *missionsbuch) briefErlaubt(a map[string]any, jetzt time.Time) bool {
	if strings.ToLower(textFeld(a, "do")) != "message" {
		return true
	}
	if !b.brief.IsZero() && jetzt.Sub(b.brief) < briefPause && !b.anlass {
		return false
	}
	b.brief, b.anlass = jetzt, false
	return true
}
