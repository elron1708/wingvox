package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"galaxyspar/internal/mcp"
)

// „Wo kann ich mein Schiff reparieren lassen?“ fragte Dan am 30.12. viermal, und
// die KI fand nur die Seite im Handbuch. Welche Station das kann, steht in den
// Spieltexten, wo sie liegt, in state und map.

var (
	reWoReparieren = regexp.MustCompile(`(?i)(?:\bwo(?:hin)?\b|\bwelche\w*\b|\bstation\w*|\bin der nähe\b|\bwhere\b|\bwhich\b|\bnearby\b).*(?:reparier|reparatur|\brepair)|(?:reparier|reparatur|\brepair).*(?:\bwo\b|\bstation|\bin der nähe\b|\bnearby\b|\bnearest\b)`)
	reFragtOrt     = regexp.MustCompile(`(?i)\bwo(?:hin)?\b|\bwelche\w*\b|\bnenn\w*\b|\bsag\w*\b|\bzeig\w*\b|\bkenn\w*\b|\bgibt es\b|\bkann ich\b|\bwhere\b|\bwhich\b|\bname\b|\btell\b|\bshow\b|\bcan i\b|\bis there\b`)
	reAussenposten = regexp.MustCompile(`(?i)außenposten|outpost`)
	reWerftname    = regexp.MustCompile(`(?i)werft|ausrüstungsdock|shipyard|\byard\b|outfitting`)
	reHandelsort   = regexp.MustCompile(`(?i)handelsstation|trad(?:e|ing) station`)
	reDeineSchiffe = regexp.MustCompile(`(?i)\bdeine?[rnms]?\b|\beure?[rnms]?\b|\byour\b`)
)

func (c *Controller) fragtNachReparatur() bool {
	return reWoReparieren.MatchString(c.frage) && reFragtOrt.MatchString(c.frage) && !reDeineSchiffe.MatchString(c.frage)
}

// reStationGesucht: „Wo ist die nächste Werft?“ nennt nur die Art der Station. Fuer „Werft“
// fand das Modell sonst die Handbuchseite, wie man dort ein Schiff verkauft.
var reStationGesucht = regexp.MustCompile(`(?i)^(?:\S+ ){0,2}(?:wo|where)(?: (?:ist|liegt|finde ich|gibt es|gibt'?s|is|can i find))? (?:hier |denn |denn hier )?(?:die|der|das|den|eine?n?|ne|the|a)? ?(?:nächste\w*|nächstgelegene\w*|nearest|closest|next)? ?(werft|shipyard|yard|ausrüstungsdock|outfitting dock|außenposten|outpost|handelsstation|trading station|station)\b(?: (?:hier|denn|in der nähe|nearby|here))*\W*$`)

// stationsort nennt die naechste Station der gefragten Art.
func (c *Controller) stationsort(ctx context.Context, tools []mcp.Tool) string {
	m := reStationGesucht.FindStringSubmatch(strings.TrimSpace(c.frage))
	if m == nil {
		return ""
	}
	var art *regexp.Regexp
	for _, re := range []*regexp.Regexp{reWerftname, reAussenposten, reHandelsort} {
		if re.MatchString(m[1]) {
			art = re
			break
		}
	}
	if h, ok := naechsterHalt(c.stationen(ctx, tools), art); ok {
		return c.t("Am nächsten ist %s.", c.haltText(h))
	}
	return ""
}

type halt struct {
	name, sektor string
	km           float64
	spruenge     float64
	hier         bool
	id           string
}

func (h halt) naeher(a halt) bool {
	if h.hier != a.hier {
		return h.hier
	}
	if h.hier {
		return h.km < a.km
	}
	return h.spruenge < a.spruenge
}

func (c *Controller) reparaturAuskunft(ctx context.Context, tools []mcp.Tool) string {
	alle := c.stationen(ctx, tools)
	naechste := func(re *regexp.Regexp) string {
		if h, ok := naechsterHalt(alle, re); ok {
			return c.haltText(h)
		}
		return ""
	}
	var text string
	if posten := naechste(reAussenposten); posten != "" {
		text = c.t("Rumpf und Panzerung reparierst du zum Beispiel hier: %s.", posten)
	} else {
		text = c.t("Rumpf und Panzerung reparierst du an einem Außenposten.")
	}
	text += " " + c.t("Dock dort an und klicke auf der Seite Schiff auf Reparieren.")
	if werft := naechste(reWerftname); werft != "" {
		text += " " + c.t("Beschädigte Module repariert eine Werft oder ein Ausrüstungsdock: %s.", werft)
	} else {
		text += " " + c.t("Beschädigte Module repariert eine Werft oder ein Ausrüstungsdock.")
	}
	return text
}

// naechsterHalt sucht die naechste Station, deren Name passt. nil nimmt jede.
func naechsterHalt(alle []halt, re *regexp.Regexp) (bester halt, ok bool) {
	for _, h := range alle {
		if (re == nil || re.MatchString(h.name)) && (!ok || h.naeher(bester)) {
			bester, ok = h, true
		}
	}
	return bester, ok
}

func (c *Controller) haltText(h halt) string {
	name, _, _ := strings.Cut(h.name, "|")
	switch {
	case h.hier && h.km > 0:
		return c.t("%s, hier im Sektor, %d km entfernt", name, int(h.km+0.5))
	case h.hier:
		return c.t("%s, hier im Sektor", name)
	case h.spruenge > 0 && h.sektor != "":
		return c.t("%s im Sektor %s, Sprünge: %d", name, h.sektor, int(h.spruenge))
	case h.sektor != "":
		return c.t("%s im Sektor %s", name, h.sektor)
	}
	return name
}

// stationen sammelt, was state beim Spieler und map in den Nachbarsektoren zeigt.
func (c *Controller) stationen(ctx context.Context, tools []mcp.Tool) (out []halt) {
	lies := func(werkzeug string, args map[string]any) map[string]any {
		tool, ok := FindeTool(tools, werkzeug)
		if !ok {
			return nil
		}
		res, err := c.host.CallTool(ctx, tool.Name, args)
		if err != nil || res == nil || res.IsError {
			return nil
		}
		var doc map[string]any
		_ = json.Unmarshal([]byte(strings.TrimSpace(res.Text())), &doc)
		return doc
	}
	gehabt := map[string]bool{}
	dazu := func(liste any, vorlage halt) {
		for _, el := range alsListe(liste) {
			s, _ := el.(map[string]any)
			name := textFeld(s, "name")
			if name == "" || gehabt[fmt.Sprint(s["id"])+name] || strings.EqualFold(textFeld(s, "stance"), "hostile") {
				continue
			}
			gehabt[fmt.Sprint(s["id"])+name] = true
			h := vorlage
			h.name = name + "|" + textFeld(s, "kind", "type")
			h.id = nummer(s["id"])
			h.km, _ = s["distance"].(float64)
			out = append(out, h)
		}
	}
	if doc := lies("state", map[string]any{}); doc != nil {
		if innen, ok := doc["state"].(map[string]any); ok {
			doc = innen
		}
		for i, o := range alsListe(doc["places"]) {
			if ort, ok := o.(map[string]any); ok && i == 0 { // der erste Ort ist der des Spielers
				dazu(ort["stations"], halt{hier: true})
			}
		}
	}
	if doc := lies("map", map[string]any{"jumps": 5}); doc != nil {
		if innen, ok := doc["map"].(map[string]any); ok {
			doc = innen
		}
		for _, o := range alsListe(doc["sectors"]) {
			ort, _ := o.(map[string]any)
			sprung, hat := ort["jumps"].(float64)
			if !hat {
				sprung = 0
			}
			dazu(ort["stations"], halt{sektor: textFeld(ort, "name"), spruenge: sprung, hier: hat && sprung == 0})
		}
	}
	return out
}
