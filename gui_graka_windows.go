//go:build windows

package main

import (
	"context"
	"errors"
	"math"
	"os"
	"time"

	"galaxyspar/internal/companion"
	"galaxyspar/internal/config"
	"galaxyspar/internal/kitest"
	"galaxyspar/internal/lokal"
	"galaxyspar/internal/provider"
	"galaxyspar/internal/startuplog"
	"galaxyspar/internal/webui"
)

var errGrakaVoll = errors.New("Grafikspeicher zu voll fuer die lokale KI")

func (a *app) grakaDaten() (int, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.grakaFertig {
		return a.grakaGB, a.grakaBekannt
	}
	return 0, false
}

func (a *app) grakaIstFertig() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.grakaFertig
}

func (a *app) starteGrafikErkennung() {
	a.mu.Lock()
	if a.grakaFertig || a.grakaLaeuft {
		a.mu.Unlock()
		return
	}
	a.grakaLaeuft = true
	a.mu.Unlock()
	startuplog.Log("Grafik-Erkennung: Start im Hintergrund (versteckte Prozesse)")
	startuplog.SafeGo("Grafik-Erkennung", func() {
		gb, bekannt := lokal.GrafikspeicherGB()
		startuplog.Log("Grafik-Erkennung: Ergebnis GB=%d bekannt=%v", gb, bekannt)
		a.mu.Lock()
		a.grakaGB = gb
		a.grakaBekannt = bekannt
		a.grakaFertig = true
		a.grakaLaeuft = false
		a.mu.Unlock()
		a.ui(func() { a.nutzeGrafikkarte(gb, bekannt) })
	})
}

// nutzeGrafikkarte nimmt einmalig die alte Automatik zurueck, die auch PCs mit
// genug Grafikspeicher auf den langsamen Prozessor gestellt hat. Wer danach
// selbst wieder den Prozessor waehlt, behaelt ihn.
func (a *app) nutzeGrafikkarte(gb int, bekannt bool) {
	if a.cfg.GrakaUmgestellt || a.istAktiv() || a.starting || a.busyLokal {
		return
	}
	neu := a.cfg
	neu.GrakaUmgestellt = true
	if neu.GrakaSchonen == "leise" && lokal.GrakaReicht(gb, bekannt) {
		neu.GrakaSchonen = "ausgewogen"
		a.protokolliere(a.t("Die lokale KI nutzt jetzt deine Grafikkarte und antwortet damit viel schneller."))
	}
	if err := a.uebernehmeWebConfig(neu); err != nil {
		startuplog.Log("Grafikkarte: Umstellung nicht gespeichert: %v", err)
	}
}

func (a *app) speicherlage() (lokal.Speicherlage, bool) {
	gb, bekannt := a.grakaDaten()
	belegt, ok := lokal.GrafikBelegtGB()
	return lokal.Speicherlage{BelegtGB: belegt, GesamtGB: float64(gb)}, ok && bekannt
}

// grakaKnapp misst bei laufendem Spiel, ob das Modell noch auf die Karte passt.
// Ist es schon geladen, steckt es in der Messung mit drin, und es gibt nichts
// mehr zu entscheiden.
func (a *app) grakaKnapp(ctx context.Context, cfg config.Config, modell string) (lokal.Speicherlage, bool) {
	if cfg.LokalTrotzdem || cfg.GrakaSchonen == "leise" || !lokal.SpielLaeuft() {
		return lokal.Speicherlage{}, false
	}
	lage, ok := a.speicherlage()
	if !ok || !lage.Knapp(modell) {
		return lage, false
	}
	_, geladen := a.lokalInst.GrakaAnteil(ctx)
	return lage, !geladen
}

func grakaWarnung(l lokal.Speicherlage, modell string, laeuft bool) *webui.GrakaWarnung {
	return &webui.GrakaWarnung{Belegt: int(math.Round(l.BelegtGB)), Gesamt: int(l.GesamtGB), Bedarf: lokal.BedarfGB(modell), Laeuft: laeuft}
}

// startOhnePlatz bricht das Verbinden ab, bevor das Modell das Spiel ausbremst,
// und laesst den Spieler entscheiden.
func (a *app) startOhnePlatz(l lokal.Speicherlage, modell string) {
	a.startFehlgeschlagen(errors.New(a.t("Die Grafikkarte ist schon fast voll: %.0f von %.0f GB sind belegt, die lokale KI braucht etwa %.0f GB. Das Spiel würde stark ruckeln. Was du jetzt tun kannst: Stelle im Spiel die Texturen niedriger oder wähle unter KI einen Dienst im Internet, der braucht keinen Grafikspeicher.", l.BelegtGB, l.GesamtGB, lokal.BedarfGB(modell))))
	a.ui(func() {
		// Eine Karte mit Knoepfen statt der Meldung.
		a.webFehler, a.grakaWarnung = "", grakaWarnung(l, modell, false)
	})
}

// beobachteGraka warnt einmal, wenn die Karte beim Spielen ueber laengere Zeit
// voll ist. Das passiert, wenn der Spielstand erst nach der KI geladen wird.
func (a *app) beobachteGraka(ctrl *crewGroup) {
	voll := 0
	for !a.beendet.Load() {
		time.Sleep(20 * time.Second)
		a.mu.Lock()
		weiter := a.ctrl == ctrl
		a.mu.Unlock()
		if !weiter {
			return
		}
		var cfg config.Config
		fertig := make(chan struct{})
		a.ui(func() { cfg = a.cfg; close(fertig) })
		select {
		case <-fertig:
		case <-time.After(10 * time.Second):
			continue
		}
		if cfg.Anbieter != "ollama" && !cfg.FallbackLokal {
			return
		}
		if cfg.LokalTrotzdem || cfg.GrakaSchonen == "leise" {
			return
		}
		lage, ok := a.speicherlage()
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		anteil, geladen := a.lokalInst.GrakaAnteil(ctx)
		cancel()
		if a.qwen4.Laeuft() {
			anteil, geladen = 100, true
		}
		if !lage.Voll() || !geladen || anteil == 0 {
			voll = 0
			continue
		}
		if voll++; voll < 3 {
			continue
		}
		modell := lokal.StandardModell().ID
		if cfg.Anbieter == "ollama" {
			modell = lokalesModell(cfg)
		}
		a.ui(func() {
			if a.istAktiv() {
				a.grakaWarnung = grakaWarnung(lage, modell, true)
				a.protokolliere("%s", a.t("Die Grafikkarte ist voll: %.0f von %.0f GB sind belegt. Das Spiel kann dadurch stark ruckeln.", lage.BelegtGB, lage.GesamtGB))
			}
		})
		return
	}
}

// pruefeKi beantwortet ohne Spiel, ob die gewaehlte KI alles kann, was die Crew
// braucht. Gefragt wird nur der gewaehlte Dienst, nie eine Reserve.
func (w *webFenster) pruefeKi() (any, error) {
	a := w.a
	var cfg config.Config
	var belegt bool
	if err := w.imFenster(func() {
		cfg = a.cfg
		belegt = a.busyLokal || a.starting || a.testLaeuft || cfg.Anbieter == "ollama" && a.istAktiv()
	}); err != nil {
		return nil, err
	}
	w.mu.Lock()
	belegt = belegt || w.kiTest != ""
	w.mu.Unlock()
	if belegt {
		return nil, errors.New(a.t("Wingvox ist gerade beschäftigt. Versuche es gleich noch einmal."))
	}
	if fehlt := fehltZumStart(cfg); fehlt != "" {
		return nil, errors.New(fehlt)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if cfg.Anbieter == "ollama" {
		ec, mitStory := fuerErzaehler(cfg)
		if !mitStory {
			return w.pruefeLokal(ctx, cfg)
		}
		// Beides gleichzeitig, der Dienst im Internet laesst sich manchmal Zeit.
		var story webui.KiPruefung
		fertig := make(chan struct{})
		startuplog.SafeGo("Pruefung-Storyteller", func() {
			defer close(fertig)
			sctx, ab := context.WithTimeout(ctx, 90*time.Second)
			defer ab()
			story = w.pruefeDienst(sctx, ec, true)
		})
		crew, err := w.pruefeLokal(ctx, cfg)
		<-fertig
		if err != nil {
			return nil, err
		}
		return mitErzaehler(crew, story, cfg.Sprache), nil
	}
	return w.pruefeDienst(ctx, cfg, false), nil
}

// pruefeDienst stellt einem Dienst im Internet eine kurze Funkaufgabe.
func (w *webFenster) pruefeDienst(ctx context.Context, cfg config.Config, story bool) webui.KiPruefung {
	a := w.a
	provider.AktualisiereModelle(ctx, nil, cfg.Anbieter, cfg.Schluessel)
	if provider.ModellAbgeschaltet(cfg.Anbieter, cfg.Modell) {
		cfg.Modell = ""
		a.ui(a.raeumeModelle)
	}
	p, _ := provider.Preset(cfg.Anbieter)
	m, err := provider.New(provider.Settings{Preset: cfg.Anbieter, APIKey: cfg.Schluessel, Model: cfg.Modell, BaseURL: cfg.BasisURL})
	if err != nil {
		return berichtCloud(cfg, p, kitest.Probe{}, errors.New(provider.Redact(err.Error(), cfg.Schluessel)), time.Now())
	}
	if router, ok := m.(*provider.OpenRouterClient); ok {
		a.zaehleOpenRouter(router)
	} else if p.TagesGrenze > 0 {
		_, err := config.ZaehleDienst(a.cfgPath, time.Now().Format("2006-01-02"), cfg.Anbieter)
		weich(err)
	}
	probe, err := kitest.Kurz(ctx, m)
	probe.Story = story
	if stand, lerr := config.Load(a.cfgPath); lerr == nil {
		cfg.AnfragenDatum, cfg.AnfragenHeute, cfg.AnfragenJe = stand.AnfragenDatum, stand.AnfragenHeute, stand.AnfragenJe
	}
	return berichtCloud(cfg, p, probe, err, time.Now())
}

func (w *webFenster) pruefeLokal(ctx context.Context, cfg config.Config) (b webui.KiPruefung, err error) {
	a, id := w.a, lokalesModell(cfg)
	if istQwen4(cfg) {
		return w.pruefeQwen4(ctx, cfg), nil
	}
	lage, gemessen := a.speicherlage()
	if !gemessen || !lokal.SpielLaeuft() {
		lage = lokal.Speicherlage{}
	}
	if _, knapp := a.grakaKnapp(ctx, cfg, id); knapp {
		return berichtLokal(cfg, kitest.Bericht{}, lage, true), nil // gar nicht erst laden
	}
	if err := a.lokalInst.StarteMit(ctx, id, a.meldeUmzug()); err != nil {
		return b, err
	}
	da, err := a.lokalInst.Modelle(ctx)
	if err != nil {
		return b, err
	}
	if !lokal.ModellVorhanden(da, id) {
		return b, errors.New(a.t("Es ist noch kein lokales Modell geladen. Lade zuerst eines herunter."))
	}
	ordner, err := os.MkdirTemp("", "wingvox-pruefung")
	if err != nil {
		return b, err
	}
	defer func() { weich(os.RemoveAll(ordner)) }()
	tools, _ := kitest.Befehle(a.cfgPath)
	modell := provider.NewOllamaClient("", id, cfg.GrakaSchonen == "leise", nil)
	e, err := kitest.KurzLokal(ctx, id, modell, cfg, tools, ordner)
	if !a.istAktiv() {
		weich(modell.Entlade(context.Background()))
	}
	if err != nil {
		return b, errors.New(companion.AnbieterFehlerFuer(err, a.aktuSprache()).Error())
	}
	return berichtLokal(cfg, e, lage, false), nil
}
