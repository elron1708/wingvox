package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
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
	reBefehlswort = regexp.MustCompile(`(?i)\b(?:soll(?:en|t|st)?|folg|begleit|eskort|beschütz|schütz|verteidig|greif|angreif|attackier|reparier|zur reparatur|flick|bau\S* .*\bab\b|abbau|schürf|stopp|halt|bleib|warte|dock|flieg|tausch|wechsel|ersetz|austausch|umrüst|rüst|bau\S* .*\bein\b|einbau|sammel|sammle|einsammel|komm|kehr|bring|hol|liefer|verkauf|kauf|lad|schick|sende|lass|follow|escort|protect|defend|guard|attack|repair|mine\b|stop|hold|stay|wait|dock|fly|swap|replace|fit|install|equip|collect|pick up|come|return|bring|fetch|deliver|sell|buy|load|send|let)`)

	// reGefahrFrage: Nur dann gehoeren fremde Schiffe in die Lage. Sonst warnen
	// kleine Modelle in jeder Antwort vor demselben Piraten.
	reGefahrFrage = regexp.MustCompile(`(?i)pirat|feind|gegner|angr|greif|kampf|gefahr|bedroh|sicher|kontakt|radar|scanner|wer ist|in der nähe|enem|hostile|attack|fight|danger|threat|safe|contact|nearby|who is`)

	// reNurFrage: Der Spieler will etwas wissen oder einen Rat, keine Tat.
	reNurFrage = regexp.MustCompile(`(?i)^\W*(?:(?:sollen|sollten|soll|sollte) (?:wir|ich)\b|was (?:meinst|hältst|denkst)|lohnt|wie ?viel|wie heißt|wie geht|wo |wer |was macht|welche|wann |warum |should (?:we|i)\b|what do you think|is it worth|how much|how many|where |who |which |when |why )`)

	reMehrere = regexp.MustCompile(`(?i)\b(?:und|beide|alle|and|both|all)\b`)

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
	return reNurFrage.MatchString(frage) && len(inSaetze(frage)) == 1
}

// genannte liefert die eigenen Schiffe, deren Name im Text vorkommt.
func (b *bordbuch) genannte(text string) []map[string]any {
	worte := " " + strings.Join(strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return strings.ContainsRune(" \t\n.,;:!?\"„“”'()", r)
	}), " ") + " "
	var out []map[string]any
	for _, s := range b.schiffe {
		n, _ := s["name"].(string)
		if n = strings.ToLower(strings.TrimSpace(n)); n != "" && s["id"] != nil && strings.Contains(worte, " "+n+" ") {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return fmt.Sprint(out[i]["id"]) < fmt.Sprint(out[j]["id"]) })
	return out
}

// istBefehl: Der Spieler nennt ein eigenes Schiff und sagt, was es tun soll.
func (c *Controller) istBefehl(frage string) bool {
	return frage != "" && !istFrage(frage) && !nurDank(frage) && reBefehlswort.MatchString(frage) && len(c.buch.genannte(frage)) > 0
}

// absicht sagt dem Modell vorab, was der Spieler will, wenn es eindeutig ist.
func (c *Controller) absicht() string {
	switch {
	case nurDank(c.frage):
		return "\n" + c.t("Das ist nur ein Dank: ein kurzer Satz mit say, kein order.")
	case nurFrage(c.frage):
		return "\n" + c.t("Das ist nur eine Frage: Antworte mit say, kein order. Steht die Antwort nirgends hier, sag, dass du es nicht weißt.")
	case c.istBefehl(c.frage):
		var ziele []string
		for _, s := range c.buch.genannte(c.frage) {
			ziele = append(ziele, fmt.Sprintf("%v = id %v", s["name"], s["id"]))
		}
		return "\n" + c.t("Das ist ein Befehl: Rufe jetzt das Werkzeug order auf (%s), danach say mit einem kurzen Satz.", strings.Join(ziele, ", "))
	}
	return ""
}

// moeglichkeiten fragt das Spiel, was die genannten Schiffe gerade koennen. So
// kennt das Modell auch Befehle, die erst ein Spiel-Update gebracht hat. Bietet
// das Spiel die Auskunft nicht oder anders an, entfaellt sie still.
func (c *Controller) moeglichkeiten(ctx context.Context, tools []mcp.Tool) string {
	if c.vorabAus["options"] || !c.istBefehl(c.frage) {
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
	for _, r := range schema.Required {
		if r != feld {
			return ""
		}
	}
	schiffe := c.buch.genannte(c.frage)
	if feld == "" {
		schiffe = schiffe[:1] // eine Auskunft fuer alle
	}
	text := ""
	for _, s := range schiffe[:min(2, len(schiffe))] {
		args := map[string]any{}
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
		text += "\n" + c.t("Laut Spiel möglich (%v):", s["name"]) + " " + SaubereToolErgebnis(kompaktesJSON(auskunft), 700)
	}
	return text
}

// offeneSchiffe: Bei „Magpie und Kestrel sollen folgen“ vergessen kleine
// Modelle gern das zweite Schiff.
func (c *Controller) offeneSchiffe() []map[string]any {
	genannt := c.buch.genannte(c.frage)
	if len(genannt) < 2 || !reMehrere.MatchString(c.frage) || !c.istBefehl(c.frage) {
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
	schiffe := c.buch.genannte(c.frage)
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
	genannt := c.buch.genannte(c.frage)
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
	if !strings.EqualFold(tool.Name, "order") || !c.aktuelleAnfrageChat {
		return ""
	}
	if nurDank(c.frage) {
		c.protokoll("info", c.t("Kein Befehl nötig: Der Spieler hat sich nur bedankt."))
		return c.t("Nicht ausgeführt.") + " " + c.t("Der Spieler hat sich nur bedankt. Antworte mit einem kurzen say.")
	}
	if nurFrage(c.frage) {
		c.protokoll("info", c.t("Kein Befehl nötig: Der Spieler hat nur gefragt."))
		return c.t("Nicht ausgeführt.") + " " + c.t("Der Spieler fragt nur. Antworte mit say und warte auf seine Entscheidung.")
	}
	if c.richtigesSchiff(args) {
		c.protokoll("info", c.t("Falsches Schiff gewählt, Wingvox nimmt das vom Spieler genannte."))
	}
	return ""
}

// knappeAntwort kuerzt Bestaetigungen: Nach einem Befehl oder einem Dank reicht
// ein Satz, ein kurzes „Verstanden.“ davor zaehlt nicht. Fragen bleiben ganz.
func (c *Controller) knappeAntwort(text string) string {
	if !c.aktuelleAnfrageChat || istFrage(c.frage) || !(c.gehandelt || nurDank(c.frage)) {
		return text
	}
	saetze := inSaetze(text)
	n := 1
	if len(saetze) > 1 && len([]rune(saetze[0])) < 20 {
		n = 2
	}
	return strings.Join(saetze[:min(n, len(saetze))], " ")
}
