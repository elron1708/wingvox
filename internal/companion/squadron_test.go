package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/mcp"
)

type spielLage struct {
	auftraege, umgebung string
	absage              map[string]string // Befehl -> Grund
	befehle, gesagt     []string
}

func (l *spielLage) begleiter(t *testing.T) (*Controller, []mcp.Tool) {
	t.Helper()
	c := lokalerBegleiter(t, &[]string{}, &[]string{})
	c.host = &customCallHost{callFn: func(name string, a map[string]any) (*mcp.ToolResult, error) {
		switch name {
		case "missions":
			return textErgebnis(l.auftraege), nil
		case "state":
			return textErgebnis(l.umgebung), nil
		case "say":
			l.gesagt = append(l.gesagt, fmt.Sprint(a["text"]))
		case "order":
			b, _ := json.Marshal(a)
			l.befehle = append(l.befehle, string(b))
			if g := l.absage[fmt.Sprint(a["order"])]; g != "" {
				return textErgebnis(fmt.Sprintf(`{"ok":false,"error":%q}`, g)), nil
			}
		}
		return textErgebnis(`{"ok":true}`), nil
	}}
	return c, []mcp.Tool{{Name: "say"}, {Name: "order"}, {Name: "missions"}, {Name: "state"}}
}

func (l *spielLage) neu() string {
	s := strings.Join(l.befehle, " ")
	l.befehle = nil
	return s
}

func auftragsliste(rest string) string {
	return `{"missions":{"active":[{"id":94,"title":"Lieferung","ship":3,` + rest + `}],"offers":[{"id":94,"title":"Lieferung","can_take_now":true,"take_with_ship":3}]}}`
}

func TestAngenommenerAuftragWirdGeflogen(t *testing.T) {
	ctx, jetzt := context.Background(), time.Now()
	l := &spielLage{auftraege: auftragsliste(`"objective":"0/9 Ware abholen","where":{"station":7,"sector":5}`)}
	c, tools := l.begleiter(t)
	c.frage, c.aktuelleAnfrageChat = "Kestrel, nimm den Auftrag an", true
	gut, absagen, ok := c.mitAuswahl(ctx, tools, "take_mission", "", c.buch.beimNamen("Kestrel"))
	if got := l.neu(); !ok || len(gut) != 1 || len(absagen) != 0 || got != `{"id":94,"order":"take_mission","ship":3} {"id":94,"order":"fly_mission","ship":3}` {
		t.Fatalf("%v %v %s", gut, absagen, got)
	}
	c.aktuelleAnfrageChat = false
	schritt := func(rest string, nach time.Duration) string {
		l.auftraege = auftragsliste(rest)
		c.gegeben = nil
		c.fliegeAuftraege(ctx, tools, jetzt.Add(nach))
		return l.neu()
	}
	for _, f := range []struct {
		rest string
		nach time.Duration
		soll string
	}{
		{`"objective":"4/9 Ware abholen","where":{"station":7,"sector":5}`, 2 * time.Minute, ""}, // nur der Zaehler
		{`"objective":"Abliefern","where":{"station":8,"sector":6}`, 3 * time.Minute, `{"id":94,"order":"fly_mission","ship":3}`},
		{`"objective":"Abliefern","where":{"station":8,"sector":6}`, 4*time.Minute + time.Second, ""},
		{`"objective":"Einweisung","waits_for_its_briefing_at":9`, 5 * time.Minute, `{"order":"dock","ship":3,"station":9}`},
		{`"objective":"Vernichten","targets_left":[{"ship":50,"sector":5}]`, 6 * time.Minute, `{"order":"attack","ship":3,"target":50}`},
	} {
		if got := schritt(f.rest, f.nach); got != f.soll {
			t.Errorf("%s: %s statt %s", f.rest, got, f.soll)
		}
	}
	l.auftraege = `{"missions":{"active":[]}}`
	c.fliegeAuftraege(ctx, tools, jetzt.Add(7*time.Minute))
	if len(c.fluege) != 0 || l.neu() != "" {
		t.Error("erledigter Auftrag wird weiter geflogen")
	}
}

func TestAuftragAbgelehntUndWiderrufen(t *testing.T) {
	ctx, jetzt := context.Background(), time.Now()
	l := &spielLage{auftraege: auftragsliste(`"objective":"Abliefern","where":{"station":8,"sector":6}`), absage: map[string]string{"fly_mission": "Only with BRAIN"}}
	c, tools := l.begleiter(t)
	c.frage, c.aktuelleAnfrageChat = "Kestrel, nimm den Auftrag an", true
	if gut, absagen, _ := c.mitAuswahl(ctx, tools, "take_mission", "", c.buch.beimNamen("Kestrel")); len(gut) != 1 || !strings.Contains(fmt.Sprint(absagen), "BRAIN") {
		t.Fatalf("%v %v", gut, absagen)
	}
	c.gegeben = nil
	c.gibBefehle(ctx, tools, `{}`, "follow", "", c.buch.beimNamen("Kestrel"))
	if len(c.fluege) != 0 {
		t.Error("ein neues Wort des Spielers muss den Auftragsflug beenden")
	}
	// Das Ziel laesst sich erst angreifen, wenn der Spieler dort ist.
	l.absage = map[string]string{"attack": "Not here"}
	l.auftraege = auftragsliste(`"objective":"Vernichten","targets_left":[{"ship":50,"sector":5}]`)
	c.aktuelleAnfrageChat, c.gegeben = false, nil
	c.fluege = map[string]*auftragsflug{"94": {schiff: "3", seit: jetzt}}
	l.neu()
	for i, soll := range []string{"attack fly_mission", "", "attack", "attack"} {
		c.gegeben, c.sprueche = nil, 0
		c.fliegeAuftraege(ctx, tools, jetzt.Add(time.Duration([]int{0, 30, 70, 140}[i])*time.Second))
		if i == 2 {
			l.absage = nil
		}
		var worte []string
		for _, b := range strings.Fields(l.neu()) {
			var a map[string]any
			_ = json.Unmarshal([]byte(b), &a)
			worte = append(worte, fmt.Sprint(a["order"]))
		}
		if got := strings.Join(worte, " "); got != soll {
			t.Errorf("Runde %d: %q statt %q", i, got, soll)
		}
	}
	if len(l.gesagt) != 1 {
		t.Errorf("einmal Bescheid sagen reicht: %q", l.gesagt)
	}
}

const (
	ruhig = `{"state":{"player_ship":{"id":99,"name":"Wayfarer","sector":5,"x":0,"y":0,"z":0},"places":[{"sector":{"id":5},"ships":[{"id":50,"class":"R","stance":"hostile","x":60,"y":0,"z":0}]},{"sector":{"id":6},"ships":[{"id":51,"class":"R","stance":"hostile","x":1,"y":0,"z":0}]}]}}`
	feind = `{"state":{"player_ship":{"id":99,"name":"Wayfarer","sector":5,"x":0,"y":0,"z":0},"places":[{"sector":{"id":5},"ships":[{"id":50,"class":"R","stance":"hostile","x":4,"y":0,"z":0}]}]}}`
)

func TestHelferKehrtZurueck(t *testing.T) {
	ctx, jetzt := context.Background(), time.Now()
	for vorher, soll := range map[string]string{
		"Autohandel":                `{"order":"auto_trade","ship":3}`,
		"Position halten":           `{"order":"hold","ship":3}`,
		"Folgen: Wayfarer":          `{"order":"follow","ship":3,"target":99}`,
		"Andocken · Varna":          `{"order":"continue","ship":3}`,
		"Keine Befehle":             "",
		"Beschützen: Wayfarer":      "",
		"vom Spieler umgeschickt":   "",
		"vom Spieler neu befohlen!": "",
	} {
		l := &spielLage{umgebung: feind}
		c, tools := l.begleiter(t)
		stand := func(order string) {
			c.buch.lerne(fmt.Sprintf(`{"ships_you_lead":1,"led_ships":[{"id":3,"name":"Kestrel","sector":5,"hull":90,"order":%q}]}`, order))
		}
		stand(vorher)
		c.warneBeiBeschuss(ctx, tools, `{"events":[{"event":"player_under_fire","hull":90,"shield":50,"ship":99}]}`, jetzt)
		if got := l.neu(); got != `{"order":"protect","ship":3,"target":99}` {
			t.Fatalf("%s: keine Hilfe: %s", vorher, got)
		}
		stand("Beschützen: Wayfarer")
		c.schickeZurueck(ctx, tools, jetzt.Add(5*time.Second))
		c.schickeZurueck(ctx, tools, jetzt.Add(20*time.Second))
		if got := l.neu(); got != "" {
			t.Errorf("%s: zu früh zurück: %s", vorher, got)
		}
		l.umgebung = ruhig
		switch vorher {
		case "vom Spieler umgeschickt": // im Spiel selbst
			stand("Reparieren")
		case "vom Spieler neu befohlen!":
			c.aktuelleAnfrageChat, c.gegeben = true, nil
			c.gibBefehle(ctx, tools, `{}`, "hold", "", c.buch.beimNamen("Kestrel"))
			c.aktuelleAnfrageChat = false
			l.neu()
		}
		c.gegeben = nil
		c.schickeZurueck(ctx, tools, jetzt.Add(40*time.Second))
		c.schickeZurueck(ctx, tools, jetzt.Add(80*time.Second))
		if got := l.neu(); got != soll {
			t.Errorf("%s: %q statt %q", vorher, got, soll)
		}
	}
}

func TestAbgezogenesSchiffWirdRepariertUndKehrtZurueck(t *testing.T) {
	ctx, jetzt := context.Background(), time.Now()
	l := &spielLage{umgebung: ruhig}
	c, tools := l.begleiter(t)
	c.hatBrain = true
	melde := func(huelle int, order, mehr string, nach time.Duration) string {
		raw := fmt.Sprintf(`{"events":[{"event":"situation"}],"led_ships":[{"id":3,"name":"Kestrel","sector":5,"hull":%d,"order":%q%s}]}`, huelle, order, mehr)
		c.gegeben = nil
		c.buch.lerne(raw)
		c.rettetSchiffe(ctx, tools, raw, jetzt.Add(nach))
		c.schickeZurueck(ctx, tools, jetzt.Add(nach))
		return l.neu()
	}
	melde(60, "Angreifen", "", 0)
	for _, f := range []struct {
		huelle      int
		order, mehr string
		nach        time.Duration
		soll        string
	}{
		{20, "Angreifen", "", 10 * time.Second, `{"order":"retreat","ship":3}`},
		{20, "Rückzug", "", 30 * time.Second, ""},
		{20, "Keine Befehle", `,"docked_at":7`, 60 * time.Second, `{"order":"repair","ship":3}`},
		{20, "Reparieren", `,"docked_at":7`, 80 * time.Second, ""},
		{100, "Keine Befehle", `,"docked_at":7`, 100 * time.Second, `{"order":"follow","ship":3,"target":99}`},
		{100, "Folgen: Wayfarer", "", 120 * time.Second, ""},
	} {
		if got := melde(f.huelle, f.order, f.mehr, f.nach); got != f.soll {
			t.Errorf("Hülle %d, %s: %q statt %q", f.huelle, f.order, got, f.soll)
		}
	}
}

func TestSatzOhneNamenGehtAnDenselben(t *testing.T) {
	n, r, _ := zweiBegleiter(t, &drehbuchModell{}, &drehbuchModell{})
	zeile := 0
	dran := func(satz, unklar string) string {
		zeile++
		var out []string
		for _, c := range []*Controller{n, r} {
			c.frage = satz
			u := unklar
			if u == c.cfg.BegleiterName {
				u = "you"
			}
			if c.fuerMich(context.Background(), strings.Replace(offen(satz, u), `"line":7`, fmt.Sprintf(`"line":%d`, zeile), 1)) {
				out = append(out, c.cfg.BegleiterName)
			}
		}
		return strings.Join(out, " ")
	}
	for _, f := range [][3]string{
		{"An die Arbeit.", "RED", "RED"},
		{"Nova, wie geht es dir?", "RED", "Nova"},
		{"Autohändler 2, warte.", "RED", "Nova"},
	} {
		if got := dran(f[0], f[1]); got != f[2] {
			t.Errorf("%q: %s statt %s", f[0], got, f[2])
		}
	}
	r.istAssistent, n.istAssistent = false, false // zwei Begleiter ohne Helfer
	n.meldeCrew()
	r.meldeCrew()
	if got := dran("Und jetzt weiter.", "RED"); got != "Nova" {
		t.Errorf("Folgesatz: %s", got)
	}
	n.crew.partner.wann = time.Now().Add(-time.Minute)
	if got := dran("Und jetzt weiter.", "RED"); got != "RED" {
		t.Errorf("nach einer Minute gilt wieder das Spiel: %s", got)
	}
	n.crew.sprichtMit("Nova", time.Now())
	n.cfg.Anbieter = "openrouter" // Cloud: Das Spiel stellt den Satz selbst zu
	n.meldeCrew()
	r.frage = "Und jetzt weiter so."
	if !r.fuerMich(context.Background(), offen(r.frage, "you")) {
		t.Error("RED muss antworten, sonst antwortet keiner")
	}
}
