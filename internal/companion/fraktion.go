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

	"galaxyspar/internal/mcp"
)

// Im Spiel kann ein Begleiter CEO der eigenen Fraktion sein. Diese Befehle gelten
// keinem Schiff, sondern der Fraktion, und bezahlen aus ihrer Staatskasse. Wie das
// Spiel die Fraktion beschreibt, hat noch kein Mitschnitt gezeigt: Darum liest
// Wingvox jedes Feld, ohne seinen Namen zu kennen, und laesst sich Kosten zeigen.

var ceoSinn = []struct {
	wort, de, en string
	sehen        string // options about=
	teuer        bool   // erst die Kosten nennen und fragen
}{
	{"build", "selbst eine Station bauen oder errichten: Außenposten, Fabrik, Wohnstation oder Skyhook", "build a station: outpost, factory, habitat or skyhook", "build", true},
	{"order_ship", "in einer Werft ein neues Schiff für die Fraktion bestellen", "order a new ship for the faction at a yard", "ships", true},
	{"buy_blueprint", "einen Bauplan kaufen", "buy a blueprint", "blueprints", true},
	{"equip_station", "leere Plätze einer Station mit Schilden oder Geschützen ausrüsten", "fit shields or turrets to the empty mounts of a station", "station_gear", true},
	{"repair_ships", "die beschädigten Schiffe der Fraktion reparieren lassen", "have the faction's damaged ships repaired", "", false},
	{"add_goal", "der Fraktion ein neues Ziel setzen", "give the faction a new goal", "", false},
	{"remove_goal", "ein Ziel der Fraktion streichen", "drop a goal of the faction", "", false},
	{"attack_sector", "mit der Fraktion einen Sektor angreifen oder erobern", "attack or conquer a sector with the faction", "", true},
	{"cancel_attack", "den Angriff auf einen Sektor abblasen", "call off the attack on a sector", "", false},
	{"cancel_decision", "eine Entscheidung der Fraktion zurücknehmen", "take back a decision of the faction", "", false},
	{"make_peace", "mit einer anderen Fraktion Frieden schließen", "make peace with another faction", "", true},
	{"build_rights", "fremden Fraktionen erlauben oder verbieten, im eigenen Gebiet zu bauen", "allow or forbid foreign factions to build in the own territory", "", true},
}

type ceoPlan struct {
	args map[string]any
	was  string
	wann time.Time
}

const ceoPlanGilt = 2 * time.Minute

// fraktionMerken: you_lead sagt, ob er CEO ist, faction beschreibt die Fraktion.
func (b *bordbuch) fraktionMerken(x map[string]any) {
	if v, da := x["faction_as_ceo"]; da {
		b.ceo = v != nil && v != false && v != ""
		if !b.ceo {
			b.fraktion = nil
		}
	}
	if f, ok := x["faction"].(map[string]any); ok && x["you_lead"] != nil {
		b.fraktion = f
	}
}

// fraktionsText schreibt auf, was das Spiel ueber die Fraktion meldet.
func (c *Controller) fraktionsText(n int) string {
	if !c.buch.ceo || len(c.buch.fraktion) == 0 {
		return ""
	}
	return KuerzeText(flach("", c.buch.fraktion), n)
}

// flach: „treasury.money: 5000; goals: id 3, what outpost“. Zeilen liest ein
// kleines Modell sicherer als Klammern.
func flach(vorne string, v any) string {
	switch x := v.(type) {
	case map[string]any:
		namen := make([]string, 0, len(x))
		for k := range x {
			namen = append(namen, k)
		}
		sort.Strings(namen)
		var teile []string
		for _, k := range namen {
			if t := flach(strings.ReplaceAll(k, "_", " "), x[k]); t != "" {
				teile = append(teile, t)
			}
		}
		text := strings.Join(teile, ", ")
		if vorne != "" && text != "" {
			return vorne + " (" + text + ")"
		}
		return text
	case []any:
		var teile []string
		for _, e := range x {
			if t := flach("", e); t != "" {
				teile = append(teile, t)
			}
		}
		if len(teile) == 0 {
			return vorne + ": 0"
		}
		return vorne + ": " + strings.Join(teile, "; ")
	case nil:
		return ""
	case float64:
		v = fmt.Sprintf("%.10g", x)
	}
	return strings.TrimSpace(vorne + " " + fmt.Sprint(v))
}

func (c *Controller) ceoBefehle(tools []mcp.Tool) []string {
	tool, ok := FindeTool(tools, "order")
	if !ok || !c.buch.ceo {
		return nil
	}
	schema, _ := leseSchema(tool)
	var feld feldSchema
	_ = json.Unmarshal(schema.Properties["order"], &feld)
	var out []string
	for _, b := range ceoSinn {
		if slices.Contains(feld.Enum, any(b.wort)) || slices.ContainsFunc(c.angebot, func(a befehlsart) bool { return a.wort == b.wort }) {
			out = append(out, b.wort)
		}
	}
	return out
}

var (
	reCeoJa   = regexp.MustCompile(`(?i)^\W*(?:ja|jo|jep|klar|ok(?:ay)?|genau|gern\w*|mach|bau|los|einverstanden|yes|yeah|sure|do it|go ahead)\b`)
	reCeoNein = regexp.MustCompile(`(?i)\b(?:nein|nicht|nö|lass|warte|stopp?|doch nicht|no|don't|wait|cancel)\b`)
)

// ceoBestaetigt loest ein, was er vorhin angekuendigt hat.
func (c *Controller) ceoBestaetigt(ctx context.Context, tools []mcp.Tool, jetzt time.Time) string {
	if p := c.ceoPlan; p != nil {
		c.ceoPlan = nil
		if jetzt.Sub(p.wann) < ceoPlanGilt {
			switch {
			case reCeoNein.MatchString(c.frage):
				return c.t("Gut, dann ändere ich nichts.")
			case reCeoJa.MatchString(c.frage):
				return c.gibCeoBefehl(ctx, tools, p.args, p.was)
			}
		}
	}
	return ""
}

// ceoAuftrag versteht einen Auftrag an die Fraktion. Leer heisst: Es war keiner.
func (c *Controller) ceoAuftrag(ctx context.Context, tools []mcp.Tool, jetzt time.Time) string {
	worte := c.ceoBefehle(tools)
	if len(worte) == 0 || c.nurHilfe || len(c.buch.beimNamen(c.frage)) > 0 {
		return ""
	}
	c.frischeLage(ctx, tools)
	en := c.spracheJetzt() == "en"
	liste := ""
	for _, b := range ceoSinn {
		if slices.Contains(worte, b.wort) {
			liste += "- " + b.wort + ": " + map[bool]string{false: b.de, true: b.en}[en] + "\n"
		}
	}
	form, _ := json.Marshal(map[string]any{"type": "object", "required": []string{"sinn", "befehl"},
		"properties": map[string]any{"sinn": map[string]any{"type": "string"}, "befehl": map[string]any{"type": "string", "enum": append([]string{"keiner"}, worte...)}}})
	var wahl struct{ Befehl string }
	system := c.t("Du führst als CEO die Fraktion des Spielers. Befiehlt er etwas davon? Nur wenn er es jetzt getan haben will. Fragt er nur, plaudert er oder geht es um einzelne Schiffe, nimm keiner. Schreib zuerst bei sinn in wenigen Wörtern, was er erreichen will, dann bei befehl das, was dazu passt.")
	if json.Unmarshal([]byte(c.kurzeAnfrage(ctx, "fraktion", system+"\n\n"+liste, c.t("Der Spieler sagt: „%s“", KuerzeText(c.frage, 400)), form, 90)), &wahl) != nil || !slices.Contains(worte, wahl.Befehl) {
		return ""
	}
	b := ceoSinn[0]
	for _, x := range ceoSinn {
		if x.wort == wahl.Befehl {
			b = x
		}
	}
	was := map[bool]string{false: b.de, true: b.en}[en]
	args, kosten, fehlt := c.ceoAngaben(ctx, tools, b.wort, b.sehen)
	if fehlt != "" {
		return fehlt
	}
	if !b.teuer {
		return c.gibCeoBefehl(ctx, tools, args, was)
	}
	c.ceoPlan = &ceoPlan{args, was, jetzt}
	text := c.t("Du willst: %s.", bisDoppelpunkt(was))
	if a := c.ceoWorte(args); a != "" {
		text += " " + c.t("Verstanden habe ich: %s.", a)
	}
	if kosten != "" {
		text += " " + c.t("Das Spiel sagt dazu: %s.", kosten)
	} else {
		text += " " + c.t("Was es kostet, sagt mir das Spiel nicht.")
	}
	return text + " " + c.t("Soll ich das machen?")
}

func (c *Controller) ceoWorte(args map[string]any) string {
	rest := map[string]any{}
	for k, v := range args {
		if k != "order" {
			rest[k] = v
		}
	}
	return flach("", rest)
}

// ceoAngaben fuellt aus, was der Befehl braucht. Jede Nummer muss aus dem Spiel
// stammen, eine geratene wuerde anderswo bauen oder den Falschen angreifen.
func (c *Controller) ceoAngaben(ctx context.Context, tools []mcp.Tool, wort, sehen string) (args map[string]any, kosten, fehlt string) {
	args = map[string]any{"order": wort}
	if wort == "repair_ships" {
		return args, "", ""
	}
	tool, _ := FindeTool(tools, "order")
	schema, _ := leseSchema(tool)
	felder, hinweise := map[string]any{}, ""
	for _, k := range []string{"what", "sector", "station", "ware", "amount", "id"} {
		var f struct {
			Description string `json:"description"`
		}
		if raw, da := schema.Properties[k]; da && json.Unmarshal(raw, &f) == nil {
			felder[k] = map[string]any{"type": "string"}
			hinweise += "- " + k + ": " + KuerzeText(f.Description, 260) + "\n"
		}
	}
	daten := c.t("Die Fraktion:") + "\n" + c.fraktionsText(1800) + "\n" + c.t("Orte:") + "\n"
	for i, p := range c.plaetze(ctx, tools, func([]platz) bool { return false }) {
		if i < 60 {
			daten += fmt.Sprintf("%v = %s", p.id, p.name)
			if p.istStation() {
				daten += " (station, " + p.sektor + ")"
			} else {
				daten += " (sector)"
			}
			daten += "\n"
		}
	}
	if sehen != "" && sehen != "build" {
		daten += c.t("Zur Auswahl:") + "\n" + c.ceoOptionen(ctx, tools, map[string]any{"about": sehen}, 3000)
	}
	form, _ := json.Marshal(map[string]any{"type": "object", "properties": felder, "required": sortierteKennungen(felder)})
	var roh map[string]string
	system := c.t("Fülle die Angaben für den Befehl %s aus. Nimm nur, was der Spieler gesagt hat, und die passende Nummer aus den Daten. Was er nicht gesagt hat oder der Befehl nicht braucht, bleibt leer.", wort) + "\n" + hinweise
	if json.Unmarshal([]byte(c.kurzeAnfrage(ctx, "fraktion", system, daten+"\n"+c.t("Der Spieler sagt: „%s“", KuerzeText(c.frage, 400)), form, 160)), &roh) != nil {
		return nil, "", c.t("Das habe ich nicht sicher verstanden. Sag es mir bitte noch einmal genauer.")
	}
	brauchtWas := map[string][]string{"build": {"what", "sector"}, "order_ship": {"what", "station"}, "buy_blueprint": {"what"}, "equip_station": {"station"},
		"add_goal": {"what"}, "remove_goal": {"id"}, "attack_sector": {"sector"}, "cancel_attack": {"sector"}, "cancel_decision": {"id"}, "make_peace": {"id"}, "build_rights": {"what"}}[wort]
	darf := append(map[string][]string{"build": {"ware", "amount"}, "order_ship": {"amount"}, "equip_station": {"what"}, "add_goal": {"sector", "ware", "amount"}, "build_rights": {"id"}}[wort], brauchtWas...)
	for k, v := range roh {
		v = strings.TrimSpace(v)
		if v == "" || felder[k] == nil || !slices.Contains(darf, k) { // was der Befehl nicht braucht, hat das Modell nur geraten
			continue
		}
		if k == "what" || k == "ware" {
			args[k] = v
			continue
		}
		if _, ok := fuehrendeZahl(v); !ok && (k == "sector" || k == "station") { // der Name statt der Nummer
			if id := c.sucheOrt(ctx, tools, k, v); id != nil {
				args[k] = id
				continue
			}
		}
		n, ok := fuehrendeZahl(v)
		quelle := daten
		if k == "amount" {
			quelle = c.frage
		}
		if !ok || !slices.Contains(reNummern.FindAllString(quelle, -1), fmt.Sprintf("%.0f", n)) {
			if k != "amount" {
				return nil, "", c.t("Den Ort oder die Nummer dazu finde ich nicht in den Daten des Spiels. Darum ändere ich nichts. Nenn mir bitte den genauen Namen.")
			}
			continue
		}
		args[k] = n
	}
	wie := map[string]string{"what": c.t("was genau"), "sector": c.t("in welchem Sektor"), "station": c.t("an welcher Station"), "id": c.t("was oder wen du meinst")}
	var offen []string
	for _, k := range brauchtWas {
		if args[k] == nil {
			offen = append(offen, wie[k])
		}
	}
	if len(offen) > 0 {
		return nil, "", c.t("Dafür muss ich noch wissen: %s. Sag es mir bitte in einem Satz.", strings.Join(offen, ", "))
	}
	frage := map[string]any{"about": sehen}
	switch sehen {
	case "build":
		for _, k := range []string{"what", "sector", "ware", "amount"} {
			if args[k] != nil {
				frage[k] = args[k]
			}
		}
		kosten = c.ceoOptionen(ctx, tools, frage, 260)
	case "ships", "station_gear":
		frage["station"] = args["station"]
		kosten = c.ceoOptionen(ctx, tools, frage, 260)
	}
	return args, strings.TrimRight(kosten, ". "), ""
}

var reNummern = regexp.MustCompile(`\d+`)

func (c *Controller) ceoOptionen(ctx context.Context, tools []mcp.Tool, args map[string]any, n int) string {
	tool, ok := FindeTool(tools, "options")
	if !ok {
		return ""
	}
	res, err := c.host.CallTool(ctx, tool.Name, args)
	if err != nil || res == nil {
		return ""
	}
	if grund, fehler := mcpFehlerAusText(res.Text()); fehler || res.IsError {
		return KuerzeText(grund, n)
	}
	var doc map[string]any
	if json.Unmarshal([]byte(res.Text()), &doc) != nil {
		return ""
	}
	delete(doc, "ok")
	return KuerzeText(flach("", doc), n)
}

// gibCeoBefehl geht ohne Schiff ans Spiel.
func (c *Controller) gibCeoBefehl(ctx context.Context, tools []mcp.Tool, args map[string]any, was string) string {
	if grund, ok := c.schickeCeo(ctx, tools, args); !ok {
		return c.t("Das ging nicht: %s", grund)
	}
	return c.t("Ist veranlasst: %s.", bisDoppelpunkt(was))
}

func (c *Controller) schickeCeo(ctx context.Context, tools []mcp.Tool, args map[string]any) (grund string, ok bool) {
	tool, da := FindeTool(tools, "order")
	if !da {
		return c.t("Das Spiel hat das gerade abgelehnt."), false
	}
	res, err := c.host.CallTool(ctx, tool.Name, args)
	if err == nil && res != nil && !res.IsError && !istAbsage(res.Text()) {
		if _, fehler := mcpFehlerAusText(res.Text()); !fehler {
			c.protokoll("info", c.t("Befehl an die Fraktion: %s", flach("", args)))
			return "", true
		}
	}
	if res != nil {
		grund, _ = mcpFehlerAusText(res.Text())
		grund = KuerzeText(c.lesbarerGrund(strings.TrimSpace(grund)), 200)
	}
	if grund == "" {
		grund = c.t("Das Spiel hat das gerade abgelehnt.")
	}
	return grund, false
}

const ceoPflegeTakt = 10 * time.Minute

// pflegtFraktion: Beschaedigte Schiffe der Fraktion sind laut Spiel Sache des CEO.
// Grosses wie Bauten oder Krieg tut er nur, wenn der Spieler es sagt.
func (c *Controller) pflegtFraktion(ctx context.Context, tools []mcp.Tool, jetzt time.Time) string {
	if !slices.Contains(c.ceoBefehle(tools), "repair_ships") || jetzt.Sub(c.ceoGepflegt) < ceoPflegeTakt {
		return ""
	}
	n := kaputte(c.buch.fraktion)
	if n == 0 {
		return ""
	}
	c.ceoGepflegt = jetzt
	if grund, ok := c.schickeCeo(ctx, tools, map[string]any{"order": "repair_ships"}); !ok {
		c.protokoll("info", c.t("Die Schiffe der Fraktion lassen sich gerade nicht reparieren: %s", grund))
		return ""
	}
	return c.t("Ich lasse die beschädigten Schiffe der Fraktion reparieren.")
}

// kaputte sucht damaged_ships: eine Zahl oder eine Liste, egal wie tief.
func kaputte(v any) int {
	switch x := v.(type) {
	case map[string]any:
		switch d := x["damaged_ships"].(type) {
		case float64:
			return int(d)
		case []any:
			return len(d)
		case map[string]any:
			return len(d)
		}
		for _, e := range x {
			if n := kaputte(e); n > 0 {
				return n
			}
		}
	case []any:
		for _, e := range x {
			if n := kaputte(e); n > 0 {
				return n
			}
		}
	}
	return 0
}

var reFraktionsfrage = regexp.MustCompile(`(?i)fraktion|staatskasse|imperium|\breich(?:s|es)?\b|\bceo\b|faction|treasury|empire`)

// istCeoBefehl: gilt der Fraktion und darum nie einem einzelnen Schiff.
func istCeoBefehl(wort string) bool {
	return wort != "equip_station" && slices.ContainsFunc(ceoSinn, func(b struct {
		wort, de, en string
		sehen        string
		teuer        bool
	}) bool {
		return b.wort == wort
	})
}

// bisDoppelpunkt laesst die Auswahl weg, die nur das Modell braucht.
func bisDoppelpunkt(s string) string {
	s, _, _ = strings.Cut(s, ":")
	return s
}
