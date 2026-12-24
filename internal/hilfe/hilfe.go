// Package hilfe fuehrt den Erste-Hilfe-Assistenten aus: der Reihe nach werden
// die wichtigsten Voraussetzungen geprueft, kleine Probleme automatisch
// repariert und am Ende steht eine klare Ansage ("Alles bereit" oder der eine
// fehlende Schritt).
package hilfe

import (
	"context"
	"strings"
)

// Status eines Pruefschritts.
type Status int

const (
	// StatusOK bedeutet: Pruefung bestanden.
	StatusOK Status = iota
	// StatusWarnung bedeutet: eingeschraenkt, aber kein harter Fehler.
	StatusWarnung
	// StatusFehler bedeutet: Schritt fehlt noch oder ist fehlgeschlagen.
	StatusFehler
)

// Symbol liefert das Haekchen/Warnzeichen fuer die Anzeige.
func (s Status) Symbol() string {
	switch s {
	case StatusOK:
		return "✓"
	case StatusWarnung:
		return "⚠"
	default:
		return "✗"
	}
}

// Schritt ist ein einzelnes Pruefergebnis.
type Schritt struct {
	Titel  string
	Status Status
	Text   string
}

// Zeile liefert die fertige Anzeigezeile mit Haekchen/Warnung.
func (s Schritt) Zeile() string {
	text := strings.TrimSpace(s.Text)
	if text == "" {
		return s.Status.Symbol() + " " + s.Titel
	}
	return s.Status.Symbol() + " " + s.Titel + " — " + text
}

// Ergebnis ist das Gesamtergebnis der Pruefung.
type Ergebnis struct {
	Schritte         []Schritt
	AllesBereit      bool
	FehlenderSchritt string
}

// Pruefung bündelt die einzelnen Pruef- und Reparaturschritte. Die Funktionen
// werden von der Oberflaeche bzw. im Selbsttest gesetzt.
type Pruefung struct {
	// T uebersetzt Anzeigetexte in die gewaehlte Sprache (nil = Deutsch).
	T func(string) string

	SpielFinden func() (string, error)

	SchluesselTest func(ctx context.Context) error
	ModellTest     func(ctx context.Context) error

	LokalModus      bool
	LokalPruefen    func(ctx context.Context) error
	LokalNeuStarten func(ctx context.Context) error

	VerbindungTest func(ctx context.Context) error
}

// FuehreAus fuehrt alle Pruefschritte der Reihe nach aus. fortschritt wird
// nach jedem (auch nachtraeglich aktualisierten) Schritt mit dessen Index
// aufgerufen, damit die Oberflaeche sofort anzeigen kann.
func FuehreAus(ctx context.Context, p Pruefung, fortschritt func(index int, s Schritt)) Ergebnis {
	if ctx == nil {
		ctx = context.Background()
	}
	tr := func(text string) string {
		if p.T != nil {
			return p.T(text)
		}
		return text
	}
	var schritte []Schritt
	setze := func(index int, s Schritt) {
		if index < len(schritte) {
			schritte[index] = s
		} else {
			for len(schritte) < index {
				schritte = append(schritte, Schritt{})
			}
			schritte = append(schritte, s)
		}
		if fortschritt != nil {
			fortschritt(index, s)
		}
	}

	// 1. Spiel gefunden?
	spielTitel := tr("Spiel gefunden?")
	if p.SpielFinden == nil {
		setze(0, Schritt{Titel: spielTitel, Status: StatusWarnung, Text: tr("Spielordner konnte nicht geprüft werden.")})
	} else if pfad, err := p.SpielFinden(); err != nil {
		setze(0, Schritt{Titel: spielTitel, Status: StatusFehler, Text: tr("Nicht gefunden. Wähle unter „Mehr Einstellungen“ den Spielordner.")})
	} else if strings.TrimSpace(pfad) == "" {
		setze(0, Schritt{Titel: spielTitel, Status: StatusFehler, Text: tr("Nicht gefunden. Wähle unter „Mehr Einstellungen“ den Spielordner.")})
	} else {
		setze(0, Schritt{Titel: spielTitel, Status: StatusOK, Text: pfad})
	}

	// 2. Schluessel gueltig (Mini-Testanfrage)?
	schluesselTitel := tr("Schlüssel gültig? (Mini-Testanfrage)")
	if p.LokalModus {
		setze(1, Schritt{Titel: schluesselTitel, Status: StatusOK, Text: tr("Lokal-Modus: kein Schlüssel nötig.")})
	} else if p.SchluesselTest == nil {
		setze(1, Schritt{Titel: schluesselTitel, Status: StatusWarnung, Text: tr("Nicht geprüft.")})
	} else if err := p.SchluesselTest(ctx); err != nil {
		setze(1, Schritt{Titel: schluesselTitel, Status: StatusFehler, Text: kurz(err.Error())})
	} else {
		setze(1, Schritt{Titel: schluesselTitel, Status: StatusOK, Text: tr("Der Anbieter hat geantwortet.")})
	}

	// 3. Modell/Anbieter erreichbar?
	modellTitel := tr("Modell/Anbieter erreichbar?")
	modellSetzen := func() {
		if p.ModellTest == nil {
			setze(2, Schritt{Titel: modellTitel, Status: StatusWarnung, Text: tr("Nicht geprüft.")})
		} else if err := p.ModellTest(ctx); err != nil {
			setze(2, Schritt{Titel: modellTitel, Status: StatusFehler, Text: kurz(err.Error())})
		} else {
			setze(2, Schritt{Titel: modellTitel, Status: StatusOK, Text: tr("Modell antwortet.")})
		}
	}
	modellSetzen()

	// 4. Lokale KI laeuft (falls Lokal-Modus)? Bei Bedarf neu starten.
	lokalTitel := tr("Lokale KI läuft (falls Lokal-Modus)?")
	lokalNeuGestartet := false
	if !p.LokalModus {
		setze(3, Schritt{Titel: lokalTitel, Status: StatusOK, Text: tr("Nicht im Lokal-Modus – nicht nötig.")})
	} else if p.LokalPruefen == nil && p.LokalNeuStarten == nil {
		setze(3, Schritt{Titel: lokalTitel, Status: StatusWarnung, Text: tr("Nicht geprüft.")})
	} else {
		var lokalErr error
		if p.LokalPruefen != nil {
			lokalErr = p.LokalPruefen(ctx)
		}
		if lokalErr == nil && p.LokalPruefen != nil {
			setze(3, Schritt{Titel: lokalTitel, Status: StatusOK, Text: tr("Ollama-Instanz antwortet.")})
		} else if p.LokalNeuStarten != nil {
			if neuErr := p.LokalNeuStarten(ctx); neuErr != nil {
				setze(3, Schritt{Titel: lokalTitel, Status: StatusFehler, Text: tr("Ollama-Instanz antwortet nicht: ") + kurz(neuErr.Error())})
			} else {
				if p.LokalPruefen != nil {
					lokalErr = p.LokalPruefen(ctx)
				} else {
					lokalErr = nil
				}
				if lokalErr == nil {
					lokalNeuGestartet = true
					setze(3, Schritt{Titel: lokalTitel, Status: StatusOK, Text: tr("Ollama-Instanz neu gestartet.")})
				} else {
					setze(3, Schritt{Titel: lokalTitel, Status: StatusFehler, Text: tr("Neu starten hat nicht geholfen: ") + kurz(lokalErr.Error())})
				}
			}
		} else {
			if lokalErr == nil {
				lokalErr = errLeer
			}
			setze(3, Schritt{Titel: lokalTitel, Status: StatusFehler, Text: tr("Ollama-Instanz antwortet nicht: ") + kurz(lokalErr.Error())})
		}
	}

	if lokalNeuGestartet {
		modellSetzen()
	}

	// 5. Verbindung zum Spiel (und ggf. neu aufbauen).
	verbindungTitel := tr("Verbindung zum Spiel?")
	if p.VerbindungTest == nil {
		setze(4, Schritt{Titel: verbindungTitel, Status: StatusWarnung, Text: tr("Nicht geprüft.")})
	} else if err := p.VerbindungTest(ctx); err != nil {
		// Einmal neu versuchen (Verbindung neu aufbauen).
		if err2 := p.VerbindungTest(ctx); err2 == nil {
			setze(4, Schritt{Titel: verbindungTitel, Status: StatusOK, Text: tr("Verbindung neu aufgebaut.")})
		} else {
			setze(4, Schritt{Titel: verbindungTitel, Status: StatusFehler, Text: kurz(err.Error())})
		}
	} else {
		setze(4, Schritt{Titel: verbindungTitel, Status: StatusOK, Text: tr("Verbunden.")})
	}

	ergebnis := Ergebnis{Schritte: append([]Schritt(nil), schritte...)}
	ergebnis.AllesBereit = true
	for _, s := range schritte {
		if s.Status == StatusFehler {
			ergebnis.AllesBereit = false
			ergebnis.FehlenderSchritt = s.Titel + ": " + s.Text
			break
		}
	}
	return ergebnis
}

type leerError struct{}

func (leerError) Error() string { return "keine Antwort" }

var errLeer error = leerError{}

func kurz(text string) string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\n", " "))
	if r := []rune(text); len(r) > 220 {
		return string(r[:220]) + " …"
	}
	return text
}
