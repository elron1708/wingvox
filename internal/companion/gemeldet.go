package companion

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// meldung ist, was der Begleiter zuletzt von sich aus ueber Schiffe sagte. Auf „Zwei
// Schiffe werden beschossen“ folgte „Sie sollen fliehen“, und zehn Schiffe flohen
// (Meldung 27 auf GitHub).
type meldung struct {
	text    string
	schiffe []map[string]any
	wann    time.Time
}

const meldungGilt = 2 * time.Minute

// reDamitGemeint: ein Fuerwort fuer Schiffe, die gerade genannt wurden.
var reDamitGemeint = regexp.MustCompile(`(?i)\b(?:sie|ihn|ihm|ihr|ihnen|er|es|denen|diese[nr]?|beiden?|him|her|it|them|they|these|those|both|she|he)\b`)

// merkeVorfall haelt fest, mit welchen Schiffen gerade etwas geschah. Zwei Schiffe
// duerfen gleich heissen, nur die Nummer unterscheidet sie.
func (c *Controller) merkeVorfall(raw string, jetzt time.Time) {
	for id, wann := range c.vorfaelle {
		if jetzt.Sub(wann) > meldungGilt {
			delete(c.vorfaelle, id)
		}
	}
	for _, ev := range ereignisse(raw) {
		if ev["ship"] == nil || textFeld(ev, "event") == "chat" {
			continue
		}
		if c.vorfaelle == nil {
			c.vorfaelle = map[string]time.Time{}
		}
		c.vorfaelle[fmt.Sprint(ev["ship"])] = jetzt
	}
}

// merkeMeldung liest aus dem eigenen Spruch, von welchen Schiffen er handelte.
func (c *Controller) merkeMeldung(jetzt time.Time) {
	if c.aktuelleAnfrageChat || c.sprueche == 0 || len(c.letzteSprueche) == 0 {
		return
	}
	text := c.letzteSprueche[len(c.letzteSprueche)-1].text
	var schiffe []map[string]any
	genannt := c.buch.beimNamen(text)
	dabei := map[string]bool{} // Namen, von denen ein Schiff wirklich betroffen war
	for _, s := range genannt {
		if _, ja := c.vorfaelle[fmt.Sprint(s["id"])]; ja {
			dabei[ohneKlammer(textFeld(s, "name"))] = true
		}
	}
	for _, s := range genannt {
		if _, ja := c.vorfaelle[fmt.Sprint(s["id"])]; ja || !dabei[ohneKlammer(textFeld(s, "name"))] {
			schiffe = append(schiffe, s)
		}
	}
	if len(schiffe) > 0 {
		c.gemeldet = meldung{text, nachKennung(schiffe), jetzt}
	}
}

// eben liefert die Schiffe aus der letzten eigenen Meldung, wenn der Spieler sich mit
// einem Fuerwort darauf bezieht.
func (c *Controller) eben(jetzt time.Time) []map[string]any {
	if len(c.gemeldet.schiffe) == 0 || jetzt.Sub(c.gemeldet.wann) > meldungGilt || !reDamitGemeint.MatchString(c.frage) ||
		reAlleSchiffe.MatchString(c.frage) || reWirklichAlle.MatchString(c.frage) || len(c.buch.beimNamen(c.frage)) > 0 {
		return nil
	}
	var da []map[string]any
	for _, s := range c.gemeldet.schiffe {
		if aktuell := c.buch.schiffe[fmt.Sprint(s["id"])]; aktuell != nil {
			da = append(da, aktuell) // verkauft oder zerstoert faellt weg
		}
	}
	return da
}

// nurGemeldete beschraenkt den Befehl auf die eben gemeldeten Schiffe.
func (c *Controller) nurGemeldete(d *deutung, jetzt time.Time) {
	schiffe := c.eben(jetzt)
	if d == nil || d.art != artBefehl || len(d.auftraege) == 0 || len(schiffe) == 0 {
		return
	}
	muster := d.auftraege[0]
	d.auftraege = nil
	for _, s := range schiffe {
		d.auftraege = append(d.auftraege, auftrag{s, muster.befehl, muster.was})
	}
}

// gemeldetText legt dem Verstehen bei, was der Begleiter zuletzt von sich aus sagte.
func (c *Controller) gemeldetText(jetzt time.Time) string {
	schiffe := c.eben(jetzt)
	if len(schiffe) == 0 {
		return ""
	}
	var namen []string
	for _, s := range schiffe {
		namen = append(namen, textFeld(s, "name"))
	}
	return c.t("Eben hast du ihm gemeldet: „%s“ Damit sind gemeint: %s.", KuerzeText(c.gemeldet.text, 200), strings.Join(namen, ", ")) + "\n"
}
