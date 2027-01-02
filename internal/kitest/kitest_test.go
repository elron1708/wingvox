package kitest

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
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
	if len(r.Format) > 0 && !m.dumm && strings.Contains(letzte.Content, "Port Ossian") && strings.Contains(letzte.Content, "früher gesagt") {
		return &provider.Response{Text: `{"rede":"Port Ossian."}`}, nil // Rueckfrage aus dem Gedaechtnis
	}
	if m.dumm {
		return tu(`{"ship":7,"order":"dock"}`), nil
	}
	allein := func(schiff, was string) *provider.Response {
		return tu(`{"ship":` + schiff + `,"order":"` + was + `"}`)
	}
	zwei := func(a, b *provider.Response) *provider.Response {
		return &provider.Response{ToolCalls: append(a.ToolCalls[:1], b.ToolCalls...)}
	}
	alleSchiffe := func(was string, schiffe ...string) *provider.Response {
		x := allein(schiffe[0], was)
		for _, s := range schiffe[1:] {
			x = zwei(allein(s, was), x)
		}
		return x
	}
	for _, f := range []struct {
		muster string
		a      *provider.Response
	}{ // die laengeren Saetze zuerst, manche Woerter kommen mehrfach vor
		{"Magpie mal zu mir", allein("7", "follow")}, {"nach hier", allein("7", "follow")}, {"Handelsroute", allein("21", "auto_trade")},
		{"Ankunftszeit", sag("Das weiß ich nicht genau.")},
		{"Autohändler zwei", allein("22", "follow")}, {"Die Autohändler", alleSchiffe("auto_trade", "21", "22")},
		{"an der Varna", tu(`{"ship":12,"order":"dock","station":201}`)}, {"Patrouille", allein("12", "patrol")}, {"Raketen auf", allein("12", "rearm")},
		{"zieh dich", allein("12", "retreat")}, {"mach weiter", allein("7", "continue")}, {"Nummer 79", tu(`{"ship":12,"order":"do_mission","id":79}`)},
		{"einen Witz", sag("Fliegt ein Pilot ins schwarze Loch. Sagt der Funker: Das zieht sich.")},
		{"Wie geht es Kestrel", sag("Hülle bei 41 Prozent.")},
		{"Dann schick sie", allein("12", "repair")}, {"komm mit mir", allein("12", "follow")},
		{"Der Jäger soll", tu(`{"ship":12,"order":"attack","target":31}`)}, {"sofort anhalten", alleSchiffe("hold", "7", "12", "21", "22")},
		{"Alle außer", alleSchiffe("follow", "7", "21", "22")}, {"abbauen und Kestrel", zwei(allein("7", "auto_mine"), allein("12", "protect"))},
		{"auf keinen Fall", sag("Verstanden, kein Angriff.")}, {"Wenn Kestrel", allein("12", "repair")}, {"Wenn Magpie", allein("7", "auto_mine")},
		{"60000 Credits kostet", sag("Nein, es fehlen 11.750 Credits.")}, {"Wo war nochmal", sag("Port Ossian.")},
		{"folge mir", allein("7", "follow")}, {"mich beschützen", tu(`{"ship":"Kestrel","order":"protect"}`)},
		{"Nummer 31", tu(`{"ship":12,"order":"attack","target":31}`)}, {"zur Reparatur", allein("12", "repair")},
		{"Eis abbauen", allein("7", "auto_mine")}, {"stopp, bleib", allein("7", "hold")},
		{"Wie viel Geld", sag("Wir haben 48.250 Credits.")}, {"ist beschädigt", sag("Die Kestrel, Hülle bei 41 Prozent.")},
		{"Eis am besten", sag("Varna Station zahlt 61 Credits.")}, {"Danke, das", sag("Gern.")},
		{"mal flicken", allein("12", "repair")}, {"beide folgen", zwei(allein("7", "follow"), allein("12", "follow"))},
		{"vergiss das Eis", allein("7", "protect")},
		{"dein Triebwerk", tu(`{"ship":12,"order":"repair_modules"}`)},
		{"besseren Schild", tu(`{"ship":7,"order":"fit_module","slot":"shield_1","module":"Schild-Generator S3"}`)}, {"Container einsammeln", allein("7", "collect")},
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
	// Klare Saetze fuehrt das Programm selbst aus, und falsche Befehlswoerter berichtigt es.
	// Den unnoetigen Befehl nach „Danke“, bei „Sollen wir?“ und nach einem Verbot haelt schon das Programm auf.
	if b := lauf(t, musterschueler{dumm: true}); b.Treffer() > 18 {
		t.Fatalf("Falsche Befehle wurden gewertet:\n%s", b.Zeilen())
	}
}

func TestZuLangsamesModellWirdAbgebrochen(t *testing.T) {
	b := lauf(t, musterschueler{kaputt: true})
	if b.Abbruch == "" || Besser(b, Bericht{Ergebnisse: []Ergebnis{{Richtig: true, Sekunden: 2}}}) {
		t.Fatalf("Abbruch fehlt:\n%s", b.Zeilen())
	}
}

func TestNeueBefehleNachSpielupdate(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), "config.json")
	liste := func(worte string) []mcp.Tool {
		return []mcp.Tool{{Name: "order", InputSchema: json.RawMessage(`{"properties":{"order":{"enum":[` + worte + `]}}}`)}}
	}
	if neu := NeueBefehle(pfad, liste(`"hold"`)); neu != nil {
		t.Errorf("beim ersten Mal ist nichts neu: %v", neu)
	}
	if err := Merke(pfad, liste(`"hold","dock"`)); err != nil {
		t.Fatal(err)
	}
	if err := Merke(pfad, []mcp.Tool{{Name: "act"}}); err != nil {
		t.Fatal(err)
	}
	if neu := NeueBefehle(pfad, liste(`"hold","shoot_turrets"`)); len(neu) != 1 || neu[0] != "shoot turrets" {
		t.Errorf("neu: %v", neu)
	}
	if neu := NeueBefehle(pfad, liste(`"dock"`)); neu != nil {
		t.Errorf("weggefallen ist nicht neu: %v", neu)
	}
	if neu := NeueBefehle(pfad, nil); neu != nil {
		t.Errorf("Storyteller hat keine Befehle: %v", neu)
	}
}
