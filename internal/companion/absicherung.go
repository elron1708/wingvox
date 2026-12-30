package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"galaxyspar/internal/mcp"
)

// Absicherung fuer lokale Modelle: Was der Spieler eindeutig gesagt hat, prueft
// das Programm selbst. Das Modell versteht den Satz, das Programm sorgt dafuer,
// dass das richtige Schiff den Befehl bekommt und der Funk knapp bleibt.

var (
	reDank = regexp.MustCompile(`(?i)^\W*(?:(?:vielen|besten|lieben) dank|danke|dankeschön|gut gemacht|gute arbeit|super|prima|klasse|perfekt|thanks|thank you|well done|good job|nice)\b`)

	// reWeiter: „Super, dann los“ ist Zustimmung und kein blosses Lob.
	reWeiter = regexp.MustCompile(`(?i)\b(?:mach|los|nach|zu[mr]?|auf|ja|tu|dann|jetzt|weiter|go|do|to|yes|then|now)\b`)

	// reBefehlswort: Woerter, mit denen ein Spieler ein Schiff losschickt.
	reBefehlswort = regexp.MustCompile(`(?i)\b(?:soll(?:en|t|st)?|folg|begleit|eskort|beschütz|schütz|verteidig|greif|angreif|attackier|reparier|zur reparatur|flick|bau\S* .*\bab\b|abbau|schürf|stopp|halt|anhalt|bleib|zurück|warte|dock|flieg|tausch|wechsel|ersetz|austausch|umrüst|rüst|bau\S* .*\bein\b|einbau|sammel|sammle|einsammel|patrouill|überwach|bewach|raketen|munition|nachlad|handeln|handle\b|zieh|flieh|räum|säuber|weiter|übernimm|übernehm|nimm|erledig|verlass|schließ|kümmer|füll|komm|kehr|bring|hol|liefer|verkauf|kauf|lad|schick|sende|lass|follow|escort|protect|defend|guard|attack|repair|mine\b|stop|hold|stay|wait|dock|fly|swap|replace|fit|install|equip|collect|pick up|come|return|bring|fetch|deliver|sell|buy|load|send|let|patrol|rearm|reload|retreat|trade|continue|take over|clear)`)

	// reGefahrFrage: Nur dann gehoeren fremde Schiffe in die Lage. Sonst warnen
	// kleine Modelle in jeder Antwort vor demselben Piraten.
	reGefahrFrage = regexp.MustCompile(`(?i)pirat|feind|gegner|angr|greif|kampf|gefahr|bedroh|sicher|kontakt|radar|scanner|wer ist|in der nähe|enem|hostile|attack|fight|danger|threat|safe|contact|nearby|who is`)

	// reNurFrage: Der Spieler will etwas wissen oder einen Rat, keine Tat.
	reNurFrage = regexp.MustCompile(`(?i)^\W*(?:(?:sollen|sollten|soll|sollte) (?:wir|ich)\b|was (?:meinst|hältst|denkst)|lohnt|wie ?viel|wie heißt|wie geht|wo |wer |was macht|welche|wann |warum |(?:sag|sage|nenn|verrat)e? (?:mir|uns)\b|should (?:we|i)\b|tell me\b|what do you think|is it worth|how much|how many|where |who |which |when |why )`)

	reBitte       = regexp.MustCompile(`(?i)^\W*(?:\pL+[,!]? )?(?:kannst|könntest|würdest|magst|can|could|would|will) (?:du|ihr|you)\b`)
	reLosschicken = regexp.MustCompile(`(?i)\b(?:hole?|schicke?|bringe?|sende|rufe?|fetch|send|bring) (?:mir |mal |bitte |me |jetzt |sofort )*(?:alle|die|den|das|meine?n?|unsere?n?|all|the|my|our)\b`)

	reModul   = regexp.MustCompile(`(?i)modul|schild|triebwerk|antrieb|waffe|geschütz|scanner|generator|panzerung|turm|shield|engine|weapon|\bgun|turret|armou?r`)
	reMehrere = regexp.MustCompile(`(?i)\b(?:und|beide|alle|flotte|and|both|all|everyone|everybody|fleet)\b`)

	reSchiffsfeld = regexp.MustCompile(`(?i)ship|vessel|unit|^ids?$`)
)

// umgebungsFelder beschreiben fremde Schiffe in der Naehe.
var umgebungsFelder = []string{"contacts", "nearby", "nearby_ships", "radar"}

func ohneUmgebung(raw string) string {
	var doc map[string]any
	if json.Unmarshal([]byte(raw), &doc) != nil {
		return raw
	}
	for _, k := range umgebungsFelder {
		delete(doc, k)
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return raw
	}
	return string(b)
}

// nurDank meldet Lob oder Dank ohne neuen Auftrag.
func nurDank(frage string) bool {
	return reDank.MatchString(frage) && !reBefehlswort.MatchString(frage) && !reWeiter.MatchString(frage) && !istFrage(frage)
}

// nurFrage meldet eine reine Frage. Folgt noch ein Satz, kann er ein Befehl sein.
func nurFrage(frage string) bool {
	return reNurFrage.MatchString(frage) && !reLosschicken.MatchString(frage) && len(inSaetze(frage)) == 1
}

func (c *Controller) nurFrage() bool {
	if c.deut != nil {
		return c.deut.art == artFrage
	}
	return nurFrage(c.frage)
}

// istBitte: „Kannst du die Magpie zu mir schicken?“ klingt wie eine Frage, ist
// aber ein Befehl. Ebenso „Sag mir, wie lange du brauchst, oder hol alle her“.
func (c *Controller) istBitte() bool {
	return (reBitte.MatchString(c.frage) || reLosschicken.MatchString(c.frage)) && reBefehlswort.MatchString(c.frage) && len(c.ziele()) > 0
}

// istBefehl: Der Spieler meint ein eigenes Schiff und sagt, was es jetzt tun soll.
func (c *Controller) istBefehl() bool {
	if c.deut != nil {
		return c.deut.art == artBefehl
	}
	frage := c.frage
	return frage != "" && (!istFrage(frage) || c.istBitte()) && !nurDank(frage) && reBefehlswort.MatchString(frage) && len(c.ziele()) > 0 && !nurVerbot(frage) && !reBedingung.MatchString(frage)
}

// absicht sagt dem Modell vorab, was der Spieler will, wenn es eindeutig ist.
func (c *Controller) absicht() string {
	switch {
	case c.deut != nil && c.deut.art == artBefehl:
		return c.deutungsHinweis()
	case nurDank(c.frage):
		return "\n" + c.t("Das ist nur ein Dank: ein kurzer Satz mit say, kein order.")
	case reWitz.MatchString(c.frage):
		return "\n" + c.t("Der Spieler will einen Witz hören: Erzähl mit say einen kurzen, fertigen Weltraumwitz mit Pointe. Erkläre ihn nicht.")
	case c.nurFrage():
		return c.rechnung() + c.befinden() + "\n" + c.t("Das ist nur eine Frage: Kein order. Suche die Antwort in den Angaben hier (Schiffe mit zustand, Credits, Aufträge, Stationen) und sag sie mit say, mit Namen und Zahl. Preise zeigt market. Nur wenn auch Nachsehen nichts bringt, sag, dass du es nicht weißt.")
	case c.istBefehl():
		if len(c.ziele()) > 1 {
			return "\n" + c.t("Das ist ein Befehl für mehrere Schiffe: Rufe in einer Antwort order für jedes einzeln auf (%s) und dann say mit einem kurzen Satz.", c.zielText())
		}
		return "\n" + c.t("Das ist ein Befehl: Rufe in einer Antwort erst order auf (%s) und dann say mit einem kurzen Satz.", c.zielText())
	case nurVerbot(c.frage):
		return "\n" + c.t("Der Spieler verbietet etwas: Tu genau das nicht. Kein order, außer zum Anhalten. Bestätige mit einem kurzen say.")
	case c.wennSonst():
		return c.schadensstand() + "\n" + c.t("Prüfe die Bedingung an den Daten hier und entscheide dich für einen der beiden Befehle. Rufe in einer Antwort erst order auf (%s) und dann say mit einem kurzen Satz.", c.zielText())
	case reBedingung.MatchString(c.frage) && !istFrage(c.frage) && len(c.ziele()) > 0:
		return "\n" + c.t("Der Befehl hat eine Bedingung (%s). Prüfe sie an den Daten hier. Trifft sie jetzt zu, rufe order auf. Trifft sie nicht zu, tu nur, was für diesen Fall gesagt ist. Danach ein kurzes say.", c.zielText()) + c.schadensstand()
	}
	return c.rechnung()
}

func (c *Controller) zielText() string {
	var ziele []string
	for _, s := range c.ziele() {
		ziele = append(ziele, fmt.Sprintf("%v = id %v", s["name"], s["id"]))
	}
	return strings.Join(ziele, ", ")
}

// moeglichkeiten fragt das Spiel, was die genannten Schiffe gerade koennen. So
// kennt das Modell auch Befehle, die erst ein Spiel-Update gebracht hat. Bietet
// das Spiel die Auskunft nicht oder anders an, entfaellt sie still.
func (c *Controller) moeglichkeiten(ctx context.Context, tools []mcp.Tool) string {
	if c.vorabAus["options"] || !c.istBefehl() && !c.wennSonst() {
		return ""
	}
	tool, ok := FindeTool(tools, "options")
	if !ok {
		return ""
	}
	schema, _ := leseSchema(tool)
	feld := ""
	for name := range schema.Properties {
		if reSchiffsfeld.MatchString(name) && (feld == "" || name < feld) {
			feld = name
		}
	}
	fest := map[string]any{}
	for _, r := range schema.Required {
		if r == "about" && reModul.MatchString(c.frage) {
			fest[r] = "modules"
		} else if r != feld {
			return ""
		}
	}
	schiffe := c.ziele()
	if feld == "" {
		schiffe = schiffe[:1] // eine Auskunft fuer alle
	}
	text := ""
	for _, s := range schiffe[:min(2, len(schiffe))] {
		args := map[string]any{}
		for k, v := range fest {
			args[k] = v
		}
		if feld != "" {
			args[feld] = s["id"]
			c.pruefeArgumente(tool, args)
		}
		res, err := c.host.CallTool(ctx, tool.Name, args)
		if ctx.Err() != nil {
			return ""
		}
		auskunft := ""
		if err == nil && res != nil && !res.IsError {
			auskunft = strings.TrimSpace(res.Text())
			if _, fehler := mcpFehlerAusText(auskunft); fehler {
				auskunft = ""
			}
		}
		if auskunft == "" {
			if c.vorabAus == nil {
				c.vorabAus = map[string]bool{}
			}
			c.vorabAus["options"] = true
			break
		}
		text += "\n" + c.t("Laut Spiel möglich (%v):", s["name"]) + " " + SaubereToolErgebnis(kompaktesJSON(auskunft), 1400)
	}
	return text
}

// offeneSchiffe: Bei „Magpie und Kestrel sollen folgen“ vergessen kleine
// Modelle gern das zweite Schiff.
func (c *Controller) offeneSchiffe() []map[string]any {
	genannt := c.ziele()
	if len(genannt) < 2 || c.deut == nil && !reMehrere.MatchString(c.frage) || !c.istBefehl() {
		return nil
	}
	var offen []map[string]any
	for _, s := range genannt {
		if !c.befohlen[fmt.Sprint(s["id"])] {
			offen = append(offen, s)
		}
	}
	return offen
}

// merkeBefohlen haelt fest, welche Schiffe in dieser Runde bedacht wurden.
func (c *Controller) merkeBefohlen(args map[string]any) {
	if c.befohlen == nil {
		c.befohlen = map[string]bool{}
	}
	for _, v := range args {
		if liste, ok := v.([]any); ok {
			for _, e := range liste {
				c.befohlen[fmt.Sprint(e)] = true
			}
			continue
		}
		c.befohlen[fmt.Sprint(v)] = true
	}
}

// mahnung sagt dem Modell nach einer leeren Zusage genau, was fehlt.
func (c *Controller) mahnung() string {
	text := c.t("Noch nicht gesprochen: Du kündigst etwas an, hast es aber nicht getan. Rufe zuerst order auf, danach say. Geht es nicht, sag warum.")
	schiffe := c.ziele()
	if c.gehandelt {
		schiffe = c.offeneSchiffe()
	}
	for _, s := range schiffe {
		text += " " + c.t("Gemeint ist %v mit der id %v.", s["name"], s["id"])
	}
	return text
}

// richtigesSchiff setzt das Schiff ein, das der Spieler genannt hat, falls das
// Modell ein anderes eigenes Schiff gewaehlt hat. Nennt der Spieler keines oder
// mehrere, bleibt die Wahl beim Modell.
func (c *Controller) richtigesSchiff(args map[string]any) (korrigiert bool) {
	genannt := c.ziele()
	if len(genannt) != 1 {
		return false
	}
	soll := genannt[0]["id"]
	eigene := map[string]bool{}
	for _, s := range c.buch.schiffe {
		eigene[fmt.Sprint(s["id"])] = true
	}
	for k, v := range args {
		if !reSchiffsfeld.MatchString(k) {
			continue
		}
		if liste, ok := v.([]any); ok {
			if len(liste) == 1 && eigene[fmt.Sprint(liste[0])] && fmt.Sprint(liste[0]) != fmt.Sprint(soll) {
				args[k], korrigiert = []any{soll}, true
			}
		} else if eigene[fmt.Sprint(v)] && fmt.Sprint(v) != fmt.Sprint(soll) {
			args[k], korrigiert = soll, true
		}
	}
	return korrigiert
}

// pruefeBefehl haelt einen Befehl auf, den niemand gegeben hat, und berichtigt
// das Schiff. Eine Antwort heisst: nicht ausfuehren.
func (c *Controller) pruefeBefehl(tool mcp.Tool, args map[string]any) string {
	if !strings.EqualFold(tool.Name, "order") {
		return ""
	}
	if c.aktuelleAnfrageChat && !c.festerBefehl && c.richtigesWort(args) {
		c.protokoll("info", c.t("Der Spieler wollte etwas anderes, Wingvox nimmt den Befehl %v.", args["order"]))
	}
	c.folgeDemSpieler(tool, args)
	if !c.aktuelleAnfrageChat {
		return ""
	}
	if nurDank(c.frage) {
		c.protokoll("info", c.t("Kein Befehl nötig: Der Spieler hat sich nur bedankt."))
		return c.t("Nicht ausgeführt.") + " " + c.t("Der Spieler hat sich nur bedankt. Antworte mit einem kurzen say.")
	}
	if c.nurFrage() {
		c.protokoll("info", c.t("Kein Befehl nötig: Der Spieler hat nur gefragt."))
		return c.t("Nicht ausgeführt.") + " " + c.t("Der Spieler fragt nur. Antworte mit say und warte auf seine Entscheidung.")
	}
	if nurVerbot(c.frage) && !reAnhalten.MatchString(fmt.Sprint(args)) {
		c.protokoll("info", c.t("Befehl aufgehalten: Der Spieler hat genau das verboten."))
		return c.t("Nicht ausgeführt.") + " " + c.t("Der Spieler hat das verboten. Bestätige mit einem kurzen say.")
	}
	if name := c.ausgenommen(args); name != "" {
		c.uebergangen = true
		c.protokoll("info", c.t("Befehl aufgehalten: %s ist ausgenommen.", name))
		return c.t("Nicht ausgeführt.") + " " + c.t("%s ist ausgenommen. Gemeint sind nur: %s.", name, c.zielText())
	}
	if name := c.ungenannt(args); name != "" {
		c.uebergangen = true
		c.protokoll("info", c.t("Befehl aufgehalten: Von %s war nicht die Rede.", name))
		return c.t("Nicht ausgeführt.") + " " + c.t("Von %s war nicht die Rede. Gemeint sind nur: %s.", name, c.zielText())
	}
	if c.richtigesSchiff(args) {
		c.protokoll("info", c.t("Falsches Schiff gewählt, Wingvox nimmt das vom Spieler genannte."))
	}
	if halt := c.keinErsatz(args); halt != "" {
		return halt
	}
	if strings.EqualFold(textFeld(args, "order"), "fit_module") && textFeld(args, "module") == "" {
		return c.t("Nicht ausgeführt.") + " " + c.t("Es fehlt module: der Name des neuen Moduls, genau wie options ihn beim Händler schreibt.")
	}
	return c.welchesSchiff(tool, args)
}

// welchesSchiff: Fuehrt der Begleiter mehrere Schiffe, lehnt das Spiel einen
// Befehl ohne Schiff ab. Hier erfaehrt das Modell gleich, welche es gibt.
func (c *Controller) welchesSchiff(tool mcp.Tool, args map[string]any) string {
	schema, _ := leseSchema(tool)
	if _, kennt := schema.Properties["ship"]; !kennt || args["ship"] != nil {
		return ""
	}
	if offen := c.offeneSchiffe(); len(offen) == 1 {
		args["ship"] = offen[0]["id"] // die anderen genannten haben ihren Befehl schon
		return ""
	}
	if wort := strings.ToLower(textFeld(args, "order")); !flottenBefehle[wort] && !strings.HasPrefix(wort, "auto_") {
		return ""
	}
	schiffe := nachKennung(c.buch.mitKennung())
	if genannt := c.ziele(); len(genannt) > 0 {
		schiffe = genannt
	}
	if len(schiffe) == 1 || len(schiffe) > 1 && len(c.ziele()) > 0 {
		args["ship"] = schiffe[0]["id"] // die uebrigen ergaenzt ergaenzeFlotte
		return ""
	}
	if len(schiffe) == 0 {
		return ""
	}
	var liste []string
	for _, s := range schiffe {
		liste = append(liste, fmt.Sprintf("%v = %v", s["name"], s["id"]))
	}
	return c.t("Nicht ausgeführt.") + " " + c.t("Es fehlt ship. Diese Schiffe gibt es: %s.", strings.Join(liste, ", "))
}

// ausgenommen nennt das Schiff, das bei „alle außer Kestrel“ trotzdem dran waere.
func (c *Controller) ausgenommen(args map[string]any) string {
	if !reAlleSchiffe.MatchString(c.frage) || !reAusnahme.MatchString(c.frage) {
		return ""
	}
	gemeint := map[string]bool{}
	for _, s := range c.ziele() {
		gemeint[fmt.Sprint(s["id"])] = true
	}
	for _, s := range c.buch.schiffe {
		id := fmt.Sprint(s["id"])
		for k, v := range args {
			if reSchiffsfeld.MatchString(k) && !gemeint[id] && (fmt.Sprint(v) == id || strings.Contains(" "+strings.Trim(fmt.Sprint(v), "[]")+" ", " "+id+" ")) {
				return fmt.Sprint(s["name"])
			}
		}
	}
	return ""
}

// knappeAntwort kuerzt Bestaetigungen: Nach einem Befehl oder einem Dank reicht
// ein Satz, ein kurzes „Verstanden.“ davor zaehlt nicht. Fragen bleiben ganz.
func (c *Controller) knappeAntwort(text string) string {
	if !c.aktuelleAnfrageChat || istFrage(c.frage) || !(c.gehandelt || nurDank(c.frage) || reMerken.MatchString(c.frage)) {
		return text
	}
	saetze := inSaetze(text)
	n := 1
	if len(saetze) > 1 && len([]rune(saetze[0])) < 20 {
		n = 2
	}
	return strings.Join(saetze[:min(n, len(saetze))], " ")
}
