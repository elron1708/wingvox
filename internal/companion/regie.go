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
			"- A mission creates no ships. If the player is to fight, bring the enemies in with spawn in the same act (faction, class, sector, count, order, as). A task never ends by itself: end it with mission_step as soon as it is done.\n" +
			"- Ship classes have fixed names: look them up with see (what: hulls, id of the faction) before you use class.\n" +
			"- time of a mission is in seconds and includes the flight there. Another sector needs at least 1200, or leave time out.\n"
	}
	return "- Schiffsnamen in den Beispielsätzen der Anleitung (etwa Wayfarer) sind nur Beispiele. Welches Schiff der Spieler fliegt, sagt dir Wingvox bei jedem Ereignis; die Figuren sprechen ihn mit diesem Schiff oder mit seinem Namen an.\n" +
		"- Ein Auftrag erschafft keine Schiffe. Soll der Spieler kämpfen, hol die Gegner im selben act mit spawn herbei (faction, class, sector, count, order, as). Ein task endet nie von selbst: Beende ihn mit mission_step, sobald er erledigt ist.\n" +
		"- Schiffsklassen haben feste Namen: Sieh mit see nach (what: hulls, id der Fraktion), bevor du class benutzt.\n" +
		"- time eines Auftrags zählt in Sekunden, der Hinflug gehört dazu. Ein anderer Sektor braucht mindestens 1200, oder lass time weg.\n"
}

// schiffDesSpielers merkt sich das Schiff aus den Meldungen an die Begleiter:
// Der Storyteller bekommt es vom Spiel nicht.
func (crew *Crew) schiffDesSpielers(s map[string]any) {
	if s == nil || s["name"] == nil {
		return
	}
	crew.mu.Lock()
	crew.spieler = [2]string{fmt.Sprint(s["name"]), textFeld(s, "class")}
	crew.mu.Unlock()
}

// wessenSchiffe sagt dem Storyteller, worin der Spieler sitzt und welche Schiffe
// seine Begleiter fuehren.
func (c *Controller) wessenSchiffe() string {
	if c.crew == nil {
		return ""
	}
	c.crew.mu.Lock()
	schiff := c.crew.spieler
	c.crew.mu.Unlock()
	if schiff[0] == "" {
		return ""
	}
	name := "„" + schiff[0] + "“"
	if schiff[1] != "" {
		name += " (" + schiff[1] + ")"
	}
	text := "\n" + c.t("Von Wingvox: Der Spieler sitzt gerade im Schiff %s.", name)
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
				auftrag = auftrag || schritt["task"] != nil || schritt["destroy"] != nil
			}
		}
	}
	if !auftrag {
		return ""
	}
	return "\n" + c.t(regieGegnerFehlen)
}
