package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"galaxyspar/internal/companion"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
	"sort"
	"strings"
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
	_, lokal := m.ChatModel.(*provider.OllamaClient)
	if fb, ok := m.ChatModel.(*fallbackModel); ok && fb.istLokalAktiv() {
		lokal = true
	}
	if lokal && m.gate != nil {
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

type fallbackModel struct {
	mu         sync.Mutex
	primary    provider.ChatModel
	fallback   provider.ChatModel
	buildLokal func(context.Context) (provider.ChatModel, error)
	onSwitch   func(string)
	aktivLokal bool
}

func (f *fallbackModel) istLokalAktiv() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.aktivLokal
}

func (f *fallbackModel) ActiveModel() string {
	f.mu.Lock()
	m := f.primary
	if f.aktivLokal && f.fallback != nil {
		m = f.fallback
	}
	f.mu.Unlock()
	return m.ActiveModel()
}

func (f *fallbackModel) Models() []provider.ModelInfo {
	f.mu.Lock()
	m := f.primary
	if f.aktivLokal && f.fallback != nil {
		m = f.fallback
	}
	f.mu.Unlock()
	return m.Models()
}

func (f *fallbackModel) VerwaltetQuota() bool {
	f.mu.Lock()
	if f.aktivLokal {
		f.mu.Unlock()
		return false
	}
	p := f.primary
	f.mu.Unlock()
	if v, ok := p.(interface{ VerwaltetQuota() bool }); ok {
		return v.VerwaltetQuota()
	}
	_, ok := p.(interface{ ManagedQuota() })
	return ok
}

func (f *fallbackModel) Entlade(ctx context.Context) error {
	f.mu.Lock()
	fb := f.fallback
	f.mu.Unlock()
	if fb != nil {
		if e, ok := fb.(interface{ Entlade(context.Context) error }); ok {
			return e.Entlade(ctx)
		}
	}
	return nil
}

func istLimitFehler(err error) bool {
	if err == nil {
		return false
	}
	var ae *provider.APIError
	if errors.As(err, &ae) && ae.Art == "rate_limit" {
		return true
	}
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "tageslimit") || strings.Contains(low, "daily limit") || strings.Contains(low, "429")
}

func (f *fallbackModel) Chat(ctx context.Context, req provider.Request) (*provider.Response, error) {
	f.mu.Lock()
	if f.aktivLokal && f.fallback != nil {
		fb := f.fallback
		f.mu.Unlock()
		return fb.Chat(ctx, req)
	}
	p := f.primary
	f.mu.Unlock()

	resp, err := p.Chat(ctx, req)
	if err == nil || !istLimitFehler(err) || f.buildLokal == nil {
		return resp, err
	}

	var switchedTo string
	f.mu.Lock()
	if !f.aktivLokal {
		fb, fbErr := f.buildLokal(ctx)
		if fbErr != nil || fb == nil {
			f.mu.Unlock()
			return resp, err
		}
		f.fallback = fb
		f.aktivLokal = true
		switchedTo = fb.ActiveModel()
	}
	fb := f.fallback
	f.mu.Unlock()
	if switchedTo != "" && f.onSwitch != nil {
		f.onSwitch(switchedTo)
	}
	return fb.Chat(ctx, req)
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

// PilotStatus beschreibt den aktuellen Zustand eines einzelnen Begleiters.
type PilotStatus struct {
	Name   string
	Status string
	Fehler string
	Laeuft bool
}

// StatusListe liefert den Zustand jedes Begleiters in der konfigurierten Reihenfolge.
func (g *crewGroup) StatusListe() []PilotStatus {
	out := make([]PilotStatus, 0, len(g.pilots))
	for _, p := range g.pilots {
		s := p.Snapshot()
		out = append(out, PilotStatus{
			Name:   s.BegleiterName,
			Status: s.Status,
			Fehler: s.Fehler,
			Laeuft: s.Laeuft,
		})
	}
	return out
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

// ExtrahiereBegleiterName liest den Namen eines Begleiters aus einem
// Einladungstext aus Galaxy Unwritten (oder einem direkt kopierten Namen).
// ExtrahiereBegleiterName liest aus einer kopierten Spiel-Einladung den
// Begleiter-Namen heraus (z. B. `take_pilot with pilot "Nova"` oder `pilot guide "Storyteller"`).
func ExtrahiereBegleiterName(roh string) string {
	roh = strings.TrimSpace(roh)
	if roh == "" {
		return ""
	}
	istWortgrenze := func(s string, pos int) bool {
		if pos <= 0 {
			return true
		}
		b := s[pos-1]
		return !((b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_')
	}
	liesWert := func(rest string) string {
		rest = strings.TrimSpace(rest)
		rest = strings.TrimLeft(rest, `"'`+"` ")
		for _, ende := range []string{`"`, `'`, "`", ",", ")", "\n"} {
			if e := strings.Index(rest, ende); e >= 0 {
				rest = rest[:e]
			}
		}
		rest = strings.TrimSpace(rest)
		if rest != "" && len([]rune(rest)) <= 60 {
			return rest
		}
		return ""
	}

	zeilen := strings.Split(strings.ReplaceAll(roh, "\r\n", "\n"), "\n")
	// 1. Zuerst eindeutige Muster mit Anfuehrungszeichen suchen.
	for _, zeile := range zeilen {
		z := strings.TrimSpace(zeile)
		if z == "" {
			continue
		}
		low := strings.ToLower(z)
		for _, pat := range []string{`with pilot "`, `pilot guide "`, `with companion "`, `with pilot '`, `pilot guide '`} {
			if idx := strings.Index(low, pat); idx >= 0 {
				if name := liesWert(z[idx+len(pat)-1:]); name != "" {
					return name
				}
			}
		}
	}

	// 2. Danach allgemeine Schluesselwoerter mit Wortgrenze.
	schluessel := []string{"pilot", "companion", "begleiter", "name"}
	for _, zeile := range zeilen {
		z := strings.TrimSpace(zeile)
		if z == "" {
			continue
		}
		low := strings.ToLower(z)
		for _, k := range schluessel {
			for _, sep := range []string{`"` + k + `":`, k + ":", k + "=", k + " "} {
				offset := 0
				for {
					pos := strings.Index(low[offset:], sep)
					if pos < 0 {
						break
					}
					absPos := offset + pos
					if sep[0] == '"' || istWortgrenze(low, absPos) {
						if name := liesWert(z[absPos+len(sep):]); name != "" {
							return name
						}
					}
					offset = absPos + len(sep)
				}
			}
		}
	}
	// Falls nur ein einzelner kurzer Name in der Zwischenablage liegt:
	if !strings.Contains(roh, "\n") && !strings.Contains(roh, " ") && len([]rune(roh)) <= 40 {
		return strings.Trim(roh, `"'`+"`")
	}
	return ""
}

// ParsePilotsAntwort liest aus der Antwort des MCP-Werkzeugs "pilots" die
// verfuegbaren Begleiter-Namen und erkennt, ob der Storyteller aktiv ist.
func ParsePilotsAntwort(raw string) ([]string, bool) {
	t := strings.TrimSpace(raw)
	if !strings.HasPrefix(t, "{") && !strings.HasPrefix(t, "[") {
		return nil, false
	}
	var doc any
	if json.Unmarshal([]byte(t), &doc) != nil || doc == nil {
		return nil, false
	}
	gesehen := map[string]bool{}
	var namen []string
	hatStory := false
	merke := func(name string) {
		n := strings.TrimSpace(name)
		if n == "" || len([]rune(n)) > 60 {
			return
		}
		if companion.IstStorytellerName(n) {
			hatStory = true
			return
		}
		low := strings.ToLower(n)
		if !gesehen[low] {
			gesehen[low] = true
			namen = append(namen, n)
		}
	}
	var sammle func(v any)
	sammle = func(v any) {
		switch x := v.(type) {
		case []any:
			for _, item := range x {
				sammle(item)
			}
		case map[string]any:
			if s, ok := x["storyteller"].(bool); ok && s {
				hatStory = true
			}
			for _, key := range []string{"name", "pilot", "companion"} {
				if s, ok := x[key].(string); ok && strings.TrimSpace(s) != "" {
					merke(s)
				}
			}
			for _, key := range []string{"companions", "pilots", "seats", "story", "storyteller"} {
				if sub, ok := x[key]; ok && sub != nil {
					if s, isStr := sub.(string); isStr {
						merke(s)
					} else {
						sammle(sub)
					}
				}
			}
		}
	}
	sammle(doc)
	return namen, hatStory
}
