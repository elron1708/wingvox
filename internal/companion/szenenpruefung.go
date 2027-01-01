package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"galaxyspar/internal/mcp"
)

// Was beim Nachspielen von Dans Runde vom 1.1. noch durchrutschte.

// absagegruende nennt je Aktion, warum das Spiel sie nicht ausgefuehrt hat.
func absagegruende(ergebnis string) string {
	var antwort struct {
		Results []struct {
			Do    string `json:"do"`
			Error string `json:"error"`
		} `json:"results"`
	}
	_ = json.Unmarshal([]byte(strings.TrimSpace(ergebnis)), &antwort)
	var gruende []string
	for i, r := range antwort.Results {
		if r.Error != "" {
			gruende = append(gruende, fmt.Sprintf("%d (%s): %s", i+1, r.Do, r.Error))
		}
	}
	return strings.Join(gruende, "\n")
}

// entschachtele: {"do":"mission","mission":{…}} statt der Felder neben do.
func entschachtele(a map[string]any) {
	art := strings.ToLower(textFeld(a, "do"))
	if innen, ok := a[art].(map[string]any); ok && slices.Contains(aktionsworte, art) {
		delete(a, art)
		for k, v := range innen {
			if a[k] == nil {
				a[k] = v
			}
		}
	}
}

// packeAus: Manche Modelle schicken steps, reward oder choices als Text, der JSON
// enthaelt. Ohne Auspacken griff keine einzige Pruefung, auch nicht die Frage,
// ob der Spieler den Auftrag will.
func packeAus(v any) any {
	switch x := v.(type) {
	case []any:
		for i := range x {
			x[i] = packeAus(x[i])
		}
	case map[string]any:
		for k, el := range x {
			switch k {
			case "text", "subject", "title", "answer", "to_yourself", "so_far", "say":
			default:
				x[k] = packeAus(el)
			}
		}
	case string:
		if s := strings.TrimSpace(x); strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[") {
			if neu := heileListe(s); neu != nil {
				if _, nochText := neu.(string); !nochText {
					return packeAus(neu)
				}
			}
		}
	}
	return v
}

// gilt sagt, ob der Spieler genau diesem Auftrag schon zugestimmt hat. Ein anderer
// braucht ein eigenes Ja.
func (b *missionsbuch) gilt(titel string, jetzt time.Time) bool {
	if b.zugesagt == "" || jetzt.Sub(b.zugesagtSeit) > angebotGilt {
		return false
	}
	if strings.EqualFold(b.zugesagt, titel) {
		return true
	}
	alt, neu, gleich := b.inhalt(b.zugesagt), b.inhalt(titel), 0
	for w := range neu {
		if alt[w] {
			gleich++
		}
	}
	return gleich > 0 && gleich*2 > min(len(alt), len(neu))
}

var schrittarten = []string{"goto", "dock", "destroy", "wait", "task"}

// formeSchritt: Viele Modelle schreiben einen Schritt wie eine Aktion, mit do und
// place. Das Spiel kennt nur {"goto": Ort}.
func formeSchritt(s map[string]any) {
	for _, k := range []string{"do", "type", "action", "kind", "step"} {
		art := strings.ToLower(textFeld(s, k))
		if art == "go_to" || art == "go" || art == "fly_to" || art == "travel" {
			art = "goto"
		}
		if !slices.Contains(schrittarten, art) || s[art] != nil {
			continue
		}
		delete(s, k)
		nimm := func(namen ...string) any {
			for _, n := range namen {
				if v := s[n]; v != nil {
					delete(s, n)
					return v
				}
			}
			return nil
		}
		switch art {
		case "goto", "dock":
			ort := nimm("place", "at", "to", "target", "where", "destination")
			if ort == nil {
				o := map[string]any{}
				for _, n := range []string{"sector", "station", "x", "y", "z"} {
					if v := nimm(n); v != nil {
						o[n] = v
					}
				}
				if len(o) > 0 {
					ort = o
				}
			}
			if ort != nil {
				s[art] = ort
			}
		case "destroy":
			d := map[string]any{}
			if m, ok := nimm("place", "at", "where").(map[string]any); ok {
				d = m
			}
			for _, n := range []string{"faction", "class", "count", "sector", "station", "ship"} {
				if v := nimm(n); v != nil {
					d[n] = v
				}
			}
			s[art] = d
		case "wait":
			if v := nimm("seconds", "time", "duration"); v != nil {
				s[art] = v
			}
		case "task":
			if v := nimm("text", "description", "objective"); v != nil {
				s[art] = v
			}
		}
		return
	}
}

// schonDort: Alle Schritte spielen dort, wo der Spieler gerade ist. Dann ist der
// Auftrag fertig, bevor er begonnen hat.
func (b *missionsbuch) schonDort(schritte []map[string]any) bool {
	orte := 0
	for _, s := range schritte {
		if s["destroy"] != nil {
			return false
		}
		o := schrittOrt(s)
		if o == nil {
			continue
		}
		orte++
		if n, ok := zahl(o["station"]); ok && o["station"] != nil {
			if b.dock == 0 || n != b.dock {
				return false
			}
		} else if n, ok := zahl(o["sector"]); !ok || b.hier == nil || n != *b.hier || o["x"] != nil {
			return false
		}
	}
	return orte > 0
}

func schrittOrt(s map[string]any) map[string]any {
	for _, k := range []string{"goto", "dock", "at"} {
		if m, ok := s[k].(map[string]any); ok {
			return m
		}
	}
	if n, ok := zahl(s["dock"]); ok && s["dock"] != nil {
		return map[string]any{"station": n}
	}
	return nil
}

// pruefeSchritte findet, woran das Spiel den Auftrag ablehnen wuerde: Sonst sagt
// der Spieler Ja, und es geschieht nichts.
func (c *Controller) pruefeSchritte(ctx context.Context, tools []mcp.Tool, a map[string]any) string {
	titel := textFeld(a, "title")
	if c.erz.missionen.schonDort(alsSchritte(a["steps"])) {
		return c.t("Der Auftrag „%s“ spielt nur dort, wo der Spieler gerade ist, und wäre sofort vorbei. Führe ihn an einen anderen Ort, oder lass dort Gegner erscheinen.", titel)
	}
	for _, s := range alsSchritte(a["steps"]) {
		if !slices.ContainsFunc(schrittarten, func(k string) bool { return s[k] != nil }) {
			return c.t("Ein Schritt im Auftrag „%s“ hat keine gültige Form. Erlaubt sind nur {\"goto\":{\"sector\":53}}, {\"dock\":411}, {\"destroy\":{\"faction\":…,\"class\":…,\"count\":2,\"sector\":53}}, {\"wait\":30} und {\"task\":\"…\"}.", titel)
		}
		for _, k := range []string{"goto", "dock", "destroy", "at"} {
			o, _ := s[k].(map[string]any) // „sector:Name“ versteht das Spiel selbst
			for _, art := range []string{"sector", "station"} {
				if name, unklar := o[art].(string); unklar && !strings.HasPrefix(name, "@") {
					return c.t("Der Auftrag „%s“ führt nach „%s“, das kennt das Spiel nicht. Nimm die Nummer des Ortes, see mit what: map nennt alle Sektoren.", titel, name)
				}
				if n, da := zahl(o[art]); da && o[art] != nil && !c.ortDa(ctx, tools, art, n) {
					return c.t("Der Auftrag „%s“ führt nach „%s“, das kennt das Spiel nicht. Nimm die Nummer des Ortes, see mit what: map nennt alle Sektoren.", titel, fmt.Sprintf("%s %v", art, n))
				}
			}
		}
		d, _ := s["destroy"].(map[string]any)
		klasse, seite := textFeld(d, "class"), textFeld(d, "faction")
		if klasse == "" || seite == "" {
			continue
		}
		liste := c.klassen(ctx, tools, seite)
		if len(liste) == 0 {
			continue
		}
		if i := slices.IndexFunc(liste, func(n string) bool { return strings.EqualFold(n, klasse) }); i >= 0 {
			d["class"] = liste[i]
			continue
		}
		return c.t("Der Auftrag „%s“ braucht Schiffe der Klasse „%s“, die gibt es bei %s nicht. Nimm eine davon: %s.", titel, klasse, seite, strings.Join(liste[:min(len(liste), 12)], ", "))
	}
	return ""
}

// ortDa fragt das Spiel nach einer Nummer, die auf keiner Karte stand. Modelle
// uebernehmen gern die Nummern aus den Beispielen der Anleitung. Im Zweifel: ja.
func (c *Controller) ortDa(ctx context.Context, tools []mcp.Tool, art string, n float64) bool {
	b := &c.erz.missionen
	for _, o := range b.orte {
		if bekannt, ok := zahl(o[art]); ok && o[art] != nil && bekannt == n {
			return true
		}
	}
	see, da := FindeTool(tools, "see")
	if !da {
		return true
	}
	res, err := c.host.CallTool(ctx, see.Name, map[string]any{"what": art, "id": fmt.Sprint(n)})
	if err != nil || res == nil {
		return true
	}
	var doc map[string]any
	if json.Unmarshal([]byte(strings.TrimSpace(res.Text())), &doc) != nil || doc["ok"] != false {
		return true
	}
	return false
}

// klassen fragt das Spiel einmal je Fraktion, welche Schiffe sie baut.
func (c *Controller) klassen(ctx context.Context, tools []mcp.Tool, seite string) []string {
	b := &c.erz.missionen
	if liste, da := b.klassen[seite]; da {
		return liste
	}
	see, da := FindeTool(tools, "see")
	if !da {
		return nil
	}
	res, err := c.host.CallTool(ctx, see.Name, map[string]any{"what": "hulls", "id": seite})
	if err != nil || res == nil || res.IsError {
		return nil
	}
	var doc struct {
		Hulls []string `json:"hulls"`
	}
	_ = json.Unmarshal([]byte(strings.TrimSpace(res.Text())), &doc)
	var liste []string
	for _, h := range doc.Hulls {
		name, _, _ := strings.Cut(h, ":")
		if name = strings.TrimSpace(name); name != "" {
			liste = append(liste, name)
		}
	}
	if b.klassen == nil {
		b.klassen = map[string][]string{}
	}
	b.klassen[seite] = liste
	return liste
}

// Die Faeden der Geschichte sind geheim. Eine Figur las trotzdem die
// Schluessel der offenen Threads vor.
var reFaden = regexp.MustCompile(`(?i)\b(?:offene\w*|open) threads?\b|\bthreads\b|\b[a-zäöüß]+(?:[-_][a-zäöüß]+)*_[a-zäöüß_]+\b`)

func (b *missionsbuch) merkeSchluessel(a map[string]any) {
	switch strings.ToLower(textFeld(a, "do")) {
	case "thread", "note", "scene":
		if k := strings.ToLower(textFeld(a, "key")); strings.ContainsAny(k, "-_") && !slices.Contains(b.schluessel, k) {
			b.schluessel = append(b.schluessel, k)
		}
	}
}

func (b *missionsbuch) verraet(text string) bool {
	low := strings.ToLower(text)
	return reFaden.MatchString(text) || slices.ContainsFunc(b.schluessel, func(k string) bool { return strings.Contains(low, k) })
}

// ohneVerrat streicht die Saetze, in denen die Figur aus dem Buch des Storytellers vorliest.
func (b *missionsbuch) ohneVerrat(text string) string {
	rest := ""
	for _, satz := range reSatz.FindAllString(text, -1) {
		if !b.verraet(satz) {
			rest += satz
		}
	}
	return strings.TrimSpace(rest)
}

// wiederholt: Denselben Text bekommt der Spieler nicht gleich noch einmal.
func (b *missionsbuch) wiederholt(text string, jetzt time.Time) bool {
	wann, da := b.gesagt[NormalisiereText(text)]
	return da && jetzt.Sub(wann) < meldungsPause
}

func (b *missionsbuch) merkeTexte(args map[string]any, ergebnis string, jetzt time.Time) {
	var doc struct {
		Results []map[string]any `json:"results"`
	}
	_ = json.Unmarshal([]byte(strings.TrimSpace(ergebnis)), &doc)
	for i, el := range alsListe(args["actions"]) {
		a, _ := el.(map[string]any)
		if a == nil || i >= len(doc.Results) || doc.Results[i]["ok"] != true {
			continue
		}
		b.merkeSchluessel(a)
		if do := strings.ToLower(textFeld(a, "do")); do == "call" || do == "message" {
			if b.gesagt == nil {
				b.gesagt = map[string]time.Time{}
			}
			b.gesagt[NormalisiereText(textFeld(a, "text"))] = jetzt
		}
	}
}
