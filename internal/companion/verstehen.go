package companion

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Verstehen fuer lokale Modelle: Wen meint der Spieler? Grosse Modelle loesen
// „sie“, „der Jäger“, „alle außer Kestrel“ oder einen verschriebenen Namen von
// selbst auf. Kleinen Modellen nimmt das Programm diese Schritte ab.

var (
	// reAlleSchiffe: „alle Container“ oder „alle Piraten“ sind keine Schiffe des Spielers.
	reAlleSchiffe = regexp.MustCompile(`(?i)\b(?:alle\s+(?:(?:meine|unsere|eure|zwei|drei|vier|fünf|sechs|sieben|acht|\d+)\s+){0,2}(?:(?:raum)?schiffe?n?|mann|au(?:ß|ss)er|bis auf|sollen|mir|zu mir|zurück|sofort|anhalten|stopp|halt)\b|(?:die )?(?:ganze|gesamte) flotte|all (?:(?:my|our) )?ships|all of you|everyone|everybody|the whole fleet)`)
	reAusnahme    = regexp.MustCompile(`(?i)\b(?:au(?:ß|ss)er|bis auf|nur nicht|except(?: for)?|but not)\b`)

	reFuerwort = regexp.MustCompile(`(?i)\b(?:sie|ihn|ihm|ihr|es|er|her|him|it|she|he)\b`)
	reAngriff  = regexp.MustCompile(`(?i)greif|angr|attack|zerstör|destroy|schie(?:ß|ss)|shoot|abschu`)

	// reVerbot mit den Wendungen, die nur nach einem Verbot klingen.
	reVerbot     = regexp.MustCompile(`(?i)\b(?:nicht|nie|niemals|auf keinen fall|don't|do not|never|must not|in ruhe|bloß keine?[nmrs]?|(?:keiner|niemand|nobody|no one) (?:greift|schießt|feuert|attacks|shoots|fires)|leave (?:\w+ ){1,3}alone)\b`)
	reKeinVerbot = regexp.MustCompile(`(?i)vergiss nicht|nicht (?:entkommen|entwischen)|escape|get away|(?:geht|gehen|funktionier\w*|läuft|laufen|klappt) nicht|(?:doesn't|don't|does not|do not) work|zöger|sondern|stattdessen|lieber|nicht nur|don't forget|hesitate|instead|\bbut\b|\baber\b`)
	reBedingung  = regexp.MustCompile(`(?i)(?:^|[,.;!]\s*)\W*(?:und )?(?:wenn|falls|sobald|if|when|as soon as|once)\b|\b(?:sofern|falls|sobald)\b`)
	reSchaden    = regexp.MustCompile(`(?i)beschädig|kaputt|schaden|hülle|heil|damage|broken|hull|intact`)
	reSonst      = regexp.MustCompile(`(?i)\b(?:sonst|ansonsten|andernfalls|otherwise|or else|if not)\b`)
	reAnhalten   = regexp.MustCompile(`(?i)stop|hold|halt|idle|wait|stay|cancel|cease|retreat|break`)
	reMerken     = regexp.MustCompile(`(?i)\bmerk(?:e|t)? (?:dir|euch)\b|\bvergiss nicht\b|\bdenk(?:t)? daran\b|\bremember\b|\bdon't forget\b|\bkeep in mind\b`)
	reGeldfrage  = regexp.MustCompile(`(?i)reicht|leisten|kostet|kosten|genug|geld|credits|afford|enough|cost|money`)
	reBetrag     = regexp.MustCompile(`(?i)(\d{1,3}(?:[.,'\s]\d{3})+|\d+(?:[.,]\d+)?)\s*(k\b|tausend|thousand|mio\b|millionen?|million)?`)
	schiffsarten = []struct {
		wort   string // wie der Spieler es nennt
		klasse *regexp.Regexp
	}{
		{`jäger|fighter`, regexp.MustCompile(`(?i)fighter|jäger|interceptor`)},
		{`miner|bergbauschiff|schürfer|mining ship`, regexp.MustCompile(`(?i)min(?:er|ing)|bergbau|schürf`)},
		{`frachter|transporter|freighter|hauler`, regexp.MustCompile(`(?i)freight|haul|cargo|transport|fracht`)},
		{`späher|aufklärer|scout`, regexp.MustCompile(`(?i)scout|explor|späh|aufkl`)},
	}
	// reSchiffsart: Nur wer angesprochen oder losgeschickt wird, ist ein eigenes
	// Schiff. „Greif den Jäger an“ meint einen Feind.
	reSchiffsart = func() []*regexp.Regexp {
		var out []*regexp.Regexp
		for _, a := range schiffsarten {
			out = append(out, regexp.MustCompile(`(?i)(?:^\W*|\b(?:der|unser|mein|the|our|my|schicke?|lass|sende|send|let)\s+(?:(?:den|unseren|meinen|the|our|my)\s+)?)(?:`+a.wort+`)\b`))
		}
		return out
	}()
)

// abstand zaehlt die Tippfehler zwischen zwei Woertern (Vertauschen zaehlt einmal).
func abstand(a, b string) int {
	x, y := []rune(a), []rune(b)
	d := make([][]int, len(x)+1)
	for i := range d {
		d[i] = make([]int, len(y)+1)
		d[i][0] = i
	}
	for j := range y {
		d[0][j+1] = j + 1
	}
	for i := 1; i <= len(x); i++ {
		for j := 1; j <= len(y); j++ {
			k := 1
			if x[i-1] == y[j-1] {
				k = 0
			}
			d[i][j] = min(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+k)
			if i > 1 && j > 1 && x[i-1] == y[j-2] && x[i-2] == y[j-1] {
				d[i][j] = min(d[i][j], d[i-2][j-2]+1)
			}
		}
	}
	return d[len(x)][len(y)]
}

func inWorte(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return strings.ContainsRune(" \t\n.,;:!?\"„“”'()", r)
	})
}

// verschrieben findet einen Schiffsnamen trotz Tippfehler: „Kestrell“, „Magpei“.
func verschrieben(worte []string, name string) bool {
	if len([]rune(name)) < 5 || strings.Contains(name, " ") {
		return false
	}
	erlaubt := 1
	if len([]rune(name)) >= 7 {
		erlaubt = 2
	}
	for _, w := range worte {
		if len(w) > 3 && w[0] == name[0] && !reBefehlswort.MatchString(w) && abstand(w, name) <= erlaubt {
			return true
		}
	}
	return false
}

func nachKennung(schiffe []map[string]any) []map[string]any {
	sort.Slice(schiffe, func(i, j int) bool { return fmt.Sprint(schiffe[i]["id"]) < fmt.Sprint(schiffe[j]["id"]) })
	return schiffe
}

// genannte liefert die eigenen Schiffe, von denen der Text spricht: beim Namen,
// auch verschrieben, nach ihrer Art oder als „alle“, abzueglich der Ausnahmen.
func (b *bordbuch) genannte(text string) []map[string]any {
	if reAlleSchiffe.MatchString(text) {
		ohne := map[string]bool{}
		if i := reAusnahme.FindStringIndex(text); i != nil {
			weg := b.beimNamen(text[i[1]:])
			if len(weg) == 0 {
				weg = b.ausDerGruppe(text[i[1]:]) // „alle außer den Händlern“
			}
			for _, s := range weg {
				ohne[fmt.Sprint(s["id"])] = true
			}
		}
		var out []map[string]any
		for _, s := range b.schiffe {
			if s["id"] != nil && !ohne[fmt.Sprint(s["id"])] {
				out = append(out, s)
			}
		}
		return nachKennung(out)
	}
	return b.beimNamen(text)
}

// schiffsworte schreibt einen Namen so, wie inWorte einen Satz zerlegt. Sonst fand
// niemand ein Schiff, das „Matrix (ex-AXM)“ heisst (Meldung 13 auf GitHub).
func schiffsworte(name string) string { return strings.Join(inWorte(name), " ") }

var reKlammer = regexp.MustCompile(`\s*\([^)]*\)`)

func ohneKlammer(name string) string { return strings.TrimSpace(reKlammer.ReplaceAllString(name, "")) }

func (b *bordbuch) beimNamen(text string) []map[string]any {
	// Die Spracherkennung schreibt „Autohändler zwei“.
	text = reZuFuss.ReplaceAllStringFunc(text, func(w string) string { return zahlworte[strings.ToLower(w)] })
	text = aufgezaehlt(text)
	worte := inWorte(text)
	satz := " " + strings.Join(worte, " ") + " "
	var genau, aehnlich []map[string]any
	for _, s := range b.schiffe {
		n := schiffsworte(textFeld(s, "name"))
		if n == "" || s["id"] == nil {
			continue
		}
		if kurz := schiffsworte(ohneKlammer(textFeld(s, "name"))); strings.Contains(satz, " "+n+" ") || kurz != "" && strings.Contains(satz, " "+kurz+" ") {
			genau = append(genau, s)
		} else if verschrieben(worte, n) {
			aehnlich = append(aehnlich, s)
		}
	}
	// Heissen zwei Schiffe fast gleich, gilt nur der genaue Name.
	if len(genau) == 0 && len(aehnlich) == 1 {
		return aehnlich
	}
	if len(genau) > 0 {
		// „Magpie 1 und Autohändler 1“: Das eine Schiff heisst genau so, das
		// andere „DU Magpie 1“. Beide sind gemeint.
		da := map[string]bool{}
		for _, s := range genau {
			da[fmt.Sprint(s["id"])] = true
			satz = strings.ReplaceAll(satz, " "+schiffsworte(textFeld(s, "name"))+" ", " ")
			satz = strings.ReplaceAll(satz, " "+schiffsworte(ohneKlammer(textFeld(s, "name")))+" ", " ")
		}
		for _, s := range b.beimRufnamen(satz) {
			if !da[fmt.Sprint(s["id"])] {
				genau = append(genau, s)
			}
		}
		return nachKennung(genau)
	}
	if s := b.beimRufnamen(text); len(s) > 0 {
		return s
	}
	for i, re := range reSchiffsart {
		if !re.MatchString(text) {
			continue
		}
		var passend []map[string]any
		for _, s := range b.schiffe {
			if k, _ := s["class"].(string); s["id"] != nil && schiffsarten[i].klasse.MatchString(k) {
				passend = append(passend, s)
			}
		}
		if len(passend) == 1 {
			return passend
		}
	}
	return nil
}

// ziele sind die Schiffe, die der Spieler gerade meint. Nennt er keines, sagt
// aber „schick sie zur Reparatur“, ist es das zuletzt besprochene.
func (c *Controller) ziele() []map[string]any {
	if c.deut != nil && c.deut.art == artBefehl {
		return c.deut.schiffe()
	}
	if s := c.buch.genannte(c.frage); len(s) > 0 {
		return s
	}
	if c.deut != nil && c.deut.art == artFrage && !reSchiffe.MatchString(c.frage) { // „meine Schiffe“ sind alle
		if s := c.buch.beimNamen(c.deut.sinn); len(s) > 0 {
			return s // „Karl“ hat das Modell als „Karl der Käfer“ erkannt
		}
	}
	if s := c.eben(time.Now()); len(s) > 0 && !reAngriff.MatchString(c.frage) {
		return s
	}
	if c.besprochen == "" || !reFuerwort.MatchString(c.frage) || reAngriff.MatchString(c.frage) {
		return nil
	}
	for _, s := range c.buch.schiffe {
		if fmt.Sprint(s["id"]) == c.besprochen {
			return []map[string]any{s}
		}
	}
	return nil
}

// merkeGespraech haelt fest, worum es ging: das besprochene Schiff und alles,
// was sich die Crew merken soll. Der Verlauf selbst wird laufend gekuerzt.
func (c *Controller) merkeGespraech(antwort string) {
	c.merkeGesagtes(antwort, time.Now())
	if s := c.buch.genannte(c.frage); len(s) == 1 {
		c.besprochen, c.besprochenAm = fmt.Sprint(s[0]["id"]), time.Now()
	} else if len(s) > 1 {
		c.besprochen = ""
	}
	if reMerken.MatchString(c.frage) && !istFrage(c.frage) {
		c.buch.notizen = append(c.buch.notizen, KuerzeText(strings.TrimSpace(c.frage), 160))
		if len(c.buch.notizen) > 6 {
			c.buch.notizen = c.buch.notizen[len(c.buch.notizen)-6:]
		}
	}
}

// nurVerbot: Der Spieler untersagt etwas und verlangt nichts anderes.
func nurVerbot(frage string) bool {
	return reVerbot.MatchString(frage) && reBefehlswort.MatchString(frage) && !reKeinVerbot.MatchString(frage) && !reBedingung.MatchString(frage) && !istFrage(frage)
}

// wennSonst: „Wenn sie beschädigt ist, …, sonst …“ verlangt immer einen Befehl.
func (c *Controller) wennSonst() bool {
	return reBedingung.MatchString(c.frage) && reSonst.MatchString(c.frage) && reBefehlswort.MatchString(c.frage) && !istFrage(c.frage) && len(c.ziele()) > 0
}

// betrag liest „60000“, „60.000“, „60k“ oder „1,5 Millionen“.
func betrag(text string) (float64, bool) {
	groesste := 0.0
	for _, m := range reBetrag.FindAllStringSubmatch(text, -1) {
		z := m[1]
		if regexp.MustCompile(`^\d{1,3}(?:[.,'\s]\d{3})+$`).MatchString(z) {
			z = regexp.MustCompile(`\D`).ReplaceAllString(z, "")
		}
		n, err := strconv.ParseFloat(strings.Replace(z, ",", ".", 1), 64)
		if err != nil {
			continue
		}
		switch e := strings.ToLower(m[2]); {
		case e == "k" || e == "tausend" || e == "thousand":
			n *= 1e3
		case strings.HasPrefix(e, "mi"):
			n *= 1e6
		}
		groesste = max(groesste, n)
	}
	return groesste, groesste >= 100
}

// rechnung nimmt dem Modell das Kopfrechnen bei „Reicht unser Geld für …?“ ab.
func (c *Controller) rechnung() string {
	preis, ok := betrag(c.frage)
	if !ok || c.buch.geld <= 0 || !istFrage(c.frage) || !reGeldfrage.MatchString(c.frage) {
		return ""
	}
	if rest := c.buch.geld - preis; rest < 0 {
		return "\n" + c.t("Ausgerechnet: Ihr habt %.0f Credits, der Preis ist %.0f. Das reicht nicht, es fehlen %.0f.", c.buch.geld, preis, math.Abs(rest))
	} else {
		return "\n" + c.t("Ausgerechnet: Ihr habt %.0f Credits, der Preis ist %.0f. Das reicht, danach bleiben %.0f.", c.buch.geld, preis, rest)
	}
}

// schadensstand beantwortet „Wenn Kestrel beschädigt ist, …“ aus den Daten.
func (c *Controller) schadensstand() string {
	if !reSchaden.MatchString(c.frage) {
		return ""
	}
	return c.schiffsstand()
}

var reBefinden = regexp.MustCompile(`(?i)wie geht|wie steht|zustand|status|how(?:'s| is| are)`)

// befinden: „Wie geht es Kestrel?“ Der Stand gehoert direkt an die Frage, in
// der langen Schiffsliste uebersieht ihn ein kleines Modell.
func (c *Controller) befinden() string {
	if !reBefinden.MatchString(c.frage) {
		return ""
	}
	return c.schiffsstand()
}

// ungenannt nennt ein eigenes Schiff, das der Befehl trifft, obwohl der Spieler
// zwei oder mehr andere genannt hat. (Bei einem einzigen hilft richtigesSchiff.)
func (c *Controller) ungenannt(args map[string]any) string {
	gemeint := c.ziele()
	if len(gemeint) < 2 || !c.istBefehl() {
		return ""
	}
	for _, s := range gemeint {
		if fmt.Sprint(s["id"]) == fmt.Sprint(args["ship"]) {
			return ""
		}
	}
	for _, s := range c.buch.schiffe {
		if s["id"] != nil && fmt.Sprint(s["id"]) == fmt.Sprint(args["ship"]) {
			return fmt.Sprint(s["name"])
		}
	}
	return ""
}

func (c *Controller) schiffsstand() string {
	text := ""
	for _, s := range c.ziele() {
		h, ok := s["hull"].(float64)
		switch {
		case ok && s["zustand"] != nil:
			text += "\n" + c.t("Stand jetzt: %v ist beschädigt, nur noch %.0f Prozent Hülle.", s["name"], h)
		case ok:
			text += "\n" + c.t("Stand jetzt: %v ist unbeschädigt.", s["name"])
		}
	}
	return text
}

// reSchiffsreihe: „Autohändler 1 und 2“ nennt zwei Schiffe, den Namen aber nur einmal.
var (
	reSchiffsreihe  = regexp.MustCompile(`(?i)([\p{L}-]+) (\d{1,3})((?:\s*(?:,|und|and|&|plus)\s*\d{1,3}\b)+)`)
	reSchiffsnummer = regexp.MustCompile(`\d+`)
)

func aufgezaehlt(text string) string {
	return reSchiffsreihe.ReplaceAllStringFunc(text, func(w string) string {
		t := reSchiffsreihe.FindStringSubmatch(w)
		aus := t[1] + " " + t[2]
		for _, z := range reSchiffsnummer.FindAllString(t[3], -1) {
			aus += " und " + t[1] + " " + z
		}
		return aus
	})
}
