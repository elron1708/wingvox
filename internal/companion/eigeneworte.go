package companion

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Dan am 2.1.2027: Die Meldungen sollen sich nicht wiederholen und nach Mensch
// klingen. Was Wingvox von allein meldet, war bis dahin immer derselbe Satzbau.

var (
	reSchrittNr = regexp.MustCompile(`(?i)^(?:schritt|step) \d+ ?/ ?\d+: *`)
	reOrtImSatz = regexp.MustCompile(`(?:Station|Sektor|sector|station|nach|in) ((?:\p{Lu}[\p{L}\d'-]+ ?)+)`)
)

// eigeneWorte laesst das Modell eine Meldung frei formulieren. Fehlt dabei ein
// Name oder klingt der Satz wie einer der letzten, bleibt es bei der Meldung.
func (c *Controller) eigeneWorte(ctx context.Context, text string) string {
	if text == "" || c.model == nil || !c.istLokal() || kiIstLangsam(time.Now()) {
		return text
	}
	frage := c.t("Das ist neu: %s\nErzähl es ihm von dir aus, beiläufig wie unter Freunden am Funk: ein kurzer Satz mit eigenen Worten. Lass keinen Namen und keine Zahl weg und erfinde nichts dazu.", text)
	zusatz := ""
	for range 2 {
		spruch, grund := c.sprichWorte(ctx, c.rollenAnweisung(), frage+zusatz, text, nil)
		if grund == "" {
			grund = c.fehltDarin(spruch, text)
		}
		if grund == "" {
			return spruch
		}
		zusatz = "\n" + c.t("Verbessere: %s", grund)
	}
	return text
}

// fehltDarin: Namen und Zahlen der Meldung muessen vorkommen, fremde Schiffe nicht.
func (c *Controller) fehltDarin(spruch, text string) string {
	klein := strings.ToLower(spruch)
	var muss []string
	for _, m := range reOrtImSatz.FindAllStringSubmatch(text, -1) {
		muss = append(muss, strings.TrimSpace(m[1]))
	}
	muss = append(muss, reZahl.FindAllString(text, -1)...)
	dabei := c.buch.beimNamen(text)
	for _, s := range dabei {
		muss = append(muss, ohneKlammer(textFeld(s, "name")))
	}
	for _, name := range muss {
		if !strings.Contains(klein, strings.ToLower(strings.TrimSpace(name))) {
			return c.t("„%s“ fehlt.", name)
		}
	}
	for _, s := range c.buch.beimNamen(spruch) {
		if !slices.ContainsFunc(dabei, func(d map[string]any) bool { return fmt.Sprint(d["id"]) == fmt.Sprint(s["id"]) }) {
			return c.t("%v hat damit nichts zu tun.", s["name"])
		}
	}
	anfang := func(s string) string {
		w := inWorte(s)
		return strings.Join(w[:min(3, len(w))], " ")
	}
	for _, alt := range c.letzteSprueche {
		if aehnlich(alt.text, spruch) || anfang(alt.text) == anfang(spruch) {
			return c.t("So hast du gerade erst geredet. Sag es ganz anders.")
		}
	}
	return ""
}

var reWelcher = regexp.MustCompile(`(?i)\b(?:welche\w*|wer|wie ?viele?|warum|wieso|weshalb|which|who|why|how many|how much)\b`)

// gruppe: „Handeln die Händler?“ meint jedes Schiff dieser Art. Wer Schiffe beim
// vollen Namen nennt oder eines davon sucht, meint keine Gruppe.
func (c *Controller) gruppe() []map[string]any {
	satz := " " + strings.Join(inWorte(c.frage), " ") + " "
	alle := c.buch.beimNamen(c.frage)
	if len(alle) < 2 || reWelcher.MatchString(c.frage) || slices.ContainsFunc(alle, func(s map[string]any) bool {
		return strings.Contains(satz, " "+strings.Join(inWorte(textFeld(s, "name")), " ")+" ")
	}) {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(alle), c.istEigenes)
}

// ganzeGruppe ergaenzt, zu welchem Schiff der Gruppe die Antwort nichts sagt.
func (c *Controller) ganzeGruppe(text string) string {
	genannt := c.buch.beimNamen(text)
	var fehlt []map[string]any
	for _, s := range c.gruppe() {
		if !slices.ContainsFunc(genannt, func(d map[string]any) bool { return fmt.Sprint(d["id"]) == fmt.Sprint(s["id"]) }) {
			fehlt = append(fehlt, s)
		}
	}
	if len(genannt) == 0 || len(fehlt) == 0 || len(fehlt) > 3 {
		return text
	}
	return text + " " + c.berichtUeber(fehlt)
}

var reNachsatz = regexp.MustCompile(`(?i)^\W*(?:und|and|oder|or)\b`)

// fragtWeiter: „Und Autohändler 2?“ gleich nach einer Frage ist wieder eine Frage,
// auch ohne Fragezeichen und mit Tippfehler.
func (c *Controller) fragtWeiter(d *deutung) bool {
	if d.art != artBefehl || len(d.auftraege) != 1 || !reNachsatz.MatchString(c.frage) || reForderung.MatchString(c.frage) || len(strings.Fields(c.frage)) > 5 {
		return false
	}
	alle := c.erinnerungen().liste(c.cfg.BegleiterName)
	if n := len(alle); n == 0 || alle[n-1].Art != artFrage || time.Now().Sub(alle[n-1].Wann) > davorZeit {
		return false
	}
	c.frage = c.t("Was macht %s?", textFeld(d.auftraege[0].schiff, "name"))
	return true
}
