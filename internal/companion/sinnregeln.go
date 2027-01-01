package companion

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"galaxyspar/internal/mcp"
)

// Regeln, die aus der Absicht den richtigen Befehl je Schiff machen. Gefunden im
// nachgestellten Spiel (internal/spielsim).

var (
	reAnMehrere   = regexp.MustCompile(`(?i)\b(?:ihr|euch|alle|leute|jungs|mädels|männer|crew|team|seht|macht|holt|verdient|sorgt|geht|bringt|you (?:all|guys)|everyone|guys)\b`)
	reInDeckung   = regexp.MustCompile(`(?i)\b(?:in|to|into) (?:deckung|sicherheit|safety|cover)\b|\btake cover\b`)
	reFuerMich    = regexp.MustCompile(`(?i)\b(?:mich|mir|me)\b`)
	reFrachterort = regexp.MustCompile(`(?i)\b(?:frachter|transporter|händler|miner|bergbauschiffe?|arbeitsschiffe?|freighters?|haulers?|traders?|cargo ships?)n?\b`)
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

	// Verkaufen und danach weiterarbeiten: Zwei Befehle auf einmal wuerden den
	// Verkauf abbrechen.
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
	if !d.einBefehl() {
		return
	}

	befehl := d.auftraege[0].befehl
	switch {
	case reInDeckung.MatchString(c.frage) && !reFuerMich.MatchString(c.frage) &&
		slices.Contains([]string{"protect", "follow", "hold", kommHer, "retreat"}, befehl):
		// „Die Frachter in Deckung!“ soll niemanden beschuetzen lassen.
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

// streiche nimmt ein verlorenes Schiff aus der Liste.
func (b *bordbuch) streiche(id any) {
	for k, s := range b.schiffe {
		if fmt.Sprint(s["id"]) == fmt.Sprint(id) {
			delete(b.schiffe, k)
		}
	}
}
