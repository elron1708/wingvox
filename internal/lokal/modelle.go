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
	// Quelle ist gesetzt, wenn das Modell nicht aus der Ollama-Bibliothek kommt:
	// Es wird von dort geladen und dann mit der Vorlage unter ID angelegt.
	Quelle  string
	Vorlage string // RENDERER und PARSER von Ollama
}

// Katalog der erlaubten Modelle. Alles ueber 8B ist neben dem
// Spiel zu gross; Q4_K_M als Standard.
var Katalog = []Modell{
	{
		ID:           "qwen3:4b-instruct-2507-q4_K_M",
		Anzeige:      "Qwen3 4B (Standard)",
		Groesse:      "4B",
		GroesseGB:    2.5,
		GroesseText:  "ca. 2,5 GB (ungefähr)",
		Rolle:        "standard",
		Lizenz:       "Apache-2.0",
		Beschreibung: "Unsere Empfehlung: Führt Befehle am zuverlässigsten aus und braucht am wenigsten Grafikspeicher.",
	},
	{
		// Die Fassung ohne Bildteil: In der Ollama-Bibliothek haengt er dran und
		// kostet rund 1 GB mehr. Etwa 1,6 GB der Datei (Worttabellen je Schicht)
		// bleiben im Arbeitsspeicher und belasten die Grafikkarte nicht.
		ID:           "wingvox-nemotron-bolt:e4b",
		Quelle:       "huggingface.co/lmstudio-community/NVIDIA-Nemotron-3.5-Bolt-E4B-GGUF:Q4_K_M",
		Vorlage:      "gemma4",
		Anzeige:      "Nemotron 3.5 Bolt (erzählt am besten)",
		Groesse:      "4B",
		GroesseGB:    6.2,
		GroesseText:  "ca. 6,2 GB (ungefähr)",
		Rolle:        "erzaehler",
		Lizenz:       "OpenMDW-1.1",
		Beschreibung: "Für Spielfiguren gemacht: Gespräche ergeben mehr Sinn. Braucht zusätzlich etwa 4 GB freien Arbeitsspeicher.",
	},
	{
		ID:           "qwen3.5:4b-q4_K_M",
		Anzeige:      "Qwen3.5 4B (mit Bildern)",
		Groesse:      "4B",
		GroesseGB:    3.4,
		GroesseText:  "ca. 3,4 GB (ungefähr)",
		Rolle:        "bilder",
		Lizenz:       "Apache-2.0",
		Beschreibung: "Kann auch auf den Bildschirm schauen. Antwortet langsamer und braucht mehr Grafikspeicher.",
	},
	{
		ID:           "qwen3.5:2b-q4_K_M",
		Anzeige:      "Qwen3.5 2B (nur im Notfall)",
		Groesse:      "2B",
		GroesseGB:    1.9,
		GroesseText:  "ca. 1,9 GB (ungefähr)",
		Rolle:        "klein",
		Lizenz:       "Apache-2.0",
		Beschreibung: "Sehr klein. Versteht Befehle deutlich schlechter als die 4B-Modelle.",
		Veraltet:     true, // fuehrte im Funktest kaum Befehle aus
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

// StandardModell liefert das empfohlene Modell (Qwen3 4B: bestes Ergebnis im Funktest).
func StandardModell() Modell {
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

// Ab grakaFuerModellGB passt das Standardmodell auf die Grafikkarte, unter
// grakaFuerNebenherGB wird es neben dem Spiel eng. Mit 16 GB (die sich je nach
// Treiber als 15 melden) ist es neben dem Spiel erprobt.
const (
	grakaFuerModellGB   = 8
	grakaFuerNebenherGB = 15
)

// GrakaReicht sagt, ob ein Modell neben dem Spiel auf die Grafikkarte passt.
func GrakaReicht(vramGB int, bekannt bool) bool { return bekannt && vramGB >= grakaFuerModellGB }

// EmpfehlungFuer waehlt anhand des erkannten Grafikspeichers (GB). Der
// Prozessor ist nur der Notbehelf: Dort dauern Antworten schnell Minuten.
// Passt auf der Karte nicht alles, teilt Ollama selbst zwischen beiden auf.
func EmpfehlungFuer(vramGB int, bekannt bool) Empfehlung {
	e := Empfehlung{Modell: StandardModell(), GrakaSchonen: "ausgewogen", GB: vramGB}
	switch {
	case !bekannt:
		e.GB, e.Muster = 0, "Wingvox konnte deine Grafikkarte nicht erkennen. Nimm am besten die kostenlose Anmeldung."
	case vramGB >= grakaFuerNebenherGB:
		e.Muster = "Deine Grafikkarte hat %d GB. Damit laufen Spiel und KI nebeneinander."
	case GrakaReicht(vramGB, bekannt):
		e.Muster = "Deine Grafikkarte hat %d GB. Damit passt die lokale KI. Ruckelt das Spiel, nimm lieber die kostenlose Anmeldung."
	default:
		e.GrakaSchonen = "leise"
		e.Muster = "Deine Grafikkarte hat nur %d GB. Hier wären Antworten sehr langsam. Nimm lieber die kostenlose Anmeldung."
	}
	return e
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
