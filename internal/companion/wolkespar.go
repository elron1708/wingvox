package companion

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// Sparen bei Cloud-Modellen, ohne dass dem Modell etwas fehlt:
//   - Was in einer Meldung doppelt steht, kommt nur einmal.
//   - Gleichartige Eintraege werden eine Tabelle, die Feldnamen stehen dann nur einmal da.
//   - Vergangene Meldungen verlieren ihre veraltete Lage; die neue steht in der naechsten.
//   - Der Verlauf waechst nur hinten. So erkennen die Dienste den Anfang wieder und
//     berechnen ihn guenstiger (Prompt-Cache).

const (
	wolkeTabelleAb    = 3
	wolkeBekannteLogs = 60
	wolkeBehalten     = 1500 // so lange Auskuenfte bleiben im Verlauf, fuer Rueckfragen
)

const wolkeLegende = "\n\nSo liest du die Daten des Spiels: led_ships sind die Schiffe, die du führst. " +
	"Listen stehen oft als Tabelle da: fields nennt die Spalten, jede Zeile in rows ist ein Eintrag, null heißt keine Angabe, " +
	"und was in same steht, gilt für alle Zeilen. In älteren Meldungen fehlt die Lage der Schiffe, es gilt immer die neueste.\n"

const wolkeLegendeEn = "\n\nHow to read the game's data: led_ships are the ships you lead. " +
	"Lists often come as a table: fields names the columns, every line in rows is one entry, null means not given, " +
	"and whatever is in same applies to every row. Older events leave out the state of the ships, the latest one always counts.\n"

// wolkenZusatz ergaenzt die Anleitung um die Lesehilfe und um den Satz, den das
// Spiel sonst an jede einzelne Meldung haengt.
func (c *Controller) wolkenZusatz() string {
	text := wolkeLegende
	if c.spracheJetzt() == "en" {
		text = wolkeLegendeEn
	}
	if c.wolkeDanach != "" {
		text += c.t("Das gilt für jede Meldung aus dem Spiel:") + " " + c.wolkeDanach + "\n"
	}
	return text
}

// wolkenEreignis gibt eine Meldung des Spiels weiter, ohne etwas doppelt zu sagen.
// kurz ist die Fassung fuer den Verlauf, sobald die Meldung beantwortet ist.
func (c *Controller) wolkenEreignis(raw string) (voll, kurz string) {
	var doc map[string]any
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil || doc == nil {
		c.wolkeEben = raw
		return raw, raw
	}
	delete(doc, "ok")
	if danach := textFeld(doc, "then"); danach != "" {
		if c.wolkeDanach == "" {
			c.wolkeDanach = danach
		}
		if danach == c.wolkeDanach {
			delete(doc, "then")
		}
	}
	if log, da := doc["log"].([]any); da && len(log) == 0 {
		delete(doc, "log")
	}
	schiff, _ := doc["player_ship"].(map[string]any)
	for _, e := range alsListe(doc["events"]) {
		ev, ok := e.(map[string]any)
		if !ok {
			continue
		}
		if eigene, da := ev["your_ships"]; da && reflect.DeepEqual(eigene, doc["led_ships"]) {
			delete(ev, "your_ships")
		}
		c.nurNeueLogzeilen(ev)
		if p, da := ev["player"].(map[string]any); da && schiff != nil && p["ship"] != nil && p["ship"] == schiff["id"] {
			for k, v := range schiff {
				if k == "id" || p[k] == nil {
					continue
				}
				if k == "x" || k == "y" || k == "z" || reflect.DeepEqual(p[k], v) {
					delete(schiff, k)
				}
			}
		}
	}
	voll = wolkenJSON(doc)
	for _, k := range []string{"led_ships", "player_ship", "moment", "the_player_talks", "companions_here"} {
		delete(doc, k)
	}
	for _, e := range alsListe(doc["events"]) {
		if ev, ok := e.(map[string]any); ok && textFeld(ev, "event") == "situation" {
			delete(ev, "your_ships")
			delete(ev, "mission_boards_in_reach") // liefert missions jederzeit neu
		}
	}
	c.wolkeEben = wolkenJSON(doc)
	for _, e := range alsListe(doc["events"]) {
		ev, ok := e.(map[string]any)
		if !ok {
			continue
		}
		// note sagt, was jetzt zu tun ist, players_honor steht in der naechsten Meldung neu.
		// Das Logbuch bleibt: Die naechste Meldung bringt nur noch neue Zeilen.
		weg := []string{"note", "players_honor"}
		if textFeld(ev, "event") == "situation" {
			weg = append(weg, "missions")
		}
		for _, k := range weg {
			delete(ev, k)
		}
		if wer, da := ev["who"].(map[string]any); da {
			ev["who"] = wer["name"]
		}
	}
	return voll, wolkenJSON(doc)
}

// nurNeueLogzeilen: Das Logbuch der letzten Minuten haengt an jeder Meldung. Zeilen
// aus der vorigen Meldung kennt das Modell schon, mehrfache werden gezaehlt.
func (c *Controller) nurNeueLogzeilen(ev map[string]any) {
	zeilen := alsListe(ev["their_logbook_lately"])
	if len(zeilen) == 0 {
		return
	}
	anzahl := map[string]int{}
	var neu []string
	for _, z := range zeilen {
		s, ok := z.(string)
		if !ok {
			return
		}
		if anzahl[s]++; anzahl[s] == 1 && !slices.Contains(c.wolkeLog, s) {
			neu = append(neu, s)
		}
	}
	c.wolkeLog = append(c.wolkeLog, neu...)
	c.wolkeLog = slices.Clone(c.wolkeLog[max(0, len(c.wolkeLog)-wolkeBekannteLogs):])
	if len(neu) == 0 {
		delete(ev, "their_logbook_lately")
		return
	}
	liste := make([]any, len(neu))
	for i, s := range neu {
		if liste[i] = s; anzahl[s] > 1 {
			liste[i] = fmt.Sprintf("%s (%dx)", s, anzahl[s])
		}
	}
	ev["their_logbook_lately"] = liste
}

// wolkenJSON schreibt Daten knapp auf: ohne Leeres, gleichartige Listen als Tabelle.
func wolkenJSON(v any) string {
	return kurzJSON(alsTabellen(ohneLeeres(v)))
}

func kurzJSON(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false) // aus „&“ wuerden sonst sechs Zeichen
	if enc.Encode(v) != nil {
		return ""
	}
	return strings.TrimSpace(b.String())
}

func alsTabellen(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			if f, ok := e.(float64); ok && (k == "x" || k == "y" || k == "z") {
				x[k] = math.Round(f*10) / 10
				continue
			}
			x[k] = alsTabellen(e)
		}
	case []any:
		for i := range x {
			x[i] = alsTabellen(x[i])
		}
		x = ohneWiederholung(x)
		v = x
		if t := tabelle(x); t != nil && len(kurzJSON(t)) < len(kurzJSON(x)) {
			return t
		}
	}
	return v
}

// tabelle ist nil, wenn die Liste nicht aus lauter Eintraegen mit Feldern besteht.
func tabelle(liste []any) map[string]any {
	if len(liste) < wolkeTabelleAb {
		return nil
	}
	da := map[string]int{}
	gleich := map[string]any{}
	for _, e := range liste {
		m, ok := e.(map[string]any)
		if !ok {
			return nil
		}
		for k, v := range m {
			if da[k]++; da[k] == 1 {
				gleich[k] = v
			} else if !reflect.DeepEqual(gleich[k], v) {
				delete(gleich, k)
			}
		}
	}
	var spalten []string
	for k, n := range da {
		if _, immer := gleich[k]; immer && n == len(liste) {
			continue
		}
		delete(gleich, k)
		spalten = append(spalten, k)
	}
	sort.Strings(spalten)
	zeilen := make([]any, len(liste))
	for i, e := range liste {
		zeile := make([]any, len(spalten))
		for j, k := range spalten {
			zeile[j] = e.(map[string]any)[k]
		}
		zeilen[i] = zeile
	}
	t := map[string]any{"fields": spalten, "rows": zeilen}
	if len(gleich) > 0 {
		t["same"] = gleich
	}
	return t
}

const veraltet = "(alte Auskunft, nicht mehr aktuell; bei Bedarf neu abfragen)"

// wolkenRueckblick legt die beantwortete Meldung in ihrer kurzen Fassung ab. Danach
// aendert sich an ihr nichts mehr.
func wolkenRueckblick(history []provider.Message, nachricht, kurz string) []provider.Message {
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == "tool" && len(history[i].Content) > wolkeBehalten {
			// Ein halbes JSON von vorhin nuetzt nichts und verfuehrt zu alten Zahlen.
			history[i].Content = veraltet
		}
		if history[i].Role == "user" && history[i].Content == nachricht {
			history[i].Content = kurz
			break
		}
	}
	return history
}

// ohneLeereRunden laesst Runden weg, in denen der Begleiter weder sprach noch
// handelte, etwa „Autohändler 2 ist jetzt in Merialis“. Sonst verdraengen sie das,
// was der Spieler gesagt hat. Die letzte Runde ist die laufende und bleibt.
func ohneLeereRunden(history []provider.Message) []provider.Message {
	var out []provider.Message
	for i := 0; i < len(history); {
		ende, getan := i+1, false
		for ende < len(history) && history[ende].Role != "user" {
			for _, tc := range history[ende].ToolCalls {
				getan = getan || !strings.EqualFold(tc.Name, "wait")
			}
			ende++
		}
		if getan || ende == len(history) {
			out = append(out, history[i:ende]...)
		}
		i = ende
	}
	return out
}

// rePlan: Seit Spiel 1.1.0 plant der Storyteller ein Kapitel vor der ersten Szene.
// Der Plan steht nur in seinem eigenen Aufruf und fiele sonst mit dem Verlauf weg.
var rePlan = regexp.MustCompile(`(?i)"(?:do|action)"\s*:\s*"[^"]*(?:plan|chapter)|"(?:plan|chapter)\w*"\s*:`)

func planDarin(m provider.Message) bool {
	return slices.ContainsFunc(m.ToolCalls, func(tc provider.ToolCall) bool {
		return strings.EqualFold(tc.Name, "act") && rePlan.MatchString(tc.Arguments)
	})
}

const wolkeFrueher = 12 // so viele aeltere Saetze des Spielers bleiben als Stichzeile

// kuerzeGespraech behaelt das Ende des Verlaufs. Was der Spieler davor gesagt hat und
// was er zur Antwort bekam, steht danach in je einer Zeile vor der ersten Meldung:
// „Den fassen wir erst an, wenn ich es sage“ gilt auch eine Stunde spaeter noch.
func (c *Controller) kuerzeGespraech(history []provider.Message, n int) []provider.Message {
	voll := ohneLeereRunden(history)
	return c.mitFrueherem(voll, letzteNachrichten(voll, n))
}

// mitFrueherem stellt die Stichzeilen aus dem weggefallenen Teil vor den Rest.
func (c *Controller) mitFrueherem(voll, rest []provider.Message) []provider.Message {
	if len(rest) == len(voll) {
		return rest
	}
	for _, m := range voll[:len(voll)-len(rest)] {
		switch m.Role {
		case "user":
			c.wolkeZuletzt = ""
			for _, zeile := range strings.Split(m.Content, "\n") {
				if satz := c.spielerText(zeile); satz != "" {
					c.wolkeZuletzt = satz
				}
			}
			if c.wolkeZuletzt != "" {
				c.wolkeFrueher = append(c.wolkeFrueher, c.t("Spieler: %s", KuerzeText(c.wolkeZuletzt, 200)))
			}
		case "assistant":
			for _, tc := range m.ToolCalls {
				if rePlan.MatchString(tc.Arguments) && strings.EqualFold(tc.Name, "act") {
					c.wolkePlan = tc.Arguments
				}
				if gesagt := sayRohtext(tc.Arguments); c.wolkeZuletzt != "" && strings.EqualFold(tc.Name, "say") && gesagt != "" {
					c.wolkeFrueher[len(c.wolkeFrueher)-1] += " / " + c.t("Du: %s", KuerzeText(gesagt, 200))
				}
			}
		}
	}
	c.wolkeFrueher = slices.Clone(c.wolkeFrueher[max(0, len(c.wolkeFrueher)-wolkeFrueher):])
	if c.wolkePlan != "" && len(rest) > 1 && !slices.ContainsFunc(rest, planDarin) {
		rest[0].Content = c.t("Dein letzter Plan für die Geschichte:") + "\n" + c.wolkePlan + "\n\n" + rest[0].Content
	}
	if len(c.wolkeFrueher) > 0 && len(rest) > 1 {
		rest[0].Content = c.t("Früher im Gespräch gesagt:") + "\n" + strings.Join(c.wolkeFrueher, "\n") + "\n\n" + rest[0].Content
	}
	return rest
}

// letzteNachrichten behaelt das Ende des Gespraechs, jede Nachricht ungekuerzt.
// Es beginnt immer mit einer Meldung, nie mitten in einem Werkzeugaufruf.
func letzteNachrichten(history []provider.Message, n int) []provider.Message {
	start := max(len(history)-n, 0)
	for start > 0 && history[start].Role != "user" {
		start--
	}
	return slices.Clone(history[start:])
}

// nichtsZuTun: Das Spiel meldet selbst, dass sich nichts geaendert hat und kein
// Wort noetig ist. Ohne BRAIN handelt der Begleiter auch nicht von allein; dann
// kommt diese Lage mit der naechsten Meldung mit, statt eine Anfrage zu kosten.
func (c *Controller) nichtsZuTun(raw string) bool {
	return c.spart() && !c.hatBrain && c.klasse == klasseLage && strings.Contains(raw, "only if you have a reason to")
}

// ohneSitzwechsel: Den Begleiter uebernimmt und verlaesst Wingvox selbst.
func ohneSitzwechsel(tools []mcp.Tool) []mcp.Tool {
	return slices.DeleteFunc(slices.Clone(tools), func(t mcp.Tool) bool { return t.Name == "pilots" || t.Name == "release_pilot" })
}

// neueZeilen laesst weg, was in der Anleitung schon woertlich steht.
func neueZeilen(text, anleitung string) string {
	bekannt := strings.Split(anleitung, "\n")
	return strings.Join(slices.DeleteFunc(strings.Split(text, "\n"), func(z string) bool { return slices.Contains(bekannt, z) }), "\n")
}

// ohneWiederholung: Neunmal derselbe Eintrag hintereinander wird „… (9x)“.
func ohneWiederholung(liste []any) []any {
	out := make([]any, 0, len(liste))
	for i := 0; i < len(liste); {
		text, ok := liste[i].(string)
		n := 1
		for ok && i+n < len(liste) && liste[i+n] == text {
			n++
		}
		if n > 1 {
			out = append(out, fmt.Sprintf("%s (%dx)", text, n))
		} else {
			out = append(out, liste[i])
		}
		i += n
	}
	return out
}

// wolkenWerkzeuge beschreibt die Werkzeuge vollstaendig, nur ohne das Feld pilot:
// Jede Verbindung gehoert genau einem Begleiter, das Spiel weiss, wer spricht.
func wolkenWerkzeuge(tools []mcp.Tool) []provider.ToolDef {
	out := AlsProviderToolsMit(tools, math.MaxInt)
	for i := range out {
		var schema map[string]any
		if json.Unmarshal(out[i].Schema, &schema) != nil {
			continue
		}
		felder, _ := schema["properties"].(map[string]any)
		pflicht := alsListe(schema["required"])
		if !slices.Contains(pflicht, any("pilot")) {
			delete(felder, "pilot")
		}
		if len(pflicht) == 0 {
			delete(schema, "required")
		}
		if schema["additionalProperties"] == false {
			delete(schema, "additionalProperties")
		}
		out[i].Schema = json.RawMessage(kurzJSON(schema))
	}
	return out
}

// wolkenRegeln sagt in wenigen Saetzen, was nicht schon in der Anleitung des Spiels steht.
func wolkenRegeln(sprache string, look bool) string {
	if sprache == "en" {
		text := "You are a companion in the game GALAXY UNWRITTEN. The game's briefing below says who you are and how you act, follow it.\n" +
			"- The player hears only what you send with say (1 to 600 characters, plain natural English). Text without say stays unheard.\n" +
			"- When your remark is made, stop. No offer to help at the end, and vary your wording.\n" +
			"- Your seat is already taken. Call tools only when you need them. Put say, order and at the end wait into one answer; wait ends your turn.\n" +
			"- Not sure? Look it up with nachschlagen (the game's handbook) or a tool. Never invent rules, features or numbers.\n" +
			"- Talk about the game only. Decline programming, files and app settings briefly and kindly.\n"
		if look {
			text += "- look shows you the player's screen.\n"
		}
		return text
	}
	text := "Du bist ein Begleiter im Spiel GALAXY UNWRITTEN. Wer du bist und wie du handelst, steht unten in der Anleitung des Spiels, folge ihr.\n" +
		"- Der Spieler hört nur, was du mit say sendest (1 bis 600 Zeichen, natürliches Deutsch). Text ohne say hört niemand.\n" +
		"- Duze ihn, wenn dein Charakter nichts anderes will.\n" +
		"- Ist dein Satz gesagt, hör auf: kein Hilfsangebot am Ende, und wechsle die Worte.\n" +
		"- Deinen Platz hat Wingvox schon übernommen. Rufe Werkzeuge nur auf, wenn du sie brauchst. Setze say, order und am Ende wait in eine Antwort; wait beendet deine Runde.\n" +
		"- Nicht sicher? Sieh mit nachschlagen (Handbuch des Spiels) oder einem Werkzeug nach. Erfinde keine Regeln, Funktionen oder Zahlen.\n" +
		"- Sprich nur über das Spiel. Programmieren, Dateien und Einstellungen lehnst du kurz und freundlich ab.\n"
	if look {
		text += "- look zeigt dir den Bildschirm des Spielers.\n"
	}
	return text
}
