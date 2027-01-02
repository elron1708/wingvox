package companion

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"

	"galaxyspar/internal/provider"
)

// freiesEreignis laesst aus einer Meldung fuer die freie KI auf dem PC nur weg, was
// zweimal darin steht oder was sie im Verlauf schon gelesen hat. Ein Viertel jeder
// Meldung war doppelt; je eher der Verlauf voll ist, desto oefter liest sie ihn neu.
// Listen bleiben Listen, Tabellen liest ein kleines Modell schlechter.
func (c *Controller) freiesEreignis(raw string, history []provider.Message) string {
	raw = strings.TrimSpace(raw)
	var doc map[string]any
	if json.Unmarshal([]byte(raw), &doc) != nil || doc == nil {
		return raw
	}
	delete(doc, "ok")
	if log, da := doc["log"].([]any); da && len(log) == 0 {
		delete(doc, "log")
	}
	// Derselbe Satz haengt an fast jeder Meldung. Faellt die Stelle aus dem Verlauf,
	// bringt ihn die naechste Meldung wieder.
	if danach := textFeld(doc, "then"); danach != "" && steht(history, kurzJSON(danach)) {
		delete(doc, "then")
	}
	gefuehrt := map[string]map[string]any{}
	for _, s := range alsListe(doc["led_ships"]) {
		if m, ok := s.(map[string]any); ok && kennungVon(m) != "" {
			gefuehrt[kennungVon(m)] = m
		}
	}
	schiff, _ := doc["player_ship"].(map[string]any)
	for _, e := range alsListe(doc["events"]) {
		ev, ok := e.(map[string]any)
		if !ok {
			continue
		}
		c.nurNeueLogzeilen(ev)
		if eigene, da := ev["your_ships"].([]any); da && len(gefuehrt) > 0 {
			var rest []any
			for _, s := range eigene {
				m, ok := s.(map[string]any)
				if ok {
					if m = nurAnderes(m, gefuehrt[kennungVon(m)]); m == nil {
						continue
					}
					s = m
				}
				rest = append(rest, s)
			}
			if ev["your_ships"] = rest; len(rest) == 0 {
				delete(ev, "your_ships")
			}
		}
		if p, da := ev["player"].(map[string]any); da && schiff != nil && p["ship"] != nil && p["ship"] == schiff["id"] {
			for k, v := range schiff {
				if k != "id" && p[k] != nil && (istOrt(k) || reflect.DeepEqual(p[k], v)) {
					delete(schiff, k)
				}
			}
		}
	}
	return kurzJSON(doc)
}

// kuerzeInRuhe kuerzt den Verlauf, solange niemand wartet, und laesst die KI den Rest
// gleich lesen. Sonst traf der Schnitt irgendwann einen Funkspruch, und der Spieler
// wartete 10 Sekunden laenger. Spricht er dazwischen, bricht das Lesen ab.
func (c *Controller) kuerzeInRuhe(ctx context.Context, history []provider.Message) []provider.Message {
	if !c.cfg.LokalFrei || !c.ungekuerzt() || IstStorytellerName(c.cfg.BegleiterName) {
		return history
	}
	grenze, n := c.gedaechtnis(), len(history)
	if history = c.mitFrueherem(history, kuerzeAb(history, grenze*3/4, grenze/2)); len(history) == n {
		return history
	}
	c.wolkeLog = nil
	c.notiere("verlauf", map[string]any{"was": "in Ruhe gekürzt", "vorher": n, "nachher": len(history)})
	if v, ok := c.model.(interface {
		Vorwaermen(context.Context, provider.Request) error
	}); ok {
		liest, genug := c.bisZumFunkspruch(ctx)
		_ = v.Vorwaermen(liest, c.freierAnfang(history))
		genug()
	}
	return history
}

// freierAnfang ist Wort fuer Wort der Anfang der naechsten echten Anfrage.
func (c *Controller) freierAnfang(history []provider.Message) provider.Request {
	return provider.Request{System: c.freieAnweisung(false) + c.spielBriefing(), Tools: c.volleTools, Temperature: provider.StandardTemperatur,
		Messages: ohneAlteGedanken(append(slices.Clone(history), provider.Message{Role: "user", Content: "."}))}
}

func istOrt(k string) bool { return k == "x" || k == "y" || k == "z" }

func kennungVon(m map[string]any) string {
	for _, k := range []string{"id", "ship"} {
		if v := m[k]; v != nil {
			return kurzJSON(v)
		}
	}
	return ""
}

// nurAnderes behaelt von einem Schiff, was led_ships nicht sagt, samt Kennung und Name.
// nil heisst: nichts. your_ships entstand in der Mitte 8 Sekunden frueher, bei
// verschiedenen Werten gilt also led_ships.
func nurAnderes(m, bekannt map[string]any) map[string]any {
	if bekannt == nil {
		return m
	}
	rest := map[string]any{}
	for k, v := range m {
		if _, da := bekannt[k]; da || k == "id" || k == "ship" {
			continue
		}
		rest[k] = v
	}
	if len(rest) == 0 {
		return nil
	}
	for _, k := range []string{"id", "ship", "name"} {
		if v, da := m[k]; da {
			rest[k] = v
		}
	}
	return rest
}

func steht(history []provider.Message, satz string) bool {
	for _, m := range history {
		if m.Role == "user" && strings.Contains(m.Content, satz) {
			return true
		}
	}
	return false
}
