package companion

import (
	"fmt"
	"strings"
	"unicode"

	"galaxyspar/internal/provider"
	"galaxyspar/internal/wissen"
)

const (
	VerlaufMaxNachrichten  = 12
	ToolErgebnisMaxZeichen = 400
	NachschlagenMaxZeichen = 600
	AltEreignisMaxZeichen  = 600
)

// KuerzeText kuerzt Text auf hoechstens n Zeichen (nach Zeichen, nicht Bytes).
func KuerzeText(s string, n int) string {
	if n <= 0 {
		return ""
	}
	return wissen.Kuerzen(s, n)
}

// SaubereToolErgebnis entfernt ueberfluessige Formatierung, zieht Mehrfach-
// Leerzeichen und Leerzeilen zusammen und kappt erst danach auf die
// uebergebene Zeichenzahl (Standard: 400 Zeichen).
func SaubereToolErgebnis(s string, maxZeichen int) string {
	if maxZeichen <= 0 {
		maxZeichen = ToolErgebnisMaxZeichen
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	// Einfache Markdown-Zeichen entfernen; der Inhalt bleibt erhalten.
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	s = strings.ReplaceAll(s, "`", "")

	zeilen := strings.Split(s, "\n")
	sauber := make([]string, 0, len(zeilen))
	for _, z := range zeilen {
		z = strings.TrimSpace(z)
		z = strings.TrimLeft(z, "#>")
		z = strings.TrimSpace(z)
		if z == "" {
			continue
		}
		// Trennlinien aus Markdown sind leere Formatierung.
		nurStrich := true
		for _, r := range z {
			if r != '-' && r != '=' && r != '*' && r != '_' && !unicode.IsSpace(r) {
				nurStrich = false
				break
			}
		}
		if nurStrich {
			continue
		}
		z = strings.Join(strings.Fields(z), " ")
		if z != "" {
			sauber = append(sauber, z)
		}
	}
	return KuerzeText(strings.Join(sauber, "\n"), maxZeichen)
}

// NormalisiereText liefert eine vergleichbare Form fuer die Duplikat-
// Erkennung (alle Leerraeume und Formatierung zusammengezogen).
func NormalisiereText(s string) string {
	einzeilig := SaubereToolErgebnis(s, 1<<20)
	return strings.ToLower(strings.Join(strings.Fields(einzeilig), " "))
}

// SammelNotiz baut aus herausgefallenen Nachrichten eine kurze Systemzeile.
// Es wird nur gezaehlt, kein Modell aufgerufen.
func SammelNotiz(dropped []provider.Message) string {
	fragen, orte, ereignisse := 0, 0, 0
	for _, m := range dropped {
		switch m.Role {
		case "user":
			ereignisse++
		case "assistant":
			if strings.TrimSpace(m.Content) != "" {
				fragen++
			}
			for _, tc := range m.ToolCalls {
				n := strings.ToLower(strings.TrimSpace(tc.Name))
				if n == "show" || n == "look" {
					orte++
				}
			}
		}
	}
	teile := make([]string, 0, 3)
	if fragen > 0 {
		teile = append(teile, fmt.Sprintf("%d Fragen beantwortet", fragen))
	}
	if orte > 0 {
		teile = append(teile, fmt.Sprintf("%d Orte gezeigt", orte))
	}
	if ereignisse > 0 {
		teile = append(teile, fmt.Sprintf("%d Ereignisse", ereignisse))
	}
	if len(teile) == 0 {
		teile = append(teile, fmt.Sprintf("%d Nachrichten zusammengefasst", len(dropped)))
	}
	return "Früher in dieser Sitzung: " + strings.Join(teile, ", ") + "."
}

// TrimHistory liefert eine gekuerzte Kopie des Verlaufs:
//   - Werkzeug-Ergebnisse zu frueheren Ereignissen werden gesaeubert und gekappt,
//   - gleiche aufeinanderfolgende Status-/Nutzernachrichten werden entdoppelt,
//   - hoechstens maxNachrichten bleiben (gleitendes Fenster),
//   - fuer herausgefallene Nachrichten wird EINE kurze System-Notiz im
//     Mittelteil eingefuegt (der Anfang bleibt unangetastet).
func TrimHistory(msgs []provider.Message, maxNachrichten, maxToolZeichen int) []provider.Message {
	if len(msgs) == 0 {
		return []provider.Message{}
	}
	if maxNachrichten <= 0 {
		maxNachrichten = VerlaufMaxNachrichten
	}
	if maxToolZeichen <= 0 {
		maxToolZeichen = ToolErgebnisMaxZeichen
	}
	letzterUserIdx := -1
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "user" {
			letzterUserIdx = i
			break
		}
	}
	out := make([]provider.Message, 0, len(msgs))
	for i, m := range msgs {
		kopie := m
		if m.Role == "user" && i < letzterUserIdx && len([]rune(m.Content)) > AltEreignisMaxZeichen {
			kopie.Content = KuerzeText(m.Content, AltEreignisMaxZeichen)
		}
		if m.Role == "tool" {
			grenze := maxToolZeichen
			if strings.EqualFold(m.Name, "nachschlagen") && grenze < NachschlagenMaxZeichen {
				grenze = NachschlagenMaxZeichen
			}
			// Was das Modell zur laufenden Frage nachgesehen hat, bleibt ganz.
			if i < letzterUserIdx {
				kopie.Content = SaubereToolErgebnis(m.Content, grenze)
			}
		}
		if m.Role == "assistant" {
			kopie.ToolCalls = append([]provider.ToolCall(nil), m.ToolCalls...)
		}
		if kopie.Role == "user" || (kopie.Role == "assistant" && len(kopie.ToolCalls) == 0) {
			if n := len(out); n > 0 && out[n-1].Role == kopie.Role && NormalisiereText(out[n-1].Content) != "" &&
				NormalisiereText(out[n-1].Content) == NormalisiereText(kopie.Content) {
				continue
			}
		}
		out = append(out, kopie)
	}

	start := 0
	platzFuerNotiz := 0
	if len(out) > maxNachrichten {
		platzFuerNotiz = 1
	}
	if len(out) > maxNachrichten-platzFuerNotiz {
		start = len(out) - (maxNachrichten - platzFuerNotiz)
		// Nicht mit einem verwaisten Werkzeug-Ergebnis oder mittendrin in
		// einem Werkzeug-Zyklus beginnen: bis zur naechsten Nutzernachricht.
		urspruenglich := start
		for start < len(out) && out[start].Role != "user" {
			start++
		}
		if start >= len(out) {
			start = urspruenglich
			for start < len(out) && out[start].Role == "tool" {
				start++
			}
		}
	}
	dropped := out[:start]
	gekuerzt := append([]provider.Message(nil), out[start:]...)
	if len(dropped) > 0 {
		notiz := provider.Message{Role: "system", Content: SammelNotiz(dropped)}
		if maxNachrichten > 1 && len(gekuerzt) >= maxNachrichten {
			gekuerzt = gekuerzt[len(gekuerzt)-(maxNachrichten-1):]
		}
		einfuegen := 0
		if len(gekuerzt) > 0 && gekuerzt[0].Role == "user" {
			einfuegen = 1
		}
		if einfuegen > len(gekuerzt) {
			einfuegen = len(gekuerzt)
		}
		gekuerzt = append(gekuerzt, provider.Message{})
		copy(gekuerzt[einfuegen+1:], gekuerzt[einfuegen:])
		gekuerzt[einfuegen] = notiz
	}
	return gekuerzt
}

// kurzText kuerzt Text fuer Protokollzeilen (mit Auslassungszeichen).
func kurzText(s string, n int) string {
	return KuerzeText(s, n)
}
