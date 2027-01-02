package lokal

import "strings"

// Speicherlage ist der gemessene Stand der Grafikkarte: was Spiel, Windows und
// alle anderen Programme zusammen gerade belegen.
type Speicherlage struct {
	BelegtGB, GesamtGB float64
}

// luftGB bleibt frei, damit Spiel und Windows nicht sofort auslagern muessen.
const luftGB = 0.3

// BedarfGB schaetzt, was ein Modell samt Verlauf auf der Grafikkarte belegt.
func BedarfGB(id string) float64 {
	switch strings.TrimSpace(id) {
	case nemotronID:
		return 3 // Worttabellen bleiben im Arbeitsspeicher
	case Qwen4ID:
		return 3.6
	case nemotronKleinID:
		return 2.1 // auf dem Prozessor gemessen, auf einer Karte noch nicht
	}
	if m, ok := ModellNachID(id); ok {
		return m.GroesseGB + 0.8
	}
	return BedarfGB(nemotronKleinID)
}

// Knapp sagt, ob das Modell nicht mehr neben alles andere passt. Laedt man es
// trotzdem, verdraengt es Teile des Spiels, und die Bildrate bricht ein.
func (l Speicherlage) Knapp(id string) bool {
	return l.GesamtGB > 0 && l.GesamtGB-l.BelegtGB < BedarfGB(id)+luftGB
}

// Voll sagt, ob die Karte mit geladenem Modell am Anschlag ist.
func (l Speicherlage) Voll() bool {
	return l.GesamtGB > 0 && l.GesamtGB-l.BelegtGB < l.GesamtGB*0.05
}
