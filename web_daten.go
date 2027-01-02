package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"galaxyspar/internal/companion"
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
	Bildschirm    *bool    `json:"bildschirm"`
	SparModus     *bool    `json:"sparModus"`
	FallbackLokal *bool    `json:"fallbackLokal"`
	Autostart     *bool    `json:"autostart"`
	AutoUpdate    *bool    `json:"autoUpdate"`
	Leise         *bool    `json:"leise"`
	Kontext       *int     `json:"kontext"`
	SpielOrdner   *string  `json:"spielOrdner"`
	Sprache       *string  `json:"sprache"`
	Schriftstufe  *int     `json:"schriftstufe"`
	StimmeTippZu  *bool    `json:"stimmeTippZu"`
	LokalTrotzdem *bool    `json:"lokalTrotzdem"`

	OpenRouterLimit *int `json:"openrouterLimit"`

	ErzaehlerAnbieter   *string `json:"erzaehlerAnbieter"`
	ErzaehlerModell     *string `json:"erzaehlerModell"`
	ErzaehlerSchluessel *string `json:"erzaehlerSchluessel"`
	EntferntGelesen     bool    `json:"entferntGelesen"`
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
		p.Storyteller != nil || p.Bildschirm != nil || p.FallbackLokal != nil || p.Leise != nil || p.Kontext != nil || p.SpielOrdner != nil ||
		p.ErzaehlerAnbieter != nil || p.ErzaehlerModell != nil || p.ErzaehlerSchluessel != nil || p.OpenRouterLimit != nil
	if laeuft && nurRuhend {
		return c, errors.New(texte.T(c.Sprache, "Trenne zuerst die Crew, dann kannst du das ändern."))
	}
	if p.Anbieter != nil && *p.Anbieter != c.Anbieter {
		if !provider.Waehlbar(*p.Anbieter) {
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
		if c.Schluessel == "" {
			c.Schluessel = ablage[provider.GleicherSchluessel(c.Anbieter)]
		}
		c.Modell, c.LokalTrotzdem = "", false
		if c.Anbieter == "ollama" {
			c.Schluessel = ""
			c.Modell, c.GrakaSchonen = emp.Modell.ID, emp.GrakaSchonen
		}
	}
	if p.BasisURL != nil && c.BasisURL != "" && rechner(*p.BasisURL) != rechner(c.BasisURL) {
		// Der Schluessel des alten Dienstes darf nicht an den neuen gehen.
		ablage := map[string]string{}
		for k, v := range c.SchluesselAblage {
			if k != "custom" {
				ablage[k] = v
			}
		}
		c.SchluesselAblage = ablage
		if c.Anbieter == "custom" {
			c.Schluessel = ""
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
	if p.ErzaehlerAnbieter != nil && *p.ErzaehlerAnbieter != c.ErzaehlerAnbieter {
		if *p.ErzaehlerAnbieter != "" && !erzaehlerDienst(*p.ErzaehlerAnbieter) { // leer: die KI der Crew
			return c, errors.New(texte.T(c.Sprache, "Diesen KI-Dienst kennt Wingvox nicht."))
		}
		c.ErzaehlerAnbieter, c.ErzaehlerModell = *p.ErzaehlerAnbieter, ""
	}
	setzeWenn(&c.ErzaehlerModell, p.ErzaehlerModell)
	if p.ErzaehlerSchluessel != nil && c.ErzaehlerAnbieter != "" {
		ablage := map[string]string{c.ErzaehlerAnbieter: *p.ErzaehlerSchluessel}
		for k, v := range c.SchluesselAblage {
			if k != c.ErzaehlerAnbieter {
				ablage[k] = v
			}
		}
		c.SchluesselAblage = ablage
	}
	if p.EntferntGelesen {
		c.Entfernt = nil
	}
	setzeWenn(&c.StorytellerAktiv, p.Storyteller)
	setzeWenn(&c.BildschirmAnsehen, p.Bildschirm)
	setzeWenn(&c.SparModus, p.SparModus)
	setzeWenn(&c.FallbackLokal, p.FallbackLokal)
	setzeWenn(&c.AutostartSpiel, p.Autostart)
	setzeWenn(&c.AutoUpdate, p.AutoUpdate)
	setzeWenn(&c.SpielOrdner, p.SpielOrdner)
	setzeWenn(&c.Sprache, p.Sprache)
	setzeWenn(&c.Schriftstufe, p.Schriftstufe)
	setzeWenn(&c.StimmeTippZu, p.StimmeTippZu)
	setzeWenn(&c.LokalTrotzdem, p.LokalTrotzdem)
	setzeWenn(&c.OpenRouterLimit, p.OpenRouterLimit)
	setzeWenn(&c.LokalerKontext, p.Kontext)
	if p.Leise != nil {
		c.GrakaSchonen = "ausgewogen"
		if *p.Leise {
			c.GrakaSchonen = "leise"
		}
	}
	c.Normalize()
	return c, nil
}

// rechner ist der Teil einer Adresse, der sagt, wer den Schluessel bekommt.
func rechner(adresse string) string {
	u, err := url.Parse(strings.TrimSpace(adresse))
	if err != nil {
		return adresse
	}
	return strings.ToLower(u.Scheme + "://" + u.Host)
}

// fehltZumStart nennt den ersten fehlenden Schritt oder "".
func fehltZumStart(c config.Config) string {
	switch {
	case c.Anbieter == "custom" && (c.BasisURL == "" || c.Modell == ""):
		return texte.T(c.Sprache, "Trage zuerst unter Einstellungen bei „Eigene KI einbinden“ die Adresse und das Modell ein.")
	case c.Anbieter != "custom" && c.Anbieter != "ollama" && schluesselFuer(c, c.Anbieter) == "":
		return texte.T(c.Sprache, "Wähle zuerst unter KI aus, womit deine Crew denken soll.")
	}
	return ""
}

// nurErzaehler: Der Zugang des Storytellers laesst sich schon einrichten,
// waehrend das lokale Modell noch laedt.
func nurErzaehler(daten json.RawMessage) bool {
	var felder map[string]json.RawMessage
	if json.Unmarshal(daten, &felder) != nil {
		return false
	}
	for k := range felder {
		if !strings.HasPrefix(k, "erzaehler") {
			return false
		}
	}
	return true
}

// erzaehlerDienst: Dienste, ueber die der Storyteller laufen kann.
func erzaehlerDienst(id string) bool {
	return id == config.ErzaehlerPC || provider.Waehlbar(id) && id != "ollama"
}

// fuerErzaehler liefert die Einstellungen des Storytellers neben einer lokalen
// Crew. Eine grosse Geschichte schreibt nur ein grosses Modell: ueber einen Dienst im
// Internet oder mit einem eigenen grossen Modell auf dem PC. ok ist falsch,
// solange keins eingerichtet ist. Dann uebernimmt die KI der Crew mit
// gefuehrten Auftraegen (companion/gefuehrteregie.go).
func fuerErzaehler(c config.Config) (config.Config, bool) {
	if c.Anbieter == "ollama" && c.ErzaehlerAnbieter == config.ErzaehlerPC {
		// Das zweite Ollama spricht dieselbe Schnittstelle wie ein Dienst.
		c.Anbieter, c.Modell, c.Schluessel, c.FallbackLokal = "custom", lokal.ErzaehlerModell(c.ErzaehlerModell), "", false
		c.BasisURL = lokal.ErzaehlerBasisURL + "/v1"
		return c, true
	}
	key, eigen := schluesselFuer(c, c.ErzaehlerAnbieter), c.ErzaehlerAnbieter == "custom"
	if c.Anbieter != "ollama" || !erzaehlerDienst(c.ErzaehlerAnbieter) || !eigen && key == "" || eigen && (c.BasisURL == "" || c.ErzaehlerModell == "") {
		return c, false
	}
	if !eigen {
		c.BasisURL = ""
	}
	c.Anbieter, c.Modell, c.Schluessel, c.FallbackLokal = c.ErzaehlerAnbieter, c.ErzaehlerModell, key, false
	return c, true
}

// einModell stellt die Crew auf das grosse Modell des Storytellers um, wenn die
// Karte dafuer reicht. Dann laeuft nur ein Modell.
func einModell(c config.Config, vramGB int, bekannt bool) (config.Config, bool) {
	namen, err := c.Crew()
	if err != nil || c.Anbieter != "ollama" || c.ErzaehlerAnbieter != config.ErzaehlerPC || c.GrakaSchonen == "leise" ||
		!slices.ContainsFunc(namen, companion.IstStorytellerName) || !lokal.EinModellReicht(lokal.ErzaehlerModell(c.ErzaehlerModell), vramGB, bekannt) {
		return c, false
	}
	c.Modell, c.BasisURL = lokal.ErzaehlerModell(c.ErzaehlerModell), lokal.ErzaehlerBasisURL
	return c, true
}

// schluesselFuer sucht den hinterlegten Schluessel eines Dienstes, auch wenn er
// beim Zwilling mit demselben Konto liegt.
func schluesselFuer(c config.Config, id string) string {
	if id == provider.ChatGPT { // der Zugang liegt nicht in den Einstellungen
		if provider.ChatGPTAngemeldet() {
			return "angemeldet"
		}
		return ""
	}
	for _, d := range []string{id, provider.GleicherSchluessel(id)} {
		if d != "" && d == c.Anbieter && c.Schluessel != "" {
			return c.Schluessel
		}
		if k := c.SchluesselAblage[d]; k != "" {
			return k
		}
	}
	return ""
}

// reserveDienste nennt die kostenlosen Dienste mit eigenem Schluessel, die
// einspringen, wenn der gewaehlte Dienst Pause macht. Grosszuegige zuerst.
func reserveDienste(c config.Config) []string {
	var out []string
	for _, id := range []string{"cloudflare", "literouter", "openrouter"} {
		if c.Anbieter == "ollama" && id == c.ErzaehlerAnbieter {
			continue // gehoert dem Storyteller, die Crew bleibt auf dem PC
		}
		if id != c.Anbieter && schluesselFuer(c, id) != "" {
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
		grenze := c.Tagesgrenze(id, p.TagesGrenze)
		if !ok || grenze <= 0 {
			return 0
		}
		frei += max(grenze-anfragenHeute(stand, id, jetzt), 0)
	}
	return max(frei, 1)
}

// ohneAlteModelle stellt abgeschaltete Modelle auf „automatisch“ und nennt sie.
func ohneAlteModelle(c config.Config) (config.Config, []string) {
	var weg []string
	if provider.ModellAbgeschaltet(c.Anbieter, c.Modell) {
		weg, c.Modell = append(weg, c.Modell), ""
	}
	if provider.ModellAbgeschaltet(c.ErzaehlerAnbieter, c.ErzaehlerModell) {
		weg, c.ErzaehlerModell = append(weg, c.ErzaehlerModell), ""
	}
	return c, weg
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
		if schluesselFuer(c, p.ID) != "" {
			verbunden = append(verbunden, p.ID)
		}
	}
	entfernt := []string{}
	for _, id := range c.Entfernt {
		p, _ := provider.Preset(id)
		entfernt = append(entfernt, strings.TrimSpace(strings.Split(texte.T(c.Sprache, p.Name), "(")[0]))
	}
	_, erzaehler := fuerErzaehler(c)
	return webui.Einstellungen{
		ErzaehlerAnbieter: c.ErzaehlerAnbieter, ErzaehlerModell: c.ErzaehlerModell, ErzaehlerBereit: erzaehler, Entfernt: entfernt,
		Schriftstufe: c.Schriftstufe, StimmeTippZu: c.StimmeTippZu, Verbunden: verbunden,
		Anbieter: c.Anbieter, SchluesselGesetzt: schluesselFuer(c, c.Anbieter) != "", ChatGPTNeu: provider.ChatGPTNeu(), ChatGPTLimit: provider.ChatGPTLimit() && (c.Anbieter == provider.ChatGPT || erzaehler && c.ErzaehlerAnbieter == provider.ChatGPT), Modell: c.Modell, BasisURL: c.BasisURL,
		Crew: append([]string{c.BegleiterName}, c.Weitere[:]...), Storyteller: c.StorytellerAktiv,
		Bildschirm: c.BildschirmAnsehen, SparModus: c.SparModus, FallbackLokal: c.FallbackLokal, OpenRouterLimit: c.OpenRouterLimit, OpenRouterEcht: c.OpenRouterEcht,
		Autostart: c.AutostartSpiel, AutoUpdate: c.AutoUpdate, Leise: c.GrakaSchonen == "leise", Kontext: c.LokalerKontext,
		SpielOrdner: c.SpielOrdner, Sprache: texte.Normalisiere(c.Sprache),
	}
}

func webAnbieter(sprache string, emp lokal.Empfehlung, installiert func(string) bool, eigene []string) []webui.Anbieter {
	t := func(s string) string { return texte.T(sprache, s) }
	var out []webui.Anbieter
	for _, p := range provider.Presets() {
		a := webui.Anbieter{ID: p.ID, Name: t(p.Name), Kostenlos: p.Kostenlos, Kosten: t(p.KostenSatz),
			Anleitung: t(p.KontoHinweis), HatLink: p.KontoLink != "", Modelle: []webui.ModellWahl{}}
		if !p.Kostenlos {
			a.Kosten += " " + t(provider.PreisHinweis)
		}
		if p.ID == "ollama" {
			for _, m := range lokal.Auswahl(installiert) {
				hinweis := t(m.Beschreibung)
				if m.Warntext != "" {
					hinweis = t(m.Warntext)
				}
				a.Modelle = append(a.Modelle, webui.ModellWahl{ID: m.ID, Name: t(m.Anzeige) + ", " + m.GroesseText,
					Hinweis: hinweis, Installiert: installiert(m.ID), Groesse: strings.TrimSuffix(m.GroesseText, " (ungefähr)"), Empfohlen: m.ID == emp.Modell.ID})
			}
			for _, id := range lokal.EigeneModelle(eigene) {
				a.Modelle = append(a.Modelle, webui.ModellWahl{ID: id, Name: id, Installiert: true, Eigen: true,
					Hinweis: t("Dieses Modell hast du selbst geladen. Wingvox hat es nicht geprüft: Es kann Befehle falsch verstehen oder zu groß für deine Grafikkarte sein.")})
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

// lokalesModell ist das gewaehlte lokale Modell oder das Standardmodell.
func lokalesModell(cfg config.Config) string {
	if m := strings.TrimSpace(cfg.Modell); m != "" {
		return m
	}
	return lokal.StandardModell().ID
}

// istQwen4: Die Crew soll mit dem grossen Qwen4 auf diesem PC denken.
func istQwen4(c config.Config) bool {
	return c.Anbieter == "ollama" && strings.TrimSpace(c.Modell) == lokal.Qwen4ID
}

// qwen4Runde: Die Crew spielt frei wie mit einer KI im Internet, nur auf dem PC.
func qwen4Runde(c config.Config) config.Config {
	c.Anbieter, c.BasisURL, c.Modell, c.Schluessel = "custom", lokal.Qwen4Basis, lokal.Qwen4ID, ""
	c.LokalFrei, c.FallbackLokal, c.SparModus = true, false, false
	return c
}

// qwen4Erzaehler: Der Storyteller wird auch mit Qwen4 gefuehrt. Sein eigenes
// Modell auf dem PC passt nicht daneben, ein Dienst im Internet schon.
func qwen4Erzaehler(c config.Config) config.Config {
	if c.BasisURL != lokal.Qwen4Basis {
		return c
	}
	c.Anbieter, c.LokalFrei = "ollama", false
	if c.ErzaehlerAnbieter == config.ErzaehlerPC {
		c.ErzaehlerAnbieter = ""
	}
	return c
}

// webModelle beschreibt die geladenen Modelle fuer das Fenster zum Loeschen.
func webModelle(c config.Config, liste []lokal.Geladen) []webui.GeladenesModell {
	out := []webui.GeladenesModell{}
	erzaehler := ""
	if c.Anbieter == "ollama" && c.ErzaehlerAnbieter == config.ErzaehlerPC {
		erzaehler = lokal.ErzaehlerModell(c.ErzaehlerModell)
	}
	for _, g := range liste {
		m := webui.GeladenesModell{ID: g.ID, Name: g.ID, Groesse: gigabyte(g.Bytes, c.Sprache) + " GB",
			Benutzt: c.Anbieter == "ollama" && g.ID == lokalesModell(c) || g.ID == erzaehler}
		if k, ok := lokal.ModellNachID(g.ID); ok {
			m.Name = texte.T(c.Sprache, k.Anzeige)
		}
		out = append(out, m)
	}
	return out
}

func gigabyte(n int64, sprache string) string {
	s := fmt.Sprintf("%.1f", float64(n)/1e9)
	if texte.Normalisiere(sprache) != "en" {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}
