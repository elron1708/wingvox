package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"galaxyspar/internal/mcp"
)

// „Dein Helfer“ erklaert nicht nur, er leuchtet auch: Das Spiel hebt mit show die
// Seite oder den Knopf hervor, von dem er spricht. Es drueckt nichts. Ein kleines
// Modell rief das nie von selbst auf, darum fragt Wingvox nach jeder Antwort.

var reMenueseite = regexp.MustCompile(`^(\w+): "([^"]+)"`)

// menueseiten ordnet den Seiten des Spiels ihren Namen auf dem Bildschirm zu.
func (c *Controller) menueseiten(tool mcp.Tool) map[string]string {
	schema, _ := leseSchema(tool)
	var feld feldSchema
	_ = json.Unmarshal(schema.Properties["page"], &feld)
	out := map[string]string{}
	for _, s := range c.seiten {
		for _, z := range strings.Split(s.Text, "\n") {
			if m := reMenueseite.FindStringSubmatch(z); m != nil && slices.Contains(feld.Enum, any(m[1])) {
				out[m[1]] = m[2]
			}
		}
	}
	return out
}

// zeigeWeg hebt hervor, wovon die Antwort spricht. Was dort nicht vorkommt,
// leuchtet auch nicht: Ein falscher Wegweiser ist schlechter als keiner.
func (c *Controller) zeigeWeg(ctx context.Context, tools []mcp.Tool, antwort string) {
	tool, ok := FindeTool(tools, "show")
	if !ok || !c.istAssistent || antwort == "" || c.ohneAuskunft(antwort) || ctx.Err() != nil {
		return
	}
	if reZeigOrt.MatchString(c.frage) {
		if p := stationIm(c.plaetze(ctx, tools, func(p []platz) bool { return stationIm(p, antwort) != nil }), antwort); p != nil && p.id != nil {
			// course zeigt den Weg im Flug, ohne ihm die Karte vor die Nase zu setzen.
			c.leuchte(ctx, tool, map[string]any{"station": p.id, "course": true, "note": p.name})
			return
		}
	}
	seiten := c.menueseiten(tool)
	offen, knoepfe := c.offeneSeite(ctx, tools)
	liste, worte := "", []string{"keine"}
	for _, k := range sortierteKennungen(seiten) {
		if nenntWort(antwort, seiten[k]) {
			worte = append(worte, k)
			liste += "- " + k + ": " + seiten[k] + "\n"
		}
	}
	knoepfe = slices.DeleteFunc(knoepfe, func(k string) bool { return !nenntWort(antwort, k) })
	if len(worte) == 1 && len(knoepfe) == 0 {
		return
	}
	form, _ := json.Marshal(map[string]any{"type": "object", "required": []string{"seite", "knopf"}, "properties": map[string]any{
		"seite": map[string]any{"type": "string", "enum": worte}, "knopf": map[string]any{"type": "string", "enum": append([]string{""}, knoepfe...)}}})
	system := c.t("Du hast dem Spieler gerade etwas erklärt und zeigst ihm jetzt die Stelle auf seinem Bildschirm. seite: die Menüseite, die er dafür als Erstes öffnen muss, oder keine. knopf: der Knopf, den er auf der offenen Seite anklicken soll, sonst leer.")
	frage := c.t("Frage: %s", KuerzeText(c.frage, 300)) + "\n" + c.t("Deine Antwort: %s", KuerzeText(antwort, 500)) + "\n" + c.t("Menüseiten:") + "\n" + liste
	if seiten[offen] != "" {
		frage += c.t("Offen ist gerade: %s", seiten[offen])
	}
	var wahl struct{ Seite, Knopf string }
	if json.Unmarshal([]byte(c.kurzeAnfrage(ctx, "zeigen", system, frage, form, 60)), &wahl) != nil {
		return
	}
	switch {
	case slices.Contains(knoepfe, wahl.Knopf) && offen != "":
		c.leuchte(ctx, tool, map[string]any{"page": offen, "text": wahl.Knopf, "note": c.t("Hier klicken")})
	case seiten[wahl.Seite] != "" && wahl.Seite != offen && slices.Contains(worte, wahl.Seite):
		c.leuchte(ctx, tool, map[string]any{"page": wahl.Seite, "note": c.t("Hier entlang: %s", seiten[wahl.Seite])})
	}
}

func (c *Controller) leuchte(ctx context.Context, tool mcp.Tool, args map[string]any) {
	schema, _ := leseSchema(tool)
	for k := range args {
		if _, da := schema.Properties[k]; !da {
			delete(args, k)
		}
	}
	res, err := c.host.CallTool(ctx, tool.Name, args)
	if err != nil || res == nil || res.IsError || istAbsage(res.Text()) {
		c.protokoll("info", c.t("Zeigen ging gerade nicht: %s", flach("", args)))
		return
	}
	c.protokoll("info", c.t("Auf dem Bildschirm gezeigt: %s", flach("", args)))
}

// offeneSeite sagt, welche Seite offen ist und was dort anklickbar ist.
func (c *Controller) offeneSeite(ctx context.Context, tools []mcp.Tool) (string, []string) {
	tool, ok := FindeTool(tools, "look")
	if !ok || !c.cfg.BildschirmAnsehen {
		return "", nil
	}
	res, err := c.host.CallTool(ctx, tool.Name, map[string]any{})
	if err != nil || res == nil || res.IsError {
		return "", nil
	}
	var doc struct {
		Page    string   `json:"page"`
		Buttons []string `json:"buttons"`
	}
	if json.Unmarshal([]byte(res.Text()), &doc) != nil || doc.Page == "" {
		return "", nil
	}
	var knoepfe []string
	for _, b := range doc.Buttons {
		b, _, _ = strings.Cut(b, " (grey")
		if b = strings.TrimSpace(b); len([]rune(b)) > 2 && len(knoepfe) < 40 && !slices.Contains(knoepfe, b) {
			knoepfe = append(knoepfe, b)
		}
	}
	return doc.Page, knoepfe
}

var reZeigOrt = regexp.MustCompile(`(?i)\b(?:wo|wohin|where|nächste\w*|nearest|zeig\w*|show)\b`)

func nenntWort(text, wort string) bool {
	re, err := regexp.Compile(fmt.Sprintf(`(?i)(?:^|[^\p{L}])%s(?:$|[^\p{L}])`, regexp.QuoteMeta(wort)))
	return err == nil && re.MatchString(text)
}
