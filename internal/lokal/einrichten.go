package lokal

import (
	"context"
	"strings"
	"sync/atomic"
	"time"

	"galaxyspar/internal/config"
)

// spielWachIntervall bestimmt, wie oft waehrend eines Downloads geprueft wird,
// ob das Spiel gestartet wurde (fuer Tests anpassbar).
var spielWachIntervall = time.Second

// Einrichter buendelt die injizierbaren Abhaengigkeiten fuer Tests.
type Einrichter struct {
	Instanz     *Instanz
	SpielLaeuft func() bool
	GPU         func() (int, bool)
	HTTP        interface{ CloseIdleConnections() }
}

func (e *Einrichter) instanz() *Instanz {
	if e != nil && e.Instanz != nil {
		return e.Instanz
	}
	return NeueInstanz()
}

func (e *Einrichter) spielLaeuft() bool {
	if e != nil && e.SpielLaeuft != nil {
		return e.SpielLaeuft()
	}
	return SpielLaeuft()
}

func (e *Einrichter) gpu() (int, bool) {
	if e != nil && e.GPU != nil {
		return e.GPU()
	}
	return GrafikspeicherGB()
}

// Einrichten laedt das gewaehlte Modell ueber die eigene Instanz, setzt die
// Config auf den Lokal-Modus und macht danach einen kurzen Verbindungs-Test.
// Ist das Spiel aktiv, wird die Einrichtung mit klarer Meldung blockiert.
func Einrichten(ctx context.Context, e *Einrichter, cfgPfad, modellID string, fortschritt func(Fortschritt)) (config.Config, error) {
	if e.spielLaeuft() {
		return config.Default(), fehlerf(
			"Das Spiel läuft gerade.",
			"Warte mit dem Einrichten, bis das Spiel beendet ist – Einrichtung erst nach dem Spielen.",
		)
	}
	modell, ok := ModellNachID(modellID)
	if !ok {
		return config.Default(), fehlerf(
			"Dieses Modell ist im Lokal-Modus nicht vorgesehen: "+modellID,
			"Wähle eines der angebotenen Modelle (Qwen3.5 4B, Qwen3 8B stärker oder Phi-4-mini als Lizenz-Alternative).",
		)
	}
	if fortschritt != nil {
		fortschritt(Fortschritt{
			Phase:  "groesse",
			Modell: modell.ID,
			Text:   modell.Anzeige + ": Download " + modell.GroesseText + ". Bitte warten.",
		})
	}
	inst := e.instanz()
	if _, _, err := inst.StartetOderPrueft(ctx); err != nil {
		return config.Default(), err
	}
	// Download ueberwachen: startet das Spiel waehrend des Downloads, wird er
	// sofort abgebrochen (keine Download-/Modellwechsel-Aktivitaet im Spiel).
	pullCtx, cancelPull := context.WithCancel(ctx)
	defer cancelPull()
	var spielGestartet atomic.Bool
	fertig := make(chan struct{})
	defer close(fertig)
	go func() {
		t := time.NewTicker(spielWachIntervall)
		defer t.Stop()
		for {
			select {
			case <-fertig:
				return
			case <-pullCtx.Done():
				return
			case <-t.C:
				if e.spielLaeuft() {
					spielGestartet.Store(true)
					cancelPull()
					return
				}
			}
		}
	}()
	pullFehler := inst.Pull(pullCtx, modell.ID, fortschritt)
	if spielGestartet.Load() {
		return config.Default(), fehlerf(
			"Das Spiel läuft gerade.",
			"Der Download wurde abgebrochen, weil das Spiel gestartet wurde – Einrichtung erst nach dem Spielen.",
		)
	}
	if pullFehler != nil {
		return config.Default(), pullFehler
	}
	if e.spielLaeuft() {
		return config.Default(), fehlerf(
			"Das Spiel läuft gerade.",
			"Warte mit dem Einrichten, bis das Spiel beendet ist – Einrichtung erst nach dem Spielen.",
		)
	}

	// Config setzen: Lokal-Profil, Modell, Grafikkarte schonen gemaess Empfehlung.
	cfg, err := config.Load(cfgPfad)
	if err != nil {
		return cfg, err
	}
	vram, bekannt := e.gpu()
	emp := EmpfehlungFuer(vram, bekannt)
	cfg.Anbieter = "ollama"
	cfg.Modell = modell.ID
	cfg.Schluessel = ""
	cfg.BasisURL = BasisURL
	if modell.Groesse == "8B" {
		cfg.GrakaSchonen = "ausgewogen"
	} else {
		cfg.GrakaSchonen = emp.GrakaSchonen
	}
	cfg.Normalize()
	if err := config.Save(cfgPfad, cfg); err != nil {
		return cfg, err
	}

	if fortschritt != nil {
		fortschritt(Fortschritt{Phase: "test", Modell: modell.ID, Text: "Verbindungs-Test mit " + modell.Anzeige + " läuft …"})
	}
	leise := strings.EqualFold(cfg.GrakaSchonen, "leise")
	if err := inst.ChatTest(ctx, modell.ID, leise); err != nil {
		return cfg, err
	}
	if fortschritt != nil {
		fortschritt(Fortschritt{Phase: "fertig", Modell: modell.ID, Text: "Lokal-Modus ist eingerichtet: " + modell.Anzeige + " (" + cfg.GrakaSchonen + ")."})
	}
	return cfg, nil
}

// ModellWechseln wechselt bzw. installiert ein Modell im Lokal-Modus. Wie der
// Download ist auch der Modell-Wechsel bei laufendem Spiel gesperrt.
func ModellWechseln(ctx context.Context, e *Einrichter, cfgPfad, modellID string, fortschritt func(Fortschritt)) (config.Config, error) {
	return Einrichten(ctx, e, cfgPfad, modellID, fortschritt)
}

// BlockiertDurchSpiel meldet, ob Download bzw. Modell-Wechsel gerade gesperrt sind.
func BlockiertDurchSpiel() (bool, error) {
	if SpielLaeuft() {
		return true, fehlerf(
			"Das Spiel läuft gerade.",
			"Warte mit dem Einrichten, bis das Spiel beendet ist – Einrichtung erst nach dem Spielen.",
		)
	}
	return false, nil
}
