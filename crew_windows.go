package main

import (
	"context"
	"fmt"
	"galaxyspar/internal/companion"
	"galaxyspar/internal/config"
	"galaxyspar/internal/game"
	"galaxyspar/internal/lokal"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/startuplog"

	"galaxyspar/internal/provider"
	"galaxyspar/internal/reihe"
	"slices"
	"time"
)

func (a *app) neueCrew(ctx context.Context, cfg config.Config, m provider.ChatModel) (*crewGroup, error) {
	names, err := cfg.Crew()
	if err != nil {
		return nil, err
	}
	dir, err := game.FindGameDir()
	if err != nil {
		return nil, err
	}
	launch, err := game.Detect(dir, game.StandardEntpackBasis())
	if err != nil {
		return nil, err
	}
	g := &crewGroup{model: m, spr: cfg.Sprache, ohneErzaehler: !slices.ContainsFunc(names, companion.IstStorytellerName)}
	if cfg.Anbieter == "ollama" && cfg.BasisURL == lokal.ErzaehlerBasisURL {
		g.danach = a.erzInst.Stop // ein Modell fuer alle, gibt den Speicher gleich wieder frei
	}
	if cfg.BasisURL == lokal.Qwen4Basis {
		g.danach = a.qwen4.Stop
	}
	var haushalt *companion.Haushalt
	if cfg.Anbieter != "ollama" && cfg.BasisURL != lokal.Qwen4Basis {
		stand, lerr := config.Load(a.cfgPath)
		if lerr != nil {
			stand = cfg
		}
		haushalt = companion.NeuerHaushalt(freieAnfragen(cfg, stand, time.Now()), time.Now())
	}
	crew := companion.NeueCrew()
	shared := sharedModel{ChatModel: m, reihe: reihe.Neu()}
	erzCfg, erzModell := qwen4Erzaehler(cfg), shared
	var funker *sharedModel
	erzHaushalt := haushalt
	if ec, ok := fuerErzaehler(erzCfg); ok && slices.ContainsFunc(names, companion.IstStorytellerName) {
		em, err := a.modellBauen(ctx, ec)
		if err != nil {
			// Die Crew fliegt trotzdem los, Auftraege am Funk kann auch die lokale KI.
			a.ui(func() {
				a.protokolliere("%s", a.t("Der Storyteller ist ohne Geschichte dabei, sein KI-Dienst antwortet nicht: %s", provider.Redact(err.Error(), ec.Schluessel)))
			})
		} else {
			stand, lerr := config.Load(a.cfgPath)
			if lerr != nil {
				stand = ec
			}
			erzCfg, erzModell, funker = ec, sharedModel{ChatModel: em}, &shared
			if ec.BasisURL == lokal.ErzaehlerBasisURL+"/v1" {
				g.danach = a.erzInst.Stop // gibt den Speicher gleich wieder frei
			}
			erzHaushalt = companion.NeuerHaushalt(freieAnfragen(ec, stand, time.Now()), time.Now())
		}
	}
	g.crew = crew
	g.baue = func(ctx context.Context, n string, namen []string) (*companion.Controller, *mcp.Client, error) {
		pc, pm, ph := cfg, shared, haushalt
		if companion.IstStorytellerName(n) {
			pc, pm, ph = erzCfg, erzModell, erzHaushalt
		}
		pc.BegleiterName = n
		cl, _, err := a.verbindePilot(ctx, launch, n)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", n, err)
		}
		p, err := companion.New(pc, cl, pm.fuer())
		if err != nil {
			weich(cl.Close())
			return nil, nil, err
		}
		p.SetzeKonfigurationspfad(a.cfgPath)
		p.SetzeKollegen(namen)
		p.SetzeCrew(crew)
		p.SetzeHaushalt(ph)
		if funker != nil && companion.IstStorytellerName(n) {
			p.SetzeFunker(funker.fuer())
		}
		return p, cl, nil
	}
	g.geaendert = func(dazu, weg []string) { a.ui(func() { a.crewGeaendert(dazu, weg) }) }
	for _, n := range names {
		p, cl, err := g.baue(ctx, n, names)
		if err != nil {
			g.Stop()
			return nil, err
		}
		g.pilots = append(g.pilots, p)
		g.clients = append(g.clients, cl)
	}
	return g, nil
}

// crewGeaendert traegt ein, wer im Spiel dazukam oder ging.
func (a *app) crewGeaendert(dazu, weg []string) {
	geaendert := false
	for _, n := range dazu {
		geaendert = a.cfg.MitBegleiter(n) || geaendert
		a.protokolliere(a.t("%s wurde im Spiel eingeladen und fliegt mit."), n)
	}
	for _, n := range weg {
		geaendert = a.cfg.OhneBegleiter(n) || geaendert
		a.protokolliere(a.t("%s wurde im Spiel entlassen und ist nicht mehr in der Crew."), n)
	}
	if !geaendert {
		return
	}
	if err := a.sichere(); err != nil {
		startuplog.Errorf("GUI: geaenderte Crew nicht gespeichert: %v", err)
	}
}
