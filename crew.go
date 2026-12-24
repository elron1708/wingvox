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
	// Lokale Ollama-Anfragen bleiben nacheinander (ein Modell im Speicher);
	// Cloud-Anbieter duerfen dagegen parallel bedient werden.
	if _, lokal := m.ChatModel.(*provider.OllamaClient); lokal && m.gate != nil {
		if ctx == nil {
			ctx = context.Background()
		}
		select {
		case m.gate <- struct{}{}:
			defer func() { <-m.gate }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return m.ChatModel.Chat(ctx, r)
}

// VerwaltetQuota meldet nur dann true, wenn der eingewickelte Anbieter die
// Anfrage selbst zaehlt (OpenRouter-Router); sonst zaehlt die Begleiter-Schleife.
func (m sharedModel) VerwaltetQuota() bool {
	if v, ok := m.ChatModel.(interface{ VerwaltetQuota() bool }); ok {
		return v.VerwaltetQuota()
	}
	_, ok := m.ChatModel.(interface{ ManagedQuota() })
	return ok
}

type crewGroup struct {
	pilots  []*companion.Controller
	clients []*mcp.Client
	model   provider.ChatModel
	once    sync.Once
	cancel  context.CancelFunc

	mu          sync.Mutex
	gestartet   bool
	gestartetOk bool
	gestoppt    bool
}

func (g *crewGroup) Start(ctx context.Context) error {
	g.mu.Lock()
	if g.gestoppt {
		g.mu.Unlock()
		return context.Canceled
	}
	if g.gestartet {
		g.mu.Unlock()
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithCancel(ctx)
	g.cancel = cancel
	g.gestartet = true
	g.mu.Unlock()

	for _, p := range g.pilots {
		if err := p.Start(runCtx); err != nil {
			g.Stop()
			return err
		}
		g.mu.Lock()
		g.gestartetOk = true
		g.mu.Unlock()
	}
	return nil
}

func (g *crewGroup) Stop() {
	g.once.Do(func() {
		g.mu.Lock()
		g.gestoppt = true
		cancel := g.cancel
		gestartetOk := g.gestartetOk
		g.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		var wg sync.WaitGroup
		for _, cl := range g.clients {
			wg.Add(1)
			go func(cl *mcp.Client) {
				defer wg.Done()
				_ = cl.Close()
			}(cl)
		}
		for _, p := range g.pilots {
			wg.Add(1)
			go func(p *companion.Controller) {
				defer wg.Done()
				p.Stop()
			}(p)
		}
		wg.Wait()
		if gestartetOk {
			if m, ok := g.model.(interface{ Entlade(context.Context) error }); ok {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				_ = m.Entlade(ctx)
				cancel()
			}
		}
	})
}
func (g *crewGroup) Revision() uint64 {
	var rev uint64
	for _, p := range g.pilots {
		rev += p.Revision()
	}
	return rev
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
