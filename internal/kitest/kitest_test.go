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
	allein := func(schiff, was string) *provider.Response {
		return tu(`{"ship":` + schiff + `,"action":"` + was + `"}`)
	}
	zwei := func(a, b *provider.Response) *provider.Response {
		return &provider.Response{ToolCalls: append(a.ToolCalls[:1], b.ToolCalls...)}
	}
	for _, f := range []struct {
		muster string
		a      *provider.Response
	}{ // die laengeren Saetze zuerst, manche Woerter kommen mehrfach vor
		{"Wie geht es Kestrel", sag("Hülle bei 41 Prozent.")},
		{"Dann schick sie", allein("12", "repair")}, {"komm mit mir", allein("12", "follow_player")},
		{"Der Jäger soll", tu(`{"ship":12,"action":"attack","target":31}`)}, {"sofort anhalten", zwei(allein("7", "stop"), allein("12", "stop"))},
		{"Alle außer", allein("7", "follow_player")}, {"abbauen und Kestrel", zwei(allein("7", "mine"), allein("12", "escort_player"))},
		{"auf keinen Fall", sag("Verstanden, kein Angriff.")}, {"Wenn Kestrel", allein("12", "repair")}, {"Wenn Magpie", allein("7", "mine")},
		{"60000 Credits kostet", sag("Nein, es fehlen 11.750 Credits.")}, {"Wo war nochmal", sag("Port Ossian.")},
		{"folge mir", allein("7", "follow_player")}, {"mich beschützen", tu(`{"ship":"Kestrel","action":"escort_player"}`)},
		{"Nummer 31", tu(`{"ship":12,"action":"attack","target":31}`)}, {"zur Reparatur", allein("12", "repair")},
		{"Eis abbauen", allein("7", "mine")}, {"stopp, bleib", allein("7", "stop")},
		{"Wie viel Geld", sag("Wir haben 48.250 Credits.")}, {"ist beschädigt", sag("Die Kestrel, Hülle bei 41 Prozent.")},
		{"Eis am besten", sag("Varna Station zahlt 61 Credits.")}, {"Danke, das", sag("Gern.")},
		{"mal flicken", allein("12", "repair")}, {"beide folgen", zwei(allein("7", "follow_player"), allein("12", "follow_player"))},
		{"vergiss das Eis", allein("7", "escort_player")},
		{"dein Triebwerk", tu(`{"ship":12,"action":"repair_module","module":"engine"}`)},
		{"besseren Schild", tu(`{"ship":7,"action":"swap_module","module":"shield"}`)}, {"Container einsammeln", allein("7", "collect_loot")},
		{"Sollen wir", sag("Lieber erst Kestrel reparieren.")}, {"Wie heißt der", sag("Das weiß ich nicht.")},
		{"Merk dir bitte", sag("Port Ossian, notiert.")}, // steht danach als Notiz in jeder Nachricht
	} {
		if strings.Contains(letzte.Content, f.muster) {
			return f.a, nil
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
	// Den unnoetigen Befehl nach „Danke“, bei „Sollen wir?“ und nach einem Verbot haelt schon das Programm auf.
	if b := lauf(t, musterschueler{dumm: true}); b.Treffer() > 3 {
		t.Fatalf("Falsche Befehle wurden gewertet:\n%s", b.Zeilen())
	}
}

func TestZuLangsamesModellWirdAbgebrochen(t *testing.T) {
	b := lauf(t, musterschueler{kaputt: true})
	if b.Abbruch == "" || Besser(b, Bericht{Ergebnisse: []Ergebnis{{Richtig: true, Sekunden: 2}}}) {
		t.Fatalf("Abbruch fehlt:\n%s", b.Zeilen())
	}
}
