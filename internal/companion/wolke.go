package companion

import (
	"encoding/json"
	"math"
	"strings"
)

// Ein Cloud-Modell spielt so, wie das Spiel es vorsieht: Es liest die ganze
// Anleitung, bekommt die Antworten des Spiels ungekuerzt und spricht selbst.
// Gespart wird nur, was nichts aussagt: Leeres, Selbstverstaendliches,
// Wiederholtes und das, was laengst vorbei ist (siehe TrimHistory).

// Laenge einer Antwort in Token. Der Storyteller schreibt mehrere Szenen auf einmal.
const (
	wolkeAntwort = 1500
	wolkeSzenen  = 4000
)

// ergebnisFuersModell gibt eine Antwort des Spiels weiter.
func (c *Controller) ergebnisFuersModell(text string) string {
	if c.istLokal() {
		return SaubereToolErgebnis(text, ToolErgebnisMaxZeichen)
	}
	if c.ungekuerzt() {
		return text
	}
	return schlankesJSON(text)
}

// schlankesJSON laesst Einrueckungen, leere Felder und Nachkommastellen weg und
// schreibt gleichartige Eintraege als Tabelle.
func schlankesJSON(raw string) string {
	t := strings.TrimSpace(raw)
	var v any
	if !strings.HasPrefix(t, "{") && !strings.HasPrefix(t, "[") || json.Unmarshal([]byte(t), &v) != nil {
		return t
	}
	return wolkenJSON(v)
}

func ohneLeeres(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			if s, ok := e.(string); e == nil || ok && s == "" {
				delete(x, k)
				continue
			}
			x[k] = ohneLeeres(e)
		}
	case []any:
		for i := range x {
			x[i] = ohneLeeres(x[i])
		}
	case float64:
		if x != math.Trunc(x) {
			return math.Round(x*100) / 100
		}
	}
	return v
}

// wolkenBriefing ist die Anleitung aus take_pilot ohne das, was sowieso mit jedem
// Ereignis kommt oder nur Programme betrifft. Nichts daraus wird abgeschnitten.
func wolkenBriefing(raw string) string { return anleitung(raw, wolkenJSON) }

// anleitung schreibt mit alsText auf, was kein einfacher Satz ist.
func anleitung(raw string, alsText func(any) string) string {
	var doc map[string]any
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil || doc == nil {
		return ""
	}
	befehle := alsListe(doc["orders"])
	if len(befehle) == 0 && textFeld(doc, "how_to_tell", "how_to_talk", "how_to_think", "personality") == "" {
		return ""
	}
	if l := alsListe(doc["chat_so_far"]); len(l) == 0 {
		delete(doc, "chat_so_far")
	}
	for _, k := range []string{"ok", "then", "state", "situation", "idle_disconnect_seconds", "listening", "mode"} {
		delete(doc, k)
	}
	var b strings.Builder
	teil := func(schluessel, titel string) {
		v, da := doc[schluessel]
		delete(doc, schluessel)
		if !da || v == nil || v == "" {
			return
		}
		s, ok := v.(string)
		if !ok {
			s = alsText(v)
		}
		b.WriteString(titel + ": " + strings.TrimSpace(s) + "\n")
	}
	// Was nur diesen Begleiter ausmacht, steht hinten. Bis dahin ist die Anleitung
	// bei der ganzen Crew gleich, und die Dienste berechnen sie guenstiger.
	teil("how_to_answer", "ANTWORTEN")
	teil("limits", "GRENZEN")
	teil("how_to_think", "BRAIN")
	teil("how_to_help", "HELFER-REGELN")
	teil("how_to_tell", "STORYTELLER-ANWEISUNG")
	teil("how_to_act", "SO RUFST DU act AUF")
	// Eine Zeile je Befehl statt immer wieder derselben Feldnamen.
	for _, liste := range []struct{ schluessel, wort, titel string }{
		{"orders", "order", "BEFEHLE (order)"}, {"actions", "do", "ERLAUBTE AKTIONEN (act)"}, {"conditions_of_a_scene", "when", "BEDINGUNGEN EINER SZENE"},
	} {
		zeilen := alsListe(doc[liste.schluessel])
		if len(zeilen) == 0 {
			continue
		}
		delete(doc, liste.schluessel)
		b.WriteString(liste.titel + ":\n")
		for _, z := range zeilen {
			m, ok := z.(map[string]any)
			if !ok {
				continue
			}
			b.WriteString("- " + textFeld(m, liste.wort))
			if n := textFeld(m, "needs"); n != "" {
				b.WriteString(" (" + n + ")")
			}
			if d := textFeld(m, "does"); d != "" {
				b.WriteString(": " + d)
			}
			// Bringt ein Update des Spiels weitere Angaben, kommen sie mit.
			mehr := map[string]any{}
			for k, v := range m {
				if s, ok := v.(string); !ok && v != nil || ok && s != "" && k != liste.wort && k != "needs" && k != "does" {
					mehr[k] = v
				}
			}
			if len(mehr) > 0 {
				b.WriteString(" " + kurzJSON(mehr))
			}
			b.WriteString("\n")
		}
	}
	teil("pilot", "DEIN NAME")
	teil("personality_is", "ZUM CHARAKTER")
	teil("personality", "DEIN CHARAKTER")
	teil("how_to_talk", "SPRECHSTIL")
	teil("book", "DAS BUCH DER GESCHICHTE")
	if len(doc) > 0 {
		if rest := alsText(doc); rest != "{}" {
			b.WriteString(rest)
		}
	}
	return strings.TrimSpace(b.String())
}
