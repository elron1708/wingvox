package companion

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// In Dans Runde vom 1.1. sagte eine Figur „Ich habe den Wegpunkt für Sie
// gesetzt“, und nichts geschah: Das Modell rief goto auf, das es nur als Schritt
// eines Auftrags gibt. Den Weg auf dem Bildschirm zeigt die Aktion guide.

var (
	wegworte = []string{"goto", "go_to", "waypoint", "set_waypoint", "set_course", "course", "navigate", "autopilot", "destination", "set_destination"}

	reWegVersprochen = regexp.MustCompile(`(?i)(?:wegpunkt|zielpunkt|kurs|route|koordinaten|ziel|markierung)\b[^.!?]{0,60}(?:gesetzt|eingetragen|eingegeben|einprogrammiert|markiert|übertragen|übermittelt|gesendet|hinterlegt|geschickt)|(?:trage?|setze?|markiere?|schicke?|sende|übertrage?|übermittle?)\b[^.!?]{0,40}\b(?:wegpunkt|ziel|kurs|route|koordinaten)\b|(?:waypoint|course|destination|route|coordinates)\b[^.!?]{0,40}\b(?:set|marked|entered|uploaded|sent|plotted)\b|\b(?:set|mark(?:ed)?|sent|sending|upload(?:ed|ing)?|plotted)\b[^.!?]{0,30}\b(?:waypoint|destination|course|coordinates|route)\b`)
	reWegAbgelehnt   = regexp.MustCompile(`(?i)\b(?:kein(?:en|e)?|nicht|no|not|cannot|can't)\b`)
)

// geschichtsziel: wohin der laufende Auftrag der Geschichte gerade fuehrt.
type geschichtsziel struct {
	titel   string
	orte    []map[string]any // je Schritt, nil ohne Ort
	schritt int
}

func (z *geschichtsziel) ort() map[string]any {
	for i := z.schritt; i < len(z.orte); i++ {
		if z.orte[i] != nil {
			return kopie(z.orte[i])
		}
	}
	return nil
}

// merkeZiel haelt fest, was das Spiel von einer Szene angenommen hat.
func (b *missionsbuch) merkeZiel(args map[string]any, ergebnis string) {
	b.merkeTexte(args, ergebnis, time.Now())
	var doc struct {
		OK      *bool            `json:"ok"`
		Results []map[string]any `json:"results"`
	}
	_ = json.Unmarshal([]byte(strings.TrimSpace(ergebnis)), &doc)
	if doc.OK == nil || !*doc.OK {
		return
	}
	for i, el := range alsListe(args["actions"]) {
		a, _ := el.(map[string]any)
		if a == nil || !neueMission(a) || i < len(doc.Results) && doc.Results[i]["ok"] == false {
			continue
		}
		b.ziel = geschichtsziel{titel: textFeld(a, "title"), orte: zielorte(a)}
	}
}

func zielorte(a map[string]any) (orte []map[string]any) {
	for _, s := range alsSchritte(a["steps"]) {
		var o map[string]any
		for _, k := range []string{"goto", "dock", "destroy", "at"} {
			if m, _ := s[k].(map[string]any); o == nil && m != nil {
				o = nurOrt(m)
			}
		}
		orte = append(orte, o)
	}
	return
}

func nurOrt(m map[string]any) map[string]any {
	if m["station"] != nil {
		return map[string]any{"station": m["station"]}
	}
	if m["sector"] != nil {
		o := map[string]any{"sector": m["sector"]}
		for _, k := range []string{"x", "y", "z"} {
			if m[k] != nil {
				o[k] = m[k]
			}
		}
		return o
	}
	return nil
}

// merkeZielstand folgt den Schritten und vergisst das Ziel am Ende.
func (b *missionsbuch) merkeZielstand(ev map[string]any) {
	typ := textFeld(ev, "event")
	switch {
	case typ == "mission_needed":
		b.ziel = geschichtsziel{}
	case !eigeneMission(ev):
	case typ == "mission_step":
		if n, ok := zahl(ev["next"]); ok && n >= 1 {
			b.ziel.schritt = int(n) - 1
		} else if n, ok := zahl(ev["step"]); ok {
			b.ziel.schritt = int(n)
		}
	case strings.Contains(typ, "complet"), strings.Contains(typ, "fail"), strings.Contains(typ, "over"):
		if titel := textFeld(ev, "title"); titel == "" || strings.EqualFold(titel, b.ziel.titel) {
			b.ziel = geschichtsziel{}
		}
	}
}

// alsWegweiser macht aus einem goto als Aktion ein guide. Ohne Ort gilt das Ziel
// des laufenden Auftrags. ok ist falsch, wenn es nirgends einen Ort gibt.
func (b *missionsbuch) alsWegweiser(a map[string]any) (neu map[string]any, ok bool) {
	var o map[string]any
	for _, k := range []string{"goto", "place", "to", "target", "at", "where", "destination"} {
		if m, _ := b.ort(a[k]).(map[string]any); o == nil && m != nil {
			o = nurOrt(m)
		}
	}
	if o == nil {
		if m, _ := b.ort(kopie(a)).(map[string]any); m != nil {
			o = nurOrt(m)
		}
	}
	if o == nil {
		o = b.ziel.ort()
	}
	if o == nil {
		return nil, false
	}
	return wegweiser(o, textFeld(a, "label")), true
}

func wegweiser(o map[string]any, name string) map[string]any {
	if o["station"] == nil {
		for _, k := range []string{"x", "y", "z"} { // das Spiel nennt alle drei
			if o[k] == nil {
				o[k] = float64(0)
			}
		}
	}
	a := map[string]any{"do": "guide", "place": o}
	if name != "" {
		a["label"] = name
	}
	return a
}

// haelteWegwort ergaenzt den Wegweiser, den eine Figur verspricht.
func (c *Controller) haelteWegwort(aktionen []any) []any {
	b := &c.erz.missionen
	versprochen, text := false, ""
	for _, el := range aktionen {
		a, _ := el.(map[string]any)
		switch strings.ToLower(textFeld(a, "do")) {
		case "guide", "mission":
			return aktionen
		case "call", "message":
			for _, satz := range regexp.MustCompile(`[.!?]+\s`).Split(textFeld(a, "text"), -1) {
				if reWegVersprochen.MatchString(satz) && !reWegAbgelehnt.MatchString(satz) {
					versprochen = true
				}
			}
			text += " " + textFeld(a, "text")
		}
	}
	if !versprochen {
		return aktionen
	}
	o := b.ziel.ort()
	if o == nil {
		o = b.ortImText(text)
	}
	if o == nil {
		return aktionen
	}
	c.protokoll("info", c.t("Eine Figur verspricht ein Ziel, Wingvox trägt es ein: %s", ortsText(o)))
	b.bemerkt = append(b.bemerkt, c.t("Wingvox hat den versprochenen Weg mit guide eingetragen."))
	return append(slices.Clone(aktionen), wegweiser(o, b.ziel.titel))
}

func ortsText(o map[string]any) string {
	for _, k := range []string{"station", "sector"} {
		if o[k] != nil {
			return k + " " + fmt.Sprint(o[k])
		}
	}
	return ""
}

// mindestfrist: Mit 600 Sekunden liefen zwei Auftraege ab, bevor Dan dort war.
const mindestfrist = 1200

// richteWerte berichtigt Angaben, an denen das Spiel einen Auftrag ablehnt.
func richteWerte(a map[string]any) {
	if g := textFeld(a, "giver"); reAmtsperson.MatchString(g) { // giver ist eine Fraktion, keine Person
		if textFeld(a, "person") == "" {
			a["person"] = g
		}
		delete(a, "giver")
	}
	switch strings.ToLower(textFeld(a, "difficulty")) {
	case "medium", "mittel", "moderate":
		a["difficulty"] = "normal"
	case "leicht":
		a["difficulty"] = "easy"
	case "schwer", "difficult":
		a["difficulty"] = "hard"
	}
	if s := textFeld(a, "as"); s != "" {
		if s = strings.TrimLeft(s, "@"); s == "" || strings.EqualFold(s, "storyteller") {
			delete(a, "as")
		} else {
			a["as"] = s
		}
	}
	if n, ok := zahl(a["time"]); ok && n > 0 && n < mindestfrist {
		for _, o := range zielorte(a) {
			if o != nil {
				a["time"] = float64(mindestfrist)
				break
			}
		}
	}
}

// heileListe schliesst vergessene Klammern: „[{…}“ liest das Spiel als leer.
func heileListe(s string) any {
	s = strings.TrimSpace(s)
	for _, ende := range []string{"", "]", "}]"} {
		var v any
		if json.Unmarshal([]byte(s+ende), &v) == nil {
			return v
		}
	}
	return s
}

// reHilfeVersprochen: Die Flugleitung schickte „zwei Caldera-Jäger“, die es nie gab.
var reHilfeVersprochen = regexp.MustCompile(`(?i)(?:ich|wir)\s+(?:schicke?n?|entsende?n?|sende?n?)\b[^.!?]{0,50}(?:verstärkung|jäger|schiffe?|geschwader|patrouille|eskorte|geleitschutz|hilfe|unterstützung)|(?:verstärkung|jäger|geschwader|patrouille|eskorte)\b[^.!?]{0,40}(?:unterwegs|auf dem weg|begleite[nt]|trifft|treffen)|(?:ich|wir)\s+(?:schicke?n?|sende?n?)\s+(?:(?:dir|euch|ihnen)\s+)?(?:sie|welche|jemanden)\b[^.!?]{0,20}[.!]|\bsie (?:sind|kommen)\b[^.!?]{0,20}auf dem weg zu (?:dir|euch|ihnen)|(?:i am|i'm|we are|we're|i'll|we'll|i|we)\s+(?:send(?:ing)?|dispatch(?:ing)?)\b[^.!?]{0,50}(?:reinforcements?|fighters?|ships?|wing|patrol|escort|help|support|backup)|(?:reinforcements?|fighters|backup|escort)\b[^.!?]{0,40}(?:on (?:the|their|its) way|en route|inbound)`)

func versprichtSchiffe(aktionen []any) (ja bool) {
	for _, el := range aktionen {
		a, _ := el.(map[string]any)
		switch strings.ToLower(textFeld(a, "do")) {
		case "spawn", "order":
			return false
		case "call", "message":
			ja = ja || reHilfeVersprochen.MatchString(textFeld(a, "text"))
		}
	}
	return ja
}

// spieltBegleiter nennt den Begleiter, in dessen Rolle der Storyteller sprechen
// will. In Dans Runde schrieb er als Nova, obwohl Nova selbst dabei war.
func (c *Controller) spieltBegleiter(a map[string]any) string {
	felder := []string{"person", "from"}
	switch strings.ToLower(textFeld(a, "do")) {
	case "call", "message":
	case "person":
		felder = []string{"name"}
	default:
		return ""
	}
	for _, k := range felder {
		if wer := textFeld(a, k); wer != "" && !IstStorytellerName(wer) && c.istKollege(wer) {
			return wer
		}
	}
	return ""
}

var reMissionsdrang = regexp.MustCompile(`give the next now \(mission\), with steps the game can check`)

// ohneMissionsdrang: Das Spiel verlangt sofort den naechsten Auftrag, auch
// waehrend der Pause. Dann versuchte es das Modell immer wieder vergeblich.
func (c *Controller) ohneMissionsdrang(nachricht string, jetzt time.Time) string {
	rest := c.erz.missionen.takt.wartet(jetzt)
	if rest <= 0 {
		return nachricht
	}
	return reMissionsdrang.ReplaceAllString(nachricht, fmt.Sprintf("but not now: the player wants a pause, no mission for the next %d minutes, go on with the story without one", int(rest/time.Minute)+1))
}

var reSatz = regexp.MustCompile(`[^.!?]+[.!?]*\s*`)

// ohneHilfsversprechen streicht Saetze, die niemand haelt. Bleibt nichts uebrig,
// entfaellt der ganze Funkspruch.
func ohneHilfsversprechen(aktionen []any) []any {
	out := make([]any, 0, len(aktionen))
	for _, el := range aktionen {
		a, _ := el.(map[string]any)
		if do := strings.ToLower(textFeld(a, "do")); (do == "call" || do == "message") && reHilfeVersprochen.MatchString(textFeld(a, "text")) {
			rest := ""
			for _, satz := range reSatz.FindAllString(textFeld(a, "text"), -1) {
				if !reHilfeVersprochen.MatchString(satz) {
					rest += satz
				}
			}
			if rest = strings.TrimSpace(rest); rest == "" {
				continue
			}
			a = kopie(a)
			a["text"] = rest
		}
		out = append(out, a)
	}
	return out
}

// Ungefragte Anrufe laesst der Spieler nur alle paar Minuten zu. Das Spiel raet
// selbst zu einer Nachricht, das Modell rief trotzdem immer wieder an.
var reAnrufpause = regexp.MustCompile(`calls out of the blue only so often.*?may come in (\d+) seconds`)

func (c *Controller) alsNachricht(a map[string]any) map[string]any {
	if strings.ToLower(textFeld(a, "do")) != "call" || textFeld(a, "text") == "" || a["put_through_by"] != nil || a["holds_fire"] != nil {
		return a
	}
	n := map[string]any{"do": "message"}
	for _, k := range []string{"text", "choices", "open", "seconds", "person", "from"} {
		if a[k] != nil {
			n[k] = a[k]
		}
	}
	if f := c.erz.findeFigur(textFeld(a, "person")); f != nil && f.name != "" && n["from"] == nil {
		n["from"] = f.name
	}
	return n
}
