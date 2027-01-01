// Package lokal steuert den Lokal-Modus (Ollama) des Wingvoxs:
// eine eigene Ollama-Instanz auf 127.0.0.1:11435 mit KV-Cache-Tweaks,
// Modell-Katalog, Empfehlung, Grafikspeicher-/Spiel-Erkennung, Pull mit
// Fortschritt und Einrichtung.
package lokal

import "fmt"

const (
	// Host und Port der eigenen Instanz. Die Nutzer-Instanz auf 11434 bleibt unangetastet.
	Host = "127.0.0.1"
	Port = 11435
	// BasisURL ist die interne Adresse des Lokal-Profils.
	BasisURL = "http://127.0.0.1:11435"

	// ErzaehlerPort: Der Storyteller bekommt ein eigenes Ollama. In einem
	// gemeinsamen wuerfe jedes Modell das andere hinaus, und jeder Wechsel laedt
	// 19 GB neu.
	ErzaehlerPort     = 11436
	ErzaehlerBasisURL = "http://127.0.0.1:11436"
	// ErzaehlerKontext: Anleitung, Verlauf und Ereignisse des Storytellers waren in
	// einer Stunde bis 43000 Token lang. Bei diesem Modell kostet der Kontext kaum Speicher.
	ErzaehlerKontext = 65536

	// Feste Anfrage-Werte fuer den Lokal-Modus.
	NumCtx           = 8192
	NumCtxCPU        = 8192 // Regeln, alle Werkzeuge und Verlauf muessen hineinpassen
	KeepAliveSitzung = "30m"
)

// Fehler ist ein einfacher Fehler mit Titel und "Was du jetzt tust".
type Fehler struct {
	Titel  string
	WasTun string
}

func (f *Fehler) Error() string {
	if f.WasTun == "" {
		return f.Titel
	}
	return f.Titel + " Was du jetzt tust: " + f.WasTun
}

func fehlerf(titel, wasTun string) *Fehler {
	return &Fehler{Titel: titel, WasTun: wasTun}
}

func fehlerfFormat(format string, args ...any) *Fehler {
	return &Fehler{Titel: fmt.Sprintf(format, args...)}
}
