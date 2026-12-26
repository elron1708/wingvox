package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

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

// nurMitgehoert: Nachrichten, die Spieler und Begleiter gerade gemeinsam gehoert haben.
func nurMitgehoert(raw string) bool {
	var doc struct {
		Events []map[string]any `json:"events"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil || len(doc.Events) == 0 {
		return false
	}
	for _, ev := range doc.Events {
		if textFeld(ev, "event") != "heard_together" {
			return false
		}
	}
	return true
}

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

// neuigkeit ist eine Tatsache, die der Spieler von allein hoeren soll.
type neuigkeit struct {
	text   string
	gefahr bool
	seit   time.Time
}

// neuigkeitGilt: So lange darf eine Neuigkeit auf eine Sprechpause warten.
const neuigkeitGilt = 2 * time.Minute

var (
	reWarVorher   = regexp.MustCompile(`^(.+?): (.+?) \(was: (.+)\)$`)
	reNeuerStand  = regexp.MustCompile(`^(new - )?mission (\S+) \((.+)\): (.+)$`)
	reSchrittRest = regexp.MustCompile(` - flown by .*$| [–·] .*$|\s*\([^)]*\)|:? \d+:\d+ / \d+:\d+`)
	reNochKeins   = regexp.MustCompile(`^0/(\d+) `)
	reSchrittZahl = regexp.MustCompile(`\d+`)
)

// schrittText laesst vom Auftragsschritt weg, was niemand vorliest: Uhren,
// Klammern und den Stand im Frachtraum.
func schrittText(s string) string {
	s = reSchrittRest.ReplaceAllString(strings.Join(strings.Fields(s), " "), "")
	return strings.Trim(reNochKeins.ReplaceAllString(s, "$1 "), " .")
}

var feindeNah = map[string]string{
	"one":          "Achtung, ein feindliches Schiff ist in deiner Nähe.",
	"two or three": "Achtung, zwei oder drei feindliche Schiffe sind in deiner Nähe.",
	"four or more": "Achtung, mindestens vier feindliche Schiffe sind in deiner Nähe.",
}

var huelleSchlecht = map[string]string{
	"damaged":       "Deine Hülle hat etwas abbekommen, sie steht bei %v Prozent.",
	"badly damaged": "Deine Hülle ist schwer beschädigt, nur noch %v Prozent.",
	"nearly lost":   "Deine Hülle ist fast hin, nur noch %v Prozent!",
}

// aenderung macht aus dem, was das Spiel als „changed“ meldet, einen Satz.
// Leer heisst: Das sieht der Spieler selbst oder er hat es schon gehoert.
func (c *Controller) aenderung(ev map[string]any, neu func(string) bool, jetzt time.Time) (text string, gefahr bool) {
	spieler, _ := ev["player"].(map[string]any)
	imKampf := jetzt.Sub(c.kampf.zuletzt) < kampfPause // dort warnt schon beschuss.go
	for _, z := range alsListe(ev["changed"]) {
		zeile := fmt.Sprint(z)
		if m := reNeuerStand.FindStringSubmatch(zeile); m != nil {
			schritt := schrittText(m[4])
			if schritt == "" || !neu("schritt"+m[2]+reSchrittZahl.ReplaceAllString(schritt, "")) {
				continue // nur die Entfernung oder der Zaehler hat sich geaendert
			}
			if m[1] != "" {
				text = c.t("Neuer Auftrag: „%s“. Als Nächstes: %s.", KuerzeText(m[3], 80), KuerzeText(schritt, 110))
			} else {
				text = c.t("Nächster Schritt für „%s“: %s.", KuerzeText(m[3], 80), KuerzeText(schritt, 110))
			}
			continue
		}
		m := reWarVorher.FindStringSubmatch(zeile)
		if m == nil {
			continue
		}
		was, jetztWert, vorher := m[1], m[2], m[3]
		switch {
		case strings.HasPrefix(was, "hostile ships near"):
			if vorher == "none" && feindeNah[jetztWert] != "" && !imKampf {
				return c.t(feindeNah[jetztWert]), true
			}
			if jetztWert == "none" {
				text = c.t("Die Luft ist rein, keine Feinde mehr in deiner Nähe.")
			}
		case was == "the player's hull is":
			if satz := huelleSchlecht[jetztWert]; satz != "" && vorher != "nearly lost" && !imKampf && spieler["hull"] != nil {
				return c.t(satz, spieler["hull"]), true
			}
		case strings.HasPrefix(was, "containers floating"):
			if vorher == "none" && neu("container") {
				text = c.t("In deiner Nähe treibt herrenlose Fracht.")
			}
		case was == "the player is in":
			for _, a := range alsListe(ev["missions"]) {
				auftrag, _ := a.(map[string]any)
				wo, _ := auftrag["where"].(map[string]any)
				if textFeld(wo, "sector_name") == jetztWert && textFeld(wo, "name") != "" && neu("ziel"+fmt.Sprint(auftrag["id"])+jetztWert) {
					text = c.t("Hier in %s liegt dein Ziel für „%s“: %s.", jetztWert, KuerzeText(textFeld(auftrag, "title"), 80), textFeld(wo, "name"))
				}
			}
		}
	}
	return text, false
}

// neuFuerIhn merkt sich, was er gehoert hat, und laesst es erst nach einer Weile wieder zu.
func (c *Controller) neuFuerIhn(schluessel string, jetzt time.Time) bool {
	if alt, da := c.erwaehnt[schluessel]; da && jetzt.Sub(alt) < tatsachePause {
		return false
	}
	if c.erwaehnt == nil {
		c.erwaehnt = map[string]time.Time{}
	}
	c.erwaehnt[schluessel] = jetzt
	return true
}

// beobachtung sucht eine Tatsache, die der Spieler noch nicht gehoert hat.
func (c *Controller) beobachtung(ereignisse []map[string]any, jetzt time.Time) string {
	neu := func(schluessel string) bool { return c.neuFuerIhn(schluessel, jetzt) }
	schiffe := nachKennung(c.buch.mitKennung())
	for _, s := range schiffe {
		if !c.istEigenes(s) && reArbeitslos.MatchString(textFeld(s, "doing")) && arbeitAus(textFeld(s, "order")) == "" && neu("frei"+fmt.Sprint(s["id"])) {
			return c.t("%s hat gerade nichts zu tun. Sag einfach „an die Arbeit“.", s["name"])
		}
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
		if !c.istEigenes(s) && c.spracheJetzt() == "de" && reArbeitet.MatchString(textFeld(s, "doing")) && neu("tut"+fmt.Sprint(s["id"])) {
			return fmt.Sprintf("%v %s.", s["name"], c.taetigkeit(s))
		}
	}
	return ""
}

// alltagsPause: Bei „Ab und zu“ duerfen Minuten ohne ein Wort vergehen, aber
// ganz verstummen darf der Begleiter nicht.
func (c *Controller) alltagsPause() time.Duration {
	if c.stufe() == redenOft {
		return 45 * time.Second
	}
	return 3 * time.Minute
}

// meldeBeobachtung sagt von allein hoechstens eine Tatsache. true heisst: Das
// Ereignis war Alltag und ist damit erledigt.
func (c *Controller) meldeBeobachtung(ctx context.Context, tools []mcp.Tool, raw string, jetzt time.Time) bool {
	ereignisse, alltag := nurAlltag(raw)
	if !alltag {
		return false
	}
	if _, da := FindeTool(tools, "say"); !da || c.nurAufAnfrage {
		return true
	}
	for _, ev := range ereignisse {
		if text, gefahr := c.aenderung(ev, func(s string) bool { return c.neuFuerIhn(s, jetzt) }, jetzt); text != "" {
			c.offen = neuigkeit{text, gefahr, jetzt}
		}
	}
	still := jetzt.Sub(c.letztesSayZeit)
	if n := c.offen; n.text != "" {
		klasse := klasseWichtig
		if n.gefahr {
			klasse = klasseGefahr
		}
		if jetzt.Sub(n.seit) > neuigkeitGilt {
			c.offen = neuigkeit{}
		} else if still >= sprechPause(c.stufe(), klasse) {
			c.offen = neuigkeit{}
			if n.gefahr {
				c.melde(ctx, tools, n.text)
			} else {
				c.sprich(ctx, tools, n.text)
			}
			return true
		}
	}
	if still >= c.alltagsPause() {
		if text := c.beobachtung(ereignisse, jetzt); text != "" {
			c.sprich(ctx, tools, text)
		}
	}
	return true
}
