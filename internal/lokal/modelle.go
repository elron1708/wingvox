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
}

// Katalog der erlaubten Modelle. Kein Gemma, kein 14B, Q4_K_M als Standard.
var Katalog = []Modell{
	{
		ID:           "qwen3.5:4b-q4_K_M",
		Anzeige:      "Qwen3.5 4B (Standard)",
		Groesse:      "4B",
		GroesseGB:    2.5,
		GroesseText:  "ca. 2,5 GB (ungefähr)",
		Rolle:        "standard",
		Lizenz:       "Apache-2.0",
		Beschreibung: "Standardmodell: schnell, Werkzeug-Unterstützung (tools) und Bilderkennung (vision), Q4_K_M.",
	},
	{
		ID:           "qwen3.5:2b-q4_K_M",
		Anzeige:      "Qwen3.5 2B (Extra leicht, neben dem Spiel)",
		Groesse:      "2B",
		GroesseGB:    1.5,
		GroesseText:  "ca. 1,5 GB (ungefähr)",
		Rolle:        "leicht",
		Lizenz:       "Apache-2.0",
		Beschreibung: "Tool-Empfehlung für neben dem Spiel: extra leicht (~1,5 GB), läuft auch auf CPU flüssig und unterstützt Werkzeuge (tools) sowie Bilderkennung (vision).",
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
	},
	{
		ID:           "qwen3:8b-q4_K_M",
		Anzeige:      "Qwen3 8B (Stärker)",
		Groesse:      "8B",
		GroesseGB:    5.2,
		GroesseText:  "ca. 5,2 GB (ungefähr)",
		Rolle:        "staerker",
		Lizenz:       "Apache-2.0",
		Warntext:     "Stärker, aber langsamer und belastet die Grafikkarte deutlich mehr. Braucht mindestens 16 GB Grafikspeicher; sonst besser bei 4B bleiben.",
		Beschreibung: "Stärkeres Qwen3-8B-Modell, Q4_K_M. Nur bei genug Grafikspeicher empfehlenswert.",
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
	},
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

// EmpfehlungFuer waehlt anhand des erkannten Grafikspeichers (GB):
//   - >= 16 GB: 8B anbieten (ausgewogen, GPU)
//   - <= 12 GB oder unbekannt: Qwen3.5 2B (Vision + Tools) auf CPU ("leise", 0 MB VRAM),
//     da das Spiel selbst im Flug bereits fast 12 GB VRAM belegt.
func EmpfehlungFuer(vramGB int, bekannt bool) Empfehlung {
	leicht := LeichtModell()
	var staerker Modell
	for _, m := range Katalog {
		if m.Rolle == "staerker" {
			staerker = m
			break
		}
	}
	if !bekannt {
		return Empfehlung{
			Modell:       leicht,
			GrakaSchonen: "leise",
			Text:         "Grafikspeicher unbekannt: " + leicht.Anzeige + " auf der CPU (leise, 0 MB VRAM).",
		}
	}
	switch {
	case vramGB >= 16:
		return Empfehlung{
			Modell:       staerker,
			GrakaSchonen: "ausgewogen",
			Text:         "Grafikspeicher ca. " + itoa(vramGB) + " GB: " + staerker.Anzeige + " wird angeboten (ausgewogen, GPU). " + staerker.Warntext,
		}
	default:
		return Empfehlung{
			Modell:       leicht,
			GrakaSchonen: "leise",
			Text:         "Grafikspeicher ca. " + itoa(vramGB) + " GB: " + leicht.Anzeige + " auf der CPU (leise, 0 MB VRAM – lässt der Grafikkarte vollen Platz fürs Spiel).",
		}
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
