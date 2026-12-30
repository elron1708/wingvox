package companion

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// Haushalt zaehlt die Anfragen eines Tageskontingents, das sich die ganze Crew
// teilt. Ein Rest bleibt fuer Fragen des Spielers frei. Nur beim Sparen teilt er
// das Kontingent ueber den Abend ein.
type Haushalt struct {
	mu        sync.Mutex
	rest      int
	benutzt   int
	ungefragt int
	start     time.Time
}

// NeuerHaushalt erwartet die heute noch freien Anfragen. 0 oder weniger heisst:
// kein bekanntes Tageslimit.
func NeuerHaushalt(rest int, jetzt time.Time) *Haushalt {
	return &Haushalt{rest: rest, start: jetzt}
}

func (h *Haushalt) zaehle(ungefragt bool) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.benutzt++
	if ungefragt {
		h.ungefragt++
	}
	h.mu.Unlock()
}

// darfUngefragt haelt nur das letzte Viertel des Kontingents fuer die Fragen
// des Spielers frei. Beim Sparen bekommen ungefragte Meldungen hoechstens 40
// Prozent, und auch die nur nach und nach; Gefahr darf etwas vorgreifen.
func (h *Haushalt) darfUngefragt(spart, gefahr bool, jetzt time.Time) bool {
	if h == nil || h.rest <= 0 {
		return true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if 4*h.benutzt >= 3*h.rest {
		return false
	}
	if !spart {
		return true
	}
	rest := float64(h.rest)
	frei := 2 + 0.4*rest*min(jetzt.Sub(h.start).Hours()/spielStunden, 1)
	if gefahr {
		frei += 0.15 * rest
	}
	return float64(h.ungefragt) < min(frei, 0.4*rest)
}

// SetzeHaushalt gibt dem Begleiter den gemeinsamen Haushalt. Vor Start aufrufen.
func (c *Controller) SetzeHaushalt(h *Haushalt) { c.haushalt = h }

// knapp meldet, ob jede Anfrage zaehlt (Tageslimit). Dann sieht das Programm
// selbst nach, statt das Modell dafuer eine eigene Runde brauchen zu lassen.
func (c *Controller) knapp() bool { return c.haushalt != nil && c.haushalt.rest > 0 }

// IstTageslimit erkennt aufgebrauchte Tageskontingente im Unterschied zu
// kurzen Pausen pro Minute.
func IstTageslimit(err error) bool {
	if err == nil {
		return false
	}
	low := strings.ToLower(err.Error())
	for _, s := range []string{"tageslimit", "daily limit", "per-day", "per day", "tagesgrenze", "requests per day", "(rpd)", "(tpd)", "daily free allocation"} {
		if strings.Contains(low, s) {
			return true
		}
	}
	return false
}

func voruebergehend(err error) bool {
	if IstTageslimit(err) {
		return true
	}
	var ae *provider.APIError
	if !errors.As(err, &ae) {
		return false
	}
	return ae.Art == "rate_limit" || ae.Art == "server" || ae.Art == "network"
}

func verschluckt(err error) bool {
	var ae *provider.APIError
	return errors.As(err, &ae) && (ae.Art == "bad_request" || ae.Art == "parse" || ae.Art == "blocked")
}

// funkpause ueberbrueckt Aussetzer des KI-Dienstes. Die Crew bleibt an Bord,
// statt den Abend mit einer Fehlermeldung zu beenden.
func (c *Controller) funkpause(ctx context.Context, err error, tools []mcp.Tool) {
	jetzt := time.Now()
	dauer := 30 * time.Second << min(c.aussetzer, 3)
	text := c.t("Die Verbindung ist gerade schlecht. Ich melde mich gleich wieder.")
	if IstTageslimit(err) {
		dauer = 30 * time.Minute
		text = c.t("Mein Funkkontingent ist für heute aufgebraucht. Morgen bin ich wieder zu hören.")
	}
	c.aussetzer++
	c.pauseBis = jetzt.Add(dauer)
	c.protokoll("fehler", c.t("KI-Dienst macht Pause, der Begleiter bleibt an Bord: %s", kurzText(provider.Redact(err.Error(), c.schluessel()), 240)))
	if !c.aktuelleAnfrageChat || jetzt.Sub(c.pauseGesagt) < 10*time.Minute {
		return
	}
	tool, ok := FindeTool(tools, "say")
	if !ok {
		return
	}
	feld := SayArgumentName(tool)
	if feld == "" {
		feld = "text"
	}
	if res, serr := c.host.CallTool(ctx, tool.Name, map[string]any{feld: text}); serr == nil && res != nil && !res.IsError {
		c.pauseGesagt = jetzt
		c.protokoll("antwort", c.t("Begleiter sagt: %s", text))
	}
}
