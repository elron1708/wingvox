// Package spielwache beobachtet den Spielprozess und meldet, wann der
// Begleiter automatisch gestartet bzw. sauber getrennt werden soll.
package spielwache

import "sync"

// Aktion beschreibt, was die Oberflaeche nach einem Prueflauf tun soll.
type Aktion int

const (
	Nichts Aktion = iota
	BegleiterStarten
	BegleiterStoppen
)

// Wache ist eine kleine Zustandsmaschine, die unabhaengig von Windows testbar
// ist. spielLaeuft wird von aussen gesetzt.
type Wache struct {
	mu          sync.Mutex
	spielLaeuft func() bool
	aktiv       bool
	spielWarAn  bool
}

// Neu erstellt eine Wache.
func Neu(spielLaeuft func() bool) *Wache {
	return &Wache{spielLaeuft: spielLaeuft}
}

// SetzeAktiv schaltet die Ueberwachung ein oder aus.
func (w *Wache) SetzeAktiv(aktiv bool) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.aktiv == aktiv {
		return
	}
	w.aktiv = aktiv
	if !aktiv {
		w.spielWarAn = false
	}
}

// Aktiv meldet, ob die Ueberwachung eingeschaltet ist.
func (w *Wache) Aktiv() bool {
	if w == nil {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.aktiv
}

// Pruefe fragt den Spielzustand ab und liefert die passende Aktion.
func (w *Wache) Pruefe() Aktion {
	if w == nil {
		return Nichts
	}
	w.mu.Lock()
	if !w.aktiv || w.spielLaeuft == nil {
		w.mu.Unlock()
		return Nichts
	}
	spielLaeuft := w.spielLaeuft
	w.mu.Unlock()
	an := spielLaeuft()
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.aktiv {
		return Nichts
	}
	if an && !w.spielWarAn {
		w.spielWarAn = true
		return BegleiterStarten
	}
	if !an && w.spielWarAn {
		w.spielWarAn = false
		return BegleiterStoppen
	}
	return Nichts
}
