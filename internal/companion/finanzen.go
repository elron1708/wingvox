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
)

// Gewinn und Schiffsbau: Seit Spiel 1.1 nennt options beides. In Dans Runde vom
// 1.1. behauptete die Crew noch, das Spiel zeige es ihr nicht.

var (
	reGewinnfrage = regexp.MustCompile(`(?i)\b(?:dein|eure?|euer|ihr)\w{0,2} (?:\w+ )?(?:ertrag|ertr[aä]ge|gewinne?|profite?|umsatz|ums[aä]tze|einnahmen|verdienst|einkommen)\b|` +
		`\bwie ?viel\w*\b.*\b(?:gemacht|verdien\w*|gebracht|reingebracht|reingeholt|eingebracht|erwirtschaftet|eingenommen|abgeworfen)\b|` +
		`\bwas\b.*\b(?:verdient|eingebracht|reingeholt|eingenommen|abgeworfen|erwirtschaftet)\b|` +
		`\b(?:your|the) (?:\w+ )?(?:profits?|earnings|income|revenue)\b|\bhow much\b.*\b(?:earn\w*|made|make|making|profit)\b|` +
		`^\W*(?:profit|gewinn|ertrag|umsatz|einnahmen|earnings|income)\W*$`)
	reSteigern    = regexp.MustCompile(`(?i)maxim|optimier|optimi[sz]e|steiger|erhöh|verbesser|increase|improve|boost|am meisten|so viel wie möglich|as much as possible`)
	reGewinnwort  = regexp.MustCompile(`(?i)ertrag|erträge|gewinn|profit|umsatz|einnahmen|verdienst|\bgeld\b|credits|money|income|revenue|earnings`)
	reNichtGewinn = regexp.MustCompile(`(?i)mission|auftr[aä]g|\bjobs?\b|\bmein\w* (?:konto|geld|gewinn)|\bhabe? ich\b|\bi (?:earn|ma[dk]e|have)`)
	reSchiffsbau  = regexp.MustCompile(`(?i)\bbauen (?:lass|lie)|\blass\w* .*bauen|\b(?:im|in) (?:bau|arbeit)\b|schiffsbau|neubau|baufortschritt|\bbestellte?n? schiffe?|\bgebaut\b|being built|under construction|ships? (?:i )?(?:ordered|on order)|ship orders?|build progress`)
	reBaufrage    = regexp.MustCompile(`(?i)\bwie weit\b|\bwie lange\b|\bwann\b|\bfertig\b|\bstand\b|\bwas\b.*\bfehlt\b|\bwie (?:steht|läuft|geht)\b|\bhow (?:far|long)\b|\bwhen\b|\bready\b|\bstatus\b|\bprogress\b|\bdone\b|\bmissing\b`)
	reStationsbau = regexp.MustCompile(`(?i)fabrik|station|außenposten|factory|outpost`)
	reWoRaketen   = regexp.MustCompile(`(?i)(?:\bwo(?:hin)?\b|\bwelche\w*\b|\bstation\w*|\bin der nähe\b|\bwhere\b|\bwhich\b|\bnear\w*\b).*(?:raket|torped|munition|täuschkörper|missile|torpedo|\bammo|flares)|(?:raket|torped|munition|täuschkörper|missile|torpedo|\bammo|flares).*(?:\bwo\b|\bwelche\b|\bstation|\bin der nähe\b|\bnear\w*\b|\bwhere\b)`)
	reKaufen      = regexp.MustCompile(`(?i)kauf|krieg|bekomm|\bhol|\bgibt\b|\bhat\b|\bhaben\b|nachlad|auffüll|aufmunition|find|\b(?:buy|get|sell|have|has|rearm|reload)`)
	reWelcheGenau = regexp.MustCompile(`(?i)^\W*(?:(?:ja|und|ok|okay|sag|nein|na|also|yes|and|no)\W+){0,2}(?:(?:an |bei |in |zu |at |to )?(?:welche[rnms]?|which)(?: (?:station|denn|genau|one|ist das|werft|dock))*|wo(?: denn| genau| ist die| ist das)?|wie hei(?:ß|ss)t (?:die|sie)(?: station)?|where(?: exactly)?)\W*$`)
)

func (c *Controller) fragtNachGewinn() bool {
	return reGewinnfrage.MatchString(c.frage) && !reSteigern.MatchString(c.frage) && !reNichtGewinn.MatchString(c.frage) && !reWoKlicken.MatchString(c.frage) && !reKannMan.MatchString(c.frage)
}

func (c *Controller) fragtNachSchiffsbau() bool {
	return reSchiffsbau.MatchString(c.frage) && (istFrage(c.frage) || reBaufrage.MatchString(c.frage)) && !reStationsbau.MatchString(c.frage) && !reKannMan.MatchString(c.frage)
}

func (c *Controller) fragtNachRaketen() bool {
	return reWoRaketen.MatchString(c.frage) && reKaufen.MatchString(c.frage) && !reDeineSchiffe.MatchString(c.frage)
}

// ---------- Was options antwortet ----------

// frageOptions liefert nil, wenn das Spiel die Frage nicht kennt.
func (c *Controller) frageOptions(ctx context.Context, tools []mcp.Tool, was string) any {
	tool, ok := FindeTool(tools, "options")
	if !ok || !strings.Contains(string(tool.InputSchema)+tool.Description, was) {
		return nil
	}
	res, err := c.host.CallTool(ctx, tool.Name, map[string]any{"about": was})
	if err != nil || res == nil || res.IsError || istAbsage(res.Text()) {
		return nil
	}
	var doc any
	if json.Unmarshal([]byte(strings.TrimSpace(res.Text())), &doc) != nil {
		return nil
	}
	return doc
}

type optionszeile struct {
	name   string
	felder map[string]any
}

// zeilen sucht alle Eintraege mit einem Namen. Wie das Spiel die Liste nennt und
// verschachtelt, steht in keiner Beschreibung.
func zeilen(v any) (out []optionszeile) {
	switch x := v.(type) {
	case []any:
		for _, el := range x {
			out = append(out, zeilen(el)...)
		}
	case map[string]any:
		name := textFeld(x, "name", "ship_name", "class", "ship_class", "hull")
		if s, ok := x["ship"].(string); name == "" && ok {
			name = s
		}
		if s, ok := x["ship"].(map[string]any); name == "" && ok {
			name = textFeld(s, "name", "class")
		}
		if name != "" {
			return []optionszeile{{name, x}}
		}
		namen := make([]string, 0, len(x))
		for k := range x {
			namen = append(namen, k)
		}
		slices.Sort(namen)
		for _, k := range namen {
			out = append(out, zeilen(x[k])...)
		}
	}
	return out
}

// wert sucht ein Zahlenfeld, dessen Name eines der Worte enthaelt.
func (z optionszeile) wert(worte *regexp.Regexp, ohne *regexp.Regexp) (float64, bool) {
	namen := make([]string, 0, len(z.felder))
	for k := range z.felder {
		namen = append(namen, k)
	}
	slices.Sort(namen)
	for _, k := range namen {
		n, ok := z.felder[k].(float64)
		if ok && worte.MatchString(k) && (ohne == nil || !ohne.MatchString(k)) {
			return n, true
		}
	}
	return 0, false
}

var (
	reFeldStunde  = regexp.MustCompile(`(?i)hour`)
	reFeldEin     = regexp.MustCompile(`(?i)earn|income|revenue|sold|sales|took_in`)
	reFeldAus     = regexp.MustCompile(`(?i)spent|cost|expens|paid`)
	reFeldNetto   = regexp.MustCompile(`(?i)profit|^net|balance|brought|total`)
	reFeldProzent = regexp.MustCompile(`(?i)percent|progress|done`)
	reFeldZeit    = regexp.MustCompile(`(?i)second|time_left|eta|minute`)
	reFeldMinute  = regexp.MustCompile(`(?i)minute`)
	reFeldFehlt   = regexp.MustCompile(`(?i)missing|lack|needs`)
)

func (c *Controller) gewinnAuskunft(ctx context.Context, tools []mcp.Tool) string {
	doc := c.frageOptions(ctx, tools, "finance")
	if doc == nil {
		return ""
	}
	alle := zeilen(doc)
	if genannt := c.buch.beimNamen(c.frage); len(genannt) > 0 {
		alle = slices.DeleteFunc(alle, func(z optionszeile) bool {
			return !slices.ContainsFunc(genannt, func(s map[string]any) bool { return strings.EqualFold(textFeld(s, "name"), z.name) })
		})
	}
	var saetze []string
	for _, z := range alle {
		var teile []string
		ein, hatEin := z.wert(reFeldEin, reFeldStunde)
		aus, hatAus := z.wert(reFeldAus, reFeldStunde)
		netto, hatNetto := z.wert(reFeldNetto, reFeldStunde)
		if !hatNetto && hatEin && hatAus {
			netto, hatNetto = ein-max(aus, -aus), true
		}
		if hatEin {
			teile = append(teile, c.t("eingenommen %s", c.tausender(ein)))
		}
		if hatAus {
			teile = append(teile, c.t("ausgegeben %s", c.tausender(max(aus, -aus))))
		}
		if hatNetto {
			teile = append(teile, c.t("Gewinn %s", c.tausender(netto)))
		}
		if n, ok := z.wert(reFeldStunde, nil); ok {
			teile = append(teile, c.t("je Stunde %s", c.tausender(n)))
		}
		if len(teile) > 0 {
			saetze = append(saetze, z.name+": "+strings.Join(teile, ", "))
		}
		if len(saetze) == 5 {
			break
		}
	}
	if len(saetze) == 0 {
		return ""
	}
	return c.t("In den letzten Stunden, in Credits: %s.", strings.Join(saetze, ". "))
}

func (c *Controller) bauAuskunft(ctx context.Context, tools []mcp.Tool) string {
	doc := c.frageOptions(ctx, tools, "ship_orders")
	if doc == nil {
		return ""
	}
	alle := zeilen(doc)
	if len(alle) == 0 {
		if m, ok := doc.(map[string]any); ok {
			for _, v := range m {
				if l, ok := v.([]any); ok && len(l) == 0 {
					return c.t("Gerade ist kein Schiff für dich im Bau.")
				}
			}
		}
		return ""
	}
	var saetze []string
	for _, z := range alle[:min(5, len(alle))] {
		teil := ""
		if n, ok := z.wert(reFeldProzent, nil); ok {
			teil = c.t("%d Prozent fertig", int(n+0.5))
		}
		if n, ok := z.wert(reFeldMinute, nil); ok && n > 0 {
			teil = strings.TrimPrefix(teil+", "+c.t("noch etwa %d Minuten", int(n+0.5)), ", ")
		} else if n, ok := z.wert(reFeldZeit, nil); ok && n > 0 {
			teil = strings.TrimPrefix(teil+", "+c.t("noch etwa %d Minuten", int(n/60)+1), ", ")
		}
		for k, v := range z.felder {
			if reFeldFehlt.MatchString(k) {
				if was := c.fehlendes(v); was != "" {
					teil = strings.TrimPrefix(teil+", "+c.t("es fehlt: %s", was), ", ")
				}
			}
		}
		if teil != "" {
			saetze = append(saetze, z.name+": "+teil)
		}
	}
	if len(saetze) == 0 {
		return ""
	}
	return strings.Join(saetze, ". ") + "."
}

func (c *Controller) fehlendes(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case map[string]any:
		return c.ladungsText(x)
	case []any:
		var teile []string
		for _, el := range x {
			switch m := el.(type) {
			case string:
				teile = append(teile, m)
			case map[string]any:
				if n := textFeld(m, "name", "ware"); n != "" {
					n = c.wareName(n)
					zahl := m["amount"]
					if zahl == nil {
						zahl = m["lacks"]
					}
					if zahl != nil {
						n = fmt.Sprint(zahl) + " " + n
					}
					teile = append(teile, n)
				}
			}
		}
		return strings.Join(teile, ", ")
	}
	return ""
}

// ---------- Welche Station? ----------

// ortsfrage merkt sich, wofuer der Spieler zuletzt eine Station suchte. „Ja,
// welche Station?“ bezieht sich darauf und nicht auf den Bildschirm.
type ortsfrage struct {
	was  string
	wann time.Time
}

const ortsfrageGilt = 2 * time.Minute

// stationsAuskunft ist leer, wenn nach keiner Station gefragt ist.
func (c *Controller) stationsAuskunft(ctx context.Context, tools []mcp.Tool, jetzt time.Time) string {
	was := ""
	switch {
	case c.fragtNachReparatur():
		was = "reparatur"
	case c.fragtNachRaketen():
		was = "raketen"
	case reWelcheGenau.MatchString(c.frage) && jetzt.Sub(c.ortsfrage.wann) < ortsfrageGilt:
		was = c.ortsfrage.was
	}
	if was == "" {
		return ""
	}
	c.ortsfrage = ortsfrage{was, jetzt}
	if was == "reparatur" {
		return c.reparaturAuskunft(ctx, tools)
	}
	return c.raketenAuskunft(ctx, tools)
}

var reMunition = regexp.MustCompile(`(?i)raket|torped|munition|missile|\bammo`)

func (c *Controller) raketenAuskunft(ctx context.Context, tools []mcp.Tool) string {
	// Wer schon an einer Station steht und fragt, hat dort keine bekommen. Ein Werk
	// oder Außenposten fuehrt nicht immer welche (Dans Runde vom 2.1.2027), und das
	// Spiel verraet nicht, wer welche hat. Darum zuerst, wo Schiffe ausgeruestet werden.
	dock := nummer(c.buch.spieler["docked_at"])
	if dock != "" && !slices.Contains(c.ohneRaketen, dock) {
		c.ohneRaketen = append(c.ohneRaketen, dock)
	}
	alle := slices.DeleteFunc(c.stationen(ctx, tools), func(h halt) bool { return slices.Contains(c.ohneRaketen, h.id) })
	var h halt
	ok := false
	for _, art := range []*regexp.Regexp{reWerftname, reHandelsort, nil} {
		if h, ok = naechsterHalt(alle, art); ok {
			break
		}
	}
	if ok {
		text := c.t("Versuch es hier: %s.", c.haltText(h)) + " " + c.t("Dock dort an und klicke auf der Seite Schiff auf Aufmunitionieren.")
		if dock != "" {
			text += " " + c.t("Ob es dort Raketen gibt, zeigt mir das Spiel nicht.")
		}
		return text
	}
	return c.t("Dock an einer Station an und klicke auf der Seite Schiff auf Aufmunitionieren.") + " " + c.t("Welche gerade am nächsten ist, zeigt mir das Spiel nicht.")
}
