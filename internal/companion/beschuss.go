package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"galaxyspar/internal/mcp"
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
	c.meldeVerlust(ctx, tools, jetzt)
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
		text := c.t("Dein Schiff ist zerstört! Drück Umschalt und A, dann bist du an Bord deines nächsten Schiffs.")
		c.spielFehler = ""
		c.melde(ctx, tools, text)
		if c.sprueche == 0 && !c.holeNach(ctx, tools, text) && c.spielFehler != "" {
			c.verlust = schiffsverlust{text, c.beschossen, jetzt}
		}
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
	wert := treffer["hull"]
	if stufe <= 2 && treffer["shield"] != nil {
		wert = treffer["shield"]
	}
	spruch := c.t(text, wert)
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

// Unter dieser Huelle geht ein gefuehrtes Schiff bei weiteren Treffern verloren,
// bevor ein lokales Modell geantwortet hat.
const (
	huelleRueckzug   = 35
	huelleUebermacht = 60              // bei Uebermacht frueher
	rueckzugPause    = 5 * time.Minute // schickt der Spieler es gleich wieder los, gilt sein Wort
)

var (
	reSchonWeg = regexp.MustCompile(`(?i)rückzug|zieht sich zurück|flieht|repar|retreat|flee|position halten|hold position`)
	reImKampf  = regexp.MustCompile(`(?i)angr|greift|kampf|kämpf|attack|fight`)
)

// rettetSchiffe zieht ein gefuehrtes Schiff ab, das schwer getroffen ist und
// weiter Huelle verliert. Nur mit BRAIN: Erst damit erlaubt der Spieler dem
// Begleiter, von allein zu handeln. Wer die Stellung halten soll, bleibt.
func (c *Controller) rettetSchiffe(ctx context.Context, tools []mcp.Tool, raw string, jetzt time.Time) {
	var doc struct {
		Schiffe []map[string]any `json:"led_ships"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return
	}
	if c.huellen == nil {
		c.huellen, c.rueckzug = map[string]float64{}, map[string]time.Time{}
	}
	for _, s := range doc.Schiffe {
		id := fmt.Sprint(s["id"])
		huelle, ok := s["hull"].(float64)
		if !ok || s["id"] == nil {
			continue
		}
		vorher, bekannt := c.huellen[id]
		c.huellen[id] = huelle
		if !bekannt || huelle >= vorher || huelle >= huelleUebermacht || huelle >= huelleRueckzug && !c.uebermacht(s, jetzt) || huelle <= 0 || s["docked_at"] != nil || c.istEigenes(s) {
			continue
		}
		if !c.hatBrain || c.nurAufAnfrage || c.aktuelleAnfrageChat || jetzt.Sub(c.rueckzug[id]) < rueckzugPause || ctx.Err() != nil {
			continue
		}
		if stand := textFeld(s, "order") + " " + textFeld(s, "doing"); reSchonWeg.MatchString(stand) && !reImKampf.MatchString(stand) {
			continue
		}
		if c.eigenerBefehl(ctx, tools, map[string]any{"order": "retreat", "ship": s["id"]}) == "" {
			c.merkeRueckkehr(s, textFeld(s, "order"), true)
			c.rueckzug[id] = jetzt
			if huelle >= huelleRueckzug {
				c.melde(ctx, tools, c.t("Das sind zu viele. %v zieht sich zurück, Hülle bei %v Prozent.", s["name"], huelle))
				continue
			}
			c.melde(ctx, tools, c.t("%v ist schwer getroffen, Hülle bei %v Prozent, und zieht sich zurück.", s["name"], huelle))
		}
	}
}

// schiffsverlust: Laeuft gerade ein Funkgespraech, laesst das Spiel die Meldung
// nicht zu. Sie kommt beim naechsten Ereignis, solange sie noch stimmt.
type schiffsverlust struct {
	text, schiff string
	seit         time.Time
}

func (c *Controller) meldeVerlust(ctx context.Context, tools []mcp.Tool, jetzt time.Time) {
	v := c.verlust
	if v.text == "" {
		return
	}
	if jetzt.Sub(v.seit) > kampfPause || c.buch.spieler != nil && fmt.Sprint(c.buch.spieler["id"]) != v.schiff {
		c.verlust = schiffsverlust{} // er sitzt laengst im naechsten Schiff
		return
	}
	c.melde(ctx, tools, v.text)
	if c.sprueche > 0 {
		c.verlust = schiffsverlust{}
	}
}

func beschussStufe(ev map[string]any) (int, string) {
	huelle, hatHuelle := ev["hull"].(float64)
	schild, hatSchild := ev["shield"].(float64)
	switch {
	case hatHuelle && huelle < 35:
		return 5, "Hülle nur noch %v Prozent! Sofort weg da!"
	case hatHuelle && huelle < 70:
		return 4, "Hülle bei %v Prozent! Zieh dich zurück!"
	case hatSchild && schild <= 0:
		return 3, "Dein Schild ist weg! Hülle bei %v Prozent."
	case hatSchild && schild < 35:
		return 2, "Dein Schild ist fast weg, nur noch %v Prozent!"
	}
	if hatSchild {
		return 1, "Du wirst beschossen! Dein Schild steht noch bei %v Prozent."
	}
	return 1, "Du wirst beschossen! Hülle bei %v Prozent."
}

// schickeHilfe: Unbewaffnete Schiffe lehnt das Spiel selbst ab, sie arbeiten weiter.
func (c *Controller) schickeHilfe(ctx context.Context, tools []mcp.Tool, spieler any) string {
	if _, da := FindeTool(tools, "order"); !da || spieler == nil || c.buch.spieler == nil || c.buch.spieler["sector"] == nil {
		return ""
	}
	for _, s := range nachKennung(c.buch.mitKennung()) {
		if s["sector"] != c.buch.spieler["sector"] || s["docked_at"] != nil || fmt.Sprint(s["id"]) == fmt.Sprint(spieler) || c.unbewaffnet[fmt.Sprint(s["id"])] || ctx.Err() != nil {
			continue
		}
		c.eigenerZug = true
		absage := c.gibSpielBefehl(ctx, tools, map[string]any{"order": "protect", "ship": s["id"], "target": spieler})
		c.eigenerZug = false
		if absage == "" {
			c.merkeRueckkehr(s, textFeld(s, "order"), false)
			return fmt.Sprint(s["name"])
		}
		if reUnbewaffnet.MatchString(c.spielFehler) {
			if c.unbewaffnet == nil {
				c.unbewaffnet = map[string]bool{}
			}
			c.unbewaffnet[fmt.Sprint(s["id"])] = true
		}
	}
	return ""
}

var (
	reUnbewaffnet = regexp.MustCompile(`(?i)unbewaffnet|unarmed|no weapons`)
	reVorSekunden = regexp.MustCompile(`(?i)on your own (\d+) seconds? ago`)
	// Zwei Begleiter duerfen nicht gleichzeitig sprechen: erst sein Satz, dann die Wartezeit.
	reAndererSprach = regexp.MustCompile(`(?is) spoke \d+ seconds? ago: "(.*)"\. One of you at a time`)
	reSprichIn      = regexp.MustCompile(`(?i)say it in (\d+) seconds?`)
)

// funkAbstand gilt, falls das Spiel seinen Abstand nicht dazusagt.
const funkAbstand = 20

var reAbstand = regexp.MustCompile(`(?i)in (\d+) seconds`)

// holeNach wiederholt eine wichtige Meldung, sobald das Spiel sie zulaesst.
// Das Spiel antwortet waehrenddessen weiter, deshalb laeuft es nebenher.
// false heisst: Das Spiel nennt keine Wartezeit, es kommt nichts nach.
func (c *Controller) holeNach(ctx context.Context, tools []mcp.Tool, text string) bool {
	say, ok := FindeTool(tools, "say")
	if !ok {
		return false
	}
	pause := 0
	if m := reSprichIn.FindStringSubmatch(c.spielFehler); m != nil {
		pause, _ = strconv.Atoi(m[1])
	} else if m := reVorSekunden.FindStringSubmatch(c.spielFehler); m != nil {
		her, _ := strconv.Atoi(m[1])
		abstand := funkAbstand
		if a := reAbstand.FindStringSubmatch(c.spielFehler); a != nil {
			abstand, _ = strconv.Atoi(a[1])
		}
		pause = max(abstand-her, 0)
	} else {
		return false
	}
	feld := SayArgumentName(say)
	if feld == "" {
		feld = "text"
	}
	args := map[string]any{feld: text}
	feindwarnung := false
	for _, satz := range feindeNah {
		feindwarnung = feindwarnung || text == c.t(satz)
	}
	stand := c.feindeWeg.Load()
	c.merkeSpruch(text, time.Now()) // sonst kaeme ihm der naechste Alltagssatz zuvor
	gleich := time.Duration(pause+1) * nachholTakt
	go func() {
		select {
		case <-ctx.Done():
		case <-time.After(gleich):
			if feindwarnung && c.feindeWeg.Load() != stand {
				return // inzwischen ist die Luft rein
			}
			if res, err := c.host.CallTool(ctx, say.Name, args); err == nil && res != nil && !res.IsError && !istAbsage(res.Text()) {
				c.protokoll("antwort", c.t("Begleiter sagt: %s", text))
			}
		}
	}()
	return true
}

var nachholTakt = time.Second // im Test kuerzer

// melde funkt sofort, ohne Ruecksicht auf die Sprechpause.
func (c *Controller) melde(ctx context.Context, tools []mcp.Tool, text string) {
	c.dringend = true
	c.sprich(ctx, tools, text)
	c.dringend = false
}
