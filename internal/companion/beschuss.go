package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// Wird der Spieler beschossen, zaehlt jede Sekunde. Ein lokales Modell braucht
// dafuer zu lange und verstrickt sich; deshalb warnt Wingvox selbst.

const kampfPause = time.Minute // so lange ohne Treffer, dann beginnt ein neuer Kampf

type beschuss struct {
	stufe   int
	zuletzt time.Time
}

// warner: Fliegen mehrere Begleiter mit, warnt in einem Kampf nur einer.
var warner struct {
	sync.Mutex
	wer *Controller
	bis time.Time
}

func (c *Controller) binWarner(jetzt time.Time) bool {
	warner.Lock()
	defer warner.Unlock()
	if warner.wer != c && jetzt.Before(warner.bis) {
		return false
	}
	warner.wer, warner.bis = c, jetzt.Add(kampfPause)
	return true
}

// warneBeiBeschuss meldet Treffer am Schiff des Spielers und schickt beim ersten
// Treffer die eigenen Schiffe im selben Sektor zu Hilfe. true heisst: erledigt.
func (c *Controller) warneBeiBeschuss(ctx context.Context, tools []mcp.Tool, raw string, jetzt time.Time) bool {
	var doc struct {
		Events []map[string]any `json:"events"`
	}
	if c.aktuelleAnfrageChat || c.nurAufAnfrage || json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return false
	}
	if _, da := FindeTool(tools, "say"); !da {
		return false
	}
	var treffer map[string]any
	verloren := false
	for _, ev := range doc.Events {
		switch typ := textFeld(ev, "event"); {
		case typ == "player_under_fire":
			treffer = ev
		case typ == "ship_lost" && treffer == nil && c.kampf.stufe > 0 && ev["ship"] != nil && fmt.Sprint(ev["ship"]) == c.beschossen:
			verloren = true
		}
	}
	if treffer == nil && !verloren {
		return false
	}
	if !c.binWarner(jetzt) {
		return true
	}
	if verloren {
		c.kampf = beschuss{}
		c.melde(ctx, tools, c.t("Dein Schiff ist zerstört! Drück Umschalt und A, dann bist du an Bord deines nächsten Schiffs."))
		return true
	}
	if jetzt.Sub(c.kampf.zuletzt) > kampfPause {
		c.kampf = beschuss{}
	}
	c.kampf.zuletzt = jetzt
	c.beschossen = fmt.Sprint(treffer["ship"])
	stufe, text := beschussStufe(treffer)
	if stufe <= c.kampf.stufe {
		return true
	}
	neu := c.kampf.stufe == 0
	c.kampf.stufe = stufe
	spruch := c.t(text, treffer["hull"])
	if neu {
		if helfer := c.schickeHilfe(ctx, tools, treffer["ship"]); helfer != "" {
			spruch += " " + c.t("%s kommt dir zu Hilfe.", helfer)
		}
	}
	c.melde(ctx, tools, spruch)
	if c.sprueche == 0 {
		c.kampf.stufe = stufe - 1 // ein anderes Gespraech lief gerade, beim naechsten Treffer noch einmal
	}
	return true
}

func beschussStufe(ev map[string]any) (int, string) {
	huelle, hatHuelle := ev["hull"].(float64)
	schild, hatSchild := ev["shield"].(float64)
	switch {
	case hatHuelle && huelle < 35:
		return 4, "Hülle nur noch %v Prozent! Sofort weg da!"
	case hatHuelle && huelle < 70:
		return 3, "Hülle bei %v Prozent! Zieh dich zurück!"
	case hatSchild && schild <= 0:
		return 2, "Dein Schild ist weg! Hülle bei %v Prozent."
	}
	return 1, "Du wirst beschossen! Hülle bei %v Prozent."
}

// schickeHilfe: Unbewaffnete Schiffe lehnt das Spiel selbst ab, sie arbeiten weiter.
func (c *Controller) schickeHilfe(ctx context.Context, tools []mcp.Tool, spieler any) string {
	if _, da := FindeTool(tools, "order"); !da || spieler == nil || c.buch.spieler == nil || c.buch.spieler["sector"] == nil {
		return ""
	}
	for _, s := range nachKennung(c.buch.mitKennung()) {
		if s["sector"] != c.buch.spieler["sector"] || s["docked_at"] != nil || fmt.Sprint(s["id"]) == fmt.Sprint(spieler) || ctx.Err() != nil {
			continue
		}
		args, _ := json.Marshal(map[string]any{"order": "protect", "ship": s["id"], "target": spieler})
		if !c.befehlGescheitert(c.fuehreToolAus(ctx, provider.ToolCall{ID: "auto-order", Name: "order", Arguments: string(args)}, tools, nil)) {
			return fmt.Sprint(s["name"])
		}
	}
	return ""
}

// melde funkt sofort, ohne Ruecksicht auf die Sprechpause.
func (c *Controller) melde(ctx context.Context, tools []mcp.Tool, text string) {
	c.dringend = true
	c.sprich(ctx, tools, text)
	c.dringend = false
}
