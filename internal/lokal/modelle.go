package lokal

import (
	"fmt"
	"slices"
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
	// Quelle ist die Adresse bei Hugging Face. Von dort wird geladen und das Modell
	// dann unter ID angelegt. Ueberholte Modelle haben keine mehr. Nur Ablagen
	// nehmen, die ausser der GGUF keine eigenen Dateien "template" oder "params"
	// enthalten: An denen scheitert der Download von Ollama.
	Quelle  string
	Vorlage string // RENDERER und PARSER von Ollama, leer: Vorlage der Quelle
}

// Katalog der erlaubten Modelle. Alles ueber 8B ist neben dem
// Spiel zu gross; Q4_K_M als Standard.
var Katalog = []Modell{
	{
		// Der kleine Bruder von Nemotron E4B. Die offizielle Ablage von NVIDIA bringt
		// einen Bildteil mit, der rund 1 GB auf der Grafikkarte kostet, diese nicht.
		// Rund die Haelfte der Datei (Worttabellen) bleibt im Arbeitsspeicher.
		ID:           nemotronKleinID,
		Quelle:       "huggingface.co/mradermacher/NVIDIA-Nemotron-3.5-Bolt-E2B-BF16-i1-GGUF:Q4_K_M",
		Vorlage:      "gemma4",
		Anzeige:      "Nemotron 3.5 Bolt klein (ab 8 GB Grafikspeicher)",
		Groesse:      "2B",
		GroesseGB:    3.4,
		GroesseText:  "ca. 3,4 GB (ungefähr)",
		Rolle:        "standard",
		Lizenz:       "OpenMDW-1.1",
		Beschreibung: "Für Grafikkarten ab 8 GB: schnell und braucht wenig Grafikspeicher. Bestätigt Befehle mit festen Sätzen. Braucht zusätzlich etwa 2 GB freien Arbeitsspeicher.",
	},
	{
		ID:           "qwen3:4b-instruct-2507-q4_K_M",
		Quelle:       "huggingface.co/lmstudio-community/Qwen3-4B-Instruct-2507-GGUF:Q4_K_M",
		Anzeige:      "Qwen3 4B (klein, ab 8 GB Grafikspeicher)",
		Groesse:      "4B",
		GroesseGB:    2.5,
		GroesseText:  "ca. 2,5 GB (ungefähr)",
		Rolle:        "klein",
		Lizenz:       "Apache-2.0",
		Beschreibung: "Kleiner Download, versteht frei gesprochene Sätze aber schlechter als Nemotron und braucht mehr Grafikspeicher als das kleine Nemotron.",
	},
	{
		// Empfehlung neben dem Spiel ab 16 GB: Damit sind die Hilfen fuer die lokale
		// KI abgestimmt und im Spiel erprobt. Die Fassung ohne Bildteil: In der Ollama-Bibliothek haengt er dran und
		// kostet rund 1 GB mehr. Etwa 1,6 GB der Datei (Worttabellen je Schicht)
		// bleiben im Arbeitsspeicher und belasten die Grafikkarte nicht.
		ID:           nemotronID,
		Quelle:       "huggingface.co/lmstudio-community/NVIDIA-Nemotron-3.5-Bolt-E4B-GGUF:Q4_K_M",
		Vorlage:      "gemma4",
		Anzeige:      "Nemotron 3.5 Bolt (ab 16 GB Grafikspeicher)",
		Groesse:      "4B",
		GroesseGB:    6.2,
		GroesseText:  "ca. 6,2 GB (ungefähr)",
		Rolle:        "erzaehler",
		Lizenz:       "OpenMDW-1.1",
		Beschreibung: "Für Grafikkarten ab 16 GB: versteht frei gesprochene Befehle, und Gespräche ergeben mehr Sinn. Braucht zusätzlich etwa 4 GB freien Arbeitsspeicher.",
	},
	{
		// Nur fuer den Storyteller. Dasselbe Modell hat in Dans Runde ueber einen
		// Dienst im Internet erzaehlt. Pro Wort rechnet nur ein kleiner Teil,
		// darum geht es auch, wenn ein Stueck im Arbeitsspeicher liegt.
		ID:           ErzaehlerModellID,
		Quelle:       "huggingface.co/bartowski/NVIDIA-Nemotron-3.5-Lightning-30B-A3B-GGUF:IQ4_NL",
		Vorlage:      "nemotron-3-nano",
		Anzeige:      "Nemotron 3.5 Lightning 30B (Storyteller)",
		Groesse:      "30B",
		GroesseGB:    18.9,
		GroesseText:  "ca. 19 GB (ungefähr)",
		Rolle:        rolleGeschichte,
		Lizenz:       "OpenMDW-1.1",
		Beschreibung: "Großes Modell nur für den Storyteller.",
	},
	{
		// Ein Modell fuer alles auf Karten mit 24 GB: Neben dem Spiel (bis 12 GB)
		// bleiben dort rund 10 GB, das grosse oben passt dann nicht mehr.
		ID:           AllesModell24ID,
		Quelle:       "huggingface.co/google/gemma-4-12B-it-qat-q4_0-gguf:Q4_0",
		Vorlage:      "gemma4",
		Anzeige:      "Gemma 4 12B (Crew und Storyteller)",
		Groesse:      "12B",
		GroesseGB:    7.2,
		GroesseText:  "ca. 7 GB (ungefähr)",
		Rolle:        rolleGeschichte,
		Lizenz:       "Apache-2.0",
		Beschreibung: "Ein Modell für Crew und Storyteller auf Grafikkarten mit 24 GB.",
	},
	{
		// Laeuft ohne Ollama-Ablage, siehe qwen4.go. Spielt frei mit der Einladung
		// des Spiels, statt gefuehrt zu werden.
		ID:           Qwen4ID,
		Anzeige:      "Qwen4 35B (ab 32 GB Arbeitsspeicher)",
		Groesse:      "35B",
		GroesseGB:    23.9,
		GroesseText:  "ca. 24 GB (ungefähr)",
		Rolle:        "frei",
		Lizenz:       "Apache-2.0",
		Beschreibung: "Versteht dich am besten und entscheidet selbst wie eine große KI im Internet. Läuft mit Grafikkarten von NVIDIA am schnellsten, mit AMD langsamer und noch nicht auf einer echten Karte geprüft. Ist neben dem Spiel zu wenig Arbeitsspeicher frei, übernimmt automatisch Nemotron. Die erste Antwort nach dem Verbinden dauert länger, auf schwächeren PCs auch Minuten.",
	},
	{
		ID:           "qwen3.5:4b-q4_K_M",
		Quelle:       "huggingface.co/lmstudio-community/Qwen3.5-4B-GGUF:Q4_K_M",
		Vorlage:      "qwen3.5",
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
		if m.Rolle != rolleGeschichte && (!m.Veraltet || installiert(m.ID)) {
			out = append(out, m)
		}
	}
	return out
}

// EigeneModelle sind die geladenen, die nicht aus dem Katalog stammen
// (Meldung 18 auf GitHub). Die Zwischennamen der Downloads gehoeren nicht dazu.
func EigeneModelle(geladen []string) (out []string) {
	for _, id := range geladen {
		bekannt := strings.Contains(strings.ToLower(id), "embed") // beantwortet keine Saetze
		for _, m := range Katalog {
			bekannt = bekannt || m.ID == id || m.Quelle != "" && strings.EqualFold(strings.TrimSuffix(m.Quelle, ":latest"), strings.TrimSuffix(id, ":latest"))
		}
		if !bekannt && !ModellVorhanden(out, id) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// ErzaehlerModellID ist das Modell fuer die Geschichte auf dem eigenen PC.
const ErzaehlerModellID = "wingvox-nemotron-lightning:30b"

// AllesModell24ID uebernimmt auf Karten mit 24 GB Crew und Storyteller.
const AllesModell24ID = "wingvox-gemma4:12b"

// ErzaehlerModellFuer waehlt das Modell, das neben das Spiel auf die Karte passt.
func ErzaehlerModellFuer(vramGB int, bekannt bool) Modell {
	id := ErzaehlerModellID
	if bekannt && vramGB >= 22 && vramGB < 30 {
		id = AllesModell24ID
	}
	m, _ := ModellNachID(id)
	return m
}

// ErzaehlerModell liest, welches Modell eingestellt ist. Bis 1.5.29 gab es nur eines.
func ErzaehlerModell(eingestellt string) string {
	if eingestellt == AllesModell24ID {
		return eingestellt
	}
	return ErzaehlerModellID
}

const rolleGeschichte = "geschichte"

// FuerGeschichte sagt, ob ein Modell nur dem Storyteller dient.
func (m Modell) FuerGeschichte() bool { return m.Rolle == rolleGeschichte }

// ErzaehlerRat sagt, wie gut die Karte fuer den Storyteller auf dem PC reicht.
// Der erste Wert ist ein Textmuster, in das die GB eingesetzt werden.
func ErzaehlerRat(vramGB int, bekannt bool) (muster string, passt bool) {
	switch {
	case !bekannt:
		return "Wingvox konnte deine Grafikkarte nicht erkennen. Empfohlen sind mindestens 24 GB Grafikspeicher und 32 GB Arbeitsspeicher.", false
	case vramGB >= 30:
		return "Deine Grafikkarte hat %d GB. Das große Modell übernimmt Crew und Storyteller. Passt es neben dem Spiel nicht ganz auf die Karte, liegt der Rest im Arbeitsspeicher.", true
	case vramGB >= 22:
		return "Deine Grafikkarte hat %d GB. Ein mittleres Modell übernimmt Crew und Storyteller und soll neben das Spiel auf die Karte passen.", true
	}
	return "Deine Grafikkarte hat %d GB. Das Modell liegt dann fast ganz im Arbeitsspeicher: Der Storyteller wird langsam, und das Spiel kann ruckeln.", false
}

// EinModellReicht sagt, ob das grosse Modell neben dem Spiel auf die Karte passt
// und darum auch die Crew uebernimmt. Auf kleineren Karten liegt ein Teil davon im
// Arbeitsspeicher, dann antwortet der Crew das kleine schneller.
func EinModellReicht(id string, vramGB int, bekannt bool) bool {
	return bekannt && (vramGB >= 30 || vramGB >= 22 && id == AllesModell24ID)
}

// StandardModell liefert das kleine Modell, das auch auf Karten mit 8 GB passt.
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

// nemotronID ist das Modell fuer Karten, auf die es neben das Spiel passt.
const nemotronID = "wingvox-nemotron-bolt:e4b"

// nemotronKleinID ist das Standardmodell fuer alle kleineren Karten.
const nemotronKleinID = "wingvox-nemotron-bolt:e2b"

// FesteBestaetigung sagt, ob Wingvox ausgefuehrte Befehle selbst bestaetigt. Das
// kleine Nemotron verwechselt dabei, wer kommt und wer gemeint ist.
// Das grosse Modell sprach in der Probe die Schiffe an statt den Spieler.
func FesteBestaetigung(id string) bool {
	id = strings.TrimSpace(id)
	return id == nemotronKleinID || id == ErzaehlerModellID
}

// EmpfehlungFuer waehlt anhand des erkannten Grafikspeichers (GB). Der
// Prozessor ist nur der Notbehelf: Dort dauern Antworten schnell Minuten.
// Passt auf der Karte nicht alles, teilt Ollama selbst zwischen beiden auf.
func EmpfehlungFuer(vramGB int, bekannt bool) Empfehlung {
	e := Empfehlung{Modell: StandardModell(), GrakaSchonen: "ausgewogen", GB: vramGB}
	switch {
	case !bekannt:
		e.GB, e.Muster = 0, "Wingvox konnte deine Grafikkarte nicht erkennen. Du kannst die KI auf dem PC oder einen Dienst im Internet benutzen."
	case vramGB >= grakaFuerNebenherGB:
		if m, ok := ModellNachID(nemotronID); ok {
			e.Modell = m
		}
		e.Muster = "Deine Grafikkarte hat %d GB. Damit laufen Spiel und KI meist nebeneinander. Ruckelt das Spiel, kannst du zu einem Dienst im Internet wechseln."
	case GrakaReicht(vramGB, bekannt):
		e.Muster = "Deine Grafikkarte hat %d GB. Damit passt die lokale KI. Ruckelt das Spiel, kannst du zu einem Dienst im Internet wechseln."
	default:
		e.GrakaSchonen = "leise"
		e.Muster = "Deine Grafikkarte hat nur %d GB. Hier wären Antworten sehr langsam. Mit einem Dienst im Internet rechnet dein PC nicht selbst."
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
