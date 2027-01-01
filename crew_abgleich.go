package main

import (
	"context"
	"encoding/json"
	"galaxyspar/internal/companion"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/startuplog"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Wen der Spieler waehrend der Sitzung einlaedt, der fliegt sofort mit, und wen
// er entlaesst, der ist sofort weg. Dazu fragt Wingvox das Spiel alle paar
// Sekunden, wer in der Galaxie ist.

var abgleichTakt = 2 * time.Second

// hoechstensBegleiter passen in die Einstellungen, der Storyteller zaehlt nicht mit.
const hoechstensBegleiter = 8

type spielSitz struct {
	Name  string `json:"name"`
	Frei  bool   `json:"free_to_take"`
	Waere string `json:"you_would"`
}

// reFremderPilot: In einer gemeinsamen Galaxie stehen auch abwesende Mitspieler
// in der Liste. Fuer die springt Wingvox nicht von selbst ein.
var reFremderPilot = regexp.MustCompile(`(?i)\baway\b|\bfly (?:for|their|his|her)\b`)

func (s spielSitz) gehoertZurCrew() bool {
	return strings.TrimSpace(s.Name) != "" && len([]rune(s.Name)) <= 60 && !reFremderPilot.MatchString(s.Waere)
}

// leseSitze liest die Antwort von pilots. ok heisst: Es ist ein Spielstand geladen.
func leseSitze(text string) (sitze []spielSitz, ok bool) {
	var doc struct {
		OK      *bool        `json:"ok"`
		Galaxie string       `json:"galaxy"`
		Pilots  *[]spielSitz `json:"pilots"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(text)), &doc) != nil || doc.Pilots == nil || doc.Galaxie == "" || doc.OK != nil && !*doc.OK {
		return nil, false
	}
	return *doc.Pilots, true
}

// verbinder baut einen einzelnen Begleiter mit eigener Leitung zum Spiel.
type verbinder func(ctx context.Context, name string, crew []string) (*companion.Controller, *mcp.Client, error)

func gleicherName(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

func (g *crewGroup) alle() []*companion.Controller {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.pilots)
}

func (g *crewGroup) leitungen() []*mcp.Client {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.clients)
}

// halteAktuell laeuft, solange die Crew verbunden ist.
func (g *crewGroup) halteAktuell(ctx context.Context) {
	t := time.NewTicker(abgleichTakt)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		sitze, ok := g.frageSitze(ctx)
		if ctx.Err() != nil {
			return
		}
		g.abgleichen(ctx, sitze, ok)
	}
}

func (g *crewGroup) frageSitze(ctx context.Context) ([]spielSitz, bool) {
	for _, cl := range g.leitungen() {
		select {
		case <-cl.Done():
			continue
		default:
		}
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		res, err := cl.CallTool(ctx, "pilots", map[string]any{})
		cancel()
		if err != nil || res == nil || res.IsError {
			return nil, false
		}
		return leseSitze(res.Text())
	}
	return nil, false
}

// abgleichen macht aus der Liste des Spiels die Crew von Wingvox.
func (g *crewGroup) abgleichen(ctx context.Context, sitze []spielSitz, ok bool) {
	if !ok {
		g.setzeLeer(false)
		return
	}
	sitze = slices.DeleteFunc(slices.Clone(sitze), func(s spielSitz) bool { return !s.gehoertZurCrew() })
	steht := func(name string) bool {
		return slices.ContainsFunc(sitze, func(s spielSitz) bool { return gleicherName(s.Name, name) })
	}
	erster := !g.verglichen
	g.verglichen = true

	// Fehlt die ganze Crew, ist es vielleicht ein anderer Spielstand. Dann bleibt
	// sie eingetragen und wartet.
	crewDa := slices.ContainsFunc(sitze, func(s spielSitz) bool { return !companion.IstStorytellerName(s.Name) })
	var weg, dazu []string
	crew := 0
	da := map[string]bool{}
	for _, p := range g.alle() {
		snap := p.Snapshot()
		name := snap.BegleiterName
		k := strings.ToLower(strings.TrimSpace(name))
		story := companion.IstStorytellerName(name)
		switch {
		case !steht(name):
			g.fehlte[k] = true
			// Eine Leitung zum Spiel muss bleiben, sonst fiele die naechste
			// Einladung nicht auf.
			if !story && (crewDa || snap.Entlassen) && len(g.alle()) > 1 && !(erster && snap.Laeuft) {
				g.entferne(p)
				weg = append(weg, name)
				continue
			}
		case (g.fehlte[k] || snap.Entlassen) && !snap.Laeuft && g.istFrei(sitze, name):
			// Wieder eingeladen, bevor er hier herausgenommen war.
			if err := g.starte(ctx, p); err != nil {
				startuplog.Errorf("Crew: %s kam nicht wieder dazu: %v", name, err)
				break
			}
			delete(g.fehlte, k)
			dazu = append(dazu, name)
		default:
			delete(g.fehlte, k)
			if g.brauchtNeuenSitz(p, snap, k, g.istFrei(sitze, name)) {
				p.Stop() // er wartet sonst weiter auf den alten Spielstand
				if err := g.starte(ctx, p); err != nil {
					startuplog.Errorf("Crew: %s kam nach dem Laden nicht wieder dazu: %v", name, err)
				}
			}
		}
		da[k] = true
		if !story {
			crew++
		}
	}
	for _, s := range sitze {
		name := strings.TrimSpace(s.Name)
		k := strings.ToLower(name)
		story := companion.IstStorytellerName(name)
		if da[k] {
			continue
		}
		if story && erster {
			// Den hat der Spieler in Wingvox abgewaehlt.
			g.abgewaehlt = true
			continue
		}
		if story && g.abgewaehlt || !s.Frei || !story && crew >= hoechstensBegleiter {
			continue
		}
		if err := g.nimmAuf(ctx, name); err != nil {
			startuplog.Errorf("Crew: %s kam nicht dazu: %v", name, err)
			continue
		}
		delete(g.fehlte, k)
		dazu = append(dazu, name)
		if !story {
			crew++
		}
	}
	if g.abgewaehlt && !slices.ContainsFunc(sitze, func(s spielSitz) bool { return companion.IstStorytellerName(s.Name) }) {
		g.abgewaehlt = false // laedt er ihn danach neu ein, will er ihn
	}
	g.setzeLeer(len(sitze) == 0 || !slices.ContainsFunc(g.alle(), func(p *companion.Controller) bool { return steht(p.Snapshot().BegleiterName) }))
	if len(weg)+len(dazu) == 0 {
		return
	}
	namen := g.namen()
	for _, p := range g.alle() {
		p.SetzeKollegen(namen)
	}
	if g.geaendert != nil {
		g.geaendert(dazu, weg)
	}
}

// starte laesst niemanden weiterlaufen, wenn die Crew inzwischen gestoppt wurde.
func (g *crewGroup) starte(ctx context.Context, p *companion.Controller) error {
	gestoppt := func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		return g.gestoppt
	}
	if gestoppt() {
		return context.Canceled
	}
	err := p.Start(ctx)
	if gestoppt() {
		p.Stop()
		return context.Canceled
	}
	return err
}

// freiBisNeu: So oft hintereinander muss das Spiel seinen Platz als frei melden.
const freiBisNeu = 3

// brauchtNeuenSitz: Nach dem Laden eines Spielstands haelt das Spiel die Plaetze
// wieder frei. Der eine Begleiter hoert dabei auf, der andere wartet ohne Antwort.
func (g *crewGroup) brauchtNeuenSitz(p *companion.Controller, snap companion.Snapshot, k string, frei bool) bool {
	if g.sitzFrei == nil {
		g.sitzFrei = map[string]int{}
	}
	if !frei || snap.Laeuft && snap.Status == companion.StatusVerbinde {
		delete(g.sitzFrei, k)
		return false
	}
	if !snap.Laeuft {
		return p.WartetAufSpielstand()
	}
	if g.sitzFrei[k]++; g.sitzFrei[k] < freiBisNeu {
		return false
	}
	delete(g.sitzFrei, k)
	return true
}

func (g *crewGroup) istFrei(sitze []spielSitz, name string) bool {
	return slices.ContainsFunc(sitze, func(s spielSitz) bool { return s.Frei && gleicherName(s.Name, name) })
}

func (g *crewGroup) namen() (out []string) {
	for _, p := range g.alle() {
		out = append(out, p.Snapshot().BegleiterName)
	}
	return out
}

func (g *crewGroup) nimmAuf(ctx context.Context, name string) error {
	ctx2, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	p, cl, err := g.baue(ctx2, name, append(g.namen(), name))
	if err != nil {
		return err
	}
	g.mu.Lock()
	gestoppt := g.gestoppt
	if !gestoppt {
		g.pilots = append(g.pilots, p)
		if cl != nil {
			g.clients = append(g.clients, cl)
		}
		g.wechsel += p.Revision() + 1
	}
	g.mu.Unlock()
	if gestoppt {
		if cl != nil {
			_ = cl.Close()
		}
		return context.Canceled
	}
	return g.starte(ctx, p)
}

// entferne nimmt einen Begleiter heraus und schliesst seine Leitung im Hintergrund.
func (g *crewGroup) entferne(p *companion.Controller) {
	var cl *mcp.Client
	g.mu.Lock()
	i := slices.Index(g.pilots, p)
	if i < 0 || g.gestoppt {
		g.mu.Unlock()
		return
	}
	g.pilots = slices.Delete(g.pilots, i, i+1)
	if i < len(g.clients) {
		cl = g.clients[i]
		g.clients = slices.Delete(g.clients, i, i+1)
	}
	g.wechsel += p.Revision() + 1
	g.mu.Unlock()
	if g.crew != nil {
		g.crew.Geht(p.Snapshot().BegleiterName)
	}
	g.abbau.Add(1)
	go func() {
		defer startuplog.Recover("crew-abbau", false)
		defer g.abbau.Done()
		p.Stop()
		if cl != nil {
			_ = cl.Close()
		}
	}()
}

// setzeLeer merkt sich, dass das Spiel laeuft, aber niemand aus der Crew dabei
// ist. Dann bleibt Wingvox verbunden und wartet auf die naechste Einladung.
func (g *crewGroup) setzeLeer(leer bool) {
	g.mu.Lock()
	if g.leer != leer {
		g.leer = leer
		g.wechsel++
	}
	g.mu.Unlock()
}
