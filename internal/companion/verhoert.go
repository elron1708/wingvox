package companion

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// verhoert.go: Was die Spracherkennung aus Namen und Geraeuschen macht. In Dans
// Runde vom 29.12. wurde aus „Wayfarer“ erst „Weihfeier“, dann „Wifire“, und der
// falsche Begleiter schickte seine Haendler los.

var (
	reLautF = strings.NewReplacer("sch", "s", "ph", "f", "ck", "k", "ch", "k", "qu", "kw", "x", "ks", "v", "f", "b", "p", "d", "t", "g", "k", "c", "k", "q", "k", "z", "s", "ß", "s")
	// Diese Woerter klingen fuers Geruest wie ein Schiffsname, sind aber keiner.
	keinSchiff = map[string]bool{"wofür": true, "wovor": true}
)

// lautgeruest behaelt, was beim Verhoeren gleich bleibt: die Mitlaute und einen
// Selbstlaut am Anfang. Wayfarer, Weihfeier und Wifire haben alle „wfr“.
func lautgeruest(wort string) string {
	wort = reLautF.Replace(strings.ToLower(wort))
	var out []rune
	for i, r := range []rune(wort) {
		switch {
		case !unicode.IsLetter(r):
			continue
		case strings.ContainsRune("aeiouäöüy", r):
			if i == 0 {
				out = append(out, 'a')
			}
			continue
		case r == 'h' && i > 0:
			continue
		}
		if n := len(out); n == 0 || out[n-1] != r {
			out = append(out, r)
		}
	}
	return string(out)
}

// richtigGehoert ersetzt ein Wort, das nur wie der Name eines Schiffs klingt,
// durch diesen Namen. Es zaehlen die Schiffe aller Begleiter: Sonst haelt sich
// der falsche fuer gemeint.
func (c *Controller) richtigGehoert(satz string) string {
	if satz == "" {
		return satz
	}
	satz = c.gibStattGibt(satz)
	if meine, fremde := c.genannteSchiffe(satz); len(meine)+len(fremde) > 0 {
		return satz
	}
	if neu := c.mehrereWorteGehoert(satz); neu != "" {
		return neu
	}
	namen := map[string]string{}
	dazu := func(schiffe []map[string]any) {
		for _, s := range schiffe {
			g := grundname(textFeld(s, "name"))
			// Kurze Namen wie „Miner“ klingen wie Alltagswoerter („meiner“).
			if k := lautgeruest(g); len([]rune(g)) >= 7 && len(k) >= 3 {
				if alt, da := namen[k]; da && alt != g {
					g = "" // zwei Schiffe klingen gleich
				}
				namen[k] = g
			}
		}
	}
	dazu(c.buch.mitKennung())
	for _, k := range c.andere() {
		dazu(k.schiffe)
	}
	for _, w := range strings.Fields(satz) {
		wort := strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) })
		if len([]rune(wort)) < 5 || keinSchiff[strings.ToLower(wort)] || reBefehlswort.MatchString(wort) {
			continue
		}
		if name := namen[lautgeruest(wort)]; name != "" {
			neu := strings.Replace(satz, wort, strings.ToUpper(name[:1])+name[1:], 1)
			c.protokoll("info", c.t("Verhört: „%s“ meint das Schiff %s.", wort, name))
			return neu
		}
	}
	return satz
}

var (
	reFuellwort   = regexp.MustCompile(`(?i)^(?:ja|jo|nein|nee|ok|okay|gut|so|na|ach|och|oh|ah|äh|öh|ähm|öhm|hm+|mhm|aha|uff|puh|yes|yeah|no|well|uh|um|right|alright)$`)
	reNurBejaht   = regexp.MustCompile(`(?i)^\W*(?:ja|jo|ok|okay|gut|alles klar|yes|yeah|alright)\b`)
	reSelbstlaut  = regexp.MustCompile(`(?i)[aeiouäöüy]`)
	reWoBistDu    = regexp.MustCompile(`(?i)\bwo (?:bist|steckst|bleibst) du\b|\bwo (?:seid|steckt|bleibt) ihr\b|\bwhere are you\b`)
	frageGiltNoch = time.Minute
)

// nurGeraeusch: „Tch.“ oder „Ja, ja, ja“ in die Runde gesagt. Hat gerade jemand
// etwas gefragt, ist es eine Antwort.
func (c *Controller) nurGeraeusch(ereignis string) bool {
	if textFeld(c.chatEreignis(ereignis), "if_unclear") == "" || strings.Contains(c.frage, "?") {
		return false
	}
	worte := inWorte(c.frage)
	if len(worte) == 0 || len(worte) > 4 || c.geradeGefragt() {
		return false
	}
	for _, w := range worte {
		if !reFuellwort.MatchString(w) && reSelbstlaut.MatchString(w) || strings.IndexFunc(w, unicode.IsDigit) >= 0 {
			return false
		}
	}
	return true
}

// geradeGefragt: Einer der Begleiter hat eben eine Frage gestellt.
func (c *Controller) geradeGefragt() bool {
	c.mu.Lock()
	eigene := strings.HasSuffix(strings.TrimSpace(c.letzterSpruch), "?") && time.Since(c.letzterSpruchAm) < frageGiltNoch
	c.mu.Unlock()
	return eigene || c.crew != nil && c.crew.kurzVorher(crewFrage, frageGiltNoch, time.Now())
}

// nurZugestimmt: „Okay, der Storyteller“ enthaelt keinen Befehl. Das Modell
// wiederholt dann gern den letzten, der schon laeuft.
func (c *Controller) nurZugestimmt(d *deutung) bool {
	if d.art != artBefehl || !reNurBejaht.MatchString(c.frage) || reBefehlswort.MatchString(c.frage) || len(c.buch.genannte(c.frage)) > 0 {
		return false
	}
	for _, a := range d.auftraege {
		if !strings.Contains(c.laufend[fmt.Sprint(a.schiff["id"])], `"order":"`+a.befehl+`"`) {
			return false
		}
	}
	return len(d.auftraege) > 0
}

const (
	crewFeinde = "feinde"
	crewFrage  = "frage"

	crewAngenommen = "angenommen "
)

// kurzVorher: Hat irgendein Begleiter das in dieser Zeit schon gesagt?
func (crew *Crew) kurzVorher(was string, dauer time.Duration, jetzt time.Time) bool {
	crew.mu.Lock()
	defer crew.mu.Unlock()
	e, da := crew.erzaehlt[was]
	return da && jetzt.Sub(e.wann) < dauer
}

func (crew *Crew) merke(was, wer string, jetzt time.Time) {
	crew.mu.Lock()
	crew.erzaehlt[was] = erzaehlung{wer, jetzt}
	crew.mu.Unlock()
}

var reNochMinuten = regexp.MustCompile(`\d+ (?:Minuten|minutes)\b`)

// nummerNach liefert die Nummer, die im Text hinter dem Rufnamen steht.
func nummerNach(text, rufname string) string {
	text = reZuFuss.ReplaceAllStringFunc(text, func(w string) string { return zahlworte[strings.ToLower(w)] })
	worte := inWorte(aufgezaehlt(text))
	for i := 1; i < len(worte); i++ {
		// Groessere Zahlen sind Mengen: „Miner 500 Eis“.
		if worte[i-1] == rufname && len(worte[i]) <= 2 && strings.Trim(worte[i], "0123456789") == "" {
			return worte[i]
		}
	}
	return ""
}

// andereNummer: Der Text nennt ein Schiff mit demselben Rufnamen, aber einer
// anderen Nummer. Traegt das Schiff selbst keine, zaehlt der Rufname.
func andereNummer(text, name, rufname string) bool {
	gesagt := nummerNach(text, rufname)
	eigene := nummerNach(name, rufname)
	return gesagt != "" && eigene != "" && !strings.Contains(" "+strings.Join(inWorte(aufgezaehlt(text)), " ")+" ", " "+rufname+" "+eigene+" ") && gesagt != eigene
}

// unbekannteNummer: „Miner 2“, wenn alle zusammen nur Miner 1 fuehren.
func (c *Controller) unbekannteNummer(satz string) string {
	schiffe := c.buch.mitKennung()
	for _, k := range c.andere() {
		schiffe = append(schiffe, k.schiffe...)
	}
	for _, s := range schiffe {
		g := grundname(textFeld(s, "name"))
		if g != "" && !c.istEigenes(s) && andereNummer(satz, textFeld(s, "name"), g) {
			return strings.ToUpper(g[:1]) + g[1:] + " " + nummerNach(satz, g)
		}
	}
	return ""
}

// mehrereWorteGehoert findet Namen aus mehreren Woertern: „Bleck Pörl“ meint die
// „Black Pearl“. Jedes Wort muss klingen wie das im Namen.
func (c *Controller) mehrereWorteGehoert(satz string) string {
	schiffe := c.buch.mitKennung()
	for _, k := range c.andere() {
		schiffe = append(schiffe, k.schiffe...)
	}
	worte := strings.Fields(satz)
	treffer, von, bis := "", 0, 0
	for _, s := range schiffe {
		name := strings.Fields(textFeld(s, "name"))
		laute := 0
		for _, w := range name {
			laute += len(lautgeruest(w))
		}
		if len(name) < 2 || laute < 5 || c.istEigenes(s) || strings.IndexFunc(textFeld(s, "name"), unicode.IsDigit) >= 0 {
			continue
		}
		for i := 0; i+len(name) <= len(worte); i++ {
			passt := true
			for j, w := range name {
				if k := lautgeruest(w); k == "" || k != lautgeruest(worte[i+j]) {
					passt = false
					break
				}
			}
			if !passt {
				continue
			}
			if treffer != "" && treffer != textFeld(s, "name") {
				return "" // zwei Schiffe klingen gleich
			}
			treffer, von, bis = textFeld(s, "name"), i, i+len(name)
		}
	}
	if treffer == "" {
		return ""
	}
	gehoert := strings.Join(worte[von:bis], " ")
	if strings.TrimRight(gehoert, ".,;:!?") == treffer {
		return "" // so heisst es ja
	}
	rest := gehoert[len(strings.TrimRight(gehoert, ".,;:!?")):]
	c.protokoll("info", c.t("Verhört: „%s“ meint das Schiff %s.", strings.TrimRight(gehoert, ".,;:!?"), treffer))
	return strings.Join(append(append(append([]string{}, worte[:von]...), treffer+rest), worte[bis:]...), " ")
}

var (
	reGibtMir = regexp.MustCompile(`(?i)^((?:(\p{L}[\p{L}\d]*),? )?)gibt (mir|uns)\b`)
	reGleit   = regexp.MustCompile(`(?i)\bgleitschutz\b`)
)

// gibStattGibt: Aus „Nova, gib mir Geleitschutz“ macht die Spracherkennung „Nova
// gibt mir Gleitschutz“, und das klingt nach einer Feststellung.
func (c *Controller) gibStattGibt(satz string) string {
	if m := reGibtMir.FindStringSubmatch(satz); m != nil && !strings.Contains(satz, "?") {
		if m[2] == "" || strings.EqualFold(m[2], c.cfg.BegleiterName) {
			satz = m[1] + "gib " + strings.TrimPrefix(satz[len(m[1]):], satz[len(m[1]):len(m[1])+5])
		}
	}
	return reGleit.ReplaceAllString(satz, "Geleitschutz")
}
