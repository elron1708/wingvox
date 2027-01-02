package companion

import (
	"encoding/json"
	"slices"
	"sort"
	"strings"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// Ohne „Token sparen“ bekommt ein Cloud-Modell alles so, wie das Spiel es schickt:
// Meldungen und Auskuenfte im Wortlaut, die Werkzeuge des Spiels samt handbook und
// wait, ein langes Gedaechtnis und Zeit zum Nachdenken. Es entscheidet selbst, wann
// es fertig ist. Das Spiel verlangt „say your line first, then act“; wer die Runde
// nach dem ersten Satz beendet, nimmt dem Begleiter die Tat.

// volleRunden schuetzt nur vor Endlosschleifen.
const volleRunden = 40

// So viele Runden sieht sich der Storyteller um, danach soll er handeln. Ein Nutzer
// meldete zweimal 16 Runden nur mit see und keine einzige Szene.
const umsehenRunden, umsehenSchluss = 4, 7

// Gedaechtnis in Zeichen. Rund 3 Zeichen sind ein Token.
const (
	gedaechtnisZeichen = 120000
	gedaechtnisKnapp   = 24000 // Dienste mit engem Kontingent pro Minute
)

func (c *Controller) ungekuerzt() bool { return !c.istLokal() && !c.spart() }

// gedaechtnis nimmt hoechstens die Haelfte dessen, was das Modell fassen kann.
func (c *Controller) gedaechtnis() int {
	grenze := gedaechtnisZeichen
	switch c.cfg.Anbieter {
	case "groq", "cerebras", "cloudflare":
		grenze = gedaechtnisKnapp
	}
	aktiv := c.model.ActiveModel()
	for _, m := range c.model.Models() {
		if m.ID == aktiv && m.ContextLength > 0 {
			return min(grenze, m.ContextLength*3/2)
		}
	}
	return grenze
}

// imGedaechtnis laesst den Verlauf unveraendert, bis er zu lang wird. Dann faellt
// die aeltere Haelfte auf einmal weg, denn jeder Schnitt kostet den Rabatt fuer
// das schon Gelesene. Er beginnt immer mit einer Meldung und behaelt die laufende.
func imGedaechtnis(history []provider.Message, grenze int) []provider.Message {
	return kuerzeAb(history, grenze, grenze/2)
}

// kuerzeAb laesst von einem Verlauf ueber grenze rund rest Zeichen stehen.
func kuerzeAb(history []provider.Message, grenze, rest int) []provider.Message {
	laenge := 0
	for _, m := range history {
		laenge += alleZeichen(m)
	}
	if laenge <= grenze {
		return history
	}
	start, zeichen := len(history), 0
	for i := len(history) - 1; i >= 0; i-- {
		zeichen += alleZeichen(history[i])
		if zeichen > rest && start < len(history) {
			break
		}
		if history[i].Role == "user" && history[i].Image == "" {
			start = i
		}
	}
	if start == len(history) {
		return history
	}
	return slices.Clone(history[start:])
}

func alleZeichen(m provider.Message) int {
	n := len(m.Content)
	for _, tc := range m.ToolCalls {
		n += len(tc.Arguments)
	}
	if m.Spur != nil {
		n += len(m.Spur.Roh)
	}
	return n
}

// ohneAlteBilder: Was auf dem Bildschirm war, gilt nur fuer die laufende Runde.
func ohneAlteBilder(history []provider.Message) []provider.Message {
	for i := range history {
		if history[i].Image != "" {
			history[i].Image, history[i].MIME = "", ""
			history[i].Content = "(Bild von vorhin, nicht mehr aktuell)"
		}
	}
	return history
}

// volleWerkzeuge sind alle Werkzeuge des Spiels fuer diese Rolle. take_pilot ruft
// Wingvox selbst auf; look haengt am Schalter in den Einstellungen.
func volleWerkzeuge(tools []mcp.Tool, look, istStory bool) []mcp.Tool {
	out := ErlaubteToolsFuerRolleUndShow(tools, look, istStory, true)
	if t, ok := FindeTool(tools, "wait"); ok {
		out = append(out, t)
	}
	if t, ok := FindeTool(tools, "handbook"); ok && !istStory {
		out = append(out, t)
		for i := range out {
			if out[i].Name == "nachschlagen" {
				out[i].Description = "Sucht in den Neuerungen des Spiels: stichwort changelog, dazu eine Versionsnummer oder ein englisches Wort. Alles andere steht in handbook."
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// volleAnleitung ist die Anleitung aus take_pilot ohne Tabellen und Auslassungen.
func volleAnleitung(raw string) string { return anleitung(raw, kurzJSON) }

// ersteLage ist, was take_pilot ueber den Augenblick sagt. Es gehoert zur ersten
// Meldung und nicht in die Anleitung, dort wuerde es veralten.
func ersteLage(raw string) string {
	var doc map[string]any
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return ""
	}
	lage := map[string]any{}
	for _, k := range []string{"state", "situation"} {
		if v := doc[k]; v != nil && v != "" {
			lage[k] = v
		}
	}
	if len(lage) == 0 {
		return ""
	}
	return kurzJSON(lage)
}

// ohneLage behaelt von einer verpassten Meldung nur, was geschehen ist. Wo die
// Schiffe jetzt sind, sagt die neue Meldung daneben.
func ohneLage(raw string) string {
	var doc map[string]any
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil || doc == nil {
		return raw
	}
	for _, k := range []string{"ok", "then", "led_ships", "player_ship", "moment", "the_player_talks", "companions_here"} {
		delete(doc, k)
	}
	return kurzJSON(doc)
}

// volleRegeln sagt nur, was an Wingvox anders ist als an einem Programm, das direkt
// am Spiel haengt. Alles andere steht in der Anleitung des Spiels.
func volleRegeln(sprache string, istStory bool) string {
	if sprache == "en" {
		text := "You play a part in the game GALAXY UNWRITTEN. The game's briefing below says who you are and what to do, follow it.\n" +
			"- Wingvox has already taken your seat (take_pilot). Every event from the game reaches you as a new message.\n" +
			"- When everything is done, call wait, ideally together with your last call. That ends your turn.\n"
		if istStory {
			return text + "- Text outside of tools reaches nobody.\n"
		}
		return text + "- The player hears only what you send with say (1 to 600 characters, natural English). Do not close by offering help.\n" +
			"- Talk about the game only. Decline programming, files and app settings briefly and kindly.\n"
	}
	text := "Du spielst eine Rolle im Spiel GALAXY UNWRITTEN. Wer du bist und was du tust, steht unten in der Anleitung des Spiels, folge ihr.\n" +
		"- Wingvox hat deinen Platz schon übernommen (take_pilot). Jedes Ereignis aus dem Spiel kommt als neue Nachricht zu dir.\n" +
		"- Ist alles erledigt, rufe wait auf, am besten zusammen mit deinem letzten Aufruf. Damit endet deine Runde.\n"
	if istStory {
		return text + "- Text außerhalb der Werkzeuge erreicht niemanden. Schreibe für den Spieler auf Deutsch.\n"
	}
	return text + "- Der Spieler hört nur, was du mit say sendest (1 bis 600 Zeichen, natürliches Deutsch). Duze ihn, wenn dein Charakter nichts anderes will, und biete am Ende keine Hilfe an.\n" +
		"- Sprich nur über das Spiel. Programmieren, Dateien und Einstellungen lehnst du kurz und freundlich ab.\n"
}
