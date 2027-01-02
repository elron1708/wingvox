package spielsim

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"galaxyspar/internal/companion"
	"galaxyspar/internal/config"
	"galaxyspar/internal/provider"
)

// Ergebnis eines Schritts. Leerer Fehler heisst bestanden.
type Ergebnis struct {
	Runde, Schritt, Satz, Fehler string
	Sekunden                     float64
	Rufe                         []Ruf
}

func (e Ergebnis) String() string {
	z := "richtig"
	if e.Fehler != "" {
		z = "FALSCH "
	}
	s := fmt.Sprintf("%s %5.1f s  %s / %s: %s", z, e.Sekunden, e.Runde, e.Schritt, e.Satz)
	if e.Fehler != "" {
		s += "\n      " + e.Fehler
	}
	for _, r := range e.Rufe {
		s += "\n      " + r.String()
	}
	return s
}

// Spiele laesst einen Begleiter mit diesem Modell eine Runde spielen, gefuehrt
// wie jede lokale KI.
func Spiele(ctx context.Context, r Runde, modell provider.ChatModel, name, ordner string, zeigen func(Ergebnis)) error {
	return spiele(ctx, r, modell, name, ordner, nil, zeigen)
}

// SpieleFrei gibt der KI Einladung und Werkzeuge ungefiltert, wie einer grossen
// KI im Internet: Sie entscheidet selbst, was sie nachsieht und befiehlt.
func SpieleFrei(ctx context.Context, r Runde, modell provider.ChatModel, name, ordner string, e *Einladung, zeigen func(Ergebnis)) error {
	return spiele(ctx, r, modell, name, ordner, e, zeigen)
}

func spiele(ctx context.Context, r Runde, modell provider.ChatModel, name, ordner string, frei *Einladung, zeigen func(Ergebnis)) error {
	ctx, ende := context.WithCancel(ctx)
	defer ende()
	w := Neu()
	w.Einladung = frei
	if r.Vorher != nil {
		r.Vorher(w)
	}
	wartet := make(chan struct{}, 64)
	w.ruhig = func() { wartet <- struct{}{} }
	cfg := config.Default()
	cfg.Anbieter, cfg.Modell, cfg.BegleiterName = "ollama", name, "Kim"
	if frei != nil {
		cfg.Anbieter, cfg.LokalFrei = "custom", true
	}
	cfg.StorytellerAktiv, cfg.BildschirmAnsehen = false, w.Helfer
	c, err := companion.New(cfg, w, modell)
	if err != nil {
		return err
	}
	c.SetzeKonfigurationspfad(filepath.Join(ordner, "config.json"))
	if err := c.Start(ctx); err != nil {
		return err
	}
	defer c.Stop()
	geduld := 5 * time.Minute
	if frei != nil { // die ganze Einladung auf dem Prozessor zu lesen dauert
		geduld = 20 * time.Minute
	}
	ruhe := func() error {
		select {
		case <-wartet:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(geduld):
			return fmt.Errorf("%s: der Begleiter kam nicht zurück", r.Name)
		}
	}
	if err := ruhe(); err != nil {
		return err
	}
	for _, s := range r.Schritte {
		w.nimmRufe()
		beginn := time.Now()
		if s.Tu != nil {
			s.Tu(w)
		} else {
			w.Sagt(s.Satz)
		}
		if err := ruhe(); err != nil {
			return err
		}
		e := Ergebnis{Runde: r.Name, Schritt: s.Name, Satz: s.Satz, Sekunden: time.Since(beginn).Seconds(), Rufe: w.nimmRufe()}
		l := Lage{Welt: w, Befehl: map[int]string{}, Rufe: e.Rufe}
		for _, ruf := range e.Rufe {
			switch {
			case !ruf.OK:
			case ruf.Name == "show":
			case ruf.Name == "say":
				l.Gesagt = strings.TrimSpace(l.Gesagt + " " + fmt.Sprint(ruf.Args["text"]))
			case ruf.Args["after"] != true || l.Befehl[ganz(ruf.Args["ship"])] == "": // der erste Befehl zaehlt, was danach kommt nur ohne ihn
				l.Befehl[ganz(ruf.Args["ship"])] = fmt.Sprint(ruf.Args["order"])
			}
		}
		w.mu.Lock()
		w.gefragt = false
		w.gesprochen = time.Time{} // zwischen zwei Schritten vergeht im Spiel mehr Zeit
		w.mu.Unlock()
		e.Fehler = s.Pruefe(l)
		zeigen(e)
	}
	return nil
}
