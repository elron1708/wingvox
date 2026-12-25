package companion

import (
	"context"
	"strings"
	"testing"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/wissen"
)

func nennt(t *testing.T, text string, worte ...string) {
	t.Helper()
	for _, w := range worte {
		if !strings.Contains(text, w) {
			t.Errorf("fehlt %q in:\n%s", w, text)
		}
	}
}

func TestLaufenderAuftragNenntRestUndZeit(t *testing.T) {
	c, _ := verkaufsCrew(t, "Wie lange habe ich noch?")
	got := c.laufenderAuftrag(map[string]any{"title": "Lieferung", "objective": "2/9 Filter zu Dock A · 0 in deinem Frachtraum", "reward": "5.000 Cr",
		"seconds_left": 1500.0, "where": map[string]any{"name": "Dock A", "sector_name": "Ostukar"}})
	nennt(t, got, "Es fehlen noch 7 Filter", "Ziel: Dock A, Sektor Ostukar", "Lohn: 5.000 Cr", "noch etwa 25 Minuten")
}

func TestEigenesSchiffBleibtGetrennt(t *testing.T) {
	c, _ := verkaufsCrew(t, "")
	c.buch = bordbuch{}
	c.buch.lerne(`{"player_ship":{"id":99,"name":"Falke","hull":80,"shield":100,"cargo":{"ice":3}},"led_ships":[{"id":1,"name":"Biene","doing":"Baut Eis ab","order":"Auto-Bergbau","cargo":{"ice":70}}]}`)
	for frage, eigen := range map[string]bool{"Was hat mein Schiff geladen?": true, "Wie steht es um den Falke?": true, "Was hat Biene geladen?": false, "Was machen die Schiffe?": false} {
		c.frage = frage
		if c.meintEigenes() != eigen {
			t.Errorf("%s: eigenes = %v", frage, !eigen)
		}
	}
	c.frage = "Was hat mein Schiff geladen?"
	got := c.eigenesSchiff()
	nennt(t, got, "Falke", "Hülle 80 Prozent", "3 Eis")
	if strings.Contains(got, "Biene") || strings.Contains(c.schiffsbericht(), "Falke") {
		t.Errorf("vermischt: %s / %s", got, c.schiffsbericht())
	}
	if !c.nurEigenes(&deutung{auftraege: []auftrag{{befehl: "repair"}}}) || c.nurEigenes(&deutung{auftraege: []auftrag{{befehl: "protect"}}}) {
		t.Error("Befehl fuer das eigene Schiff falsch zugeordnet")
	}
}

func TestSpielerRedetVonSich(t *testing.T) {
	const falsch = `{"sinn":"Spieler muss liefern.","art":"order","thema":"other","orders":[{"ship":"Autohändler 2","order":"hold"}]}`
	m := &drehbuchModell{deutungen: []string{falsch}, antworten: antwortenSatz("Sieben Filter fehlen dir noch.")}
	if befehle, _ := funke(t, m, "Briefe, Filter muss ich noch mal liefern.", ""); len(befehle) != 0 {
		t.Errorf("daraus wurde ein Befehl: %v", befehle)
	}
}

func TestHoerSchleife(t *testing.T) {
	for text, soll := range map[string]bool{
		strings.Repeat("der Regen ist auf der Leiter, ", 5): true,
		"Magpie, flieg nach Hause und dann wieder zurück":   false,
		"ja ja, mach das mal bitte":                         false,
	} {
		if hoerSchleife(text) != soll {
			t.Errorf("%q: %v", text, !soll)
		}
	}
}

func TestHandbuchLegtNurDieGewaehlteSeiteVor(t *testing.T) {
	c, _ := verkaufsCrew(t, "Wo kann ich reparieren?")
	c.seiten = []wissen.Seite{{Kapitel: "Handel", Titel: "Kaufen", Text: "Waren kaufst du am Markt."}, {Kapitel: "Stationen", Titel: "Reparieren", Text: "Die Seite Schiff repariert den Rumpf."}}
	m := &drehbuchModell{antworten: antwortenSatz(`{"seiten":[2]}`, `{"seiten":[0]}`)}
	c.model = m
	got := c.ausDemHandbuch(context.Background(), nil)
	nennt(t, got, "repariert den Rumpf")
	if strings.Contains(got, "Markt") {
		t.Errorf("zu viel gelesen: %s", got)
	}
	nennt(t, c.ausDemHandbuch(context.Background(), nil), "nichts Passendes")
}

func TestLiesHandbuchHoltJedesKapitel(t *testing.T) {
	c, _ := verkaufsCrew(t, "")
	c.host = &customCallHost{callFn: func(_ string, a map[string]any) (*mcp.ToolResult, error) {
		switch a["topic"] {
		case nil:
			return textErgebnis(`{"chapters":[{"title":"Handel","about":"Waren","topic":"1"},{"title":"Karte","about":"Sektoren","topic":"2"}]}`), nil
		case "1":
			return textErgebnis(`{"pages":[{"chapter":"Handel","title":"Kaufen","text":"Am Markt."}]}`), nil
		}
		return textErgebnis(`{"pages":[{"chapter":"Karte","title":"Zoom","text":"Mit dem Mausrad."}]}`), nil
	}}
	if s := c.liesHandbuch(context.Background(), mcp.Tool{Name: "handbook"}); len(s) != 2 || s[1].Titel != "Zoom" {
		t.Errorf("%+v", s)
	}
}

// Ein Cloud-Modell bekommt die Anleitung und die Daten des Spiels ungekuerzt.
func TestWolkeBekommtAlles(t *testing.T) {
	raw := `{"personality":"ruhig","how_to_talk":"` + strings.Repeat("Rede knapp. ", 60) + `","orders":[{"order":"hold","does":"Stop"},{"order":"sell","needs":"ware","does":"Sell goods"}],"limits":"No cheating at the end."}`
	nennt(t, wolkenBriefing(raw, false), "ruhig", "hold", "sell", "No cheating at the end.", strings.TrimSpace(strings.Repeat("Rede knapp. ", 60)))
	lang := `{"ships":[` + strings.TrimSuffix(strings.Repeat(`{"name":"Biene","note":null},`, 200), ",") + `],"ende":"da"}`
	got := schlankesJSON(lang)
	nennt(t, got, `"ende":"da"`)
	if strings.Contains(got, "null") || strings.Count(got, "Biene") != 200 {
		t.Error("falsch gespart")
	}
}
