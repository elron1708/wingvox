package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"galaxyspar/internal/mcp"
)

// In Dans Runde vom 1.1. meldete sich dieselbe Flugleitung nacheinander aus drei
// Sektoren, zuletzt mit einer Begruessung in einem, in dem der Spieler gar nicht
// war. Leute einer Station gehoeren dorthin, wo ihre Station steht.

var (
	reAmtsperson  = regexp.MustCompile(`^st(\d+)_\w+$`)
	reHierSpricht = regexp.MustCompile(`(?i)\b(?:hier(?: ist| spricht)?|this is|willkommen (?:zurück )?(?:in|im|an|bei)|welcome (?:back )?to)\s+([^.!?]{3,70})`)
)

// merkeHier haelt fest, in welchem Sektor der Spieler ist und mit wem er spricht.
func (b *missionsbuch) merkeHier(doc map[string]any) {
	if m, _ := doc["moment"].(map[string]any); m != nil {
		if n, ok := zahl(m["sector"]); ok && m["sector"] != nil {
			b.hier = &n
		}
		b.dock = 0
		if m := regexp.MustCompile(`^(\d+)\b`).FindStringSubmatch(textFeld(m, "docked_at")); m != nil { // „203 Lundre Werft“
			b.dock, _ = zahl(m[1])
		}
	}
	b.antwortet = ""
	for _, el := range alsListe(doc["events"]) {
		ev, _ := el.(map[string]any)
		if textFeld(ev, "event") == "answered" {
			b.antwortet = textFeld(ev, "person")
		}
	}
}

// merkeAmt lernt, in welchem Sektor eine Station steht.
func (b *missionsbuch) merkeAmt(station, sektor any) {
	n, ok := zahl(station)
	s, da := zahl(sektor)
	if !ok || !da || n <= 0 {
		return
	}
	if b.aemter == nil {
		b.aemter = map[float64]float64{}
	}
	b.aemter[n] = s
}

// ortskraft ist jemand, der dort arbeitet, wo der Spieler gerade ist.
func (b *missionsbuch) ortskraft() string {
	if b.dock > 0 {
		return fmt.Sprintf("st%d_dock", int(b.dock))
	}
	beste := 0.0
	for station, sektor := range b.aemter {
		if b.hier != nil && sektor == *b.hier && (beste == 0 || station < beste) {
			beste = station
		}
	}
	if beste > 0 {
		return fmt.Sprintf("st%d_control", int(beste))
	}
	return ""
}

// amtssitz nennt den Sektor einer Station und fragt das Spiel, wenn er unbekannt ist.
func (c *Controller) amtssitz(ctx context.Context, tools []mcp.Tool, station float64) (float64, bool) {
	b := &c.erz.missionen
	if s, ok := b.aemter[station]; ok {
		return s, s >= 0
	}
	if see, da := FindeTool(tools, "see"); da {
		if res, err := c.host.CallTool(ctx, see.Name, map[string]any{"what": "station", "id": fmt.Sprint(station)}); err == nil && res != nil && !res.IsError {
			var doc map[string]any
			if json.Unmarshal([]byte(strings.TrimSpace(res.Text())), &doc) == nil {
				b.lerneOrte(doc, "")
			}
		}
	}
	if s, ok := b.aemter[station]; ok {
		return s, true
	}
	b.merkeAmt(station, float64(-1)) // unbekannt, nicht noch einmal fragen
	return 0, false
}

// falscherOrt sagt dem Modell, wenn sich jemand fuer einen Ort ausgibt, an dem er
// nicht ist. Mitten im Gespraech bleibt die Figur dran, sonst schwiege sie ploetzlich.
func (c *Controller) falscherOrt(ctx context.Context, tools []mcp.Tool, a map[string]any) string {
	b, wer, text := &c.erz.missionen, textFeld(a, "person"), textFeld(a, "text")
	m := reAmtsperson.FindStringSubmatch(wer)
	if m == nil || wer == b.antwortet {
		return ""
	}
	station, _ := zahl(m[1])
	daheim, ok := c.amtssitz(ctx, tools, station)
	if !ok {
		return ""
	}
	for _, h := range reHierSpricht.FindAllStringSubmatch(text, 3) {
		o := b.ortImText(h[1])
		if o == nil {
			continue
		}
		sektor, istSektor := zahl(o["sector"])
		if n, da := zahl(o["station"]); da && o["station"] != nil {
			if n == station {
				return ""
			}
			sektor, istSektor = b.aemter[n]
		}
		if !istSektor || sektor == daheim || sektor < 0 {
			continue
		}
		hinweis := c.t("%s gehört zu Station %d im Sektor %d und kann nicht für einen anderen Ort sprechen.", wer, int(station), int(daheim))
		if b.hier != nil {
			hinweis += " " + c.t("Der Spieler ist im Sektor %d. Nimm jemanden von dort, see mit what: sector und id: %d nennt die Leute.", int(*b.hier), int(*b.hier))
		}
		return hinweis
	}
	return ""
}
