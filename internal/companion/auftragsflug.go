package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"galaxyspar/internal/mcp"
)

// Mit take_mission gehoert ein Auftrag dem Schiff, geflogen wird er damit noch
// nicht: Jeden Abschnitt schickt erst fly_mission los. Grosse Modelle denken daran,
// ein lokales nicht. Der Ablauf stammt aus Squadron, siehe THIRD-PARTY-NOTICES.md.

type auftragsflug struct {
	schiff  string
	grob    string // Abschnitt, fuer den der letzte Befehl galt
	fein    string // dazu Zaehler und Koordinaten, die sich laufend aendern koennen
	seit    time.Time
	gesehen bool // stand schon in der Liste des Spiels
	wartet  bool // das Ziel laesst sich gerade nicht angreifen
	gesagt  bool // der Spieler kennt den Grund, warum es nicht weitergeht
}

const (
	flugTakt      = 10 * time.Second // Abstand zwischen zwei Blicken in die Auftragsliste
	flugNochmal   = time.Minute
	flugErscheint = 2 * time.Minute // so lange darf ein neuer Auftrag in der Liste fehlen
)

var reZahlen = regexp.MustCompile(`\d+`)

func sortierteKennungen[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// nummer schreibt Kennungen gleich, ob sie als Zahl oder als Text kamen.
func nummer(v any) string {
	if f, ok := v.(float64); ok {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

// merkeEigenenWeg haelt nach jedem angenommenen Befehl fest, was fuer das Schiff
// gilt. Ein neues Wort des Spielers beendet Auftragsflug und Rueckkehr.
func (c *Controller) merkeEigenenWeg(args map[string]any, jetzt time.Time) {
	schiff, wort := nummer(args["ship"]), strings.ToLower(textFeld(args, "order"))
	if c.eigenerZug || !c.istLokal() {
		return
	}
	delete(c.rueckkehrer, schiff)
	switch wort {
	case "take_mission", "do_mission":
		if schiff == "" || args["id"] == nil || schiff == nummer(c.buch.spieler["id"]) {
			return
		}
		if c.fluege == nil {
			c.fluege = map[string]*auftragsflug{}
		}
		c.fluege[nummer(args["id"])] = &auftragsflug{schiff: schiff, seit: jetzt}
	case "fly_mission":
	case "leave_mission", "abort_mission":
		delete(c.fluege, nummer(args["id"]))
	default:
		maps.DeleteFunc(c.fluege, func(_ string, f *auftragsflug) bool { return f.schiff == schiff })
	}
}

// eigenerBefehl gibt einen Befehl, der zum laufenden Auftrag oder zur Rueckkehr
// gehoert und beides darum nicht beendet.
func (c *Controller) eigenerBefehl(ctx context.Context, tools []mcp.Tool, args map[string]any) string {
	c.eigenerZug = true
	defer func() { c.eigenerZug = false }()
	delete(c.laufend, fmt.Sprint(args["ship"]))
	return c.gibSpielBefehl(ctx, tools, args)
}

func (c *Controller) gefuehrtesSchiff(id string) map[string]any {
	for _, s := range c.buch.mitKennung() {
		if nummer(s["id"]) == id {
			return s
		}
	}
	return nil
}

// fliegeAuftraege schickt Schiffe zum naechsten Abschnitt ihres Auftrags.
func (c *Controller) fliegeAuftraege(ctx context.Context, tools []mcp.Tool, jetzt time.Time) {
	if len(c.fluege) == 0 || c.aktuelleAnfrageChat || jetzt.Sub(c.flugBlick) < flugTakt {
		return
	}
	for _, id := range sortierteKennungen(c.fluege) {
		c.flugBlick = jetzt
		f := c.fluege[id]
		titel, grund := c.fliegeWeiter(ctx, tools, id, jetzt)
		if grund != "" && !f.gesagt && !c.nurAufAnfrage {
			c.sprich(ctx, tools, c.t("Beim Auftrag „%s“ geht es gerade nicht weiter: %s", titel, grund))
			f.gesagt = c.sprueche > 0
		}
	}
}

// fliegeWeiter gibt den Befehl fuer den aktuellen Abschnitt, wenn er noch fehlt.
// grund nennt, warum das Spiel ihn ablehnt.
func (c *Controller) fliegeWeiter(ctx context.Context, tools []mcp.Tool, id string, jetzt time.Time) (titel, grund string) {
	f := c.fluege[id]
	if f == nil || ctx.Err() != nil {
		return "", ""
	}
	tool, da := FindeTool(tools, "missions")
	if !da {
		return "", ""
	}
	res, err := c.host.CallTool(ctx, tool.Name, map[string]any{})
	if err != nil || res == nil || res.IsError {
		return "", ""
	}
	var doc struct {
		Missions *struct {
			Active []map[string]any `json:"active"`
		} `json:"missions"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(res.Text())), &doc) != nil || doc.Missions == nil {
		return "", ""
	}
	i := slices.IndexFunc(doc.Missions.Active, func(m map[string]any) bool { return nummer(m["id"]) == id })
	if i < 0 {
		if f.gesehen || jetzt.Sub(f.seit) > flugErscheint {
			delete(c.fluege, id) // erledigt, abgebrochen oder abgelaufen
		}
		return "", ""
	}
	m := doc.Missions.Active[i]
	titel = KuerzeText(textFeld(m, "title"), titelLang)
	schiff := c.gefuehrtesSchiff(f.schiff)
	if m["ship"] != nil && nummer(m["ship"]) != f.schiff || schiff == nil {
		delete(c.fluege, id) // ein anderes Schiff oder ein anderer Begleiter hat ihn
		return titel, ""
	}
	f.gesehen = true
	if _, weg := c.rueckkehrer[f.schiff]; weg {
		return titel, "" // erst der Kampf oder die Reparatur
	}
	wo, _ := m["where"].(map[string]any)
	var ziel any
	for _, t := range alsListe(m["targets_left"]) {
		if t, _ := t.(map[string]any); t["ship"] != nil && t["sector"] != nil && nummer(t["sector"]) == nummer(schiff["sector"]) {
			ziel = t["ship"]
			break
		}
	}
	einweisung := m["waits_for_its_briefing_at"]
	schritt := textFeld(m, "objective")
	grob := strings.Join([]string{reZahlen.ReplaceAllString(schritt, ""), nummer(wo["station"]), nummer(wo["target"]), nummer(wo["sector"]), nummer(ziel), nummer(einweisung)}, "|")
	fein := ""
	if wo["station"] == nil {
		fein = strings.Join([]string{schritt, nummer(wo["x"]), nummer(wo["y"]), nummer(wo["z"])}, "|")
	}
	neu := grob != f.grob
	if !neu && (jetzt.Sub(f.seit) < flugNochmal || fein == f.fein && !f.wartet) {
		return titel, ""
	}
	f.grob, f.fein, f.seit = grob, fein, jetzt
	if neu {
		f.wartet, f.gesagt = false, false
	}
	befehl := func(wort, feld string, wert any) string {
		return c.eigenerBefehl(ctx, tools, map[string]any{"order": wort, "ship": schiff["id"], feld: wert})
	}
	if einweisung != nil {
		return titel, befehl("dock", "station", einweisung)
	}
	if ziel != nil {
		grund = befehl("attack", "target", ziel)
		if f.wartet = grund != ""; !f.wartet {
			return titel, ""
		}
		if !neu {
			return titel, grund // es ist laengst am Ort und versucht es spaeter wieder
		}
	}
	if absage := befehl("fly_mission", "id", m["id"]); absage != "" {
		return titel, absage
	}
	return titel, grund
}
