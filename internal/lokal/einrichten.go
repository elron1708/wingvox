package lokal

import (
	"context"
	"galaxyspar/internal/startuplog"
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

// richteQwen4Ein laedt zuerst das kleine Modell: Es springt ein, wenn neben dem
// Spiel zu wenig Platz ist, und mit ihm laesst sich schon spielen.
func richteQwen4Ein(ctx context.Context, e *Einrichter, cfgPfad string, fortschritt func(Fortschritt)) (config.Config, error) {
	cfg, err := Einrichten(ctx, e, cfgPfad, EmpfehlungFuer(e.gpu()).Modell.ID, fortschritt)
	if err != nil {
		return cfg, err
	}
	ctx, ende := context.WithCancel(ctx)
	defer ende()
	var gespielt atomic.Bool
	go func() {
		defer startuplog.Recover("lokal-einrichten-qwen4", false)
		t := time.NewTicker(spielWachIntervall)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if e.spielLaeuft() {
					gespielt.Store(true)
					ende()
					return
				}
			}
		}
	}()
	if err := holeQwen4(ctx, fortschritt); err != nil {
		if gespielt.Load() {
			return cfg, fehlerf("Das Spiel läuft gerade, der Download von Qwen4 macht Pause.", "Spiel ruhig mit Nemotron weiter. Klicke nach dem Spielen unter KI noch einmal auf „Herunterladen“, es geht an derselben Stelle weiter.")
		}
		return cfg, err
	}
	cfg.Modell = Qwen4ID
	if err := config.Save(cfgPfad, cfg); err != nil {
		return cfg, err
	}
	if fortschritt != nil {
		fortschritt(Fortschritt{Phase: "fertig", Modell: Qwen4ID, Prozent: 100, Text: "Qwen4 ist bereit."})
	}
	return cfg, nil
}

var holeQwen4 = HoleQwen4 // fuer Tests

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
	if modellID == Qwen4ID {
		return richteQwen4Ein(ctx, e, cfgPfad, fortschritt)
	}
	modell, ok := ModellNachID(modellID)
	if !ok {
		return config.Default(), fehlerf(
			"Dieses Modell ist im Lokal-Modus nicht vorgesehen: "+modellID,
			"Wähle unter KI ein anderes Modell.",
		)
	}
	// Einstellungsdatei frueh pruefen, damit ein Konfigurationsfehler nicht erst
	// nach einem langen Modell-Download auffaellt.
	cfg, err := config.Load(cfgPfad)
	if err != nil {
		return cfg, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if fortschritt != nil {
		fortschritt(Fortschritt{
			Phase:  "groesse",
			Modell: modell.ID,
			Text:   modell.Anzeige + ": Download " + modell.GroesseText + ". Bitte warten.",
		})
	}
	inst := e.instanz()
	if !inst.Erreichbar(ctx) {
		// Was schon auf dem PC liegt, wird unten uebernommen statt geladen.
		if _, findErr := FindeOllamaProgramm(); findErr != nil {
			if err := InstalliereOllamaFallsNoetig(ctx, fortschritt); err != nil {
				return config.Default(), err
			}
		}
	}
	if err := inst.StarteMit(ctx, modell.ID, fortschritt); err != nil {
		return config.Default(), err
	}
	// Download ueberwachen: startet das Spiel waehrend des Downloads, wird er
	// sofort abgebrochen (keine Download-/Modellwechsel-Aktivitaet im Spiel).
	pullCtx, cancelPull := context.WithCancel(ctx)
	var spielGestartet atomic.Bool
	fertig := make(chan struct{})
	watcherFertig := make(chan struct{})
	defer func() {
		cancelPull()
		close(fertig)
		<-watcherFertig
	}()
	go func() {
		defer startuplog.Recover("lokal-einrichten-1", false)
		defer close(watcherFertig)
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
	pullFehler := inst.Hole(pullCtx, modell, fortschritt)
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
	if modell.FuerGeschichte() {
		// Ob es auch die Crew uebernimmt, entscheidet beim Start die Grafikkarte.
		cfg.ErzaehlerAnbieter, cfg.ErzaehlerModell = config.ErzaehlerPC, modell.ID
		cfg.StorytellerAktiv = true
		if err := config.Save(cfgPfad, cfg); err != nil {
			return cfg, err
		}
		if fortschritt != nil {
			fortschritt(Fortschritt{Phase: "fertig", Modell: modell.ID, Prozent: 100, Text: modell.Anzeige + " ist bereit."})
		}
		return cfg, nil
	}
	vram, bekannt := e.gpu()
	emp := EmpfehlungFuer(vram, bekannt)
	cfg.Anbieter = "ollama"
	cfg.Modell = modell.ID
	cfg.Schluessel = ""
	cfg.BasisURL = BasisURL
	if modell.Groesse == "8B" || modell.Groesse == "35B" {
		cfg.GrakaSchonen = "ausgewogen"
	} else {
		cfg.GrakaSchonen = emp.GrakaSchonen
	}
	cfg.Normalize()
	if fortschritt != nil {
		fortschritt(Fortschritt{Phase: "test", Modell: modell.ID, Prozent: 100, Text: "Ollama startet und lädt " + modell.Anzeige + " zum ersten Mal (bitte kurz warten) …"})
	}
	leise := strings.EqualFold(cfg.GrakaSchonen, "leise")
	if err := inst.ChatTest(ctx, modell.ID, leise); err != nil {
		return cfg, err
	}
	if err := config.Save(cfgPfad, cfg); err != nil {
		return cfg, err
	}

	if fortschritt != nil {
		fortschritt(Fortschritt{Phase: "fertig", Modell: modell.ID, Text: "Lokal-Modus ist eingerichtet: " + modell.Anzeige + " (" + cfg.GrakaSchonen + ")."})
	}
	return cfg, nil
}
