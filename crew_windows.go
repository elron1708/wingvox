package main

import (
	"context"
	"fmt"
	"galaxyspar/internal/companion"
	"galaxyspar/internal/config"
	"galaxyspar/internal/game"

	"galaxyspar/internal/provider"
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
		g.pilots = append(g.pilots, p)
	}
	return g, nil
}
