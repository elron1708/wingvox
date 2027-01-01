package companion

import (
	"fmt"
	"strings"
	"testing"

	"galaxyspar/internal/provider"
)

func satz(t string) *provider.Response { return &provider.Response{Text: t} }

func TestFreierSatzWirdVerstandenUndAusgefuehrt(t *testing.T) {
	for _, f := range []struct{ satz, deutung, rede, befehle, gesagt string }{
		{"Sieh zu, dass der erste Händler wieder Kohle ranschafft", `{"art":"order","thema":"other","orders":[{"ship":"Autohändler 1","order":"arbeit"}]}`,
			"Geht klar, Autohändler 1 schuftet wieder.", "[auto_trade 2]", "schuftet wieder"},
		{"Magpie bleibt da, der Rest kommt zu mir", `{"art":"order","thema":"other","orders":[{"ship":"DU Magpie 1","order":"hold"},{"ship":"Autohändler 1","order":"herkommen"},{"ship":"Autohändler 2","order":"herkommen"}]}`,
			"Magpie wartet, die Händler kommen.", "[follow 2 99 follow 3 99 hold 1]", "DU Magpie 1: Wir halten die Stellung"},
		{"Holt euch Raider A", `{"art":"order","thema":"other","orders":[{"ship":"all","order":"attack","what":"Raider A"}]}`, "Auf ihn!", "[attack 1 50 attack 2 50 attack 3 50]", "Auf ihn"},
		// Erfundene Zahlen und Reden über den Spieler ersetzt Wingvox durch die Tatsachen.
		{"Haltet mal alle an", `{"art":"order","thema":"other","orders":[{"ship":"all","order":"hold"}]}`, "Der Spieler will, dass 17 Schiffe anhalten.", "[hold 1 hold 2 hold 3]", "Alle 3 Schiffe"},
		{"Was treiben die denn so?", `{"art":"question","thema":"ships","orders":[]}`, "Alles 99 Prozent.", "[]", "DU Magpie 1 meldet gerade nichts"},
		{"Boah ist das schön hier", `{"art":"talk","thema":"other","orders":[]}`, "Ja, da bleibt einem die Luft weg.", "[]", "Luft weg"},
	} {
		m := &drehbuchModell{deutungen: []string{f.deutung}, antworten: []*provider.Response{satz(f.rede)}}
		befehle, gesagt := funke(t, m, f.satz, "")
		if fmt.Sprint(befehle) != f.befehle || len(gesagt) != 1 || !strings.Contains(gesagt[0], f.gesagt) {
			t.Errorf("%s: %v, gesagt %q", f.satz, befehle, gesagt)
		}
	}
}

func TestStatusberichtInGanzenSaetzen(t *testing.T) {
	c, _ := verkaufsCrew(t, "Statusbericht")
	c.buch = bordbuch{}
	c.buch.lerne(`{"credits":1369187,"led_ships":[{"id":1,"name":"Biene","doing":"Baut Silizium ab","order":"Auto-Bergbau","hull":100,"sector_name":"Ostukar"},{"id":2,"name":"Hermes","doing":"Nach Varna: kauft 59 Eis","order":"Auto-Handel","hull":41,"cargo":{"ice":3}},{"id":3,"name":"Rolf","doing":"Sucht Arbeit","order":"Position halten"}]}`)
	c.absagen = map[string]string{"3": "Laderaum voll"}
	got := c.schiffsbericht()
	for _, w := range []string{"Biene baut Silizium ab, Sektor Ostukar, unbeschädigt.", "Hermes ist unterwegs nach Varna und will dort 59 Eis kaufen, beschädigt, nur noch 41 Prozent Hülle, geladen: 3 Eis.", "Rolf hat gerade nichts zu tun, konnte den letzten Befehl nicht ausführen: Laderaum voll."} {
		if !strings.Contains(got, w) {
			t.Errorf("fehlt %q in:\n%s", w, got)
		}
	}
	if c.tausender(1369187) != "1.369.187" || c.tausender(999) != "999" {
		t.Error(c.tausender(1369187))
	}
}

func TestFigurenSatz(t *testing.T) {
	for ein, aus := range map[string]string{
		"du zahlst dafür\nIch weiß es nicht.": "Du zahlst dafür",
		"komm nur her, ich warte":             "Komm nur her, ich warte.",
		"Ich weiß es nicht.":                  "Ich weiß es nicht.",
	} {
		if got := figurenSatz(ein); !strings.HasPrefix(got, aus) || strings.Count(got, "weiß") > strings.Count(aus, "weiß") {
			t.Errorf("%q: %q", ein, got)
		}
	}
}

func antwortenSatz(texte ...string) (out []*provider.Response) {
	for _, t := range texte {
		out = append(out, satz(t))
	}
	return out
}
