package companion

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Funde aus Dans Runde vom 2.1.2027 mit 1.5.32-test1, Namen erfunden.

// Ein Angebot am Brett ist noch kein Auftrag: Der Storyteller verwarf deshalb
// seine eigenen als doppelt, und beim Spieler kam nichts an.
func TestAngeboteAmBrettLaufenNicht(t *testing.T) {
	b := &missionsbuch{}
	b.liesAuftraege(map[string]any{
		"offered_on_boards":  []any{map[string]any{"board": 482.0, "id": 325.0, "title": "Patrouille in Halvern"}, map[string]any{"board": -1.0, "id": 9.0, "title": "Mit Biene fliegen"}},
		"yours_latest_first": []any{map[string]any{"id": 242.0, "is": "failed, or given up", "title": "Anomalie untersuchen"}, map[string]any{"id": 243.0, "is": "active", "title": "Fracht nach Varna"}}})
	if len(b.laufend) != 1 || b.laufend[0].titel != "Fracht nach Varna" || b.schonAngenommen("Halvern in Not", "") != "" {
		t.Errorf("%+v", b.laufend)
	}
}

// Eine Kurierdrohne, die nur folgt, wird bei Beschuss weggebracht, ein Jaeger nicht.
func TestTransporterFliehtBeiBeschuss(t *testing.T) {
	c, rufe, tools := bergmann(t, "", "")
	c.buch.lerne(`{"led_ships":[{"id":7,"name":"CD-10","class":"CourierDrone","order":"Mir folgen","doing":"Unterwegs"},{"id":8,"name":"Falke","class":"Wayfarer","order":"Mir folgen","doing":"Unterwegs"}]}`)
	c.aktuelleAnfrageChat = false
	schuss := `{"events":[{"event":"under_fire","ship":7},{"event":"under_fire","ship":8}]}`
	c.haeltAus = true
	c.fliehtVorBeschuss(context.Background(), tools, schuss, time.Now())
	if len(*rufe) != 0 {
		t.Errorf("gegen sein Wort: %q", *rufe)
	}
	c.haeltAus = false
	c.fliehtVorBeschuss(context.Background(), tools, schuss, time.Now())
	if r := fmt.Sprint(*rufe); strings.Count(r, "order:retreat") != 1 || !strings.Contains(r, "ship:7") {
		t.Errorf("%q", *rufe)
	}
	if got := c.berichtUeber(c.buch.beimNamen("CD-10")); !strings.Contains(got, "Mir folgen") {
		t.Errorf("ohne Auftrag: %q", got)
	}
}

func TestEntwurfKaempftGegenDenGenannten(t *testing.T) {
	_, _, c := spieleMissionen(t, false, nil)
	hin := sektor{id: 2, name: "Halvern", spruen: 1}
	c.erz.regie.maschine = map[string]string{"kr": "Lancer", "br": "Dart"}
	gegner := []fraktion{{id: "kr", name: "Rote Krallen"}, {id: "br", name: "Nebelbrut"}}
	e := entwurf{Anlass: "Die Nebelbrut stört in Halvern den Funk der Station.", Titel: "Stille in Halvern", Schritte: []baustein{{"vertreiben", "Halvern", "Rote Krallen", 2}}}
	if _, p := c.baue(context.Background(), nil, &figur{}, e, []sektor{hin}, nil, gegner, "Halvern"); !strings.Contains(p, "Nebelbrut") {
		t.Errorf("%q", p)
	}
	e.Schritte[0].Gegner = "Nebelbrut"
	if _, p := c.baue(context.Background(), nil, &figur{}, e, []sektor{hin}, nil, gegner, "Halvern"); p != "" {
		t.Errorf("%q", p)
	}
}

// „Und Autohändler 2?“ wurde zum Befehl, und der Haendler flog los.
func TestNachsatzBleibtFrage(t *testing.T) {
	c, _, _ := bergmann(t, "", "")
	c.buch.lerne(`{"led_ships":[{"id":7,"name":"Händler 1","class":"MagpieT"},{"id":8,"name":"Händler 2","class":"MagpieT"}]}`)
	befehl := func() *deutung {
		return &deutung{art: artBefehl, auftraege: []auftrag{{schiff: map[string]any{"id": 8.0, "name": "Händler 2"}, befehl: "dock"}}}
	}
	c.frage = "handeln die händler?"
	if g := c.gruppe(); len(g) != 4 {
		t.Errorf("Gruppe %q", g)
	}
	c.deut = &deutung{art: artFrage, thema: "ships"}
	c.merkeGesagtes("Händler 1 kauft Eis.", time.Now())
	c.frage = "und hädnler 2"
	if d := c.nurGefragt(befehl()); d.art != artFrage || !strings.Contains(c.frage, "Händler 2") {
		t.Errorf("%+v %q", d, c.frage)
	}
	c.frage = "und schick händler 2 nach Varna"
	if d := c.nurGefragt(befehl()); d.art != artBefehl {
		t.Error("ein echter Befehl ging verloren")
	}
}

// Ein abgelaufenes Kampfangebot zaehlte als Kampf, danach kam nur Fliegen.
func TestDerselbeAnlassIstKeineNeueGeschichte(t *testing.T) {
	r := &gefuehrteRegie{benutzt: []string{"Die Krallen haben bei Halvern unbefugte Sensordaten gesammelt und die Frequenz gestört."}}
	if !r.schonErzaehlt("Bei Tarsis wurden unbefugte Sensordaten gesammelt, und die Brut hat die Frequenz gestört.", "Tarsis Halvern Krallen Brut") {
		t.Error("derselbe Anlass ging durch")
	}
	if r.schonErzaehlt("Die Brut hat in Tarsis zwei Patrouillen angegriffen und belagert die Werft.", "Tarsis Halvern Krallen Brut") {
		t.Error("ein neuer Anlass wurde verworfen")
	}
}

func TestEigeneWorteBehaltenDieTatsachen(t *testing.T) {
	c, _, _ := bergmann(t, "", "")
	c.buch.lerne(`{"led_ships":[{"id":7,"name":"Falke","class":"Wayfarer"},{"id":8,"name":"Biene","class":"Magpie"}]}`)
	const neu = "Als Nächstes: Dock an der Station Halvern-Außenposten an."
	c.letzteSprueche = []spruch{{"Weiter geht es nach Tarsis.", time.Now()}}
	for satz, gut := range map[string]bool{
		"Jetzt fehlt nur noch das Andocken am Halvern-Außenposten.": true,
		"Jetzt fehlt nur noch das Andocken.":                        false,
		"Weiter geht es zum Halvern-Außenposten.":                   false,
		"Falke dockt schon mal am Halvern-Außenposten an.":          false,
	} {
		if grund := c.fehltDarin(satz, neu); (grund == "") != gut {
			t.Errorf("%q: %q", satz, grund)
		}
	}
}
