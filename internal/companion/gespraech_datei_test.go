package companion

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
	"galaxyspar/internal/wissen"
)

const gespraechsLage = `{"credits":250000,"player_ship":{"id":99,"name":"Wayfarer","class":"Wayfarer","sector":121,"sector_name":"Braiasha","hull":100,"armor":100,"shield":100,"missiles":6,"cargo":{"shield_components":4}},` +
	`"led_ships":[{"id":1,"name":"DU Magpie 1","class":"Magpie","hull":100,"sector_name":"Cyrlan","order":"Auto-Bergbau","doing":"Bringt 985 Eis nach Cyrlan Tessaline Bioverarbeitung","cargo":{"ice":985}},` +
	`{"id":2,"name":"Autohändler 1","class":"MagpieT","hull":100,"sector_name":"Braiasha","order":"Auto-Handel","doing":"Bringt 163 Scanner-Arrays nach Merialis-Skyhook","cargo":{"scanning_arrays":163}},` +
	`{"id":3,"name":"Autohändler 2","class":"MagpieT","hull":100,"sector_name":"Tyialan Fields","order":"Auto-Handel","doing":"Nach Tyialan Fields-Skyhook: kauft 84 Waffenkomponenten","cargo":{},"cargo_free_m3":120}]}`

const gespraechsAuftraege = `{"missions":{"active":[{"id":91,"title":"Dock braucht Schildkomponenten","objective":"Liefern · 4/9 Schildkomponenten","reward":"50.000 Cr","seconds_left":2760,"where":{"name":"Ausrüstungsdock","sector_name":"Verlan Deep"}}],` +
	`"boards":[{"station":10,"name":"Braiasha-Außenposten","sector":121,"sector_name":"Braiasha"},{"station":20,"name":"Meridian Bloom-Außenposten","sector":49,"sector_name":"Meridian Bloom"}],` +
	`"offers":[{"board":10,"id":1,"title":"Patrouille in Braiasha","difficulty":"Leicht","reward":"30.000 Cr","reward_credits":30000},{"board":20,"id":2,"title":"Entflohene Drohnen","difficulty":"Mittel","reward":"90.000 Cr","reward_credits":90000}]}}`

// TestGespraechAusDatei spielt Saetze aus einer Datei, einen je Zeile, als ein
// zusammenhaengendes Gespraech mit einem echten Modell:
//
//	WINGVOX_MODELL=wingvox-nemotron-bolt:e4b WINGVOX_SAETZE=saetze.txt go test -timeout 60m -run GespraechAusDatei -v ./internal/companion
//
// WINGVOX_WESEN legt den Charakter fest, WINGVOX_EINZELN=1 trennt die Saetze.
func TestGespraechAusDatei(t *testing.T) {
	modell, pfad := os.Getenv("WINGVOX_MODELL"), os.Getenv("WINGVOX_SAETZE")
	if modell == "" || pfad == "" {
		t.Skip("braucht ein laufendes Modell und Saetze")
	}
	roh, err := os.ReadFile(pfad)
	if err != nil {
		t.Fatal(err)
	}
	host := &customCallHost{callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
		switch name {
		case "state":
			return textErgebnis(gespraechsLage), nil
		case "missions":
			return textErgebnis(gespraechsAuftraege), nil
		case "order":
			t.Logf("      BEFEHL %s", kurzJSON(args))
		}
		return textErgebnis(`{"ok":true}`), nil
	}}
	neu := func() *Controller {
		c, err := New(config.Config{Anbieter: "ollama", Modell: modell, BegleiterName: "Nova"}, host, provider.NewOllamaClient("http://127.0.0.1:11435", modell, false, nil))
		if err != nil {
			t.Fatal(err)
		}
		c.wesen = os.Getenv("WINGVOX_WESEN")
		c.seiten = wissen.Tipps("de")
		for _, w := range strings.Fields("hold fly_to dock retreat follow protect repair rearm repair_modules continue patrol auto_trade auto_mine auto_salvage collect buy sell attack fit_module remove_module take_mission do_mission") {
			c.angebot = append(c.angebot, befehlsart{w, w})
		}
		return c
	}
	c := neu()
	tools := []mcp.Tool{spielOrderGanz, {Name: "say"}, {Name: "state"}, {Name: "missions"}}
	for _, satz := range strings.Split(strings.TrimSpace(string(roh)), "\n") {
		if os.Getenv("WINGVOX_EINZELN") != "" {
			c = neu()
		}
		c.buch.lerne(gespraechsLage)
		c.frage, c.deut, c.sprueche, c.gehandelt, c.aktuelleAnfrageChat = satz, nil, 0, false, true
		beginn := time.Now()
		antwort, erledigt := c.beantworte(context.Background(), tools, `{"events":[{"event":"chat"}]}`)
		c.merkeGespraech(antwort)
		ist := "?"
		if c.deut != nil {
			ist = c.deut.text()
		}
		if !erledigt {
			ist += " (an das Modell mit Werkzeugen)"
		}
		t.Logf("%s\n   [%s, %.0f s]\n   -> %s", satz, ist, time.Since(beginn).Seconds(), antwort)
	}
}
