package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"galaxyspar/internal/companion"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
	"galaxyspar/internal/reihe"
	"galaxyspar/internal/startuplog"
	"galaxyspar/internal/texte"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

type sharedModel struct {
	provider.ChatModel
	reihe *reihe.Reihe // nil: jeder fragt, wann er will
	wer   *reihe.Teilnehmer
}

func (m sharedModel) Chat(ctx context.Context, r provider.Request) (*provider.Response, error) {
	// Lokale Ollama-Anfragen bleiben nacheinander (ein Modell im Speicher);
	// Cloud-Anbieter duerfen dagegen parallel bedient werden.
	_, lokal := m.ChatModel.(*provider.OllamaClient)
	if k, ok := m.ChatModel.(*kettenModell); ok && k.LokalAktiv() {
		lokal = true
	}
	if _, qwen := m.ChatModel.(*provider.Qwen4Client); qwen {
		lokal = true
	}
	if !lokal || m.reihe == nil {
		return m.ChatModel.Chat(ctx, r)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var antwort *provider.Response
	err := m.reihe.Mit(ctx, m.wer, func(ctx context.Context) (err error) {
		antwort, err = m.ChatModel.Chat(ctx, r)
		return err
	})
	return antwort, err
}

// fuer gibt einem Begleiter seinen eigenen Platz in der Reihe.
func (m sharedModel) fuer() sharedModel {
	m.wer = &reihe.Teilnehmer{}
	return m
}

// SpielerSpricht laesst alle anderen warten, bis die Antwort fertig ist.
func (m sharedModel) SpielerSpricht() func() {
	if m.reihe == nil {
		return func() {}
	}
	return m.reihe.SpielerSpricht(m.wer, reihe.Vorrang)
}

// LokalAktiv meldet, ob gerade das Modell auf dem eigenen PC antwortet.
func (m sharedModel) LokalAktiv() bool {
	if _, ok := m.ChatModel.(*provider.OllamaClient); ok {
		return true
	}
	k, ok := m.ChatModel.(*kettenModell)
	return ok && k.LokalAktiv()
}

// Vorwaermen gibt es nur fuer das eigene lokale Modell.
func (m sharedModel) Vorwaermen(ctx context.Context, r provider.Request) error {
	innen := m.ChatModel
	if k, ok := innen.(*kettenModell); ok {
		innen = k.aktives()
	}
	o, ok := innen.(interface {
		Vorwaermen(context.Context, provider.Request) error
	})
	if !ok {
		return errors.New("kein lokales Modell")
	}
	if m.reihe == nil {
		return o.Vorwaermen(ctx, r)
	}
	return m.reihe.Mit(ctx, m.wer, func(ctx context.Context) error { return o.Vorwaermen(ctx, r) })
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

	// Fuer neue und entlassene Begleiter, siehe crew_abgleich.go.
	baue          verbinder
	crew          *companion.Crew
	geaendert     func(dazu, weg []string)
	danach        func() // raeumt nach dem Stoppen auf
	abbau         sync.WaitGroup
	verglichen    bool            // nur im Abgleich
	ohneErzaehler bool            // in Wingvox abgewaehlt, dann kommt er auch ueber den Abgleich nicht dazu
	fehlte        map[string]bool // nur im Abgleich
	sitzFrei      map[string]int  // nur im Abgleich: so oft war der Platz frei, obwohl er laeuft

	mu          sync.Mutex // schuetzt pilots, clients und alles hier darunter
	leer        bool
	spr         string // Sprache der Oberflaeche
	wechsel     uint64
	gestartet   bool
	gestartetOk bool
	gestoppt    bool
}

// SetzeSparen gilt sofort fuer die ganze verbundene Crew.
func (g *crewGroup) SetzeSparen(an bool) {
	for _, p := range g.alle() {
		p.SetzeSparen(an)
	}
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

	for _, p := range g.alle() {
		if err := p.Start(runCtx); err != nil {
			g.Stop()
			return err
		}
		g.mu.Lock()
		g.gestartetOk = true
		g.mu.Unlock()
	}
	if g.baue != nil {
		g.fehlte = map[string]bool{}
		startuplog.SafeGo("Crew-Abgleich", func() { g.halteAktuell(runCtx) })
	}
	return nil
}

func (g *crewGroup) Stop() {
	g.once.Do(func() {
		if g.danach != nil {
			defer g.danach()
		}
		g.mu.Lock()
		g.gestoppt = true
		cancel := g.cancel
		gestartetOk := g.gestartetOk
		pilots, clients := slices.Clone(g.pilots), slices.Clone(g.clients)
		g.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		var wg sync.WaitGroup
		fertig := make([]chan struct{}, len(pilots))
		for i, p := range pilots {
			fertig[i] = make(chan struct{})
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer close(fertig[i])
				p.Stop()
			}()
		}
		for i, cl := range clients {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if i < len(fertig) {
					// Erst gibt der Begleiter seinen Sitz im Spiel frei. Ohne Leitung
					// haelt das Spiel ihn drei Minuten fest.
					select {
					case <-fertig[i]:
					case <-time.After(3 * time.Second):
					}
				}
				_ = cl.Close()
			}()
		}
		wg.Wait()
		g.abbau.Wait()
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
	g.mu.Lock()
	rev := g.wechsel
	g.mu.Unlock()
	for _, p := range g.alle() {
		rev += p.Revision()
	}
	return rev
}

func (g *crewGroup) SetzeSprache(s string) {
	g.mu.Lock()
	g.spr = s
	g.mu.Unlock()
	for _, p := range g.alle() {
		p.SetzeSprache(s)
	}
}

// PilotStatus beschreibt den aktuellen Zustand eines einzelnen Begleiters.
type PilotStatus struct {
	Name   string
	Status string
	Fehler string
	Laeuft bool
	Spruch string
	Wann   time.Time
}

// Entlassene nennt, wen der Spieler waehrend der Sitzung im Spiel entlassen hat.
func (g *crewGroup) Entlassene() (namen []string) {
	for _, p := range g.alle() {
		if s := p.Snapshot(); s.Entlassen {
			namen = append(namen, s.BegleiterName)
		}
	}
	return
}

// StatusListe liefert den Zustand jedes Begleiters in der konfigurierten Reihenfolge.
func (g *crewGroup) StatusListe() []PilotStatus {
	out := make([]PilotStatus, 0, len(g.pilots))
	for _, p := range g.alle() {
		s := p.Snapshot()
		if s.Entlassen {
			continue
		}
		out = append(out, PilotStatus{
			Name:   s.BegleiterName,
			Status: s.Status,
			Fehler: s.Fehler,
			Laeuft: s.Laeuft,
			Spruch: s.LetzterSpruch,
			Wann:   s.LetzterSpruchAm,
		})
	}
	return out
}

// laeuftEiner: Dann holt der Abgleich die anderen nach dem Laden von selbst zurueck.
func (g *crewGroup) laeuftEiner(pilots []*companion.Controller) bool {
	return slices.ContainsFunc(pilots, func(p *companion.Controller) bool { return p.Snapshot().Laeuft })
}

func (g *crewGroup) Snapshot() companion.Snapshot {
	var out companion.Snapshot
	var logs []companion.LogEntry
	var version uint64
	pilots := g.alle()
	g.mu.Lock()
	leer := g.leer && !g.gestoppt
	g.mu.Unlock()
	active, token, gespart, still, crew := 0, 0, 0, 0, len(pilots)
	var failed companion.Snapshot
	for i, p := range pilots {
		s := p.Snapshot()
		if i == 0 || s.Laeuft && (!out.Laeuft || s.Status == companion.StatusArbeitet) {
			out = s
		}
		if s.Laeuft {
			active++
		}
		if s.Entlassen {
			crew--
		}
		if s.Fehler != "" && !(len(pilots) > 1 && g.laeuftEiner(pilots) && p.WartetAufSpielstand()) {
			failed = s
		}
		version += s.LogVersion
		token += s.SitzungToken
		gespart += s.GespartToken
		still += s.Geschwiegen
		for _, l := range s.Protokoll {
			l.Text = "[" + s.BegleiterName + "] " + l.Text
			logs = append(logs, l)
		}
	}
	sort.SliceStable(logs, func(i, j int) bool { return logs[i].Zeit.Before(logs[j].Zeit) })
	out.Protokoll = logs
	out.LogVersion = version
	out.SitzungToken, out.GespartToken, out.Geschwiegen = token, gespart, still
	if len(pilots) > 1 {
		out.StatusText = fmt.Sprintf("%d/%d  ·  %s  ·  %s", active, crew, out.BegleiterName, out.StatusText)
	}
	if failed.Fehler != "" {
		out.Fehler = failed.BegleiterName + ": " + failed.Fehler
		out.WasTun = failed.WasTun
		out.Technik = failed.Technik
	}
	if leer && active == 0 {
		out.Laeuft, out.Status = true, companion.StatusWartet
		out.StatusText = texte.T(g.sprache(), "Im Spiel ist gerade kein Begleiter dabei. Lade einen ein, dann fliegt er sofort mit.")
		out.Fehler, out.WasTun, out.Technik = "", "", ""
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

func (g *crewGroup) sprache() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.spr
}
