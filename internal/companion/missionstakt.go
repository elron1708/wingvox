package companion

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Dans Runde vom 30.12. (1.5.22): Der Storyteller legte einen Auftrag nach dem
// anderen an. Das Spiel verlangt immer genau einen Auftrag der Geschichte und
// nimmt sonst das Ziel des Kapitels. Darum gibt es hoechstens einen zugleich.
// Seit Spiel 1.1.1 soll immer einer da sein. Dan am 1.1.2027: „dann machen wir das
// auch so“. Nur wer ablehnt oder abbricht, hat kurz Ruhe.
const missionsPause = time.Minute

type missionstakt struct {
	offen   []string  // Titel der laufenden Auftraege aus der Geschichte
	zuletzt time.Time // wann der letzte abgelehnt oder abgebrochen wurde
	arten   []string  // was in den letzten zu tun war, mit Titel
}

func (t *missionstakt) wartet(jetzt time.Time) time.Duration {
	if t.zuletzt.IsZero() {
		return 0
	}
	return max(0, missionsPause-jetzt.Sub(t.zuletzt))
}

// merke liest aus den Ereignissen, ob ein Auftrag der Geschichte begann oder endete.
func (t *missionstakt) merke(raw string, jetzt time.Time) {
	var doc struct {
		Events []map[string]any `json:"events"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return
	}
	for _, ev := range doc.Events {
		typ, titel := textFeld(ev, "event"), textFeld(ev, "title")
		if typ == "mission_needed" {
			t.offen = nil // das Spiel weiss es am besten
			continue
		}
		if !eigeneMission(ev) {
			continue
		}
		switch {
		case strings.Contains(typ, "accept"):
			t.beginnt(titel)
		case strings.Contains(typ, "complet"), strings.Contains(typ, "fail"), strings.Contains(typ, "over"):
			t.offen = slices.DeleteFunc(t.offen, func(o string) bool { return titel == "" || strings.EqualFold(o, titel) })
			if strings.Contains(textFeld(ev, "reason", "why"), "given up") {
				t.zuletzt = jetzt // wer abbricht, will nicht sofort den naechsten
			}
		}
	}
}

func (t *missionstakt) beginnt(titel string) {
	if titel == "" || slices.ContainsFunc(t.offen, func(o string) bool { return strings.EqualFold(o, titel) }) {
		return
	}
	t.offen = append(t.offen, titel)
}

// neueMission: eine Aktion, die einen Auftrag anlegt und nicht nur aendert.
func neueMission(a map[string]any) bool {
	return strings.EqualFold(textFeld(a, "do"), "mission") && textFeld(a, "title") != "" && len(alsSchritte(a["steps"])) > 0
}

// merkeAngelegt haelt fest, welche Auftraege das Spiel wirklich angenommen hat.
func (t *missionstakt) merkeAngelegt(args map[string]any, ergebnis string) {
	var doc struct {
		OK      *bool            `json:"ok"`
		Results []map[string]any `json:"results"`
	}
	_ = json.Unmarshal([]byte(strings.TrimSpace(ergebnis)), &doc)
	if doc.OK != nil && !*doc.OK {
		return
	}
	for i, el := range alsListe(args["actions"]) {
		a, _ := el.(map[string]any)
		if a == nil || !neueMission(a) || i < len(doc.Results) && doc.Results[i]["ok"] == false {
			continue
		}
		t.beginnt(textFeld(a, "title"))
		t.arten = append(t.arten, artDesAuftrags(a["steps"])+" „"+textFeld(a, "title")+"“")
		t.arten = t.arten[max(0, len(t.arten)-3):]
	}
}

// artDesAuftrags nennt das Wichtigste, das darin zu tun ist.
func artDesAuftrags(schritte any) string {
	art := "Erkundung"
	for _, s := range alsSchritte(schritte) {
		if s["destroy"] != nil {
			return "Kampf"
		}
		if s["dock"] != nil {
			art = "Botengang"
		}
	}
	return art
}

// zuViel sagt dem Modell, warum es jetzt keinen neuen Auftrag gibt.
func (c *Controller) zuViel(titel string, jetzt time.Time) string {
	t := &c.erz.missionen.takt
	if len(t.offen) > 0 {
		return c.t("„%s“ wurde nicht angelegt: Der Spieler hat noch deinen Auftrag „%s“. Es läuft immer nur einer. Erzähle dort weiter und gib den nächsten erst, wenn er fertig ist.", titel, t.offen[0])
	}
	if b := &c.erz.missionen; b.angebotOffen(jetzt) {
		return c.t("„%s“ wurde nicht angelegt: Der Spieler überlegt noch, ob er „%s“ annimmt. Warte auf seine Antwort.", titel, textFeld(b.angebot.auftrag, "title"))
	}
	if t.wartet(jetzt) > 0 {
		return c.t("„%s“ wurde nicht angelegt: Der Spieler hat gerade erst einen abgelehnt oder abgebrochen. Lass ihm eine Minute Ruhe und biete dann etwas anderes an.", titel)
	}
	return ""
}

// nurMissionVerlangt: Das Spiel will einen neuen Auftrag, sonst ist nichts
// geschehen. Waehrend der Pause braucht es dafuer keine Anfrage an die KI.
func nurMissionVerlangt(raw string) bool {
	var doc struct {
		Events []map[string]any `json:"events"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil || len(doc.Events) == 0 {
		return false
	}
	return !slices.ContainsFunc(doc.Events, func(ev map[string]any) bool { return fmt.Sprint(ev["event"]) != "mission_needed" })
}
