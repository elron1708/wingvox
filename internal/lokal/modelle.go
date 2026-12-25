package lokal

import (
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
		Anzeige:      "Qwen3 4B Instruct 2507 (Alternative)",
		Groesse:      "4B",
		GroesseGB:    2.5,
		GroesseText:  "ca. 2,5 GB (ungefähr)",
		Rolle:        "standard-alt",
		Lizenz:       "Apache-2.0",
		Beschreibung: "Bewaehrte Qwen3-4B-Instruct-2507-Variante mit Werkzeug-Unterstützung, Q4_K_M.",
		Veraltet:     true,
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
		ID:           "qwen3.5:9b-q4_K_M",
		Anzeige:      "Qwen3.5 9B (für starke Grafikkarten)",
		Groesse:      "9B",
		GroesseGB:    6.6,
		GroesseText:  "ca. 6,6 GB (ungefähr)",
		Rolle:        "staerker",
		Lizenz:       "Apache-2.0",
		Warntext:     "Lohnt sich nur mit 24 GB Grafikspeicher oder mehr. Auf dem Prozessor antwortet es etwa halb so schnell wie das 4B-Modell.",
		Beschreibung: "Der große Bruder des 4B-Modells.",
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
	Text         string
}

// Das Spiel belegt im Flug selbst rund 12 GB Grafikspeicher. Ein Modell auf
// der Grafikkarte passt deshalb erst ab grakaFuerModellGB daneben.
const grakaFuerModellGB = 20

// ramFuerStandardGB: ab so viel Arbeitsspeicher passt das 4B-Modell neben das Spiel.
const ramFuerStandardGB = 24

// ramFuerGrossGB: ab hier passt Qwen4 35B (rund 21 GB geladen) neben das Spiel.
const ramFuerGrossGB = 60

// arbeitsspeicherGB ist fuer Tests austauschbar (0 = unbekannt).
var arbeitsspeicherGB = ArbeitsspeicherGB

// EmpfehlungFuer waehlt anhand des erkannten Grafikspeichers (GB):
//   - >= 20 GB: Qwen3.5 4B auf der Grafikkarte (ausgewogen)
//   - sonst CPU ("leise", 0 MB VRAM): Qwen3.5 4B, wenn genug Arbeitsspeicher
//     da ist, sonst das leichte 2B-Modell.
func EmpfehlungFuer(vramGB int, bekannt bool) Empfehlung {
	standard, leicht := StandardModell(), LeichtModell()
	if bekannt && vramGB >= grakaFuerModellGB {
		return Empfehlung{
			Modell:       standard,
			GrakaSchonen: "ausgewogen",
			Text:         "Grafikspeicher ca. " + itoa(vramGB) + " GB: " + standard.Anzeige + " läuft neben dem Spiel auf der Grafikkarte (schnellste Antworten).",
		}
	}
	graka := "Grafikspeicher unbekannt: "
	if bekannt {
		graka = "Grafikspeicher ca. " + itoa(vramGB) + " GB, den braucht das Spiel selbst: "
	}
	if ram := arbeitsspeicherGB(); ram >= ramFuerStandardGB {
		text := graka + standard.Anzeige + " auf dem Prozessor (0 MB VRAM, ca. 4 GB Arbeitsspeicher)."
		if ram >= ramFuerGrossGB {
			text += " Mit deinen " + itoa(ram) + " GB Arbeitsspeicher geht auch Qwen4 35B: deutlich klüger, aber 37 GB Download und langsamer."
		}
		return Empfehlung{Modell: standard, GrakaSchonen: "leise", Text: text}
	}
	return Empfehlung{
		Modell:       leicht,
		GrakaSchonen: "leise",
		Text:         graka + leicht.Anzeige + " auf dem Prozessor (0 MB VRAM).",
	}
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
