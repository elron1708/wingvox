package companion

import (
	"encoding/json"
	"fmt"
	"strings"

	"galaxyspar/internal/provider"
)

// Was ein Storyteller in der Cloud wissen muss und das Spiel ihm nicht sagt.
// In Dans Runde vom 29.12. hiess der Spieler immer „Wayfarer“, wie im Beispielsatz
// der Anleitung, und fuer die Kaempfe der Geschichte erschien kein einziger Gegner.

// regieRegeln stehen fest in der Anleitung.
func regieRegeln(sprache string) string {
	if sprache == "en" {
		return "- Ship names in the briefing's sample lines (such as Wayfarer) are only examples. Which ship the player flies is told by Wingvox with each event; characters address them by that ship or by name.\n" +
			"- Every mission needs a place the game can check: begin it with goto ({\"goto\":{\"sector\":53}} or {\"goto\":{\"station\":411}}), then dock, destroy or wait. Only these give the player a waypoint and the autopilot. Name places by number, never as text such as \"sector 53\".\n" +
			"- For a fight use destroy with faction, class, count and sector: then the game itself puts the enemies there and counts them. Add no spawn for them. Without class or sector no enemies appear.\n" +
			"- goto is only a step of a mission, never an action. To show the player the way, use guide: {\"do\":\"guide\",\"place\":{\"station\":411}}. Say a waypoint is set only if guide is in the same act.\n" +
			"- A task is only text. It has no waypoint and never ends by itself: use it only when you end it yourself with mission_step. Give no mission the player already has.\n" +
			"- Ship classes have fixed names: look them up with see (what: hulls, id of the faction) before you use class.\n" +
			"- time of a mission is in seconds and includes the flight there. Another sector needs at least 1200, or leave time out.\n" +
			"- Know from the start what is really behind the story, and let each mission reveal a piece of it. Mix fights, deliveries and scouting. When a mission is done, its giver reacts in one or two sentences to what the player did there.\n"
	}
	return "- Schiffsnamen in den Beispielsätzen der Anleitung (etwa Wayfarer) sind nur Beispiele. Welches Schiff der Spieler fliegt, sagt dir Wingvox bei jedem Ereignis; die Figuren sprechen ihn mit diesem Schiff oder mit seinem Namen an.\n" +
		"- Jeder Auftrag braucht einen Ort, den das Spiel prüfen kann: Beginne ihn mit goto ({\"goto\":{\"sector\":53}} oder {\"goto\":{\"station\":411}}), danach dock, destroy oder wait. Nur diese Schritte geben dem Spieler Wegpunkt und Autopilot. Nenne Orte mit ihrer Nummer, nie als Text wie \"sector 53\".\n" +
		"- Für einen Kampf nimm destroy mit faction, class, count und sector: Dann stellt das Spiel die Gegner selbst dorthin und zählt sie. Rufe dafür kein spawn auf. Ohne class oder sector erscheint niemand.\n" +
		"- goto ist nur ein Schritt eines Auftrags, nie eine Aktion. Den Weg zeigst du dem Spieler mit guide: {\"do\":\"guide\",\"place\":{\"station\":411}}. Sag nur dann, ein Wegpunkt sei gesetzt, wenn guide im selben act steht.\n" +
		"- Ein task ist nur Text. Er hat keinen Wegpunkt und endet nie von selbst: Nimm ihn nur, wenn du ihn selbst mit mission_step beendest. Gib keinen Auftrag, den der Spieler schon hat.\n" +
		"- Schiffsklassen haben feste Namen: Sieh mit see nach (what: hulls, id der Fraktion), bevor du class benutzt.\n" +
		"- time eines Auftrags zählt in Sekunden, der Hinflug gehört dazu. Ein anderer Sektor braucht mindestens 1200, oder lass time weg.\n" +
		"- Überlege dir am Anfang, was wirklich hinter der Geschichte steckt, und lass jeden Auftrag ein Stück davon zeigen. Wechsle zwischen Kampf, Botengang und Erkundung. Ist ein Auftrag geschafft, geht sein Auftraggeber in ein, zwei Sätzen darauf ein, was der Spieler dort getan hat.\n"
}

// schiffDesSpielers merkt sich das Schiff aus den Meldungen an die Begleiter:
// Der Storyteller bekommt es vom Spiel nicht.
func (crew *Crew) schiffDesSpielers(s map[string]any) {
	if s == nil || s["name"] == nil {
		return
	}
	crew.mu.Lock()
	crew.spieler = [2]string{fmt.Sprint(s["name"]), textFeld(s, "class")}
	if s["sector"] != nil {
		crew.wo = strings.TrimSpace(textFeld(s, "sector_name") + " (" + fmt.Sprint(s["sector"]) + ")")
	}
	crew.mu.Unlock()
}

// wessenSchiffe sagt dem Storyteller, worin der Spieler sitzt und welche Schiffe
// seine Begleiter fuehren.
func (c *Controller) wessenSchiffe() string {
	if c.crew == nil {
		return ""
	}
	c.crew.mu.Lock()
	schiff, wo := c.crew.spieler, c.crew.wo
	c.crew.mu.Unlock()
	if schiff[0] == "" {
		return ""
	}
	name := "„" + schiff[0] + "“"
	if schiff[1] != "" {
		name += " (" + schiff[1] + ")"
	}
	text := "\n" + c.t("Von Wingvox: Der Spieler sitzt gerade im Schiff %s.", name)
	if wo != "" {
		text += " " + c.t("Es ist jetzt im Sektor %s. Wer dort nicht ist, kann es dort nicht sehen.", wo)
	}
	for _, k := range c.andere() {
		var namen []string
		for _, s := range k.schiffe {
			namen = append(namen, fmt.Sprint(s["name"]))
		}
		if len(namen) > 0 {
			text += " " + c.t("%s führt: %s.", k.name, strings.Join(namen, ", "))
		}
	}
	return text
}

// leererAkt: Mit act ohne Aktionen will das Modell nur warten. Das Spiel lehnt
// das ab, und jede Absage kostet eine Anfrage.
func leererAkt(tc provider.ToolCall) bool {
	if !strings.EqualFold(strings.TrimSpace(tc.Name), "act") {
		return false
	}
	args := argumentAlsMap(tc.Arguments)
	if args == nil || args["do"] != nil {
		return false
	}
	switch a := args["actions"].(type) {
	case nil:
		return true
	case []any:
		return len(a) == 0
	case string:
		return strings.TrimSpace(a) == "" || strings.TrimSpace(a) == "[]"
	}
	return false
}

const regieGegnerFehlen = "Hinweis von Wingvox: Der Auftrag läuft, aber du hast keine Schiffe dafür erscheinen lassen. Geht es darin um einen Kampf und sind die Gegner noch nicht dort, hol sie jetzt mit spawn herbei. Sonst ist nichts zu tun."

// regieHinweis ergaenzt die Antwort des Spiels, wenn einem Auftrag die Gegner
// fehlen koennten oder eine Schiffsklasse erfunden war.
func (c *Controller) regieHinweis(args map[string]any, ergebnis string) string {
	if c.istLokal() {
		return ""
	}
	if strings.Contains(ergebnis, "no ship hull called") {
		return "\n" + c.t("Hinweis von Wingvox: Die Klassennamen einer Fraktion nennt see mit what: hulls und ihrer id. Nimm einen davon und versuche es noch einmal.")
	}
	var antwort struct {
		Results []struct {
			OK *bool `json:"ok"`
		} `json:"results"`
	}
	_ = json.Unmarshal([]byte(strings.TrimSpace(ergebnis)), &antwort)
	liste, _ := args["actions"].([]any)
	auftrag := false
	for i, el := range liste {
		a, _ := el.(map[string]any)
		if i < len(antwort.Results) && antwort.Results[i].OK != nil && !*antwort.Results[i].OK {
			continue
		}
		switch strings.ToLower(textFeld(a, "do")) {
		case "spawn":
			return ""
		case "mission":
			for _, s := range alsListe(a["steps"]) {
				schritt, _ := s.(map[string]any)
				d, _ := schritt["destroy"].(map[string]any)
				vomSpiel := d["class"] != nil && (d["sector"] != nil || d["station"] != nil)
				aufgabe, _ := schritt["task"].(string)
				auftrag = auftrag || schritt["destroy"] != nil && !vomSpiel || reKampfwort.MatchString(aufgabe)
			}
		}
	}
	if !auftrag {
		return ""
	}
	return "\n" + c.t(regieGegnerFehlen)
}
