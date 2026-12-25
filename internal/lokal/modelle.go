package lokal

import (
	"fmt"
	"strings"
)

// Modell beschreibt ein erlaubtes Lokal-Modell aus dem Katalog.
type Modell struct {
	ID           string // exakter Ollama-Name inkl. Quantisierung
	Anzeige      string
	Groesse      string  // "4B" oder "8B"
	GroesseGB    float64 // ungefaehre Download-Groesse
	GroesseText  string  // mit "ungefaehr" gekennzeichnet
	Rolle        string  // standard, staerker, lizenz
	Lizenz       string
	Warntext     string
	Beschreibung string
	Veraltet     bool // nur noch anzeigen, wenn es schon auf dem PC liegt
}

// Katalog der erlaubten Modelle. Kein Gemma, kein 14B, Q4_K_M als Standard.
var Katalog = []Modell{
	{
		ID:           "qwen3.5:4b-q4_K_M",
		Anzeige:      "Qwen3.5 4B (Standard)",
		Groesse:      "4B",
		GroesseGB:    3.4,
		GroesseText:  "ca. 3,4 GB (ungefähr)",
		Rolle:        "standard",
		Lizenz:       "Apache-2.0",
		Beschreibung: "Unsere Empfehlung: das zuverlässigste kleine Modell für Befehle an deine Crew.",
	},
	{
		ID:           "qwen3.5:2b-q4_K_M",
		Anzeige:      "Qwen3.5 2B (Extra leicht, neben dem Spiel)",
		Groesse:      "2B",
		GroesseGB:    1.9,
		GroesseText:  "ca. 1,9 GB (ungefähr)",
		Rolle:        "leicht",
		Lizenz:       "Apache-2.0",
		Beschreibung: "Für PCs mit wenig Arbeitsspeicher. Antwortet schneller, versteht Befehle aber öfter falsch als das 4B-Modell.",
	},
	{
		ID:           "qwen3:4b-instruct-2507-q4_K_M",
		Anzeige:      "Qwen3 4B (sparsamer)",
		Groesse:      "4B",
		GroesseGB:    2.5,
		GroesseText:  "ca. 2,5 GB (ungefähr)",
		Rolle:        "standard-alt",
		Lizenz:       "Apache-2.0",
		Beschreibung: "Braucht etwas weniger Grafikspeicher als Qwen3.5 4B. Nimm es, wenn das Spiel ruckelt.",
	},
	{
		ID:           "qwen3:8b-q4_K_M",
		Anzeige:      "Qwen3 8B (Stärker)",
		Groesse:      "8B",
		GroesseGB:    5.2,
		GroesseText:  "ca. 5,2 GB (ungefähr)",
		Rolle:        "staerker",
		Lizenz:       "Apache-2.0",
		Warntext:     "Stärker, aber langsamer und belastet die Grafikkarte deutlich mehr. Braucht neben dem Spiel mindestens 20 GB Grafikspeicher; sonst besser bei 4B bleiben.",
		Beschreibung: "Stärkeres Qwen3-8B-Modell, Q4_K_M. Nur bei genug Grafikspeicher empfehlenswert.",
		Veraltet:     true,
	},
	{
		ID:           "qwen4:35b-a3b-q4_K_M",
		Anzeige:      "Qwen4 35B (am klügsten, ab 64 GB Arbeitsspeicher)",
		Groesse:      "35B",
		GroesseGB:    37,
		GroesseText:  "ca. 37 GB (ungefähr)",
		Rolle:        "gross",
		Lizenz:       "Apache-2.0",
		Warntext:     "Kommt einem Cloud-Modell am nächsten. Braucht 64 GB Arbeitsspeicher, 40 GB freien Platz auf einer SSD und Ollama ab Version 0.40.21. Antwortet auf dem Prozessor langsamer als das 4B-Modell.",
		Beschreibung: "Qwen4 35B-A3B, Q4_K_M: großes Modell, bei dem pro Wort nur ein kleiner Teil rechnet. Läuft deshalb auch auf dem Prozessor.",
		Veraltet:     true, // auf dem Prozessor neben dem Spiel zu langsam
	},
	{
		ID:           "phi4-mini:3.8b-q4_K_M",
		Anzeige:      "Phi-4-mini (Lizenz-Alternative, MIT)",
		Groesse:      "4B",
		GroesseGB:    2.5,
		GroesseText:  "ca. 2,5 GB (ungefähr)",
		Rolle:        "lizenz",
		Lizenz:       "MIT",
		Beschreibung: "Lizenz-Alternative von Microsoft (MIT), klein und werkzeugfähig, Q4_K_M.",
		Veraltet:     true,
	},
}

// Auswahl liefert die Modelle fuer die Anzeige. Ueberholte erscheinen nur noch
// bei Leuten, die sie schon geladen haben.
func Auswahl(installiert func(id string) bool) []Modell {
	var out []Modell
	for _, m := range Katalog {
		if !m.Veraltet || installiert(m.ID) {
			out = append(out, m)
		}
	}
	return out
}

// StandardModell liefert das Standardmodell (Qwen3.5 4B, da mit Tools-Badge bestaetigt).
func StandardModell() Modell {
	return Katalog[0]
}

// LeichtModell liefert das extra leichte Vision+Tools-Modell fuer neben dem Spiel (Qwen3.5 2B).
func LeichtModell() Modell {
	for _, m := range Katalog {
		if m.Rolle == "leicht" {
			return m
		}
	}
	return Katalog[0]
}

// ModellNachID findet ein Modell im Katalog.
func ModellNachID(id string) (Modell, bool) {
	id = strings.TrimSpace(id)
	for _, m := range Katalog {
		if m.ID == id {
			return m, true
		}
	}
	return Modell{}, false
}

// Empfehlung beschreibt die automatische Modell-/Modus-Empfehlung.
type Empfehlung struct {
	Modell       Modell
	GrakaSchonen string // "ausgewogen" oder "leise"
	Muster       string // Begruendung, bei bekannter Karte mit %d fuer GB
	GB           int
}

// Text liefert die Begruendung in der Sprache von t.
func (e Empfehlung) Text(t func(string) string) string {
	if e.GB > 0 {
		return fmt.Sprintf(t(e.Muster), e.GB)
	}
	return t(e.Muster)
}

// Ab grakaFuerStandardGB laufen Spiel und 4B-Modell nebeneinander auf der
// Grafikkarte (bestaetigt auf einem PC mit 16 GB). Karten mit 16 GB melden sich
// je nach Treiber mit 15 oder 16.
const grakaFuerStandardGB = 15

// grakaFuerLeichtGB: Darunter bleibt neben dem Spiel nichts fuer ein Modell.
const grakaFuerLeichtGB = 8

// GrakaReicht sagt, ob ein Modell neben dem Spiel auf die Grafikkarte passt.
func GrakaReicht(vramGB int, bekannt bool) bool { return bekannt && vramGB >= grakaFuerLeichtGB }

// EmpfehlungFuer waehlt anhand des erkannten Grafikspeichers (GB). Der
// Prozessor ist nur der Notbehelf: Dort dauern Antworten schnell Minuten.
// Passt auf der Karte nicht alles, teilt Ollama selbst zwischen beiden auf.
func EmpfehlungFuer(vramGB int, bekannt bool) Empfehlung {
	standard, leicht := StandardModell(), LeichtModell()
	switch {
	case bekannt && vramGB >= grakaFuerStandardGB:
		return Empfehlung{Modell: standard, GrakaSchonen: "ausgewogen",
			GB: vramGB, Muster: "Deine Grafikkarte hat %d GB. Damit laufen Spiel und KI nebeneinander."}
	case GrakaReicht(vramGB, bekannt):
		return Empfehlung{Modell: leicht, GrakaSchonen: "ausgewogen",
			GB: vramGB, Muster: "Deine Grafikkarte hat %d GB. Das reicht neben dem Spiel nur für das kleine Modell. Klüger und schneller antwortet die kostenlose Anmeldung."}
	case !bekannt:
		return Empfehlung{Modell: leicht, GrakaSchonen: "ausgewogen",
			Muster: "Wingvox konnte deine Grafikkarte nicht erkennen. Nimm am besten die kostenlose Anmeldung."}
	}
	return Empfehlung{Modell: leicht, GrakaSchonen: "leise",
		GB: vramGB, Muster: "Deine Grafikkarte hat nur %d GB. Hier wären Antworten sehr langsam. Nimm lieber die kostenlose Anmeldung."}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
