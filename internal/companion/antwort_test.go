package companion

import (
	"context"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// antwortAuf spielt eine Frage mit fester Deutung und festem Satz des Modells.
func antwortAuf(t *testing.T, frage, thema, rede string) string {
	t.Helper()
	host := &customCallHost{callFn: func(name string, _ map[string]any) (*mcp.ToolResult, error) {
		switch name {
		case "state":
			return textErgebnis(gespraechsLage), nil
		case "missions":
			return textErgebnis(gespraechsAuftraege), nil
		}
		return textErgebnis(`{"ok":true}`), nil
	}}
	c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: "Nova"}, host,
		&drehbuchModell{deutungen: []string{`{"sinn":"x","art":"question","thema":"` + thema + `","orders":[]}`}, antworten: []*provider.Response{{Text: rede}, {Text: rede}}})
	if err != nil {
		t.Fatal(err)
	}
	c.angebot = append(c.angebot, befehlsart{"fit_module", "x"})
	c.buch.lerne(gespraechsLage)
	c.frage = frage
	antwort, _ := c.beantworte(context.Background(), []mcp.Tool{spielOrderGanz, {Name: "say"}, {Name: "state"}, {Name: "missions"}}, `{"events":[{"event":"chat"}]}`)
	return antwort
}

func TestFertigeAntworten(t *testing.T) {
	for _, p := range []struct{ frage, thema, soll string }{
		{"Reicht die Zeit für den Auftrag, wie viele Minuten sind es?", "missions", "noch etwa 46 Minuten"},
		{"Was hast du mit dem letzten Handel verdient?", "money", "Reiter Finanzen"},
		{"Für wie viel hat Autohändler 1 die verkauft?", "screen", "163 Scanner-Arrays"},
		{"Ist mein Laderaum schon voll?", "own", "Du hast geladen: 4 "},
		{"Kannst du mein Schiff mit steuern?", "me", "fliegst nur du"},
		{"Kannst du die Schiffe aufrüsten, die du steuerst?", "ships", "Ja, ich kann deine Schiffe aufrüsten"}, // „steuerst“ ist nicht „teuer“
	} {
		if got := antwortAuf(t, p.frage, p.thema, "Das weiß ich nicht."); !strings.Contains(got, p.soll) {
			t.Errorf("%s: %q", p.frage, got)
		}
	}
}

func TestStatusberichtLaesstKeinSchiffWeg(t *testing.T) {
	got := antwortAuf(t, "Wie läuft es, was machen meine Schiffe?", "ships", "Magpie 1 bringt Eis nach Cyrlan.")
	nennt(t, got, "Magpie 1", "Autohändler 1", "Autohändler 2")
	alle := "Magpie 1 bringt Eis weg, Autohändler 1 liefert Scanner-Arrays und Autohändler 2 kauft ein."
	if got := antwortAuf(t, "Statusbericht", "ships", alle); got != alle {
		t.Errorf("vollstaendiger Satz verworfen: %q", got)
	}
}

func TestDerAndereHaendler(t *testing.T) {
	c := &Controller{besprochen: "2", frage: "Und was macht der andere Händler?"}
	c.buch.lerne(gespraechsLage)
	if got := c.schiffsbericht(); !strings.HasPrefix(got, "Autohändler 2") || strings.Contains(got, "Autohändler 1") {
		t.Error(got)
	}
	c.frage = "Was machen die anderen Schiffe?"
	if c.derAndere() != nil {
		t.Error("die anderen sind mehrere")
	}
}

func TestJobsStehenNichtAufDemBildschirm(t *testing.T) {
	for frage, soll := range map[string]string{"Was steht hier in der Nähe an Jobs an?": "missions", "Warum ist der Knopf beim Auftrag grau?": "screen"} {
		if got := (&Controller{frage: frage}).themaZu("screen"); got != soll {
			t.Errorf("%s: %s", frage, got)
		}
	}
}

func TestPauseFuerHaendlerIstEinBefehl(t *testing.T) {
	for satz, soll := range map[string]int{"Ihr zwei Händler, macht mal Pause.": 2, "Ich mach jetzt Pause.": 0, "Mach mal keine Pause, Händler.": 0} {
		c := &Controller{frage: satz}
		c.buch.lerne(gespraechsLage)
		if s := c.sollenPausieren(); len(s) != soll {
			t.Errorf("%s: %d Schiffe", satz, len(s))
		}
	}
}

func TestNichtsGesagtIstKeineRueckfrage(t *testing.T) {
	c := &Controller{frage: "Ich habe doch gar nichts gesagt."}
	c.buch.lerne(gespraechsLage)
	if !strings.Contains(plauschAbsicht(c.frage), "verhört") {
		t.Error("Absicht")
	}
	if _, _, gemeint := c.rueckfrage(time.Now()); gemeint {
		t.Error("ging ins Gedaechtnis")
	}
}
