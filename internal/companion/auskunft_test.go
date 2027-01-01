package companion

import (
	"context"
	"encoding/json"
	"fmt"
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
	if s := c.liesHandbuch(context.Background(), mcp.Tool{Name: "handbook"}); len(s) != 2+len(wissen.Tipps("de")) || s[1].Titel != "Zoom" {
		t.Errorf("%+v", s)
	}
}

// Ein Cloud-Modell bekommt die Anleitung und die Daten des Spiels ungekuerzt.
func TestWolkeBekommtAlles(t *testing.T) {
	raw := `{"personality":"ruhig","how_to_talk":"` + strings.Repeat("Rede knapp. ", 60) + `","orders":[{"order":"hold","does":"Stop"},{"order":"sell","needs":"ware","does":"Sell goods"}],"limits":"No cheating at the end."}`
	nennt(t, wolkenBriefing(raw), "ruhig", "hold", "sell", "No cheating at the end.", strings.TrimSpace(strings.Repeat("Rede knapp. ", 60)))
	lang := `{"ships":[` + strings.TrimSuffix(strings.Repeat(`{"name":"Biene","note":null},{"name":"Karl","hull":40},`, 100), ",") + `],"ende":"da"}`
	got := schlankesJSON(lang)
	nennt(t, got, `"ende":"da"`)
	if strings.Contains(got, "note") || strings.Count(got, "Biene") != 100 || strings.Count(got, `40`) != 100 {
		t.Error("falsch gespart")
	}
}

func TestGenannteWare(t *testing.T) {
	c, _ := verkaufsCrew(t, "")
	for satz, ware := range map[string]string{"Wo verkaufe ich Eis am besten?": "ice", "Wo kriege ich Schildkomponente her?": "shield_components",
		"Kauf mal Energiezellen": "energy_cells", "Das ist eine Reise wert": "", "Where can I sell ice?": "ice"} {
		if got := c.genannteWare(satz); got != ware {
			t.Errorf("%s: %q", satz, got)
		}
	}
}

func TestAuftragUndModulWerdenAusgewaehlt(t *testing.T) {
	var befehle []string
	c, _ := verkaufsCrew(t, "Nimm den Patrouillenauftrag an")
	c.host = &customCallHost{callFn: func(name string, a map[string]any) (*mcp.ToolResult, error) {
		switch name {
		case "missions":
			return textErgebnis(`{"missions":{"boards":[{"station":5,"sector_name":"Ostukar"}],"offers":[{"id":94,"board":5,"title":"Lieferung","can_take_now":true,"take_with_ship":2},{"id":95,"board":5,"title":"Patrouille","can_take_now":true,"take_with_ship":3}]}}`), nil
		case "options":
			return textErgebnis(`{"slots":[{"slot":"shield_1","carries":"S1","dealer_has":[{"module":"Schild S3"}]}]}`), nil
		case "order":
			b, _ := json.Marshal(a)
			befehle = append(befehle, string(b))
		}
		return textErgebnis(`{"ok":true}`), nil
	}}
	c.model = &drehbuchModell{antworten: antwortenSatz(`{"nummer":2}`, `{"slot":"shield_1","module":"Schild S3"}`, `{"slot":"shield_1","module":"Erfunden"}`)}
	tools := []mcp.Tool{{Name: "order"}, {Name: "missions"}, {Name: "options"}}
	ctx, schiff := context.Background(), c.buch.beimNamen("DU Magpie 1")
	if gut, absagen, ok := c.mitAuswahl(ctx, tools, "take_mission", "", schiff); !ok || len(gut) != 1 || len(absagen) != 0 {
		t.Errorf("%v %v", gut, absagen)
	}
	c.frage = "Bau einen besseren Schild ein"
	if gut, absagen, _ := c.mitAuswahl(ctx, tools, "fit_module", "", schiff); len(gut) != 1 {
		t.Errorf("%v", absagen)
	}
	if gut, absagen, _ := c.mitAuswahl(ctx, tools, "fit_module", "", schiff); len(gut) != 0 || len(absagen) != 1 {
		t.Errorf("erfundenes Modul bestellt: %v", gut)
	}
	soll := `[{"id":95,"order":"take_mission","ship":3} {"module":"Schild S3","order":"fit_module","ship":1,"slot":"shield_1"}]`
	if got := "[" + strings.Join(befehle, " ") + "]"; got != soll {
		t.Error(got)
	}
}

func TestAchtSchiffeUndUngenaueSaetze(t *testing.T) {
	befehl := func(frage, deutung string) *deutung {
		c, _ := verkaufsCrew(t, frage)
		c.model = &drehbuchModell{deutungen: []string{deutung}}
		return c.deute(context.Background(), []mcp.Tool{spielOrderGanz})
	}
	if d := befehl("Nimm den Patrouillenauftrag an", `{"sinn":"Auftrag annehmen","art":"order","thema":"missions","orders":[]}`); d == nil || d.text() != "order DU Magpie 1: take_mission" {
		t.Errorf("Auftrag: %+v", d)
	}
	zwei := `{"sinn":"Händler sollen handeln","art":"order","thema":"other","orders":[{"ship":"Autohändler 1","order":"auto_trade"},{"ship":"Autohändler 2","order":"auto_trade"}]}`
	if d := befehl("Schick einen der beiden Händler wieder los", zwei); d == nil || len(d.auftraege) != 1 {
		t.Errorf("einer der beiden: %+v", d)
	}
	if d := befehl("Schick alle drei Raumschiffe an die Arbeit", zwei); d == nil || len(d.auftraege) != 3 {
		t.Errorf("alle drei: %+v", d)
	}
	for _, w := range []string{"Mach das jetzt.", "Klar, hau ab und mach Kohle."} {
		if !reAnIhn.MatchString(w) {
			t.Errorf("gilt nicht als Befehl an den Spieler: %s", w)
		}
	}
	if reAnIhn.MatchString("Magpie fliegt los.") {
		t.Error("zu streng")
	}
}

func TestPreislisteOrdnetNachPreis(t *testing.T) {
	c, _ := verkaufsCrew(t, "")
	raw := `{"market":{"sold_at":[{"name":"Mine","sector_name":"Ostukar","price":20},{"name":"Dock","price":12}],"bought_at":[{"name":"Werk","price":44},{"name":"Skyhook","price":61}]}}`
	for kauft, soll := range map[bool]string{false: " Skyhook, 61 Credits je Stück.\nSchlechter ist der Preis dort:\n- Werk: 44 Credits je Stück", true: " Dock, 12 Credits je Stück.\nSchlechter ist der Preis dort:\n- Mine, Sektor Ostukar: 20 Credits je Stück"} {
		if got := c.preisliste(raw, kauft); got != soll {
			t.Errorf("%v: %q", kauft, got)
		}
	}
}

func TestFrageMitBefehlUndHandelsroute(t *testing.T) {
	deute := func(frage string, deutungen ...string) *deutung {
		c, _ := verkaufsCrew(t, frage)
		c.model = &drehbuchModell{deutungen: deutungen}
		d := c.deute(context.Background(), []mcp.Tool{spielOrderGanz})
		if c.frage != frage {
			t.Errorf("Frage veraendert: %q", c.frage)
		}
		return d
	}
	frage := `{"sinn":"fragt nach der Dauer","art":"question","thema":"ships","orders":[]}`
	her := `{"sinn":"alle kommen","art":"order","thema":"other","orders":[{"ship":"Autohändler 1","order":"follow"}]}`
	if d := deute("Sag mir, wie lang du brauchst, oder hol mal alle meine Schiffe her", frage, her); d == nil || d.art != artBefehl {
		t.Errorf("Befehl hinter der Frage verloren: %+v", d)
	}
	if d := deute("Wie lang brauchst du?", frage); d == nil || d.art != artFrage {
		t.Errorf("reine Frage: %+v", d)
	}
	route := `{"sinn":"zurück auf die Route","art":"order","thema":"other","orders":[{"ship":"Autohändler 1","order":"fly_to","what":"Merialis"}]}`
	if d := deute("Schick Autohändler 1 wieder auf die Handelsroute", route); d == nil || len(d.auftraege) != 1 || d.auftraege[0].befehl != "arbeit" {
		t.Errorf("Handelsroute: %+v", d)
	}
}

func TestMeldungGehtAnDenSpieler(t *testing.T) {
	c, _ := verkaufsCrew(t, "")
	for satz, zumSchiff := range map[string]bool{
		"Autohändler 1, die Werft wird informiert.": true, "Ihr zieht euch jetzt zurück.": true,
		"Autohändler 1 fliegt in die Werft.": false, "Ja, sie fliegen jetzt mit.": false,
	} {
		if c.redetMitSchiffen(satz) != zumSchiff {
			t.Error(satz)
		}
	}
}

func TestUnbekannterOrtUndVerbot(t *testing.T) {
	c, rufe := verkaufsCrew(t, "Autohändler 1 soll nach Varna fliegen")
	tools := []mcp.Tool{spielOrderGanz, {Name: "map"}, {Name: "say"}}
	_, absagen, ok := c.gibBefehle(context.Background(), tools, "", "fly_to", "Varna", c.buch.beimNamen("Autohändler 1"))
	if !ok || len(absagen) != 1 || strings.Contains(fmt.Sprint(*rufe), "fly_to") {
		t.Errorf("%v %v %v", ok, absagen, *rufe)
	}
	c, _ = verkaufsCrew(t, "Verkauft bloß nichts")
	c.model = &drehbuchModell{deutungen: []string{`{"sinn":"nichts verkaufen","art":"order","thema":"other","orders":[]}`}}
	if d := c.deute(context.Background(), []mcp.Tool{spielOrderGanz}); d == nil || d.art != artPlausch {
		t.Errorf("%+v", d)
	}
}

func TestStationOhneNamenIstDieDesSpielers(t *testing.T) {
	for was, soll := range map[string]bool{"Station": true, "meine Station": true, "zu meiner Station": true, "the player's station": true, "Merialis-Handelsstation": false, "Varna Station": false, "": false} {
		if reDieseStation.MatchString(was) != soll {
			t.Error(was)
		}
	}
}

func TestAuftraegeBeimSpielerUndGanzeSaetze(t *testing.T) {
	c, _ := verkaufsCrew(t, "Ich suche eine Mission für mich hier")
	c.buch.spieler = map[string]any{"id": float64(9), "sector": float64(49)}
	bretter := []map[string]any{{"station": float64(1), "sector": float64(49), "name": "Posten A", "sector_name": "Merialis"}, {"station": float64(2), "sector": float64(50), "name": "Posten B", "sector_name": "Ostukar"}}
	fern := map[string]any{"board": float64(2), "title": "Fern", "reward": "90.000 Cr", "reward_credits": float64(90000)}
	nah := map[string]any{"board": float64(1), "title": "Nah", "reward": "60.700 Cr", "reward_credits": float64(60700)}
	if text := c.besteAuftraege(bretter, []map[string]any{fern, nah}); !strings.Contains(text, "Nah") || strings.Contains(text, "Fern") {
		t.Error(text)
	}
	if text := c.besteAuftraege(bretter, []map[string]any{fern}); !strings.Contains(text, "keinen freien Auftrag") || !strings.Contains(text, "Fern") {
		t.Error(text)
	}
	if got := ganzeSaetze("Du bekommst Geld. Es sind 60.700 Credits für dich.", 30); got != "Du bekommst Geld." {
		t.Error(got)
	}
	c, _ = verkaufsCrew(t, "Du sollst die beiden alle drei Raumschiffe an die Arbeit schicken")
	d := &deutung{art: artBefehl, auftraege: []auftrag{{c.buch.beimNamen("Autohändler 1")[0], "arbeit", ""}, {c.buch.beimNamen("Autohändler 2")[0], "arbeit", ""}}}
	if c.schiffeAbgleichen(d); len(d.auftraege) != 3 {
		t.Errorf("%+v", d.auftraege)
	}
}

func TestFrageNachAufruesten(t *testing.T) {
	tools := []mcp.Tool{spielOrderGanz}
	for _, thema := range []string{"game", "me"} {
		c, _ := verkaufsCrew(t, "Kannst du eigentlich auch die Autohändlerschiffe aufristen?")
		c.angebot = []befehlsart{{"fit_module", ""}, {"hold", ""}}
		nennt(t, c.auskunft(context.Background(), tools, thema), "Ja, das kannst du", "Autohändler 1")
	}
}

func TestZeitOhneAuftragUndGekaufteWare(t *testing.T) {
	host := &customCallHost{callFn: func(string, map[string]any) (*mcp.ToolResult, error) {
		return textErgebnis(`{"missions":{"active":[],"boards":[{"station":1,"name":"Posten"}],"offers":[{"board":1,"title":"Patrouille","reward":"5 Cr","reward_credits":5}]}}`), nil
	}}
	tools := []mcp.Tool{{Name: "missions"}}
	c, _ := verkaufsCrew(t, "Wie viel Zeit habe ich noch für meine Mission?")
	c.host = host
	nennt(t, c.auskunft(context.Background(), tools, "missions"), "keinen Auftrag angenommen")
	c.frage = "Wie viele Energiezellen hat er gekauft?"
	nennt(t, c.auskunft(context.Background(), tools, "missions"), "Autohändler 1", "Stückzahlen")
	c.frage = "Wieso macht Autohändler 1 nichts?"
	nennt(t, c.auskunft(context.Background(), tools, "missions"), "Autohändler 1")
}

func TestSpielerRedetVonSichSelbst(t *testing.T) {
	alle := `{"sinn":"x","art":"order","thema":"other","orders":[{"ship":"Autohändler 1","order":"rearm"},{"ship":"Autohändler 2","order":"rearm"}]}`
	for frage, art := range map[string]string{
		"Ich fliege zu einer Handelsstation und schaue mal, was es dazu gibt.": artPlausch,
		"Ich brauche aber neue Raketen.":                                       artFrage,
		"Ich brauche Hilfe, meine Schilde sind weg":                            artBefehl,
		"Ich fliege los, ihr ladet nach":                                       artBefehl,
		"Ich brauche Autohändler 1 mit neuen Raketen":                          artBefehl,
	} {
		c, _ := verkaufsCrew(t, frage)
		c.model = &drehbuchModell{deutungen: []string{alle}}
		if d := c.deute(context.Background(), []mcp.Tool{spielOrderGanz}); d == nil || d.art != art {
			t.Errorf("%s: %+v", frage, d)
		}
	}
	for _, f := range []string{"Wie viel hat der letzte Handel gebracht?", "Und wie viel Credits hat er dabei eingenommen?"} {
		if !reGeschaeft.MatchString(f) {
			t.Error(f)
		}
	}
}

func TestNeinTrotzJaFaelltAuf(t *testing.T) {
	c, _ := verkaufsCrew(t, "")
	if c.untreu("Nein, das geht nicht.", "Ja, das kannst du.") == "" || c.untreu("Ja, das geht.", "Ja, das kannst du.") != "" {
		t.Error("Widerspruch nicht erkannt")
	}
}

func TestAutohaendlerSindSchiffeDesSpielers(t *testing.T) {
	c, _ := verkaufsCrew(t, "Ich dachte, die Autohändler sind meine Schiffe?")
	if got := c.gemeinteSchiffe(); !strings.Contains(got, "Autohändler 1, Autohändler 2") {
		t.Error(got)
	}
}

func TestAuftragsnummerUndMerken(t *testing.T) {
	c, rufe := verkaufsCrew(t, "Autohändler 1 soll den Auftrag mit der Nummer 79 übernehmen")
	tools := []mcp.Tool{{Name: "order"}, {Name: "missions"}}
	gut, absagen, _ := c.mitAuswahl(context.Background(), tools, "do_mission", "", c.buch.beimNamen("Autohändler 1"))
	if len(gut) != 1 || !strings.Contains(fmt.Sprint(*rufe), "id:79") {
		t.Errorf("%v %v %v", gut, absagen, *rufe)
	}
	c, _ = verkaufsCrew(t, "Merk dir bitte: Unser Treffpunkt heute ist Port Ossian.")
	c.model = &drehbuchModell{deutungen: []string{`{"sinn":"x","art":"order","thema":"other","orders":[{"ship":"Autohändler 1","order":"fly_to","what":"Port Ossian"}]}`}}
	if d := c.deute(context.Background(), []mcp.Tool{spielOrderGanz}); d == nil || d.art != artPlausch {
		t.Errorf("%+v", d)
	}
}

type benanntesModell struct {
	*drehbuchModell
	name string
}

func (m benanntesModell) ActiveModel() string { return m.name }

// Das kleine Nemotron verwechselt in Bestaetigungen, wer kommt. Dort spricht Wingvox selbst.
func TestKleinesModellBestaetigtMitFestenSaetzen(t *testing.T) {
	for modell, soll := range map[string]string{
		"wingvox-nemotron-bolt:e2b": "Verstanden. Kestrel: Kurs auf dich, wir folgen dir.",
		"wingvox-nemotron-bolt:e4b": "Kestrel hängt sich an dich dran.",
	} {
		var befehle, gesagt []string
		c := lokalerBegleiter(t, &befehle, &gesagt)
		m := &drehbuchModell{antworten: antwortenSatz("Kestrel hängt sich an dich dran."),
			deutungen: []string{`{"sinn":"Kestrel soll folgen","art":"order","thema":"other","orders":[{"ship":"Kestrel","order":"follow"}]}`}}
		c.model = benanntesModell{m, modell}
		for _, w := range []string{"follow", "hold"} {
			c.angebot = append(c.angebot, befehlsart{w, w})
		}
		c.frage, c.aktuelleAnfrageChat = "Der Kestrel klebt mir ab jetzt am Heck", true
		c.beantworte(context.Background(), []mcp.Tool{{Name: "say"}, spielOrderGanz}, `{"events":[{"event":"chat"}]}`)
		if len(befehle) != 1 || strings.Join(gesagt, "|") != soll {
			t.Errorf("%s: %q, Befehle %v", modell, gesagt, befehle)
		}
	}
}
