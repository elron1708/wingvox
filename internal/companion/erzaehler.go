package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// Der Storyteller spricht nie selbst, sondern laesst ueber act Figuren anrufen
// und Schiffe handeln. Ein Cloud-Modell bekommt dafuer die Anleitung des Spiels.
// Ein lokales Modell bekommt nur das, was fuer das eine Ereignis zaehlt: wer
// spricht, was zuletzt gesagt wurde und welche Schiffe da sind.

type figur struct {
	klang                                   string // wie sie spricht, in der Sprache des Spielers
	schluessel, name, titel, wesen, haltung string
	erzaehlt                                []string // Neuigkeiten, die der Spieler von ihr schon kennt
	gesagt                                  []string // die letzten Worte zwischen Figur und Spieler
	stumm                                   bool     // tot oder fort, das Spiel laesst sie nicht mehr sprechen
}

type erzaehler struct {
	spieler, sprache, vergangenheit string
	wuensche                        string
	neuigkeiten                     []string // was gerade in der Galaxie geschieht, das Neueste zuerst
	figuren                         map[string]*figur
	begleiter                       map[string]bool // Begleiter des Spielers sind keine Figuren
	ziel                            string          // wer im aktuellen Ereignis antworten soll
	letzteSzene                     time.Time
	letztesBuch                     time.Time
	verstummt                       bool // die Figur dieser Szene ist tot, gleich spricht eine andere
	schiffeDran                     bool // ruhige Szenen wechseln zwischen Figur und Schiff
	letzterFehler                   string
	schreibtBuch                    bool // gerade entsteht die Zusammenfassung, kein Funkspruch
	festgefahren                    bool
	laune                           int                  // reihum durch gefechtsLaunen
	zusatz                          map[string]any       // Felder, die zum naechsten call gehoeren
	schiffskurs                     map[string]any       // order, der auf eine Zusage folgt
	anlass                          int                  // reihum durch meldeAnlaesse
	imGefecht                       bool                 // nur ein Funkspruch, sonst nichts
	letztesGefecht                  time.Time            // damit nicht jeder Treffer einen Spruch ausloest
	meldungen                       map[string]time.Time // Nachrichten, die schon ueber den Sender gingen
}

const (
	gefechtsPause = 45 * time.Second
	storyPause    = 2 * time.Minute // Abstand zwischen zwei Szenen, nach denen niemand gefragt hat
	meldungsPause = 30 * time.Minute
	buchPause     = 10 * time.Minute // Abstand zwischen zwei Zusammenfassungen
)

// gefuehrterErzaehler: Storyteller auf einem lokalen Modell.
func (c *Controller) gefuehrterErzaehler() bool {
	return IstStorytellerName(c.cfg.BegleiterName) && c.istLokal()
}

func textFeld(m map[string]any, namen ...string) string {
	for _, n := range namen {
		if s, ok := m[n].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// lerne sammelt Figuren, Wuensche und Namen aus jeder Antwort des Spiels.
func (e *erzaehler) lerne(raw string) {
	var doc any
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) == nil {
		e.suche(doc, false)
	}
}

func (e *erzaehler) suche(v any, inFiguren bool) {
	switch x := v.(type) {
	case []any:
		for _, el := range x {
			e.suche(el, inFiguren)
		}
	case map[string]any:
		schluessel := textFeld(x, "person")
		if inFiguren && schluessel == "" {
			schluessel = textFeld(x, "key")
		}
		if name := textFeld(x, "name"); schluessel != "" && name != "" {
			e.merkeFigur(schluessel, name, x)
		}
		if n := textFeld(x, "players_name"); n != "" {
			e.spieler = n
			e.sprache = textFeld(x, "language")
			e.vergangenheit = textFeld(x, "players_own_past")
			var w []string
			for _, k := range []string{"combat", "intrigue_and_betrayal", "politics_and_war", "discovery_and_mystery", "trade_and_business"} {
				if s := textFeld(x, k); s != "" {
					w = append(w, k+": "+s)
				}
			}
			e.wuensche = strings.Join(w, ", ")
		}
		if hier, ok := x["companions_here"].([]any); ok {
			for _, n := range hier {
				if e.begleiter == nil {
					e.begleiter = map[string]bool{}
				}
				e.begleiter[strings.ToLower(fmt.Sprint(n))] = true
			}
		}
		for k, el := range x {
			e.suche(el, k == "people" || k == "cast")
		}
		if who, ok := x["who"].(map[string]any); ok && strings.HasPrefix(strings.ToLower(textFeld(x, "their_fate")), "dead") {
			if f := e.figuren[textFeld(who, "person")]; f != nil {
				f.stumm = true
			}
		}
	}
}

func (e *erzaehler) merkeFigur(schluessel, name string, x map[string]any) {
	if e.figuren == nil {
		e.figuren = map[string]*figur{}
	}
	f := e.figuren[schluessel]
	if f == nil {
		f = &figur{schluessel: schluessel}
		e.figuren[schluessel] = f
	}
	f.name = name
	if strings.HasPrefix(strings.ToLower(textFeld(x, "their_fate")), "dead") {
		f.stumm = true
	}
	if t := textFeld(x, "title"); t != "" {
		f.titel = t
	}
	if w := textFeld(x, "nature"); w != "" {
		if w != f.wesen {
			f.klang = ""
		}
		f.wesen = w
	}
	for _, k := range []string{"regard_for_player", "regard_for_strangers"} {
		if n, ok := x[k].(float64); ok {
			switch {
			case n <= -20:
				f.haltung = magNicht
			case n >= 20:
				f.haltung = "mag den Spieler"
			default:
				f.haltung = "steht dem Spieler neutral gegenüber"
			}
			break
		}
	}
	for _, k := range []string{"last_words", "last_words_newest_last"} {
		worte, ok := x[k].([]any)
		if !ok || len(worte) == 0 {
			continue
		}
		f.gesagt = nil
		for _, w := range worte {
			zeile := reZeitmarke.ReplaceAllString(fmt.Sprint(w), "")
			if rest, ich := strings.CutPrefix(zeile, "me: "); ich {
				zeile = name + ": " + rest
			}
			f.merke(KuerzeText(zeile, 160))
		}
	}
}

func (f *figur) merke(zeile string) {
	if n := len(f.gesagt); n > 0 && f.gesagt[n-1] == zeile {
		return
	}
	f.gesagt = append(f.gesagt, zeile)
	if len(f.gesagt) > 5 {
		f.gesagt = f.gesagt[len(f.gesagt)-5:]
	}
}

// ganzeSaetze kuerzt am Satzende. Halbe Saetze spinnt ein kleines Modell weiter.
// reSatzende: Der Punkt in „60.700“ beendet keinen Satz.
var reSatzende = regexp.MustCompile(`[.!?](?:\s|$)`)

func ganzeSaetze(text string, laenge int) string {
	text = strings.TrimSpace(text)
	if len([]rune(text)) <= laenge {
		return text
	}
	kurz := string([]rune(text)[:laenge])
	if enden := reSatzende.FindAllStringIndex(kurz, -1); len(enden) > 0 {
		return kurz[:enden[len(enden)-1][0]+1]
	}
	return KuerzeText(text, laenge)
}

func (f *figur) kurz(laenge int) string {
	teile := []string{f.name}
	if f.titel != "" && !(f.klang != "" && strings.ContainsAny(f.titel, "0123456789")) {
		teile[0] += ", " + f.titel
	}
	if f.klang != "" && laenge > 0 {
		teile[0] += ": " + f.klang
		if f.haltung != "" {
			teile[0] += ", " + f.haltung
		}
		return teile[0]
	}
	teile[0] += " (person: " + f.schluessel + ")"
	if f.wesen != "" && laenge > 0 {
		teile = append(teile, strings.TrimSuffix(ganzeSaetze(f.wesen, laenge), "."))
	}
	if f.haltung != "" {
		teile = append(teile, f.haltung)
	}
	return strings.Join(teile, ". ")
}

// hatGesagt erkennt einen Satz, den die Figur gerade erst gesagt hat, und das
// blosse Nachsprechen dessen, was der Spieler gesagt hat.
func (f *figur) hatGesagt(text string) bool {
	gleich := func(s string) string { return strings.Join(reWort.FindAllString(strings.ToLower(s), -1), " ") }
	neu := gleich(text)
	for _, zeile := range f.gesagt {
		if _, alt, ok := strings.Cut(zeile, ": "); ok && len(neu) > 12 && gleich(alt) == neu {
			return true
		}
	}
	return false
}

// findeFigur loest Schluessel, Namen oder Nachnamen zur bekannten Figur auf.
func (e *erzaehler) findeFigur(wer string) *figur {
	wer = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(wer), "@"))
	if wer == "" {
		return nil
	}
	schluessel := make([]string, 0, len(e.figuren))
	for k := range e.figuren {
		if strings.EqualFold(k, wer) {
			return e.figuren[k]
		}
		schluessel = append(schluessel, k)
	}
	sort.Strings(schluessel)
	var treffer *figur
	for _, k := range schluessel {
		f := e.figuren[k]
		name := strings.ToLower(f.name)
		if name == wer {
			return f
		}
		worte := strings.Fields(name)
		if gesucht := strings.Fields(wer); len(worte) > 0 && len(gesucht) > 0 && len(gesucht[len(gesucht)-1]) > 3 &&
			(worte[len(worte)-1] == gesucht[len(gesucht)-1] || worte[0] == gesucht[0]) {
			if treffer != nil {
				return nil // zwei Figuren kommen infrage
			}
			treffer = f
		}
	}
	return treffer
}

// ---------- Welche Ereignisse eine Szene brauchen ----------

var (
	// reWartetAufAntwort: Der Spieler hat gesprochen, geschrieben oder geschossen.
	reWartetAufAntwort = regexp.MustCompile(`(?i)hail|answer|wrote|berth|spoken|talks_to|attack|surrender`)
	reWort             = regexp.MustCompile(`[\p{L}\d]+`)
	reZeitmarke        = regexp.MustCompile(`^\[[^\]]*\]\s*`)
	reLandeerlaubnis   = regexp.MustCompile(`(?i)berth|clearance`)
)

// spielerWorte liest, was der Spieler im Ereignis gesagt hat.
func spielerWorte(ev map[string]any) string {
	return textFeld(ev, "they_said", "said", "words", "text", "says", "answer", "in_their_words", "message", "the_player_said")
}

// erzaehlauftrag macht aus einem Ereignis eine klare Aufgabe. Leer heisst: Es
// gibt gerade nichts zu erzaehlen.
func (c *Controller) erzaehlauftrag(ctx context.Context, tools []mcp.Tool, raw string, jetzt time.Time) string {
	e := &c.erz
	e.ziel, e.letzterFehler, e.festgefahren, e.schreibtBuch, e.imGefecht = "", "", false, false, false
	e.zusatz, e.schiffskurs, e.verstummt = nil, nil, false
	var doc struct {
		Events    []map[string]any `json:"events"`
		Overheard []map[string]any `json:"overheard"`
		Moment    map[string]any   `json:"moment"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return ""
	}
	c.merkeNeuigkeiten(doc.Events, doc.Overheard, doc.Moment)
	var antworten, buch, ruhig map[string]any
	zerstoert := map[any]bool{}
	for _, ev := range doc.Events {
		if textFeld(ev, "event") == "ship_destroyed" {
			zerstoert[ev["ship"]] = true
		}
	}
	for _, ev := range doc.Events {
		typ := textFeld(ev, "event")
		switch {
		case ev["ship"] != nil && zerstoert[ev["ship"]]:
			// Wer mit seinem Schiff untergegangen ist, funkt nicht mehr.
		case typ == "attacked" && jetzt.Sub(e.letztesGefecht) < gefechtsPause:
			// Im Gefecht zaehlt Ruhe im Funk mehr als ein Spruch je Treffer.
		case reWartetAufAntwort.MatchString(typ):
			antworten = ev
		case typ == "keep_the_book":
			buch = ev
		case ev["who"] != nil || ruhig == nil:
			ruhig = ev
		}
	}
	aufgabe := ""
	var ereignis map[string]any
	switch {
	case antworten != nil:
		ereignis = antworten
		if textFeld(antworten, "event") == "attacked" {
			e.letztesGefecht = jetzt
		}
		c.lerneKlang(ctx, c.sprecher(antworten))
		aufgabe = c.antwortAufgabe(antworten)
	case kiIstLangsam(jetzt):
		return "" // der Spieler wartet sonst auf seine Antwort
	case buch != nil && jetzt.Sub(e.letztesBuch) > buchPause:
		e.letztesBuch = jetzt
		return c.buchAufgabe(ctx, tools)
	case ruhig != nil:
		frei, _ := doc.Moment["next_call_out_of_the_blue_in_seconds"].(float64)
		if frei > 0 || jetzt.Sub(e.letzteSzene) < storyPause {
			return ""
		}
		ereignis = ruhig
		aufgabe = c.ruhigeAufgabe(ctx, tools, ruhig, doc.Moment)
	}
	if aufgabe == "" {
		return ""
	}
	return c.t("Gerade passiert:") + "\n" + c.ereignisText(ereignis) + "\n" + c.erzaehlLage(doc.Moment) + "\n" + aufgabe
}

// ereignisText sagt die haeufigen Ereignisse in einfachen Worten. Aus dem
// englischen Rohtext reimt sich ein kleines Modell sonst etwas zusammen.
func (c *Controller) ereignisText(ev map[string]any) string {
	f, spieler := c.sprecher(ev), c.erz.nameDesSpielers()
	text := ""
	switch typ := textFeld(ev, "event"); {
	case typ == "docked" && textFeld(ev, "name") != "":
		return c.t("%s hat gerade an der Station %s angedockt.", spieler, textFeld(ev, "name"))
	case missionsAnlass[typ] != "" && textFeld(ev, "title") != "":
		return c.t(missionsAnlass[typ], spieler, textFeld(ev, "title"))
	case f == nil:
	case typ == "attacked":
		text = c.t("%s hat auf %s geschossen und getroffen.", spieler, f.name)
		if ev["they_were_enemies"] == true {
			text += " " + c.t("Die beiden waren schon vorher Feinde.")
		}
		if h, ok := ev["hull"].(float64); ok {
			text += " " + c.t("Die Hülle von %s steht bei %v Prozent.", f.name, h)
		}
		if strings.Contains(textFeld(ev, "what_they_could_offer"), "cannot yield") {
			text += " " + c.t("Aufgeben kann diese Figur nicht, sie hat nur Worte.")
		}
	case typ == "answered" && spielerWorte(ev) != "":
		if frage := textFeld(ev, "they_were_asked"); frage != "" {
			text = c.t("%s hatte gesagt: „%s“", f.name, KuerzeText(frage, 200)) + "\n"
		}
		text += c.t("%s antwortet jetzt: „%s“", spieler, KuerzeText(spielerWorte(ev), 300))
	}
	if text == "" {
		return KuerzeText(schlankesEreignis(ev), 900)
	}
	var neues []string
	for _, z := range alsListe(ev["their_logbook_lately"]) {
		if n, ok := strings.CutPrefix(fmt.Sprint(z), "Nachrichten: "); ok && len(neues) < 3 {
			neues = append(neues, KuerzeText(n, 130))
		}
	}
	if len(neues) > 0 && !reWillWissen.MatchString(spielerWorte(ev)+" "+textFeld(ev, "they_were_asked")) {
		text += "\n" + c.t("Darüber redet man gerade:") + " " + strings.Join(neues, " ")
	}
	return text
}

// schlankesEreignis laesst weg, was die Figurenbeschreibung schon sagt.
func schlankesEreignis(ev map[string]any) string {
	kurz := map[string]any{}
	for k, v := range ev {
		if k != "who" && k != "their_logbook_lately" && k != "players_honor" {
			kurz[k] = v
		}
	}
	b, _ := json.Marshal(kurz)
	return string(b)
}

func (c *Controller) sprecher(ev map[string]any) *figur {
	e := &c.erz
	if who, ok := ev["who"].(map[string]any); ok {
		if f := e.findeFigur(textFeld(who, "person", "key", "name")); f != nil {
			return f
		}
	}
	return e.findeFigur(textFeld(ev, "person", "to", "from", "key"))
}

func (c *Controller) antwortAufgabe(ev map[string]any) string {
	f := c.sprecher(ev)
	text := ""
	if f != nil && f.stumm {
		return ""
	}
	if f != nil && textFeld(ev, "event") == "attacked" {
		c.erz.ziel = f.schluessel
		f.haltung = magNicht
		return c.gefechtsAufgabe(f)
	}
	if f != nil {
		c.erz.ziel = f.schluessel
		worte := spielerWorte(ev)
		// Frage und Antwort stehen schon im Ereignis. Aeltere Saetze wuerde ein
		// kleines Modell nur weiterspinnen.
		if len(f.gesagt) > 0 && textFeld(ev, "they_were_asked") == "" {
			text += c.t("Zuletzt gesagt:") + " " + strings.Join(f.gesagt, " / ") + "\n"
		}
		if worte != "" {
			f.merke(c.erz.nameDesSpielers() + ": " + KuerzeText(worte, 160))
		}
		text += c.t("Aufgabe: Schreib, was diese Figur jetzt antwortet: %s.", f.kurz(130))
		if worte != "" {
			text += " " + c.antwortPlan(ev, f, worte) + " " + c.t("Höchstens zwei kurze Sätze, danach nichts Neues anfangen.")
		}
	} else {
		text = c.t("Aufgabe: Antworte sofort mit einem call als die Figur, die hier angesprochen wurde.")
	}
	willLanden := ev["asks_for_a_berth"] == true || reLandeerlaubnis.MatchString(textFeld(ev, "event"))
	if f == nil {
		if willLanden {
			text += " " + c.t("Der Spieler bittet um Landeerlaubnis: Setze im selben call clearance auf granted, außer das Ereignis sagt, dass es unmöglich ist.")
		}
		return text
	}
	// Alles Technische ergaenzt Wingvox, das Modell schreibt nur die Worte.
	if willLanden {
		c.erz.zusatz = map[string]any{"clearance": "granted"}
		text += " " + c.t("Sie erteilt die Landeerlaubnis.")
	}
	worte := spielerWorte(ev)
	if reBistDuKI.MatchString(worte) {
		c.erz.zusatz = map[string]any{"out_of_story": true}
		return c.t("Aufgabe: Der Mensch fragt ernsthaft, ob hier eine KI spricht. Sag ehrlich und freundlich in einem Satz ja.")
	}
	for _, k := range schiffskurse {
		if ev["ship"] == nil || !k.re.MatchString(worte) {
			continue
		}
		if f.haltung == magNicht && k.order != "leave" {
			text += " " + c.t("Sie lehnt das ab.")
		} else {
			text += " " + c.t("Sie sagt das zu und tut es.")
			c.erz.schiffskurs = map[string]any{"do": "order", "ship": ev["ship"], "order": k.order}
			if k.order == "follow" || k.order == "guard" {
				c.erz.schiffskurs["target"] = "player"
			}
		}
		break
	}
	return text
}

const magNicht = "kann den Spieler nicht leiden"

var (
	reBistDuKI = regexp.MustCompile(`(?i)\b(?:bist du|sind sie|rede ich mit|spreche ich mit|are you|am i talking to)\b.{0,25}\b(?:ki|k\.i\.|ai|bot|chatbot|computer|programm|program|echte?r? mensch|real (?:person|human))\b`)

	// schiffskurse: was der Spieler von einem fremden Schiff verlangen kann.
	schiffskurse = []struct {
		re    *regexp.Regexp
		order string
	}{
		{regexp.MustCompile(`(?i)\b(?:folg\w* mir|komm\w* mit|flieg\w* mit mir|follow me|come with me)\b`), "follow"},
		{regexp.MustCompile(`(?i)\b(?:beschütz\w* mich|begleite\w* mich|gib mir deckung|protect me|escort me|cover me)\b`), "guard"},
		{regexp.MustCompile(`(?i)\b(?:halt\w* an|bleib\w* (?:stehen|hier)|stopp?|hold position)\b`), "hold"},
		{regexp.MustCompile(`(?i)\b(?:verschwinde\w*|hau\w* ab|zieh\w* ab|flieg\w* weg|verzieh\w* dich|leave|go away|get lost)\b`), "leave"},
	}
)

// gefechtsLaunen: Eine Aufzaehlung wie „Trotz, Fluch oder Handel“ liest ein
// kleines Modell woertlich vor. Deshalb bekommt es immer genau eine Absicht.
var gefechtsLaunen = []string{
	"Sie flucht über den Treffer und kündigt %s an, zurückzuschießen.",
	"Sie fordert %s auf, sofort abzudrehen.",
	"Sie verspottet %s, weil der Schuss kaum gekratzt hat.",
	"Sie ist fassungslos, dass %s wirklich schießt.",
	"Sie warnt %s: Beim nächsten Treffer wird es ernst.",
}

func (c *Controller) gefechtsAufgabe(f *figur) string {
	e := &c.erz
	laune := gefechtsLaunen[e.laune%len(gefechtsLaunen)]
	e.laune++
	e.imGefecht = true
	return c.t("Aufgabe: Schreib, was diese Figur jetzt funkt: %s.", f.kurz(130)) + " " + c.t(laune, e.nameDesSpielers()) + " " +
		c.t("Ein einziger kurzer Satz, mitten im Gefecht.")
}

// ruhigeAufgabe fuellt eine stille Minute: Wer gerade beteiligt ist, meldet
// sich, sonst wechseln sich Schiffe und bekannte Figuren ab.
func (c *Controller) ruhigeAufgabe(ctx context.Context, tools []mcp.Tool, ev, moment map[string]any) string {
	e := &c.erz
	absicht := missionsAbsicht[textFeld(ev, "event")]
	if absicht != "" {
		absicht = c.t(absicht, e.nameDesSpielers())
	}
	if f := c.sprecher(ev); f != nil && !f.stumm {
		c.lerneKlang(ctx, f)
		e.ziel = f.schluessel
		return strings.TrimSpace(c.t("Aufgabe: Schreib, womit sich diese Figur jetzt meldet, passend zu dem, was gerade passiert ist: %s.", f.kurz(130)) + " " + absicht)
	}
	// Wer ihn nicht leiden kann, gratuliert ihm nicht.
	if liste := slices.DeleteFunc(e.bekannteFiguren(), func(f *figur) bool { return f.haltung == magNicht }); absicht != "" && len(liste) > 0 {
		f := liste[e.anlass%min(4, len(liste))]
		c.lerneKlang(ctx, f)
		e.anlass++
		e.ziel = f.schluessel
		return c.t("Aufgabe: Schreib, womit sich diese Figur jetzt meldet: %s.", f.kurz(130)) + " " + c.t("Sie hat davon gehört.") + " " + absicht
	}
	e.schiffeDran = !e.schiffeDran
	if e.schiffeDran && moment["in_flight"] == true {
		if schiffe := c.schiffeImSektor(ctx, tools, moment["sector"]); schiffe != "" {
			return c.t("Schiffe in der Nähe:") + " " + schiffe + "\n" +
				c.t("Aufgabe: Lass eines dieser Schiffe etwas tun, das der Spieler bemerkt (order), oder lass mit spawn ein bis zwei neue Schiffe einer dieser Fraktionen kommen (class wie in der Liste, near: player, order und to).")
		}
	}
	liste := e.bekannteFiguren()
	if len(liste) == 0 {
		return ""
	}
	f := liste[e.anlass%min(4, len(liste))]
	c.lerneKlang(ctx, f)
	anlass := c.t(meldeAnlaesse[e.anlass%len(meldeAnlaesse)], e.nameDesSpielers())
	e.anlass++
	e.ziel = f.schluessel
	if n := c.wasLosIst(f); n != "" {
		anlass = c.t("Sie erzählt %s jetzt genau diese Neuigkeit in eigenen Worten: „%s“", e.nameDesSpielers(), n)
	}
	return c.t("Aufgabe: Schreib, womit sich diese Figur jetzt meldet: %s.", f.kurz(130)) + " " + anlass
}

// missionsAnlass und missionsAbsicht: Aus dem englischen Rohtext wusste das
// Modell nicht, wer den Auftrag vergibt und wer ihn erfuellt.
var missionsAnlass = map[string]string{
	"mission_accepted":  "%s hat gerade den Auftrag „%s“ übernommen.",
	"mission_completed": "%s hat gerade den Auftrag „%s“ erfolgreich erledigt.",
	"mission_failed":    "%s hat den Auftrag „%s“ nicht geschafft.",
}

var missionsAbsicht = map[string]string{
	"mission_accepted":  "Sie wünscht %s viel Erfolg dabei.",
	"mission_completed": "Sie lobt %s für die gute Arbeit.",
	"mission_failed":    "Sie bedauert, dass es nicht geklappt hat, und macht %s Mut.",
}

// meldeAnlaesse geben einer ruhigen Minute genau einen Anlass vor.
var meldeAnlaesse = []string{
	"Sie grüßt %s kurz und klagt in ihrer Art über einen langen Arbeitstag.",
	"Sie fragt %s, ob in der Gegend alles ruhig ist.",
	"Sie wünscht %s in ihrer Art einen guten Flug.",
}

func (e *erzaehler) bekannteFiguren() []*figur {
	var liste []*figur
	for _, f := range e.figuren {
		if !f.stumm {
			liste = append(liste, f)
		}
	}
	sort.Slice(liste, func(i, j int) bool {
		if len(liste[i].gesagt) != len(liste[j].gesagt) {
			return len(liste[i].gesagt) > len(liste[j].gesagt)
		}
		return liste[i].schluessel < liste[j].schluessel
	})
	return liste
}

// bekannte listet die Figuren, mit denen der Spieler schon zu tun hatte, zuerst.
func (e *erzaehler) bekannte(n int) string {
	liste := e.bekannteFiguren()
	var zeilen []string
	for _, f := range liste[:min(n, len(liste))] {
		z := "- " + f.kurz(140)
		if len(f.gesagt) > 0 {
			z += ". " + f.gesagt[len(f.gesagt)-1]
		}
		zeilen = append(zeilen, z)
	}
	return strings.Join(zeilen, "\n")
}

func (c *Controller) schiffeImSektor(ctx context.Context, tools []mcp.Tool, sektor any) string {
	tool, ok := FindeTool(tools, "see")
	if !ok || sektor == nil {
		return ""
	}
	res, err := c.host.CallTool(ctx, tool.Name, map[string]any{"what": "ships", "sector": fmt.Sprint(sektor)})
	if err != nil || res == nil || res.IsError {
		return ""
	}
	if _, fehler := mcpFehlerAusText(res.Text()); fehler {
		return ""
	}
	return KuerzeText(kompaktesJSON(res.Text()), 1400)
}

func (c *Controller) buchAufgabe(ctx context.Context, tools []mcp.Tool) string {
	geschehen := ""
	if tool, ok := FindeTool(tools, "story"); ok {
		if res, err := c.host.CallTool(ctx, tool.Name, map[string]any{"part": "happened"}); err == nil && res != nil && !res.IsError {
			geschehen = KuerzeText(eigeneErlebnisse(res.Text()), 1800)
		}
	}
	text := ""
	if geschehen != "" {
		text = c.t("Was geschehen ist:") + " " + geschehen + "\n"
	}
	if b := c.erz.bekannte(4); b != "" {
		text += c.t("Figuren:") + "\n" + b + "\n"
	}
	c.erz.schreibtBuch = true
	return text + c.t("Aufgabe: Schreib in drei bis fünf Sätzen auf, was %s bisher erlebt hat. Nur der fertige Text, in der Vergangenheit.", c.erz.nameDesSpielers())
}

var reNichtSelbst = regexp.MustCompile(`sector_owner_changed|ship_discovered|station_destroyed|payday`)

// eigeneErlebnisse laesst weg, was nur irgendwo in der Galaxie geschah. Sonst
// macht das Modell daraus Reisen und Taten des Spielers.
func eigeneErlebnisse(raw string) string {
	var doc map[string]any
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return kompaktesJSON(raw)
	}
	var zeilen []string
	for _, z := range alsListe(doc["happened_newest_first"]) {
		if s, ok := z.(string); ok && !reNichtSelbst.MatchString(s) {
			zeilen = append(zeilen, reZeitmarke.ReplaceAllString(s, ""))
		}
	}
	if len(zeilen) == 0 {
		return kompaktesJSON(raw)
	}
	return "newest first: " + strings.Join(zeilen, "; ")
}

func (e *erzaehler) nameDesSpielers() string {
	if e.spieler != "" {
		return e.spieler
	}
	return "Captain"
}

func (c *Controller) erzaehlLage(moment map[string]any) string {
	e := &c.erz
	text := c.t("Der Spieler heißt %s", e.nameDesSpielers())
	if ort := textFeld(moment, "sector_name"); ort != "" {
		text += c.t(", ist im Sektor %s", ort)
	}
	if moment["in_flight"] == true {
		text += c.t(" und fliegt")
	}
	text += "."
	if e.wuensche != "" && e.ziel == "" {
		text += " " + c.t("Er wünscht sich: %s.", e.wuensche)
	}
	return text
}

// systemPromptBuch: Die Zusammenfassung ist ein einfacher Text ohne Werkzeug.
func (c *Controller) systemPromptBuch() string {
	return "Du führst das Logbuch zum Weltraumspiel GALAXY UNWRITTEN. Die Hauptperson heißt " + c.erz.nameDesSpielers() + ", alle anderen sind nur Bekannte. Schreib kurz und lebendig nach, was geschehen ist. Erfinde nichts dazu, nenne keine Nummern und keine Schlüssel. Sprache: " + c.spielerSprache() + ".\n"
}

// systemPromptFigur: Steht fest, wer spricht, schreibt das Modell nur die Worte.
// Wörtliche Rede in einem Roman: So schreibt ein kleines Modell ganze, natürliche
// Sätze. „Funkspruch“ verleitet es zu Telegrammstil ohne Satzzeichen.
func (c *Controller) systemPromptFigur() string {
	sprache, name := c.spielerSprache(), c.erz.nameDesSpielers()
	if strings.HasPrefix(strings.ToLower(sprache), "german") {
		sprache = "Deutsch. Die Figur duzt"
	}
	return "Du schreibst die wörtliche Rede für einen spannenden Weltraumroman. " + name + " ist die Hauptfigur, die andere Figur spricht mit " + name + " über Funk.\n" +
		"rede ist das, was die Figur sagt: ein bis zwei kurze, ganze, sprachlich richtige Sätze mit Satzzeichen, lebendig und so, wie Menschen wirklich reden. Sprache: " + sprache + ".\n" +
		"Die Beschreibung der Figur bestimmt nur, wie sie klingt. Sie ist kein Thema. Erfinde keine Orte, Schätze, Geheimnisse oder Versprechen.\n" +
		"Nichts Sexuelles, keine echten Personen, keine Hetze.\n"
}

var redeForm = json.RawMessage(`{"type":"object","properties":{"rede":{"type":"string"}},"required":["rede"]}`)

// lerneKlang fasst das englische Wesen einer Figur einmal in wenigen Worten der
// eigenen Sprache zusammen. Aus der langen Beschreibung macht ein kleines Modell
// sonst jedes Mal ein Gesprächsthema.
func (c *Controller) lerneKlang(ctx context.Context, f *figur) {
	if f == nil || f.wesen == "" || f.klang != "" || !c.gefuehrterErzaehler() {
		return
	}
	system := c.t("Beschreibe in drei bis fünf deutschen Eigenschaftswörtern, wie diese Person klingt, wenn sie spricht. Nur die Wörter, mit Komma getrennt.")
	klang := strings.Trim(c.kurzeAnfrage(ctx, "klang", system, ganzeSaetze(f.wesen, 260), nil, 40), " .\n")
	if strings.Count(klang, " ") <= 8 && !strings.ContainsAny(klang, "{}\n") {
		f.klang = klang
	}
}

func (c *Controller) spielerSprache() string {
	if c.erz.sprache != "" {
		return c.erz.sprache
	}
	return map[string]string{"en": "English", "de": "German (de)"}[c.spracheJetzt()]
}

// SystemPromptErzaehler ist die kurze Anleitung fuer lokale Modelle.
func (c *Controller) systemPromptErzaehler() string {
	sprache := c.spielerSprache()
	return "Du lenkst im Weltraumspiel GALAXY UNWRITTEN alle fremden Figuren und Schiffe. Der Spieler hört und sieht nur sie, dich bemerkt er nie.\n" +
		"1. Antworte nur mit dem JSON für act. Jede Aktion ist ein flaches Objekt, alle Angaben stehen direkt neben do.\n" +
		"   Beispiel Funk: {\"actions\":[{\"do\":\"call\",\"person\":\"st12_dock\",\"text\":\"…\",\"regard_by\":2,\"remember\":\"…\"}]}\n" +
		"   Beispiel Schiff: {\"actions\":[{\"do\":\"order\",\"ship\":123,\"order\":\"follow\",\"target\":\"player\"}]}\n" +
		"2. text ist das, was die Figur zum Spieler sagt: ein bis zwei kurze gesprochene Sätze, höchstens 160 Zeichen, in ihrer eigenen Art. Schreib nie, was der Spieler sagt.\n" +
		"3. Alles, was der Spieler hört oder liest, ist in dieser Sprache: " + sprache + ".\n" +
		"4. Nenne nur Orte, Schiffe und Ereignisse, die hier stehen. Geh auf das ein, was der Spieler wirklich gesagt hat, und wiederhole dich nicht. Die Beschreibung der Figur bestimmt nur ihren Ton, sie ist kein Gesprächsthema.\n" +
		"   Jeder Satz muss für sich verständlich sein. Erfinde keine Geheimnisse, Konten, Schätze oder Versprechen.\n" +
		"5. Schreib nie „der Spieler“ oder „the player“ in text, sondern seinen Namen, Captain oder du.\n" +
		"6. Nichts Sexuelles, keine echten Personen, keine Hetze. Fragt der Mensch ernsthaft, ob eine KI spricht, sag ehrlich ja und setze out_of_story auf true.\n"
}

// erzaehlWerkzeug zeigt dem Modell die Felder einzeln. Das Spiel nennt sie nur
// im Fliesstext; kleine Modelle packen dann alles in ein Feld „needs“.
func erzaehlWerkzeug() []provider.ToolDef {
	return []provider.ToolDef{{
		Name:        "act",
		Description: "Lässt Figuren sprechen und Schiffe handeln. Eine bis drei Aktionen, der Reihe nach.",
		Schema: json.RawMessage(`{"type":"object","properties":{"actions":{"type":"array","items":{"type":"object","properties":{` +
			`"do":{"type":"string","enum":["call","message","order","spawn","honor"],"description":"call: Figur funkt den Spieler an. message: Figur schreibt einen Brief. order: lenkt ein fremdes Schiff. spawn: neue Schiffe. honor: Ruf des Spielers"},` +
			`"person":{"type":"string","description":"call, message: Schlüssel der Figur, zum Beispiel st12_dock"},` +
			`"text":{"type":"string","description":"call, message: die Worte selbst"},` +
			`"subject":{"type":"string","description":"message: Betreff"},` +
			`"regard_by":{"type":"integer","description":"call: ändert die Meinung der Figur, -10 bis 10"},` +
			`"remember":{"type":"string","description":"call: eine Tatsache, die sich die Figur merkt"},` +
			`"clearance":{"type":"string","enum":["granted","refused"],"description":"call: nur wenn um Landeerlaubnis gebeten wurde"},` +
			`"holds_fire":{"type":"boolean","description":"call: true, wenn die Figur aufhört zu schießen und auf Antwort wartet"},` +
			`"open":{"type":"boolean","description":"call: false, wenn das Gespräch zu Ende ist"},` +
			`"out_of_story":{"type":"boolean"},` +
			`"ship":{"type":"integer","description":"order: Nummer des Schiffs"},` +
			`"order":{"type":"string","enum":["hold","go","attack","follow","guard","dock","leave","free"],"description":"order, spawn: was das Schiff tut"},` +
			`"target":{"type":"string","description":"order: player oder Nummer eines Schiffs"},` +
			`"station":{"type":"integer","description":"order dock: Nummer der Station"},` +
			`"faction":{"type":"string","description":"spawn"},"class":{"type":"string","description":"spawn: Schiffsklasse"},"count":{"type":"integer","description":"spawn: 1 oder 2"},` +
			`"near":{"type":"string","description":"spawn: player"},"to":{"type":"string","description":"spawn: Ziel des Befehls, zum Beispiel player"},` +
			`"by":{"type":"integer","description":"honor: -12 bis 12"},"why":{"type":"string","description":"honor: Grund in einem Satz"}` +
			`},"required":["do"]}}},"required":["actions"]}`),
	}}
}

// ---------- Aktionen berichtigen, bevor sie ins Spiel gehen ----------

var (
	reThePlayers  = regexp.MustCompile(`(?i)\bthe player['’]s\b`)
	reThePlayer   = regexp.MustCompile(`(?i)\bthe player\b`)
	reDerSpieler  = regexp.MustCompile(`\b(?:[Dd]er|[Dd]en|[Dd]em) Spieler\b`)
	reEnglischeWo = regexp.MustCompile(`(?i)\b(?:the|you|your|and|have|with|this|that|are|is|we)\b`)
	reDeutscheWo  = regexp.MustCompile(`(?i)\b(?:der|die|das|du|dein|ich|und|ist|sie|nicht|ein|eine|wir|mit)\b`)
)

// klammerfelder: Darin verpacken Modelle die Angaben, weil die Aktionsliste des
// Spiels sie unter „needs“ auffuehrt.
var klammerfelder = []string{"needs", "arguments", "args", "parameters", "params", "fields", "data"}

func (c *Controller) ohneSpielerwort(s string, sichtbar bool) string {
	name := c.erz.nameDesSpielers()
	genitiv := name + "s"
	if strings.HasSuffix(name, "s") {
		genitiv = name + "'"
	}
	s = reThePlayers.ReplaceAllString(s, genitiv)
	s = reThePlayer.ReplaceAllString(s, name)
	if sichtbar {
		s = reDerSpieler.ReplaceAllString(s, name)
	}
	return s
}

// richteAktionen bringt die Aktionen in die Form, die das Spiel annimmt.
// problem erklaert dem Modell, was es selbst besser machen muss.
func (c *Controller) richteAktionen(args map[string]any) (problem string) {
	if s, ok := args["actions"].(string); ok {
		var v any
		if json.Unmarshal([]byte(s), &v) == nil {
			args["actions"] = v
		}
	}
	if einzel, ok := args["actions"].(map[string]any); ok {
		args["actions"] = []any{einzel}
	}
	if _, da := args["actions"]; !da && args["do"] != nil {
		aktion := map[string]any{}
		for k, v := range args {
			if k != "pilot" && k != "then_wait" {
				aktion[k] = v
				delete(args, k)
			}
		}
		args["actions"] = []any{aktion}
	}
	liste, _ := args["actions"].([]any)
	gut := make([]any, 0, len(liste))
	doppelt := false
	for _, el := range liste {
		a, ok := el.(map[string]any)
		if !ok {
			continue
		}
		for _, k := range klammerfelder {
			if innen, ok := a[k].(map[string]any); ok {
				for ik, iv := range innen {
					if _, belegt := a[ik]; !belegt {
						a[ik] = iv
					}
				}
				delete(a, k)
			}
		}
		for k, v := range a {
			if s, ok := v.(string); ok {
				if s = strings.TrimSpace(s); s == "" {
					delete(a, k)
					continue
				}
				if !c.istLokal() {
					a[k] = s
					continue
				}
				a[k] = c.ohneSpielerwort(s, k == "text" || k == "subject" || k == "so_far" || k == "why")
			} else if v == nil {
				delete(a, k)
			}
		}
		do := strings.ToLower(textFeld(a, "do"))
		if c.gefuehrterErzaehler() {
			if do == "person" && c.erz.begleiter[strings.ToLower(textFeld(a, "name"))] {
				continue // Begleiter spielt der Begleiter selbst
			}
			if c.erz.imGefecht && (do != "call" || len(gut) > 0) {
				continue
			}
			if do == "honor" && a["by"] == nil {
				if a["regard_by"] == nil {
					continue
				}
				a["by"] = a["regard_by"]
				delete(a, "regard_by")
			}
			if do == "order" && a["order"] == nil {
				continue // ohne Befehl lehnt das Spiel die ganze Szene ab
			}
			for _, k := range []string{"target", "to", "near"} {
				if z := textFeld(a, k); z != "" && (do == "order" || do == "spawn") && (strings.EqualFold(z, c.erz.nameDesSpielers()) || strings.EqualFold(z, "Captain")) {
					a[k] = "player" // den Namen des Menschen kennt das Spiel nicht als Schiff
				}
			}
			if do == "news" {
				if alt, da := c.erz.meldungen[NormalisiereText(textFeld(a, "text"))]; da && time.Since(alt) < meldungsPause {
					doppelt = true
					continue
				}
			}
			if p := c.richteFunk(do, a); p != "" {
				return p
			}
		}
		gut = append(gut, a)
	}
	if args["actions"] != nil {
		args["actions"] = gut
	}
	if len(gut) == 0 && doppelt {
		return c.t("Diese Nachricht lief gerade erst.")
	}
	if len(gut) == 0 && len(liste) > 0 {
		return c.t("Die Begleiter des Spielers sprechen selbst. Nimm eine andere Figur.")
	}
	return ""
}

// richteFunk prueft einen Funkspruch: richtige Figur, richtige Sprache, und die
// Figur spricht den Spieler an statt sich selbst.
func (c *Controller) richteFunk(do string, a map[string]any) string {
	if do != "call" && do != "message" {
		return ""
	}
	e := &c.erz
	delete(a, "to")
	delete(a, "why")
	// Steht fest, wer gerade dran ist, spricht auch genau diese Figur.
	f := e.figuren[e.ziel]
	if f == nil {
		f = e.findeFigur(textFeld(a, "person"))
	}
	if f == nil {
		if textFeld(a, "from") != "" {
			return ""
		}
		var namen []string
		for k, x := range e.figuren {
			namen = append(namen, k+" = "+x.name)
		}
		sort.Strings(namen)
		return c.t("person muss eine dieser Figuren sein: %s", strings.Join(namen[:min(8, len(namen))], ", "))
	}
	a["person"] = f.schluessel
	text := textFeld(a, "text")
	if text == "" {
		return c.t("text fehlt: die Worte der Figur")
	}
	if do == "call" {
		text = KuerzeText(text, 400)
	}
	a["text"] = text
	if n, ok := a["regard_by"].(float64); ok {
		a["regard_by"] = max(-10, min(10, n))
	}
	if f.hatGesagt(text) {
		return c.t("Das wurde gerade schon gesagt. %s antwortet darauf mit etwas Neuem.", f.name)
	}
	if anredeAnSichSelbst(text, f) {
		return c.t("Falsch herum: %s spricht zu %s, nicht umgekehrt. Schreib, was %s sagt.", f.name, e.nameDesSpielers(), f.name)
	}
	if strings.HasPrefix(strings.ToLower(e.sprache), "german") && len(reEnglischeWo.FindAllString(text, 4)) > 3 && !reDeutscheWo.MatchString(text) {
		return c.t("Der Text muss deutsch sein.")
	}
	return ""
}

// anredeAnSichSelbst: „Guten Tag, Dockmaster …“ aus dem Mund des Dockmasters.
func anredeAnSichSelbst(text string, f *figur) bool {
	anfang := []rune(strings.ToLower(text))
	kopf := string(anfang[:min(40, len(anfang))])
	namen := append(strings.Fields(strings.ToLower(f.name)), strings.ToLower(f.titel))
	for _, n := range namen {
		if len([]rune(n)) < 4 {
			continue
		}
		q := regexp.QuoteMeta(n)
		if regexp.MustCompile(`^(?:guten (?:tag|morgen|abend)|hallo|hi|hey|moin|danke|hello|thanks)[,!]? (?:(?:herr|frau|captain|mister) )?`+q+`\b`).MatchString(kopf) ||
			regexp.MustCompile(`^`+q+`[,!] `).MatchString(kopf) {
			return true
		}
	}
	return false
}

// merkeSzene haelt fest, was angekommen ist, und erkennt Wiederholungen: Wer
// zweimal denselben Fehler macht, macht ihn auch ein drittes Mal.
func (c *Controller) merkeSzene(args map[string]any, ergebnis string) (rueckmeldung string) {
	e := &c.erz
	var antwort struct {
		Results []struct {
			Do    string `json:"do"`
			OK    *bool  `json:"ok"`
			Error string `json:"error"`
		} `json:"results"`
	}
	_ = json.Unmarshal([]byte(strings.TrimSpace(ergebnis)), &antwort)
	liste, _ := args["actions"].([]any)
	angekommen, verstummt := false, false
	var fehler []string
	for i, r := range antwort.Results {
		if r.OK == nil || *r.OK {
			continue
		}
		fehler = append(fehler, r.Do+": "+r.Error)
		if i < len(liste) && reStumm.MatchString(r.Error) {
			a, _ := liste[i].(map[string]any)
			if f := e.findeFigur(textFeld(a, "person")); f != nil {
				f.stumm, verstummt, e.verstummt = true, true, true
			}
		}
		if i < len(liste) {
			liste[i] = nil
		}
	}
	for _, el := range liste {
		a, ok := el.(map[string]any)
		if !ok {
			continue
		}
		e.letzteSzene = time.Now()
		angekommen = true
		if text := textFeld(a, "text"); text != "" {
			if textFeld(a, "do") == "news" {
				if e.meldungen == nil {
					e.meldungen = map[string]time.Time{}
				}
				e.meldungen[NormalisiereText(text)] = time.Now()
			}
			wer := textFeld(a, "from", "do")
			if f := e.findeFigur(textFeld(a, "person")); f != nil {
				wer = f.name
				f.merke(f.name + ": " + KuerzeText(text, 160))
			}
			c.protokoll("aktion", c.t("Storyteller, %s: %s", wer, kurzText(text, 300)))
		}
	}
	if len(fehler) == 0 {
		return ""
	}
	alle := strings.Join(fehler, "; ")
	c.protokoll("info", c.t("Das Spiel hat eine Szene abgelehnt: %s", kurzText(alle, 240)))
	if c.istLokal() && (angekommen || verstummt) {
		return "" // ein Teil lief schon oder die Figur ist tot: nicht noch einmal von vorn
	}
	e.festgefahren = e.letzterFehler == alle
	e.letzterFehler = alle
	return c.t("Fehler: %s", KuerzeText(alle, 500))
}

// antwortPlan: Will der Spieler wissen, was die Figur weiss, bekommt er sofort
// eine echte Neuigkeit aus dem Spiel. Sonst verspricht sie nur immer wieder etwas.
func (c *Controller) antwortPlan(ev map[string]any, f *figur, worte string) string {
	e := &c.erz
	if !reWillWissen.MatchString(worte) && !(reWillWissen.MatchString(textFeld(ev, "they_were_asked")) && !reAbschied.MatchString(worte)) {
		return c.t(antwortAbsicht(worte), e.nameDesSpielers())
	}
	for _, z := range alsListe(ev["their_logbook_lately"]) {
		n, ok := strings.CutPrefix(fmt.Sprint(z), "Nachrichten: ")
		if !ok || slices.Contains(f.erzaehlt, n) {
			continue
		}
		f.erzaehlt = append(f.erzaehlt, n)
		return c.t("Sie erzählt %s jetzt genau diese Neuigkeit in eigenen Worten: „%s“", e.nameDesSpielers(), KuerzeText(n, 200))
	}
	if n := c.wasLosIst(f); n != "" {
		return c.t("Sie erzählt %s jetzt genau diese Neuigkeit in eigenen Worten: „%s“", e.nameDesSpielers(), n)
	}
	return c.t("Sie gibt offen zu, dass sie nichts Neues weiß.")
}

// wasLosIst liefert der Figur etwas Wahres aus dem Spiel, das sie noch nicht
// erzaehlt hat, damit sie nicht ausweicht.
func (c *Controller) wasLosIst(f *figur) string {
	for _, n := range c.erz.neuigkeiten {
		if !slices.Contains(f.erzaehlt, n) {
			f.erzaehlt = append(f.erzaehlt, n)
			return n
		}
	}
	return ""
}

const maxNeuigkeiten = 12

// merkeNeuigkeiten sammelt, was in der Galaxie geschieht: Nachrichten aus dem
// Logbuch der Figuren, neue Herren eines Sektors und Feinde in der Naehe.
func (c *Controller) merkeNeuigkeiten(ereignisse, mitgehoert []map[string]any, moment map[string]any) {
	e := &c.erz
	neu := func(n string) {
		n = KuerzeText(strings.TrimSpace(n), 200)
		if n == "" || slices.Contains(e.neuigkeiten, n) {
			return
		}
		e.neuigkeiten = append([]string{n}, e.neuigkeiten...)
		e.neuigkeiten = e.neuigkeiten[:min(len(e.neuigkeiten), maxNeuigkeiten)]
	}
	for _, o := range mitgehoert {
		if textFeld(o, "event") == "sector_owner_changed" && textFeld(o, "name") != "" && textFeld(o, "new") != "" {
			neu(c.t("Der Sektor %s gehört jetzt %s.", textFeld(o, "name"), textFeld(o, "new")))
		}
	}
	for _, ev := range ereignisse {
		for _, z := range alsListe(ev["their_logbook_lately"]) {
			if n, ok := strings.CutPrefix(fmt.Sprint(z), "Nachrichten: "); ok {
				neu(n)
			}
		}
	}
	if n, _ := moment["enemies_within_40_km"].(float64); n > 0 && textFeld(moment, "sector_name") != "" {
		neu(c.t("Im Sektor %s treiben sich gerade Feinde herum.", textFeld(moment, "sector_name")))
	}
}

var reWillWissen = regexp.MustCompile(`(?i)\binfos?\b|\binformation|neuigkeit|\bwas (?:weißt|hast) du\b|anzubieten|\berzähl|was gibt'?s neues|geheimnis|what do you know|\bnews\b|tell me|offer`)

// antwortAbsicht gibt einer Figur genau eine Absicht. Ohne sie weicht ein kleines
// Modell aus oder erfindet etwas.
func antwortAbsicht(worte string) string {
	switch {
	case reVerwirrt.MatchString(worte):
		return "Sie entschuldigt sich kurz für das Missverständnis und fragt %s, worum es geht."
	case reAbschied.MatchString(worte):
		return "Sie erwidert das freundlich und verabschiedet %s."
	case reDrohung.MatchString(worte):
		return "%s droht ihr. Sie bleibt trotzig und kündigt an, dass sie sich wehrt."
	case istFrage(worte):
		return "Sie beantwortet %s genau diese Frage, aus dem, was hier steht oder aus ihrem Alltag."
	case len(strings.Fields(worte)) < 2:
		return "Sie meldet sich und fragt %s, worum es geht."
	}
	return "Sie geht genau auf das ein, was %s gesagt hat."
}

var (
	reSeufzer   = regexp.MustCompile(`(?i)^(?:seufz(?:t|end)?|sigh(?:s|ing)?|grins(?:t)?|lacht|laughs)[.,!…:]*\s+`)
	reStumm     = regexp.MustCompile(`(?i)dead or gone|speaks no more`)
	reVerwirrt  = regexp.MustCompile(`(?i)(?:keinen?|kein|nicht viel) sinn|versteh\S* (?:ich |dich |dein\S* )*(?:\S+ )?nicht|quatsch|unsinn|wie bitte|was meinst|wovon redest|no sense|nonsense|don't understand|what do you mean`)
	reDrohung   = regexp.MustCompile(`(?i)\bdu (?:wirst|sollst) (?:\w+ )?(?:draufgeh\w*|drauf geh\w*|sterben|bezahlen)\b|\bich (?:töte|vernichte|erledige|zerstöre|mach\w* dich)\b|\bi(?:'ll| will) (?:kill|destroy)\b|\byou(?:'ll| will| are going to) die\b`)
	reAbschied  = regexp.MustCompile(`(?i)\b(?:tschüss|auf wiedersehen|bis (?:bald|dann|später)|mach'?s gut|guten flug|danke|bye|goodbye|see you|thanks|thank you)\b`)
	reOhnePunkt = regexp.MustCompile(`([\pL\d“"])[ \t]*\n\s*`)
	reWeissNich = regexp.MustCompile(`(?i)^(?:aber |doch |und )?ich weiß (?:es |das |auch |leider )*nicht[.!…]*$`)
)

// figurenSatz bringt die Worte einer Figur in sprechbare Form.
func figurenSatz(text string) string {
	text = reSeufzer.ReplaceAllString(strings.TrimSpace(text), "")
	text = saubererFunkspruch(reZeilenende.ReplaceAllString(reOhnePunkt.ReplaceAllString(strings.TrimSpace(text), "$1. "), " "), "", 300)
	saetze := inSaetze(text)
	if n := len(saetze); n > 1 && reWeissNich.MatchString(strings.TrimSpace(saetze[n-1])) {
		saetze = saetze[:n-1] // die Floskel haengt nur hinten dran
	}
	text = strings.TrimSpace(strings.Join(saetze, " "))
	if text == "" {
		return ""
	}
	r, n := utf8.DecodeRuneInString(text)
	text = string(unicode.ToUpper(r)) + text[n:]
	if !strings.ContainsAny(text[len(text)-1:], ".!?") && !strings.HasSuffix(text, "…") && !strings.HasSuffix(text, "“") {
		text += "."
	}
	return text
}

// alsFunkspruch rettet eine Antwort, die nur als Text kam, obwohl klar ist, wer
// gerade spricht.
func (c *Controller) alsFunkspruch(text string) (provider.ToolCall, bool) {
	text = strings.TrimSpace(text)
	if text == "" || istStillWort(text) {
		return provider.ToolCall{}, false
	}
	if c.erz.schreibtBuch {
		// Kleine Modelle erzaehlen gut nach, verpacken es aber nicht zuverlaessig.
		b, err := json.Marshal(map[string]any{"actions": []any{map[string]any{"do": "recap", "so_far": KuerzeText(text, 1400),
			"to_yourself": KuerzeText(text+"\n"+c.erz.bekannte(6), 2800)}}})
		return provider.ToolCall{ID: "auto-act", Name: "act", Arguments: string(b)}, err == nil
	}
	args := argumentAlsMap(text)
	if r := textFeld(args, "rede"); r != "" {
		text, args = r, nil
	}
	if len(args) == 0 {
		if c.erz.ziel == "" || strings.ContainsAny(text, "{}[]") {
			return provider.ToolCall{}, false
		}
		text = figurenSatz(text)
		if text == "" {
			return provider.ToolCall{}, false
		}
		ruf := map[string]any{"do": "call", "person": c.erz.ziel, "text": text}
		for k, v := range c.erz.zusatz {
			ruf[k] = v
		}
		aktionen := []any{ruf}
		if c.erz.schiffskurs != nil {
			aktionen = append(aktionen, c.erz.schiffskurs)
		}
		args = map[string]any{"actions": aktionen}
	} else if args["actions"] == nil && args["do"] == nil {
		return provider.ToolCall{}, false
	}
	b, err := json.Marshal(args)
	if err != nil {
		return provider.ToolCall{}, false
	}
	return provider.ToolCall{ID: "auto-act", Name: "act", Arguments: string(b)}, true
}

// ---------- Kurzfassung der Spielanleitung fuer Cloud-Modelle ----------

// erzaehlerBriefing stellt Figuren, Wuensche und Aktionen nach vorn. Vorher fuellte
// die lange Erzaehlanleitung den Platz, und das Modell kannte keine Figur.
func erzaehlerBriefing(doc map[string]any) string {
	buch, ok := doc["book"].(map[string]any)
	if !ok {
		return ""
	}
	var b strings.Builder
	teil := func(titel string, v any, laenge int) {
		if v == nil {
			return
		}
		s, ok := v.(string)
		if !ok {
			roh, err := json.Marshal(v)
			if err != nil {
				return
			}
			s = string(roh)
		}
		if s = strings.TrimSpace(s); s != "" && s != "[]" && s != "{}" {
			b.WriteString(titel + ": " + KuerzeText(s, laenge) + "\n")
		}
	}
	teil("SO RUFST DU act AUF (alle Angaben direkt neben do, nie in ein Feld needs)", doc["how_to_act"], 800)
	teil("WÜNSCHE DES SPIELERS", buch["the_player_asked_for"], 1500)
	teil("GRENZEN", doc["limits"], 700)
	teil("ZUSAMMENFASSUNG", buch["recap"], 900)
	teil("FIGUREN (person = key)", buch["people"], 1500)
	teil("OFFENE FÄDEN", buch["threads"], 500)
	if aktionen, ok := doc["actions"].([]any); ok {
		var zeilen []string
		for _, el := range aktionen {
			if a, ok := el.(map[string]any); ok {
				zeilen = append(zeilen, textFeld(a, "do")+"("+textFeld(a, "needs")+")")
			}
		}
		teil("ERLAUBTE AKTIONEN (act)", strings.Join(zeilen, "; "), 3800)
	}
	teil("STORYTELLER-ANWEISUNG", doc["how_to_tell"], 1800)
	return strings.TrimSpace(b.String())
}
