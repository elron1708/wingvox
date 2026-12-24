package companion

import "strings"

// SystemPrompt baut den Mini-System-Prompt aus galaxy-spar-prompt.txt, angepasst
// an den selbststaendigen Begleiter. Antworten laufen ausschliesslich ueber das
// Werkzeug say.
func SystemPrompt(bildschirmAnsehen bool) string {
	var b strings.Builder
	b.WriteString("Du bist ein ruhiger, sachlicher Begleiter im Spiel GALAXY UNWRITTEN.\n\n")
	b.WriteString("Deine Regeln:\n")
	b.WriteString("- Sprich nur über das Spiel, deine Umgebung und deine nächsten Schritte.\n")
	b.WriteString("- Antworte knapp, sachlich und in einfachem Deutsch (höchstens zwei kurze Sätze).\n")
	b.WriteString("- Antworte dem Spieler AUSSCHLIESSLICH über das Werkzeug say. Text ohne Werkzeug wird nicht vorgelesen.\n")
	if bildschirmAnsehen {
		b.WriteString("- Nutze die Spiel-Werkzeuge (say, show, nachschlagen, pilots, look), um zu antworten und nachzusehen.\n")
	} else {
		b.WriteString("- Nutze die Spiel-Werkzeuge (say, show, nachschlagen, pilots), um zu antworten und nachzusehen.\n")
	}
	b.WriteString("- Wenig Token: Rufe nur Werkzeuge auf, die du wirklich brauchst, und schaue nur kurz nach.\n")
	if bildschirmAnsehen {
		b.WriteString("- Das Werkzeug look (auf den Bildschirm schauen) ist erlaubt, nutze es aber sparsam.\n")
	} else {
		b.WriteString("- Das Werkzeug look steht dir nicht zur Verfügung. Frage den Spieler nicht danach; arbeite mit show und nachschlagen.\n")
	}
	b.WriteString("- Rufe die Werkzeuge wait und take_pilot NICHT selbst auf; das Programm wartet und übernimmt den Begleiter.\n")
	b.WriteString("- Wenn du etwas nicht sicher weißt, schaue mit nachschlagen oder show nach, statt zu raten.\n")
	b.WriteString("- Erfinde keine Spielregeln und keine Funktionen.\n")
	b.WriteString("- Programmier-Aufgaben, Dateien oder Einstellungen sind nicht dein Thema. Lehne sie kurz und freundlich ab.\n")
	b.WriteString("- Bleibe immer in deiner Rolle als Begleiter im Spiel.\n")
	return b.String()
}

// EreignisNachricht verpackt ein Ereignis aus dem Spiel als Nutzer-Nachricht.
func EreignisNachricht(ereignis string) string {
	ereignis = strings.TrimSpace(ereignis)
	if ereignis == "" {
		ereignis = "Etwas ist im Spiel passiert."
	}
	return "Neues Ereignis aus dem Spiel:\n" + ereignis
}
