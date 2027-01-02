package companion

import (
	"context"
	"testing"
)

// Was das kleine Modell erfindet, muss man fliegen koennen.
func TestEntwurfWirdFliegbar(t *testing.T) {
	_, _, c := spieleMissionen(t, false, nil)
	hier, hin := sektor{id: 1, name: "Lundre"}, sektor{id: 2, name: "Halvern", spruen: 1}
	c.erz.missionen.hier = &hier.id
	c.erz.regie.maschine = map[string]string{"kr": "Lancer"}
	orte := []sektor{hin, hier}
	haefen := []hafen{{20, "Halvern-Außenposten", hin}}
	gegner := []fraktion{{id: "kr", name: "Rote Krallen"}}
	const anlass = "Die Roten Krallen stören seit heute früh den Funk."
	baue := func(a string, s ...baustein) (*auftragsplan, string) {
		return c.baue(context.Background(), nil, &figur{}, entwurf{Anlass: a, Titel: "Stille in Halvern", Schritte: s}, orte, haefen, gegner, "Halvern Lundre")
	}
	p, problem := baue(anlass,
		baustein{"andocken", "Halvern", "keiner", 0}, // nur der Sektor genannt
		baustein{"vertreiben", "Halvern", "Rote Krallen", 9})
	if problem != "" || len(p.schritte) != 3 || p.ziel != hin || p.titel != "Stille in Halvern" {
		t.Fatalf("%q %+v", problem, p)
	}
	schritt := func(i int) map[string]any { return p.schritte[i].(map[string]any) }
	if schritt(0)["goto"] == nil || schritt(1)["dock"] != 20.0 || schritt(2)["destroy"].(map[string]any)["count"] != 3.0 {
		t.Fatalf("%+v", p.schritte)
	}
	for name, e := range map[string]struct {
		a string
		s baustein
	}{
		"kein Gegner":     {anlass, baustein{"vertreiben", "Halvern", "keiner", 2}},
		"keine Station":   {anlass, baustein{"andocken", "Lundre", "keiner", 0}},
		"schon dort":      {anlass, baustein{"erkunden", "Lundre", "keiner", 0}},
		"fremder Ort":     {anlass, baustein{"erkunden", "Atlantis", "keiner", 0}},
		"Wrack":           {"In Halvern treibt ein Wrack mit wertvoller Ladung.", baustein{"erkunden", "Halvern", "keiner", 0}},
		"Anlass woanders": {"In Lundre haben die Roten Krallen den Funk gestört.", baustein{"erkunden", "Halvern", "keiner", 0}},
		"Lohn":            {"In Halvern wartet eine hohe Belohnung auf dich.", baustein{"erkunden", "Halvern", "keiner", 0}},
	} {
		if p, problem := baue(e.a, e.s); problem == "" {
			t.Errorf("%s: %+v", name, p)
		}
	}
}

func TestDankOhneFragen(t *testing.T) {
	for rede, soll := range map[string]string{
		"Danke, das ist erledigt. Aber was war das eigentlich?": "Danke, das ist erledigt.",
		"Ist das alles? Danke dir.":                             "Danke dir.",
		"Gut gemacht.":                                          "Gut gemacht.",
	} {
		if ist := ohneFragen(rede); ist != soll {
			t.Errorf("%q", ist)
		}
	}
}

func TestOrtsnamenSindKeinTitel(t *testing.T) {
	orte := []sektor{{name: "Lundre"}, {name: "Halvern"}}
	if !nurOrte("Lundre Halvern", orte, nil) || nurOrte("Stille in Halvern", orte, nil) {
		t.Error("Titel falsch beurteilt")
	}
}

func TestVerschriebeneOrte(t *testing.T) {
	_, _, c := spieleMissionen(t, false, nil)
	for text, soll := range map[string]string{
		"Jäger haben Halvarenn angegriffen.": "Jäger haben Halveron angegriffen.",
		"Bei Halverons Tor ist Ruhe.":        "Bei Halverons Tor ist Ruhe.",
		"Händler meiden Halvorin.":           "Händler meiden Halvorin.", // gibt es wirklich
	} {
		if got := c.ortRichtig(text, "Halveron", "Halveron Halvorin"); got != soll {
			t.Errorf("%q", got)
		}
	}
}

func TestGleicheKaempfeWerdenEiner(t *testing.T) {
	k := func(n int) baustein { return baustein{Tun: "vertreiben", Wo: "Halvern", Gegner: "Brut", Anzahl: n} }
	besuch := baustein{Tun: "andocken", Wo: "Lundre"}
	if got := zusammen([]baustein{k(2), k(1), besuch, k(3)}); len(got) != 3 || got[0].Anzahl != 3 || got[2].Anzahl != 3 {
		t.Errorf("%+v", got)
	}
}
