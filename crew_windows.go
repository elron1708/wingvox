package main

import (
	"context"
	"fmt"
	"galaxyspar/internal/companion"
	"galaxyspar/internal/config"
	"galaxyspar/internal/game"

	"galaxyspar/internal/provider"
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
	g := &crewGroup{model: m}
	var haushalt *companion.Haushalt
	if cfg.Anbieter != "ollama" {
		stand, lerr := config.Load(a.cfgPath)
		if lerr != nil {
			stand = cfg
		}
		haushalt = companion.NeuerHaushalt(freieAnfragen(cfg, stand, time.Now()), time.Now())
	}
	crew := companion.NeueCrew()
	shared := sharedModel{m, make(chan struct{}, 1)}
	erzCfg, erzModell := cfg, shared
	var funker provider.ChatModel
	erzHaushalt := haushalt
	if ec, ok := fuerErzaehler(cfg); ok && slices.ContainsFunc(names, companion.IstStorytellerName) {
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
			erzCfg, erzModell, funker = ec, sharedModel{ChatModel: em}, shared
			erzHaushalt = companion.NeuerHaushalt(freieAnfragen(ec, stand, time.Now()), time.Now())
		}
	}
	for _, n := range names {
		pc, pm, ph := cfg, shared, haushalt
		if companion.IstStorytellerName(n) {
			pc, pm, ph = erzCfg, erzModell, erzHaushalt
		}
		pc.BegleiterName = n
		cl, _, err := a.verbindePilot(ctx, launch, n)
		if err != nil {
			g.Stop()
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		g.clients = append(g.clients, cl)
		p, err := companion.New(pc, cl, pm)
		if err != nil {
			g.Stop()
			return nil, err
		}
		p.SetzeKonfigurationspfad(a.cfgPath)
		p.SetzeKollegen(names)
		p.SetzeCrew(crew)
		p.SetzeHaushalt(ph)
		if funker != nil && companion.IstStorytellerName(n) {
			p.SetzeFunker(funker)
		}
		g.pilots = append(g.pilots, p)
	}
	return g, nil
}
