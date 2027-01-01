package companion

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/mcp"
)

const feindeBeimHaendler = `{"events":[{"event":"threat","ship":2,"name":"Autohändler 1","sector":7,"sector_name":"Varna","armed_enemies_within_40_km":6,"km":21.4,"nearest":{"id":50,"class":"Reaver","owner":"Rote Flotte","stance":"hostile"}}]}`

func TestHaendlerFliehtVorFeinden(t *testing.T) {
	c, befehle, gesagt, sag := flotteBei(t, nil)
	tools := []mcp.Tool{{Name: "say"}, {Name: "state"}, spielOrderGanz}
	c.aktuelleAnfrageChat = false
	jetzt := time.Now()
	if !c.reagiertAufBedrohung(context.Background(), tools, feindeBeimHaendler, jetzt) {
		t.Error("Die Warnung ist damit erledigt")
	}
	if fmt.Sprint(*befehle) != "[retreat 2]" || !strings.Contains(fmt.Sprint(*gesagt), "6 bewaffnete Feinde nahe Autohändler 1 in Varna, der nächste gehört zu Rote Flotte, 21 Kilometer") {
		t.Fatalf("%v %q", *befehle, *gesagt)
	}
	c.reagiertAufBedrohung(context.Background(), tools, feindeBeimHaendler, jetzt.Add(5*time.Second))
	if len(*befehle) != 1 {
		t.Errorf("flieht schon: %v", *befehle)
	}
	c.rueckBlick = time.Time{}
	c.schickeZurueck(context.Background(), tools, jetzt.Add(time.Minute))
	if len(*befehle) != 1 {
		t.Errorf("zu frueh zurueck: %v", *befehle)
	}
	c.merkeVerluste(`{"events":[{"event":"ship_lost","ship":2,"name":"Autohändler 1"}]}`, jetzt)
	for _, satz := range []string{"wieso?", "??"} {
		if got := sag(satz); !strings.Contains(got, "Autohändler 1 verloren") || !strings.Contains(got, "Rote Flotte") {
			t.Errorf("%s: %q", satz, got)
		}
	}
}

func TestKampfschiffBleibtBeiFeinden(t *testing.T) {
	c, befehle, gesagt, _ := flotteBei(t, nil)
	c.aktuelleAnfrageChat = false
	c.reagiertAufBedrohung(context.Background(), []mcp.Tool{{Name: "say"}, spielOrderGanz}, strings.NewReplacer(`"ship":2`, `"ship":3`, "Autohändler 1", "Kestrel").Replace(feindeBeimHaendler), time.Now())
	if len(*befehle) != 0 || len(*gesagt) != 1 {
		t.Errorf("%v %q", *befehle, *gesagt)
	}
}

func TestEinBuchstabeIstKeinBefehl(t *testing.T) {
	_, befehle, _, sag := flotteBei(t, nil, `{"sinn":"komm","art":"order","thema":"other","orders":[{"ship":"all","order":"herkommen"}]}`)
	if got := sag("k"); len(*befehle) != 0 || !strings.Contains(got, "„k“") {
		t.Errorf("%q %v", got, *befehle)
	}
}

func TestFalscheNummerFragtNach(t *testing.T) {
	dock := `{"sinn":"anhalten","art":"order","thema":"other","orders":[{"ship":"Miner 1","order":"hold"}]}`
	_, befehle, _, sag := flotteBei(t, nil, dock, dock)
	if got := sag("miner 11 soll stehen bleiben"); got != "Miner 11 gibt es bei uns nicht. Meinst du Miner 1?" || len(*befehle) != 0 {
		t.Fatalf("%q %v", got, *befehle)
	}
	sag("ja")
	if fmt.Sprint(*befehle) != "[hold 1]" {
		t.Errorf("%v", *befehle)
	}
}

func TestKaeuferImSelbenSektor(t *testing.T) {
	liste := []ankauf{{1, "Weit", 10, "Ostukar"}, {2, "Nah", 9.8, "Varna"}, {3, "Billig", 5, "Delydun"}}
	for _, f := range []struct{ worte, sektor, soll string }{{"", "Varna", "Nah"}, {"", "Delydun", "Weit"}, {"bei Billig", "Varna", "Billig"}} {
		if k := besterKaeufer(liste, f.worte, f.sektor); k.name != f.soll {
			t.Errorf("%+v: %s", f, k.name)
		}
	}
}

func TestVollerMinerVerkauftErst(t *testing.T) {
	marktDabei = true
	defer func() { marktDabei = false }()
	c, befehle, _, sag := flotteBei(t, map[string]string{"market": `{"ok":true,"bought_at":[{"name":"Skyhook","price":4,"sector_name":"Varna","station":8}]}`}, alleHandeln)
	c.buch.lerne(`{"led_ships":[{"id":1,"name":"Miner 1","order":"Auto-Bergbau","doing":"Frachtraum voll - an einer Station verkaufen","cargo":{"ice":300},"sector_name":"Varna"},{"id":2,"name":"Autohändler 1","order":"Auto-Handel","doing":"Nach Varna: kauft 59 Eis"}]}`)
	got := sag("bringt mir Gewinn ein")
	if fmt.Sprint(*befehle) != "[sell 1 auto_mine 1]" || !strings.Contains(got, "Miner 1 war voll und verkauft 300 Eis an Skyhook") || strings.Contains(got, "Läuft schon") {
		t.Errorf("%v %q", *befehle, got)
	}
}

func TestVerkaufLaeuftSchon(t *testing.T) {
	marktDabei = true
	defer func() { marktDabei = false }()
	c, _, _, sag := flotteBei(t, map[string]string{
		"market": `{"ok":true,"bought_at":[{"name":"Skyhook","price":4,"sector_name":"Varna","station":8}]}`,
		"order":  `{"ok":false,"error":"Keine Eis mehr an Bord zum Verkaufen"}`,
	}, `{"sinn":"verkaufen","art":"order","thema":"other","orders":[{"ship":"Miner 1","order":"sell"}]}`)
	c.buch.lerne(`{"led_ships":[{"id":1,"name":"Miner 1","order":"Handel · Skyhook","doing":"Unterwegs nach Skyhook","cargo":{"ice":300},"sector_name":"Varna"}]}`)
	if got := sag("Miner 1 soll seine Ladung verkaufen"); !strings.Contains(got, "schon zum Verkaufen unterwegs: 300 Eis, nächster Halt Skyhook") {
		t.Errorf("%q", got)
	}
}

func TestAuswahlAlsKurzerText(t *testing.T) {
	a := []any{map[string]any{"do": "message", "choices": []any{map[string]any{"text": "Ja", "value": "1"}, strings.Repeat("ä", 90)}}}
	richteAuswahl(a)
	got := a[0].(map[string]any)["choices"].([]any)
	if got[0] != "Ja" || len([]rune(got[1].(string))) != 80 {
		t.Errorf("%v", got)
	}
}
