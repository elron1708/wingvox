package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"galaxyspar/internal/mcp"
)

// Bittet man ein kleines Modell um „irgendeinen Gedanken“, erfindet es Unsinn.
// Von allein meldet sich ein lokaler Begleiter deshalb nur mit Tatsachen.

const tatsachePause = 15 * time.Minute // so lange wird dieselbe Sache nicht wiederholt

var (
	reAlltag     = regexp.MustCompile(`^(?:situation|sector|docked|undocked|sector_entered|idle)$`)
	reArbeitet   = regexp.MustCompile(`^(?:Bringt|Holt|Verkauft|Kauft|Baut|Liefert|Sammelt|Repariert) `)
	reArbeitslos = regexp.MustCompile(`(?i)^(?:sucht arbeit|wartet|keine befehle|looking for work|idle|no orders)`)
)

// nurAlltag: Es ist nichts geschehen, worueber man nachdenken muesste.
func nurAlltag(raw string) (ereignisse []map[string]any, ok bool) {
	var doc struct {
		Events []map[string]any `json:"events"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil || len(doc.Events) == 0 {
		return nil, false
	}
	for _, ev := range doc.Events {
		if !reAlltag.MatchString(textFeld(ev, "event")) {
			return nil, false
		}
	}
	return doc.Events, true
}

// beobachtung sucht eine Tatsache, die der Spieler noch nicht gehoert hat.
func (c *Controller) beobachtung(ereignisse []map[string]any, jetzt time.Time) string {
	neu := func(schluessel string) bool {
		if alt, da := c.erwaehnt[schluessel]; da && jetzt.Sub(alt) < tatsachePause {
			return false
		}
		if c.erwaehnt == nil {
			c.erwaehnt = map[string]time.Time{}
		}
		c.erwaehnt[schluessel] = jetzt
		return true
	}
	schiffe := nachKennung(c.buch.mitKennung())
	for _, s := range schiffe {
		if fmt.Sprint(s["id"]) != fmt.Sprint(c.buch.spieler["id"]) && reArbeitslos.MatchString(textFeld(s, "doing")) && arbeitAus(textFeld(s, "order")) == "" && neu("frei"+fmt.Sprint(s["id"])) {
			return c.t("%s hat gerade nichts zu tun. Sag einfach „an die Arbeit“.", s["name"])
		}
	}
	if !c.spielerWill {
		return ""
	}
	for _, ev := range ereignisse {
		for _, m := range alsListe(ev["missions"]) {
			auftrag, _ := m.(map[string]any)
			rest, _ := auftrag["seconds_left"].(float64)
			titel := textFeld(auftrag, "title")
			if titel != "" && rest >= 120 && rest < 1800 && neu("auftrag"+fmt.Sprint(auftrag["id"])) {
				return c.t("Für „%s“ hast du noch %d Minuten.", titel, int(rest/60))
			}
		}
	}
	for _, s := range schiffe {
		tut := textFeld(s, "doing")
		if c.spracheJetzt() == "de" && reArbeitet.MatchString(tut) && neu("tut"+fmt.Sprint(s["id"])) {
			r, n := utf8.DecodeRuneInString(tut)
			return fmt.Sprintf("%v: %s%s.", s["name"], string(unicode.ToUpper(r)), strings.TrimSuffix(tut[n:], "."))
		}
	}
	return ""
}

func (c *Controller) meldeBeobachtung(ctx context.Context, tools []mcp.Tool, raw string, jetzt time.Time) bool {
	ereignisse, alltag := nurAlltag(raw)
	if !alltag {
		return false
	}
	if _, da := FindeTool(tools, "say"); !da || c.nurAufAnfrage || !c.letztesSayZeit.IsZero() && jetzt.Sub(c.letztesSayZeit) < sprechPause(c.stufe(), c.klasse) {
		return true
	}
	if text := c.beobachtung(ereignisse, jetzt); text != "" {
		c.sprich(ctx, tools, text)
	}
	return true
}
