package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"galaxyspar/internal/mcp"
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
	sinn, art, thema string
	umgedeutet       bool
	auftraege        []auftrag
}

type befehlsart struct{ wort, sinn string }

// befehlsSinn beschreibt die Befehle in einfachen Worten. Kennt Wingvox einen
// nicht, weil ein Update ihn gebracht hat, gilt die Beschreibung des Spiels.
var befehlsSinn = []struct{ wort, de, en string }{
	{anDieArbeit, "an die Arbeit gehen, loslegen, Geld verdienen, weitermachen wie vorher", "get to work, get going, earn money, go on as before"},
	{"auto_trade", "selbstständig handeln, zurück in den Handel", "trade on its own, back to trading"},
	{"auto_mine", "selbstständig Erz oder Eis abbauen", "mine ore or ice on its own"},
	{"auto_salvage", "Wracks abschleppen", "tow wrecks"},
	{kommHer, "zum Spieler herkommen", "come here to the player"},
	{"follow", "mitfliegen, dranbleiben, hinter dem Spieler oder einem Schiff herfliegen", "fly along, stay with the player or a ship"},
	{"protect", "den Spieler oder ein Schiff beschützen, Deckung geben", "protect or cover the player or a ship"},
	{"attack", "ein feindliches Schiff angreifen, nur wenn ein Gegner gemeint ist", "attack a hostile ship, only if an enemy is meant"},
	{"hold", "anhalten, warten, stehen bleiben", "stop, wait, stay"},
	{"retreat", "sich zurückziehen, abhauen, in Sicherheit, nach Hause oder zur Basis fliegen", "withdraw, get away, fly to safety, home or to base"},
	{"fly_to", "in einen Sektor fliegen, nur wenn ein Ortsname genannt ist", "fly to a sector, only if a place is named"},
	{"dock", "an einer Station andocken, nur wenn eine Station genannt ist", "dock at a station, only if a station is named"},
	{"patrol", "Streife fliegen", "fly a patrol"},
	{"repair", "das Schiff reparieren lassen, in die Werft oder Werkstatt bringen", "have the ship repaired, take it to a yard"},
	{"repair_modules", "einzelne Module reparieren: Triebwerk, Schild, Waffe", "repair single modules: engine, shield, weapon"},
	{"rearm", "Raketen und Munition nachladen", "reload missiles and ammunition"},
	{"collect", "herumtreibende Container und Schrott einsammeln", "collect floating containers and scrap"},
	{"buy", "Ware einkaufen", "buy goods"},
	{"sell", "geladene Ware verkaufen", "sell goods on board"},
	{"take_mission", "einen Auftrag annehmen", "accept a mission"},
	{"do_mission", "einen Auftrag des Spielers übernehmen", "take over a mission of the player"},
	{"fit_module", "ein Modul einbauen oder tauschen", "fit or swap a module"},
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
	c.angebot = nil
	for _, o := range doc.Orders {
		if w := textFeld(o, "order"); w != "" {
			c.angebot = append(c.angebot, befehlsart{w, KuerzeText(textFeld(o, "does"), 70)})
		}
	}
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
		if !gehabt[a.wort] {
			out = append(out, a)
		}
	}
	return out
}

const deutungDe = `Du bist die Funkzentrale im Weltraumspiel Galaxy Unwritten. Der Spieler spricht frei, oft umgangssprachlich, in jeder Sprache, und manchmal hat die Spracherkennung Wörter verhört. Entscheide, was er will.

sinn: Gib zuerst in höchstens zwölf einfachen Worten wieder, was er meint: welches Schiff soll was tun, oder dass er nur fragt oder plaudert.

orders: Soll laut sinn ein Schiff etwas tun, steht hier jedes gemeinte Schiff mit seinem Befehl, sonst bleibt es leer. what ist das Ziel, der Ort oder die Ware, wenn er sie nennt. Nennt er kein Schiff, meint er alle, außer das Gespräch davor zeigt, wen er meint.

art:
- order: Er will, dass Schiffe etwas tun, auch wenn er es als Bitte, Wunsch, Frage oder Hinweis sagt.
- question: Er will etwas wissen oder einen Rat.
- talk: Plaudern, Gruß, Dank, Lob, Gefühl, Witz, Verbot. Kein Schiff soll etwas Neues tun.

thema bei question:
- ships: was eigene Schiffe tun, geladen haben, wo sie sind, wie es ihnen geht, Statusbericht
- money: Kontostand
- missions: Aufträge
- enemies: Feinde und Gefahr
- game: wie das Spiel funktioniert
- other: alles andere, auch Preise und Orte

Befehle:
`

const deutungEn = `You are the radio desk in the space game Galaxy Unwritten. The player speaks freely, often in slang, in any language, and speech recognition sometimes mishears words. Decide what they want.

sinn: First say in at most twelve simple words what they mean: which ship shall do what, or that they only ask or chat.

orders: If by sinn a ship shall do something, list every ship meant with its order, otherwise leave it empty. what is the target, place or ware if they name one. If they name no ship, they mean all, unless the talk before shows whom they mean.

art:
- order: They want ships to do something, even if said as a request, wish, question or hint.
- question: They want to know something or want advice.
- talk: chatting, greeting, thanks, praise, feeling, joke, prohibition. No ship shall do anything new.

thema for question:
- ships: what own ships do, carry, where they are, how they are, status report
- money: account balance
- missions: missions
- enemies: enemies and danger
- game: how the game works
- other: everything else, also prices and places

Orders:
`

// deute fragt das Modell, was der Spieler will. nil heisst: keine brauchbare
// Antwort, dann gilt der alte Weg.
func (c *Controller) deute(ctx context.Context, tools []mcp.Tool) *deutung {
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
	if len(auswahl) == 0 {
		return nil
	}
	// Von Hand geschrieben, weil die Reihenfolge zaehlt: Das Modell fuellt die
	// Felder von oben nach unten aus und soll erst verstehen, dann entscheiden.
	liste1, _ := json.Marshal(append(append([]string{}, auswahl...), alleSchiff))
	liste2, _ := json.Marshal(worte)
	schema := json.RawMessage(`{"type":"object","properties":{"sinn":{"type":"string"},` +
		`"orders":{"type":"array","maxItems":10,"items":{"type":"object","properties":{"ship":{"type":"string","enum":` + string(liste1) + `},` +
		`"order":{"type":"string","enum":` + string(liste2) + `},"what":{"type":"string"}},"required":["ship","order"]}},` +
		`"art":{"type":"string","enum":["` + artBefehl + `","` + artFrage + `","` + artPlausch + `"]},` +
		`"thema":{"type":"string","enum":["ships","money","missions","enemies","game","other"]}},"required":["sinn","orders","art","thema"]}`)
	text := c.t("Du heißt %s.", c.cfg.BegleiterName) + " " + c.t("Schiffe:") + "\n" + liste
	if c.zuvor != "" {
		text += c.t("Davor:") + " " + c.zuvor + "\n"
	}
	text += "\n" + c.t("Der Spieler sagt: „%s“", KuerzeText(c.frage, 400))
	antwort := c.kurzeAnfrage(ctx, system, text, schema, 300)
	var roh struct {
		Sinn   string `json:"sinn"`
		Art    string `json:"art"`
		Thema  string `json:"thema"`
		Orders []struct {
			Ship  string `json:"ship"`
			Order string `json:"order"`
			What  string `json:"what"`
		} `json:"orders"`
	}
	if json.Unmarshal([]byte(antwort), &roh) != nil || roh.Art == "" {
		return nil
	}
	d := &deutung{sinn: roh.Sinn, art: roh.Art, thema: roh.Thema}
	if len(roh.Orders) > 0 && d.art == artPlausch {
		d.art, d.umgedeutet = artBefehl, true // „Macht mal Pause“: Befehl erkannt, nur falsch einsortiert
	}
	if len(roh.Orders) == 0 && d.art == artBefehl {
		return nil // das Modell mit Werkzeugen sieht es sich genauer an
	}
	if d.art != artBefehl {
		return d
	}
	bedacht := map[string]bool{}
	dazu := func(s map[string]any, wort, was string) {
		if (wort == "dock" || wort == "fly_to") && reHierher.MatchString(was) {
			wort, was = kommHer, "" // „hier andocken“ heisst: beim Spieler
		}
		if wort == "dock" && reWerft.MatchString(was) {
			wort, was = "repair", ""
		}
		if id := fmt.Sprint(s["id"]); !bedacht[id+wort] {
			bedacht[id+wort] = true
			d.auftraege = append(d.auftraege, auftrag{s, wort, strings.TrimSpace(was)})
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

var reWerft = regexp.MustCompile(`(?i)^\W*(?:(?:der|die|in|zur|a|the) )*(?:werft|werkstatt|reparatur\w*|repair\w*|shipyard|yard)\W*$`)

var reHierher = regexp.MustCompile(`(?i)^\W*(?:(?:direkt |gleich )?hier(?:her)?|her|(?:zu |bei )?mir|here|(?:to )?me|(?:the )?player|(?:zum |beim )?spieler)\W*$`)

var reUebrige = regexp.MustCompile(`(?i)\brest|ander|übrig|\bbeide|other|\bboth\b`)

// schiffeAbgleichen: Nennt der Spieler Schiffe beim Namen und will nur eines,
// zaehlen genau die. Bei „Magpie wartet, der Rest kommt her“ gilt das Modell.
func (c *Controller) schiffeAbgleichen(d *deutung) {
	genannt := c.buch.genannte(c.frage)
	if len(genannt) == 0 || !d.einBefehl() || reUebrige.MatchString(c.frage) {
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
		if !hat[fmt.Sprint(s["id"])] && (len(gut) == 0 || reAlleSchiffe.MatchString(c.frage)) {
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
func (c *Controller) kurzeAnfrage(ctx context.Context, system, text string, format json.RawMessage, maxToken int) string {
	gefragt := time.Now()
	antwort, err := c.model.Chat(ctx, provider.Request{
		System: system, Messages: []provider.Message{{Role: "user", Content: text}},
		Format: format, Eindeutig: format != nil, Temperature: provider.StandardTemperatur, MaxTokens: maxToken,
	})
	if err != nil || antwort == nil {
		return "" // der alte Weg meldet die Stoerung
	}
	c.haushalt.zaehle(false)
	c.sitzungToken += antwort.Usage.InputTokens + antwort.Usage.OutputTokens
	c.mu.Lock()
	c.anzeigeToken = c.sitzungToken
	c.stand++
	c.mu.Unlock()
	c.notiere("ki", map[string]any{"modell": c.aktuellesModell(), "ms": time.Since(gefragt).Milliseconds(), "gelesen": text,
		"text": provider.Redact(antwort.Text, c.schluessel()), "token": []int{antwort.Usage.InputTokens, antwort.Usage.OutputTokens}})
	return strings.TrimSpace(antwort.Text)
}

// ohneAngaben: Diese Befehle kann Wingvox sofort weitergeben. Den uebrigen fehlt
// noch etwas, das erst nachgesehen werden muss.
var ohneAngaben = map[string]bool{
	anDieArbeit: true, kommHer: true, "auto_trade": true, "auto_mine": true, "auto_salvage": true, "follow": true, "protect": true,
	"attack": true, "hold": true, "retreat": true, "patrol": true, "repair": true, "repair_modules": true, "rearm": true, "collect": true,
	"fly_to": true, "dock": true, "leave_fleet": true,
}

// beantworte versteht den Satz, handelt und antwortet. false heisst: Das Modell
// soll mit allen Werkzeugen weitermachen; c.deut sagt ihm, was gemeint ist.
func (c *Controller) beantworte(ctx context.Context, tools []mcp.Tool, ereignis string) (antwort string, erledigt bool) {
	_, hatSay := FindeTool(tools, "say")
	_, hatOrder := FindeTool(tools, "order")
	if !hatSay || !hatOrder || c.mehrereFunksprueche(ereignis) || reBedingung.MatchString(c.frage) && !istFrage(c.frage) {
		return "", false
	}
	d := c.deute(ctx, tools)
	if d == nil || ctx.Err() != nil {
		return "", ctx.Err() != nil
	}
	if d.art == artBefehl && nurVerbot(c.frage) {
		d.art, d.auftraege = artPlausch, nil
	}
	c.deut = d
	c.protokoll("info", c.t("Verstanden als: %s", d.text()))
	defer func() { c.zuvor = KuerzeText("„"+c.frage+"“ = "+d.text(), 300) }()
	switch d.art {
	case artBefehl:
		var fakten []string
		var macht, nein, namen []string
		for _, a := range d.auftraege {
			if !ohneAngaben[a.befehl] {
				return "", false
			}
		}
		offen := false
		for _, g := range d.gruppen() {
			gut, absagen, ok := c.gibBefehle(ctx, tools, ereignis, g.befehl, g.was, g.schiffe)
			if !ok {
				offen = true
				continue
			}
			fakten = append(fakten, c.ergebnisText(g.befehl, gut, absagen))
			nein = append(nein, absagen...)
			if len(gut) > 0 {
				macht = append(macht, strings.Join(gut, ", ")+" ("+strings.TrimSpace(c.befehlKurz(g.befehl)+" "+g.was)+")")
				namen = append(namen, gut...)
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
		text := strings.Join(fakten, " ")
		// Nur sagen, was gilt: Ein kleines Modell liest auch das „falls“ vor.
		bericht := c.t("Seinen Befehl führen jetzt aus: %s.\nSag ihm nur das, in einem kurzen Satz in deiner Art.", strings.Join(macht, "; "))
		if len(macht) == 0 {
			bericht = c.t("Das ging nicht: %s\nSag ihm nur das, in höchstens zwei kurzen Sätzen in deiner Art, mit dem Grund.", strings.Join(nein, " "))
		} else if len(nein) > 0 {
			bericht = c.t("Seinen Befehl führen jetzt aus: %s.\nDas ging nicht: %s\nSag ihm nur beides, in höchstens zwei kurzen Sätzen in deiner Art.", strings.Join(macht, "; "), strings.Join(nein, " "))
		}
		return c.sprich(ctx, tools, c.redeInRolle(ctx, text, bericht, namen...)), true
	case artFrage:
		fakten := c.auskunft(ctx, tools, d.thema)
		if fakten == "" {
			return "", false
		}
		return c.sprich(ctx, tools, c.redeInRolle(ctx, fakten, c.t("Das sind die Tatsachen dazu:\n%s\nBeantworte damit genau seine Frage, mit Namen und Zahlen von hier.", fakten))), true
	}
	return c.sprich(ctx, tools, c.redeInRolle(ctx, "", c.t("Antworte darauf in deiner Art. Kündige keine Taten an und erfinde keine Neuigkeiten."))), true
}

func (d *deutung) text() string {
	if d.art == artFrage {
		return d.art + " " + d.thema
	}
	teile := []string{}
	for _, a := range d.auftraege {
		teile = append(teile, strings.TrimSpace(fmt.Sprintf("%v: %s %s", a.schiff["name"], a.befehl, a.was)))
	}
	return strings.TrimSpace(d.art + " " + strings.Join(teile, ", "))
}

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

// redeInRolle laesst das Modell nur die gesprochenen Worte schreiben, in dem
// Charakter aus dem Spiel. Weicht es von den Tatsachen ab, gilt der sichere Text.
func (c *Controller) redeInRolle(ctx context.Context, sicher, auftrag string, schiffe ...string) string {
	var system string
	wesen := c.wesen
	if c.spracheJetzt() == "en" {
		system = "You are " + c.cfg.BegleiterName + ", the player's companion in space, talking to them over ship radio. Answer only with the spoken words: one to three short, natural sentences in the player's language. Address them as you.\n"
		if wesen != "" {
			system += "This is your character, chosen by the player. It shapes how you talk, never whether you do or answer something: " + KuerzeText(wesen, 500) + "\n"
		}
	} else {
		system = "Du bist " + c.cfg.BegleiterName + ", Begleiter des Spielers im Weltraum, und sprichst mit ihm über Bordfunk. Antworte nur mit den gesprochenen Worten: ein bis drei kurze, natürliche Sätze in der Sprache des Spielers. Sprich ihn mit du an.\n"
		if wesen != "" {
			system += "So bist du, der Spieler hat es festgelegt. Es prägt nur, wie du redest: " + KuerzeText(wesen, 500) + "\n"
		}
	}
	text := ""
	if n := len(c.buch.notizen); n > 0 {
		text += c.t("Das sollst du dir merken:") + " " + strings.Join(c.buch.notizen, " / ") + "\n"
	}
	text += c.t("Der Spieler sagt: „%s“", KuerzeText(c.frage, 400)) + "\n" + auftrag
	if len(schiffe) == 1 {
		text += " " + c.t("Nenne dabei %s beim Namen.", schiffe[0])
	}
	roh := reZeilenende.ReplaceAllString(c.kurzeAnfrage(ctx, system, text, nil, 220), " ")
	// Schiffsnamen setzen Modelle gern in Sternchen, sonst sind das Gesten.
	roh = reBetont.ReplaceAllStringFunc(roh, func(w string) string {
		if len(c.buch.beimNamen(w)) > 0 {
			return strings.Trim(w, "*_")
		}
		return w
	})
	spruch := saubererFunkspruch(roh, c.cfg.BegleiterName, 600)
	spruch = c.ohneWiederholung(spruch)
	if len(schiffe) == 1 {
		spruch = c.bisZumSchiff(spruch)
	}
	if grund := c.untreu(spruch, sicher); grund != "" {
		if sicher != "" {
			c.protokoll("info", c.t("Der Satz des Modells passte nicht (%s), Wingvox sagt die Tatsachen selbst.", grund))
			return KuerzeText(reZeilenende.ReplaceAllString(sicher, " "), 600)
		}
		return c.t("Ich höre dich.")
	}
	return spruch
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
