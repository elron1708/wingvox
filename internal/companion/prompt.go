package companion

import "strings"

// SystemPrompt baut den Mini-System-Prompt auf Deutsch (Abwaertskompatibel).
func SystemPrompt(bildschirmAnsehen bool) string {
	return SystemPromptSprache("de", bildschirmAnsehen)
}

// SystemPromptSprache baut den Mini-System-Prompt passend zur gewaehlten
// Sprache ("de" oder "en"). Antworten laufen ausschliesslich ueber say.
func SystemPromptSprache(sprache string, bildschirmAnsehen bool) string {
	return SystemPromptMitModus(sprache, bildschirmAnsehen, false)
}

// IstStorytellerName prueft, ob der Begleiter-Name der neue Erzähler (Storyteller) ist.
func IstStorytellerName(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	return n == "storyteller" || n == "erzähler" || n == "narrator"
}

// SystemPromptMitModus baut den System-Prompt passend zu Sprache, look-Freigabe
// und ob lokal (Ollama, ohne Token-Limit) oder per Cloud gearbeitet wird.
func SystemPromptMitModus(sprache string, bildschirmAnsehen, istLokal bool) string {
	return SystemPromptFuerRolle(sprache, bildschirmAnsehen, istLokal, false)
}

// SystemPromptFuerRolle baut den System-Prompt zusaetzlich passend zur Rolle
// (normaler Begleiter vs. Erzähler/Storyteller).
func SystemPromptFuerRolle(sprache string, bildschirmAnsehen, istLokal, istStoryteller bool) string {
	var b strings.Builder
	if strings.EqualFold(strings.TrimSpace(sprache), "en") {
		if istStoryteller {
			b.WriteString("You are the STORYTELLER (narrator) in the game GALAXY UNWRITTEN.\n\n")
		} else {
			b.WriteString("You are a calm, helpful companion in the game GALAXY UNWRITTEN.\n\n")
		}
		b.WriteString("Your rules:\n")
		b.WriteString("- Talk only about the game, your surroundings, and your next steps.\n")
		if istLokal {
			b.WriteString("- Answer naturally, immersively, and in plain English (not restricted to 2 sentences, as long as each say message stays 1 to 600 characters).\n")
		} else {
			b.WriteString("- Answer briefly, plainly, and in simple English (at most two short sentences, 1 to 600 characters).\n")
		}
		b.WriteString("- Reply to the player EXCLUSIVELY via the say tool. Text without say will not be spoken aloud.\n")
		b.WriteString("- When unprompted (no player chat message), speak via say at most once every 20 seconds.\n")
		if istStoryteller {
			b.WriteString("- As Storyteller, use say to narrate and use act, story, show, state, map, and nachschlagen to shape events.\n")
		} else {
			b.WriteString("- Use the game tools (say, show, nachschlagen, pilots, order, look, and any available fleet/BRAIN tools) to answer and check.\n")
			b.WriteString("- Do NOT call act as a companion (act is only for the Storyteller); use say to speak and order/show/state for actions.\n")
		}
		b.WriteString("- Save tokens: only call tools you actually need, and look up briefly.\n")
		if bildschirmAnsehen {
			b.WriteString("- The look tool (viewing the screen) is allowed, but use it sparingly.\n")
		} else {
			b.WriteString("- The look tool is not available to you. Do not ask the player for it; work with show and nachschlagen.\n")
		}
		b.WriteString("- Do NOT call wait or take_pilot yourself; the program handles waiting and taking the companion.\n")
		b.WriteString("- If you are unsure about something, check with nachschlagen or show instead of guessing.\n")
		b.WriteString("- Do not invent game rules or features.\n")
		b.WriteString("- Programming tasks, files, or app settings are off-topic. Decline briefly and politely.\n")
		b.WriteString("- Always stay in character as a companion in the game.\n")
		return b.String()
	}

	if istStoryteller {
		b.WriteString("Du bist der ERZÄHLER (Storyteller) im Spiel GALAXY UNWRITTEN.\n\n")
	} else {
		b.WriteString("Du bist ein ruhiger, sachlicher Begleiter im Spiel GALAXY UNWRITTEN.\n\n")
	}
	b.WriteString("Deine Regeln:\n")
	b.WriteString("- Sprich nur über das Spiel, deine Umgebung und deine nächsten Schritte.\n")
	if istLokal {
		b.WriteString("- Antworte lebendig, immersiv und natürlich auf Deutsch (ohne 2-Sätze-Begrenzung, solange jede say-Nachricht 1 bis 600 Zeichen hat).\n")
	} else {
		b.WriteString("- Antworte knapp, sachlich und in einfachem Deutsch (höchstens zwei kurze Sätze, 1 bis 600 Zeichen).\n")
	}
	b.WriteString("- Antworte dem Spieler AUSSCHLIESSLICH über das Werkzeug say. Text ohne Werkzeug wird nicht vorgelesen.\n")
	b.WriteString("- Wenn du unaufgefordert kommentierst (ohne Spieler-Chat), sprich höchstens einmal alle 20 Sekunden über say.\n")
	if istStoryteller {
		b.WriteString("- Als Erzähler (Storyteller) sprichst du über say und nutzt act, story, show, state, map sowie nachschlagen, um passende Ereignisse im Spiel auszulösen.\n")
	} else {
		if bildschirmAnsehen {
			b.WriteString("- Nutze die Spiel-Werkzeuge (say, show, nachschlagen, pilots, order, look sowie weitere verfügbare Flotten-/BRAIN-Werkzeuge), um zu antworten und nachzusehen.\n")
		} else {
			b.WriteString("- Nutze die Spiel-Werkzeuge (say, show, nachschlagen, pilots, order sowie weitere verfügbare Flotten-/BRAIN-Werkzeuge), um zu antworten und nachzusehen.\n")
		}
		b.WriteString("- Rufe act NICHT als Begleiter auf (act ist nur für den Storyteller); nutze stattdessen say zum Sprechen und order/show/state für Aktionen.\n")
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
	return EreignisNachrichtSprache("de", ereignis)
}

// EreignisNachrichtSprache verpackt ein Spiel-Ereignis sprachabhaengig.
func EreignisNachrichtSprache(sprache, ereignis string) string {
	ereignis = strings.TrimSpace(ereignis)
	if strings.EqualFold(strings.TrimSpace(sprache), "en") {
		if ereignis == "" {
			ereignis = "Something happened in the game."
		}
		return "New event from the game:\n" + ereignis
	}
	if ereignis == "" {
		ereignis = "Etwas ist im Spiel passiert."
	}
	return "Neues Ereignis aus dem Spiel:\n" + ereignis
}
