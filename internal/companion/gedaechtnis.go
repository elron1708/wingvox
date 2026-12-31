package companion

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Gedaechtnis der lokalen KI. Ein kleines Modell schreibt alte Saetze ab, wenn
// es den ganzen Verlauf bekommt. Darum merkt sich Wingvox das Gesagte in einer
// Datei neben der config.json und legt dem Modell nur bei, was zum aktuellen
// Satz passt, als Notiz und nicht als Gespraech.

const (
	gedaechtnisDatei = "gedaechtnis.json"
	maxErinnerungen  = 300 // je Begleiter
	maxBeigelegt     = 4
	davorZeit        = 10 * time.Minute
)

type erinnerung struct {
	Wann    time.Time `json:"wann"`
	Satz    string    `json:"satz"`
	Art     string    `json:"art"` // artBefehl, artFrage oder artPlausch
	Antwort string    `json:"antwort,omitempty"`
	sinn    string    // Kurzform des Verstandenen, nur fuer das laufende Gespraech
}

// gedaechtnis teilen sich alle Begleiter einer Crew.
type gedaechtnis struct {
	mu   sync.Mutex
	pfad string // leer: nur im Speicher
	crew map[string][]erinnerung
}

var (
	gedaechtnisse   = map[string]*gedaechtnis{}
	gedaechtnisseMu sync.Mutex
)

func gedaechtnisBei(configPfad string) *gedaechtnis {
	if strings.TrimSpace(configPfad) == "" {
		return &gedaechtnis{crew: map[string][]erinnerung{}}
	}
	pfad := filepath.Join(filepath.Dir(configPfad), gedaechtnisDatei)
	gedaechtnisseMu.Lock()
	defer gedaechtnisseMu.Unlock()
	if g := gedaechtnisse[pfad]; g != nil {
		return g
	}
	g := &gedaechtnis{pfad: pfad}
	if daten, err := os.ReadFile(pfad); err == nil {
		_ = json.Unmarshal(daten, &g.crew) // eine kaputte Datei heisst: von vorn
	}
	if g.crew == nil {
		g.crew = map[string][]erinnerung{}
	}
	gedaechtnisse[pfad] = g
	return g
}

// VergissGespraeche loescht das Gedaechtnis der ganzen Crew.
func VergissGespraeche(configPfad string) error { return gedaechtnisBei(configPfad).leere("") }

func (g *gedaechtnis) liste(name string) []erinnerung {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.crew[name])
}

func (g *gedaechtnis) merke(name string, e erinnerung) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	liste := g.crew[name]
	if e.Art == artPlausch {
		// Wer dasselbe noch einmal erzaehlt, meint den neuen Stand.
		liste = slices.DeleteFunc(liste, func(a erinnerung) bool { return strings.EqualFold(a.Satz, e.Satz) })
	}
	liste = append(liste, e)
	for len(liste) > maxErinnerungen {
		// Alte Befehle und Fragen sind schneller ueberholt als das, was er erzaehlt.
		i := max(slices.IndexFunc(liste, func(a erinnerung) bool { return a.Art != artPlausch }), 0)
		liste = slices.Delete(liste, i, i+1)
	}
	g.crew[name] = liste
	return g.speichere()
}

// leere vergisst einen Begleiter, ohne Namen die ganze Crew.
func (g *gedaechtnis) leere(name string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if delete(g.crew, name); name == "" {
		clear(g.crew)
	}
	return g.speichere()
}

func (g *gedaechtnis) speichere() error {
	if g.pfad == "" {
		return nil
	}
	if len(g.crew) == 0 {
		if err := os.Remove(g.pfad); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	daten, err := json.Marshal(g.crew)
	if err == nil {
		err = os.WriteFile(g.pfad+".tmp", daten, 0o600)
	}
	if err == nil {
		err = os.Rename(g.pfad+".tmp", g.pfad)
	}
	return err
}

func (c *Controller) erinnerungen() *gedaechtnis {
	if c.merkliste == nil {
		c.mu.Lock()
		pfad := c.configPfad
		c.mu.Unlock()
		c.merkliste = gedaechtnisBei(pfad)
	}
	return c.merkliste
}

var (
	// Danach will er wissen, was er selbst oder die Crew frueher gesagt hat.
	reFrueherGesagt = regexp.MustCompile(`(?i)\b(?:hab\w*|hatte\w*)\b.*\b(?:gesagt|erzählt|erwähnt|versprochen|befohlen|aufgetragen)\b|\bwas (?:war|ist) (?:nochmal|noch mal|noch ?gleich) mein|\bworüber (?:haben|hatten) wir\b|\bdid i (?:say|tell|mention|ask)\b|\bi (?:said|told you|mentioned)\b.*\?|\bwhat were we talking\b`)
	reWeisstDuNoch  = regexp.MustCompile(`(?i)\b(?:mag|mochte|liebe|hasse|will|wollte) ich\b|\blieblings\w*|\bmy favou?rite\b|\b(?:weißt|weisst|erinner\w*) (?:du )?(?:dich )?(?:noch|an)\b|\bwie (?:heiß|heiss|heis)e? ich\b|\b(?:wollte|hatte|war|musste|sollte) (?:ich|mein\w*|wir)\b.*\bnoch ?(?:mal|gleich)\b|\bwas (?:ist|war) mein name\b|\b(?:do you|can you) remember\b|\bwhat(?:'s| is| was) my name\b`)
	reIchForm       = regexp.MustCompile(`(?i)\b(?:ich|mein\w*|wir|unser\w*|i|my|we|our)\b`)
	reSpielFrage    = regexp.MustCompile(`(?i)\b(?:geld|credits?|konto\w*|money|mission\w*|auftr[aä]g\w*|schiffe?n?|ships?|händler\w*|laderaum|frachtraum|cargo|station\w*|taste|knopf|kostet?|cost)\b|\b(?:wie|wo|womit|how|where) (?:mach|kann|könn|komm|bekomm|krieg|find|bau|kauf|verkauf|steig|flieg|do|can)\w* (?:ich|man|i|you)\b|\bsoll\w* ich\b|\bshould i\b`)
	reVergissAlles  = regexp.MustCompile(`(?i)^\W*(?:[\p{L}\d]+, )?(?:bitte )?(?:vergiss|lösch\w*|forget|erase|delete)\b.*(?:\balles\b.*\b(?:gesagt|erzählt)|\b(?:dein|dieses|das|your) (?:gedächtnis|memory)|\beverything\b.*\b(?:said|told))\b`)
	// Worte, die nichts darueber sagen, worum es geht.
	reLeerwort = regexp.MustCompile(`(?i)^(?:.{1,2}|ich|mich|mir|mein\w*|dich|dir|dein\w*|wir|uns|unser\w*|ihr|euch|sie|ihn|ihm|das|dass|dies\w*|der|die|den|dem|des|ein\w*|und|oder|aber|auch|noch|nochmal|mal|nur|schon|jetzt|gerade|heute|gestern|vorhin|nachher|dann|mit|von|vom|zum|zur|für|auf|aus|bei|nach|vor|über|unter|bis|wie|was|wer|wen|wem|wo|wohin|woher|wann|warum|wieso|welche\w*|viel\w*|ist|sind|bin|bist|war\w*|hab\w*|hat\w*|haben|wird|werde\w*|soll\w*|will\w*|wollt?e?\w*|kann\w*|könn\w*|muss\w*|mach\w*|geh\w*|weiß\w*|gesagt|erzähl\w*|bitte|danke|okay|nicht|kein\w*|total|übrigens|wohl|gern\w*|gut|the|and|you|your|for|what|when|where|who|how|did|does|was|were|with|that|this|have|has|can|will|said|say|tell|told|again|remember)$`)
	reBezug    = regexp.MustCompile(`(?i)^\W*(?:und|aber|warum|wieso|weshalb|echt|wirklich|ernsthaft|das|der|die|sicher|and|but|why|really|that)\b|\b(?:damit|darüber|davon|dafür|deswegen|dort|about (?:it|that))\b`)
)

// kernworte sind die gekuerzten Worte, an denen man das Thema wiedererkennt.
func kernworte(text string) map[string]bool {
	out := map[string]bool{}
	for _, w := range inWorte(text) {
		if reLeerwort.MatchString(w) {
			continue
		}
		if r := []rune(w); len(r) > 6 {
			w = string(r[:6]) // Bergbau, Bergbauschiff
		}
		out[w] = true
	}
	return out
}

// passende sucht zu einem Satz, was frueher dazu gesagt wurde. Seltene Worte
// zaehlen mehr, bei Gleichstand gilt das Neuere.
func passende(alle []erinnerung, satz string, nimm func(erinnerung) bool) []erinnerung {
	haeufig, worte := map[string]int{}, make([]map[string]bool, len(alle))
	for i, e := range alle {
		worte[i] = kernworte(e.Satz)
		for w := range worte[i] {
			haeufig[w]++
		}
	}
	type treffer struct {
		nr   int
		note float64
	}
	var gut []treffer
	frage := kernworte(satz)
	for i, e := range alle {
		note := 0.0
		for w := range frage {
			if worte[i][w] {
				note += 1 / float64(haeufig[w])
			}
		}
		if note > 0 && nimm(e) && !strings.EqualFold(e.Satz, satz) {
			gut = append(gut, treffer{i, note})
		}
	}
	slices.SortStableFunc(gut, func(a, b treffer) int {
		if a.note != b.note {
			if a.note > b.note {
				return -1
			}
			return 1
		}
		return b.nr - a.nr
	})
	if len(gut) > maxBeigelegt {
		gut = gut[:maxBeigelegt]
	}
	slices.SortFunc(gut, func(a, b treffer) int { return a.nr - b.nr })
	var out []erinnerung
	for _, g := range gut {
		out = append(out, alle[g.nr])
	}
	return out
}

func erzaehlt(e erinnerung) bool { return e.Art == artPlausch && !istFrage(e.Satz) }

// notiz schreibt Gemerktes so auf, dass es nicht wie ein Gespraech aussieht.
func (c *Controller) notiz(liste []erinnerung, jetzt time.Time) string {
	text := ""
	for _, e := range liste {
		text += "- " + c.vorWieLange(jetzt.Sub(e.Wann)) + ": „" + e.Satz + "“\n"
	}
	return text
}

func (c *Controller) vorWieLange(d time.Duration) string {
	switch tage := int(d.Hours() / 24); {
	case d < 12*time.Hour:
		return c.t("vorhin")
	case tage < 2:
		return c.t("gestern")
	default:
		return c.t("vor %d Tagen", tage)
	}
}

// rueckfrage beantwortet „Weißt du noch, …“ und „Was habe ich gesagt?“ aus dem
// Gedaechtnis. Ohne passende Erinnerung geht ein „nochmal“ den normalen Weg.
func (c *Controller) rueckfrage(jetzt time.Time) (sicher, auftrag string, gemeint bool) {
	gezielt := reFrueherGesagt.MatchString(c.frage) && !reNichtsGesagt.MatchString(c.frage)
	if !istFrage(c.frage) && !gezielt {
		return "", "", false
	}
	alle := c.erinnerungen().liste(c.cfg.BegleiterName)
	if !gezielt && !reWeisstDuNoch.MatchString(c.frage) && !c.vonSichErzaehlt(alle) {
		return "", "", false
	}
	nimm := erzaehlt
	if gezielt {
		nimm = func(e erinnerung) bool { return !istFrage(e.Satz) }
	}
	liste, unklar := passende(alle, c.frage, nimm), ""
	if len(liste) == 0 && (gezielt || reIchForm.MatchString(c.frage)) {
		// Andere Worte als damals: „mein Ziel“ fuer „ich will auf eine Million“.
		// Dann bekommt das Modell das zuletzt Gesagte und sucht selbst.
		for i := len(alle) - 1; i >= 0 && len(liste) < 2*maxBeigelegt; i-- {
			if nimm(alle[i]) {
				liste = append(liste, alle[i])
			}
		}
		slices.Reverse(liste)
		unklar = " " + c.t("Such dafür die Notiz, die am besten passt, auch wenn er andere Worte benutzt. Nur wenn wirklich keine passt, sag ihm, dass er dir dazu nichts gesagt hat.")
	}
	if len(liste) == 0 {
		if gezielt {
			return c.t("Dazu hast du mir nichts gesagt."), "", true
		}
		return "", "", false
	}
	return "", c.t("Das hat der Spieler dir früher gesagt („ich“ ist darin der Spieler, nicht du):\n%s\nBeantworte damit genau seine Frage, in einem kurzen Satz. Sprich ihn dabei mit du an.", c.notiz(liste, jetzt)) + unklar, true
}

// vonSichErzaehlt: „Worauf spare ich gerade?“ steht in keinem Handbuch, aber in
// dem, was er erzaehlt hat. Fragen zum Spielstand und „Wie mache ich …“ zaehlen
// nicht, die beantwortet das Spiel.
func (c *Controller) vonSichErzaehlt(alle []erinnerung) bool {
	if !reIchForm.MatchString(c.frage) || reSpielFrage.MatchString(c.frage) || len(c.buch.beimNamen(c.frage)) > 0 {
		return false
	}
	frage := kernworte(c.frage)
	for _, e := range passende(alle, c.frage, erzaehlt) {
		worte, gleich := kernworte(e.Satz), 0
		for w := range frage {
			if worte[w] {
				gleich++
			}
		}
		if 2*gleich >= len(frage) {
			return true
		}
	}
	return false
}

// zusammenhang legt beim Plaudern bei, was zum Satz gehoert: Erzaehltes zum
// selben Thema und bei „Warum?“ den Austausch davor.
func (c *Controller) zusammenhang(jetzt time.Time) string {
	alle := c.erinnerungen().liste(c.cfg.BegleiterName)
	text := ""
	if liste := passende(alle, c.frage, erzaehlt); len(liste) > 0 {
		text = c.t("Das hat der Spieler dir früher erzählt („ich“ ist darin der Spieler). Nutze es nur, wenn es zu seinem Satz passt:") + "\n" + c.notiz(liste, jetzt)
	}
	if n := len(alle); n > 0 && (reBezug.MatchString(c.frage) || alle[n-1].Art == artPlausch && len(strings.Fields(c.frage)) <= 5) && jetzt.Sub(alle[n-1].Wann) < davorZeit {
		text += c.t("Direkt davor sagte er: „%s“ Du hast geantwortet: „%s“", alle[n-1].Satz, alle[n-1].Antwort) + "\n"
	}
	return text
}

// davor nennt fuers Verstehen den letzten Austausch. War das nur ein „Danke“,
// kommt der letzte ueber die Schiffe dazu: „Dann schick ihn zur Reparatur“.
func (c *Controller) davor(jetzt time.Time) string {
	if c.zuvor == "" {
		return ""
	}
	alle := c.erinnerungen().liste(c.cfg.BegleiterName)
	for i := len(alle) - 1; i >= max(len(alle)-3, 0) && jetzt.Sub(alle[i].Wann) < davorZeit; i-- {
		if e := alle[i]; e.sinn != "" && e.Art != artPlausch {
			if strings.Contains(c.zuvor, e.Satz) {
				break
			}
			return "„" + e.Satz + "“ = " + e.sinn + ". " + c.zuvor
		}
	}
	return c.zuvor
}

func (c *Controller) merkeGesagtes(antwort string, jetzt time.Time) {
	e := erinnerung{Wann: jetzt, Satz: KuerzeText(strings.TrimSpace(c.frage), 240), Art: artPlausch, Antwort: KuerzeText(antwort, 200)}
	switch {
	case c.deut != nil:
		e.Art, e.sinn = c.deut.art, KuerzeText(c.deut.text(), 200)
	case istFrage(c.frage):
		e.Art = artFrage
	case len(c.buch.beimNamen(c.frage)) > 0:
		e.Art = artBefehl
	}
	if e.Satz == "" || reVergissAlles.MatchString(c.frage) || hoerSchleife(c.frage) || e.Art == artPlausch && len(kernworte(e.Satz)) == 0 {
		return // „Ok danke“
	}
	if err := c.erinnerungen().merke(c.cfg.BegleiterName, e); err != nil {
		c.protokoll("warn", c.t("Das Gedächtnis ließ sich nicht speichern: %v", err))
	}
}

// vergissGesagtes: „Vergiss alles, was ich dir erzählt habe.“
func (c *Controller) vergissGesagtes() (antwort string, gemeint bool) {
	if !reVergissAlles.MatchString(c.frage) || strings.Contains(c.frage, "?") {
		return "", false
	}
	c.buch.notizen, c.zuvor = nil, ""
	if err := c.erinnerungen().leere(c.cfg.BegleiterName); err != nil {
		return c.t("Das Gedächtnis ließ sich nicht löschen: %v", err), true
	}
	return c.t("Erledigt, ich habe alles vergessen, was du mir erzählt hast."), true
}
