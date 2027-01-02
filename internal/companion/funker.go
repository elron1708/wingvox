package companion

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// Neben einer lokalen Crew schreibt ein grosses Modell im Internet die
// Geschichte. Die lokale KI hilft ihm als Funker: Sie spricht fuer Schiffe, die
// nur einen Auftrag vergeben, und springt ein, wenn der Dienst Pause macht. Das
// spart Anfragen, und der Spieler bekommt immer eine Antwort.
type funker struct {
	modell provider.ChatModel
	dran   bool            // gerade antwortet die lokale KI
	regie  map[string]bool // Figuren der Geschichte, fuer sie spricht nur das grosse Modell
	bisher []string        // was der Funker gesagt hat, fuer das grosse Modell
}

// SetzeFunker gibt dem Erzaehler die lokale KI dazu. Vor Start aufrufen.
func (c *Controller) SetzeFunker(m provider.ChatModel) { c.funk.modell = m }

// modell ist das Modell, das gerade antwortet.
func (c *Controller) modell() provider.ChatModel {
	if c.funk.dran {
		return c.funk.modell
	}
	return c.model
}

// funkerDran entscheidet je Meldung, wer sie bearbeitet.
func (c *Controller) funkerDran(raw string, jetzt time.Time) bool {
	if c.funk.modell == nil {
		return false
	}
	c.merkeRegie(raw)
	return jetzt.Before(c.pauseBis) || c.nurAuftragsfunk(raw)
}

// nurAuftragsfunk: Der Spieler spricht mit einem Schiff ueber dessen Auftrag oder
// fragt eines, das keinen hat, und die Figur gehoert nicht zur Geschichte.
func (c *Controller) nurAuftragsfunk(raw string) bool {
	var doc struct {
		Events []map[string]any `json:"events"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil || len(doc.Events) == 0 {
		return false
	}
	for _, ev := range doc.Events {
		typ, f := textFeld(ev, "event"), c.sprecher(ev)
		if typ != "hailed" && typ != "answered" || f == nil || ev["asks_for_a_berth"] == true || c.funk.regie[f.schluessel] {
			return false
		}
		if textFeld(ev, "offers_a_job") == "" && f.angebot == nil && !(ev["ship"] != nil && reAuftragsfrage.MatchString(spielerWorte(ev))) {
			return false
		}
	}
	return true
}

// merkeRegie sammelt aus dem Buch des Spiels und aus den Aktionen des grossen
// Modells, wer zur Geschichte gehoert.
func (c *Controller) merkeRegie(raw string) {
	var doc map[string]any
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return
	}
	for _, feld := range []string{"book", "actions"} {
		c.sucheRegie(doc[feld])
	}
}

func (c *Controller) sucheRegie(v any) {
	switch x := v.(type) {
	case []any:
		for _, el := range x {
			c.sucheRegie(el)
		}
	case map[string]any:
		if k := textFeld(x, "person", "key"); k != "" {
			if c.funk.regie == nil {
				c.funk.regie = map[string]bool{}
			}
			c.funk.regie[k] = true
		}
		for _, el := range x {
			c.sucheRegie(el)
		}
	}
}

// funke laesst die lokale KI die Meldung beantworten.
func (c *Controller) funke(ctx context.Context, tools []mcp.Tool, ereignis string) error {
	c.funk.dran = true
	defer func() {
		// Das grosse Modell waehlt selbst, wer spricht.
		c.funk.dran = false
		c.erz.ziel, c.erz.zusatz, c.erz.schiffskurs, c.erz.imGefecht = "", nil, nil, false
	}()
	for offen := ereignis; offen != ""; offen = c.erz.danach {
		if err := c.erzaehleSzene(ctx, tools, nil, offen); err != nil || ctx.Err() != nil || c.getrennt.Load() {
			return err
		}
		if f := c.erz.figuren[c.erz.ziel]; f != nil && len(f.gesagt) > 0 {
			c.funk.bisher = append(c.funk.bisher, f.name+" ("+f.schluessel+"): "+strings.Join(f.gesagt[max(len(f.gesagt)-2, 0):], " / "))
			c.funk.bisher = c.funk.bisher[max(len(c.funk.bisher)-6, 0):]
		}
	}
	return nil
}

// funkbericht sagt dem grossen Modell einmal, was inzwischen schon gesagt wurde.
func (c *Controller) funkbericht() string {
	if len(c.funk.bisher) == 0 {
		return ""
	}
	text := "\n\n" + c.t("Diese Funkgespräche sind schon beantwortet, sie gehören jetzt zur Geschichte:") + "\n" + strings.Join(c.funk.bisher, "\n")
	c.funk.bisher = nil
	return text
}
