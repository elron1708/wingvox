//go:build go1.25

package spielsim

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"galaxyspar/internal/companion"
	"galaxyspar/internal/config"
	"galaxyspar/internal/provider"
)

// Jede Runde spielt Fehler nach, die der Storyteller in echten Runden machte. Die
// Antworten der KI stehen fest, geprueft wird, was daraus im Spiel wird.
func TestStorytellerSpieltWieVorgesehen(t *testing.T) {
	for _, sparen := range []bool{false, true} {
		for _, r := range Regierunden {
			t.Setenv("GALAXY_SPAR_CONFIG", t.TempDir()+"/config.json")
			ordner := t.TempDir()
			synctest.Test(t, func(t *testing.T) {
				err := SpieleRegie(context.Background(), r, Regiebesetzung{Name: "x", Sparen: sparen, Ordner: ordner, Uhr: time.Sleep}, func(e Ergebnis) {
					if e.Fehler != "" {
						t.Error(e)
					} else {
						t.Log(e)
					}
				})
				if err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestGefuehrterStorytellerAufDerCrewKI(t *testing.T) {
	for _, r := range GefuehrteRunden {
		t.Setenv("GALAXY_SPAR_CONFIG", t.TempDir()+"/config.json")
		ordner := t.TempDir()
		synctest.Test(t, func(t *testing.T) {
			err := SpieleRegie(context.Background(), r, Regiebesetzung{Name: "x", Lokal: true, Ordner: ordner, Uhr: time.Sleep}, func(e Ergebnis) {
				if e.Fehler != "" {
					t.Error(e)
				} else {
					t.Log(e)
				}
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

// In Dans Runde vom 2.1.2027 stand er am Dock, das Spiel schickte viereinhalb
// Minuten kein Ereignis, und so lange kam auch kein Auftrag.
func TestErsterAuftragOhneEreignis(t *testing.T) {
	t.Setenv("GALAXY_SPAR_CONFIG", t.TempDir()+"/config.json")
	ordner := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		runde := Regierunde{"Am Dock", []Regieschritt{{Name: "annehmen", Tu: nimmtAn, Pruefe: laeuft}, {Name: "fliegen", Tu: (*Regie).Autoroute, Pruefe: bedanktSich}}}
		if err := SpieleRegie(context.Background(), runde, Regiebesetzung{Name: "x", Lokal: true, Still: true, Ordner: ordner, Uhr: time.Sleep}, func(e Ergebnis) {
			if e.Fehler != "" {
				t.Error(e)
			}
		}); err != nil {
			t.Fatal(err)
		}
	})
}

// Lehnt das Spiel alles ab, muss die KI den Grund lesen. Sonst schickt sie
// dasselbe immer wieder.
func TestStorytellerErfaehrtDenGrund(t *testing.T) {
	t.Setenv("GALAXY_SPAR_CONFIG", t.TempDir()+"/config.json")
	ordner := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		m := &liestAbsage{}
		runde := Regierunde{"Absage", []Regieschritt{{Name: "unbekannte Person", Tu: brauchtAuftrag}}}
		if err := SpieleRegie(context.Background(), runde, Regiebesetzung{Modell: m, Name: "x", Ordner: ordner, Uhr: time.Sleep}, func(Ergebnis) {}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(m.absage, "1 (call): ") {
			t.Errorf("die KI erfährt den Grund nicht: %q", m.absage)
		}
	})
}

type liestAbsage struct {
	drehbuch
	dran   bool
	absage string
}

func (m *liestAbsage) Chat(_ context.Context, r provider.Request) (*provider.Response, error) {
	if !m.dran {
		m.dran = true
		return &provider.Response{ToolCalls: []provider.ToolCall{{ID: "a", Name: "act", Arguments: `{"actions":[{"do":"call","person":"niemand","text":"Hallo, Sturmvogel. Ich habe eine Frage."}]}`}}}, nil
	}
	if m.absage == "" {
		m.absage = r.Messages[len(r.Messages)-1].Content
	}
	return &provider.Response{ToolCalls: []provider.ToolCall{{ID: "w", Name: "wait", Arguments: "{}"}}}, nil
}

func starteRegie(t *testing.T, r *Regie, m provider.ChatModel, ordner string, wartet chan struct{}) (func(), *companion.Controller) {
	t.Helper()
	r.ruhig = func() { wartet <- struct{}{} }
	cfg := config.Default()
	cfg.Anbieter, cfg.BasisURL, cfg.Modell, cfg.BegleiterName, cfg.Sprache = "custom", "http://127.0.0.1:1/v1", "x", "Storyteller", "de"
	c, err := companion.New(cfg, r, m)
	if err != nil {
		t.Fatal(err)
	}
	c.SetzeKollegen(r.Begleiter)
	c.SetzeKonfigurationspfad(filepath.Join(ordner, "config.json"))
	ctx, ende := context.WithCancel(context.Background())
	if err := c.Start(ctx); err != nil {
		t.Fatal(err)
	}
	return func() { c.Stop(); ende() }, c
}
