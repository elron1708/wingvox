package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"galaxyspar/internal/mcp"
)

// Das Spiel meldet bewaffnete Feinde, bevor sie schiessen. Ein Haendler hat danach
// nur Sekunden. Deshalb bringt Wingvox Arbeitsschiffe selbst weg und sagt, wer da ist.

const (
	fluchtPause   = 30 * time.Second // laeuft die Flucht schon, kommt kein zweiter Befehl
	fluchtDauer   = 2 * time.Minute  // so lange bleibt ein geflohenes Schiff weg
	bedrohtGilt   = 2 * time.Minute  // so lange gilt die Warnung als Grund fuer einen Verlust
	geschehenGilt = 3 * time.Minute
	wortGilt      = time.Minute // „Never undo what the player ordered you a moment ago“
)

type bedrohung struct {
	satz string
	wann time.Time
	zahl int // bewaffnete Feinde im Umkreis
}

// geschehnis: worauf sich ein „Warum?“ bezieht.
type geschehnis struct {
	text string
	wann time.Time
}

var reHandelsfahrt = regexp.MustCompile(`(?i)^\s*(?:handel|trade)\s*[·:]`)

// Die Klasse heisst in jeder Sprache gleich. Eine „CourierDrone“, die nur folgt,
// galt sonst als Kampfschiff und wurde beim Beschuss nicht weggebracht.
var reTransporter = regexp.MustCompile(`(?i)courier|freight|hauler|transport`)

// arbeitsschiff: Es handelt, graebt oder birgt und ist kein Kampfschiff.
func (c *Controller) arbeitsschiff(s map[string]any) bool {
	return c.unbewaffnet[fmt.Sprint(s["id"])] || reTransporter.MatchString(textFeld(s, "class")) || arbeitAus(textFeld(s, "order")) != "" ||
		reHandelsfahrt.MatchString(textFeld(s, "order")) || c.buch.gewohnteArbeit(s) != "continue"
}

func feldZahl(v any) float64 {
	n, _ := v.(float64)
	return n
}

// kampfschiffeBei zaehlt die gefuehrten Kampfschiffe in diesem Sektor.
func (c *Controller) kampfschiffeBei(sektor any) (out []map[string]any) {
	for _, s := range nachKennung(c.buch.mitKennung()) {
		if s["sector"] == sektor && sektor != nil && s["docked_at"] == nil && !c.istEigenes(s) && !c.arbeitsschiff(s) {
			out = append(out, s)
		}
	}
	return out
}

// uebermacht: Mindestens doppelt so viele Feinde wie der Spieler und die eigenen
// Kampfschiffe zusammen. Dann lohnt es nicht, bis zum Letzten zu kaempfen.
func (c *Controller) uebermacht(s map[string]any, jetzt time.Time) bool {
	b := c.bedroht[nummer(s["id"])]
	if b.zahl == 0 || jetzt.Sub(b.wann) > bedrohtGilt {
		return false
	}
	wir := len(c.kampfschiffeBei(s["sector"]))
	if c.buch.spieler != nil && c.buch.spieler["sector"] == s["sector"] {
		wir++
	}
	return b.zahl >= 2*max(wir, 1)
}

// stehtBei: Mit BRAIN greifen die Kampfschiffe ein, sobald Feinde beim Spieler sind,
// nicht erst, wenn er getroffen wird. Was er eben selbst befohlen hat, gilt weiter.
func (c *Controller) stehtBei(ctx context.Context, tools []mcp.Tool, jetzt time.Time) {
	if c.buch.feinde == 0 {
		for id := range c.beistand {
			delete(c.beistand, id)
		}
		return
	}
	if _, da := FindeTool(tools, "order"); !da || !c.hatBrain || c.nurAufAnfrage || c.buch.spieler == nil || c.buch.spieler["id"] == nil || c.buch.spieler["docked_at"] != nil {
		return
	}
	var namen []string
	for _, s := range c.kampfschiffeBei(c.buch.spieler["sector"]) {
		id, stand := nummer(s["id"]), textFeld(s, "order")
		if c.beistand[id] || ctx.Err() != nil || jetzt.Sub(c.spielerWort[id]) < wortGilt || c.fliegtAuftrag(id) ||
			reSchutzText.MatchString(stand) || reImKampf.MatchString(stand) || reSchonWeg.MatchString(stand) || reInPflege.MatchString(stand) {
			continue
		}
		if c.beistand == nil {
			c.beistand = map[string]bool{}
		}
		c.beistand[id] = true
		if grund := c.eigenerBefehl(ctx, tools, map[string]any{"order": "protect", "ship": s["id"], "target": c.buch.spieler["id"]}); grund != "" {
			if reUnbewaffnet.MatchString(c.spielFehler) {
				if c.unbewaffnet == nil {
					c.unbewaffnet = map[string]bool{}
				}
				c.unbewaffnet[fmt.Sprint(s["id"])] = true
			}
			continue
		}
		c.merkeRueckkehr(s, stand, false)
		namen = append(namen, fmt.Sprint(s["name"]))
	}
	if len(namen) > 0 {
		c.melde(ctx, tools, c.t("Feinde bei dir. Ich greife ein: %s.", strings.Join(namen, ", ")))
	}
}

func (c *Controller) bedrohungsText(ev map[string]any) string {
	zahl, _ := ev["armed_enemies_within_40_km"].(float64)
	wer := textFeld(ev, "name")
	feind, _ := ev["nearest"].(map[string]any)
	von := textFeld(feind, "owner")
	if zahl < 1 || wer == "" {
		return ""
	}
	wo := textFeld(ev, "sector_name")
	if wo == "" {
		wo = c.t("unbekanntem Gebiet")
	}
	text := c.t("%d bewaffnete Feinde nahe %s in %s", int(zahl), wer, wo)
	if zahl == 1 {
		text = c.t("Ein bewaffneter Feind nahe %s in %s", wer, wo)
	}
	if von != "" {
		text += ", " + c.t("der nächste gehört zu %s", von)
	}
	if km, ok := ev["km"].(float64); ok {
		text += ", " + c.t("%d Kilometer entfernt", int(km+0.5))
	}
	return text + "."
}

// reagiertAufBedrohung bringt Arbeitsschiffe weg. true heisst: Das Ereignis war nur
// diese Warnung und ist erledigt.
func (c *Controller) reagiertAufBedrohung(ctx context.Context, tools []mcp.Tool, raw string, jetzt time.Time) bool {
	var doc struct {
		Events []map[string]any `json:"events"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return false
	}
	var texte []string
	for _, ev := range doc.Events {
		if textFeld(ev, "event") != "threat" {
			continue
		}
		s := c.gefuehrtesSchiff(nummer(ev["ship"]))
		text := c.bedrohungsText(ev)
		if s == nil || c.istEigenes(s) || text == "" {
			continue
		}
		id := nummer(s["id"])
		if c.bedroht == nil {
			c.bedroht, c.geflohen, c.bleibt = map[string]bedrohung{}, map[string]time.Time{}, map[string]time.Time{}
		}
		c.bedroht[id] = bedrohung{text, jetzt, int(feldZahl(ev["armed_enemies_within_40_km"]))}
		if r := c.rueckkehrer[id]; r != nil && r.abzug {
			r.fruehestens = jetzt.Add(fluchtDauer)
		}
		if c.nurAufAnfrage || ctx.Err() != nil {
			continue
		}
		flieht := c.arbeitsschiff(s) && s["docked_at"] == nil && !reSchonWeg.MatchString(textFeld(s, "order")) &&
			jetzt.Sub(c.geflohen[id]) > fluchtPause && jetzt.Sub(c.bleibt[id]) > rueckzugPause
		if flieht && c.eigenerBefehl(ctx, tools, map[string]any{"order": "retreat", "ship": s["id"]}) == "" {
			c.geflohen[id] = jetzt
			c.merkeRueckkehr(s, textFeld(s, "order"), true)
			if r := c.rueckkehrer[id]; r != nil {
				r.fruehestens = jetzt.Add(fluchtDauer)
			}
			texte = append(texte, text+" "+c.t("Ich bringe es in Sicherheit."))
			c.geschehen = geschehnis{text + " " + c.t("Darum habe ich es in Sicherheit gebracht."), jetzt}
			continue
		}
		if c.crew == nil || !c.schonGewarnt(textFeld(ev, "sector_name"), jetzt) {
			texte = append(texte, text)
		}
	}
	if len(texte) > 0 {
		c.melde(ctx, tools, strings.Join(texte, " "))
	}
	return nurBedrohung(raw)
}

func (c *Controller) schonGewarnt(sektor string, jetzt time.Time) bool {
	if c.crew.kurzVorher(crewFeinde+sektor, feindeGesagt, jetzt) {
		return true
	}
	c.crew.merke(crewFeinde+sektor, c.cfg.BegleiterName, jetzt)
	return false
}

// merkeVerluste haelt fest, was vor dem Verlust eines Schiffs war.
func (c *Controller) merkeVerluste(raw string, jetzt time.Time) {
	var doc struct {
		Events []map[string]any `json:"events"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return
	}
	for _, ev := range doc.Events {
		name := textFeld(ev, "name")
		if textFeld(ev, "event") != "ship_lost" || name == "" {
			continue
		}
		text := c.t("Wir haben %s verloren. Den Grund hat das Spiel nicht gemeldet.", name)
		if b := c.bedroht[nummer(ev["ship"])]; b.satz != "" && jetzt.Sub(b.wann) < bedrohtGilt {
			text = c.t("Wir haben %s verloren. Kurz vorher meldete das Spiel: %s", name, b.satz)
		}
		c.geschehen = geschehnis{text, jetzt}
	}
}

var (
	reNurWarum   = regexp.MustCompile(`(?i)^\W*(?:(?:und|aber|ja|hä|äh|and|but)\W+)?(?:warum|wieso|weshalb|weswegen|wie das|wie kam das|was ist (?:da |denn )?(?:passiert|los)|why|how come|what happened)(?:\W+(?:das|denn|jetzt|nun|auf einmal|ist das so|that|so)){0,3}\W*$`)
	reNurZeichen = regexp.MustCompile(`^\s*\?[?!\s]*$`)
)

// warumAntwort bezieht ein blankes „Warum?“ auf das, was gerade passiert ist.
func (c *Controller) warumAntwort(jetzt time.Time) string {
	nurZeichen := reNurZeichen.MatchString(c.frage)
	if !nurZeichen && !reNurWarum.MatchString(c.frage) {
		return ""
	}
	if c.geschehen.text != "" && jetzt.Sub(c.geschehen.wann) < geschehenGilt {
		return c.geschehen.text
	}
	c.mu.Lock()
	zuletzt, wann := c.letzterSpruch, c.letzterSpruchAm
	c.mu.Unlock()
	if nurZeichen && zuletzt != "" && jetzt.Sub(wann) < themaGilt {
		return c.t("Was genau meinst du? Zuletzt sagte ich: „%s“", KuerzeText(zuletzt, 200))
	}
	return ""
}

// nurVertippt: Aus einem einzelnen Buchstaben wird kein Befehl an die Flotte.
func nurVertippt(satz string) bool {
	zeichen := []rune{}
	for _, r := range satz {
		if unicode.IsDigit(r) || r == '?' {
			return false
		}
		if unicode.IsLetter(r) {
			zeichen = append(zeichen, r)
		}
	}
	return len(zeichen) == 1
}

// ---------- „Miner 12“ statt „Miner 1“ ----------

type nummernfrage struct {
	satz string
	wann time.Time
}

// fragtNachNummer: Gibt es die Nummer nicht, aber genau ein Schiff, das so heisst,
// fragt er nach diesem.
func (c *Controller) fragtNachNummer(jetzt time.Time) string {
	falsch := c.unbekannteNummer(c.frage)
	if falsch == "" {
		return ""
	}
	g := grundname(falsch)
	var gleiche []string
	for _, s := range c.gefuehrteListe() {
		if name := textFeld(s, "name"); grundname(name) == g {
			gleiche = append(gleiche, name)
		}
	}
	if len(gleiche) != 1 {
		return ""
	}
	re := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(falsch) + `\b`)
	if !re.MatchString(c.frage) {
		return ""
	}
	c.nummerOffen = &nummernfrage{re.ReplaceAllLiteralString(c.frage, gleiche[0]), jetzt}
	return c.t("%s gibt es bei uns nicht. Meinst du %s?", falsch, gleiche[0])
}

// loeseNummer setzt nach dem Ja den berichtigten Satz ein. nein heisst: lassen.
func (c *Controller) loeseNummer(jetzt time.Time) (nein bool) {
	n := c.nummerOffen
	c.nummerOffen = nil
	if n == nil || jetzt.Sub(n.wann) > nachfrageGilt {
		return false
	}
	if reNurNein.MatchString(c.frage) {
		return true
	}
	genannt := c.buch.beimNamen(c.frage)
	if reNurJa.MatchString(c.frage) || len(genannt) == 1 && !reBefehlswort.MatchString(c.frage) && len(inWorte(c.frage)) <= 3 {
		c.frage = n.satz
	}
	return false
}

// ---------- Voller Frachtraum ----------

// So nennt das Spiel einen Kauf oder Verkauf, den es gerade abwickelt.
var reVerkaufLaeuft = regexp.MustCompile(`(?i)^(?:handel|trade)\s*·`)

var reFrachtVoll = regexp.MustCompile(`(?i)(?:fracht|lade)raum (?:ist )?voll|(?:cargo )?hold (?:is )?full|cargo (?:is )?full`)

// reSchonVerplant: Die Ware ist an Bord, gehoert aber schon zu einem Verkauf.
var reSchonVerplant = regexp.MustCompile(`(?i)\bkeine?n? .*mehr (?:an bord|übrig)|\bno (?:more )?.*(?:left )?(?:aboard|on board)`)

// leertVolle verkauft erst die Ladung voller Schiffe und haengt die Arbeit an.
func (c *Controller) leertVolle(ctx context.Context, tools []mcp.Tool, g gruppe) (texte []string, rest []map[string]any) {
	for _, s := range g.schiffe {
		arbeit := g.befehl
		if arbeit == anDieArbeit {
			arbeit = c.buch.gewohnteArbeit(s)
		}
		if g.was != "" || arbeitAus(strings.ReplaceAll(arbeit, "_", "-")) == "" || !reFrachtVoll.MatchString(textFeld(s, "doing")) || ctx.Err() != nil {
			rest = append(rest, s)
			continue
		}
		verkauft, _ := c.verkaufeLadung(ctx, tools, s, "")
		if verkauft == "" {
			rest = append(rest, s)
			continue
		}
		text := c.t("%v war voll und %s.", s["name"], verkauft)
		if c.gibSpielBefehl(ctx, tools, map[string]any{"order": arbeit, "ship": s["id"], "after": true}) == "" {
			text += " " + c.t("Danach arbeitet es weiter.")
		}
		texte = append(texte, text)
	}
	return texte, rest
}

// ---------- Storyteller ----------

const auswahlLang = 80

// richteAuswahl: Das Spiel nimmt als Antworten nur kurze Texte, keine Objekte.
func richteAuswahl(v any) {
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			richteAuswahl(e)
		}
	case map[string]any:
		if liste, ok := x["choices"].([]any); ok {
			neu := make([]any, 0, len(liste))
			for _, e := range liste {
				text, _ := e.(string)
				if m, ok := e.(map[string]any); ok {
					text = textFeld(m, "text", "label", "title", "value")
				}
				if text = strings.TrimSpace(text); text == "" {
					continue
				}
				if r := []rune(text); len(r) > auswahlLang {
					text = strings.TrimSpace(string(r[:auswahlLang-1])) + "…"
				}
				if !slices.Contains(neu, any(text)) {
					neu = append(neu, text)
				}
			}
			x["choices"] = neu
		}
		for _, e := range x {
			richteAuswahl(e)
		}
	}
}
