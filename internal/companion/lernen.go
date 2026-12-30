package companion

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Lernen aus Korrekturen: Sagt der Spieler nach einem falsch verstandenen Satz
// „Nein, die sollen handeln“, merkt sich Wingvox, was der erste Satz heissen
// sollte. Das Modell selbst lernt nichts, es bekommt den gemerkten Satz beim
// naechsten Mal als Hinweis. Alles bleibt in einer Datei neben der config.json.

const (
	gelerntDatei  = "gelernt.json"
	maxGelernt    = 60
	korrekturZeit = 2 * time.Minute
	fastGleich    = 0.8 // ab hier gilt das Gelernte, auch gegen das Modell
	aehnlichGenug = 0.6 // ab hier bekommt das Modell es als Hinweis
)

type gelerntes struct {
	Satz   string `json:"satz"`
	Art    string `json:"art"`
	Befehl string `json:"befehl,omitempty"`
	Thema  string `json:"thema,omitempty"`
}

func (g gelerntes) gleicherSinn(h gelerntes) bool {
	return g.Art == h.Art && g.Befehl == h.Befehl && g.Thema == h.Thema
}

type lernstand struct {
	geladen bool
	liste   []gelerntes
	satz    string // zuletzt verstandener Satz, auf den sich eine Korrektur bezieht
	gemeint gelerntes
	gehoert int // Saetze des Spielers bisher
	nr      int // der wievielte davon satz war: Nur der direkt davor ist gemeint
	wann    time.Time
}

var (
	reKorrektur = regexp.MustCompile(`(?i)^\W*(?:(?:nein|nee|nö|ne|falsch|quatsch|das war falsch|das ist falsch|falsch verstanden|nicht das|das mein\w* ich nicht|ich mein\w*|du hast mich falsch verstanden|no[,.!]|nope|wrong|not that|i mean\w*|that's wrong)(?:[\s,.!:–-]+|$))+`)
	reIchMeine  = regexp.MustCompile(`(?i)\bich mein|\bi mean`)
	// Wer es sich anders ueberlegt, korrigiert nicht.
	reUmentschieden = regexp.MustCompile(`(?i)\b(?:doch|lieber|stattdessen|jetzt|erst\s?mal|warte|vorher|danach|noch|instead|rather|now|first)\b`)
	reVergiss       = regexp.MustCompile(`(?i)\b(?:vergiss|verlern\w*|lösch\w*|forget|unlearn)\b.*\b(?:gelernt\w*|gemerkt\w*|learned|learnt)\b`)
	reVerneint      = regexp.MustCompile(`(?i)\b(?:nicht|nichts|kein\w*|nie|bloß|don't|not|never|no)\b`)
)

func (c *Controller) gelerntPfad() string {
	return filepath.Join(filepath.Dir(c.konfigurationspfad()), gelerntDatei)
}

func (c *Controller) ladeGelerntes() {
	if c.lern.geladen {
		return
	}
	c.lern.geladen = true
	daten, err := os.ReadFile(c.gelerntPfad())
	if err != nil {
		return
	}
	var liste []gelerntes
	if json.Unmarshal(daten, &liste) != nil {
		return
	}
	for _, g := range liste {
		if g.Satz != "" && (g.Art == artBefehl && ohneRueckfrage(g.Befehl) || g.Art == artFrage && g.Thema != "") {
			c.lern.liste = append(c.lern.liste, g)
		}
	}
}

func (c *Controller) speichereGelerntes() {
	pfad := c.gelerntPfad()
	if len(c.lern.liste) == 0 {
		_ = os.Remove(pfad)
		return
	}
	daten, err := json.MarshalIndent(c.lern.liste, "", "  ")
	if err == nil {
		err = os.WriteFile(pfad+".tmp", daten, 0o600)
	}
	if err == nil {
		err = os.Rename(pfad+".tmp", pfad)
	}
	if err != nil {
		c.protokoll("warn", c.t("Gelerntes ließ sich nicht speichern: %v", err))
	}
}

// lernWorte sind die Wortstaemme eines Satzes ohne Schiffsnamen und Fuellwoerter:
// „Schick Magpie los“ und „Schick Karl los“ sollen dasselbe heissen.
func (c *Controller) lernWorte(satz string) map[string]bool {
	satz = strings.ToLower(satz)
	for _, s := range c.buch.schiffe {
		if n := strings.ToLower(textFeld(s, "name")); n != "" {
			satz = strings.ReplaceAll(satz, n, " schiffsname ")
		}
	}
	out := map[string]bool{}
	for _, w := range inWorte(satz) {
		if r := []rune(w); len(r) > 5 {
			w = string(r[:len(r)-1]) // Haendler und Haendlern
		}
		out[w] = true
	}
	delete(out, "bitte")
	delete(out, "mal")
	return out
}

func (c *Controller) aehnlich(a, b string) float64 {
	if istFrage(a) != istFrage(b) || reVerneint.MatchString(a) != reVerneint.MatchString(b) {
		return 0
	}
	x, y := c.lernWorte(a), c.lernWorte(b)
	gleich := 0
	for w := range x {
		if y[w] {
			gleich++
		}
	}
	if alle := len(x) + len(y) - gleich; alle > 0 {
		return float64(gleich) / float64(alle)
	}
	return 0
}

// gelerntZu liefert den aehnlichsten gemerkten Satz.
func (c *Controller) gelerntZu(satz string) (bester gelerntes, note float64) {
	c.ladeGelerntes()
	for _, g := range c.lern.liste {
		if n := c.aehnlich(g.Satz, satz); n >= aehnlichGenug && n > note {
			bester, note = g, n
		}
	}
	return bester, note
}

func (c *Controller) lernHinweis(satz string) string {
	g, note := c.gelerntZu(satz)
	if note == 0 {
		return ""
	}
	sinn := g.Befehl
	if g.Art == artFrage {
		sinn = artFrage + " " + g.Thema
	}
	return c.t("Von diesem Spieler gelernt: Mit „%s“ meint er %s.", g.Satz, sinn) + "\n"
}

// wendeGelerntesAn setzt sich bei fast gleichem Satz gegen das Modell durch.
func (c *Controller) wendeGelerntesAn(d *deutung) *deutung {
	g, note := c.gelerntZu(c.frage)
	if note < fastGleich {
		return d
	}
	if d == nil {
		d = &deutung{}
	}
	if g.Art == artFrage {
		if d.art != artFrage || d.thema != g.Thema {
			return &deutung{sinn: d.sinn, art: artFrage, thema: g.Thema}
		}
		return d
	}
	if len(d.auftraege) > 0 && !d.einBefehl() {
		return d // zwei Befehle in einem Satz: Das Modell weiss mehr
	}
	schiffe := d.schiffe()
	if len(schiffe) == 0 {
		schiffe = c.buch.genannte(c.frage)
	}
	if len(schiffe) == 0 {
		schiffe = c.gefuehrteListe()
	}
	neu := &deutung{sinn: d.sinn, art: artBefehl}
	for _, s := range schiffe {
		if !c.istEigenes(s) {
			neu.auftraege = append(neu.auftraege, auftrag{schiff: s, befehl: g.Befehl})
		}
	}
	if len(neu.auftraege) == 0 {
		return nil // das Modell mit Werkzeugen sieht es sich an
	}
	return neu
}

// ohneRueckfrage: Befehle, die auch ohne Ort und Ware klar sind.
func ohneRueckfrage(befehl string) bool {
	switch befehl {
	case "follow", "protect", "patrol", "collect", "auto_salvage":
		return true
	}
	return ohneZiel[befehl]
}

// ohneKorrekturwort: Von „Das meinte ich nicht, ihr sollt abhauen“ bleibt der Teil,
// der den Befehl nennt. Sonst liest sich das „nicht“ wie ein Verbot.
func ohneKorrekturwort(satz string) string {
	kopf := reKorrektur.FindString(satz)
	rest := strings.TrimSpace(satz[len(kopf):])
	if kopf == "" || len(strings.Fields(rest)) < 2 || !strings.ContainsAny(strings.TrimSpace(kopf), ",.!:") && !reIchMeine.MatchString(kopf) {
		return satz
	}
	return rest
}

func lernbar(d *deutung) (g gelerntes, ok bool) {
	switch {
	case d.art == artFrage && d.thema != "" && d.thema != "other":
		return gelerntes{Art: artFrage, Thema: d.thema}, true
	case d.art == artBefehl && d.einBefehl() && ohneRueckfrage(d.auftraege[0].befehl):
		return gelerntes{Art: artBefehl, Befehl: d.auftraege[0].befehl}, true
	}
	return gelerntes{}, false
}

// lerneAusKorrektur merkt sich nach „Nein, …“, was der Satz davor heissen sollte.
func (c *Controller) lerneAusKorrektur(d *deutung, jetzt time.Time) {
	l := &c.lern
	neu, klar := lernbar(d)
	korrektur := reKorrektur.MatchString(c.frage)
	if korrektur && l.satz != "" && l.gehoert == l.nr+1 && jetzt.Sub(l.wann) <= korrekturZeit {
		rest := reKorrektur.ReplaceAllString(c.frage, "")
		if !klar || len(strings.Fields(rest)) < 2 {
			l.wann, l.nr = jetzt, l.gehoert // „Nein, falsch.“ Die Erklaerung kommt noch.
			return
		}
		if !reUmentschieden.MatchString(rest) && !neu.gleicherSinn(l.gemeint) {
			c.merkeGelerntes(l.satz, neu)
		}
		l.satz = ""
		return
	}
	l.satz, l.gemeint, l.wann, l.nr = "", gelerntes{}, jetzt, l.gehoert
	if n := len(inWorte(c.frage)); !korrektur && n >= 2 && n <= 25 {
		l.satz = KuerzeText(strings.TrimSpace(c.frage), 200)
		l.gemeint = gelerntes{Art: d.art, Thema: d.thema}
		if klar {
			l.gemeint = neu
		} else if d.art == artBefehl {
			l.gemeint.Thema = ""
		}
	}
}

func (c *Controller) merkeGelerntes(satz string, neu gelerntes) {
	c.ladeGelerntes()
	neu.Satz = satz
	widerspruch := false
	c.lern.liste = slices.DeleteFunc(c.lern.liste, func(g gelerntes) bool {
		if c.aehnlich(g.Satz, satz) < fastGleich {
			return false
		}
		widerspruch = widerspruch || !g.gleicherSinn(neu)
		return true
	})
	if widerspruch {
		// Einmal so, einmal so gemeint: Dann lieber gar nichts festlegen.
		c.protokoll("info", c.t("Gelerntes wieder verworfen, weil es diesmal anders gemeint war: „%s“", satz))
	} else {
		c.lern.liste = append(c.lern.liste, neu)
		if n := len(c.lern.liste); n > maxGelernt {
			c.lern.liste = slices.Delete(c.lern.liste, 0, n-maxGelernt)
		}
		c.protokoll("info", c.t("Gelernt: „%s“ heißt bei dir ab jetzt: %s", satz, strings.TrimSpace(neu.Befehl+neu.Thema)))
	}
	c.speichereGelerntes()
}

// vergissGelerntes: „Vergiss, was du gelernt hast.“
func (c *Controller) vergissGelerntes() (antwort string, gemeint bool) {
	if !reVergiss.MatchString(c.frage) || strings.Contains(c.frage, "?") {
		return "", false
	}
	c.ladeGelerntes()
	n := len(c.lern.liste)
	c.lern = lernstand{geladen: true, gehoert: c.lern.gehoert}
	c.speichereGelerntes()
	if n == 0 {
		return c.t("Ich hatte mir noch keine Korrektur von dir gemerkt."), true
	}
	return c.t("Erledigt, ich habe alles vergessen, was ich aus deinen Korrekturen gelernt hatte."), true
}
