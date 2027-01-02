// Package reihe laesst Crew und Storyteller nacheinander an das lokale Modell.
package reihe

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"
)

// Crew und Storyteller teilen sich ein lokales Modell, es beantwortet eine Anfrage
// nach der anderen. Dan musste am 2.1.2027 eine Minute warten, weil sich RED und der
// Storyteller zwischen jede Nachfrage von Nova schoben. Darum kommt zuerst dran, wen
// der Spieler gerade angesprochen hat; was sonst laeuft, bricht ab und faengt danach
// von vorn an.
type Reihe struct {
	mu      sync.Mutex
	laeuft  *platz
	wartend []*platz
	spieler map[*Teilnehmer]time.Time // wem der Spieler gerade zuhoert, bis wann hoechstens
}

// Teilnehmer ist ein Begleiter oder der Storyteller.
type Teilnehmer struct{ _ byte }

type platz struct {
	wer  *Teilnehmer
	dran chan struct{}
	ab   context.CancelCauseFunc
}

// Laenger haelt ein Gespraech die anderen nicht auf.
const Vorrang = 90 * time.Second

var errVerdraengt = errors.New("der Spieler hat jemand anderen angesprochen")

func Neu() *Reihe { return &Reihe{spieler: map[*Teilnehmer]time.Time{}} }

// Mit ruft f auf, sobald wer an der Reihe ist, und noch einmal, wenn ein Funkspruch
// dazwischenkam.
func (r *Reihe) Mit(ctx context.Context, wer *Teilnehmer, f func(context.Context) error) error {
	for {
		innen, ab := context.WithCancelCause(ctx)
		p := &platz{wer: wer, dran: make(chan struct{}), ab: ab}
		r.mu.Lock()
		r.wartend = append(r.wartend, p)
		r.weiter()
		r.mu.Unlock()
		select {
		case <-p.dran:
		case <-ctx.Done():
			r.raus(p)
			ab(nil)
			return ctx.Err()
		}
		err := f(innen)
		verdraengt := errors.Is(context.Cause(innen), errVerdraengt)
		r.raus(p)
		ab(nil)
		if err == nil || !verdraengt || ctx.Err() != nil {
			return err
		}
	}
}

func (r *Reihe) raus(p *platz) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.laeuft == p {
		r.laeuft = nil
	}
	r.wartend = slices.DeleteFunc(r.wartend, func(w *platz) bool { return w == p })
	r.weiter()
}

// weiter laesst den Naechsten heran. Der Aufrufer haelt mu.
func (r *Reihe) weiter() {
	if r.laeuft != nil || len(r.wartend) == 0 {
		return
	}
	i := slices.IndexFunc(r.wartend, func(p *platz) bool { return r.angesprochen(p.wer) })
	if i < 0 {
		if r.jemandAngesprochen() {
			return // er schlaegt gerade etwas nach und fragt gleich weiter
		}
		i = 0
	}
	r.laeuft = r.wartend[i]
	r.wartend = slices.Delete(r.wartend, i, i+1)
	close(r.laeuft.dran)
}

func (r *Reihe) angesprochen(wer *Teilnehmer) bool {
	bis, ok := r.spieler[wer]
	return ok && time.Now().Before(bis)
}

func (r *Reihe) jemandAngesprochen() bool {
	for wer := range r.spieler {
		if r.angesprochen(wer) {
			return true
		}
	}
	return false
}

// SpielerSpricht gibt wer Vorrang, bis die zurueckgegebene Funktion laeuft.
func (r *Reihe) SpielerSpricht(wer *Teilnehmer, hoechstens time.Duration) func() {
	r.mu.Lock()
	r.spieler[wer] = time.Now().Add(hoechstens)
	if r.laeuft != nil && !r.angesprochen(r.laeuft.wer) {
		r.laeuft.ab(errVerdraengt)
	}
	r.mu.Unlock()
	nachsehen := time.AfterFunc(hoechstens+10*time.Millisecond, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.weiter()
	})
	return func() {
		nachsehen.Stop()
		r.mu.Lock()
		defer r.mu.Unlock()
		delete(r.spieler, wer)
		r.weiter()
	}
}
