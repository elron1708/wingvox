package companion

import (
	"context"
	"fmt"
	"regexp"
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
