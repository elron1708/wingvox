package main

import (
	"context"
	"fmt"
	"galaxyspar/internal/companion"
	"galaxyspar/internal/config"
	"galaxyspar/internal/game"

	"galaxyspar/internal/provider"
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
	shared := sharedModel{m, make(chan struct{}, 1)}
	for _, n := range names {
		cfg.BegleiterName = n
		cl, _, err := a.verbindePilot(ctx, launch, n)
		if err != nil {
			g.Stop()
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		g.clients = append(g.clients, cl)
		p, err := companion.New(cfg, cl, shared)
		if err != nil {
			g.Stop()
			return nil, err
		}
		p.SetzeKonfigurationspfad(a.cfgPath)
		p.SetzeKollegen(names)
		p.SetzeHaushalt(haushalt)
		g.pilots = append(g.pilots, p)
	}
	return g, nil
}
