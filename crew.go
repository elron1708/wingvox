package main

import (
	"context"
	"fmt"
	"galaxyspar/internal/companion"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
	"sort"
	"sync"
	"time"
)

type sharedModel struct {
	provider.ChatModel
	gate chan struct{}
}

func (m sharedModel) Chat(ctx context.Context, r provider.Request) (*provider.Response, error) {
	select {
	case m.gate <- struct{}{}:
		defer func() { <-m.gate }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return m.ChatModel.Chat(ctx, r)
}

func (sharedModel) ManagedQuota() {}

type crewGroup struct {
	pilots  []*companion.Controller
	clients []*mcp.Client
	model   provider.ChatModel
	once    sync.Once
	cancel  context.CancelFunc
}

func (g *crewGroup) Start(ctx context.Context) error {
	ctx, g.cancel = context.WithCancel(ctx)
	for _, p := range g.pilots {
		if err := p.Start(ctx); err != nil {
			return err
		}
	}
	return nil
}
func (g *crewGroup) Stop() {
	g.once.Do(func() {
		if g.cancel != nil {
			g.cancel()
		}
		var wg sync.WaitGroup
		for _, cl := range g.clients {
			wg.Add(1)
			go func() { defer wg.Done(); _ = cl.Close() }()
		}
		for _, p := range g.pilots {
			p.Stop()
		}
		wg.Wait()
		if m, ok := g.model.(interface{ Entlade(context.Context) error }); ok {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = m.Entlade(ctx)
		}
	})
}
func (g *crewGroup) SetzeSprache(s string) {
	for _, p := range g.pilots {
		p.SetzeSprache(s)
	}
}
func (g *crewGroup) Snapshot() companion.Snapshot {
	var out companion.Snapshot
	var logs []companion.LogEntry
	var version uint64
	active := 0
	var failed companion.Snapshot
	for i, p := range g.pilots {
		s := p.Snapshot()
		if i == 0 || s.Laeuft && (!out.Laeuft || s.Status == companion.StatusArbeitet) {
			out = s
		}
		if s.Laeuft {
			active++
		}
		if s.Fehler != "" {
			failed = s
		}
		version += s.LogVersion
		for _, l := range s.Protokoll {
			l.Text = "[" + s.BegleiterName + "] " + l.Text
			logs = append(logs, l)
		}
	}
	sort.SliceStable(logs, func(i, j int) bool { return logs[i].Zeit.Before(logs[j].Zeit) })
	out.Protokoll = logs
	out.LogVersion = version
	if len(g.pilots) > 1 {
		out.StatusText = fmt.Sprintf("%d/%d  ·  %s  ·  %s", active, len(g.pilots), out.BegleiterName, out.StatusText)
	}
	if failed.Fehler != "" {
		out.Fehler = failed.BegleiterName + ": " + failed.Fehler
		out.WasTun = failed.WasTun
		out.Technik = failed.Technik
	}
	return out
}
