package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/wissen"
)

// Auskunft holt zu einer Frage die Tatsachen aus dem Spiel. Das Modell fasst sie
// danach nur noch in Worte. Leer heisst: Dafuer braucht es die Werkzeuge.
// themaZu berichtigt, wo das Modell ein Thema leicht verwechselt.
func (c *Controller) themaZu(thema string) string {
	if reAuftragstaste.MatchString(c.frage) || reWoKlicken.MatchString(c.frage) {
		return "game"
	}
	if thema == "why" && (c.geschehen.text == "" || time.Since(c.geschehen.wann) >= geschehenGilt || len(c.buch.beimNamen(c.frage)) > 0) {
		thema = "ships" // „Warum macht der Miner nichts?“ steht in seiner Lage
	}
	if thema != "ships" && thema != "own" && reWarumNichts.MatchString(c.frage) && (len(c.buch.beimNamen(c.frage)) > 0 || reFrachterort.MatchString(c.frage)) {
		thema = "ships"
	}
	if thema == "screen" && c.fragtNachJobs() {
		return "missions"
	}
	if thema == "screen" && reGeschaeft.MatchString(c.frage) && !reBildschirm.MatchString(c.frage) {
		thema = "ships" // „Für wie viel hat er die gekauft?“ steht auf keinem Bildschirm
	}
	if reLadung.MatchString(c.frage) && len(c.ziele()) > 0 {
		thema = "ships" // „Karl, was hast du geladen?“
	}
	if thema != "me" && reKannstDu.MatchString(c.frage) && reAufruesten.MatchString(c.frage) {
		thema = "me" // „Kannst du die Händler aufrüsten?“ fragt nach ihm, nicht nach dem Handbuch
	}
	if thema == "me" && !reAnDich.MatchString(c.frage) {
		thema = "game" // „Gibts nen Autopiloten?“ fragt nach dem Spiel, nicht nach dem Begleiter
	}
	if reSpielregel.MatchString(c.frage) && len(c.buch.beimNamen(c.frage)) == 0 && slices.Contains([]string{"missions", "own", "ships", "money", "enemies", "other"}, thema) {
		thema = "game" // „Was passiert, wenn ein Auftrag scheitert?“ steht im Handbuch, nicht in der Lage
	}
	if (thema == "own" || thema == "other" || thema == "missions" || thema == "ships" && len(c.buch.beimNamen(c.frage)) == 0) && reKannMan.MatchString(c.frage) && !reLeisten.MatchString(c.frage) {
		thema = "game" // „Kann ich Fracht abwerfen?“ fragt, was das Spiel erlaubt
	}
	if thema == "missions" && (reGeschaeft.MatchString(c.frage) || len(c.buch.beimNamen(c.frage)) > 0 && !reAuftragswort.MatchString(c.frage)) {
		thema = "ships" // „Wie viele Energiezellen hat er gekauft?“
	}
	return thema
}

// reAuftragstaste: „Da steht Auftrag C dran“. C ist die Taste zum Anfunken.
var reAuftragstaste = regexp.MustCompile(`(?i)\b(?:auftrag|job|mission)[ :„"(\[]+c\b`)

// reWoKlicken: „Wo muss ich klicken, um meine Einnahmen zu sehen?“ fragt nach dem
// Weg durchs Menue, nicht nach den Zahlen.
var reWoKlicken = regexp.MustCompile(`(?i)\b(?:wo|wohin|worauf|was|wie|where|what|how)\b.*\b(?:muss|soll|kann|do|should|must|can) (?:ich|man|i|you)\b.*\b(?:klick\w*|drück\w*|tippen|click|press)\b|\b(?:in|auf) welche\w* (?:menü|seite|reiter)\b|\b(?:which|what) (?:menu|page|tab)\b`)

// reZweiFragen: „Wo kann ich reparieren, und was kostet ein Schiff?“ Zu jeder Haelfte
// gehoert eine andere Handbuchseite, zusammen findet das Modell keine davon.
var reZweiFragen = regexp.MustCompile(`(?i)^(.+?)[,.?!;]*\s+(?:und|and)\s+((?:was|wie|wo|wer|wann|warum|welche\w*|what|how|where|when|why|which)\s.+)$`)

var rePreisGenannt = regexp.MustCompile(`(?i)preis|kost|credits|price`)

func zweiFragen(frage string) []string {
	teil := reZweiFragen.FindStringSubmatch(strings.TrimSpace(frage))
	if teil == nil || len(strings.Fields(teil[1])) < 3 || len(strings.Fields(teil[2])) < 3 {
		return nil
	}
	return teil[1:]
}

func (c *Controller) auskunftZuAllem(ctx context.Context, tools []mcp.Tool, thema string) string {
	teile := zweiFragen(c.frage)
	if teile == nil || c.themaZu(thema) != "game" {
		return c.auskunft(ctx, tools, thema)
	}
	ganz, sinn := c.frage, c.deut.sinn
	defer func() { c.frage, c.deut.sinn = ganz, sinn }()
	c.deut.sinn = "" // er fasst beide Fragen zusammen
	var texte []string
	for _, t := range teile {
		c.frage = t
		if a := c.auskunft(ctx, tools, thema); a != "" && !slices.Contains(texte, a) {
			texte = append(texte, a)
		}
	}
	return strings.Join(texte, "\n")
}

func (c *Controller) auskunft(ctx context.Context, tools []mcp.Tool, thema string) string {
	if reMarktfrage.MatchString(c.frage) && !reGeschaeft.MatchString(c.frage) {
		if text := c.marktlage(ctx, tools); text != "" {
			return text
		}
	}
	if reNeuerung.MatchString(c.frage) {
		if text := c.neuerungen(ctx); text != "" {
			return text
		}
	}
	thema = c.themaZu(thema)
	if thema != "game" && thema != "screen" {
		if text := c.fremderBericht(); text != "" {
			if len(c.buch.beimNamen(c.frage)) > 0 {
				text = c.schiffsbericht() + "\n" + text
			}
			return text
		}
	}
	switch thema {
	case "ships", "own":
		c.frischeLage(ctx, tools)
		if thema == "own" || c.meintEigenes() {
			if reAuchAndere.MatchString(c.frage) {
				return c.eigenesSchiff() + "\n" + c.schiffsbericht()
			}
			return c.eigenesSchiff()
		}
		return c.schiffsbericht() + c.handelsnotiz()
	case "me":
		switch {
		case reGeschaeft.MatchString(c.frage):
			c.frischeLage(ctx, tools)
			return c.schiffsbericht() + c.handelsnotiz()
		case reWoWie.MatchString(c.frage) || reWarumNicht.MatchString(c.frage) || rePreisfrage.MatchString(c.frage):
			return c.ausDemHandbuch(ctx, tools)
		}
		return c.faehigkeiten(tools)
	case "prices":
		if text := c.marktlage(ctx, tools); text != "" {
			return text
		}
		return c.ausDemHandbuch(ctx, tools)
	case "money":
		c.frischeLage(ctx, tools)
		if c.buch.geld <= 0 {
			return ""
		}
		if reGeschaeft.MatchString(c.frage) {
			return c.schiffsbericht() + c.handelsnotiz()
		}
		return c.t("Auf dem Konto des Spielers sind %s Credits.", c.tausender(c.buch.geld)) + c.rechnung()
	case "missions":
		return reKennung.ReplaceAllString(c.missionslage(ctx, tools), "") // Nummern sagt niemand am Funk
	case "enemies":
		if text := strings.TrimSpace(c.vorabblick(ctx, tools, c.frage+" enemy")); text != "" {
			return text + "\n" + strings.TrimSpace(c.schiffsbericht())
		}
	case "screen":
		return c.bildschirm(ctx, tools)
	case "game":
		if reAuftragstaste.MatchString(c.frage) {
			for _, s := range wissen.Tipps(c.spracheJetzt()) {
				if reAuftragstaste.MatchString(s.Titel) {
					return s.Text
				}
			}
		}
		return c.gemeinteSchiffe() + c.ausDemHandbuch(ctx, tools)
	case "other":
		switch {
		case reGeschaeft.MatchString(c.frage):
			c.frischeLage(ctx, tools)
			return c.schiffsbericht() + c.handelsnotiz()
		case rePreisfrage.MatchString(c.frage) && reSchiffswort.MatchString(c.frage):
			return c.ausDemHandbuch(ctx, tools)
		}
		return c.handbuchText(ctx, tools) // leer: Dann braucht es die Werkzeuge
	}
	return ""
}

var (
	reMarktfrage   = regexp.MustCompile(`(?i)kauf|preis|kost|los ?werd|\bteuer|billig|\b(?:sell|buy|price)`)
	reGeschaeft    = regexp.MustCompile(`(?i)gebracht|eingenommen|einnahme|umsatz|letzte[rn]? (?:handel|verkauf|geschäft)|verdient|gewinn|erlös|\b(?:ge|ver|ein)kauft\b|\beingekauft\b|earned|\b(?:sold|bought|profit)\b`)
	rePreisfrage   = regexp.MustCompile(`(?i)kost|preis|\bteuer|billig|\b(?:cost|price|expensive|cheap)`)
	reSchiffswort  = regexp.MustCompile(`(?i)schiffe?s?\b|\bships?\b`)
	reMeinSchiff   = regexp.MustCompile(`(?i)\b(?:mein|meine[mns]|eigene[smn]?) (?:eigenes |eigenen |eigenem )?(?:raum)?schiffs?\b|\bmy (?:own )?ship\b`)
	reWoWie        = regexp.MustCompile(`(?i)^(?:\S+ ){0,2}(?:wo|wie|where|how)\b`)
	reWarumNicht   = regexp.MustCompile(`(?i)\b(?:warum|wieso|weshalb|why)\b.*\b(?:nichts?|nie|kein\w*|not|never|nothing|don'?t)\b`) // „Warum kaufst du nichts?“ liegt meist an einer Einstellung im Spiel
	reLaufender    = regexp.MustCompile(`(?i)\b(?:meine[rn]?|my) (?:\S+ )?(?:mission|auftrag|job)|\bzeit\b|minuten|liefern|time left|how long`)
	reAuftragswort = regexp.MustCompile(`(?i)mission|auftr[aä]g|\bjobs?\b|patrouille`)
	reAuchAndere   = regexp.MustCompile(`(?i)\b(?:deine?|eure|die anderen|die übrigen|alle|your|the others|all)\b`)
	reNeuerJob     = regexp.MustCompile(`(?i)neue|annehm|\bgib(?:t|ts|t's)\b|\bhier\b|\bjobs?\b|für mich|empfiehl|lohn|\b(?:new|available|accept|any|offer)`)
)

var (
	reKannstDu   = regexp.MustCompile(`(?i)\b(?:kannst du|könn(?:t|test) (?:du|ihr)|ob du|can you|could you)\b`)
	reAufruesten = regexp.MustCompile(`(?i)aufr[üi]st|umrüst|\bmodule?\b|\bupgrad|\brefit`)
)

var reKennung = regexp.MustCompile(` \(id [^)]*\)`)

// handelsnotiz verhindert, dass aus „kauft 167 Energiezellen“ ein Preis wird.
func (c *Controller) handelsnotiz() string {
	if !reGeschaeft.MatchString(c.frage) && !rePreisfrage.MatchString(c.frage) {
		return ""
	}
	return "\n" + c.t("Die Zahlen oben sind Stückzahlen, keine Einnahmen und keine Preise.")
}

// meintEigenes: „mein Schiff“ ist das, in dem der Spieler sitzt, ausser er nennt
// eines der gefuehrten beim Namen.
func (c *Controller) meintEigenes() bool {
	if c.buch.spieler == nil || len(c.buch.beimNamen(c.frage)) > 0 {
		return false
	}
	name := strings.ToLower(textFeld(c.buch.spieler, "name"))
	return reMeinSchiff.MatchString(c.frage) || len(name) > 3 && strings.Contains(strings.ToLower(c.frage), name)
}

// eigenesSchiff beschreibt nur das Schiff, das der Spieler selbst fliegt.
func (c *Controller) eigenesSchiff() string {
	s := c.buch.spieler
	if s == nil {
		return ""
	}
	name := textFeld(s, "name")
	text := c.t("Der Spieler fliegt selbst die %s", name)
	if k := textFeld(s, "class"); k != "" && k != name {
		text += c.t(", Klasse %s", k)
	}
	if ort := textFeld(s, "sector_name"); ort != "" {
		text += c.t(", Sektor %s", ort)
	}
	text += "."
	werte := []string{}
	for _, w := range []struct{ feld, satz string }{{"hull", "Hülle %.0f Prozent"}, {"armor", "Panzerung %.0f Prozent"}, {"shield", "Schild %.0f Prozent"}, {"missiles", "%.0f Raketen"}} {
		if n, ok := s[w.feld].(float64); ok {
			werte = append(werte, c.t(w.satz, n))
		}
	}
	if len(werte) > 0 {
		text += " " + strings.Join(werte, ", ") + "."
	}
	if ladung := c.ladungsText(s["cargo"]); ladung != "" {
		text += " " + c.t("Geladen: %s.", ladung)
	} else if _, da := s["cargo"].(map[string]any); da {
		text += " " + c.t("Der Laderaum ist leer.")
	}
	if reFassung.MatchString(c.frage) {
		return c.t("Wie viel insgesamt in dein Schiff passt, zeigt mir das Spiel leider nicht. Du findest es in der Schiffsinfo.")
	}
	if reLaderaum.MatchString(c.frage) {
		text += " " + c.t("Wie viel noch hineinpasst, zeigt das Spiel den Begleitern bei diesem Schiff nicht. Es steht in der Schiffsinfo.")
	}
	return text
}

var reLadung = regexp.MustCompile(`(?i)gelad|ladung|an bord|\b(?:cargo|loaded|carry(?:ing)?|aboard)\b`)

var (
	reWoIst   = regexp.MustCompile(`(?i)\b(?:wo|where|standort|position)\b`)
	reFassung = regexp.MustCompile(`(?i)\bwie ?viele?\b.*\b(?:tragen|passen|passt|reingeh\w*|reinpass\w*|(?:mit|auf)nehmen|laden|transportieren)\b|\bhow (?:much|many)\b.*\b(?:carry|fit|hold)\b`)
)

var reLaderaum = regexp.MustCompile(`(?i)laden|lade ?raum|platz|passt|passen|kapazität|fracht|\b(?:cargo|hold|load|fit|space|capacity|carry)\b`)

// gemeinteSchiffe: „die Autohändler“ sind keine Sache aus dem Handbuch, sondern
// Schiffe des Spielers.
func (c *Controller) gemeinteSchiffe() string {
	var namen []string
	frage := strings.ToLower(c.frage)
	for _, s := range c.gefuehrteListe() {
		name := textFeld(s, "name")
		if erstes, _, _ := strings.Cut(strings.ToLower(name), " "); len(erstes) > 4 && strings.Contains(frage, erstes) {
			namen = append(namen, name)
		}
	}
	if len(namen) == 0 {
		return ""
	}
	return c.t("Diese Schiffe gehören dem Spieler, du führst sie für ihn: %s.", strings.Join(namen, ", ")) + "\n"
}

var (
	reAnDich     = regexp.MustCompile(`(?i)\b(?:du|dich|dir|deine?[rmns]?|ihr|euch|eure?[rmns]?|you|your|yourself|kannste|biste|haste)\b`)
	reSpielregel = regexp.MustCompile(`(?i)\b(?:löhne|zahltag|gehalt|payday|wages)\b|\bkost\w* (?:mich )?(?:meine |die )?(?:leute|crew|mannschaft)\b|\b(?:leute|crew|mannschaft) (?:\w+ )?bezahl\w*|\bwas passiert\b|\bworan (?:liegt|kann)\b|\bwas mach\w* ich falsch\b|\b(?:warum|wieso|weshalb) (?:geht|klappt|funktioniert|kann ich)\b|\b(?:geht|klappt|funktioniert) (?:\w+ )?(?:nicht|dauernd|ständig)\b|\bwhy (?:can't|does|won't)\b|\bwhat am i doing wrong\b|\bwie funktionier\w*|\bw(?:ozu|ofür)\b|\bwas (?:bedeute\w*|bringt mir|ist (?:ein|eine|so ein|so eine|ne|nen))\b|\bwie (?:benutz|bekomm|krieg|mach|kaper|gründ|bau|steig|wechsl|kauf|verkauf|reparier|dock|land|wehr|änder|setz|öffn|find|nehm|nutz|schalt|bedien)\w* (?:ich|man)\b|\bwhat happens\b|\bhow (?:do i|does|can i)\b|\bwhat (?:is an?|does .* mean)\b`)
	reKannMan    = regexp.MustCompile(`(?i)^(?:\S+ )?(?:kann|darf|könnte) (?:ich|man)\b|^(?:\S+ )?can (?:i|you)\b|^gibt'?s?\b|^is there\b|\bwoher weiß ich\b|^wo (?:seh|änder|stell|krieg|bekomm)\w* ich\b|\bwie (?:\p{L}{3,}) (?:ich|man)\b|\bhow (?:do|can) (?:i|you)\b|\b(?:warum|wieso|weshalb|why)\b.*\b(?:nicht|nichts|kein\w*|not|\w+n't)\b|\b(?:nicht|nichts|kein\w*|not|\w+n't)\b.*\b(?:warum|wieso|weshalb|why)\b|^(?:wieso|warum|weshalb|why)\b|\bwas (?:mach|tu) ?e? ich\b|\bwas (?:nun|tun)\b|\bwhat now\b|\bzu heiß|\bhängt fest\b|\bwird nicht (?:gebaut|fertig)\b|\btoo hot\b|\bhow do i know\b|^where (?:can|do) i see\b`)
	reLeisten    = regexp.MustCompile(`(?i)\bwie (?:viel|lange|weit|voll|schnell|geht|steht|heiß)\b|\bleisten\b|\bafford\b|\bplatz\b|\bnoch\b|\breicht\b|\broom\b|\bstill\b`)
	reUeberzeile = regexp.MustCompile(`(?m)^.{1,120}:\n`)
)

// gesprochen macht aus Tatsachen den sicheren Text: Ueberschriften liest niemand vor.
// Das Verzeichnis der Tasten auch nicht.
func gesprochen(fakten string) string {
	zeilen := slices.DeleteFunc(strings.Split(reUeberzeile.ReplaceAllString(fakten, ""), "\n"), func(z string) bool { return strings.Count(z, "[") > 2 })
	if len(zeilen) > 12 {
		zeilen = slices.DeleteFunc(zeilen, reTastenzeile.MatchString)
	}
	return strings.TrimSpace(strings.Join(zeilen, "\n"))
}

// vorgelesen ist, was der Begleiter sagt, wenn dem Modell kein brauchbarer Satz gelingt.
func vorgelesen(sicher string) string {
	return ganzeSaetze(reZeilenende.ReplaceAllString(reAufzaehlung.ReplaceAllString(sicher, " "), " "), 300)
}

// faehigkeiten: was der Begleiter selbst tun kann.
func (c *Controller) faehigkeiten(tools []mcp.Tool) string {
	var namen, kann []string
	for _, s := range nachKennung(c.buch.mitKennung()) {
		if !c.istEigenes(s) {
			namen = append(namen, textFeld(s, "name"))
		}
	}
	if len(namen) == 0 {
		return ""
	}
	for _, a := range c.befehlsarten(tools) {
		kann = append(kann, c.befehlKurz(a.wort))
	}
	if reAufruesten.MatchString(c.frage) && slices.ContainsFunc(c.befehlsarten(tools), func(a befehlsart) bool { return a.wort == "fit_module" }) {
		return c.t("Ja, das kannst du. Die KI-Schiffe, die du steuerst und aufrüsten kannst: %s. Das Schiff muss dafür an einer Station mit Modulhändler angedockt sein. Der Spieler sagt dir nur, welches Schiff welches Modul bekommen soll.", strings.Join(namen, ", "))
	}
	return c.t("Du führst diese Schiffe des Spielers: %s. Das kannst du ihnen befehlen: %s. Das Schiff, in dem der Spieler sitzt, fliegt nur er selbst.", strings.Join(namen, ", "), strings.Join(kann, "; "))
}

var reBildschirm = regexp.MustCompile(`(?i)\b(?:bildschirm|screen)\b|ausgegraut|gr[ae]yed|\b(?:knopf|button|taste|schaltfläche)\b.*\b(?:grau|gr[ae]y)\b|\bwas (?:siehst du|steht (?:da|hier|dort))\b|\bwhat (?:do you see|does it say)\b`)

const bildschirmZeichen = 2600

// bildschirm liest vor, was der Spieler gerade vor sich hat. Das Spiel liefert
// dafuer Text und kein Foto, deshalb kann es auch ein Modell ohne Augen.
func (c *Controller) bildschirm(ctx context.Context, tools []mcp.Tool) string {
	tool, ok := FindeTool(tools, "look")
	if !ok {
		return c.t("Das Spiel zeigt dir den Bildschirm des Spielers gerade nicht.")
	}
	if !c.cfg.BildschirmAnsehen {
		return c.t("Du darfst den Bildschirm des Spielers nicht ansehen. Er kann es in Wingvox unter „Einstellungen“ einschalten.")
	}
	res, err := c.host.CallTool(ctx, tool.Name, map[string]any{})
	if err != nil || res == nil || res.IsError || istAbsage(res.Text()) || strings.TrimSpace(res.Text()) == "" {
		c.protokoll("info", c.t("Der Bildschirm ließ sich nicht lesen."))
		return c.t("Das Spiel zeigt dir den Bildschirm des Spielers gerade nicht.")
	}
	c.protokoll("info", c.t("Wingvox hat gelesen, was auf dem Bildschirm steht."))
	return c.t("Das sieht der Spieler gerade auf seinem Bildschirm:") + "\n" + KuerzeText(alsZeilen(res.Text()), bildschirmZeichen)
}

// alsZeilen schreibt ein JSON als eingerueckte Zeilen. Kleine Modelle verlieren
// sich in Klammern, Zeilen lesen sie sicher.
func alsZeilen(raw string) string {
	var doc any
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return strings.TrimSpace(raw)
	}
	var zeilen []string
	einfach := func(v any) bool {
		switch v.(type) {
		case map[string]any, []any:
			return false
		}
		return true
	}
	var gehe func(name string, v any, tiefe int)
	gehe = func(name string, v any, tiefe int) {
		vorn := strings.Repeat("  ", tiefe)
		if name != "" {
			vorn += name + ": "
		}
		switch x := v.(type) {
		case map[string]any:
			schluessel := make([]string, 0, len(x))
			alleEinfach := true
			for k, w := range x {
				if feldGesetzt(w) && k != "ok" && k != "time" {
					schluessel = append(schluessel, k)
					alleEinfach = alleEinfach && einfach(w)
				}
			}
			sort.Strings(schluessel)
			if alleEinfach && len(schluessel) > 0 {
				teile := []string{}
				for _, k := range schluessel {
					teile = append(teile, fmt.Sprintf("%s: %v", k, x[k]))
				}
				zeilen = append(zeilen, vorn+strings.Join(teile, ", "))
				return
			}
			if name != "" && len(schluessel) > 0 {
				zeilen = append(zeilen, strings.TrimSuffix(vorn, " "))
				tiefe++
			}
			for _, k := range schluessel {
				gehe(k, x[k], tiefe)
			}
		case []any:
			if !slices.ContainsFunc(x, func(w any) bool { return !einfach(w) }) {
				teile := []string{}
				for _, w := range x {
					teile = append(teile, fmt.Sprint(w))
				}
				if len(teile) > 0 {
					zeilen = append(zeilen, vorn+strings.Join(teile, " | "))
				}
				return
			}
			zeilen = append(zeilen, strings.TrimSuffix(vorn, " "))
			for _, w := range x {
				gehe("-", w, tiefe+1)
			}
		default:
			zeilen = append(zeilen, vorn+fmt.Sprint(x))
		}
	}
	gehe("", doc, 0)
	return strings.ReplaceAll(strings.Join(zeilen, "\n"), "-: ", "- ")
}

func (c *Controller) istEigenes(s map[string]any) bool {
	return c.buch.spieler != nil && fmt.Sprint(s["id"]) == fmt.Sprint(c.buch.spieler["id"])
}

// missionslage nennt zuerst, was der Spieler angenommen hat, mit Ziel, Lohn und
// Restzeit. Das Brett folgt nur, wenn er neue Auftraege sucht.
func (c *Controller) missionslage(ctx context.Context, tools []mcp.Tool) string {
	tool, ok := FindeTool(tools, "missions")
	if !ok {
		return ""
	}
	res, err := c.host.CallTool(ctx, tool.Name, map[string]any{})
	if err != nil || res == nil || res.IsError {
		return ""
	}
	var doc struct {
		Missions struct {
			Active []map[string]any `json:"active"`
			Boards []map[string]any `json:"boards"`
			Offers []map[string]any `json:"offers"`
		} `json:"missions"`
	}
	if json.Unmarshal([]byte(res.Text()), &doc) != nil {
		return ""
	}
	if len(doc.Missions.Active) > 0 && !reNeuerJob.MatchString(c.frage) {
		c.frischeLage(ctx, tools) // wie weit das Ziel jetzt weg ist
		var zeilen []string
		for _, a := range doc.Missions.Active[:min(5, len(doc.Missions.Active))] {
			zeilen = append(zeilen, c.laufenderAuftrag(a))
		}
		return c.t("Angenommene Aufträge des Spielers:") + "\n" + strings.Join(zeilen, "\n")
	}
	if len(doc.Missions.Active) == 0 && reLaufender.MatchString(c.frage) && !reNeuerJob.MatchString(c.frage) {
		return c.t("Der Spieler hat gerade keinen Auftrag angenommen.")
	}
	if text := c.besteAuftraege(doc.Missions.Boards, doc.Missions.Offers); text != "" {
		return text
	}
	if brett := c.missionsbrett(res.Text()); brett != "" {
		return brett
	}
	if len(doc.Missions.Active) == 0 {
		return c.t("Der Spieler hat gerade keinen Auftrag angenommen.")
	}
	return ""
}

// besteAuftraege nennt die drei mit dem hoechsten Lohn. Aus einer langen Liste
// zaehlt ein kleines Modell nur Orte auf.
func (c *Controller) besteAuftraege(bretter, angebote []map[string]any) string {
	orte := map[string]map[string]any{}
	for _, b := range bretter {
		orte[fmt.Sprint(b["station"])] = b
	}
	frei := slices.DeleteFunc(slices.Clone(angebote), func(o map[string]any) bool { return o["can_take_now"] == false })
	kopf := c.t("Die lohnendsten Aufträge gerade:")
	if reHierBeiMir.MatchString(c.frage) {
		kopf = c.t("Im Sektor des Spielers gibt es gerade keinen freien Auftrag. Die lohnendsten anderswo:")
		if nah := slices.DeleteFunc(slices.Clone(frei), func(o map[string]any) bool {
			s := orte[fmt.Sprint(o["board"])]["sector"]
			return s == nil || s != c.buch.spieler["sector"]
		}); len(nah) > 0 {
			frei, kopf = nah, c.t("Freie Aufträge im Sektor des Spielers, der beste zuerst:")
		}
	}
	lohn := func(o map[string]any) float64 { n, _ := o["reward_credits"].(float64); return n }
	sort.SliceStable(frei, func(i, j int) bool { return lohn(frei[i]) > lohn(frei[j]) })
	if len(frei) == 0 {
		return ""
	}
	text := kopf
	for _, o := range frei[:min(3, len(frei))] {
		ort := orte[fmt.Sprint(o["board"])]
		text += "\n- " + c.t("„%s“, %s, Lohn %s, anzunehmen am %s im Sektor %s", KuerzeText(textFeld(o, "title"), titelLang), textFeld(o, "difficulty"), textFeld(o, "reward"), textFeld(ort, "name"), textFeld(ort, "sector_name"))
	}
	return text
}

var reFortschritt = regexp.MustCompile(`(\d+)/(\d+) ([^\s]+)`)

func (c *Controller) laufenderAuftrag(a map[string]any) string {
	text := "„" + KuerzeText(textFeld(a, "title"), titelLang) + "“"
	if z := textFeld(a, "objective"); z != "" {
		text += ": " + KuerzeText(strings.Join(strings.Fields(strings.ReplaceAll(z, "·", ",")), " "), 200)
		if m := reFortschritt.FindStringSubmatch(z); m != nil {
			hat, _ := strconv.Atoi(m[1])
			soll, _ := strconv.Atoi(m[2])
			if soll > hat {
				text += c.t(". Es fehlen noch %d %s", soll-hat, m[3])
			}
		}
	}
	if wo, ok := a["where"].(map[string]any); ok && textFeld(wo, "name") != "" {
		text += c.t(". Ziel: %s, Sektor %s", textFeld(wo, "name"), textFeld(wo, "sector_name"))
		if km, ok := c.kmZumSpieler(wo); ok {
			text += ", " + c.t("gerade %s km entfernt", c.kmText(km))
		}
		if e := strings.TrimSuffix(c.eskorteDabei(textFeld(a, "objective")), "."); e != "" {
			text += ". " + c.t("Das Ziel ist das Schiff selbst und fliegt weiter.") + e
		}
	}
	if l := textFeld(a, "reward"); l != "" {
		text += c.t(". Lohn: %s", l)
	}
	if rest, ok := a["seconds_left"].(float64); ok && rest > 0 {
		if rest < 120 {
			text += c.t(". Restzeit: %.0f Sekunden", rest)
		} else {
			text += c.t(". Restzeit: noch etwa %.0f Minuten", rest/60)
		}
	} else {
		text += c.t(". Ohne Zeitlimit")
	}
	return text + "."
}

func (c *Controller) frischeLage(ctx context.Context, tools []mcp.Tool) {
	if tool, ok := FindeTool(tools, "state"); ok {
		if res, err := c.host.CallTool(ctx, tool.Name, map[string]any{}); err == nil && res != nil && !res.IsError {
			c.buch.lerne(res.Text())
		}
	}
}

// tausender schreibt 1369187 als 1.369.187, damit es sich vorlesen laesst.
func (c *Controller) tausender(n float64) string {
	z := strconv.FormatFloat(n, 'f', 0, 64)
	punkt := "."
	if c.spracheJetzt() == "en" {
		punkt = ","
	}
	for i := len(z) - 3; i > 0; i -= 3 {
		z = z[:i] + punkt + z[i:]
	}
	return z
}

// schiffsbericht: was die genannten oder alle Schiffe gerade tun, in ganzen Saetzen.
func (c *Controller) schiffsbericht() string {
	if s := c.derAndere(); s != nil {
		return c.berichtUeber([]map[string]any{s})
	}
	if art := c.gefragteArt(); art != nil {
		dabei := c.schiffeDerArt(art)
		if len(dabei) == 0 {
			return c.keineDerArt(art)
		}
		return c.berichtUeber(dabei)
	}
	return c.berichtUeber(c.ziele())
}

// schiffsgruppe ist eine Art Schiff, nach der der Spieler in der Mehrzahl oder als
// „mein Händler“ fragt, ohne eines beim Namen zu nennen.
type schiffsgruppe struct {
	frage, schiff *regexp.Regexp
	befehl        string
	keine         string
}

var (
	schiffsgruppen = []schiffsgruppe{
		{regexp.MustCompile(`(?i)\b(?:meine?[nm]?|unsere?[nm]?|deine?[nm]?|eure?[nm]?|die|den|my|our|your|the) (?:auto-?)?(?:händlern?|traders?)\b`),
			regexp.MustCompile(`(?i)händler|trader|freight|haul|cargo|transport|fracht`), "auto_trade", "Ich führe gerade keine Händler."},
		{regexp.MustCompile(`(?i)\b(?:meine?[nm]?|unsere?[nm]?|deine?[nm]?|eure?[nm]?|die|den|my|our|your|the) (?:miners?n?|bergbauschiffen?|schürfern?|mining ships?)\b`),
			regexp.MustCompile(`(?i)min(?:er|ing)|bergbau|schürf`), "auto_mine", "Ich führe gerade keine Bergbauschiffe."},
	}
)

func (c *Controller) gefragteArt() *schiffsgruppe {
	if c.deut != nil && c.deut.art == artBefehl || len(c.buch.beimNamen(c.frage)) > 0 {
		return nil
	}
	for i := range schiffsgruppen {
		if schiffsgruppen[i].frage.MatchString(c.frage) {
			return &schiffsgruppen[i]
		}
	}
	return nil
}

func (c *Controller) schiffeDerArt(art *schiffsgruppe) []map[string]any {
	return slices.DeleteFunc(c.gefuehrteListe(), func(s map[string]any) bool {
		return arbeitAus(textFeld(s, "order")) != art.befehl && !art.schiff.MatchString(textFeld(s, "name")+" "+textFeld(s, "class"))
	})
}

// keineDerArt: Fremde Haendler sieht der Begleiter nicht. Er sagt das, statt von
// einem anderen Schiff zu erzaehlen.
func (c *Controller) keineDerArt(art *schiffsgruppe) string {
	text := c.t(art.keine)
	if namen := c.gefuehrteNamen(); namen != "" {
		text += " " + c.t("Für dich führe ich: %s.", namen)
	}
	return text
}

func (c *Controller) berichtUeber(schiffe []map[string]any) string {
	if len(schiffe) == 0 {
		schiffe = nachKennung(c.buch.mitKennung())
	}
	schiffe = slices.DeleteFunc(slices.Clone(schiffe), c.istEigenes)
	kopf := ""
	if gemeint := gemeinteArbeit(c.frage); gemeint != "" && len(c.buch.beimNamen(c.frage)) == 0 {
		// „Läuft der Autohandel noch?“ fragt nur nach denen, die handeln.
		if dabei := slices.DeleteFunc(slices.Clone(schiffe), func(s map[string]any) bool { return arbeitAus(textFeld(s, "order")) != gemeint }); len(dabei) > 0 {
			schiffe = dabei
			kopf = c.t("Ja, das läuft.") + "\n"
		}
	}
	// Beschaedigte zuerst: Bei acht Schiffen nennt das Modell nur die ersten.
	sort.SliceStable(schiffe, func(i, j int) bool { return schiffe[i]["zustand"] != nil && schiffe[j]["zustand"] == nil })
	var zeilen []string
	for _, s := range schiffe[:min(8, len(schiffe))] {
		z := fmt.Sprintf("%v %s", s["name"], c.taetigkeit(s))
		if ort := textFeld(s, "sector_name"); ort != "" && reWoIst.MatchString(c.frage) {
			// „fliegt nach X, Sektor Y“ klingt fuer ein kleines Modell nach Ankunft in X.
			z = c.t("%s ist jetzt im Sektor %s. Es %s", s["name"], ort, c.taetigkeit(s))
		} else if ort != "" {
			z += c.t(", Sektor %s", ort)
		}
		if h, ok := s["hull"].(float64); ok && s["zustand"] != nil {
			z += c.t(", beschädigt, nur noch %.0f Prozent Hülle", h)
		} else if ok && reBefinden.MatchString(c.frage) {
			z += c.t(", unbeschädigt")
		}
		if ladung := c.ladungsText(s["cargo"]); ladung != "" && !strings.Contains(z, ladung) {
			z += c.t(", geladen: %s", ladung) // „Bringt 985 Eis“ sagt es schon
		}
		if frei, ok := s["cargo_free_m3"].(float64); ok && reLaderaum.MatchString(c.frage) {
			z += c.t(", noch %.0f Kubikmeter frei", frei)
		}
		if grund := c.absagen[fmt.Sprint(s["id"])]; grund != "" && arbeitAus(textFeld(s, "order")) == "" {
			z += c.t(", konnte den letzten Befehl nicht ausführen: %s", grund)
		}
		zeilen = append(zeilen, strings.TrimSuffix(z, ".")+".")
	}
	return kopf + strings.Join(zeilen, "\n")
}

var reAutoArbeit = regexp.MustCompile(`(?i)\b(?:auto-?|am |beim |im )(handel|bergbau|bergung|trade|trading|mining|salvag\w*)`)

// gemeinteArbeit: „Autohandel“ oder „am Handel“ ohne Schiffsnamen.
func gemeinteArbeit(frage string) string {
	if m := reAutoArbeit.FindStringSubmatch(frage); m != nil {
		return arbeitAus("auto-" + m[1])
	}
	return ""
}

func (c *Controller) ladungsText(v any) string {
	ladung, _ := v.(map[string]any)
	waren := make([]string, 0, len(ladung))
	for w := range ladung {
		waren = append(waren, w)
	}
	sort.Strings(waren)
	for i, w := range waren {
		waren[i] = fmt.Sprintf("%v %s", ladung[w], c.wareName(w))
	}
	return strings.Join(waren, ", ")
}

var (
	reKauftDort = regexp.MustCompile(`^Nach (.+): kauft (.+)$`)
	reTutEtwas  = regexp.MustCompile(`^(?:Bringt|Holt|Verkauft|Kauft|Baut|Liefert|Sammelt|Repariert|Entlädt|Belädt|Lädt|Fliegt|Wartet|Folgt|Greift|Beschützt|Hält|Schleppt) `)
	reAngelegt  = regexp.MustCompile(`^(?:Angedockt|Unterwegs)\b`)
)

// taetigkeit macht aus „Nach Varna: kauft 59 Eis“ den Rest eines ganzen Satzes.
func (c *Controller) taetigkeit(s map[string]any) string {
	tut := strings.TrimSuffix(strings.TrimSpace(textFeld(s, "doing")), ".")
	arbeit := arbeitAus(textFeld(s, "order"))
	klein := func(t string) string {
		r, n := utf8.DecodeRuneInString(t)
		return string(unicode.ToLower(r)) + t[n:]
	}
	switch {
	case tut == "":
		return c.t("meldet gerade nichts")
	case reArbeitslos.MatchString(tut) && arbeit != "":
		return c.t("arbeitet selbstständig und sucht gerade das nächste Geschäft")
	case reArbeitslos.MatchString(tut):
		return c.t("hat gerade nichts zu tun")
	case c.spracheJetzt() == "en":
		if o := textFeld(s, "order"); o != "" && !strings.Contains(tut, o) {
			return ": " + tut + ", order: " + o
		}
		return ": " + tut
	}
	if m := reKauftDort.FindStringSubmatch(tut); m != nil {
		return "ist unterwegs nach " + m[1] + " und will dort " + m[2] + " kaufen"
	}
	switch {
	case reTutEtwas.MatchString(tut):
		return klein(tut)
	case tut == "Unterwegs" && textFeld(s, "order") != "": // „Was ist ihr Auftrag?“
		return "ist unterwegs, Befehl: " + textFeld(s, "order")
	case reAngelegt.MatchString(tut):
		return "ist " + klein(tut)
	}
	if o := textFeld(s, "order"); o != "" {
		return "hat den Befehl: " + o + " (" + tut + ")"
	}
	return "meldet: " + tut
}
