package companion

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"galaxyspar/internal/mcp"
)

// Meldungen 12, 13 und 15 auf GitHub: Eine Frage oder ein Widerspruch wurde zum
// Befehl, und bei Widerspruch blieb der Begleiter bei seiner falschen Auskunft.

var (
	reStatusfrage = regexp.MustCompile(`(?i)^\W*(?:[\p{L}']+[,:]? ){0,3}?(?:wie geht(?:'?s| es)?|was (?:macht|tut|treibt)|wie steht es um|(?:wie|was) ist der (?:status|zustand|stand)|wo (?:ist|steckt)|how is|how's|what(?:'s| is) .{1,40} doing|what does|where is|where's)\b[^.!,;?]*[?.!]*\s*(?:\([^)]*\)[?.! ]*)?$`)
	reZweifel     = regexp.MustCompile(`(?i)\b(?:das|dies|es) (?:ist|war) (?:\p{L}+ ){0,3}?(?:falsch|nicht (?:richtig|wahr|korrekt))\b|\bstimmt (?:so |aber |gar |doch |ja )*nicht\b|\bhast du (?:aber |doch |gar |ja )*nicht\b|\bdu hast (?:\p{L}+ ){0,4}?(?:behauptet|gelogen)\b|\bfalsche[nsr]? (?:ziel|schiff|station)\b.{0,30}(?:gewählt|genommen|geschickt|erwischt)|\bthat(?:'s| is| was) (?:\w+ ){0,3}?(?:wrong|not (?:right|true|correct))\b|\byou (?:didn'?t|did not)\b|\bwrong (?:target|ship|station)\b`)
	reForderung   = regexp.MustCompile(`(?i)\b(?:soll(?:en|t|st|te|ten)?|bitte|schick\w*|flieg|fliegt|komm|kommt|lass|lasst|nimm|nehmt|hol|holt|bring|bringt|dock|dockt|greif\w*|folg\w*|stopp\w*|halt|haltet|bleib\w*|mach|beschütz|schütz|repariere?|verkauf|should|shall|please|send|go|come|stop|hold|follow|protect|attack|let)\b`)
)

func (c *Controller) zweifelt() bool {
	return reZweifel.MatchString(c.frage) && !reForderung.MatchString(c.frage)
}

// nurGefragt macht aus einem vermeintlichen Befehl wieder eine Frage.
func (c *Controller) nurGefragt(d *deutung) *deutung {
	if c.fragtWeiter(d) {
		return &deutung{sinn: d.sinn, art: artFrage, thema: "ships"}
	}
	status := reStatusfrage.MatchString(c.frage) && len(c.buch.beimNamen(c.frage)) > 0
	if d.art == artBefehl && (status || c.zweifelt()) || status && d.art != artBefehl && (d.thema == "game" || d.thema == "other" || d.art == artPlausch) {
		return &deutung{sinn: d.sinn, art: artFrage, thema: "ships"}
	}
	return d
}

// zweifelAntwort: Widerspricht der Spieler einer Auskunft ueber ein Schiff, zaehlt
// nur, was das Spiel jetzt dazu sagt.
func (c *Controller) zweifelAntwort(ctx context.Context, tools []mcp.Tool, jetzt time.Time) string {
	if !c.zweifelt() {
		return ""
	}
	zeilen := c.standNachgesehen(ctx, tools, jetzt)
	if len(zeilen) == 0 {
		return ""
	}
	return c.t("Dann habe ich mich geirrt. Ich habe im Spiel nachgesehen: %s Soll ich das ändern?", strings.Join(zeilen, " "))
}

var reLetzteAntwort = regexp.MustCompile(`(?i)\b(?:deine[rnm]?|die) (?:letzte|vorige|vorherige)n? (?:antwort|aussage|meldung)\b|\bwas hast du (?:gerade |eben |zuletzt |vorhin ){0,2}gesagt\b|\byour (?:last|previous) (?:answer|reply|message)\b|\bwhat did you just say\b`)

// letzteAntwort: Kleine Modelle behaupten sonst, sie haetten nie etwas gesagt.
// Meldung 17 auf GitHub.
func (c *Controller) letzteAntwort(ctx context.Context, tools []mcp.Tool, jetzt time.Time) string {
	c.mu.Lock()
	gesagt := c.letzterSpruch
	c.mu.Unlock()
	if !reLetzteAntwort.MatchString(c.frage) || gesagt == "" {
		return ""
	}
	text := c.t("Zuletzt sagte ich: „%s“", KuerzeText(gesagt, 200))
	if zeilen := c.standNachgesehen(ctx, tools, jetzt); len(zeilen) > 0 {
		text += " " + c.t("Im Spiel steht jetzt: %s", strings.Join(zeilen, " "))
	}
	return text
}

// standNachgesehen holt frisch aus dem Spiel, was die genannten oder zuletzt
// besprochenen Schiffe tun.
func (c *Controller) standNachgesehen(ctx context.Context, tools []mcp.Tool, jetzt time.Time) (zeilen []string) {
	schiffe := c.buch.beimNamen(c.frage)
	if len(schiffe) == 0 && c.besprochen != "" && jetzt.Sub(c.besprochenAm) < themaGilt {
		schiffe = []map[string]any{{"id": c.besprochen}}
	}
	if len(schiffe) == 0 || len(schiffe) > 3 {
		return nil
	}
	c.frischeLage(ctx, tools)
	for _, s := range c.gefuehrteListe() {
		if !slices.ContainsFunc(schiffe, func(x map[string]any) bool { return fmt.Sprint(x["id"]) == fmt.Sprint(s["id"]) }) {
			continue
		}
		zeile := c.berichtUeber([]map[string]any{s})
		if auftrag := textFeld(s, "order"); auftrag != "" {
			zeile += " " + c.t("Sein Auftrag heißt im Spiel „%s“.", auftrag)
		}
		zeilen = append(zeilen, zeile)
	}
	return zeilen
}

var reVergleich = regexp.MustCompile(`(?i)\bvergleich\w*\b|\bunterschied\w*\b|\bcompare\b|\bdifference\b`)

// vergleichAntwort nennt zu jedem genannten Schiff dessen eigenen Stand. Kleine
// Modelle werfen zwei Schiffe in einem Satz gern durcheinander.
func (c *Controller) vergleichAntwort(ctx context.Context, tools []mcp.Tool) string {
	schiffe := c.buch.beimNamen(c.frage)
	if !reVergleich.MatchString(c.frage) || len(schiffe) < 2 || len(schiffe) > 4 {
		return ""
	}
	c.frischeLage(ctx, tools)
	var zeilen []string
	for _, s := range c.gefuehrteListe() {
		if enthaelt(schiffe, s) {
			zeilen = append(zeilen, c.berichtUeber([]map[string]any{s}))
		}
	}
	return strings.Join(zeilen, " ")
}

var (
	reNachSchiff = regexp.MustCompile(`(?:[Ww]as (?:macht|tut|treibt)|[Ww]ie geht(?:'?s| es)?|[Ww]hat is|[Hh]ow is)\s+(?:(?:denn|eigentlich|gerade|der|die|das|dem|the)\s+)*(\p{Lu}[\p{L}-]{2,}(?: \d+)?)\s*(?:gerade|denn|eigentlich|jetzt|so|doing)?\s*(?:\([^)]*\)\s*)*[?.! ]*$`)
	reKeinSchiff = regexp.MustCompile(`(?i)^(?:crew|flotte|team|truppe|mannschaft|leute|schiffe?|handel|autohandel|bergbau|geschäfte?|geld|konto|lage|stimmung|arbeit|auftrag|aufträge|mission\w*|story\w*|krieg|wirtschaft|händler|miner|frachter|jäger|feinde?|gegner|piraten?|imperium|firma|reparatur|bau|ihnen|dir|euch|fleet|crew|ships?|trade|business|station)(?: \d+)?$`)
)

// unbekanntesSchiff: Fragt er nach einem Schiff, das hier niemand kennt, erzaehlt
// der Begleiter nicht einfach von einem anderen.
func (c *Controller) unbekanntesSchiff() string {
	m := reNachSchiff.FindStringSubmatch(c.frage)
	if m == nil || reKeinSchiff.MatchString(m[1]) || len(c.gefuehrteListe()) == 0 || len(c.buch.beimNamen(c.frage)) > 0 || c.gefragteArt() != nil || c.derAndere() != nil {
		return ""
	}
	eigen := " " + schiffsworte(textFeld(c.buch.spieler, "name")+" "+textFeld(c.buch.spieler, "class")+" "+c.cfg.BegleiterName) + " "
	for _, k := range c.andere() {
		eigen += schiffsworte(k.name) + " "
	}
	if strings.Contains(eigen, " "+strings.ToLower(m[1])+" ") {
		return ""
	}
	if _, fremde := c.genannteSchiffe(c.frage); len(fremde) > 0 {
		return ""
	}
	return c.t("„%s“ finde ich nicht unter den Schiffen, die ich führe.", m[1])
}
