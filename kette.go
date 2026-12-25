package main

import (
	"context"
	"errors"
	"sync"
	"time"

	"galaxyspar/internal/companion"
	"galaxyspar/internal/provider"
)

// kettenGlied ist ein KI-Dienst in der Reihenfolge der Reserven.
type kettenGlied struct {
	name   string
	bauen  func(context.Context) (provider.ChatModel, error)
	modell provider.ChatModel
	sperre time.Time
}

// kettenModell fragt den gewaehlten Dienst und springt bei Limit oder Stoerung
// auf die naechste Reserve. Nach der Sperrzeit wird wieder von vorn versucht,
// so bleibt der bevorzugte Dienst die erste Wahl.
type kettenModell struct {
	mu        sync.Mutex
	glieder   []*kettenGlied
	aktiv     int
	jetzt     func() time.Time
	warte     func(context.Context, time.Duration)
	onWechsel func(name string)
}

func neueKette(erstes provider.ChatModel, name string, reserven []*kettenGlied) *kettenModell {
	return &kettenModell{
		glieder: append([]*kettenGlied{{name: name, modell: erstes}}, reserven...),
		jetzt:   time.Now,
		warte: func(ctx context.Context, d time.Duration) {
			select {
			case <-ctx.Done():
			case <-time.After(d):
			}
		},
	}
}

func (k *kettenModell) aktives() provider.ChatModel {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.glieder[k.aktiv].modell
}

func (k *kettenModell) ActiveModel() string          { return k.aktives().ActiveModel() }
func (k *kettenModell) Models() []provider.ModelInfo { return k.aktives().Models() }

func (k *kettenModell) LokalAktiv() bool {
	_, ok := k.aktives().(*provider.OllamaClient)
	return ok
}

func (k *kettenModell) VerwaltetQuota() bool {
	_, ok := k.aktives().(interface{ ManagedQuota() })
	return ok
}

func (k *kettenModell) Entlade(ctx context.Context) error {
	k.mu.Lock()
	var lokal *provider.OllamaClient
	for _, g := range k.glieder {
		if o, ok := g.modell.(*provider.OllamaClient); ok {
			lokal = o
		}
	}
	k.mu.Unlock()
	if lokal != nil {
		return lokal.Entlade(ctx)
	}
	return nil
}

// sperrzeit sagt, wie lange ein Dienst nach diesem Fehler ausgelassen wird.
// 0 bedeutet: Der Fehler liegt an der Anfrage, ein Wechsel hilft nicht.
func sperrzeit(err error) time.Duration {
	if companion.IstTageslimit(err) {
		return 3 * time.Hour
	}
	var ae *provider.APIError
	if !errors.As(err, &ae) {
		return 0
	}
	switch ae.Art {
	case "rate_limit":
		if ae.RetryAfter > 2*time.Minute {
			return min(ae.RetryAfter, 3*time.Hour)
		}
		return 2 * time.Minute
	case "server", "network", "model":
		return 2 * time.Minute
	case "auth", "balance":
		return 24 * time.Hour
	}
	return 0
}

func (k *kettenModell) Chat(ctx context.Context, r provider.Request) (*provider.Response, error) {
	var ersterFehler error
	for i, g := range k.glieder {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		k.mu.Lock()
		gesperrt := k.jetzt().Before(g.sperre)
		m := g.modell
		k.mu.Unlock()
		if gesperrt {
			continue
		}
		if m == nil {
			neu, err := g.bauen(ctx)
			if err != nil || neu == nil {
				k.sperre(g, 10*time.Minute)
				continue
			}
			k.mu.Lock()
			if g.modell == nil {
				g.modell = neu
			}
			m = g.modell
			k.mu.Unlock()
		}
		anfrage := r
		if i > 0 {
			anfrage = ohneBilder(r) // Reserven koennen nicht sicher Bilder sehen
		}
		antwort, err := m.Chat(ctx, anfrage)
		var ae *provider.APIError
		if err != nil && errors.As(err, &ae) && ae.Art == "rate_limit" && !companion.IstTageslimit(err) && ae.RetryAfter <= 8*time.Second {
			// Kurzer Stau pro Minute: einmal kurz warten statt gleich wechseln.
			k.warte(ctx, max(ae.RetryAfter, 3*time.Second))
			antwort, err = m.Chat(ctx, anfrage)
		}
		if err == nil {
			k.mu.Lock()
			gewechselt := k.aktiv != i
			k.aktiv = i
			k.mu.Unlock()
			if gewechselt && k.onWechsel != nil {
				k.onWechsel(g.name)
			}
			return antwort, nil
		}
		if ersterFehler == nil {
			ersterFehler = err
		}
		d := sperrzeit(err)
		if d == 0 || ctx.Err() != nil {
			return nil, err
		}
		if len(k.glieder) > 1 {
			k.sperre(g, d)
		}
	}
	if ersterFehler == nil {
		ersterFehler = &provider.APIError{Anbieter: "Wingvox", Art: "rate_limit", Nachricht: "Alle eingerichteten KI-Dienste machen gerade Pause."}
	}
	return nil, ersterFehler
}

func (k *kettenModell) sperre(g *kettenGlied, d time.Duration) {
	k.mu.Lock()
	g.sperre = k.jetzt().Add(d)
	k.mu.Unlock()
}

func ohneBilder(r provider.Request) provider.Request {
	r.Messages = append([]provider.Message(nil), r.Messages...)
	for i := range r.Messages {
		r.Messages[i].Image, r.Messages[i].MIME = "", ""
	}
	return r
}
