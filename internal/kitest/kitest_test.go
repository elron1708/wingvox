package kitest

import (
	"context"
	"errors"
	"strings"
	"testing"

	"galaxyspar/internal/config"
	"galaxyspar/internal/provider"
)

// musterschueler loest jede Aufgabe so, wie es ein gutes Modell taete.
type musterschueler struct{ dumm, kaputt bool }

func (musterschueler) ActiveModel() string          { return "muster" }
func (musterschueler) Models() []provider.ModelInfo { return nil }
func (m musterschueler) Chat(_ context.Context, r provider.Request) (*provider.Response, error) {
	if m.kaputt {
		return nil, &provider.APIError{Art: "network", Nachricht: "zu langsam"}
	}
	letzte := r.Messages[len(r.Messages)-1]
	if letzte.Role == "tool" {
		return &provider.Response{Text: "STILL"}, nil
	}
	sag := func(t string) *provider.Response {
		return &provider.Response{ToolCalls: []provider.ToolCall{{ID: "s", Name: "say", Arguments: `{"text":"` + t + `"}`}}}
	}
	tu := func(a string) *provider.Response {
		x := sag("Verstanden.")
		x.ToolCalls = append([]provider.ToolCall{{ID: "o", Name: "order", Arguments: a}}, x.ToolCalls...)
		return x
	}
	if m.dumm {
		return tu(`{"ship":7,"action":"dock"}`), nil
	}
	beide := tu(`{"ship":7,"action":"follow_player"}`)
	beide.ToolCalls = append(tu(`{"ship":12,"action":"follow_player"}`).ToolCalls[:1], beide.ToolCalls...)
	for muster, a := range map[string]*provider.Response{
		"folge mir": tu(`{"ship":7,"action":"follow_player"}`), "mich beschützen": tu(`{"ship":"Kestrel","action":"escort_player"}`),
		"Nummer 31": tu(`{"ship":12,"action":"attack","target":31}`), "zur Reparatur": tu(`{"ship":12,"action":"repair"}`),
		"Eis abbauen": tu(`{"ship":7,"action":"mine"}`), "stopp, bleib": tu(`{"ship":7,"action":"stop"}`),
		"Wie viel Geld": sag("Wir haben 48.250 Credits."), "ist beschädigt": sag("Die Kestrel, Hülle bei 41 Prozent."),
		"Eis am besten": sag("Varna Station zahlt 61 Credits."), "Danke, das": sag("Gern."),
		"mal flicken": tu(`{"ship":12,"action":"repair"}`), "beide folgen": beide, "vergiss das Eis": tu(`{"ship":7,"action":"escort_player"}`),
		"dein Triebwerk": tu(`{"ship":12,"action":"repair_module","module":"engine"}`), "besseren Schild": tu(`{"ship":7,"action":"swap_module","module":"shield"}`), "Container einsammeln": tu(`{"ship":7,"action":"collect_loot"}`),
		"Sollen wir": sag("Lieber erst Kestrel reparieren."), "Wie heißt der": sag("Das weiß ich nicht."),
	} {
		if strings.Contains(letzte.Content, muster) {
			return a, nil
		}
	}
	return &provider.Response{Text: "STILL"}, nil
}

func lauf(t *testing.T, m provider.ChatModel) Bericht {
	t.Helper()
	ordner := t.TempDir()
	t.Setenv("GALAXY_SPAR_CONFIG", ordner+"/config.json")
	tools, echt := Befehle(ordner + "/config.json")
	if echt {
		t.Fatal("Ersatzbefehle erwartet")
	}
	b, err := Pruefe(context.Background(), "muster", m, config.Default(), tools, ordner, nil)
	if err != nil && !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	return b
}

func TestAufgabenSindLoesbar(t *testing.T) {
	if b := lauf(t, musterschueler{}); b.Treffer() != Anzahl() {
		t.Fatalf("Ein gutes Modell muss alles schaffen:\n%s", b.Zeilen())
	}
}

func TestFalscheBefehleZaehlenNicht(t *testing.T) {
	// Den unnoetigen Befehl nach „Danke“ und bei „Sollen wir?“ haelt schon das Programm auf.
	if b := lauf(t, musterschueler{dumm: true}); b.Treffer() > 2 {
		t.Fatalf("Falsche Befehle wurden gewertet:\n%s", b.Zeilen())
	}
}

func TestZuLangsamesModellWirdAbgebrochen(t *testing.T) {
	b := lauf(t, musterschueler{kaputt: true})
	if b.Abbruch == "" || Besser(b, Bericht{Ergebnisse: []Ergebnis{{Richtig: true, Sekunden: 2}}}) {
		t.Fatalf("Abbruch fehlt:\n%s", b.Zeilen())
	}
}
