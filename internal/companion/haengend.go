package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"galaxyspar/internal/mcp"
)

// Ein Auftrag der Geschichte kann an einem Schritt haengen, der nur aus Text
// besteht: kein Ort, keine Autoroute, und er endet erst, wenn der Storyteller ihn
// abschliesst. Vergisst er das, macht es Wingvox. Die Begleiter sehen die Liste der
// Auftraege, nur der Storyteller darf sie aendern, darum geht das ueber die Crew.

const haengtNach = 4 * time.Minute

type haenger struct {
	titel, schritt string
	seit           time.Time
}

var reZaehler = regexp.MustCompile(`\d+\s*/\s*\d+`)

func (c *Controller) merkeHaengende(raw string, jetzt time.Time) {
	if c.crew == nil || IstStorytellerName(c.cfg.BegleiterName) {
		return
	}
	var doc struct {
		Events []map[string]any `json:"events"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return
	}
	for _, ev := range doc.Events {
		if _, da := ev["missions"]; !da && textFeld(ev, "event") != "situation" {
			continue
		}
		offen := map[string]haenger{}
		for _, el := range alsListe(ev["missions"]) {
			m, _ := el.(map[string]any)
			schritt := textFeld(m, "objective")
			worum := schritt
			if _, rest, da := strings.Cut(schritt, ":"); da { // „Schritt 2/2: Bericht erstatten“
				worum = rest
			}
			if m["id"] == nil || m["where"] != nil || !strings.EqualFold(textFeld(m, "kind"), "story") || worum == "" ||
				reKampfwort.MatchString(worum) || reZaehler.MatchString(worum) {
				continue
			}
			offen[nummer(m["id"])] = haenger{textFeld(m, "title"), schritt, jetzt}
		}
		c.crew.setzeHaengende(offen)
	}
}

func (crew *Crew) setzeHaengende(offen map[string]haenger) {
	crew.mu.Lock()
	defer crew.mu.Unlock()
	for id, h := range offen {
		if alt, da := crew.haengt[id]; da && alt.schritt == h.schritt {
			offen[id] = alt
		}
	}
	crew.haengt = offen
}

func (crew *Crew) nimmHaengende(jetzt time.Time) map[string]haenger {
	crew.mu.Lock()
	defer crew.mu.Unlock()
	reif := map[string]haenger{}
	for id, h := range crew.haengt {
		if jetzt.Sub(h.seit) >= haengtNach {
			reif[id] = h
			delete(crew.haengt, id)
		}
	}
	return reif
}

func (c *Controller) schliesseHaengende(ctx context.Context, tools []mcp.Tool, jetzt time.Time) {
	act, ok := FindeTool(tools, "act")
	if c.crew == nil || !ok {
		return
	}
	for id, h := range c.crew.nimmHaengende(jetzt) {
		n, ok := zahl(id)
		if !ok || ctx.Err() != nil {
			continue
		}
		res, err := c.host.CallTool(ctx, act.Name, map[string]any{"actions": []any{map[string]any{"do": "mission_step", "mission": n}}})
		if err != nil || res == nil || res.IsError || istAbsage(res.Text()) {
			c.protokoll("info", c.t("Der Auftrag „%s“ hängt, und das Spiel lässt ihn nicht abschließen.", h.titel))
			continue
		}
		c.protokoll("info", c.t("Der Auftrag „%s“ hing an einem Schritt ohne Ziel. Wingvox hat den Schritt abgeschlossen: %s", h.titel, fmt.Sprint(h.schritt)))
	}
}

// alsPlatz macht aus dem Ziel von goto oder dock einen Ort fuer den naechsten Schritt.
func alsPlatz(art string, v any) any {
	if m, ok := v.(map[string]any); ok {
		if len(m) == 0 {
			return nil
		}
		return m
	}
	if n, ok := zahl(v); ok && art == "dock" {
		return map[string]any{"station": n}
	}
	return nil
}
