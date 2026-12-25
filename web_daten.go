package main

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/lokal"
	"galaxyspar/internal/provider"
	"galaxyspar/internal/texte"
	"galaxyspar/internal/webui"
)

// webPatch sind die Aenderungen, die die neue Oberflaeche schicken darf.
type webPatch struct {
	Anbieter      *string  `json:"anbieter"`
	Schluessel    *string  `json:"schluessel"`
	Modell        *string  `json:"modell"`
	BasisURL      *string  `json:"basisUrl"`
	Crew          []string `json:"crew"`
	Storyteller   *bool    `json:"storyteller"`
	Redselig      *string  `json:"redselig"`
	Bildschirm    *bool    `json:"bildschirm"`
	SparModus     *bool    `json:"sparModus"`
	FallbackLokal *bool    `json:"fallbackLokal"`
	Autostart     *bool    `json:"autostart"`
	AutoUpdate    *bool    `json:"autoUpdate"`
	Leise         *bool    `json:"leise"`
	SpielOrdner   *string  `json:"spielOrdner"`
	Sprache       *string  `json:"sprache"`
	GrosseSchrift *bool    `json:"grosseSchrift"`
	StimmeTippZu  *bool    `json:"stimmeTippZu"`
}

func setzeWenn[T any](ziel *T, wert *T) {
	if wert != nil {
		*ziel = *wert
	}
}

// wendePatchAn uebernimmt die Aenderungen in eine Kopie der Einstellungen.
// Waehrend die Crew verbunden ist, sind nur die sofort wirksamen Werte erlaubt.
func wendePatchAn(c config.Config, daten json.RawMessage, laeuft bool, emp lokal.Empfehlung) (config.Config, error) {
	var p webPatch
	if err := json.Unmarshal(daten, &p); err != nil {
		return c, errors.New(texte.T(c.Sprache, "Diese Eingabe konnte nicht gelesen werden."))
	}
	nurRuhend := p.Anbieter != nil || p.Schluessel != nil || p.Modell != nil || p.BasisURL != nil || p.Crew != nil ||
		p.Storyteller != nil || p.Bildschirm != nil || p.SparModus != nil || p.FallbackLokal != nil || p.Leise != nil || p.SpielOrdner != nil
	if laeuft && nurRuhend {
		return c, errors.New(texte.T(c.Sprache, "Trenne zuerst die Crew, dann kannst du das ändern."))
	}
	if p.Anbieter != nil && *p.Anbieter != c.Anbieter {
		if _, ok := provider.Preset(*p.Anbieter); !ok {
			return c, errors.New(texte.T(c.Sprache, "Diesen KI-Dienst kennt Wingvox nicht."))
		}
		// Jeder Dienst behaelt seinen eigenen Schluessel. Ohne diese Ablage
		// ginge beim Umschalten der Schluessel des alten an den neuen Dienst.
		ablage := map[string]string{}
		for k, v := range c.SchluesselAblage {
			ablage[k] = v
		}
		if c.Schluessel != "" {
			ablage[c.Anbieter] = c.Schluessel
		}
		c.SchluesselAblage = ablage
		c.Anbieter = *p.Anbieter
		c.Schluessel = ablage[c.Anbieter]
		c.Modell = ""
		if c.Anbieter == "ollama" {
			c.Schluessel = ""
			c.Modell, c.GrakaSchonen = emp.Modell.ID, emp.GrakaSchonen
		}
	}
	setzeWenn(&c.Schluessel, p.Schluessel)
	setzeWenn(&c.Modell, p.Modell)
	setzeWenn(&c.BasisURL, p.BasisURL)
	if p.Crew != nil {
		namen := make([]string, 0, 8)
		for _, n := range p.Crew {
			if n = strings.TrimSpace(n); n != "" && len(namen) < 8 {
				for _, alt := range namen {
					if strings.EqualFold(alt, n) {
						return c, errors.New(texte.T(c.Sprache, "Den Namen %s gibt es schon. Jeder Begleiter braucht einen eigenen.", n))
					}
				}
				namen = append(namen, n)
			}
		}
		c.BegleiterName, c.Weitere = "", [7]string{}
		for i, n := range namen {
			if i == 0 {
				c.BegleiterName = n
			} else {
				c.Weitere[i-1] = n
			}
		}
	}
	setzeWenn(&c.StorytellerAktiv, p.Storyteller)
	setzeWenn(&c.Redselig, p.Redselig)
	setzeWenn(&c.BildschirmAnsehen, p.Bildschirm)
	setzeWenn(&c.SparModus, p.SparModus)
	setzeWenn(&c.FallbackLokal, p.FallbackLokal)
	setzeWenn(&c.AutostartSpiel, p.Autostart)
	setzeWenn(&c.AutoUpdate, p.AutoUpdate)
	setzeWenn(&c.SpielOrdner, p.SpielOrdner)
	setzeWenn(&c.Sprache, p.Sprache)
	setzeWenn(&c.GrosseSchrift, p.GrosseSchrift)
	setzeWenn(&c.StimmeTippZu, p.StimmeTippZu)
	if p.Leise != nil {
		c.GrakaSchonen = "ausgewogen"
		if *p.Leise {
			c.GrakaSchonen = "leise"
		}
	}
	c.Normalize()
	return c, nil
}

// fehltZumStart nennt den ersten fehlenden Schritt oder "".
func fehltZumStart(c config.Config) string {
	switch {
	case c.Anbieter == "custom" && (c.BasisURL == "" || c.Modell == ""):
		return texte.T(c.Sprache, "Trage zuerst unter KI die Adresse und das Modell deines Endpunkts ein.")
	case c.Anbieter != "custom" && c.Anbieter != "ollama" && c.Schluessel == "":
		return texte.T(c.Sprache, "Wähle zuerst unter KI aus, womit deine Crew denken soll.")
	}
	return ""
}

// reserveDienste nennt die kostenlosen Dienste mit eigenem Schluessel, die
// einspringen, wenn der gewaehlte Dienst Pause macht. Grosszuegige zuerst.
func reserveDienste(c config.Config) []string {
	var out []string
	for _, id := range []string{"nvidia", "cerebras", "cloudflare", "groq", "openrouter"} {
		if id != c.Anbieter && c.SchluesselAblage[id] != "" {
			out = append(out, id)
		}
	}
	return out
}

// freieAnfragen zaehlt, wie viele Gratis-Anfragen heute noch uebrig sind.
// 0 heisst: Mindestens ein Dienst hat kein Tageslimit, es gibt nichts einzuteilen.
func freieAnfragen(c, stand config.Config, jetzt time.Time) int {
	frei := 0
	for _, id := range append([]string{c.Anbieter}, reserveDienste(c)...) {
		p, ok := provider.Preset(id)
		if !ok || p.TagesGrenze <= 0 {
			return 0
		}
		frei += max(p.TagesGrenze-anfragenHeute(stand, id, jetzt), 0)
	}
	return max(frei, 1)
}

func anfragenHeute(c config.Config, dienst string, jetzt time.Time) int {
	if c.AnfragenDatum != jetzt.Format("2006-01-02") {
		return 0
	}
	if dienst == "openrouter" {
		return c.AnfragenHeute
	}
	return c.AnfragenJe[dienst]
}

func webEinstellungen(c config.Config) webui.Einstellungen {
	verbunden := []string{}
	for _, p := range provider.Presets() {
		if c.SchluesselAblage[p.ID] != "" || (p.ID == c.Anbieter && c.Schluessel != "") {
			verbunden = append(verbunden, p.ID)
		}
	}
	return webui.Einstellungen{
		GrosseSchrift: c.GrosseSchrift, StimmeTippZu: c.StimmeTippZu, Verbunden: verbunden,
		Anbieter: c.Anbieter, SchluesselGesetzt: c.Schluessel != "", Modell: c.Modell, BasisURL: c.BasisURL,
		Crew: append([]string{c.BegleiterName}, c.Weitere[:]...), Storyteller: c.StorytellerAktiv,
		Redselig: c.Redselig, Bildschirm: c.BildschirmAnsehen, SparModus: c.SparModus, FallbackLokal: c.FallbackLokal,
		Autostart: c.AutostartSpiel, AutoUpdate: c.AutoUpdate, Leise: c.GrakaSchonen == "leise",
		SpielOrdner: c.SpielOrdner, Sprache: texte.Normalisiere(c.Sprache),
	}
}

func webAnbieter(sprache string, emp lokal.Empfehlung, installiert func(string) bool) []webui.Anbieter {
	t := func(s string) string { return texte.T(sprache, s) }
	var out []webui.Anbieter
	for _, p := range provider.Presets() {
		a := webui.Anbieter{ID: p.ID, Name: t(p.Name), Kostenlos: p.Kostenlos, Kosten: t(p.KostenSatz),
			Anleitung: t(p.KontoHinweis), HatLink: p.KontoLink != "", Modelle: []webui.ModellWahl{}}
		if p.ID == "ollama" {
			for _, m := range lokal.Auswahl(installiert) {
				hinweis := t(m.Beschreibung)
				if m.Warntext != "" {
					hinweis = t(m.Warntext)
				}
				a.Modelle = append(a.Modelle, webui.ModellWahl{ID: m.ID, Name: t(m.Anzeige) + ", " + m.GroesseText,
					Hinweis: hinweis, Installiert: installiert(m.ID), Empfohlen: m.ID == emp.Modell.ID})
			}
		} else {
			for _, m := range append([]string{p.StandardModell}, p.Alternativen...) {
				if m != "" {
					a.Modelle = append(a.Modelle, webui.ModellWahl{ID: m, Name: m})
				}
			}
		}
		out = append(out, a)
	}
	return out
}

// zerlegeLogText trennt "[Nova] Begleiter sagt: ..." in Name und Text.
func zerlegeLogText(text string) (pilot, rest string) {
	if strings.HasPrefix(text, "[") {
		if i := strings.Index(text, "] "); i > 1 && i < 64 {
			pilot, text = text[1:i], text[i+2:]
		}
	}
	for _, s := range []string{"de", "en"} {
		vorsatz := strings.TrimSpace(strings.ReplaceAll(texte.T(s, "Begleiter sagt: %s"), "%s", ""))
		if strings.HasPrefix(text, vorsatz) {
			return pilot, strings.TrimSpace(text[len(vorsatz):])
		}
	}
	return pilot, text
}
