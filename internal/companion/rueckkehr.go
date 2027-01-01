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

// rueckkehr: Schiffe, die Wingvox selbst zu Hilfe geschickt oder abgezogen hat,
// machen danach weiter wie vorher. Die Idee stammt aus Squadron, siehe
// THIRD-PARTY-NOTICES.md.
type rueckkehr struct {
	vorher      string    // Befehl laut Spiel, bevor Wingvox eingriff
	danach      string    // Befehl laut Spiel, seit Wingvox eingriff
	abzug       bool      // schwer beschaedigt abgezogen
	gepflegt    bool      // Reparatur schon versucht
	fruehestens time.Time // vorher sind die Feinde vermutlich noch dort
}

const (
	ruheNachTreffer  = 10 * time.Second
	rueckkehrTakt    = 10 * time.Second
	feindNahKm       = 10.0
	huelleEinsatzbar = 80.0
)

var (
	reBefehlskopf = regexp.MustCompile(`^[^:·(\d]*`)
	reOhneBefehl  = regexp.MustCompile(`(?i)^(?:keine befehle|no orders)?$`)
	reFolgtText   = regexp.MustCompile(`(?i)folg|follow`)
	reSchutzText  = regexp.MustCompile(`(?i)schütz|schutz|protect|deckung|geleit`)
	reStreife     = regexp.MustCompile(`(?i)patrouill|patrol`)
	reStellung    = regexp.MustCompile(`(?i)position halten|hold`)
)

func befehlskopf(text string) string {
	return strings.TrimSpace(reBefehlskopf.FindString(text))
}

// merkeRueckkehr haelt fest, was das Schiff tat, bevor Wingvox es umschickt.
func (c *Controller) merkeRueckkehr(schiff map[string]any, vorher string, abzug bool) {
	if c.rueckkehrer == nil {
		c.rueckkehrer = map[string]*rueckkehr{}
	}
	id := nummer(schiff["id"])
	if r := c.rueckkehrer[id]; r != nil {
		// Erst zu Hilfe geschickt, dann selbst getroffen: Es gilt die alte Arbeit.
		r.abzug, r.danach = r.abzug || abzug, ""
		return
	}
	if !abzug && reSchutzText.MatchString(vorher) {
		return // es beschuetzt ihn schon
	}
	if !abzug && reOhneBefehl.MatchString(strings.TrimSpace(vorher)) && !c.fliegtAuftrag(id) {
		return // es hatte nichts zu tun und bleibt beim Spieler
	}
	c.rueckkehrer[id] = &rueckkehr{vorher: vorher, abzug: abzug}
}

func (c *Controller) fliegtAuftrag(schiff string) bool {
	for _, f := range c.fluege {
		if f.schiff == schiff {
			return true
		}
	}
	return false
}

// schickeZurueck laesst die Schiffe weitermachen, sobald Ruhe ist.
func (c *Controller) schickeZurueck(ctx context.Context, tools []mcp.Tool, jetzt time.Time) {
	if len(c.rueckkehrer) == 0 || c.aktuelleAnfrageChat {
		return // spricht der Spieler gerade, gilt sein neues Wort
	}
	for id, r := range c.rueckkehrer {
		s := c.gefuehrtesSchiff(id)
		if s == nil {
			delete(c.rueckkehrer, id) // verloren oder zurueckgenommen
			continue
		}
		kopf := befehlskopf(textFeld(s, "order"))
		switch {
		case r.abzug:
			if arbeitAus(kopf) != "" || reFolgtText.MatchString(kopf) || reSchutzText.MatchString(kopf) {
				if r.danach != "" {
					delete(c.rueckkehrer, id) // der Spieler hat es im Spiel schon wieder losgeschickt
				}
			} else if kopf != befehlskopf(r.vorher) {
				r.danach = kopf
			}
		case r.danach == "":
			if kopf != befehlskopf(r.vorher) {
				r.danach = kopf
			}
		case kopf != r.danach:
			delete(c.rueckkehrer, id) // der Spieler hat ihm im Spiel etwas anderes befohlen
		}
	}
	if len(c.rueckkehrer) == 0 || jetzt.Sub(c.kampf.zuletzt) < ruheNachTreffer || jetzt.Sub(c.rueckBlick) < rueckkehrTakt {
		return
	}
	c.rueckBlick = jetzt
	if !c.ruheBeimSpieler(ctx, tools) {
		return
	}
	var weiter []string
	for _, id := range sortierteKennungen(c.rueckkehrer) {
		r, s := c.rueckkehrer[id], c.gefuehrtesSchiff(id)
		if s == nil || ctx.Err() != nil || jetzt.Before(r.fruehestens) {
			continue
		}
		if huelle, ok := s["hull"].(float64); r.abzug && ok && huelle < huelleEinsatzbar {
			if s["docked_at"] != nil && !r.gepflegt {
				r.gepflegt = true
				if grund := c.eigenerBefehl(ctx, tools, map[string]any{"order": "repair", "ship": s["id"]}); grund != "" && !c.nurAufAnfrage {
					c.sprich(ctx, tools, c.t("%v wartet an der Station, Hülle bei %v Prozent. Die Reparatur geht gerade nicht: %s", s["name"], huelle, grund))
				}
			}
			continue // erst wieder heil
		}
		delete(c.rueckkehrer, id)
		if c.fliegtAuftrag(id) {
			for _, f := range c.fluege {
				if f.schiff == id {
					f.grob = "" // fliegeAuftraege schickt es gleich wieder los
				}
			}
			c.flugBlick = time.Time{}
			weiter = append(weiter, fmt.Sprint(s["name"]))
			continue
		}
		args := c.alteArbeit(s, r.vorher)
		grund := c.eigenerBefehl(ctx, tools, args)
		if grund != "" && args["order"] != "continue" {
			grund = c.eigenerBefehl(ctx, tools, map[string]any{"order": "continue", "ship": s["id"]})
		}
		if grund != "" {
			c.protokoll("info", c.t("%v macht nach dem Kampf nicht von selbst weiter: %s", s["name"], grund))
			continue
		}
		weiter = append(weiter, fmt.Sprint(s["name"]))
	}
	if len(weiter) > 0 && !c.nurAufAnfrage {
		c.sprich(ctx, tools, c.t("Wieder ruhig. Weiter wie vorher: %s.", strings.Join(weiter, ", ")))
	}
}

// alteArbeit macht aus dem Befehlstext des Spiels wieder einen Befehl.
func (c *Controller) alteArbeit(s map[string]any, vorher string) map[string]any {
	args := map[string]any{"ship": s["id"], "order": "continue"}
	spieler := c.buch.spieler["id"]
	switch a := arbeitAus(vorher); {
	case a != "":
		args["order"] = a
	case reHandelsfahrt.MatchString(vorher):
		args["order"] = c.buch.gewohnteArbeit(s)
	case reSchutzText.MatchString(vorher) && spieler != nil:
		args["order"], args["target"] = "protect", spieler
	case (reFolgtText.MatchString(vorher) || reImKampf.MatchString(vorher) || reOhneBefehl.MatchString(strings.TrimSpace(vorher))) && spieler != nil:
		args["order"], args["target"] = "follow", spieler // der alte Feind ist weg
	case reStreife.MatchString(vorher):
		args["order"] = "patrol"
	case reStellung.MatchString(vorher):
		args["order"] = "hold"
	}
	return args
}

// ruheBeimSpieler sieht im Spiel nach, ob noch ein Feind in seiner Naehe ist.
func (c *Controller) ruheBeimSpieler(ctx context.Context, tools []mcp.Tool) bool {
	tool, ok := FindeTool(tools, "state")
	if !ok {
		return false
	}
	res, err := c.host.CallTool(ctx, tool.Name, map[string]any{})
	if err != nil || res == nil || res.IsError {
		return false
	}
	var doc any
	if json.Unmarshal([]byte(strings.TrimSpace(res.Text())), &doc) != nil {
		return false
	}
	c.buch.lerne(res.Text())
	if d, ok := doc.(map[string]any); ok {
		if innen, ok := d["state"].(map[string]any); ok {
			doc = innen
		}
	}
	lage, ok := doc.(map[string]any)
	if !ok || lage["ok"] == false {
		return false
	}
	spieler, _ := lage["player_ship"].(map[string]any)
	ich, hier := ortVon(spieler)
	nah := false
	var suche func(v, sektor any)
	suche = func(v, sektor any) {
		switch x := v.(type) {
		case []any:
			for _, e := range x {
				suche(e, sektor)
			}
		case map[string]any:
			if s, ok := x["sector"].(map[string]any); ok {
				sektor = s["id"]
			} else if x["sector"] != nil {
				sektor = x["sector"]
			}
			if strings.EqualFold(textFeld(x, "stance"), "hostile") && x["id"] != nil && (x["hull"] != nil || x["class"] != nil || x["distance"] != nil) {
				if km, ok := x["distance"].(float64); ok {
					nah = nah || km <= feindNahKm
				} else if dort, ok := ortVon(x); ok && hier && nummer(sektor) == nummer(spieler["sector"]) {
					nah = nah || entfernung(ich, dort) <= feindNahKm
				}
			}
			for _, e := range x {
				suche(e, sektor)
			}
		}
	}
	suche(lage, nil)
	return !nah
}
