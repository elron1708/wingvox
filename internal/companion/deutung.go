package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"galaxyspar/internal/lokal"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/mitschnitt"
	"galaxyspar/internal/provider"
)

// Jeder Spieler redet anders. Deshalb versteht nicht eine Liste fester Saetze,
// was gemeint ist, sondern das Modell: Es sieht nur den Satz, die Schiffe und die
// Befehle, die das Spiel gerade anbietet, und legt sich in einer festen Form fest.
// Charakter, Lage und Plaudern kommen erst danach, sie lenken kleine Modelle ab.

const (
	artBefehl  = "order"
	artFrage   = "question"
	artPlausch = "talk"
	alleSchiff = "all"
)

type auftrag struct {
	schiff      map[string]any
	befehl, was string
}

type deutung struct {
	gegeben          []auftrag // alle verstandenen Befehle, auch wenn sie schon erledigt sind
	sinn, art, thema string
	umgedeutet       bool
	sicher           bool // eine Regel hat entschieden, Nachfragen waere laestig
	danachArbeit     bool // nach dem Verkauf geht die Arbeit weiter
	auftraege        []auftrag
}

type befehlsart struct{ wort, sinn string }

// befehlsSinn beschreibt die Befehle in einfachen Worten. Kennt Wingvox einen
// nicht, weil ein Update ihn gebracht hat, gilt die Beschreibung des Spiels.
var befehlsSinn = []struct{ wort, de, en string }{
	{anDieArbeit, "an die Arbeit gehen, loslegen, Geld verdienen, weitermachen wie vorher", "get to work, get going, earn money, go on as before"},
	{"auto_trade", "selbstständig handeln, Waren herumfahren, zurück in den Handel", "trade on its own, haul goods, back to trading"},
	{"auto_mine", "selbstständig Erz oder Eis abbauen, graben, zurück in die Mine", "mine ore or ice on its own, dig, back to mining"},
	{"auto_salvage", "Wracks abschleppen", "tow wrecks"},
	{kommHer, "zum Spieler herkommen: hierher, zu mir, rüber zu mir", "come here to the player: over here, to me"},
	{"follow", "mitfliegen, dicht hinter dem Spieler oder einem Schiff bleiben", "fly along, stay close behind the player or a ship"},
	{"protect", "den Spieler oder ein Schiff beschützen, Deckung geben, den Rücken freihalten, Feinde fernhalten", "protect or cover the player or a ship, watch the back, keep enemies away"},
	{"protect_station", "eine Station bewachen oder beschützen, nur wenn eine Station genannt ist", "guard or protect a station, only if a station is named"},
	{"attack", "einen Gegner angreifen, verfolgen, sich schnappen, nicht entkommen lassen oder sich um ihn kümmern", "attack, chase or grab an enemy, not let it escape, deal with it"},
	{"hold", "anhalten, warten, stehen bleiben, sich nicht bewegen, alles abbrechen", "stop, wait, stay put, not move, drop everything"},
	{"retreat", "abhauen, weg von dort, sich zurückziehen, in Sicherheit, nach Hause oder zur Basis fliegen", "get away, get out of there, withdraw, fly to safety, home or to base"},
	{"fly_to", "in einen Sektor fliegen, nur wenn der Spieler selbst einen Ortsnamen sagt", "fly to a sector, only if the player says the name of a place"},
	{"dock", "an einer Station andocken, nur wenn eine Station genannt ist", "dock at a station, only if a station is named"},
	{"patrol", "Streife fliegen, Runden drehen, die Gegend absuchen", "fly a patrol, make rounds, scout the area"},
	{"repair", "das Schiff reparieren lassen, weil es beschädigt ist: Werft, Werkstatt, Mechaniker", "have the ship repaired because it is damaged: yard, mechanic"},
	{"repair_modules", "einzelne Module reparieren: Triebwerk, Schild, Waffe", "repair single modules: engine, shield, weapon"},
	{"rearm", "Raketen und Munition nachladen", "reload missiles and ammunition"},
	{"collect", "Container und Schrott einsammeln, die draußen im All treiben", "collect containers and scrap floating in space"},
	{"buy", "Ware einkaufen", "buy goods"},
	{"sell", "die Ladung verkaufen, loswerden, an den Mann bringen, zu Geld machen", "sell the cargo, get rid of it, turn it into money"},
	{"take_mission", "einen Auftrag annehmen", "accept a mission"},
	{"do_mission", "einen Auftrag des Spielers übernehmen, nur wenn er von einem Auftrag spricht", "take over a mission of the player, only if they speak of a mission"},
	{"fit_module", "aufrüsten: ein Modul einbauen oder tauschen", "upgrade: fit or swap a module"},
	{"join_fleet", "sich der Flotte eines Schiffs anschließen", "join the fleet of a ship"},
	{"clear_area", "alle Feinde in der Gegend vernichten", "destroy all enemies in the area"},
}

// eigeneWorte uebersetzt Wingvox selbst in Befehle des Spiels.
var eigeneWorte = map[string][]string{anDieArbeit: {"continue", "auto_trade", "auto_mine"}, kommHer: {"dock", "follow"}}

// merkeBefehlsarten liest aus take_pilot, was das Spiel gerade anbietet.
func (c *Controller) merkeBefehlsarten(raw string) {
	var doc struct {
		Orders []map[string]any `json:"orders"`
		Wesen  string           `json:"personality"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil || len(doc.Orders) == 0 {
		return
	}
	c.wesen = strings.TrimSpace(doc.Wesen)
	c.angebot, c.neueBefehle, c.lahmlegen = nil, map[string]string{}, ""
	for _, o := range doc.Orders {
		if w := textFeld(o, "order"); w != "" {
			if !befehleAlt[w] {
				c.merkeNeuenBefehl(w, textFeld(o, "needs"), textFeld(o, "does"))
			}
			c.angebot = append(c.angebot, befehlsart{w, KuerzeText(textFeld(o, "does"), 70)})
		}
	}
}

// befehleAlt sind die Befehle aus Spiel 1.0.8. Was darueber hinausgeht, hat ein
// Update gebracht.
var befehleAlt = func() map[string]bool {
	alt := map[string]bool{}
	for _, w := range strings.Fields("hold fly_to dock retreat follow protect protect_station repair rearm repair_modules fit_module remove_module continue patrol auto_trade auto_mine auto_salvage collect buy sell attack attack_station clear_area join_fleet leave_fleet equip_station take_mission do_mission fly_mission leave_mission abort_mission") {
		alt[w] = true
	}
	return alt
}()

// Was ein neuer Befehl braucht, damit Wingvox ihn sofort weitergeben kann.
const (
	neuOhneZiel = "ohne"
	neuFeind    = "feind"
	neuFreund   = "freund"
)

var (
	reLahmlegen  = regexp.MustCompile(`(?i)\bdisabl|\bcrippl|\b(?:spare|keep)\w* the hull`)
	reFeindlich  = regexp.MustCompile(`(?i)hostile|enem`)
	reNurSchiff  = regexp.MustCompile(`(?i)^target\b[^,;]*$`)
	reAusschalen = regexp.MustCompile(`(?i)\bdisabl\w* (?:its |the )?(?:auto|automation)`)
)

// merkeNeuenBefehl liest aus der Beschreibung des Spiels, wie der Befehl geht.
// Braucht er mehr als ein Schiff als Ziel, uebernimmt das Modell mit allen Werkzeugen.
func (c *Controller) merkeNeuenBefehl(wort, braucht, tut string) {
	text := strings.ReplaceAll(wort, "_", " ") + " " + tut
	lahm := reLahmlegen.MatchString(text) && !reAusschalen.MatchString(text)
	switch {
	case braucht == "":
		c.neueBefehle[wort] = neuOhneZiel
	case reNurSchiff.MatchString(braucht) && (lahm || reFeindlich.MatchString(text+" "+braucht)):
		c.neueBefehle[wort] = neuFeind
		if lahm {
			c.lahmlegen = wort // seit 1.1.0: Geschuetze und Antrieb ausschalten, Rumpf schonen
		}
	case reNurSchiff.MatchString(braucht):
		c.neueBefehle[wort] = neuFreund
	}
}

func (c *Controller) lahmSinn() string {
	return c.t("ein feindliches Schiff lahmlegen oder fluchtunfähig schießen, es soll heil bleiben")
}

// befehlsarten sind die Befehle zur Auswahl, die bekannten zuerst.
func (c *Controller) befehlsarten(tools []mcp.Tool) []befehlsart {
	da := map[string]bool{}
	for _, a := range c.angebot {
		da[a.wort] = true
	}
	if len(da) == 0 {
		tool, _ := FindeTool(tools, "order")
		schema, _ := leseSchema(tool)
		var feld feldSchema
		_ = json.Unmarshal(schema.Properties["order"], &feld)
		for _, e := range feld.Enum {
			da[fmt.Sprint(e)] = true
		}
	}
	var out []befehlsart
	gehabt := map[string]bool{"continue": true} // steckt in anDieArbeit
	for _, b := range befehlsSinn {
		gibtEs := len(da) == 0 || da[b.wort]
		for _, w := range eigeneWorte[b.wort] {
			gibtEs = gibtEs || da[w]
		}
		if gibtEs {
			sinn := b.de
			if c.spracheJetzt() == "en" {
				sinn = b.en
			}
			out = append(out, befehlsart{b.wort, sinn})
		}
		gehabt[b.wort] = true
	}
	for _, a := range c.angebot {
		if !gehabt[a.wort] && !istCeoBefehl(a.wort) {
			if a.wort == c.lahmlegen {
				a.sinn = c.lahmSinn()
			}
			out = append(out, a)
		}
	}
	return out
}

const deutungDe = `Du bist die Funkzentrale im Weltraumspiel Galaxy Unwritten. Der Spieler spricht frei, oft umgangssprachlich, in jeder Sprache, und manchmal hat die Spracherkennung Wörter verhört. Entscheide, was er will.

sinn: Gib zuerst in höchstens zwölf einfachen Worten wieder, was er meint: welches Schiff soll was tun, oder dass er nur fragt oder plaudert. Passt ein Wort nicht in den Satz, hat die Spracherkennung es verhört: Nimm das ähnlich klingende, das passt, zum Beispiel „Wie viele“ statt „Briefe“.

Die geführten Schiffe nehmen Befehle an. Das eigene Schiff des Spielers fliegt nur er selbst.

orders: Soll laut sinn ein Schiff etwas tun, steht hier jedes gemeinte Schiff mit seinem Befehl, sonst bleibt es leer. what ist das Ziel, der Ort oder die Ware, wenn er sie nennt. Nennt er kein Schiff, meint er alle, außer das Gespräch davor zeigt, wen er meint. Auch „alle“, „ihr“, „keiner“ oder „niemand“ meint alle. Sagt er mehreren Schiffen Verschiedenes, bekommt jedes seine eigene Zeile.

art:
- order: Er will, dass Schiffe etwas tun, auch wenn er es als Bitte, Wunsch, Frage oder Hinweis sagt, oder nebenbei zu etwas anderem. Anhalten, warten, folgen und beschützen gehören dazu.
- question: Er will etwas wissen oder einen Rat.
- talk: Plaudern, Gruß, Dank, Lob, Gefühl, Witz, Verbot. Kein Schiff soll etwas Neues tun.

thema bei question. Prüfe von oben nach unten:
- game: wie, wo oder womit man im Spiel etwas macht, was eine Taste, ein Zeichen oder ein Wort bedeutet, was etwas kostet, was passiert, wenn man etwas tut. Das gilt auch, wenn es dabei um sein Schiff oder um Aufträge geht: „Wie steige ich aus meinem Schiff aus?“
- me: ob du selbst etwas kannst („kannst du …“)
- money: Kontostand jetzt, wie viel Geld er gerade hat
- profit: was seine Schiffe in letzter Zeit verdient, eingespielt oder gekostet haben
- prices: wo er eine Ware gut verkauft oder billig kauft, was sie bringt
- shipyard: ein neues Schiff, das gerade für ihn gebaut wird, wie lange das noch dauert
- why: warum gerade etwas passiert ist oder warum du etwas getan hast
- missions: welche Aufträge es gerade gibt, was dafür noch fehlt, wie viel Zeit bleibt
- own: wie es gerade um das Schiff steht, in dem der Spieler selbst sitzt („mein Schiff“): Zustand, Ladung, Laderaum
- ships: was die geführten Schiffe gerade tun, geladen haben, wo sie sind, wie es ihnen geht, Statusbericht
- enemies: Feinde und Gefahr in der Nähe
- screen: was gerade auf seinem Bildschirm oder im Menü zu sehen ist, warum dort ein Knopf grau ist, was er dort anklicken soll
- other: alles andere

Befehle:
`

const deutungEn = `You are the radio desk in the space game Galaxy Unwritten. The player speaks freely, often in slang, in any language, and speech recognition sometimes mishears words. Decide what they want.

sinn: First say in at most twelve simple words what they mean: which ship shall do what, or that they only ask or chat. If a word does not fit, speech recognition misheard it: take the similar sounding one that fits.

The ships you lead take orders. The player flies their own ship themselves.

orders: If by sinn a ship shall do something, list every ship meant with its order, otherwise leave it empty. what is the target, place or ware if they name one. If they name no ship, they mean all, unless the talk before shows whom they mean. "All", "you", "nobody" also mean all. If they tell several ships different things, each gets its own line.

art:
- order: They want ships to do something, even if said as a request, wish, question or hint, or along with something else. Stopping, waiting, following and protecting count too.
- question: They want to know something or want advice.
- talk: chatting, greeting, thanks, praise, feeling, joke, prohibition. No ship shall do anything new.

thema for question. Check from top to bottom:
- game: how, where or with what one does something in the game, what a key, sign or word means, what something costs, what happens if one does something. This also holds if it is about their ship or missions: "How do I leave my ship?"
- me: whether you yourself can do something ("can you …")
- money: account balance now, how much money they have right now
- profit: what their ships earned, brought in or cost
- prices: where to sell a ware well or buy it cheap, what it brings
- shipyard: a new ship being built for them right now, how long it still takes
- why: why something just happened or why you did something
- missions: which missions there are right now, what is still missing, the time left
- own: how the ship the player sits in themselves ("my ship") is doing right now: condition, cargo, hold
- ships: what the ships you lead are doing right now, carry, where they are, how they are, status report
- enemies: enemies and danger nearby
- screen: what is on their screen or in the menu right now, why a button there is grey, what to click there
- other: everything else

Orders:
`

var (
	reIchSelbst = regexp.MustCompile(`(?i)\b(?:muss|soll|brauche?) ich\b|\b(?:do i (?:have to|need)|must i|should i)\b`)
	reLieferung = regexp.MustCompile(`(?i)liefer|auftrag|mission|bringen|besorgen|deliver`)
)

var reAuftragAnnehmen = regexp.MustCompile(`(?i)\b(?:nimm|nehmt|übernimm|übernehmt|annehmen|take|accept)\b.*(?:auftr[aä]g|mission|job|patrouille)|(?:auftr[aä]g|mission)\S*.*\bannehmen\b`)

var ohneZiel = map[string]bool{anDieArbeit: true, kommHer: true, "auto_trade": true, "auto_mine": true, "hold": true, "retreat": true, "repair": true, "rearm": true, "continue": true}

// Der Spieler redet von sich selbst, die gefuehrten Schiffe sind nicht gemeint.
var (
	reIchTue     = regexp.MustCompile(`(?i)^\W*(?:(?:ok|okay|gut|also|dann|so|na)\b[\s,]*)*ich (?:fliege?|gehe?|docke?|lande|schaue?|fahre?|kaufe?|hole?|bin)\b|^\W*(?:i'm|i am|i'll|i will) `)
	reIchBrauche = regexp.MustCompile(`(?i)^\W*(?:(?:ok|okay|gut|also|dann|so|na|aber)\b[\s,]*)*(?:ich brauche?|i need)\b.*(?:raket|munition|torpedo|schild|modul|waffe|treibstoff|reparatur|schiff|missile|ammo|shield|module|weapon|fuel|ship)`)
	reAuchIhr    = regexp.MustCompile(`(?i)\b(?:ihr|euch|eure?r?|du|dich|dir|sie|die sollen|alle|schiffe|hilfe|deckung|schutz|you|your|ships|help|cover|they|them|all)\b`)
)

var reNichts = regexp.MustCompile(`(?i)\b(?:nichts?|niemand|nothing|don't|do not)\b`)

var reArbeitsweg = regexp.MustCompile(`(?i)\b(?:handels|bergbau|abbau)[- ]?route\b|\b(?:trade|trading|mining) route\b`)

var reStation = regexp.MustCompile(`(?i)\b(?:station|außenposten|raumhafen|outpost|spaceport)\b`)

var reNurEiner = regexp.MustCompile(`(?i)\b(?:einen|einer|eine|eins|irgendeinen?) (?:der|von|meiner|deiner)\b|\bone of\b`)

// nurEiner: „einen der beiden Händler“ meint ein Schiff, am besten ein freies.
func (d *deutung) nurEiner() {
	for i, a := range d.auftraege {
		if i == len(d.auftraege)-1 || reArbeitslos.MatchString(textFeld(a.schiff, "doing")) {
			d.auftraege = []auftrag{a}
			return
		}
	}
}

var reFragtSinn = regexp.MustCompile(`(?i)\b(?:fragt|frage|wie ?viele?|wissen|asks?|how (?:many|much)|wants to know)\b`)

// deute fragt das Modell, was der Spieler will. nil heisst: keine brauchbare
// Antwort, dann gilt der alte Weg.
func (c *Controller) deute(ctx context.Context, tools []mcp.Tool) *deutung {
	d := c.passeAn(c.deuteSatz(ctx, tools))
	c.nurGemeldete(d, time.Now())
	if d == nil || d.art != artBefehl {
		if g := c.nurGeleit(tools); g != nil {
			return g
		}
	}
	if d == nil {
		return c.nurAngriff(tools)
	}
	if d.art != artFrage {
		return d
	}
	// „Wie lange brauchst du, oder hol mal alle Schiffe her“: Neben der Frage
	// geht der Befehl unter. Darum wird der hintere Teil noch einmal allein gelesen.
	i := reFrageUndBefehl.FindStringSubmatchIndex(c.frage)
	if i == nil {
		return d
	}
	ganz := c.frage
	c.frage = ganz[i[2]:]
	befehl := c.deuteSatz(ctx, tools)
	c.frage = ganz
	if befehl != nil && befehl.art == artBefehl && len(befehl.auftraege) > 0 {
		return befehl
	}
	return d
}

var (
	reGeleit     = regexp.MustCompile(`(?i)geleit|begleitschutz|eskort|\bescort`)
	reFolgen     = regexp.MustCompile(`(?i)\bfolg|\bfollow`)
	reNurAngriff = regexp.MustCompile(`(?i)^(?:angriff|angreifen|attacke|feuer(?: frei)?|attack|open fire|fire)$`)
)

// nurAngriff: Bei „Nova, Angriff.“ gab das Modell keinen Befehl an, und danach
// probierte es mit Werkzeugen wahllos Handel und Bergbau aus.
func (c *Controller) nurAngriff(tools []mcp.Tool) *deutung {
	worte := strings.Trim(c.frage, " .!,")
	if len(worte) >= len(c.cfg.BegleiterName) && strings.EqualFold(worte[:len(c.cfg.BegleiterName)], c.cfg.BegleiterName) {
		worte = strings.Trim(worte[len(c.cfg.BegleiterName):], " .!,")
	}
	if !reNurAngriff.MatchString(worte) || !slices.ContainsFunc(c.befehlsarten(tools), func(a befehlsart) bool { return a.wort == "attack" }) {
		return nil
	}
	d := &deutung{sinn: worte, art: artBefehl}
	for _, s := range nachKennung(c.buch.mitKennung()) {
		if id := fmt.Sprint(s["id"]); id != fmt.Sprint(c.buch.spieler["id"]) && !c.unbewaffnet[id] {
			d.auftraege = append(d.auftraege, auftrag{s, "attack", ""})
		}
	}
	if len(d.auftraege) == 0 {
		return nil
	}
	return d
}

// reGibGeleit: „Gib mir Geleitschutz“ hielt das Modell einmal fuer eine Frage und
// las die Anleitung zum Geleitring vor.
var reGibGeleit = regexp.MustCompile(`(?i)^(?:[\p{L}\d ]{1,30}[,:]? )?(?:gib|gebt|give) (?:mir|uns|me|us) (?:\p{L}+ ){0,2}(?:geleit|begleitschutz|eskorte|(?:an )?escort)`)

func (c *Controller) nurGeleit(tools []mcp.Tool) *deutung {
	if !reGibGeleit.MatchString(c.frage) || strings.Contains(c.frage, "?") || !slices.ContainsFunc(c.befehlsarten(tools), func(a befehlsart) bool { return a.wort == "protect" }) {
		return nil
	}
	schiffe := c.buch.beimNamen(c.frage)
	if len(schiffe) == 0 {
		schiffe = c.buch.mitKennung()
	}
	d := &deutung{sinn: c.frage, art: artBefehl}
	for _, s := range nachKennung(schiffe) {
		if id := fmt.Sprint(s["id"]); id != fmt.Sprint(c.buch.spieler["id"]) && !c.unbewaffnet[id] {
			d.auftraege = append(d.auftraege, auftrag{s, "protect", ""})
		}
	}
	if len(d.auftraege) == 0 {
		return nil
	}
	return d
}

var reFrageUndBefehl = regexp.MustCompile(`(?i)\b(?:oder|und|or|and)\s+(?:dann |bitte |then |please )?((?:hol|schick|bring|ruf|send|call)e?\b.*(?:schiff|händler|\bships?\b))`)

// reHaltwort: Ohne ein solches Wort will niemand, dass die ganze Flotte anhaelt.
var reHaltwort = regexp.MustCompile(`(?i)halt|hält|stop|wart|bleib|steh\w* bleib|paus|position|stellung|hold|wait|stay|freeze|ruh|rast|\brest\b|aufhör|hör\w* auf|abbrech|brech\w* ab|cancel|cease|schluss|feierabend|genug|enough|nichts (?:mehr )?tun|break|moment|stand by|fest`)

var reWasTun = regexp.MustCompile(`(?i)\bwas (?:mach|tu)\w* ich\b|\bwas (?:nun|tun)\b|\bwhat (?:now|do i do|should i do)\b`)

// rohBefehl ist ein Befehl, wie ihn das Modell aufschreibt.
type rohBefehl struct {
	Ship  string `json:"ship"`
	Order string `json:"order"`
	What  string `json:"what"`
}

func (c *Controller) deuteSatz(ctx context.Context, tools []mcp.Tool) *deutung {
	arten := c.befehlsarten(tools)
	system := deutungDe
	if c.spracheJetzt() == "en" {
		system = deutungEn
	}
	worte := make([]string, 0, len(arten)+1)
	for _, a := range arten {
		worte = append(worte, a.wort)
		system += "- " + a.wort + ": " + a.sinn + "\n"
	}
	worte = append(worte, "other")
	system += "- other: " + c.t("ein anderer Befehl") + "\n"
	// Sonst rueckt ein kleines Modell jede Zeile ein, und das dauert laenger als der Inhalt.
	system += "\n" + c.t("Form, alles in einer Zeile: %s", `{"sinn":"…","orders":[{"ship":"…","order":"…","what":"…"}],"art":"…","thema":"…"}`) + "\n"

	namen := map[string]map[string]any{}
	auswahl := []string{}
	liste := ""
	schiffe := nachKennung(c.buch.mitKennung())
	for _, s := range schiffe {
		name := textFeld(s, "name")
		if len(schiffe) > 1 && fmt.Sprint(s["id"]) == fmt.Sprint(c.buch.spieler["id"]) {
			continue // darin sitzt der Spieler selbst
		}
		if name == "" || namen[name] != nil {
			name = strings.TrimSpace(fmt.Sprintf("%s #%v", name, s["id"]))
		}
		namen[name] = s
		auswahl = append(auswahl, name)
		liste += "- " + name + ": " + strings.Trim(textFeld(s, "class")+", "+textFeld(s, "order")+", "+textFeld(s, "doing"), ", ") + "\n"
	}
	// Auch ohne eigene Schiffe will er verstehen, ob gefragt oder geplaudert wird.
	ohneSchiffe := len(auswahl) == 0
	// Von Hand geschrieben, weil die Reihenfolge zaehlt: Das Modell fuellt die
	// Felder von oben nach unten aus und soll erst verstehen, dann entscheiden.
	liste1, _ := json.Marshal(append(append([]string{}, auswahl...), alleSchiff))
	liste2, _ := json.Marshal(worte)
	schema := json.RawMessage(`{"type":"object","properties":{"sinn":{"type":"string"},` +
		`"orders":{"type":"array","maxItems":10,"items":{"type":"object","properties":{"ship":{"type":"string","enum":` + string(liste1) + `},` +
		`"order":{"type":"string","enum":` + string(liste2) + `},"what":{"type":"string"}},"required":["ship","order"]}},` +
		`"art":{"type":"string","enum":["` + artBefehl + `","` + artFrage + `","` + artPlausch + `"]},` +
		`"thema":{"type":"string","enum":["game","me","money","missions","own","ships","enemies","screen","profit","prices","shipyard","why","other"]}},"required":["sinn","orders","art","thema"]}`)
	text := c.t("Du heißt %s.", c.cfg.BegleiterName) + " " + c.t("Geführte Schiffe:") + "\n" + liste
	if name := textFeld(c.buch.spieler, "name"); name != "" {
		text += c.t("Eigenes Schiff des Spielers: %s", name) + "\n"
	}
	if davor := c.davor(time.Now()); davor != "" {
		text += c.t("Davor:") + " " + davor + "\n"
	}
	text += c.gemeldetText(time.Now())
	text += c.lernHinweis(c.frage)
	satz := "\n" + c.t("Der Spieler sagt: „%s“", KuerzeText(c.frage, 400))
	ohneDavor := strings.Replace(text, c.t("Davor:")+" "+c.davor(time.Now())+"\n", "", 1) + satz
	text += satz
	c.lese = &lesehilfe{arten, liste1, text}
	antwort := c.kurzeAnfrage(ctx, "verstehen", system, text, schema, 160+45*len(auswahl)) // je Schiff eine Zeile
	var roh struct {
		Sinn   string      `json:"sinn"`
		Art    string      `json:"art"`
		Thema  string      `json:"thema"`
		Orders []rohBefehl `json:"orders"`
	}
	if json.Unmarshal([]byte(antwort), &roh) != nil || roh.Art == "" {
		return nil
	}
	if ohneSchiffe {
		if roh.Art == artBefehl || reAuftragAnnehmen.MatchString(c.frage) {
			return nil // ohne Schiff gibt es hier nichts zu befehlen
		}
		roh.Orders = nil
	}
	if len(roh.Orders) == 0 && (c.klingtNachBefehl(roh.Art) || roh.Art == artPlausch && !istFrage(c.frage) && !nurVerbot(c.frage) && !ichTue(c.frage) && reSinnSoll.MatchString(roh.Sinn)) {
		// Kleine Modelle geben den Satz richtig wieder und lassen den Befehl weg.
		if roh.Orders = c.fasseNach(ctx, arten, liste1, text); len(roh.Orders) > 0 {
			roh.Art = artBefehl
		}
	}
	if slices.ContainsFunc(roh.Orders, func(o rohBefehl) bool { return o.Order == "hold" }) && !c.willAnhalten() {
		// Kleine Modelle schreiben gern den Befehl von vorhin ab. Ohne das Gespraech
		// davor lesen sie den Satz noch einmal.
		roh.Orders = c.ohneFalschesHalten(roh.Orders, c.fasseNach(ctx, arten, liste1, ohneDavor))
		if len(roh.Orders) == 0 {
			war := roh.Art
			roh.Art = artPlausch
			if war == artFrage || istFrage(c.frage) || c.kurzVorher("missions") {
				roh.Art = artFrage
			}
		}
	}
	if len(roh.Orders) == 0 && reNichtRegen.MatchString(c.frage) && !istFrage(c.frage) && slices.Contains(worte, "hold") {
		roh.Art, roh.Orders = artBefehl, []rohBefehl{{Ship: alleSchiff, Order: "hold"}} // „Keiner bewegt sich“
	}
	d := &deutung{sinn: roh.Sinn, art: roh.Art, thema: roh.Thema}
	if d.art == artBefehl && nurVerbot(c.frage) {
		return &deutung{sinn: d.sinn, art: artPlausch, thema: d.thema}
	}
	if d.art != artBefehl && len(c.aenderungen) > 0 && reNeuerung.MatchString(c.frage) {
		return &deutung{sinn: d.sinn, art: artFrage, thema: "game"}
	}
	if reAuftragstaste.MatchString(c.frage) {
		return &deutung{sinn: d.sinn, art: artFrage, thema: "game"}
	}
	if reBildschirm.MatchString(c.frage) && !c.fragtNachJobs() && len(c.buch.beimNamen(c.frage)) == 0 {
		return &deutung{sinn: d.sinn, art: artFrage, thema: "screen"}
	}
	if len(roh.Orders) > 0 && d.art == artPlausch {
		d.art, d.umgedeutet = artBefehl, true // „Macht mal Pause“: Befehl erkannt, nur falsch einsortiert
	}
	if d.art == artBefehl && !reNichtRegen.MatchString(c.frage) && !reHaltwort.MatchString(c.frage) && !reBefehlswort.MatchString(c.frage) && len(c.buch.beimNamen(c.frage)) == 0 && len(roh.Orders) > 0 &&
		!slices.ContainsFunc(roh.Orders, func(o rohBefehl) bool { return o.Order != "hold" }) {
		return &deutung{sinn: d.sinn, art: artPlausch, thema: d.thema} // „Da steht Auftrag C dran“ haelt niemanden an
	}
	if d.art == artBefehl && reMerken.MatchString(c.frage) && !istFrage(c.frage) && len(c.buch.beimNamen(c.frage)) == 0 {
		return &deutung{sinn: d.sinn, art: artPlausch, thema: d.thema} // „Merk dir den Treffpunkt“ ist kein Flugbefehl
	}
	if d.art == artBefehl && reKlappt.MatchString(c.frage) && !reReparieren.MatchString(c.frage) && len(c.buch.beimNamen(c.frage)) == 0 &&
		!slices.ContainsFunc(roh.Orders, func(o rohBefehl) bool { return o.Order != "repair_modules" }) {
		return &deutung{sinn: d.sinn, art: artFrage, thema: "game"} // „Die Türme schießen nicht“ ist eine Beschwerde, kein Reparaturauftrag
	}
	if d.art != artFrage && reNochDabei.MatchString(c.frage) {
		// „Autohändler noch am Handel.“: Die Spracherkennung schreibt kein Fragezeichen.
		return &deutung{sinn: d.sinn, art: artFrage, thema: "ships"}
	}
	if d.art == artPlausch && istFrage(c.frage) && reSpielregel.MatchString(c.frage) && !reAnDich.MatchString(c.frage) {
		return &deutung{sinn: d.sinn, art: artFrage, thema: "game"} // „Wozu ist die Ehre gut?“
	}
	if d.art == artBefehl && reWasTun.MatchString(c.frage) && len(c.buch.beimNamen(c.frage)) == 0 {
		return &deutung{sinn: d.sinn, art: artFrage, thema: "game"} // „Meine Raketen sind alle, was mach ich?“
	}
	if d.art == artBefehl && reSollenWir.MatchString(c.frage) {
		// „Sollen wir angreifen?“ will einen Rat. Erst danach wird geschossen.
		thema := "ships"
		if reAngriffsfrage.MatchString(c.frage) {
			thema = "enemies"
		}
		return &deutung{sinn: d.sinn, art: artFrage, thema: thema}
	}
	if d.art == artBefehl && ichTue(c.frage) && !reAuchIhr.MatchString(c.frage) && !reUndIhr.MatchString(c.frage) && (!reIchTue.MatchString(c.frage) || len(c.buch.beimNamen(c.frage)) == 0) {
		// „Ich fliege mal zur Station“: Er erzaehlt, was er selbst tut.
		return &deutung{sinn: d.sinn, art: artPlausch, thema: d.thema}
	}
	if d.art == artBefehl && reIchBrauche.MatchString(c.frage) && !reAuchIhr.MatchString(c.frage) && len(c.buch.beimNamen(c.frage)) == 0 {
		return &deutung{sinn: d.sinn, art: artFrage, thema: "game"}
	}
	if d.art == artBefehl && reIchSelbst.MatchString(c.frage) && len(c.buch.beimNamen(c.frage)) == 0 {
		// „… muss ich noch liefern“: Er redet von sich, kein Schiff soll losfliegen.
		d.art = artFrage
		if reLieferung.MatchString(c.frage) {
			d.thema = "missions"
		}
		return d
	}
	if len(roh.Orders) == 0 && reAuftragAnnehmen.MatchString(c.frage) && !istFrage(c.frage) {
		// Welches Schiff ihn fliegt, sagt das Spiel selbst.
		d.art, d.auftraege = artBefehl, []auftrag{{namen[auswahl[0]], "take_mission", ""}}
		return d
	}
	if len(roh.Orders) == 0 && d.art == artBefehl {
		if nurVerbot(c.frage) || reNichts.MatchString(c.frage) && !istFrage(c.frage) {
			d.art = artPlausch // „Verkauft bloß nichts“: nichts zu tun, nur bestaetigen
			return d
		}
		if istFrage(c.frage) || reFragtSinn.MatchString(d.sinn) {
			d.art = artFrage // „Briefe muss ich liefern“: im sinn steht die Frage richtig
			return d
		}
		return nil // das Modell mit Werkzeugen sieht es sich genauer an
	}
	if schiffe := c.sollenPausieren(); d.art == artPlausch && len(schiffe) > 0 && slices.Contains(worte, "hold") {
		d.art, d.thema = artBefehl, "other"
		for _, s := range schiffe {
			d.auftraege = append(d.auftraege, auftrag{s, "hold", ""})
		}
		return d
	}
	if d.art != artBefehl {
		if d.art == artFrage && (d.thema == "me" || d.thema == "other") && reIchHabe.MatchString(c.frage) && !istFrage(c.frage) {
			d.art = artPlausch // „Ich habe gar nichts gesagt“ fragt nach nichts
		}
		if d.art == artPlausch && istFrage(c.frage) && (d.thema == "own" || d.thema == "missions" || d.thema == "ships") {
			d.art = artFrage
		}
		return d
	}
	bedacht := map[string]bool{}
	dazu := func(s map[string]any, wort, was string) {
		if wort == "collect" && len(roh.Orders) == 1 && reVerkaufen.MatchString(c.frage) && slices.Contains(worte, "sell") {
			wort = "sell" // „sein Zeug verticken“
		}
		if (wort == "follow" || wort == "protect") && (reNurFeind.MatchString(was) || reJagd.MatchString(c.frage)) && slices.Contains(worte, "attack") {
			wort = "attack" // einem Piraten fliegt niemand zum Schutz hinterher
		}
		if wort == "fly_to" && reNurGraben.MatchString(was) && slices.Contains(worte, "auto_mine") {
			wort, was = "auto_mine", "" // „zurück zum Eis“
		}
		if wort == "fly_to" && !reHierher.MatchString(was) && (reWegDa.MatchString(was) || !c.ortGenannt(was)) {
			// „Nichts wie weg da“: Kleine Modelle erfinden dazu einen Ort.
			switch {
			case reWegDa.MatchString(c.frage) && slices.Contains(worte, "retreat"):
				wort, was = "retreat", ""
			case reGraben.MatchString(c.frage) && slices.Contains(worte, "auto_mine"):
				wort, was = "auto_mine", ""
			}
		}
		if (wort == "dock" || wort == "fly_to") && (reHierher.MatchString(was) || reDieseStation.MatchString(was)) {
			wort, was = kommHer, "" // „hier andocken“ heisst: beim Spieler
		}
		if (wort == "fly_to" || wort == "dock") && reArbeitsweg.MatchString(c.frage) {
			wort, was = "arbeit", "" // „wieder auf die Handelsroute“ ist kein Ort
		}
		if wort == "fly_to" && reStation.MatchString(was) {
			wort = "dock" // fly_to kennt nur Sektoren
		}
		if wort == "dock" && reWerft.MatchString(was) {
			wort, was = "repair", ""
		}
		if ohneZiel[wort] {
			was = "" // sonst meldet er „Sie handeln jetzt, Merialis“
		}
		if id := fmt.Sprint(s["id"]); !bedacht[id+wort] {
			bedacht[id+wort] = true
			d.auftraege = append(d.auftraege, auftrag{s, wort, strings.TrimSpace(was)})
		}
	}
	if reEinbauen.MatchString(c.frage) && !reReparieren.MatchString(c.frage) {
		for i, o := range roh.Orders {
			if o.Order == "repair_modules" && slices.Contains(worte, "fit_module") {
				roh.Orders[i].Order = "fit_module" // „Bau einen besseren Schild ein“
				if o.What == "" {
					roh.Orders[i].What = c.frage
				}
			}
		}
	}
	if reGeleit.MatchString(c.frage) && !reFolgen.MatchString(c.frage) && slices.Contains(worte, "protect") {
		for i, o := range roh.Orders {
			if o.Order != "follow" {
				continue
			}
			roh.Orders[i].Order = "protect" // „Gib mir Begleitschutz“: Mitfliegen allein schuetzt nicht
			if strings.EqualFold(strings.TrimSpace(o.What), strings.TrimSpace(c.cfg.BegleiterName)) {
				roh.Orders[i].What = ""
			}
		}
	}
	for _, o := range roh.Orders {
		if o.Ship != alleSchiff {
			if s := namen[o.Ship]; s != nil {
				dazu(s, o.Order, o.What)
			}
			continue
		}
		for _, n := range auswahl {
			dazu(namen[n], o.Order, o.What)
		}
	}
	d.ohneAnflug()
	c.schiffeAbgleichen(d)
	if reNurEiner.MatchString(c.frage) && d.einBefehl() {
		d.nurEiner()
	}
	if d.umgedeutet && !slices.ContainsFunc(d.auftraege, func(a auftrag) bool { return a.befehl != "other" }) {
		return &deutung{sinn: d.sinn, art: artPlausch, thema: d.thema}
	}
	if len(d.auftraege) == 0 {
		return nil
	}
	return d
}

var (
	reBetont   = regexp.MustCompile(`\*[^*\n]{1,40}\*|_[^_\n]{1,40}_`)
	reZeitwort = regexp.MustCompile(`(?i)\b(?:stunden?|minuten?|sekunden?|hours?|minutes?|seconds?)\b`)
)

const keinBefehl = "nothing"

const nachfassenDe = `Im Weltraumspiel Galaxy Unwritten spricht der Spieler mit dem Funker seiner Schiffe. Welches Schiff soll nach diesem Satz was tun? Spricht er alle an oder nennt er kein Schiff, nimm alle. Soll sich niemand bewegen, ist das hold. Erzählt er nur, lobt, schimpft, scherzt oder verbietet er einen Angriff oder Handel, nimm nothing.

Befehle:
- nothing: kein Schiff soll etwas Neues tun
`

const nachfassenEn = `In the space game Galaxy Unwritten the player talks to the radio operator of their ships. Which ship shall do what after this sentence? If they speak to all or name no ship, take all. If nobody shall move, that is hold. If they only tell, praise, scold, joke or forbid an attack or trade, take nothing.

Orders:
- nothing: no ship shall do anything new
`

// reAufforderung ist nur der Anlass, noch einmal nachzusehen. Was gemeint ist,
// entscheidet das Modell.
var reAufforderung = regexp.MustCompile(`(?i)\b(?:deck\w*|beweg\w*|rühr\w*|liegen ?lassen|stehen ?lassen|hinter ?her|mir nach|hinter mir|ran\b|los\b|ab jetzt|cover|move|behind me|after me|on me)\b`)

// reSinnSoll: Im sinn steht „Soll Geld verdienen“, der Befehl fehlt.
var reSinnSoll = regexp.MustCompile(`(?i)\b(?:soll|sollen|sollt|should|shall|wants? (?:the )?ships?)\b`)

// klingtNachBefehl: kein Befehl verstanden, obwohl der Satz nach einem klingt.
func (c *Controller) klingtNachBefehl(art string) bool {
	if istFrage(c.frage) || nurVerbot(c.frage) || reNichts.MatchString(c.frage) || reSollenWir.MatchString(c.frage) || reWasTun.MatchString(c.frage) {
		return false
	}
	switch art {
	case artBefehl:
		return true
	case artPlausch:
		return reAufforderung.MatchString(c.frage) || reUndIhr.MatchString(c.frage) || reBefehlswort.MatchString(c.frage) && !ichTue(c.frage)
	}
	return false
}

// fasseNach stellt dieselbe Frage noch einmal kuerzer: nur Schiff und Befehl.
func (c *Controller) fasseNach(ctx context.Context, arten []befehlsart, schiffe json.RawMessage, text string) []rohBefehl {
	system := nachfassenDe
	if c.spracheJetzt() == "en" {
		system = nachfassenEn
	}
	worte := []string{keinBefehl}
	for _, a := range arten {
		worte = append(worte, a.wort)
		system += "- " + a.wort + ": " + a.sinn + "\n"
	}
	liste, _ := json.Marshal(worte)
	schema := json.RawMessage(`{"type":"object","properties":{"order":{"type":"string","enum":` + string(liste) + `},` +
		`"ships":{"type":"array","maxItems":10,"items":{"type":"string","enum":` + string(schiffe) + `}},"what":{"type":"string"}},"required":["order","ships"]}`)
	var roh struct {
		Order string   `json:"order"`
		Ships []string `json:"ships"`
		What  string   `json:"what"`
	}
	if json.Unmarshal([]byte(c.kurzeAnfrage(ctx, "verstehen", system, text, schema, 160)), &roh) != nil || roh.Order == keinBefehl {
		return nil
	}
	var out []rohBefehl
	for _, s := range roh.Ships {
		out = append(out, rohBefehl{Ship: s, Order: roh.Order, What: roh.What})
	}
	return out
}

var (
	reWegDa  = regexp.MustCompile(`(?i)\b(?:weg|raus|abhauen|haut? ab|verschwinde\w*|verzieh\w*|verkrümel\w*|flieh\w*|flüchte\w*|get (?:out|away)|run away|flee)\b`)
	reGraben = regexp.MustCompile(`(?i)\b(?:minen?|erze?|eis|grab\w*|buddel\w*|schürf\w*|abbau\w*|dig\w*|mining|ore|ice)\b`)
)

var reNurGraben = regexp.MustCompile(`(?i)^\W*(?:(?:zum|zur|zu|ins?|das|die|der|to|the) )*(?:eis|erze?|minen?|bergbau|abbau|ice|ore|mines?|mining)\W*$`)

var (
	// reUndIhr: „Ich fliege los, bleibt hinter mir“ redet erst von ihm, dann befiehlt er.
	reUndIhr     = regexp.MustCompile(`(?i)(?:,|\bund|\band)\s+(?:bleibt?|folgt?|kommt?|wartet?|haltet|passt|helft|greift|stay|follow|wait|hold|come|cover)\b`)
	reVerkaufen  = regexp.MustCompile(`(?i)\b(?:verkauf|vertick|verscherbel|verhöker|versilber|loswerd|loszuwerd|losschlag)|\bwerd\w* .*\blos\b|\bzu geld mach|\bsell(?:s|ing)?\b`)
	reJagd       = regexp.MustCompile(`(?i)\bnicht (?:entkommen|entwischen)\b|\bdon't let .*\b(?:escape|get away)\b`)
	reNichtRegen = regexp.MustCompile(`(?i)\b(?:keiner|niemand)\b.*\bbeweg|\bbeweg\w* sich (?:keiner|niemand)\b|\b(?:nobody|no one) moves?\b`)
)

var reNurFeind = regexp.MustCompile(`(?i)^\W*(?:(?:dem|den|der|die|das|the|that|this|diesen?|diesem) )*(?:raider|pirate?n?|feinde?n?|gegner|angreifer|enem(?:y|ies)|hostiles?|pirates?)\W*$`)

// ortGenannt: Kommt der Ort im Satz oder im Gespraech davor vor, auch verhoert?
func (c *Controller) ortGenannt(ort string) bool {
	gesagt := inWorte(c.frage + " " + c.zuvor)
	for _, w := range inWorte(ort) {
		if slices.ContainsFunc(gesagt, func(g string) bool { return g == w || len(w) > 3 && abstand(g, w) <= len([]rune(w))/3 }) {
			return true
		}
	}
	return false
}

var reWerft = regexp.MustCompile(`(?i)^\W*(?:(?:der|die|in|zur|a|the) )*(?:werft|werkstatt|reparatur\w*|repair\w*|shipyard|yard)\W*$`)

var reHierher = regexp.MustCompile(`(?i)^\W*(?:(?:direkt |gleich )?hier(?:her)?|her|(?:zu |bei )?mir|here|(?:to )?me|(?:the )?player|(?:zum |beim )?spieler)\W*$`)

// reDieseStation: „Station“ ohne Namen ist die, an der der Spieler gerade ist.
var reDieseStation = regexp.MustCompile(`(?i)^\W*(?:(?:zu|zur|der|die|diese[rn]?|meine[rn]?|seine[rn]?|deine[rn]?|to|my|the|this|your|his|spielers?|player\W?s?) )*(?:station|spielerstation|basis|base)(?: des spielers)?\W*$`)

var reUebrige = regexp.MustCompile(`(?i)\brest|ander|übrig|\bbeide|other|\bboth\b`)

var reWirklichAlle = regexp.MustCompile(`(?i)\b(?:alle|all) (?:\d|zwei|drei|vier|fünf|sechs|sieben|acht|(?:meine |deine |unsere |my |your )?(?:raum)?(?:schiffe|ships)|two|three|four|five|six|seven|eight)\b`)

// schiffeAbgleichen: Nennt der Spieler Schiffe beim Namen und will nur eines,
// zaehlen genau die. Bei „Magpie wartet, der Rest kommt her“ gilt das Modell.
func (c *Controller) schiffeAbgleichen(d *deutung) {
	genannt := c.buch.genannte(c.frage)
	alle := reWirklichAlle.MatchString(c.frage)
	if len(genannt) == 0 && d.einBefehl() && alle {
		genannt = c.gefuehrteListe() // „alle drei“: keines vergessen
	}
	if len(genannt) == 0 || !d.einBefehl() || !alle && reUebrige.MatchString(c.frage) {
		return
	}
	drin := map[string]bool{}
	for _, s := range genannt {
		drin[fmt.Sprint(s["id"])] = true
	}
	var gut []auftrag
	hat := map[string]bool{}
	for _, a := range d.auftraege {
		if id := fmt.Sprint(a.schiff["id"]); drin[id] {
			gut = append(gut, a)
			hat[id] = true
		}
	}
	erster := d.auftraege[0]
	for _, s := range genannt {
		// Bei „Kestrel soll Magpie beschützen“ bekommt nur eines den Befehl.
		if !hat[fmt.Sprint(s["id"])] && (len(gut) == 0 || alle || reSchiffsreihe.MatchString(c.frage) || reAlleSchiffe.MatchString(c.frage)) {
			gut = append(gut, auftrag{s, erster.befehl, erster.was})
		}
	}
	d.auftraege = gut
}

// ohneAnflug: Wer andocken soll, fliegt von selbst hin.
func (d *deutung) ohneAnflug() {
	dockt := map[string]bool{}
	for _, a := range d.auftraege {
		if a.befehl == "dock" {
			dockt[fmt.Sprint(a.schiff["id"])] = true
		}
	}
	d.auftraege = slices.DeleteFunc(d.auftraege, func(a auftrag) bool { return a.befehl == "fly_to" && dockt[fmt.Sprint(a.schiff["id"])] })
}

func (d *deutung) einBefehl() bool {
	for _, a := range d.auftraege {
		if a.befehl != d.auftraege[0].befehl {
			return false
		}
	}
	return len(d.auftraege) > 0
}

// kurzeAnfrage stellt dem Modell eine einzelne Frage ohne Verlauf und Werkzeuge.
func (c *Controller) kurzeAnfrage(ctx context.Context, zweck, system, text string, format json.RawMessage, maxToken int) string {
	gefragt := time.Now()
	req := provider.Request{
		System: system, Messages: []provider.Message{{Role: "user", Content: text}},
		Format: format, Eindeutig: format != nil && zweck != "auftragsworte" && zweck != "auftragswahl" && zweck != "auftragsidee" && zweck != "auftragsende", Temperature: provider.StandardTemperatur, MaxTokens: maxToken,
	}
	antwort, err := c.modell().Chat(mitschnitt.MitHerkunft(ctx, c.cfg.BegleiterName, zweck, 0), req)
	c.notiereKI(zweck, 0, req, antwort, err, gefragt)
	if err != nil || antwort == nil {
		return "" // der alte Weg meldet die Stoerung
	}
	if !c.funk.dran {
		c.haushalt.zaehle(!c.aktuelleAnfrageChat)
	}
	c.sitzungToken += antwort.Usage.InputTokens + antwort.Usage.OutputTokens
	c.mu.Lock()
	c.anzeigeToken = c.sitzungToken
	c.stand++
	c.mu.Unlock()
	return strings.TrimSpace(antwort.Text)
}

// ohneAngaben: Diese Befehle kann Wingvox sofort weitergeben. Den uebrigen fehlt
// noch etwas, das erst nachgesehen werden muss.
var ohneAngaben = map[string]bool{
	anDieArbeit: true, kommHer: true, "auto_trade": true, "auto_mine": true, "auto_salvage": true, "follow": true, "protect": true,
	"attack": true, "hold": true, "retreat": true, "patrol": true, "repair": true, "repair_modules": true, "rearm": true, "collect": true,
	"fly_to": true, "dock": true, "leave_fleet": true, "protect_station": true,
}

// beantworte versteht den Satz, handelt und antwortet. false heisst: Das Modell
// soll mit allen Werkzeugen weitermachen; c.deut sagt ihm, was gemeint ist.
func (c *Controller) beantworte(ctx context.Context, tools []mcp.Tool, ereignis string) (antwort string, erledigt bool) {
	_, hatSay := FindeTool(tools, "say")
	_, hatOrder := FindeTool(tools, "order")
	if hatSay && hatOrder && c.vorgabe == nil {
		if text := c.fluchtregel(); text != "" {
			return c.sprich(ctx, tools, text), true
		}
	}
	if !hatSay || !hatOrder || c.mehrereFunksprueche(ereignis) || reBedingung.MatchString(c.frage) && !istFrage(c.frage) && !ichTue(c.frage) {
		return "", false
	}
	if text := c.ceoBestaetigt(ctx, tools, time.Now()); text != "" {
		c.deut = &deutung{sinn: c.frage, art: artFrage, thema: "other"}
		return c.sprich(ctx, tools, text), true
	}
	if text, gemeint := c.vergissGelerntes(); gemeint {
		return c.sprich(ctx, tools, text), true
	}
	if text, gemeint := c.vergissGesagtes(); gemeint {
		return c.sprich(ctx, tools, text), true
	}
	if sicher, auftrag, gemeint := c.rueckfrage(time.Now()); gemeint {
		c.deut = &deutung{sinn: c.frage, art: artFrage, thema: "other"}
		if auftrag != "" {
			beginn := time.Now()
			sicher = c.redeInRolle(ctx, "", auftrag)
			c.notiereGespraech(auftrag, sicher, beginn)
		}
		return c.sprich(ctx, tools, sicher), true
	}
	if c.loeseNummer(time.Now()) {
		c.deut = &deutung{sinn: c.frage, art: artPlausch}
		return c.sprich(ctx, tools, c.t("Gut, dann ändere ich nichts.")), true
	}
	if c.vorgabe == nil && c.nachhaken == nil {
		text := c.warumAntwort(time.Now())
		if nurVertippt(c.frage) {
			text = c.t("Bei mir kam nur „%s“ an. Was soll ich tun?", strings.TrimSpace(c.frage))
		}
		if text != "" {
			c.deut = &deutung{sinn: c.frage, art: artFrage, thema: "other"}
			return c.sprich(ctx, tools, text), true
		}
	}
	ganz := c.frage
	if reCrewWort.MatchString(ganz) && len(c.andere()) > 0 {
		c.frischeLage(ctx, tools)
		c.deut = &deutung{sinn: c.frage, art: artFrage, thema: "other"}
		return c.sprich(ctx, tools, c.crewText()), true
	}
	if reWoBistDu.MatchString(ganz) && len(strings.Fields(ganz)) <= 7 {
		if c.frischeLage(ctx, tools); len(c.gefuehrteListe()) > 0 {
			c.deut = &deutung{sinn: c.frage, art: artFrage, thema: "ships"}
			return c.sprich(ctx, tools, c.berichtUeber(c.gefuehrteListe())), true
		}
	}
	if text := c.ceoAuftrag(ctx, tools, time.Now()); text != "" {
		c.deut = &deutung{sinn: c.frage, art: artFrage, thema: "other"}
		return c.sprich(ctx, tools, text), true
	}
	if c.buch.ceo && reFraktionsfrage.MatchString(c.frage) && istFrage(c.frage) {
		if text, _ := c.ausDemLagebild(ctx, tools, true); text != "" {
			c.deut = &deutung{sinn: c.frage, art: artFrage, thema: "other"}
			return c.sprich(ctx, tools, text), true
		}
	}
	for _, auskunft := range []func() string{
		func() string { return c.stationsAuskunft(ctx, tools, time.Now()) },
		func() string { return c.letzteAntwort(ctx, tools, time.Now()) },
		func() string { return c.zweifelAntwort(ctx, tools, time.Now()) },
		func() string { return c.vergleichAntwort(ctx, tools) },
		func() string { return c.ortsAuskunft(ctx, tools) },
		c.unbekanntesSchiff,
		func() string {
			if !c.fragtNachGewinn() {
				return ""
			}
			return c.gewinnAuskunft(ctx, tools)
		},
		func() string {
			if !c.fragtNachSchiffsbau() {
				return ""
			}
			return c.bauAuskunft(ctx, tools)
		},
	} {
		if text := auskunft(); text != "" {
			c.deut = &deutung{sinn: c.frage, art: artFrage, thema: "game"}
			text = c.sprich(ctx, tools, text)
			c.zeigeWeg(ctx, tools, text)
			return text, true
		}
	}
	c.frage = ohneKorrekturwort(ganz)
	var d *deutung
	if c.vorgabe != nil {
		v := *c.vorgabe
		d = &v
	} else if fragtNachNamen(ganz) {
		d = &deutung{art: artPlausch} // steht in keinem Handbuch
	} else {
		lies := func() *deutung { return c.beimThema(c.wendeGelerntesAn(c.deute(ctx, tools)), time.Now()) }
		var fertig bool
		warOffen := c.nachhaken != nil
		if d, fertig = c.loeseNachfrage(lies, time.Now()); fertig {
			c.frage = ganz
			c.deut = &deutung{sinn: c.frage, art: artPlausch}
			return c.sprich(ctx, tools, c.t("Gut, dann ändere ich nichts.")), true
		}
		if d == nil {
			d = lies()
		}
		if !warOffen {
			n := c.liesGegen(ctx, d)
			if n == nil {
				n = c.stehtHerum(d)
			}
			if n != nil {
				c.frage, c.nachhaken = ganz, n
				c.deut = &deutung{sinn: c.frage, art: artFrage, thema: "other"}
				c.protokoll("info", c.t("Nicht sicher verstanden, darum fragt er nach: %s", n.frage))
				return c.sprich(ctx, tools, n.frage), true
			}
		}
	}
	if d != nil && d.art == artBefehl && nurVerbot(c.frage) {
		d.art, d.auftraege = artPlausch, nil
	}
	c.frage = ganz
	if ctx.Err() == nil && c.gibAb(d) {
		c.abgegeben = true
		return "", true
	}
	if d == nil || d.art == artBefehl {
		if text := c.fragtNachNummer(time.Now()); text != "" && ctx.Err() == nil {
			c.deut = &deutung{sinn: c.frage, art: artFrage, thema: "other"}
			return c.sprich(ctx, tools, text), true
		}
		if text := c.fremderBefehl(); text != "" && ctx.Err() == nil {
			c.deut = &deutung{sinn: c.frage, art: artPlausch}
			return c.sprich(ctx, tools, text), true
		}
	}
	if d == nil && ctx.Err() == nil {
		c.lerneAusKorrektur(&deutung{}, time.Now()) // gerade das nicht Verstandene wird oft korrigiert
	}
	if d == nil || ctx.Err() != nil {
		return "", ctx.Err() != nil
	}
	c.deut = d
	d.gegeben = d.auftraege
	if d.art != artBefehl && hoerSchleife(c.frage) {
		// Aus Rauschen macht die Spracherkennung denselben Satz in Dauerschleife.
		c.protokoll("info", c.t("Nur Geräusche im Mikrofon, darauf antwortet niemand: %s", kurzText(c.frage, 80)))
		c.deut = nil
		return "", true
	}
	if d.art == artBefehl && c.nurEigenes(d) {
		return c.sprich(ctx, tools, c.t("Dein eigenes Schiff fliegst nur du. Befehle gebe ich an: %s.", c.gefuehrteNamen())), true
	}
	if c.nurZugestimmt(d) {
		c.protokoll("info", c.t("Kein Befehl nötig: Der Spieler hat nur zugestimmt."))
		c.deut = nil
		return "", true
	}
	c.protokoll("info", c.t("Verstanden als: %s", d.text()))
	c.lerneAusKorrektur(d, time.Now())
	beginn, tatsachen := time.Now(), ""
	defer func() {
		if erledigt {
			c.notiereGespraech(tatsachen, antwort, beginn)
		}
		c.zuvor = KuerzeText("„"+c.frage+"“ = "+d.text(), 300)
		if antwort != "" && d.art == artFrage {
			c.zuvor += ". " + c.t("Du hast geantwortet: „%s“", KuerzeText(antwort, 160)) // „Dann bring es in die Werft“
		}
	}()
	switch d.art {
	case artBefehl:
		for i, a := range d.auftraege {
			if a.befehl == "fly_to" && a.was != "" {
				if _, genannt := c.feind(ctx, tools, ereignis, a.was); genannt {
					d.auftraege[i].befehl = "attack" // „schnapp dir den Reaver“ ist kein Ausflug
				}
			}
		}
		for _, a := range d.auftraege {
			if a.befehl == "buy" && reMunition.MatchString(a.was) {
				return c.sprich(ctx, tools, c.t("Raketen sind im Spiel keine Ware, darum kann kein Schiff sie holen. Jedes Schiff lädt sie selbst an einer Station nach.")+" "+c.raketenAuskunft(ctx, tools)), true
			}
		}
		if text := c.klaereSchutz(ctx, tools, d); text != "" {
			return c.sprich(ctx, tools, text), true
		}
		var fakten []string
		var macht, nein, namen, laeuft []string
		for _, a := range d.auftraege {
			if !ohneAngaben[a.befehl] && !brauchtAuswahl[a.befehl] && c.neueBefehle[a.befehl] == "" {
				return "", false
			}
		}
		offen, geleert := false, false
		for _, g := range d.gruppen() {
			var gut, absagen []string
			ok := false
			if schon, rest := c.schonDabei(g); len(schon) > 0 {
				laeuft = append(laeuft, schon...)
				for _, s := range g.schiffe {
					if !enthaelt(rest, s) {
						d.erledigt(s)
					}
				}
				if g.schiffe = rest; len(rest) == 0 {
					continue
				}
			}
			if voll, rest := c.leertVolle(ctx, tools, g); len(voll) > 0 {
				laeuft, geleert = append(laeuft, voll...), true
				for _, s := range g.schiffe {
					if !enthaelt(rest, s) {
						d.erledigt(s)
					}
				}
				if g.schiffe = rest; len(rest) == 0 {
					continue
				}
			}
			if brauchtAuswahl[g.befehl] {
				gut, absagen, ok = c.mitAuswahl(ctx, tools, g.befehl, g.was, g.schiffe)
			} else {
				gut, absagen, ok = c.gibBefehle(ctx, tools, ereignis, g.befehl, g.was, g.schiffe)
			}
			if !ok {
				offen = true
				continue
			}
			fakten = append(fakten, c.ergebnisText(g.befehl, gut, absagen))
			if g.befehl == "sell" && d.danachArbeit && len(gut) > 0 {
				laeuft = append(laeuft, c.schickeDanachArbeiten(ctx, tools, g.schiffe)...)
			}
			nein = append(nein, absagen...)
			if len(gut) > 0 {
				wer := strings.Join(gut, ", ")
				if len(gut) > 2 && len(gut) == len(c.gefuehrteListe()) {
					wer = c.t("Alle %d Schiffe", len(gut))
					for _, g := range gut {
						if strings.Contains(g, " (") {
							wer += ", " + g
						}
					}
				}
				macht = append(macht, wer+": "+strings.TrimSpace(c.befehlKurz(g.befehl)+" "+g.was))
				for _, g := range gut {
					name, _, _ := strings.Cut(g, " (")
					namen = append(namen, name)
				}
			} else if len(absagen) > 0 && len(g.schiffe) == 1 && strings.HasPrefix(absagen[0], fmt.Sprint(g.schiffe[0]["name"])) {
				namen = append(namen, fmt.Sprint(g.schiffe[0]["name"]))
			}
			for _, s := range g.schiffe {
				d.erledigt(s)
			}
		}
		if ctx.Err() != nil {
			return "", true
		}
		if offen {
			return "", false
		}
		text := strings.Join(append(laeuft, fakten...), " ")
		tatsachen = text
		if len(fakten) == 0 && len(laeuft) > 0 {
			// Ein laufender Befehl noch einmal wuerde die Arbeit nur unterbrechen.
			if geleert {
				return c.sprich(ctx, tools, text), true
			}
			return c.sprich(ctx, tools, c.t("Läuft schon.")+" "+text), true
		}
		if len(macht) == 0 && slices.ContainsFunc(d.auftraege, func(a auftrag) bool { return a.befehl == "fly_to" || a.befehl == "dock" }) {
			return c.sprich(ctx, tools, text), true // zu einem unbekannten Ort erfindet das Modell sonst einen Namen
		}
		// Nur sagen, was gilt: Ein kleines Modell liest auch das „falls“ vor.
		bericht := c.t("Das geschieht jetzt: %s.\nMelde ihm genau das in einem kurzen Satz.", strings.Join(macht, "; "))
		if len(macht) == 0 {
			bericht = c.t("Das ging nicht: %s\nSag ihm das in höchstens zwei kurzen Sätzen, mit dem Grund.", strings.Join(nein, " "))
		} else if len(nein) > 0 {
			bericht = c.t("Das geschieht jetzt: %s.\nDas ging nicht: %s\nMelde ihm beides in höchstens zwei kurzen Sätzen.", strings.Join(macht, "; "), strings.Join(nein, " "))
		}
		var spruch string
		heikles := slices.ContainsFunc(d.gegeben, func(a auftrag) bool {
			return slices.Contains([]string{"retreat", "sell", "repair", "repair_modules", "rearm"}, a.befehl)
		}) ||
			!(&deutung{auftraege: d.gegeben}).einBefehl() // mehrere Befehle auf einmal bringt ein kleines Modell durcheinander
		if sicher := strings.Join(fakten, " "); sicher != "" && (heikles || len(nein) > 0 || lokal.FesteBestaetigung(c.model.ActiveModel())) {
			spruch = vorgelesen(sicher)
		} else {
			spruch = c.redeInRolle(ctx, sicher, bericht, namen...)
		}
		return c.sprich(ctx, tools, strings.TrimSpace(spruch+" "+c.nochUnterwegs(d)+" "+strings.Join(laeuft, " "))), true
	case artFrage:
		c.gelesen = nil
		if text := c.fertigeAntwort(ctx, tools, c.themaZu(d.thema)); text != "" {
			tatsachen = text
			text = c.sprich(ctx, tools, c.inSeinerArt(ctx, text))
			if reStationGesucht.MatchString(c.frage) {
				c.zeigeWeg(ctx, tools, text)
			}
			return text, true
		}
		if c.fuerLagebild(d.thema) {
			if text, belegt := c.ausDemLagebild(ctx, tools, false); text != "" {
				tatsachen = belegt
				return c.sprich(ctx, tools, c.ganzeGruppe(text)), true
			}
		}
		fakten := c.auskunftZuAllem(ctx, tools, d.thema)
		if fakten == "" {
			return "", false
		}
		if reFassung.MatchString(c.frage) && c.themaZu(d.thema) == "own" {
			tatsachen = fakten
			return c.sprich(ctx, tools, fakten), true // das Modell nennt sonst die Ladung als Grenze
		}
		text, belegt := c.beantworteSpielfrage(ctx, tools, fakten, func(fakten string) string {
			auftrag := c.t("Das sind die Tatsachen dazu:\n%s\nBeantworte damit genau seine Frage, mit Namen und Zahlen von hier. Steht die Antwort nicht da, sag ihm das. Nur die Antwort, kein Spruch danach.", fakten)
			if reTastenzeile.MatchString(fakten) && (reWoWie.MatchString(c.frage) || reTastenfrage.MatchString(c.frage)) {
				auftrag += " " + c.t("Braucht er eine Taste, nenne sie so, wie sie in der Tastenzeile steht, zum Beispiel „F“.")
			}
			if strings.Count(fakten, "\n") > 3 {
				// Hinter langen Tatsachen hat ein kleines Modell die Frage schon vergessen.
				auftrag += " " + c.t("Seine Frage war: „%s“", KuerzeText(c.frage, 200))
			}
			if teile := zweiFragen(c.frage); teile != nil {
				auftrag += " " + c.t("Er fragt zwei Dinge: „%s“ und „%s“. Beantworte beide, jedes in einem Satz.", teile[0], teile[1])
			}
			sicher := gesprochen(fakten)
			if namen := c.ueberblick(sicher); namen != "" {
				return c.redeUeberAlle(ctx, sicher, namen)
			}
			if c.themaZu(d.thema) == "screen" {
				sicher = c.t("Das kann ich auf deinem Bildschirm gerade nicht erkennen.") // nie Rohtext vorlesen
			}
			if sicher == "" {
				sicher = c.t("Das finde ich im Handbuch nicht.")
			}
			return c.redeInRolle(ctx, sicher, auftrag)
		})
		if teile := zweiFragen(c.frage); teile != nil && len(c.gelesen) > 0 && rePreisfrage.MatchString(teile[1]) && !rePreisGenannt.MatchString(text) {
			text += " " + c.t("Den Preis sehe ich von hier nicht, der steht an der Station auf der jeweiligen Seite.")
		}
		if c.ohneAuskunft(text) {
			// Im Handbuch steht es nicht. Vielleicht meinte er seinen Spielstand oder das Gespraech.
			if t, b := c.ausDemLagebild(ctx, tools, true); t != "" {
				text, belegt = t, b
			}
		}
		tatsachen = belegt
		text = c.sprich(ctx, tools, text)
		if t := c.themaZu(d.thema); t == "game" || t == "screen" {
			c.zeigeWeg(ctx, tools, text)
		}
		return text, true
	}
	if plauschAbsicht(c.frage) == plauschFrage && len(c.gefuehrteListe()) > 0 {
		// Auch beim Plaudern erfindet er sonst, was im Spiel los ist.
		if text, belegt := c.ausDemLagebild(ctx, tools, false); text != "" {
			tatsachen = belegt
			return c.sprich(ctx, tools, text), true
		}
	}
	auftragText := c.t(plauschAbsicht(c.frage)) + " " + c.t("Kündige keine Taten an und erfinde keine Neuigkeiten.")
	if len(c.buch.beimNamen(c.frage)) > 0 || istFrage(c.frage) && reSchiffswort.MatchString(c.frage) {
		auftragText = c.t("Zur Einordnung, was gerade los ist:") + "\n" + c.schiffsbericht() + "\n" + auftragText
	}
	auftragText = c.zusammenhang(time.Now()) + auftragText
	sicher := ""
	if fragtNachNamen(c.frage) {
		sicher = c.t("Hier spricht %s, dein "+map[bool]string{false: "Begleiter", true: "Helfer"}[c.istAssistent]+".", c.cfg.BegleiterName)
	}
	return c.sprich(ctx, tools, c.redeInRolle(ctx, sicher, auftragText)), true
}

var reMitWem = regexp.MustCompile(`(?i)\b(?:mit wem (?:spreche|rede|sprech|red|hab)|wer (?:bist du|ist da|ist dran|spricht)|wie hei(?:ß|ss)t du|who (?:are you|is this|is there|am i (?:talking|speaking))|what(?:'s| is) your name)\b`)

// fragtNachNamen: „Hallo, mit wem spreche ich?“ Laengere Saetze wollen noch mehr wissen.
func fragtNachNamen(frage string) bool {
	return len(strings.Fields(frage)) <= 8 && reMitWem.MatchString(frage)
}

var (
	reNochDabei     = regexp.MustCompile(`(?i)^(?:(?:ist|sind|the|der|die|das) )?[\p{L}\d -]{3,30} (?:noch|still) (?:am|beim|im|at|in|unterwegs|dabei|trading|mining)\b[^,]{0,20}$`)
	reKlappt        = regexp.MustCompile(`(?i)\b(?:nicht|nix|not|won't|don't)\b`)
	reSollenWir     = regexp.MustCompile(`(?i)^\W*(?:[\p{L}\d]+, )?(?:soll(?:en|ten|te)? (?:wir|ich)|should (?:we|i))\b`)
	reAngriffsfrage = regexp.MustCompile(`(?i)angr[ei]|attack|schie[ßs]|fight|kämpf|pirat|feind|gegner|enem`)
	reEinbauen      = regexp.MustCompile(`(?i)\bein(?:zu)?bau\w*|\bbau\w*\b.*\bein\b|\btausch\w*|\baustausch\w*|\binstall\w*|\b(?:swap|fit|replace)\b`)
	reReparieren    = regexp.MustCompile(`(?i)repar|repair|\bfix`)
)

var (
	rePlauschTadel  = regexp.MustCompile(`(?i)\b(?:falsch|unsinn|quatsch|stuss|blödsinn|nerv\w*|dumm\w*|versteh\w* (?:mich|du|gar) \w*|hör\w* (?:mir )?(?:mal )?zu|kapier\w*|wrong|nonsense|stupid|annoying|listen to me)\b`)
	rePlauschDank   = regexp.MustCompile(`(?i)\b(?:dank\w*|merci|thx|thanks|thank you)\b`)
	rePlauschLob    = regexp.MustCompile(`(?i)\b(?:gut gemacht|super|klasse|spitze|toll\w*|prima|perfekt|stark|bravo|well done|great|good job|awesome|nice)\b`)
	rePlauschWitz   = regexp.MustCompile(`(?i)\b(?:witz\w*|joke\w*)\b`)
	rePlauschGruss  = regexp.MustCompile(`(?i)^\W*(?:hallo|hi|hey|moin|servus|guten (?:morgen|tag|abend)|hello|good (?:morning|evening))\b`)
	rePlauschGefuhl = regexp.MustCompile(`(?i)\bich bin (?:\w+ )?(?:müde|traurig|fertig|kaputt|genervt|sauer|allein|einsam|gestresst|krank)\b|\b(?:langweil\w*|mir geht'?s|i'?m (?:tired|sad|bored|lonely))\b`)
)

const plauschFrage = "Antworte ihm genau darauf, wie ein Freund, der mit an Bord ist. Nenne etwas Bestimmtes, biete nicht nur Hilfe an."

// reWennIch: „Wenn ich mal reich bin, kauf ich mir …“ sagt, was er selbst vorhat.
var (
	reWennIch    = regexp.MustCompile(`(?i)^\W*(?:(?:wenn|sobald|falls|irgendwann) ich\b[^,.;]*,|irgendwann) *(?:dann |da )?(\pL+) ich\b|^\W*(?:if|when|once) i\b.*[, ]i(?:'ll| will) (\pL+)`)
	reWunschVerb = regexp.MustCompile(`(?i)^(?:brauch|will|möcht|hätt|wünsch|erwart|need|want|expect)`)
)

// ichTue: Der Spieler erzaehlt, was er selbst tut oder vorhat.
func ichTue(frage string) bool {
	if reIchTue.MatchString(frage) {
		return true
	}
	m := reWennIch.FindStringSubmatch(frage)
	return m != nil && !reWunschVerb.MatchString(m[1]+m[2])
}

// plauschAbsicht gibt auch beim Plaudern genau eine Absicht vor, siehe
// antwortAbsicht. Sonst sagt ein kleines Modell zu allem „Alles klar“.
func plauschAbsicht(worte string) string {
	switch {
	case fragtNachNamen(worte):
		return "Er will wissen, mit wem er spricht. Sag ihm deinen Namen und dass du sein Begleiter bist."
	case nurVerbot(worte):
		return "Bestätige ihm in einem Satz, dass ihr das nicht macht."
	case reNichtsGesagt.MatchString(worte):
		return "Er hat gar nichts gesagt, du hast dich verhört. Gib das kurz zu."
	case rePlauschEinladung.MatchString(worte):
		return "Er lädt dich zum Spaß ein. Nimm die Einladung gut gelaunt an."
	case rePlauschWitz.MatchString(worte):
		return "Erzähl ihm einen kurzen, harmlosen Witz."
	case rePlauschTadel.MatchString(worte):
		return "Er ist unzufrieden mit dir. Entschuldige dich kurz und frag, was du anders machen sollst."
	case rePlauschDank.MatchString(worte):
		return "Er bedankt sich. Sag ihm in deiner Art, dass du das gern gemacht hast."
	case rePlauschLob.MatchString(worte):
		return "Er lobt. Freu dich in deiner Art kurz darüber."
	case rePlauschGruss.MatchString(worte):
		return "Grüß ihn in deiner Art zurück."
	case rePlauschGefuhl.MatchString(worte):
		return "Er erzählt, wie es ihm geht. Geh mitfühlend darauf ein."
	case istFrage(worte):
		return plauschFrage
	}
	return "Sag ihm in deiner Art, was du zu genau dem meinst, was er gesagt hat. Lacht er, lach mit. Stellt er sich etwas vor oder schwärmt er, spinn den Gedanken mit eigenen Worten weiter. Frag nur dann, was er meint, wenn der Satz gar keinen Sinn ergibt."
}

func (d *deutung) text() string {
	if d.art == artFrage {
		return d.art + " " + d.thema
	}
	teile, liste := []string{}, d.auftraege
	if len(d.gegeben) > 0 {
		liste = d.gegeben // sonst fehlt nach dem Ausfuehren, was er wollte
	}
	for _, a := range liste {
		teile = append(teile, strings.TrimSpace(fmt.Sprintf("%v: %s %s", a.schiff["name"], a.befehl, a.was)))
	}
	return strings.TrimSpace(d.art + " " + strings.Join(teile, ", "))
}

// reTastenzeile: So nennt das Handbuch die Tasten, etwa „SHIFT + A: Autopilot“.
var reTastenzeile = regexp.MustCompile(`(?m)^(?:[A-Z]|[A-Z]{2,}[A-Z0-9 +]*|F\d+): `)

type gruppe struct {
	befehl, was string
	schiffe     []map[string]any
}

func (d *deutung) gruppen() (out []gruppe) {
naechster:
	for _, a := range d.auftraege {
		for i := range out {
			if out[i].befehl == a.befehl && out[i].was == a.was {
				out[i].schiffe = append(out[i].schiffe, a.schiff)
				continue naechster
			}
		}
		out = append(out, gruppe{a.befehl, a.was, []map[string]any{a.schiff}})
	}
	return out
}

func (d *deutung) erledigt(s map[string]any) {
	rest := d.auftraege[:0:0]
	for _, a := range d.auftraege {
		if fmt.Sprint(a.schiff["id"]) != fmt.Sprint(s["id"]) {
			rest = append(rest, a)
		}
	}
	d.auftraege = rest
}

func (d *deutung) schiffe() (out []map[string]any) {
	da := map[string]bool{}
	for _, a := range d.auftraege {
		if id := fmt.Sprint(a.schiff["id"]); !da[id] {
			da[id] = true
			out = append(out, a.schiff)
		}
	}
	return out
}

// deutungsHinweis sagt dem Modell mit Werkzeugen, was schon verstanden ist.
func (c *Controller) deutungsHinweis() string {
	teile := []string{}
	for _, a := range c.deut.auftraege {
		wort := a.befehl
		if eigeneWorte[wort] != nil || wort == "other" {
			wort = "?"
		}
		z := fmt.Sprintf("ship %v (%v), order %s", a.schiff["id"], a.schiff["name"], wort)
		if a.was != "" {
			z += " („" + a.was + "“)"
		}
		teile = append(teile, z)
	}
	return "\n" + c.t("Das ist ein Befehl: %s. Rufe in einer Antwort order für jedes Schiff einzeln auf, mit allen Angaben, die der Befehl braucht, und dann say mit einem kurzen Satz.", strings.Join(teile, "; "))
}

// ---------- Antworten in der Rolle, die der Spieler festgelegt hat ----------

var (
	reZahl       = regexp.MustCompile(`\d+(?:[.,'\x{202f}\x{a0}]\d{3})*`)
	reKeineZiff  = regexp.MustCompile(`\D`)
	reUeberIhn   = regexp.MustCompile(`(?i)\b(?:der|dem|den|des) spielers?\b|\bthe player\b`)
	reZeilenende = regexp.MustCompile(`\s*\n+\s*`)
)

// rollenAnweisung: wer spricht und wie es klingt, beides aus dem Spiel.
func (c *Controller) rollenAnweisung() string {
	var system string
	wesen := c.wesen
	if c.spracheJetzt() == "en" {
		system = "You are " + c.cfg.BegleiterName + ", the player's companion in space, talking to them over ship radio. \nrede is what you say to them: one or two short, complete, correct sentences with punctuation, the way people really talk, in the player's language. Address them as you.\n"
		if wesen != "" {
			system += "This is your character, chosen by the player. It only shapes how you sound and is no topic: " + KuerzeText(wesen, 500) + "\n"
		}
	} else {
		system = "Du bist " + c.cfg.BegleiterName + ", Begleiter des Spielers im Weltraum, und sprichst mit ihm über Bordfunk. \nrede ist das, was du zu ihm sagst: ein bis zwei kurze, ganze, sprachlich richtige Sätze mit Satzzeichen, so wie Menschen wirklich reden, in der Sprache des Spielers. Du duzt ihn.\n"
		if wesen != "" {
			system += "So bist du, der Spieler hat es festgelegt. Es prägt nur, wie du klingst, und ist kein Thema: " + KuerzeText(wesen, 500) + "\n"
		}
	}
	if c.istAssistent { // „Wer bist du?“ beantwortete der Helfer mit „dein Begleiter“
		system = strings.NewReplacer(", Begleiter des Spielers im Weltraum,", ", der Helfer des Spielers im Weltraum,", "the player's companion in space", "the player's helper in space").Replace(system)
	}
	return system + c.crewZeile()
}

// redeInRolle laesst das Modell nur die gesprochenen Worte schreiben, in dem
// Charakter aus dem Spiel. Weicht es von den Tatsachen ab, gilt der sichere Text.
func (c *Controller) redeInRolle(ctx context.Context, sicher, auftrag string, schiffe ...string) string {
	system := c.rollenAnweisung()
	text := ""
	if n := len(c.buch.notizen); n > 0 {
		text += c.t("Das sollst du dir merken:") + " " + strings.Join(c.buch.notizen, " / ") + "\n"
	}
	gehoert := c.frage
	if c.deut != nil && c.deut.art == artFrage && c.deut.thema == "money" && !istFrage(c.frage) && len(strings.Fields(c.frage)) < 6 {
		gehoert = c.t("Wie viele Credits habe ich?") // „Michelle Credits habe ich“ spricht er sonst nach
	}
	text += c.t("Der Spieler sagt: „%s“", KuerzeText(gehoert, 400)) + "\n" + auftrag
	if len(schiffe) == 1 {
		text += " " + c.t("Nenne dabei %s beim Namen.", schiffe[0])
	}
	pruefe := func(zusatz string) (string, string) {
		spruch, grund := c.sprichWorte(ctx, system, text+zusatz, sicher, schiffe)
		if grund == "" && len(schiffe) > 0 && c.redetMitSchiffen(spruch) {
			grund = c.t("gibt den Befehl an den Spieler weiter")
		}
		return spruch, grund
	}
	spruch, grund := pruefe("")
	if grund != "" && sicher != "" {
		// Meist hat sich das Modell nur in einer langen Liste verlaufen.
		zusatz := " " + c.t("Sag es in einem einzigen Satz und nimm nur das Wichtigste.")
		if len(schiffe) > 0 {
			zusatz = " " + c.t("Sprich über die Schiffe („sie“), nicht zu ihnen. Ein einziger Satz.")
		}
		spruch, grund = pruefe(zusatz)
	}
	if grund != "" && sicher == "" {
		spruch, grund = pruefe(" " + c.t("Sag es mit anderen Worten als vorher.")) // meist hat er sich nur wiederholt
	}
	if grund == "" {
		return spruch
	}
	if sicher == "" {
		return c.t("Ich höre dich.")
	}
	c.protokoll("info", c.t("Der Satz des Modells passte nicht (%s), Wingvox sagt die Tatsachen selbst.", grund))
	return vorgelesen(sicher)
}

// reAnIhn: „Mach das jetzt“ sagt der Spieler zum Begleiter, nicht umgekehrt.
var reAnIhn = regexp.MustCompile(`(?i)^(?:(?:na )?(?:klar|gut|okay|ok|los)[,.!]? )?(?:mach|geh|hau|flieg|schick|fahr|do it|go|ihr)\b`)

// reFalscherTaeter: Nicht er selbst und nicht der Spieler fliegt los, sondern die Schiffe.
var reFalscherTaeter = regexp.MustCompile(`(?i)^(?:ich (?:bin|komme|fliege)|du (?:kannst|musst|sollst)|i am|i'm|you can|you must)\b`)

// redetMitSchiffen: „Pechvogel, ab in die Werft“ hoert der Spieler, nicht das Schiff.
func (c *Controller) redetMitSchiffen(spruch string) bool {
	if reAnIhn.MatchString(spruch) || reFalscherTaeter.MatchString(spruch) {
		return true
	}
	anrede, _, da := strings.Cut(spruch, ",")
	return da && slices.ContainsFunc(c.buch.mitKennung(), func(s map[string]any) bool {
		return strings.EqualFold(strings.TrimSpace(anrede), textFeld(s, "name"))
	})
}

var (
	reJa   = regexp.MustCompile(`(?i)^\W*(?:ja|yes)\b`)
	reNein = regexp.MustCompile(`(?i)^\W*(?:nein|nee|no|nope)\b`)
)

// Aus „bringt Eis nach Varna“ macht das Modell gern „hat Eis nach Varna gebracht“.
var (
	reNochNicht  = regexp.MustCompile(`\b(?:unterwegs|bringt|holt|kauft|verkauft|liefert)\b`)
	reSchonGetan = regexp.MustCompile(`(?i)\b(?:hat|haben|ist|sind|wurden?)\b.*\b(?:geholt|gekauft|gebracht|verkauft|geliefert|angekommen)\b`)
)

var reAufzaehlung = regexp.MustCompile(`(?m)\s*^- `)

// sprichWorte holt einen Satz vom Modell. grund sagt, warum er nicht taugt.
func (c *Controller) sprichWorte(ctx context.Context, system, text, sicher string, schiffe []string) (spruch, grund string) {
	roh := c.kurzeAnfrage(ctx, "sprechen", system, text, redeForm, 220)
	if r := textFeld(argumentAlsMap(roh), "rede"); r != "" {
		roh = r
	}
	roh = reZeilenende.ReplaceAllString(roh, " ")
	// Schiffsnamen setzen Modelle gern in Sternchen, sonst sind das Gesten.
	roh = reBetont.ReplaceAllStringFunc(roh, func(w string) string {
		if len(c.buch.beimNamen(w)) > 0 {
			return strings.Trim(w, "*_")
		}
		return w
	})
	spruch = saubererFunkspruch(roh, c.cfg.BegleiterName, 600)
	spruch = c.ohneWiederholung(spruch)
	if len(schiffe) == 1 {
		spruch = c.bisZumSchiff(spruch)
	}
	return spruch, c.untreu(spruch, sicher)
}

// befehlKurz nennt den Befehl in wenigen Worten, ohne die Umschreibungen.
func (c *Controller) befehlKurz(wort string) string {
	for _, b := range befehlsSinn {
		if b.wort == wort {
			sinn := b.de
			if c.spracheJetzt() == "en" {
				sinn = b.en
			}
			sinn, _, _ = strings.Cut(sinn, ",")
			return sinn
		}
	}
	if wort == c.lahmlegen {
		sinn, _, _ := strings.Cut(c.lahmSinn(), ",")
		return sinn
	}
	return strings.ReplaceAll(wort, "_", " ")
}

// bisZumSchiff behaelt die Bestaetigung bis zu dem Satz, der das Schiff nennt.
// Danach kommt nur noch Beiwerk, und dort erfindet ein kleines Modell. Fehlt
// der Name ganz, ist die Bestaetigung nichts wert.
func (c *Controller) bisZumSchiff(text string) string {
	saetze := inSaetze(text)
	for i, satz := range saetze {
		if len(c.buch.beimNamen(satz)) > 0 {
			return strings.Join(saetze[:i+1], " ")
		}
	}
	return ""
}

// hoerSchleife: mindestens viermal hintereinander dieselben Worte.
func hoerSchleife(text string) bool {
	worte := inWorte(text)
	for p := 1; p <= 10 && p*4 <= len(worte); p++ {
		gleich := 0
		for i := p; i < len(worte); i++ {
			if worte[i] == worte[i-p] {
				gleich++
			}
		}
		if gleich*10 >= (len(worte)-p)*9 {
			return true
		}
	}
	return false
}

// nurEigenes: Der Befehl gilt dem Schiff, in dem der Spieler sitzt. Kein anderes
// Schiff darf ihn stattdessen ausfuehren.
func (c *Controller) nurEigenes(d *deutung) bool {
	if !c.meintEigenes() {
		return false
	}
	for _, a := range d.auftraege {
		if art := c.neueBefehle[a.befehl]; art == neuFeind || art == neuFreund {
			return false
		}
		switch a.befehl {
		case "follow", "protect", kommHer, "attack", anDieArbeit: // hier ist „mein Schiff“ das Ziel
			return false
		}
	}
	return true
}

func (c *Controller) gefuehrteListe() []map[string]any {
	return slices.DeleteFunc(slices.Clone(nachKennung(c.buch.mitKennung())), c.istEigenes)
}

func (c *Controller) gefuehrteNamen() string {
	var namen []string
	for _, s := range c.gefuehrteListe() {
		namen = append(namen, textFeld(s, "name"))
	}
	return strings.Join(namen, ", ")
}

// abgenutzt findet Sprueche wie „Hau rein“, die ohne Schiff und Zahl auskommen
// und in dieser Sitzung schon fielen, auch mit anderem Ende.
func (c *Controller) abgenutzt(satz string) bool {
	kopf, _, _ := strings.Cut(satz, ",")
	worte := inWorte(kopf)
	if len(worte) < 2 || len(worte) > 6 || reZahl.MatchString(satz) || len(c.buch.beimNamen(satz)) > 0 {
		return false
	}
	return c.gefallen[strings.Join(worte, " ")]
}

func (c *Controller) merkeFloskeln(text string) {
	if c.gefallen == nil || len(c.gefallen) > 400 {
		c.gefallen = map[string]bool{}
	}
	for _, satz := range inSaetze(text) {
		kopf, _, _ := strings.Cut(satz, ",")
		c.gefallen[strings.Join(inWorte(kopf), " ")] = true
	}
}

// ohneWiederholung streicht Saetze, die der Begleiter gerade erst gesagt hat.
// Im Auftrag stehen sie nicht, denn dort schreibt ein kleines Modell sie ab.
func (c *Controller) ohneWiederholung(text string) string {
	var gut []string
	for _, satz := range inSaetze(text) {
		worte := strings.Join(inWorte(satz), " ")
		alt := slices.ContainsFunc(c.letzteSprueche, func(s spruch) bool {
			return strings.Contains(" "+strings.Join(inWorte(s.text), " ")+" ", " "+worte+" ")
		})
		if worte != "" && !alt {
			gut = append(gut, strings.TrimSpace(satz))
		}
	}
	if frisch := slices.DeleteFunc(slices.Clone(gut), c.abgenutzt); len(frisch) > 0 {
		gut = frisch
	}
	return strings.Join(gut, " ")
}

// untreu prueft einen Satz gegen die Tatsachen: Jede Zahl muss daher kommen.
func (c *Controller) untreu(spruch, sicher string) string {
	if spruch == "" || istStillWort(spruch) || strings.ContainsAny(spruch, "{}[]") {
		return c.t("leer")
	}
	if reUeberIhn.MatchString(spruch) {
		return c.t("redet über statt mit dem Spieler")
	}
	if sicher == "" {
		return ""
	}
	if len(c.gelesen) == 0 && reHandbuchwort.MatchString(spruch) && !reHandbuchwort.MatchString(sicher) {
		return c.t("beruft sich auf das Handbuch")
	}
	if reNochNicht.MatchString(sicher) && reSchonGetan.MatchString(spruch) && !reSchonGetan.MatchString(sicher) {
		return c.t("noch nicht geschehen")
	}
	if reJa.MatchString(sicher) && reNein.MatchString(spruch) {
		return c.t("widerspricht den Tatsachen")
	}
	if art := c.gefragteArt(); art != nil && strings.HasPrefix(sicher, c.t(art.keine)) && !reVerneint.MatchString(spruch) {
		return c.t("widerspricht den Tatsachen")
	}
	bekannt := map[string]bool{}
	for _, z := range reZahl.FindAllString(sicher+" "+c.frage, -1) {
		bekannt[reKeineZiff.ReplaceAllString(z, "")] = true
	}
	for _, z := range reZahl.FindAllString(spruch, -1) {
		if !bekannt[reKeineZiff.ReplaceAllString(z, "")] {
			return c.t("falsche Zahl")
		}
	}
	if reZeitwort.MatchString(spruch) && !reZeitwort.MatchString(sicher+" "+c.frage) {
		return c.t("erfundene Zeit")
	}
	return ""
}
