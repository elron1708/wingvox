package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"galaxyspar/internal/mcp"
)

// Absicht statt Wortlaut: Das Modell sagt, was der Spieler will. Was das fuer
// jedes Schiff heisst, entscheiden die Regeln hier, gleich wie er es sagt. Passt
// es nicht zusammen, fragt der Begleiter nach und merkt sich die Antwort.

var (
	reDeinZustand = regexp.MustCompile(`(?i)\b(?:deine?[nr]?|eure?[nr]?|your)\b.*(?:schild|hülle|panzerung|zustand|shield|hull|armou?r)`)
	reMeins       = regexp.MustCompile(`(?i)\b(?:mein\w*|my)\b`)
	reBittverb    = regexp.MustCompile(`(?i)\b(?:komm\w*|flieg\w*|könn\w*|kann\w*|würde\w*|soll\w*|come|fly|can|could|would)\b`)
	reEingebracht = regexp.MustCompile(`(?i)\bwas\b|\bwie ?viel|\bhow much|\bwhat\b`)
	reUnserKonto  = regexp.MustCompile(`(?i)\b(?:ich|wir|uns|unser\w*|mein\w*|konto\w*|kostet?|i|we|our|my|balance|costs?)\b`)
	reKommZuMir   = regexp.MustCompile(`(?i)\b(?:zu mir|her ?kommen|hier ?her|to me|over here)\b`)
)

// passeAn prueft, ob der Befehl zu Satz und Schiff passt.
func (c *Controller) passeAn(d *deutung) *deutung {
	if d == nil {
		return nil
	}
	d = c.nurGefragt(d)
	fragt := strings.Contains(c.frage, "?")
	if reDeinZustand.MatchString(c.frage) && istFrage(c.frage) && !reMeins.MatchString(c.frage) && d.art == artFrage && d.thema == "own" {
		d.thema = "ships" // „Wie sind deine Schilde?“ fragt nach seinen Schiffen
	}
	if d.art == artFrage && (d.thema == "money" || d.thema == "own") && reEingebracht.MatchString(c.frage) && !reUnserKonto.MatchString(c.frage) &&
		(len(c.buch.beimNamen(c.frage)) > 0 || reFrachterort.MatchString(c.frage)) {
		d.thema = "profit" // gefragt ist, was das Schiff einbrachte, nicht der Kontostand
	}
	if d.art == artFrage && reHypothese.MatchString(c.frage) {
		d.thema = "game" // gefragt sind die Folgen, nicht die Zahlen von jetzt
	}
	if d.art != artBefehl {
		return d
	}
	if fragt && !reBittverb.MatchString(c.frage) && len(d.auftraege) > 0 &&
		!slices.ContainsFunc(d.auftraege, func(a auftrag) bool { return a.befehl != kommHer && a.befehl != "follow" }) {
		return &deutung{sinn: d.sinn, art: artFrage, thema: "ships"} // „Alle Schiffe bei mir?“
	}
	c.sinnregeln(d)
	c.haltRegeln(d)
	gleiche := map[string]int{}
	for _, a := range d.auftraege {
		gleiche[a.befehl]++
	}
	for i, a := range d.auftraege {
		switch {
		case (a.befehl == "auto_trade" || a.befehl == "auto_mine") && gleiche[a.befehl] > 1:
			// Alle sollen verdienen: Der Miner graebt, der Haendler handelt.
			if g := c.buch.gewohnteArbeit(a.schiff); g != "continue" {
				d.auftraege[i].befehl = g
			}
		case a.befehl == "retreat" && reKommZuMir.MatchString(c.frage):
			d.auftraege[i].befehl = kommHer // wer herkommt, ist auch weg von dort
		}
	}
	return d
}

var (
	reHypothese  = regexp.MustCompile(`(?i)\bwas (?:würde|wäre|passiert|geschieht)\b.*\bwenn\b|\bwhat (?:would|happens|if)\b`)
	reStehbleib  = regexp.MustCompile(`(?i)bleib|stellung|position|anhalt|halt\w* an|\bhalt\b|stopp?\b|pause|ausruh|\bwarte|\bstay|\bhold|\bwait`)
	reArbeitAus  = regexp.MustCompile(`(?i)arbeit|schicht|feierabend|handel|abbau|bergbau|\bwork|trading|mining|shift`)
	reAmOrt      = regexp.MustCompile(`(?i)\b(?:am|an|beim|bei|in|im|auf|vor|at|near|by|on)\s+(?:(?:der|dem|den|die|the|dieser|this)\s+)?([\p{L}\d][\p{L}\d-]{3,}(?:\s+[\p{L}\d-]+){0,2})`)
	reBleibenIst = regexp.MustCompile(`(?i)bleib|stellung|position|\bstay`)
)

// haltRegeln: Ein Schiff, das schon steht, kann man nicht anhalten. „Schluss mit
// Urlaub“ meint dann das Gegenteil. Und wer an einem Ort warten soll, muss erst hin.
func (c *Controller) haltRegeln(d *deutung) {
	ort, station := "", false
	if !reBleibenIst.MatchString(c.frage) {
		ort, station = c.genannterOrt()
	}
	arbeiter := c.arbeitsschiffe()
	for i, a := range d.auftraege {
		if a.befehl == "patrol" && ort != "" && !station && c.angeboten("fly_to") && !strings.EqualFold(ort, textFeld(a.schiff, "sector_name")) {
			d.auftraege[i].befehl, d.auftraege[i].was = "fly_to", ort // Patrouille faehrt ein Schiff nur da, wo es ist
			continue
		}
		if a.befehl != "hold" {
			continue
		}
		switch {
		case ort != "" && station && c.angeboten("dock"):
			d.auftraege[i].befehl, d.auftraege[i].was = "dock", ort
		case ort != "" && !station && c.angeboten("fly_to") && !strings.EqualFold(ort, textFeld(a.schiff, "sector_name")):
			d.auftraege[i].befehl, d.auftraege[i].was = "fly_to", ort
		case c.wartetNur(a.schiff) && enthaelt(arbeiter, a.schiff) && !reStehbleib.MatchString(c.frage) && !reArbeitAus.MatchString(c.frage):
			d.auftraege[i].befehl = anDieArbeit
			d.sicher = true // der Zustand des Schiffs laesst nur das zu
			if g := c.buch.gewohnteArbeit(a.schiff); g != "continue" {
				d.auftraege[i].befehl = g
			}
		}
	}
}

// stehtHerum: „Der Händler döst schon wieder“ klingt nach Plauderei. Wartet das
// Schiff wirklich nur, fragt der Begleiter, ob es arbeiten soll.
func (c *Controller) stehtHerum(d *deutung) *nachfrage {
	if d == nil || d.art != artPlausch || istFrage(c.frage) {
		return nil
	}
	n := &deutung{sinn: d.sinn, art: artBefehl, sicher: true}
	arbeiter := c.arbeitsschiffe()
	var namen []string
	for _, s := range c.buch.beimNamen(c.frage) {
		if c.wartetNur(s) && enthaelt(arbeiter, s) {
			arbeit := anDieArbeit
			if g := c.buch.gewohnteArbeit(s); g != "continue" {
				arbeit = g
			}
			n.auftraege = append(n.auftraege, auftrag{s, arbeit, ""})
			namen = append(namen, textFeld(s, "name"))
		}
	}
	if len(namen) == 0 {
		return nil
	}
	return &nachfrage{satz: c.frage, wahl: []*deutung{n}, wann: time.Now(), frage: c.t("Gerade ohne Aufgabe: %s. Soll ich das ändern und wieder arbeiten lassen?", strings.Join(namen, ", "))}
}

// genannterOrt findet „am Außenposten“, wenn das Spiel dort so einen Ort meldet.
func (c *Controller) genannterOrt() (name string, station bool) {
	for _, m := range reAmOrt.FindAllStringSubmatch(c.frage, -1) {
		worte := strings.Fields(strings.ToLower(m[1]))
		for n := len(worte); n > 0; n-- {
			wort := ortsworte(strings.Join(worte[:n], " "))
			for _, g := range c.buch.gegend {
				for _, s := range g.stationen {
					if wort != "" && strings.Contains(" "+ortsworte(s)+" ", " "+wort+" ") {
						return s, true
					}
				}
				if wort != "" && wort == ortsworte(g.sektor) {
					return g.sektor, false
				}
			}
		}
	}
	return "", false
}

// ---------- Gespraechsthema ----------

const themaGilt = 2 * time.Minute

// reKurzeNachfrage: „Ja, welche?“ nennt selbst kein Thema.
var reKurzeNachfrage = regexp.MustCompile(`(?i)^\W*(?:(?:ja|und|ok|okay|nein|na|also|aber|yes|and|no|so)\W+){0,2}(?:welche[rnms]?|wo|wann|warum|wieso|wie viele?|wie weit|which|where|when|why|how (?:many|much|far))\b(?:\W+\S+){0,2}\W*$`)

// beimThema laesst eine kurze Nachfrage beim Thema davor.
func (c *Controller) beimThema(d *deutung, jetzt time.Time) *deutung {
	if d != nil && d.art == artBefehl && c.kurzVorher("missions") && reNieDa.MatchString(c.frage) && reAnSichSelbt.MatchString(c.frage) && len(c.buch.beimNamen(c.frage)) == 0 {
		d = &deutung{sinn: d.sinn, art: artFrage, thema: c.thema} // „Ich komm da nie an“ schickt niemanden los
	}
	if d == nil || d.art == artBefehl {
		return d
	}
	if c.thema == "missions" && jetzt.Sub(c.themaWann) < themaGilt && (reLohnBezug.MatchString(c.frage) && reLohnfrage.MatchString(c.frage) || reNieDa.MatchString(c.frage)) {
		c.themaWann = jetzt
		return &deutung{sinn: d.sinn, art: artFrage, thema: c.thema}
	}
	if d.thema != "" && d.thema != "other" && d.thema != "screen" && d.art == artFrage {
		c.thema, c.themaWann = d.thema, jetzt
		return d
	}
	if c.thema != "" && jetzt.Sub(c.themaWann) < themaGilt && reKurzeNachfrage.MatchString(c.frage) && !reNurBildschirm.MatchString(c.frage) {
		c.themaWann = jetzt
		return &deutung{sinn: d.sinn, art: artFrage, thema: c.thema}
	}
	return d
}

// ---------- Nachfragen statt raten ----------

// lesehilfe haelt fest, was dem Modell gezeigt wurde, fuer das zweite Lesen.
type lesehilfe struct {
	arten   []befehlsart
	schiffe json.RawMessage
	text    string
}

type nachfrage struct {
	satz  string
	wahl  []*deutung
	wann  time.Time
	frage string
}

const nachfrageGilt = time.Minute

// Wer verwandte Befehle verwechselt, macht nichts kaputt.
var verwandt = map[string]string{
	"follow": "bei dir", "protect": "bei dir", kommHer: "bei dir",
	anDieArbeit: "arbeit", "auto_trade": "arbeit", "auto_mine": "arbeit", "auto_salvage": "arbeit", "continue": "arbeit",
}

func befehlsgruppe(wort string) string {
	if g := verwandt[wort]; g != "" {
		return g
	}
	return wort
}

// Diese Befehle bringen Schiffe in Gefahr oder holen sie aus der Arbeit.
var heikel = map[string]bool{"attack": true, "retreat": true, "sell": true, "leave_fleet": true}

var frageworte = map[string][2]string{
	"protect":    {"dich beschützen", "protect you"},
	"follow":     {"dir folgen", "follow you"},
	kommHer:      {"zu dir kommen", "come to you"},
	"attack":     {"angreifen", "attack"},
	"retreat":    {"sich in Sicherheit bringen", "get to safety"},
	"hold":       {"anhalten", "stop"},
	anDieArbeit:  {"wieder arbeiten", "go back to work"},
	"auto_trade": {"handeln", "trade"},
	"auto_mine":  {"Erz und Eis abbauen", "mine"},
	"repair":     {"zur Reparatur fliegen", "go for repairs"},
	"rearm":      {"Munition nachladen", "restock ammo"},
	"collect":    {"Fracht einsammeln", "collect cargo"},
	"patrol":     {"patrouillieren", "patrol"},
	"sell":       {"ihre Ladung verkaufen", "sell their cargo"},
}

func (c *Controller) alsFrage(wort string) string {
	w := frageworte[wort]
	if c.spracheJetzt() == "en" {
		return w[1]
	}
	return w[0]
}

// liesGegen liest einen ungewohnten Satz ein zweites Mal. Kommt dabei etwas
// anderes heraus, ist das Modell unsicher. nil heisst: alles klar.
func (c *Controller) liesGegen(ctx context.Context, d *deutung) *nachfrage {
	if d == nil || d.sicher || d.art != artBefehl || !d.einBefehl() || c.lese == nil || reBefehlswort.MatchString(c.frage) || len(inWorte(c.frage)) < 2 {
		return nil
	}
	if _, note := c.gelerntZu(c.frage); note >= fastGleich {
		return nil
	}
	erst := d.auftraege[0].befehl
	if c.alsFrage(erst) == "" {
		return nil
	}
	n := &nachfrage{satz: c.frage, wahl: []*deutung{d}, wann: time.Now()}
	zweite := c.fasseNach(ctx, c.lese.arten, c.lese.schiffe, c.lese.text)
	if len(zweite) == 0 {
		if !heikel[erst] || ctx.Err() != nil {
			return nil
		}
		n.frage = c.t("Meinst du, die Schiffe sollen %s?", c.alsFrage(erst))
		return n
	}
	anders := &deutung{sinn: d.sinn, art: artBefehl}
	for _, a := range d.auftraege {
		anders.auftraege = append(anders.auftraege, auftrag{a.schiff, zweite[0].Order, ""})
	}
	anders = c.passeAn(anders)
	if !anders.einBefehl() {
		return nil
	}
	zweit := anders.auftraege[0].befehl
	if befehlsgruppe(zweit) == befehlsgruppe(erst) || c.alsFrage(zweit) == "" {
		return nil
	}
	n.wahl = append(n.wahl, anders)
	n.frage = c.t("Sollen die Schiffe %s oder %s?", c.alsFrage(erst), c.alsFrage(zweit))
	return n
}

var (
	reNurJa   = regexp.MustCompile(`(?i)^\W*(?:ja+|jo|jep|jup|genau|richtig|stimmt|klar|okay|ok|mach\w*|bitte|yes|yep|yeah|sure|right|exactly|do it)\b(?:\W+\S+){0,2}\W*$`)
	reNurNein = regexp.MustCompile(`(?i)^\W*(?:nein|nee|nö|ne|nichts|keins|vergiss es|egal|lass (?:es|gut|mal|sein)|no|nope|neither|never ?mind|forget it)(?:\W+(?:nein|danke|doch nicht|nicht|nichts|von beide[mn]|keins|lass (?:es|gut|mal)|no|thanks|nothing|either))*\W*$`)
	reErstes  = regexp.MustCompile(`(?i)^\W*(?:das |the )?(?:erste\w*|first)\b`)
	reZweites = regexp.MustCompile(`(?i)^\W*(?:das |the )?(?:zweite\w*|letzte\w*|second|last)\b`)
)

// loeseNachfrage verbindet die Antwort mit dem Satz, der unklar war. fertig
// heisst: nichts zu tun, nur bestaetigen.
func (c *Controller) loeseNachfrage(d func() *deutung, jetzt time.Time) (gewaehlt *deutung, fertig bool) {
	n := c.nachhaken
	if n == nil {
		return nil, false
	}
	c.nachhaken = nil
	if jetzt.Sub(n.wann) > nachfrageGilt {
		return nil, false
	}
	nimm := func(w *deutung) *deutung {
		if g, ok := lernbar(w); ok {
			c.merkeGelerntes(n.satz, g)
		}
		return w
	}
	switch {
	case reErstes.MatchString(c.frage), len(n.wahl) == 1 && reNurJa.MatchString(c.frage):
		return nimm(n.wahl[0]), false
	case reZweites.MatchString(c.frage) && len(n.wahl) == 2:
		return nimm(n.wahl[1]), false
	case reNurNein.MatchString(c.frage):
		return nil, true
	}
	antwort := d()
	if antwort == nil || antwort.art != artBefehl || !antwort.einBefehl() {
		return antwort, false
	}
	for _, w := range n.wahl {
		if befehlsgruppe(w.auftraege[0].befehl) == befehlsgruppe(antwort.auftraege[0].befehl) && len(c.buch.beimNamen(c.frage)) == 0 {
			return nimm(w), false
		}
	}
	return nimm(antwort), false // er meinte etwas Drittes, auch das merkt sich Wingvox
}

// ---------- Dauerbefehl: bei Beschuss weg ----------

var (
	reBeiAngriff  = regexp.MustCompile(`(?i)angegriffen|angriff|beschuss|beschossen|getroffen|attacked|under fire|shot at|under attack`)
	reDannWeg     = regexp.MustCompile(`(?i)\b(?:flieh\w*|flieg\w*|flücht\w*|abhau\w*|hau\w*|weg\w*|verschwind\w*|zurückzieh\w*|zieh\w*|rückzug|sicherheit|flee|run|retreat|get (?:away|out)|escape)\b`)
	reUnterlass   = regexp.MustCompile(`(?i)\b(?:nicht mehr|nicht|nie|don't|never|stop|stay)\b`)
	reWennWort    = regexp.MustCompile(`(?i)\b(?:wenn|falls|sobald|immer|if|when|whenever|always)\b`)
	reAnSichSelbt = regexp.MustCompile(`(?i)\bich\b|\bi\b`)
)

// fluchtregel: „Wenn ihr angegriffen werdet, immer fliehen“ gilt ab dann.
func (c *Controller) fluchtregel() string {
	if istFrage(c.frage) || !reWennWort.MatchString(c.frage) || !reBeiAngriff.MatchString(c.frage) || !reDannWeg.MatchString(c.frage) || reAnSichSelbt.MatchString(c.frage) {
		return ""
	}
	if reUnterlass.MatchString(c.frage) {
		c.flieht, c.haeltAus = false, true
		return c.t("Verstanden. Unter Beschuss bleiben die Schiffe ab jetzt bei ihrer Aufgabe.")
	}
	c.flieht, c.haeltAus = true, false
	return c.t("Verstanden. Wird ein Schiff beschossen, das ich führe, bringt es sich ab jetzt sofort in Sicherheit und macht danach weiter. Das gilt, bis du es änderst oder Wingvox neu startest.")
}

func (c *Controller) fliehtVorBeschuss(ctx context.Context, tools []mcp.Tool, raw string, jetzt time.Time) {
	if c.nurAufAnfrage && !c.flieht || c.aktuelleAnfrageChat {
		return
	}
	var doc struct {
		Events []map[string]any `json:"events"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return
	}
	for _, ev := range doc.Events {
		if textFeld(ev, "event") != "under_fire" {
			continue
		}
		id := fmt.Sprint(ev["ship"])
		i := slices.IndexFunc(c.gefuehrteListe(), func(s map[string]any) bool { return fmt.Sprint(s["id"]) == id })
		if i < 0 || jetzt.Sub(c.rueckzug[id]) < time.Minute || ctx.Err() != nil {
			continue
		}
		s := c.gefuehrteListe()[i]
		if !c.flieht && (c.haeltAus || !c.arbeitsschiff(s) || c.istEigenes(s)) {
			continue // ein Kampfschiff haelt das aus, bis seine Huelle leidet
		}
		if s["docked_at"] != nil || reSchonWeg.MatchString(textFeld(s, "order")) {
			continue
		}
		if c.eigenerBefehl(ctx, tools, map[string]any{"order": "retreat", "ship": s["id"]}) == "" {
			c.merkeRueckkehr(s, textFeld(s, "order"), true)
			if c.rueckzug == nil {
				c.rueckzug = map[string]time.Time{}
			}
			c.rueckzug[id] = jetzt
			c.melde(ctx, tools, c.t("%v wird beschossen und bringt sich in Sicherheit.", s["name"]))
		}
	}
}

// ---------- Feste Meldungen ----------

// meldeFest: Verlorene Schiffe und beendete Auftraege sagt Wingvox selbst, und
// von mehreren Begleitern nur einer. Ein kleines Modell machte aus „verloren“
// ein „beschädigt“.
func (c *Controller) meldeFest(ctx context.Context, tools []mcp.Tool, raw string, jetzt time.Time) bool {
	var doc struct {
		Events []map[string]any `json:"events"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil || len(doc.Events) == 0 {
		return false
	}
	var verloren, saetze []string
	for _, ev := range doc.Events {
		switch textFeld(ev, "event") {
		case "ship_lost":
			if name := textFeld(ev, "name"); name != "" && !c.schonGesagt("verloren"+fmt.Sprint(ev["ship"]), jetzt) {
				verloren = append(verloren, name)
			}
			c.buch.streiche(ev["ship"]) // sonst bekaeme das verlorene Schiff weiter Befehle
		case "mission_over":
			titel := textFeld(ev, "title")
			if titel == "" {
				return false
			}
			if c.schonGesagt("auftrag"+fmt.Sprint(ev["id"]), jetzt) {
				continue
			}
			satz := c.t("Der Auftrag „%s“ ist gescheitert.", titel)
			if strings.Contains(textFeld(ev, "why", "reason"), "given up") {
				satz = c.t("Den Auftrag „%s“ hast du abgebrochen.", titel)
			}
			if textFeld(ev, "ended") == "done" {
				satz = c.t("Der Auftrag „%s“ ist geschafft.", titel)
				if lohn := textFeld(ev, "reward"); lohn != "" {
					satz = c.t("Der Auftrag „%s“ ist geschafft, Belohnung: %s.", titel, strings.Replace(strings.TrimSuffix(lohn, "."), "Cr", "Credits", 1))
				}
			}
			saetze = append(saetze, satz)
		case "trust":
			if ev["entrusted"] != nil {
				return false
			}
		case "situation", "sector", "docked", "undocked":
		default:
			return false
		}
	}
	if len(verloren) > 0 {
		saetze = append([]string{c.t("Wir haben verloren: %s.", strings.Join(verloren, ", "))}, saetze...)
	}
	nurTrust := !slices.ContainsFunc(doc.Events, func(ev map[string]any) bool { return textFeld(ev, "event") != "trust" })
	if len(saetze) == 0 {
		gehoert := slices.ContainsFunc(doc.Events, func(ev map[string]any) bool {
			e := textFeld(ev, "event")
			return e == "ship_lost" || e == "mission_over"
		})
		return nurTrust || gehoert // Rechte geaendert oder schon vom Kollegen gesagt
	}
	if !c.nurAufAnfrage {
		if slices.ContainsFunc(doc.Events, func(ev map[string]any) bool { return textFeld(ev, "event") == "mission_over" }) {
			if weiter := c.wieWeiter(ctx, tools); weiter != "" {
				saetze = append(saetze, weiter)
			}
		}
		c.melde(ctx, tools, strings.Join(saetze, " "))
	}
	return true
}

const festGesagt = 30 * time.Second

func (c *Controller) schonGesagt(was string, jetzt time.Time) bool {
	if c.crew == nil {
		return false
	}
	if c.crew.kurzVorher(was, festGesagt, jetzt) {
		return true
	}
	c.crew.merke(was, c.cfg.BegleiterName, jetzt)
	return false
}

// nochUnterwegs sagt dazu, aus welchem Sektor ein gerufenes Schiff kommt. Dan rief
// am 1.1. fuenfmal, weil er nicht wusste, dass die Schiffe drei Sektoren weg waren.
func (c *Controller) nochUnterwegs(d *deutung) string {
	hier := textFeld(c.buch.spieler, "sector_name")
	if hier == "" {
		return ""
	}
	orte, namen := []string{}, map[string][]string{}
	for _, a := range d.gegeben {
		ort := textFeld(a.schiff, "sector_name")
		if a.befehl != kommHer && a.befehl != "follow" && a.befehl != "protect" || ort == "" || ort == hier {
			continue
		}
		if name := textFeld(a.schiff, "name"); !slices.Contains(namen[ort], name) {
			if namen[ort] == nil {
				orte = append(orte, ort)
			}
			namen[ort] = append(namen[ort], name)
		}
	}
	var teile []string
	for _, o := range orte {
		teile = append(teile, c.t("%s ist noch in %s", strings.Join(namen[o], ", "), o))
	}
	if len(teile) == 0 {
		return ""
	}
	return strings.Join(teile, ". ") + "."
}

// NichtVerstanden sagt der Begleiter, wenn das Modell gar nichts liefert. Im
// Modelltest zaehlt das nicht als Antwort.
const NichtVerstanden = "Das habe ich nicht verstanden. Sag es mir bitte noch einmal mit anderen Worten."
