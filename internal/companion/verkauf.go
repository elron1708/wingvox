package companion

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"galaxyspar/internal/mcp"
)

var (
	reKampfbefehl   = regexp.MustCompile(`^(?:attack|protect|patrol|clear_area)`)
	reKampfwunsch   = regexp.MustCompile(`(?i)greif|angr|attack|zerstör|destroy|schie(?:ß|ss)|shoot|schütz|protect|deckung|cover|verteidig|defend|bewach|überwach|guard|patrouill|patrol|begleit|eskort|escort|säuber|räum|clear|feind|pirat|enem|hilf|help`)
	reVerkaufsfrage = regexp.MustCompile(`(?i)verkauf|loswerd|absetz|\bsell`)
)

// keinErsatz: Lehnt das Spiel zum Beispiel einen Verkauf ab, probieren kleine
// Modelle reihum andere Befehle, bis hin zum Angriff. Kaempfen duerfen die
// Schiffe dann nur, wenn der Spieler davon gesprochen hat.
func (c *Controller) keinErsatz(args map[string]any) string {
	if c.spielFehler == "" || !reKampfbefehl.MatchString(textFeld(args, "order")) || !reBefehlswort.MatchString(c.frage) || reKampfwunsch.MatchString(c.frage) {
		return ""
	}
	c.protokoll("info", c.t("Befehl aufgehalten: Davon hat der Spieler nichts gesagt."))
	return c.t("Nicht ausgeführt.") + " " + c.t("Das wollte der Spieler nicht. Sag ihm mit say kurz, woran es lag: %s", KuerzeText(c.spielFehler, 160))
}

// verkaufe berichtigt einen Verkauf anhand der Ladung und zeigt dem Modell die
// Preise, wenn es die Station vergessen hat.
func (c *Controller) verkaufe(ctx context.Context, tool mcp.Tool, args map[string]any, tools []mcp.Tool) string {
	if !strings.EqualFold(tool.Name, "order") || !strings.EqualFold(textFeld(args, "order"), "sell") {
		return ""
	}
	var schiff map[string]any
	for _, s := range c.buch.schiffe {
		if s["id"] != nil && (fmt.Sprint(s["id"]) == fmt.Sprint(args["ship"]) || args["ship"] == nil && len(c.buch.schiffe) == 1) {
			schiff = s
		}
	}
	ladung, _ := schiff["cargo"].(map[string]any)
	if len(ladung) == 0 {
		return ""
	}
	ware := strings.ToLower(textFeld(args, "ware"))
	an, hat := ladung[ware].(float64)
	if !hat {
		waren := make([]string, 0, len(ladung))
		for w := range ladung {
			waren = append(waren, w)
		}
		sort.Strings(waren)
		if len(waren) > 1 {
			return c.t("Nicht ausgeführt.") + " " + c.t("Diese Waren hat das Schiff an Bord: %s. Wähle eine davon als ware.", strings.Join(waren, ", "))
		}
		ware = waren[0]
		an, _ = ladung[ware].(float64)
	}
	args["ware"] = ware
	if menge, ok := args["amount"].(float64); an > 0 && (!ok || menge <= 0 || menge > an || !hat) {
		args["amount"] = an
	}
	if args["station"] != nil && !c.markt {
		// Kleine Modelle verwechseln, wer die Ware verkauft und wer sie ankauft.
		if kaeufer := c.kaeufer(ctx, tools, ware); len(kaeufer) > 0 && !slices.ContainsFunc(kaeufer, func(k ankauf) bool { return fmt.Sprint(k.station) == fmt.Sprint(args["station"]) }) {
			args["station"] = besterKaeufer(kaeufer, c.frage, textFeld(schiff, "sector_name")).station
		}
		return ""
	}
	if args["station"] != nil || schiff["docked_at"] != nil || c.markt {
		return ""
	}
	markt, ok := FindeTool(tools, "market")
	if !ok {
		return ""
	}
	c.markt = true
	res, err := c.host.CallTool(ctx, markt.Name, map[string]any{"ware": ware})
	if err != nil || res == nil || res.IsError || istAbsage(res.Text()) {
		return ""
	}
	return c.t("Nicht ausgeführt.") + " " + c.t("Es fehlt die Station. Wähle aus diesen Preisen die beste, die %s ankauft, und gib sell noch einmal mit station:", ware) + "\n" + SaubereToolErgebnis(kompaktesJSON(res.Text()), 900)
}

type ankauf struct {
	station any
	name    string
	preis   float64
	sektor  string
}

var (
	reKeinPlatz  = regexp.MustCompile(`(?i)m³|m3|laderaum|frachtraum|speicherplatz|stauraum|cargo|hold|space`)
	reMengenwort = regexp.MustCompile(`(?i)\b(?:hälfte|halb\w*|teil|half|part|some)\b|\b\d+ (?:stück|einheiten|units|von)\b`)
)

// kaeufer liest aus dem Markt, welche Stationen die Ware ankaufen, die beste zuerst.
func (c *Controller) kaeufer(ctx context.Context, tools []mcp.Tool, ware string) (out []ankauf) {
	markt, ok := FindeTool(tools, "market")
	if !ok {
		return nil
	}
	res, err := c.host.CallTool(ctx, markt.Name, map[string]any{"ware": ware})
	if err != nil || res == nil || res.IsError || istAbsage(res.Text()) {
		return nil
	}
	var suche func(v any, liste string)
	suche = func(v any, liste string) {
		switch x := v.(type) {
		case []any:
			for _, e := range x {
				suche(e, liste)
			}
		case map[string]any:
			station, hat := fuehrendeZahl(x["station"])
			if !hat {
				station, hat = fuehrendeZahl(x["id"])
			}
			if preis, da := x["price"].(float64); hat && da && reAnkauf.MatchString(liste) {
				out = append(out, ankauf{station, textFeld(x, "name", "station_name"), preis, textFeld(x, "sector_name")})
			}
			for _, k := range sortierteFelder(x) {
				suche(x[k], k)
			}
		}
	}
	var doc any
	if json.Unmarshal([]byte(strings.TrimSpace(res.Text())), &doc) == nil {
		suche(doc, "")
	}
	slices.SortStableFunc(out, func(a, b ankauf) int { return cmp.Compare(b.preis, a.preis) })
	return out
}

// fastGleicherPreis: Fuer so wenig mehr lohnt der Flug in einen anderen Sektor nicht.
const fastGleicherPreis = 0.95

// besterKaeufer: Nennt der Spieler eine Station, gilt sie. Sonst der hoechste Preis,
// bei fast gleichem Preis die Station im Sektor des Schiffs.
func besterKaeufer(liste []ankauf, worte, sektor string) ankauf {
	worte = strings.ToLower(worte)
	for _, k := range liste {
		if k.name != "" && strings.Contains(worte, strings.ToLower(k.name)) {
			return k
		}
	}
	for _, k := range liste {
		if sektor != "" && k.sektor == sektor && k.preis >= liste[0].preis*fastGleicherPreis {
			return k
		}
	}
	return liste[0]
}

// verkaufeLadung schickt ein Schiff mit allem, was es geladen hat (oder nur mit der
// genannten Ware), zum besten Kaeufer. Sind beide Rueckgaben leer, fehlt der Markt.
func (c *Controller) verkaufeLadung(ctx context.Context, tools []mcp.Tool, schiff map[string]any, worte string) (verkauft, grund string) {
	ladung, _ := schiff["cargo"].(map[string]any)
	if len(ladung) == 0 {
		return "", c.t("Es hat nichts geladen.")
	}
	waren := sortierteFelder(ladung)
	if w := c.genannteWare(worte); w != "" && ladung[w] != nil {
		waren = []string{w}
	}
	var teile, unterwegs []string
	for _, w := range waren {
		menge, _ := ladung[w].(float64)
		kaeufer := c.kaeufer(ctx, tools, w)
		if menge <= 0 || len(kaeufer) == 0 {
			continue
		}
		k := besterKaeufer(kaeufer, worte, textFeld(schiff, "sector_name"))
		args := map[string]any{"order": "sell", "ship": schiff["id"], "ware": w, "amount": menge, "station": k.station}
		if len(teile) > 0 {
			args["after"] = true
		}
		c.markt = true // die Station steht schon fest
		if g := c.gibSpielBefehl(ctx, tools, args); g != "" {
			if reSchonVerplant.MatchString(g) {
				unterwegs = append(unterwegs, fmt.Sprintf("%v %s", ladung[w], c.wareName(w)))
				continue
			}
			grund = g
			continue
		}
		wo := k.name
		if wo == "" {
			wo = c.t("Station %v", k.station)
		}
		teile = append(teile, c.t("verkauft %v %s an %s", ladung[w], c.wareName(w), wo))
	}
	if len(unterwegs) > 0 {
		text := c.t("ist schon zum Verkaufen unterwegs: %s", strings.Join(unterwegs, c.t(" und ")))
		if _, ziel, da := strings.Cut(textFeld(schiff, "order"), "·"); da && strings.TrimSpace(ziel) != "" {
			text += ", " + c.t("nächster Halt %s", strings.TrimSpace(ziel))
		}
		teile = append(teile, text)
	}
	return strings.Join(teile, ", "), grund
}

// preise sieht bei „Wo verkaufe ich mein Eis?“ gleich selbst im Markt nach.
// Welche Ware gemeint ist, weiss Wingvox nur aus der Ladung; bei mehr als zwei
// Waren fragt das Modell selbst.
func (c *Controller) preise(ctx context.Context, tools []mcp.Tool) string {
	if !istFrage(c.frage) || !reVerkaufsfrage.MatchString(c.frage) {
		return ""
	}
	markt, ok := FindeTool(tools, "market")
	if !ok {
		return ""
	}
	schiffe := c.ziele()
	if len(schiffe) == 0 {
		for _, s := range c.buch.schiffe {
			schiffe = append(schiffe, s)
		}
	}
	an := map[string]bool{}
	for _, s := range schiffe {
		ladung, _ := s["cargo"].(map[string]any)
		for w := range ladung {
			an[w] = true
		}
	}
	if len(an) == 0 || len(an) > 2 {
		return ""
	}
	waren := make([]string, 0, len(an))
	for w := range an {
		waren = append(waren, w)
	}
	sort.Strings(waren)
	out := ""
	for _, w := range waren {
		res, err := c.host.CallTool(ctx, markt.Name, map[string]any{"ware": w})
		if err != nil || res == nil || res.IsError || istAbsage(res.Text()) {
			continue
		}
		out += "\n" + c.t("Preise für %s:", w) + " " + SaubereToolErgebnis(kompaktesJSON(res.Text()), 600)
	}
	return out
}
