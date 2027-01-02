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

// Regeln, die aus der Absicht den richtigen Befehl je Schiff machen. Gefunden im
// nachgestellten Spiel (internal/spielsim).

var (
	reAnMehrere   = regexp.MustCompile(`(?i)\b(?:ihr|euch|alle|leute|jungs|mädels|männer|crew|team|seht|macht|holt|verdient|sorgt|geht|bringt|you (?:all|guys)|everyone|guys)\b`)
	reInDeckung   = regexp.MustCompile(`(?i)\b(?:in|to|into) (?:deckung|sicherheit|safety|cover)\b|\btake cover\b`)
	reFuerMich    = regexp.MustCompile(`(?i)\b(?:mich|mir|me)\b`)
	reFrachterort = regexp.MustCompile(`(?i)\b(?:frachter|transporter|händler|miner|bergbauschiffe?|arbeitsschiffe?|freighters?|haulers?|traders?|cargo ships?)n?\b`)
	reAnEinen     = regexp.MustCompile(`(?i)\b(?:komm|kehr|flieg|folge?|bleib|halt|stopp|dreh|du|dich|dir|come|you)\b`)
	reSchnapp     = regexp.MustCompile(`(?i)\b(?:hol\w*|schnapp\w*|krall\w*|kauf\w*|get|take) (?:ihn|den|die|sie|him|her|them)\b`)
	reFracht      = regexp.MustCompile(`(?i)fracht|container|kiste|ladung|beute|ware|erz|trümmer|cargo|crate|loot|wreck`)
	reGeld        = regexp.MustCompile(`(?i)\bgeld\b|\bkohle\b|verdien|profit|\bmoney\b|\bcash\b`)
	reBeiMir      = regexp.MustCompile(`(?i)\bstay (?:close|with|near)|\bbleibt? (?:\S+ ){0,2}(?:bei mir|dran|hinter|an mir|in der nähe)`)
	reLohnBezug   = regexp.MustCompile(`(?i)\b(?:dabei|davon|dafür|for it|from it)\b`)
	reWarumNichts = regexp.MustCompile(`(?i)\b(?:warum|wieso|weshalb|why)\b.*\b(?:nichts?|nix|nothing|idle|rum|herum)\b`)
	reNieDa       = regexp.MustCompile(`(?i)\bkomm\w* (?:\S+ ){0,4}(?:an|hin|ran)\b|erreich|unerreichbar|\b(?:never|can't|cannot) (?:\S+ ){0,2}(?:reach|arrive|get there)`)
	reIhn         = regexp.MustCompile(`(?i)\b(?:ihn|ihm|him|it)\b`)
	reLeeren      = regexp.MustCompile(`(?i)\bleer\w*\b|\bausl[aä]d|\bentlad|\bunload|\bempty\b`)
	reDannArbeit  = regexp.MustCompile(`(?i)\bweiter ?(?:arbeit|mach|grab|buddel|abbau|schürf|handel)|\bwieder (?:an die )?(?:arbeit|grab|buddel|abbau|schürf|handel)|\b(?:back to|resume|keep|continue) (?:work|mining|trading)`)
)

// arbeitsschiffe sind die gefuehrten Schiffe, die handeln oder graben.
func (c *Controller) arbeitsschiffe() (out []map[string]any) {
	for _, s := range c.gefuehrteListe() {
		if s["id"] != nil && c.buch.gewohnteArbeit(s) != "continue" {
			out = append(out, s)
		}
	}
	return nachKennung(out)
}

func istArbeit(befehl string) bool {
	return befehl == anDieArbeit || befehl == "auto_trade" || befehl == "auto_mine"
}

// sinnregeln berichtigt Befehle, die nicht zu Satz und Schiff passen.
func (c *Controller) sinnregeln(d *deutung) {
	if len(d.auftraege) == 0 {
		return
	}
	arbeiter := c.arbeitsschiffe()
	genannt := len(c.buch.beimNamen(c.frage)) > 0

	if reAusnahme.MatchString(c.frage) && reAlleSchiffe.MatchString(c.frage) {
		// Wer ausgenommen ist, bekommt gar keinen Befehl, auch kein Anhalten.
		if gemeint := c.buch.genannte(c.frage); len(gemeint) > 0 {
			d.auftraege = slices.DeleteFunc(d.auftraege, func(a auftrag) bool { return !enthaelt(gemeint, a.schiff) })
		}
		if len(d.auftraege) == 0 {
			return
		}
	}

	for i, a := range d.auftraege {
		if slices.Contains([]string{"collect", "leave_fleet", "hold", "continue"}, a.befehl) && reLeeren.MatchString(c.frage) && c.angeboten("sell") {
			d.auftraege[i].befehl = "sell" // „Mach ihn leer“ heisst verkaufen
		}
	}

	// Sollen mehrere Geld verdienen, bleiben Kampfschiffe, wo sie sind: Sie koennen
	// weder graben noch handeln. Nennt der Spieler eines, gilt sein Wort.
	kann := func(a auftrag) bool { return enthaelt(arbeiter, a.schiff) }
	if !genannt && slices.ContainsFunc(d.auftraege, func(a auftrag) bool { return istArbeit(a.befehl) && kann(a) }) {
		d.auftraege = slices.DeleteFunc(d.auftraege, func(a auftrag) bool { return istArbeit(a.befehl) && !kann(a) })
	}

	// Verkaufen und danach weiterarbeiten: Zwei Befehle auf einmal wuerden den
	// Verkauf abbrechen.
	for i, a := range d.auftraege {
		// „Lass ihn weiterarbeiten“ nennt keine Arbeit. Dann gilt die, die das Schiff
		// sonst tut, und ein Miner wird nicht zum Haendler.
		if (a.befehl == "auto_trade" || a.befehl == "auto_mine") && !reNenntArbeit.MatchString(c.frage) {
			if gewohnt := c.buch.gewohnteArbeit(a.schiff); gewohnt != "continue" {
				d.auftraege[i].befehl = gewohnt
			}
		}
	}
	verkauft := map[string]bool{}
	for _, a := range d.auftraege {
		if a.befehl == "sell" {
			verkauft[fmt.Sprint(a.schiff["id"])] = true
		}
	}
	d.auftraege = slices.DeleteFunc(d.auftraege, func(a auftrag) bool {
		doppelt := verkauft[fmt.Sprint(a.schiff["id"])] && (istArbeit(a.befehl) || a.befehl == "continue")
		d.danachArbeit = d.danachArbeit || doppelt
		return doppelt
	})
	if len(verkauft) > 0 && reDannArbeit.MatchString(c.frage) {
		d.danachArbeit = true
	}
	if len(verkauft) > 0 && d.danachArbeit && reIhn.MatchString(c.frage) && !reAnMehrere.MatchString(c.frage) {
		// „Mach ihn leer und lass ihn weiterarbeiten“ meint nur dieses eine.
		d.auftraege = slices.DeleteFunc(d.auftraege, func(a auftrag) bool { return !verkauft[fmt.Sprint(a.schiff["id"])] })
	}
	if !d.einBefehl() {
		return
	}

	befehl := d.auftraege[0].befehl
	if !genannt && len(d.auftraege) > 1 && c.besprochen != "" && reAnEinen.MatchString(c.frage) && !reAnMehrere.MatchString(c.frage) && !reSchiffe.MatchString(c.frage) && !reFrachterort.MatchString(c.frage) {
		// „Falke, hol ihn dir“, dann „komm zurück“: Gemeint ist weiter Falke.
		if einer := slices.DeleteFunc(slices.Clone(d.auftraege), func(a auftrag) bool { return fmt.Sprint(a.schiff["id"]) != c.besprochen }); len(einer) > 0 {
			d.auftraege = einer
		}
	}
	if (befehl == "collect" || befehl == "sell") && !genannt && reGeld.MatchString(c.frage) && !reFracht.MatchString(c.frage) && !reVerkaufen.MatchString(c.frage) {
		befehl = anDieArbeit // „Ich brauch Geld“ nennt keine Ladung
		for i := range d.auftraege {
			d.auftraege[i].befehl, d.auftraege[i].was = befehl, ""
		}
	}
	switch {
	case befehl == "collect" && reSchnapp.MatchString(c.frage) && !reFracht.MatchString(c.frage):
		for i := range d.auftraege {
			d.auftraege[i].befehl, d.sicher = "attack", true // „Hol ihn dir“ meint den Gegner
		}
	case reInDeckung.MatchString(c.frage) && !reFuerMich.MatchString(c.frage) &&
		slices.Contains([]string{"protect", "follow", "hold", kommHer, "retreat"}, befehl):
		// „Die Frachter in Deckung!“ soll niemanden beschuetzen lassen.
		d.sicher = true
		if !genannt && reFrachterort.MatchString(c.frage) && len(arbeiter) > 0 {
			d.auftraege = nil
			for _, s := range arbeiter {
				d.auftraege = append(d.auftraege, auftrag{s, "retreat", ""})
			}
			return
		}
		for i := range d.auftraege {
			d.auftraege[i].befehl, d.auftraege[i].was = "retreat", ""
		}
	case befehl == "protect" && len(d.auftraege) > 1 && !genannt:
		// Unbewaffnete Arbeitsschiffe lehnt das Spiel dafuer ab.
		rest := slices.DeleteFunc(slices.Clone(d.auftraege), func(a auftrag) bool { return enthaelt(arbeiter, a.schiff) })
		if len(rest) > 0 {
			d.auftraege = rest
		}
	case istArbeit(befehl) && !genannt && reAnMehrere.MatchString(c.frage) && !reFrachterort.MatchString(c.frage) &&
		!reAusnahme.MatchString(c.frage) && !reNurEiner.MatchString(c.frage):
		// „Seht zu, dass ihr was reinholt“ meint jedes Schiff, das arbeiten kann.
		for _, s := range arbeiter {
			if !slices.ContainsFunc(d.auftraege, func(a auftrag) bool { return fmt.Sprint(a.schiff["id"]) == fmt.Sprint(s["id"]) }) {
				d.auftraege = append(d.auftraege, auftrag{s, c.buch.gewohnteArbeit(s), ""})
			}
		}
	}
}

// schickeDanachArbeiten haengt die gewohnte Arbeit hinter den Verkauf.
func (c *Controller) schickeDanachArbeiten(ctx context.Context, tools []mcp.Tool, schiffe []map[string]any) (saetze []string) {
	for _, s := range schiffe {
		arbeit := c.buch.gewohnteArbeit(s)
		if ctx.Err() != nil || c.gibSpielBefehl(ctx, tools, map[string]any{"order": arbeit, "ship": s["id"], "after": true}) != "" {
			continue
		}
		saetze = append(saetze, c.t("Danach arbeitet %v weiter.", s["name"]))
	}
	return saetze
}

var reNenntArbeit = regexp.MustCompile(`(?i)handel|händler|\bwaren?\b|route|\btrad(?:e|es|ing)\b|\bhaul|bergbau|schürf|buddel|\bgrab|\babbau|\bbau\w* .*\bab\b|\b(?:eis|erze?|minen?|min(?:e|ing)|dig\w*|ore|ice)\b`)

var (
	reEnglisch      = regexp.MustCompile(`(?i)\b(?:the|there|it|its|is|has|have|no|not|which|you|your|this|that|cannot|can't|to)\b`)
	reNichtsKaputt  = regexp.MustCompile(`(?i)nothing to repair|no damage`)
	reSchonVoll     = regexp.MustCompile(`(?i)nothing to (?:rearm|restock|buy)|already full`)
	reKeineWaffenEn = regexp.MustCompile(`(?i)unarmed|no weapons`)
)

// lesbarerGrund: Manche Absagen des Spiels sind englisch. Vorlesen wuerde sie der
// Begleiter trotzdem, darum sagt Wingvox bekannte selbst und laesst fremde weg.
func (c *Controller) lesbarerGrund(grund string) string {
	if c.spracheJetzt() == "en" || len(reEnglisch.FindAllString(grund, 2)) < 2 {
		return grund
	}
	switch {
	case reNichtsKaputt.MatchString(grund):
		return c.t("Es ist nicht beschädigt.")
	case reSchonVoll.MatchString(grund):
		return c.t("Es ist schon voll ausgerüstet.")
	case reKeineWaffenEn.MatchString(grund):
		return c.t("Es hat keine Waffen.")
	}
	return ""
}

// kmZumSpieler misst, wie weit ein Ziel im selben Sektor weg ist.
func (c *Controller) kmZumSpieler(wo map[string]any) (float64, bool) {
	hier, ok := ortVon(c.buch.spieler)
	dort, ok2 := ortVon(wo)
	if !ok || !ok2 || fmt.Sprint(wo["sector"]) != fmt.Sprint(c.buch.spieler["sector"]) {
		return 0, false
	}
	return entfernung(hier, dort), true
}

func (c *Controller) kmText(km float64) string {
	if km >= 10 {
		return fmt.Sprintf("%.0f", km)
	}
	t := fmt.Sprintf("%.1f", km)
	if c.spracheJetzt() == "en" {
		return t
	}
	return strings.Replace(t, ".", ",", 1)
}

// ausDerGruppe liefert alle Haendler oder Bergbauschiffe, wenn der Text sie nennt.
func (b *bordbuch) ausDerGruppe(text string) (out []map[string]any) {
	for _, g := range schiffsgruppen {
		if !g.schiff.MatchString(text) {
			continue
		}
		for _, s := range b.mitKennung() {
			if b.gewohnteArbeit(s) == g.befehl {
				out = append(out, s)
			}
		}
	}
	return out
}

// streiche nimmt ein verlorenes Schiff aus der Liste.
func (b *bordbuch) streiche(id any) {
	for k, s := range b.schiffe {
		if fmt.Sprint(s["id"]) == fmt.Sprint(id) {
			delete(b.schiffe, k)
		}
	}
}

// wieWeiter nennt nach dem Ende eines Auftrags den naechsten: erst einen, den der
// Spieler schon hat, sonst den lohnendsten freien. Leer, wenn es keinen gibt.
func (c *Controller) wieWeiter(ctx context.Context, tools []mcp.Tool) string {
	tool, ok := FindeTool(tools, "missions")
	if !ok {
		return ""
	}
	res, err := c.host.CallTool(ctx, tool.Name, map[string]any{})
	if err != nil || res == nil || res.IsError {
		return ""
	}
	var doc struct {
		Missions struct{ Active, Offers, Boards []map[string]any } `json:"missions"`
	}
	if json.Unmarshal([]byte(res.Text()), &doc) != nil {
		return ""
	}
	if a := doc.Missions.Active; len(a) > 0 {
		if t := textFeld(a[0], "title"); t != "" {
			return c.t("Offen ist noch „%s“.", KuerzeText(t, titelLang))
		}
		return ""
	}
	var bester map[string]any
	lohn := -1.0
	for _, o := range doc.Missions.Offers {
		if n, _ := o["reward_credits"].(float64); o["can_take_now"] != false && textFeld(o, "title") != "" && n > lohn {
			bester, lohn = o, n
		}
	}
	for _, b := range doc.Missions.Boards {
		if bester != nil && fmt.Sprint(b["station"]) == fmt.Sprint(bester["board"]) && textFeld(b, "name") != "" {
			return c.t("Der lohnendste freie Auftrag ist gerade „%s“, anzunehmen bei %s.", KuerzeText(textFeld(bester, "title"), titelLang), textFeld(b, "name"))
		}
	}
	return ""
}

var reLohnfrage = regexp.MustCompile(`(?i)lohn|springt|bringt|verdien|credits|\bgeld\b|belohn|reward|\bpay`)

// einzigerAuftrag liefert den laufenden Auftrag, wenn es genau einen gibt.
func (c *Controller) einzigerAuftrag(ctx context.Context, tools []mcp.Tool) map[string]any {
	tool, ok := FindeTool(tools, "missions")
	if !ok {
		return nil
	}
	res, err := c.host.CallTool(ctx, tool.Name, map[string]any{})
	if err != nil || res == nil || res.IsError {
		return nil
	}
	var doc struct {
		Missions struct{ Active []map[string]any } `json:"missions"`
	}
	if json.Unmarshal([]byte(res.Text()), &doc) != nil || len(doc.Missions.Active) != 1 {
		return nil
	}
	return doc.Missions.Active[0]
}

// auftragsAntwort nennt Lohn und Eskorte selbst. Ein kleines Modell machte aus der
// Frist sonst eine Ankunftszeit und aus dem Lohn eine Entfernung.
func (c *Controller) auftragsAntwort(ctx context.Context, tools []mcp.Tool) string {
	a := c.einzigerAuftrag(ctx, tools)
	if a == nil {
		return ""
	}
	if reLohnfrage.MatchString(c.frage) {
		if lohn := textFeld(a, "reward"); lohn != "" {
			return c.t("Für „%s“ bekommst du %s.", KuerzeText(textFeld(a, "title"), titelLang), strings.Replace(strings.TrimSuffix(lohn, "."), "Cr", "Credits", 1))
		}
		return ""
	}
	bleib := c.eskorteDabei(textFeld(a, "objective"))
	wo, _ := a["where"].(map[string]any)
	if bleib == "" || textFeld(wo, "name") == "" {
		return ""
	}
	c.frischeLage(ctx, tools)
	text := c.t("Folge dem Schiff %s.", textFeld(wo, "name"))
	if km, ok := c.kmZumSpieler(wo); ok {
		text += " " + c.t("Es ist gerade %s km von dir entfernt.", c.kmText(km))
	}
	return text + bleib
}

// willAnhalten: Der Satz spricht selbst vom Anhalten oder Warten.
func (c *Controller) willAnhalten() bool {
	return reNichtRegen.MatchString(c.frage) || reHaltwort.MatchString(c.frage) && !reBeiMir.MatchString(c.frage)
}

// kurzVorher: Ging es eben noch um dieses Thema?
func (c *Controller) kurzVorher(thema string) bool {
	return c.thema == thema && time.Since(c.themaWann) < themaGilt
}

// ohneFalschesHalten ersetzt ein unbegruendetes hold durch das, was das zweite
// Lesen ergab. Bleibt es dort bei hold, gilt es, auch in anderen Sprachen.
func (c *Controller) ohneFalschesHalten(erst, zweit []rohBefehl) (out []rohBefehl) {
	if len(zweit) > 0 && !(len(c.buch.beimNamen(c.frage)) > 1 && reUnd.MatchString(c.frage)) {
		return zweit // dann war alles abgeschrieben
	}
	for _, o := range erst {
		if o.Order != "hold" {
			out = append(out, o)
		}
	}
	rest := len(out) > 0
	for _, z := range zweit {
		if !slices.ContainsFunc(out, func(o rohBefehl) bool { return o.Ship == z.Ship }) && (!rest || slices.ContainsFunc(erst, func(o rohBefehl) bool { return o.Ship == z.Ship })) {
			out = append(out, z)
		}
	}
	return out
}

func (c *Controller) angeboten(wort string) bool {
	return slices.ContainsFunc(c.angebot, func(a befehlsart) bool { return a.wort == wort })
}

// warumStehtEs beantwortet „Warum macht der Miner nix?“ aus der Lage, wenn klar
// ist, welches eine Schiff gemeint ist.
func (c *Controller) warumStehtEs(ctx context.Context, tools []mcp.Tool) string {
	if !reWarumNichts.MatchString(c.frage) {
		return ""
	}
	c.frischeLage(ctx, tools)
	gemeint := c.buch.beimNamen(c.frage)
	if len(gemeint) == 0 {
		gemeint = c.buch.ausDerGruppe(c.frage)
	}
	if len(gemeint) != 1 {
		return ""
	}
	return c.berichtUeber(gemeint)
}
