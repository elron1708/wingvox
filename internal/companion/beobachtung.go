package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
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
	reVoll       = regexp.MustCompile(`(?i)^(?:frachtraum voll|cargo (?:hold )?full|hold full)`)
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
	gesagt string // in eigenen Worten, damit ein verschobener Satz nicht neu entsteht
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

var reEskorte = regexp.MustCompile(`(\d+):(\d\d)\s*/\s*(\d+):(\d\d)[^\d]*(?:innerhalb von|within)\s+(\d+)\s*km`)

// eskorteDabei: Das Ziel einer Eskorte fliegt mit. Ein Spieler hielt es darum fuer
// unerreichbar, obwohl er nur in der Naehe bleiben musste.
func (c *Controller) eskorteDabei(schritt string) string {
	m := reEskorte.FindStringSubmatch(schritt)
	if m == nil {
		return ""
	}
	n := make([]int, len(m))
	for i := 1; i < len(m); i++ {
		n[i], _ = strconv.Atoi(m[i])
	}
	rest := (n[3]*60 + n[4] - n[1]*60 - n[2] + 59) / 60
	return " " + c.t("Du musst nicht ankommen, nur höchstens %d km entfernt bleiben, noch etwa %d Minuten.", n[5], max(rest, 1))
}

// titelLang: Auftragsnamen spricht er ganz aus, „zur Strecke br…“ versteht niemand.
const titelLang = 220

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
			if !c.offen.gefahr {
				c.offen = neuigkeit{} // „Hier liegt dein Ziel“ gilt dann nicht mehr
			}
			schritt = reSchrittNr.ReplaceAllString(schritt, "")
			if m[1] != "" {
				if c.crew != nil && c.crew.kurzVorher(crewAngenommen+m[3], neuigkeitGilt, jetzt) {
					text = "" // das hat ihm die Figur gerade selbst erzaehlt
					continue
				}
				text = c.t("Neuer Auftrag: „%s“. Als Nächstes: %s.", KuerzeText(m[3], titelLang), KuerzeText(schritt, titelLang)) + c.eskorteDabei(m[4]) + c.zeitDafuer(ev, m[2], jetzt)
			} else {
				text = c.t("Als Nächstes: %s.", KuerzeText(schritt, titelLang)) + c.eskorteDabei(m[4])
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
				if c.crew != nil {
					if c.crew.kurzVorher(crewFeinde, feindeGesagt, jetzt) {
						continue
					}
					c.crew.merke(crewFeinde, c.cfg.BegleiterName, jetzt)
				}
				return c.t(feindeNah[jetztWert]), true
			}
			if jetztWert == "none" {
				c.feindeWeg.Add(1)
				if c.offen.gefahr {
					c.offen = neuigkeit{}
				}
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
				if textFeld(wo, "sector_name") == jetztWert && textFeld(wo, "name") != "" && textFeld(wo, "name") != jetztWert && neu("ziel"+fmt.Sprint(auftrag["id"])+jetztWert) {
					text = c.t("Hier in %s liegt dein Ziel: %s.", jetztWert, textFeld(wo, "name"))
				}
			}
		}
	}
	return text, false
}

// feindeGesagt: So lange warnt niemand noch einmal vor denselben Feinden.
const feindeGesagt = 45 * time.Second

// zeitNochNeu: Wie lange ein Auftrag noch laeuft, sagt nur einer.
func (c *Controller) zeitNochNeu(auftrag string, jetzt time.Time) bool {
	if c.crew == nil {
		return true
	}
	neu := !c.crew.kurzVorher("zeit"+auftrag, tatsachePause, jetzt)
	if neu {
		c.crew.merke("zeit"+auftrag, c.cfg.BegleiterName, jetzt)
	}
	return neu
}

// zeitDafuer haengt die Frist gleich an den neuen Auftrag. Sonst kam sie
// Sekunden spaeter als eigene Meldung, oft vom anderen Begleiter.
func (c *Controller) zeitDafuer(ev map[string]any, auftrag string, jetzt time.Time) string {
	for _, m := range alsListe(ev["missions"]) {
		a, _ := m.(map[string]any)
		rest, _ := a["seconds_left"].(float64)
		if fmt.Sprint(a["id"]) != auftrag || rest < 120 || rest >= 1800 {
			continue
		}
		c.neuFuerIhn("auftrag"+auftrag, jetzt)
		if c.crew != nil {
			c.crew.merke("zeit"+auftrag, c.cfg.BegleiterName, jetzt)
		}
		return " " + c.t("Du hast dafür %d Minuten.", int(rest/60))
	}
	return ""
}

// nurBedrohung: Die Meldung warnt nur vor bewaffneten Feinden bei den Schiffen.
func nurBedrohung(raw string) bool {
	var doc struct {
		Events []map[string]any `json:"events"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil || len(doc.Events) == 0 {
		return false
	}
	for _, ev := range doc.Events {
		if textFeld(ev, "event") != "threat" {
			return false
		}
	}
	return true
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
			if titel != "" && rest >= 120 && rest < 1800 && neu("auftrag"+fmt.Sprint(auftrag["id"])) && c.zeitNochNeu(fmt.Sprint(auftrag["id"]), jetzt) {
				return c.t("Für „%s“ hast du noch %d Minuten.", titel, int(rest/60))
			}
		}
	}
	for _, s := range schiffe {
		if !c.istEigenes(s) && reVoll.MatchString(textFeld(s, "doing")) && neu("voll"+fmt.Sprint(s["id"])) {
			return c.t("%s ist voll und steht still. Sag einfach „verkaufen“.", s["name"])
		}
	}
	if c.stufe() != redenOft {
		return "" // jede einzelne Fracht will nur hoeren, wer viel Funk eingestellt hat
	}
	for _, s := range schiffe {
		if !c.istEigenes(s) && c.spracheJetzt() == "de" && reArbeitet.MatchString(textFeld(s, "doing")) && neu("tut"+fmt.Sprint(s["id"])) {
			return fmt.Sprintf("%v %s.", s["name"], c.taetigkeit(s))
		}
	}
	return ""
}

// kuemmertSich: Mit BRAIN soll ein Begleiter nach seinen Schiffen sehen, ohne dass
// man ihn bittet. Volle Schiffe verkaufen und arbeiten weiter, Haendler und
// Bergleute ohne Arbeit legen wieder los. Was der Spieler anhielt, bleibt stehen.
func (c *Controller) kuemmertSich(ctx context.Context, tools []mcp.Tool, jetzt time.Time) string {
	if !c.hatBrain || c.nurAufAnfrage {
		return ""
	}
	for _, s := range nachKennung(c.buch.mitKennung()) {
		tut := textFeld(s, "doing")
		voll := reVoll.MatchString(tut)
		frei := reArbeitslos.MatchString(tut) && arbeitAus(textFeld(s, "order")) == "" && !reVerkaufLaeuft.MatchString(textFeld(s, "order"))
		if !voll && !frei {
			delete(c.erwaehnt, "sorge"+fmt.Sprint(s["id"])) // beim naechsten vollen Frachtraum wieder
		}
		if c.istEigenes(s) || s["stopped"] == true || !voll && !frei || c.buch.gewohnteArbeit(s) == "continue" || !c.neuFuerIhn("sorge"+fmt.Sprint(s["id"]), jetzt) {
			continue
		}
		gut, _, ok := c.gibBefehle(ctx, tools, "", anDieArbeit, "", []map[string]any{s})
		if !ok || len(gut) == 0 || voll && !strings.Contains(gut[0], "(") {
			continue // kein Kaeufer: dann sagt er, dass es voll ist
		}
		c.neuFuerIhn("voll"+fmt.Sprint(s["id"]), jetzt)
		c.neuFuerIhn("frei"+fmt.Sprint(s["id"]), jetzt)
		if voll {
			_, was, _ := strings.Cut(gut[0], "(")
			return c.t("%s war voll: %s. Danach geht die Arbeit weiter.", s["name"], strings.TrimSuffix(was, ")"))
		}
		return c.t("%s hatte nichts zu tun und ist wieder an der Arbeit.", gut[0])
	}
	if text := c.pflegtSchiffe(ctx, tools, jetzt); text != "" {
		return text
	}
	return c.pflegtFraktion(ctx, tools, jetzt)
}

var reInPflege = regexp.MustCompile(`(?i)repar|nachlad|munition|rearm|rückzug|zieht sich zurück|retreat`)

// pflegtSchiffe laesst Beschaedigte reparieren und leere Werfer nachladen, solange
// beim Spieler Ruhe ist. Immer nur eines, damit er nicht allein dasteht. Was es
// kosten darf, begrenzt das Spiel mit dem Rahmen, den der Spieler einstellt.
func (c *Controller) pflegtSchiffe(ctx context.Context, tools []mcp.Tool, jetzt time.Time) string {
	if c.buch.spieler == nil || c.buch.feinde > 0 || jetzt.Sub(c.kampf.zuletzt) < kampfPause || !kannDanach(tools) {
		return ""
	}
	schiffe := nachKennung(c.buch.mitKennung())
	for _, s := range schiffe {
		if reInPflege.MatchString(textFeld(s, "order") + " " + textFeld(s, "doing")) {
			return ""
		}
	}
	for _, s := range schiffe {
		id := nummer(s["id"])
		befehl, text := "", ""
		huelle, hatHuelle := s["hull"].(float64)
		raketen, hatWerfer := s["missiles"].(float64)
		switch {
		case hatHuelle && huelle > 0 && huelle < huellePflege:
			befehl, text = "repair", "%s ist beschädigt und fliegt zur Reparatur."
		case hatWerfer && raketen == 0:
			befehl, text = "rearm", "%s hat keine Raketen mehr und fliegt nachladen."
		}
		if befehl == "" || c.istEigenes(s) || s["stopped"] == true || c.rueckkehrer[id] != nil || c.fliegtAuftrag(id) || reImKampf.MatchString(textFeld(s, "order")+" "+textFeld(s, "doing")) || !c.neuFuerIhn("pflege"+befehl+id, jetzt) {
			continue
		}
		vorher := textFeld(s, "order")
		if grund := c.eigenerBefehl(ctx, tools, map[string]any{"order": befehl, "ship": s["id"]}); grund != "" {
			c.protokoll("info", c.t("%v: Nachladen oder Reparieren geht gerade nicht: %s", s["name"], grund))
			continue
		}
		danach := c.alteArbeit(s, vorher)
		danach["after"] = true
		if grund := c.eigenerBefehl(ctx, tools, danach); grund != "" {
			c.protokoll("info", c.t("%v macht danach nicht von selbst weiter: %s", s["name"], grund))
		}
		return c.t(text, s["name"])
	}
	return ""
}

// huellePflege: Unter dieser Huelle geht ein Schiff in die Werft, wenn Ruhe ist.
const huellePflege = 60

// meldeBeobachtung sagt von allein hoechstens eine Tatsache. true heisst: Das
// Ereignis war Alltag und ist damit erledigt. Wie schnell Saetze aufeinander
// folgen duerfen, entscheidet das Spiel: Lehnt es einen ab, wartet er.
func (c *Controller) meldeBeobachtung(ctx context.Context, tools []mcp.Tool, raw string, jetzt time.Time) bool {
	ereignisse, alltag := nurAlltag(raw)
	if !alltag {
		return false
	}
	if _, da := FindeTool(tools, "say"); !da || c.nurAufAnfrage {
		return true
	}
	for _, ev := range ereignisse {
		if text, gefahr := c.aenderung(ev, func(s string) bool { return c.neuFuerIhn(s, jetzt) }, jetzt); c.erzaehlIchs(text, jetzt) && text != "" {
			c.offen = neuigkeit{text: text, gefahr: gefahr, seit: jetzt}
		}
	}
	if text := c.kuemmertSich(ctx, tools, jetzt); text != "" {
		c.offen = neuigkeit{text: text, seit: jetzt}
	}
	if c.offen.text == "" || jetzt.Sub(c.offen.seit) > neuigkeitGilt {
		c.offen = neuigkeit{text: c.beobachtung(ereignisse, jetzt), seit: jetzt}
		if !c.erzaehlIchs(c.offen.text, jetzt) {
			c.offen.text = ""
		}
	}
	n := c.offen
	if n.text == "" {
		if c.stufe() == redenOft && !kiIstLangsam(jetzt) {
			c.bemerkung(ctx, tools, ereignisse)
		}
		return true
	}
	c.spielFehler = ""
	if n.gefahr {
		c.melde(ctx, tools, n.text)
	} else {
		if n.gesagt == "" {
			n.gesagt = c.eigeneWorte(ctx, n.text)
			c.offen.gesagt = n.gesagt
		}
		c.sprich(ctx, tools, n.gesagt)
	}
	if c.spielFehler == "" {
		c.offen = neuigkeit{}
	}
	return true
}

// bemerkungsArten stehen so in der Anleitung des Spiels fuer einen
// gespraechigen Begleiter. Ein kleines Modell braucht davon genau eine.
var bemerkungsArten = []string{
	"Mach dazu in deiner Art eine kurze Bemerkung.",
	"Frag ihn etwas, das dazu passt.",
	"Sag ihm in deiner Art, was du davon hältst.",
}

// bemerkung fuellt eine ruhige Minute. Das Spiel bittet darum, wenn der Spieler
// „Oft“ eingestellt hat. Worueber gesprochen wird, stammt immer aus dem Spiel.
func (c *Controller) bemerkung(ctx context.Context, tools []mcp.Tool, ereignisse []map[string]any) {
	for _, ev := range ereignisse {
		if textFeld(ev, "event") != "situation" {
			continue
		}
		themen := c.gespraechsstoff(ev)
		if len(themen) == 0 {
			return
		}
		thema := themen[c.plausch%len(themen)]
		art := bemerkungsArten[c.plausch%len(bemerkungsArten)]
		c.plausch++
		auftrag := thema + "\n" + c.t("Das weiß er schon, sag es ihm nicht noch einmal. Es ist gerade ruhig, und du willst ihm Gesellschaft leisten.") + " " + c.t(art) + " " + c.t("Ein kurzer Satz. Behaupte nichts, was hier nicht steht: keine neuen Orte, Aufträge, Schiffe oder Gefahren.")
		spruch, grund := c.sprichWorte(ctx, c.rollenAnweisung(), auftrag, thema, nil)
		if grund == "" {
			c.sprich(ctx, tools, spruch)
		}
		return
	}
}

// gespraechsstoff: Was gerade wirklich so ist, je Zeile ein Thema.
func (c *Controller) gespraechsstoff(ev map[string]any) (themen []string) {
	spieler, _ := ev["player"].(map[string]any)
	if ort := textFeld(spieler, "sector_name"); ort != "" {
		if station := textFeld(spieler, "docked_at_name"); station != "" {
			themen = append(themen, c.t("Der Spieler liegt mit seinem Schiff an der Station %s.", station))
		} else if spieler["docked_at"] == nil {
			themen = append(themen, c.t("Der Spieler fliegt gerade durch den Sektor %s.", ort))
		}
	}
	for _, m := range alsListe(ev["missions"]) {
		if a, ok := m.(map[string]any); ok && textFeld(a, "title") != "" {
			themen = append(themen, c.t("Der Spieler hat gerade diesen Auftrag: „%s“.", textFeld(a, "title")))
		}
	}
	for _, s := range nachKennung(c.buch.mitKennung()) {
		if !c.istEigenes(s) && textFeld(s, "doing") != "" {
			themen = append(themen, fmt.Sprintf("%v %s.", s["name"], c.taetigkeit(s)))
		}
	}
	return themen
}
