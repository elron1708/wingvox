package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"galaxyspar/internal/mcp"
)

// rueckruf: In Dans Runde vom 29.12. nahm das Spiel „follow“ mitten im Angriff an,
// die Schiffe flogen aber noch 37 km weiter zum Feind und blieben dort.
type rueckruf struct {
	ort     [3]float64 // wo der Spieler beim Rueckruf war
	abstand float64    // wie weit das Schiff davon weg war
	seit    time.Time
}

const (
	rueckrufPruefung = 8 * time.Second
	rueckrufGilt     = 90 * time.Second
	rueckrufNah      = 5.0 // km, so nah gilt es als zurueck
)

func ortVon(s map[string]any) (ort [3]float64, ok bool) {
	for i, k := range []string{"x", "y", "z"} {
		v, da := s[k].(float64)
		if !da && k != "z" {
			return ort, false
		}
		ort[i] = v
	}
	return ort, true
}

func entfernung(a, b [3]float64) float64 {
	return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
}

// merkeRueckruf haelt fest, wo Schiff und Spieler beim Rueckruf waren. nochmal ist
// wahr, wenn der Spieler dasselbe Schiff gerade erst gerufen hat.
func (c *Controller) merkeRueckruf(schiff map[string]any, ereignis string, jetzt time.Time) (nochmal bool) {
	id := fmt.Sprint(schiff["id"])
	alt, da := c.rueckrufe[id]
	if da && jetzt.Sub(alt.seit) < rueckrufGilt {
		delete(c.rueckrufe, id)
		return true
	}
	schiffe, spieler := orteAus(ereignis)
	ich, da1 := ortVon(spieler)
	for _, s := range schiffe {
		dort, da2 := ortVon(s)
		if fmt.Sprint(s["id"]) != id || !da1 || !da2 || fmt.Sprint(s["sector"]) != fmt.Sprint(spieler["sector"]) {
			continue
		}
		if c.rueckrufe == nil {
			c.rueckrufe = map[string]rueckruf{}
		}
		c.rueckrufe[id] = rueckruf{ich, entfernung(ich, dort), jetzt}
	}
	return false
}

func orteAus(raw string) (schiffe []map[string]any, spieler map[string]any) {
	var doc struct {
		Schiffe []map[string]any `json:"led_ships"`
		Spieler map[string]any   `json:"player_ship"`
	}
	_ = json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc)
	return doc.Schiffe, doc.Spieler
}

// pruefeRueckrufe holt Schiffe noch einmal zurueck, die sich trotz Rueckruf weiter
// entfernt haben: erst an den Ort des Spielers, dann wieder folgen.
func (c *Controller) pruefeRueckrufe(ctx context.Context, tools []mcp.Tool, raw string, jetzt time.Time) {
	if len(c.rueckrufe) == 0 || c.aktuelleAnfrageChat {
		return // spricht der Spieler gerade, gilt sein neues Wort
	}
	schiffe, spieler := orteAus(raw)
	ich, da := ortVon(spieler)
	if !da {
		return
	}
	var geholt []string
	for _, s := range schiffe {
		id := fmt.Sprint(s["id"])
		r, offen := c.rueckrufe[id]
		dort, ok := ortVon(s)
		if !offen || !ok || jetzt.Sub(r.seit) < rueckrufPruefung {
			continue
		}
		delete(c.rueckrufe, id)
		if jetzt.Sub(r.seit) > rueckrufGilt || fmt.Sprint(s["sector"]) != fmt.Sprint(spieler["sector"]) ||
			entfernung(ich, dort) < rueckrufNah || entfernung(r.ort, dort) <= r.abstand+1 {
			continue
		}
		if c.holeZurueck(ctx, tools, s, spieler) {
			geholt = append(geholt, fmt.Sprint(s["name"]))
		}
	}
	if len(geholt) > 0 {
		c.protokoll("info", c.t("Trotz Rückruf weitergeflogen, Wingvox ruft noch einmal: %s", strings.Join(geholt, ", ")))
	}
}

// holeZurueck schickt das Schiff mit fly_to zum Spieler und laesst es danach folgen.
func (c *Controller) holeZurueck(ctx context.Context, tools []mcp.Tool, schiff, spieler map[string]any) bool {
	ich, da := ortVon(spieler)
	tool, hat := FindeTool(tools, "order")
	if !da || !hat || spieler["id"] == nil || spieler["sector"] == nil {
		return false
	}
	schema, _ := leseSchema(tool)
	var feld feldSchema
	_ = json.Unmarshal(schema.Properties["order"], &feld)
	if _, kann := schema.Properties["after"]; !kann || len(feld.Enum) > 0 && !slices.Contains(feld.Enum, any("fly_to")) {
		return false
	}
	if c.gibSpielBefehl(ctx, tools, map[string]any{"order": "fly_to", "ship": schiff["id"], "sector": spieler["sector"], "x": ich[0], "y": ich[1], "z": ich[2]}) != "" {
		return false
	}
	folgen := map[string]any{"order": "follow", "ship": schiff["id"], "target": spieler["id"]}
	folgen["after"] = true
	if c.gibSpielBefehl(ctx, tools, folgen) != "" {
		delete(folgen, "after")
		return c.gibSpielBefehl(ctx, tools, folgen) == ""
	}
	return true
}
