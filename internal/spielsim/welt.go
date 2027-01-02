// Package spielsim stellt das Spiel nach: eine kleine Welt mit Schiffen, Maerkten,
// Feinden und Auftraegen, die auf Befehle wirklich reagiert. Darin laeuft ein
// echter Begleiter mit einer echten lokalen KI, ohne Spiel und ohne Windows.
// Aufbau der Antworten und Absagen wie in Spiel 1.1.3, alle Namen sind erfunden.
package spielsim

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"galaxyspar/internal/mcp"
)

// Spielerschiff ist die Nummer des Schiffs, in dem der Spieler sitzt.
const Spielerschiff = 99

// Schiff ist ein Schiff der Crew.
type Schiff struct {
	ID             int
	Name, Klasse   string
	Order, Tut     string
	Huelle, Schild int
	Sektor         int
	Fracht         map[string]int
	Reserviert     map[string]int // von einem laufenden Verkauf
	Frei           int            // freie m³
	Raketen        int
	Unbewaffnet    bool
	Automatik      bool // handelt oder baut selbst ab
	Wort           string
	Ziel           int // Schiff, Station oder Sektor zum letzten Befehl
	Danach         []string
	DockNr         int
	Verloren       bool
}

// Station kauft und verkauft Waren.
type Station struct {
	ID, Sektor int
	Name, Art  string
	Kauft      map[string]float64
	Verkauft   map[string]float64
}

// Ruf ist ein Aufruf ans Spiel, der etwas bewirken soll.
type Ruf struct {
	Name string
	Args map[string]any
	OK   bool
	Text string // Absage des Spiels
}

func (r Ruf) String() string {
	b, _ := json.Marshal(r.Args)
	if r.OK {
		return r.Name + " " + string(b)
	}
	return r.Name + " " + string(b) + " abgelehnt: " + r.Text
}

// Welt ist der Spielstand.
type Welt struct {
	mu         sync.Mutex
	Schiffe    []*Schiff
	Stationen  []Station
	Sektoren   map[int]string
	SpielerOrt int
	Dock       int
	Geld       int
	Feinde     []map[string]any
	Auftraege  []map[string]any
	Einladung  *Einladung // Wortlaut des echten Spiels, sonst die kurze Fassung
	CEO        bool       // er fuehrt auch die Fraktion des Spielers
	Helfer     bool       // er ist „Dein Helfer“
	Seite      string     // offene Seite auf dem Bildschirm
	Update     bool       // das Spiel hat Befehle dazubekommen, die Wingvox nicht kennt

	rufe       []Ruf
	uhr        int
	zeile      int
	gefragt    bool // der Spieler hat etwas gesagt und wartet auf Antwort
	gesprochen time.Time
	schlange   chan string
	ruhig      func() // wird gerufen, sobald der Begleiter wieder wartet
}

// Neu ist eine Crew aus zwei bewaffneten Schiffen, einem Miner und zwei Haendlern.
func Neu() *Welt {
	return &Welt{
		Schiffe: []*Schiff{
			{ID: 11, Name: "Falke", Klasse: "Wayfarer", Order: "Position halten", Tut: "Hält Position", Huelle: 100, Schild: 100, Sektor: 5, Raketen: 4, Frei: 60},
			{ID: 12, Name: "Amboss", Klasse: "Scrapjack", Order: "Position halten", Tut: "Hält Position", Huelle: 62, Schild: 100, Sektor: 5, Raketen: 0, Frei: 80},
			{ID: 21, Name: "Miner 1", Klasse: "Magpie", Order: "Position halten", Tut: "Hält Position", Huelle: 100, Schild: 100, Sektor: 5, Unbewaffnet: true, Fracht: map[string]int{"ice": 320}, Frei: 500},
			{ID: 31, Name: "Autohändler 1", Klasse: "MagpieT", Order: "Auto-Handel", Tut: "Bringt 60 Scanner-Arrays nach Lundre Werft", Huelle: 100, Schild: 100, Sektor: 6, Unbewaffnet: true, Automatik: true, Fracht: map[string]int{"scanner_arrays": 60}, Frei: 200},
			{ID: 32, Name: "Autohändler 2", Klasse: "MagpieT", Order: "Position halten", Tut: "Hält Position", Huelle: 100, Schild: 100, Sektor: 5, Unbewaffnet: true, Frei: 400},
		},
		Stationen: []Station{
			{ID: 201, Sektor: 5, Name: "Tarsis-Außenposten", Art: "Außenposten", Kauft: map[string]float64{"ice": 4.1}, Verkauft: map[string]float64{"missiles": 90}},
			{ID: 202, Sektor: 5, Name: "Tarsis Schmelze", Art: "Fabrik", Kauft: map[string]float64{"ice": 4.18}},
			{ID: 203, Sektor: 6, Name: "Lundre Werft", Art: "Werft", Kauft: map[string]float64{"ice": 4.19, "scanner_arrays": 210}, Verkauft: map[string]float64{"missiles": 85}},
		},
		Sektoren:   map[int]string{5: "Tarsis", 6: "Lundre", 7: "Omrel"},
		SpielerOrt: 5, Geld: 48250,
		schlange: make(chan string, 16),
	}
}

// Schiff sucht ein Schiff nach seiner Nummer.
func (w *Welt) Schiff(id int) *Schiff {
	for _, s := range w.Schiffe {
		if s.ID == id && !s.Verloren {
			return s
		}
	}
	return nil
}

func (w *Welt) schiffJSON(s *Schiff) map[string]any {
	m := map[string]any{"id": s.ID, "name": s.Name, "class": s.Klasse, "order": s.Order, "doing": s.Tut, "hull": s.Huelle,
		"shield": s.Schild, "armor": 100, "sector": s.Sektor, "sector_name": w.Sektoren[s.Sektor], "stance": "own", "owner": "",
		"cargo": s.Fracht, "cargo_free_m3": s.Frei, "x": float64(s.ID), "y": 12.5, "z": 0.3}
	if s.Fracht == nil {
		m["cargo"] = map[string]int{}
	}
	if !s.Unbewaffnet {
		m["missiles"] = s.Raketen
	}
	if s.Automatik {
		m["automation"] = map[string]any{"range": "default", "safety": "careful"}
	}
	if s.DockNr > 0 {
		m["docked_at"] = s.DockNr
	}
	return m
}

func (w *Welt) flotte() (out []any) {
	for _, s := range w.Schiffe {
		if !s.Verloren {
			out = append(out, w.schiffJSON(s))
		}
	}
	return
}

func (w *Welt) spieler() map[string]any {
	return map[string]any{"id": Spielerschiff, "name": "Komet", "class": "Tempest", "order": "Keine Befehle", "doing": "Patrouilliert", "hull": 100, "shield": 100, "armor": 100,
		"missiles": 12, "cargo": map[string]int{}, "sector": w.SpielerOrt, "sector_name": w.Sektoren[w.SpielerOrt], "stance": "own", "x": 20.0, "y": 14.0, "z": 0.2}
}

func (w *Welt) stand() map[string]any {
	var orte []any
	for id, name := range w.Sektoren {
		if id != w.SpielerOrt {
			continue
		}
		var st []any
		for _, s := range w.Stationen {
			if s.Sektor == id {
				st = append(st, map[string]any{"id": s.ID, "name": s.Name, "kind": s.Art, "distance": float64(s.ID - 190), "stance": "neutral"})
			}
		}
		orte = append(orte, map[string]any{"sector": map[string]any{"id": id, "name": name, "owner": "Freie Händler"}, "ships": w.Feinde, "ships_total": len(w.Feinde), "stations": st})
	}
	kurz := []any{}
	for _, m := range w.Auftraege {
		kurz = append(kurz, map[string]any{"title": m["title"], "objective": m["objective"]})
	}
	return map[string]any{"fleets": []any{}, "led_ships": w.flotte(), "missions": kurz, "places": orte, "player_ship": w.spieler(),
		"player": map[string]any{"credits": w.Geld, "name": "the player", "you_may_spend": w.Geld / 2}, "time": float64(w.uhr),
		"you_lead": map[string]any{"ships": len(w.Schiffe), "whole_company": true, "faction_as_ceo": w.CEO}, "your_name": "Kim", "your_role": "companion", "faction": w.fraktion()}
}

func alsText(v any) *mcp.ToolResult {
	b, _ := json.Marshal(v)
	return &mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: string(b)}}}
}

func absage(grund string, zusatz map[string]any) *mcp.ToolResult {
	m := map[string]any{"ok": false, "error": grund}
	for k, v := range zusatz {
		m[k] = v
	}
	r := alsText(m)
	r.IsError = true
	return r
}

// Ereignis stellt ein, was das Spiel beim naechsten wait meldet.
func (w *Welt) Ereignis(evs ...map[string]any) {
	w.mu.Lock()
	w.uhr += 7
	for _, ev := range evs {
		if ev["event"] == "chat" {
			w.gefragt = true
		}
	}
	text, _ := json.Marshal(map[string]any{"ok": true, "events": evs, "led_ships": w.flotte(), "player_ship": w.spieler(), "log": []any{}, "time": w.uhr})
	w.mu.Unlock()
	w.schlange <- string(text)
}

// Sagt laesst den Spieler sprechen.
func (w *Welt) Sagt(satz string) {
	w.mu.Lock()
	w.zeile++
	zeile := w.zeile
	w.mu.Unlock()
	w.Ereignis(map[string]any{"event": "chat", "from": "the player", "line": zeile, "may_command": true, "text": satz})
}

// nimmRufe liefert, was seit dem letzten Mal beim Spiel ankam.
func (w *Welt) nimmRufe() []Ruf {
	w.mu.Lock()
	defer w.mu.Unlock()
	r := w.rufe
	w.rufe = nil
	return r
}

// Einladung ist, was das echte Spiel einer KI beim Verbinden mitgibt: die
// Werkzeuge und die Anleitung aus take_pilot. Kommt aus einem eigenen
// Mitschnitt und gehoert nicht ins Repo.
type Einladung struct {
	Tools []mcp.Tool     `json:"tools"`
	Pilot map[string]any `json:"pilot"`
}

// ListTools nennt die Werkzeuge in der Form des Spiels.
func (w *Welt) ListTools(context.Context) ([]mcp.Tool, error) {
	tools := w.werkzeugliste()
	if w.Update {
		tools = mitUpdate(tools)
	}
	return tools, nil
}

func (w *Welt) werkzeugliste() []mcp.Tool {
	if w.Einladung != nil && len(w.Einladung.Tools) > 0 {
		return w.Einladung.Tools
	}
	if w.CEO || w.Helfer {
		return amtswerkzeuge()
	}
	return werkzeuge
}

// CallTool spielt das Spiel.
func (w *Welt) CallTool(ctx context.Context, name string, args map[string]any) (*mcp.ToolResult, error) {
	if name == "wait" {
		if w.ruhig != nil {
			w.ruhig()
		}
		select {
		case text := <-w.schlange:
			return &mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: text}}}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	switch name {
	case "pilots":
		return alsText(map[string]any{"ok": true, "galaxy": "single player", "pilots": []any{map[string]any{"name": "Kim", "seat": 1, "free_to_take": true, "status": "waits for an AI"}}}), nil
	case "take_pilot":
		platz := map[string]any{"ok": true, "how_to_help": w.hilfsregel(), "pilot": "Kim", "brain": true, "personality": "ruhig, hilfsbereit", "how_to_talk": "One or two short sentences.",
			"players_language": "German", "chat_so_far": []any{}, "orders": befehle, "state": w.stand(), "led_ships": w.flotte(), "player_ship": w.spieler()}
		if w.Einladung != nil {
			for k, v := range w.Einladung.Pilot {
				platz[k] = v
			}
		}
		if w.Update {
			platz["orders"] = befehleMitUpdate(platz["orders"])
		}
		return alsText(platz), nil
	case "show":
		w.rufe = append(w.rufe, Ruf{Name: "show", Args: args, OK: true})
		return alsText(map[string]any{"ok": true}), nil
	case "look":
		return w.blick(), nil
	case "release_pilot":
		return alsText(map[string]any{"ok": true}), nil
	case "state":
		return alsText(map[string]any{"ok": true, "chat_so_far": []any{}, "events": []any{}, "log": []any{}, "state": w.stand(), "time": w.uhr}), nil
	case "market":
		return w.markt(args), nil
	case "map":
		return w.karte(), nil
	case "missions":
		return alsText(map[string]any{"ok": true, "brain": true, "missions": map[string]any{"active": w.Auftraege, "offers": []any{}, "boards": []any{}, "over": []any{}, "slots_free": 5 - len(w.Auftraege)}}), nil
	case "options":
		return w.optionen(args), nil
	case "handbook":
		return w.handbuch(args), nil
	case "say":
		return w.sage(args), nil
	case "order":
		res := w.befiehl(args)
		r := Ruf{Name: "order", Args: args, OK: !res.IsError}
		if res.IsError {
			r.Text = res.Text()
		}
		w.rufe = append(w.rufe, r)
		return res, nil
	}
	return nil, errors.New("unknown tool " + name)
}

func (w *Welt) sage(args map[string]any) *mcp.ToolResult {
	text := fmt.Sprint(args["text"])
	if !w.gefragt && time.Since(w.gesprochen) < 20*time.Second {
		grund := fmt.Sprintf("You spoke on your own %d seconds ago. Unasked, one line in 20 seconds: keep this one for when it matters, or let it go", int(time.Since(w.gesprochen).Seconds()))
		w.rufe = append(w.rufe, Ruf{"say", args, false, grund})
		return absage(grund, nil)
	}
	if !w.gefragt {
		w.gesprochen = time.Now()
	}
	w.rufe = append(w.rufe, Ruf{Name: "say", Args: map[string]any{"text": text}, OK: true})
	return alsText(map[string]any{"ok": true})
}

func (w *Welt) markt(args map[string]any) *mcp.ToolResult {
	if st := ganz(args["station"]); st > 0 {
		for _, s := range w.Stationen {
			if s.ID == st {
				var kauft, verkauft []any
				for _, k := range sortiert(s.Kauft) {
					kauft = append(kauft, map[string]any{"ware": k, "price": s.Kauft[k], "amount": 900})
				}
				for _, k := range sortiert(s.Verkauft) {
					verkauft = append(verkauft, map[string]any{"ware": k, "price": s.Verkauft[k], "amount": 900})
				}
				return alsText(map[string]any{"ok": true, "station": s.ID, "name": s.Name, "buys": kauft, "sells": verkauft})
			}
		}
		return absage("there is no such station", nil)
	}
	ware := fmt.Sprint(args["ware"])
	liste := func(verkauf bool) (out []any) {
		for _, s := range w.Stationen {
			preise := s.Kauft
			if verkauf {
				preise = s.Verkauft
			}
			if p, ok := preise[ware]; ok {
				out = append(out, map[string]any{"name": s.Name, "price": p, "sector": s.Sektor, "sector_name": w.Sektoren[s.Sektor], "station": s.ID, "amount": 900})
			}
		}
		slices.SortFunc(out, func(a, b any) int {
			x, y := a.(map[string]any)["price"].(float64), b.(map[string]any)["price"].(float64)
			if (x > y) != verkauf {
				return -1
			}
			return 1
		})
		return
	}
	return alsText(map[string]any{"ok": true, "ware": ware, "bought_at": liste(false), "sold_at": liste(true)})
}

func (w *Welt) karte() *mcp.ToolResult {
	var sektoren []any
	for _, id := range []int{5, 6, 7} {
		st := []any{}
		for _, s := range w.Stationen {
			if s.Sektor == id {
				st = append(st, map[string]any{"id": s.ID, "kind": s.Art, "name": s.Name, "owner": "Freie Händler", "x": 1.0, "y": 2.0, "z": 0.0})
			}
		}
		sprung := id - w.SpielerOrt
		sektoren = append(sektoren, map[string]any{"id": id, "name": w.Sektoren[id], "jumps": max(sprung, -sprung), "owner": "Freie Händler", "gates_to": []int{max(5, id-1), min(7, id+1)}, "stations": st})
	}
	return alsText(map[string]any{"ok": true, "map": map[string]any{"from": w.SpielerOrt, "sectors": sektoren, "sectors_total": 3}})
}

func (w *Welt) optionen(args map[string]any) *mcp.ToolResult {
	switch args["about"] {
	case "finance":
		return alsText(map[string]any{"ok": true, "hours": 24, "ships": []any{
			map[string]any{"ship": 31, "name": "Autohändler 1", "income": 12400, "expenses": 3100, "profit": 9300},
			map[string]any{"ship": 21, "name": "Miner 1", "income": 2100, "expenses": 0, "profit": 2100}}})
	case "ship_orders":
		return alsText(map[string]any{"ok": true, "ship_orders": []any{map[string]any{"ship_class": "Magpie", "station": 203, "station_name": "Lundre Werft", "minutes_left": 12}}})
	}
	if w.CEO {
		return w.ceoOptionen(args)
	}
	return alsText(map[string]any{"ok": true})
}

func sortiert(m map[string]float64) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func ganz(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case json.Number:
		n, _ := x.Int64()
		return int(n)
	case string:
		n, _ := strconv.Atoi(x)
		return n
	}
	return 0
}

func (w *Welt) station(id int) *Station {
	for i := range w.Stationen {
		if w.Stationen[i].ID == id {
			return &w.Stationen[i]
		}
	}
	return nil
}

// befiehl fuehrt einen Befehl aus oder lehnt ihn mit den Worten des Spiels ab.
func (w *Welt) befiehl(args map[string]any) *mcp.ToolResult {
	if r := w.ceoBefehl(args); r != nil {
		return r
	}
	id := ganz(args["ship"])
	s := w.Schiff(id)
	if s == nil {
		return absage("Which ship? You lead several: say ship, one of led_ships", nil)
	}
	wort := strings.ToLower(fmt.Sprint(args["order"]))
	nein := func(grund string) *mcp.ToolResult {
		return absage(grund, map[string]any{"ship": w.schiffJSON(s)})
	}
	ziel, sektor, st := ganz(args["target"]), ganz(args["sector"]), w.station(ganz(args["station"]))
	order, tut, nummer := "", "", 0
	switch wort {
	case "hold":
		order, tut = "Position halten", "Hält Position"
	case "follow", "protect":
		if ziel != Spielerschiff && w.Schiff(ziel) == nil || ziel == id {
			return nein("target: the id of a ship is needed")
		}
		if wort == "protect" && s.Unbewaffnet {
			return nein("Unbewaffnet")
		}
		order, tut, nummer = "Mir folgen", "Folge  ·  0.3 km zum Ziel", ziel
		if wort == "protect" {
			order, tut = "Schützen · Komet", "Schützt  ·  0.2 km vom Ziel"
		}
	case "protect_station":
		if st == nil {
			return nein("No such station on this pilot's map")
		}
		if s.Unbewaffnet {
			return nein("Unbewaffnet")
		}
		order, tut, nummer = "Station schützen · "+st.Name, "Unterwegs nach "+st.Name, st.ID
	case "retreat":
		order, tut, nummer = "Hierhin fliegen · "+w.Sektoren[s.Sektor], "Unterwegs zu einer sicheren Station", 201
	case "dock":
		if st == nil {
			return nein("station: the id of a station is needed")
		}
		order, tut, nummer = "Andocken · "+st.Name, "Unterwegs zum Andocken an "+st.Name, st.ID
	case "fly_to":
		if w.Sektoren[sektor] == "" && args["x"] == nil {
			return nein("fly_to needs a sector, or x y z")
		}
		order, tut, nummer = "Hierhin fliegen", "Unterwegs nach "+w.Sektoren[sektor], sektor
	case "patrol", "clear_area":
		if s.Unbewaffnet {
			return nein("Unbewaffnet")
		}
		order, tut, nummer = "Patrouille", "Patrouilliert", sektor
	case "repair":
		if s.Huelle >= 100 {
			return nein("It has no damage: there is nothing to repair")
		}
		order, tut = "Reparatur · Tarsis-Außenposten", "Unterwegs zum Andocken an Tarsis-Außenposten"
	case "rearm":
		if s.Unbewaffnet {
			return nein("Unbewaffnet")
		}
		order, tut = "Aufmunitionieren · Tarsis-Außenposten", "Unterwegs zum Andocken an Tarsis-Außenposten"
	case "auto_trade":
		order, tut = "Auto-Handel", "Sucht Arbeit"
	case "auto_mine":
		order, tut = "Auto-Bergbau", "Unterwegs zu einem Eis-Feld"
		if s.Frei == 0 {
			tut = "Frachtraum voll - an einer Station verkaufen, die es ankauft"
		}
	case "auto_salvage", "collect", "continue", "repair_modules", "leave_fleet", "join_fleet":
		order, tut = wort, "Unterwegs"
	case "sell", "buy":
		ware := fmt.Sprint(args["ware"])
		if st == nil {
			return nein("station: the id of a station is needed")
		}
		if wort == "sell" {
			if s.Fracht[ware]-s.Reserviert[ware] <= 0 {
				return nein("Keine " + ware + " mehr an Bord zum Verkaufen")
			}
			if _, ok := st.Kauft[ware]; !ok {
				return nein(st.Name + " does not buy that")
			}
			if s.Reserviert == nil {
				s.Reserviert = map[string]int{}
			}
			s.Reserviert[ware] = s.Fracht[ware]
		} else if _, ok := st.Verkauft[ware]; !ok {
			return nein(st.Name + " does not sell that")
		}
		order, tut, nummer = "Handel · "+st.Name, "Unterwegs zum Andocken an "+st.Name, st.ID
	case "attack":
		if s.Unbewaffnet {
			return nein("Unbewaffnet")
		}
		if !slices.ContainsFunc(w.Feinde, func(f map[string]any) bool { return ganz(f["id"]) == ziel }) {
			return nein("target: no such ship near")
		}
		order, tut, nummer = "Angriff", "Greift an", ziel
	case "disarm":
		if !w.Update {
			return nein("unknown order " + wort)
		}
		if s.Unbewaffnet {
			return nein("Unbewaffnet")
		}
		if !slices.ContainsFunc(w.Feinde, func(f map[string]any) bool { return ganz(f["id"]) == ziel }) {
			return nein("target: no such ship near")
		}
		if t := fmt.Sprint(args["part"]); t != "turrets" && t != "engines" {
			return nein("part: turrets or engines")
		}
		order, tut, nummer = "Ausschalten", "Schießt auf einzelne Teile", ziel
	case "go_dark":
		if !w.Update {
			return nein("unknown order " + wort)
		}
		order, tut = "Schleichfahrt", "Fährt alles herunter"
	default:
		return nein("unknown order " + wort)
	}
	if args["after"] == true {
		s.Danach = append(s.Danach, wort)
		return alsText(map[string]any{"ok": true, "note": s.Name + ": danach " + order, "ship": w.schiffJSON(s)})
	}
	s.Order, s.Tut, s.Wort, s.Ziel, s.Danach, s.DockNr = order, tut, wort, nummer, nil, 0
	s.Automatik = strings.HasPrefix(wort, "auto_")
	if !strings.HasPrefix(wort, "sell") {
		s.Reserviert = nil
	}
	return alsText(map[string]any{"ok": true, "note": s.Name + ": " + order, "ship": w.schiffJSON(s)})
}
