package spielsim

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"galaxyspar/internal/mcp"
)

// Regie ist das Spiel aus Sicht des Storytellers: Figuren, Auftraege, Wegweiser
// und neue Schiffe. Regeln und Absagen wie in Spiel 1.1.3, alle Namen sind erfunden.
// Ein Auftrag ohne Brett beginnt sofort, ein Schritt ohne Ort hat keine Autoroute,
// und ungefragte Anrufe gehen nur alle paar Minuten durch.
type Regie struct {
	mu          sync.Mutex
	Sektor      int
	Dock        int
	Orte        map[int]string // Sektoren
	Stationen   map[int]Amt
	Figuren     map[string]string // Schluessel -> Name
	Begleiter   []string
	Huelle      int
	Klassen     []string       // Schiffsklassen
	Still       bool           // beim Verbinden fehlt ein Auftrag, danach schweigt das Spiel
	Frei        bool           // eine echte KI waehlt selbst, welcher Auftrag kommt
	Sieh        map[string]any // echte Antworten auf see, zum Beispiel "map" oder "hulls Rhakhar"
	Nachrichten []string       // Logbuch der Galaxie, das Neueste zuerst
	LehntAb     bool           // der naechste Auftrag scheitert, egal wie gut er ist
	Auftrag     *Regieauftrag
	Erledigt    []string
	Akte        []Akt // alles, was der Storyteller tat
	Schiffe     int   // gerufene Schiffe
	Anweisung   map[string]any
	anrufAb     time.Time
	gespraech   string // mit wem der Spieler gerade spricht
	beschossen  string // Figur, auf die der Spieler schiesst
	nummern     int
	offen       []Akt // Funksprueche mit Auswahl, noch ohne Antwort
	schlange    chan string
	ruhig       func()
	AnrufPause  time.Duration
	uhr, letzte int
}

// Amt ist eine Station mit ihren Leuten.
type Amt struct {
	Sektor     int
	Name, Halt string
}

// Regieauftrag ist der laufende Auftrag der Geschichte.
type Regieauftrag struct {
	ID       int
	Titel    string
	Schritte []map[string]any
	Schritt  int
	Gefragt  bool // der Spieler hatte ihn vorher angenommen
	Seit     time.Time
}

// Akt ist eine Aktion des Storytellers und was das Spiel dazu sagte.
type Akt struct {
	Tat     map[string]any
	Fehler  string
	Nummer  int
	Szene   int // alle Aktionen eines act
	Sektor  int // wo der Spieler gerade war
	Station int
}

func (a Akt) Do() string { return wort(a.Tat, "do") }

func (a Akt) String() string {
	b, _ := json.Marshal(a.Tat)
	s := "act " + string(b)
	if a.Fehler != "" {
		s += " abgelehnt: " + a.Fehler
	}
	return s
}

func wort(m map[string]any, k string) string { s, _ := m[k].(string); return s }

// NeueRegie ist eine kleine Galaxie, der Spieler liegt in Lundre an der Werft.
func NeueRegie() *Regie {
	return &Regie{
		Sektor: 6, Dock: 203, Huelle: 100,
		Orte: map[int]string{0: "Halvern", 5: "Tarsis", 6: "Lundre", 7: "Omrel", 9: "Kessandra"},
		Stationen: map[int]Amt{
			201: {5, "Tarsis-Außenposten", "Mira Holt"},
			203: {6, "Lundre Werft", "Jorin Velt"},
			207: {7, "Omrel Handelsstation", "Sela Brandt"},
			209: {9, "Kessandra-Außenposten", "Oskar Thiel"},
			210: {0, "Halvern-Außenposten", "Lene Falk"},
		},
		Klassen: []string{"Hornet", "Lancer", "Corsair"},
		Figuren: map[string]string{}, Begleiter: []string{"Kim"},
		AnrufPause: 8 * time.Minute, nummern: 100, schlange: make(chan string, 64),
	}
}

var regieWerkzeuge = []mcp.Tool{
	{Name: "pilots", InputSchema: felder("")},
	{Name: "take_pilot", InputSchema: felder(`"pilot":{"type":"string"}`)},
	{Name: "release_pilot", InputSchema: felder(`"pilot":{"type":"string"}`)},
	{Name: "wait", Description: "Holds until something happens.", InputSchema: felder(`"continuous":{"type":"boolean"},"seconds":{"type":"number"}`)},
	{Name: "story", Description: "The storyteller's book.", InputSchema: felder(`"part":{"type":"string"}`)},
	{Name: "see", Description: "Only for the storyteller. what: overview, player, sector (id), map, station (id), missions, hulls (id: a faction).", InputSchema: felder(`"what":{"type":"string"},"id":{"type":"string"},"jumps":{"type":"integer"}`)},
	{Name: "act", Description: "Only for the storyteller. Does what the story needs, actions done in order.", InputSchema: json.RawMessage(`{"type":"object","properties":{"actions":{"type":"array","items":{"type":"object","properties":{"do":{"type":"string"}},"required":["do"],"additionalProperties":true}},"then_wait":{"type":"number"}},"required":["actions"]}`)},
}

func (r *Regie) ListTools(context.Context) ([]mcp.Tool, error) { return regieWerkzeuge, nil }

func (r *Regie) leute(station int) map[string]any {
	a := r.Stationen[station]
	return map[string]any{"person": fmt.Sprintf("st%d_dock", station), "name": a.Halt, "title": "Dockmaster", "nature": "Dry, patient, counts every crate.", "regard_for_strangers": 0, "side": "Orden"}
}

const auftragFehlt = "none, and the player should always have one: give the next now (mission), with steps the game can check"

func (r *Regie) moment() map[string]any {
	m := map[string]any{"credits": 48250, "curve": "calm", "hull": r.Huelle, "shield": 100, "language": "German (de): think in it, do not translate",
		"sector": r.Sektor, "sector_name": r.Orte[r.Sektor], "their_mission": auftragFehlt, "time": r.uhr,
		"next_call_out_of_the_blue_in_seconds": max(0, int(time.Until(r.anrufAb).Seconds()))}
	if r.Dock > 0 {
		m["docked_at"] = fmt.Sprintf("%d %s", r.Dock, r.Stationen[r.Dock].Name)
	}
	if a := r.Auftrag; a != nil {
		m["their_mission"] = fmt.Sprintf("%d %q: Schritt %d/%d", a.ID, a.Titel, a.Schritt+1, len(a.Schritte))
	}
	return m
}

// melde schickt Ereignisse an den Storyteller.
func (r *Regie) melde(evs ...map[string]any) {
	r.uhr += 7
	b, _ := json.Marshal(map[string]any{"ok": true, "companions_here": r.Begleiter, "events": evs, "moment": r.moment()})
	r.schlange <- string(b)
}

// Melde ist melde von aussen.
func (r *Regie) Melde(evs ...map[string]any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.melde(evs...)
}

func alsRohtext(s string) *mcp.ToolResult {
	return &mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: s}}}
}

func (r *Regie) CallTool(ctx context.Context, name string, args map[string]any) (*mcp.ToolResult, error) {
	if name == "wait" {
		r.mu.Lock() // erst alles melden, was gerade geschieht
		r.mu.Unlock()
		select {
		case s := <-r.schlange:
			return alsRohtext(s), nil
		default:
		}
		if r.ruhig != nil {
			r.ruhig()
		}
		select {
		case s := <-r.schlange:
			return alsRohtext(s), nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	switch name {
	case "pilots":
		return alsText(map[string]any{"ok": true, "pilots": []any{map[string]any{"pilot": "Storyteller", "free": true}}}), nil
	case "take_pilot":
		lage := r.moment()
		if !r.Still { // sonst beginnt jede Runde mit einem Auftrag vor dem ersten Ereignis
			delete(lage, "their_mission")
		}
		a := map[string]any{"ok": true, "pilot": "Storyteller", "moment": lage, "companions_here": r.Begleiter, "book": map[string]any{"players_name": "Ada", "language": "German (de): think in it, do not translate"},
			"how_to_tell": "You are the hidden storyteller of this galaxy. Every word is somebody's.",
			"actions":     []any{map[string]any{"do": "call", "needs": "person, text [, choices, seconds]"}, map[string]any{"do": "message", "needs": "person (or from), text"}, map[string]any{"do": "mission", "needs": "title, text, steps [, person, reward, time, difficulty]"}, map[string]any{"do": "mission_step", "needs": "mission"}, map[string]any{"do": "guide", "needs": "place"}, map[string]any{"do": "spawn", "needs": "faction, class, near | sector [, count, order, to]"}, map[string]any{"do": "note", "needs": "key, text"}}}
		for k, v := range r.Anweisung {
			if k != "moment" && k != "companions_here" {
				a[k] = v
			}
		}
		return alsText(a), nil
	case "see":
		return r.sieh(args), nil
	case "act":
		return r.handle(args), nil
	}
	return alsText(map[string]any{"ok": true}), nil
}

func (r *Regie) sieh(args map[string]any) *mcp.ToolResult {
	k := fmt.Sprint(args["what"])
	if args["id"] != nil {
		k += " " + fmt.Sprint(args["id"])
	}
	if a, ok := r.Sieh[k].(map[string]any); ok {
		return alsText(a)
	}
	switch args["what"] {
	case "map":
		var s []any
		for id, n := range r.Orte {
			weit := 1
			if id == r.Sektor {
				weit = 0
			}
			s = append(s, fmt.Sprintf("%d %s (Orden, %d jumps) -> 5,6", id, n, weit))
		}
		return alsText(map[string]any{"ok": true, "sectors": s})
	case "missions", "player":
		var m []any
		if a := r.Auftrag; a != nil {
			m = append(m, map[string]any{"id": a.ID, "title": a.Titel, "mod": "@story"})
		}
		return alsText(map[string]any{"ok": true, "player": map[string]any{"name": "Ada", "credits": 48250, "missions": m, "companions": r.Begleiter,
			"flies": map[string]any{"id": Spielerschiff, "name": "Sturmvogel", "class": "Tempest", "hull": r.Huelle, "sector": r.Sektor, "sector_name": r.Orte[r.Sektor]}}})
	case "hulls":
		var h []any
		for i, k := range r.Klassen {
			h = append(h, fmt.Sprintf("%s: Leichter Jäger, crew 1, %d Cr", k, 100000*(i+1)))
		}
		return alsText(map[string]any{"ok": true, "hulls": h})
	case "station":
		id := ganz(args["id"])
		a, da := r.Stationen[id]
		if !da {
			return absage("no station called '"+fmt.Sprint(args["id"])+"'", nil)
		}
		return alsText(map[string]any{"ok": true, "station": map[string]any{"id": id, "name": a.Name, "sector": a.Sektor, "people": []any{r.leute(id)}}})
	case "sector":
		id := ganz(args["id"])
		var st []any
		for n, a := range r.Stationen {
			if a.Sektor == id {
				st = append(st, map[string]any{"id": n, "name": a.Name, "people": []any{r.leute(n)}})
			}
		}
		return alsText(map[string]any{"ok": true, "sector": map[string]any{"id": id, "name": r.Orte[id], "stations": st}})
	case "overview":
		return alsText(map[string]any{"ok": true, "moment": r.moment(), "logbook_latest_first": r.Nachrichten, "factions": []any{
			map[string]any{"id": "Orden", "kind": "great power", "name": "Orden", "standing_with_player": 15},
			map[string]any{"id": "Brut", "kind": "alien", "name": "Brut", "standing_with_player": -100},
			map[string]any{"id": "Krallen", "kind": "pirate clan", "name": "Rote Krallen", "standing_with_player": -30}}})
	}
	return absage("what is one of overview, player, sector, map, station, missions, hulls", nil)
}

var (
	regieTaten = []string{"plan", "chapter", "person", "call", "message", "unsay", "honor", "yield", "news", "chronicle", "recap", "note", "thread", "scene", "drop_scene", "tag",
		"mission", "mission_step", "fail_mission", "objective", "guide", "spawn", "order", "take_over", "item", "container", "wreck", "credits", "standing", "set_ship", "inventory", "rift"}
	reZusage        = regexp.MustCompile(`(?i)\b(?:mach ich|klar|ja)\b`)
	reStationsfigur = regexp.MustCompile(`^st(\d+)_\w+$`)
)

func (r *Regie) handle(args map[string]any) *mcp.ToolResult {
	liste, _ := args["actions"].([]any)
	if len(liste) == 0 {
		return alsText(map[string]any{"ok": false, "status": "failed", "error": "nothing was done: actions is empty", "results": []any{}, "companions_here": r.Begleiter})
	}
	r.letzte++
	var erg []any
	schief := 0
	for _, el := range liste {
		a, _ := el.(map[string]any)
		if b, err := json.Marshal(a); err == nil { // wie ueber die Leitung: eigene Kopie, Zahlen als float64
			a = nil
			_ = json.Unmarshal(b, &a)
		}
		akt := Akt{Tat: a, Szene: r.letzte, Sektor: r.Sektor, Station: r.Dock}
		mehr, err := r.tu(a, &akt)
		e := map[string]any{"do": a["do"], "ok": err == nil}
		if err != nil {
			schief++
			akt.Fehler = err.Error()
			e["error"] = akt.Fehler
		}
		for k, v := range mehr {
			e[k] = v
		}
		r.Akte = append(r.Akte, akt)
		erg = append(erg, e)
	}
	antwort := map[string]any{"ok": schief < len(liste), "status": "done", "results": erg, "companions_here": r.Begleiter,
		"the_player_types": "with the keyboard, no microphone: every call that waits for an answer needs choices, two to four short things they could say"}
	if schief == len(liste) {
		antwort["status"], antwort["error"] = "failed", fmt.Sprintf("none of the %d actions was done: results says why", schief)
	} else if schief > 0 {
		antwort["status"] = "partial"
	}
	return alsText(antwort)
}

// ort prueft einen Ort so streng wie das Spiel.
func (r *Regie) ort(v any) error {
	m, ok := v.(map[string]any)
	if !ok {
		return errors.New("a place is { sector, x, y, z } or { station }")
	}
	if s, da := m["station"]; da {
		if _, kennt := r.Stationen[ganz(s)]; !kennt {
			return fmt.Errorf("no station called '%v'", s)
		}
		return nil
	}
	s, da := m["sector"]
	if !da {
		return errors.New("a place is { sector, x, y, z } or { station }")
	}
	if _, zahl := s.(float64); !zahl {
		return fmt.Errorf("no sector called '%v'", s)
	}
	if _, kennt := r.Orte[ganz(s)]; !kennt {
		return fmt.Errorf("no sector called '%v'", s)
	}
	return nil
}

func (r *Regie) tu(a map[string]any, akt *Akt) (map[string]any, error) {
	do := wort(a, "do")
	if !slices.Contains(regieTaten, do) {
		return nil, fmt.Errorf("no action called '%s' (the list is in the answer to your taking the seat)", do)
	}
	switch do {
	case "person":
		if wort(a, "key") == "" || wort(a, "name") == "" {
			return nil, errors.New("key and name are missing")
		}
		r.Figuren[wort(a, "key")] = wort(a, "name")
	case "call", "message":
		return r.funk(do, a, akt)
	case "mission":
		return r.lege(a)
	case "mission_step":
		if r.Auftrag == nil || ganz(a["mission"]) != r.Auftrag.ID {
			return nil, errors.New("no such mission")
		}
		r.weiter()
		return map[string]any{"result": true}, nil
	case "objective", "fail_mission":
		if r.Auftrag == nil || ganz(a["mission"]) != r.Auftrag.ID {
			return nil, errors.New("no such mission")
		}
	case "guide":
		return nil, r.ort(a["place"])
	case "spawn":
		if wort(a, "faction") == "" || wort(a, "class") == "" {
			return nil, errors.New("faction and class are missing")
		}
		if !slices.Contains(r.Klassen, wort(a, "class")) {
			return nil, fmt.Errorf("no ship hull called '%s'", wort(a, "class"))
		}
		if a["near"] == nil && a["station"] == nil {
			if err := r.ort(map[string]any{"sector": a["sector"]}); err != nil {
				return nil, err
			}
		}
		n := max(1, ganz(a["count"]))
		r.Schiffe += n
		return map[string]any{"ships": n}, nil
	case "recap":
		if wort(a, "to_yourself") == "" || wort(a, "so_far") == "" {
			return nil, errors.New("to_yourself (where everything stands) and so_far (the story as the player knows it) are missing")
		}
	case "note", "thread":
		if wort(a, "key") == "" {
			return nil, errors.New("key is missing")
		}
	}
	return nil, nil
}

func (r *Regie) funk(do string, a map[string]any, akt *Akt) (map[string]any, error) {
	wer := wort(a, "person")
	if wer == "" && (do == "call" || wort(a, "from") == "") {
		return nil, errors.New("person is missing")
	}
	if wer != "" && r.Figuren[wer] == "" {
		m := reStationsfigur.FindStringSubmatch(wer)
		if m == nil || r.Stationen[ganz(m[1])].Name == "" {
			return nil, fmt.Errorf("there is nobody with the key '%s' in the cast: make them first with the action person (or take one of the people of a station: see station)", wer)
		}
	}
	text := wort(a, "text")
	if text == "" {
		return nil, errors.New("text is missing")
	}
	if do == "call" {
		if len([]rune(text)) > 420 {
			return nil, errors.New("text: at most 420 letters")
		}
		if wer != r.gespraech && wer != r.beschossen {
			if rest := time.Until(r.anrufAb); rest > 0 {
				return nil, fmt.Errorf("the player wants calls out of the blue only so often (calls, in the_player_asked_for): the next may come in %d seconds. Write it (message), let something happen, or keep it for a scene", int(rest.Seconds())+1)
			}
			r.anrufAb = time.Now().Add(r.AnrufPause)
		}
		r.gespraech = wer
	}
	r.nummern++
	akt.Nummer = r.nummern
	if c, _ := a["choices"].([]any); len(c) > 0 {
		r.offen = append(r.offen, *akt)
	}
	return map[string]any{"message": r.nummern}, nil
}

// lege prueft einen Auftrag und startet ihn sofort, so wie das Spiel.
func (r *Regie) lege(a0 map[string]any) (map[string]any, error) {
	a := a0
	schritte, _ := a["steps"].([]any)
	if len(schritte) == 0 {
		return nil, errors.New("steps: a list of 1 or more steps")
	}
	if wort(a, "title") == "" || wort(a, "text") == "" {
		return nil, errors.New("title and text are missing")
	}
	if s, ok := a["difficulty"].(string); ok && !slices.Contains([]string{"easy", "normal", "hard", "very hard", "impossible"}, s) {
		return nil, errors.New("difficulty: 0 .. 4 or easy, normal, hard, very hard, impossible")
	}
	if s := wort(a, "as"); strings.HasPrefix(s, "@") {
		return nil, fmt.Errorf("nothing is tagged %s", s)
	}
	var gut []map[string]any
	for _, el := range schritte {
		s, _ := el.(map[string]any)
		var err error
		switch {
		case s["goto"] != nil:
			err = r.ort(s["goto"])
		case s["dock"] != nil:
			ziel, _ := s["dock"].(map[string]any)
			if ziel == nil {
				ziel = map[string]any{"station": s["dock"]}
			}
			err = r.ort(ziel)
		case s["destroy"] != nil:
			d, _ := s["destroy"].(map[string]any)
			if k := wort(d, "class"); k != "" && !slices.Contains(r.Klassen, k) {
				err = fmt.Errorf("no ship hull called '%s'", k)
			} else if d["sector"] != nil {
				err = r.ort(map[string]any{"sector": d["sector"]})
			}
		case s["wait"] != nil:
			if n, ok := s["wait"].(float64); !ok || n <= 0 {
				err = errors.New("wait: seconds")
			}
		case s["task"] != nil:
			if s["at"] != nil {
				err = r.ort(s["at"])
			}
		default:
			err = errors.New("a step is goto, dock, destroy, wait or task")
		}
		if err != nil {
			return nil, err
		}
		gut = append(gut, s)
	}
	if r.LehntAb {
		r.LehntAb = false
		return nil, errors.New("time: 60 .. 86400 seconds")
	}
	gefragt := false
	for _, a := range r.Akte { // hat der Spieler zu genau diesem Auftrag Ja gesagt?
		gefragt = gefragt || a.Tat["ja"] == true && strings.Contains(wort(a.Tat, "text"), wort(a0, "title"))
	}
	r.nummern++
	r.Auftrag = &Regieauftrag{ID: r.nummern, Titel: wort(a, "title"), Schritte: gut, Gefragt: gefragt, Seit: time.Now()}
	r.melde(r.auftragsEreignis("mission_accepted", nil))
	return map[string]any{"result": r.nummern, "tag": "@" + strings.ReplaceAll(strings.ToLower(wort(a, "title")), " ", "_")}, nil
}

func (r *Regie) auftragsEreignis(art string, mehr map[string]any) map[string]any {
	a := r.Auftrag
	ev := map[string]any{"event": art, "mission": a.ID, "title": a.Titel, "mod": "@story", "kind": "Scripted", "script_id": strings.ToLower(a.Titel)}
	for k, v := range mehr {
		ev[k] = v
	}
	return ev
}

// weiter schliesst den laufenden Schritt ab.
func (r *Regie) weiter() {
	a := r.Auftrag
	a.Schritt++
	evs := []map[string]any{r.auftragsEreignis("mission_step", map[string]any{"step": a.Schritt})}
	if a.Schritt >= len(a.Schritte) {
		evs = append(evs, r.auftragsEreignis("mission_completed", nil))
		r.Erledigt, r.Auftrag = append(r.Erledigt, a.Titel), nil
		evs = append(evs, map[string]any{"event": "mission_needed", "their_mission": auftragFehlt})
	}
	r.melde(evs...)
}

// ---------- Was der Spieler tut ----------

// Umzug bringt den Spieler in eine weit entfernte Gegend mit eigenen Orten.
func (r *Regie) Umzug(nach int, orte map[int]string, stationen map[int]Amt) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Orte, r.Stationen = orte, stationen
	r.springe(nach)
}

// Springe fliegt den Spieler in einen Sektor.
func (r *Regie) Springe(nach int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.springe(nach)
}

func (r *Regie) springe(nach int) {
	von := r.Sektor
	r.Sektor, r.Dock, r.gespraech = nach, 0, ""
	r.melde(map[string]any{"event": "sector_entered", "from": von, "name": r.Orte[nach], "owner": "Orden", "sector": nach})
}

// Docke dockt an einer Station an, wenn noetig mit Sprung.
func (r *Regie) Docke(station int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.docke(station)
}

func (r *Regie) docke(station int) {
	a := r.Stationen[station]
	r.Sektor, r.Dock = a.Sektor, station
	r.gespraech = fmt.Sprintf("st%d_dock", station) // wer anlegt, wird begruesst
	r.melde(map[string]any{"event": "docked", "name": a.Name, "station": station, "sector": a.Sektor, "kind": "Outpost", "who": r.leute(station)})
}

// Ziel ist der Ort des laufenden Schritts, nil ohne Ort: dann tut die Autoroute nichts.
func (r *Regie) Ziel() map[string]any {
	if r.Auftrag == nil {
		return nil
	}
	return schrittOrt(r.Auftrag.Schritte[r.Auftrag.Schritt])
}

func schrittOrt(s map[string]any) map[string]any {
	for _, k := range []string{"goto", "dock", "destroy", "at"} {
		if m, ok := s[k].(map[string]any); ok && (m["sector"] != nil || m["station"] != nil) {
			return m
		}
	}
	if n := ganz(s["dock"]); n > 0 {
		return map[string]any{"station": float64(n)}
	}
	return nil
}

// Autoroute spielt den laufenden Auftrag zu Ende. Der Fehler sagt, wo der Spieler haengt.
func (r *Regie) Autoroute() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Auftrag == nil {
		return errors.New("es gibt keinen Auftrag")
	}
	for r.Auftrag != nil {
		s := r.Auftrag.Schritte[r.Auftrag.Schritt]
		o := schrittOrt(s)
		if o == nil && s["wait"] == nil {
			b, _ := json.Marshal(s)
			return fmt.Errorf("„%s“: Schritt %d hat kein Ziel für die Autoroute: %s", r.Auftrag.Titel, r.Auftrag.Schritt+1, b)
		}
		if s["task"] != nil {
			b, _ := json.Marshal(s)
			return fmt.Errorf("„%s“: Schritt %d endet nie von selbst: %s", r.Auftrag.Titel, r.Auftrag.Schritt+1, b)
		}
		if d, _ := s["destroy"].(map[string]any); d != nil && (d["class"] == nil || d["sector"] == nil) && r.Schiffe == 0 {
			return fmt.Errorf("„%s“: dort sind keine Gegner", r.Auftrag.Titel)
		}
		if o["station"] != nil {
			if n := ganz(o["station"]); r.Dock != n {
				r.docke(n)
			}
		} else if o["sector"] != nil {
			if n := ganz(o["sector"]); r.Sektor != n {
				r.springe(n)
			}
		}
		r.weiter()
	}
	return nil
}

// Frage ist der letzte Funkspruch mit Auswahl, auf den noch niemand geantwortet hat.
func (r *Regie) Frage() *Akt {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.offen) == 0 {
		return nil
	}
	a := r.offen[len(r.offen)-1]
	return &a
}

// Antworte waehlt beim letzten Funkspruch eine Antwort, 1 ist die erste. 0: keine Antwort.
func (r *Regie) Antworte(wahl int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.offen) == 0 {
		return errors.New("niemand hat den Spieler etwas gefragt")
	}
	a := r.offen[len(r.offen)-1]
	r.offen = nil
	ev := map[string]any{"event": "answered", "message": fmt.Sprint(a.Nummer), "person": a.Tat["person"], "in_their_own_words": false, "answer": "none, in time"}
	c, _ := a.Tat["choices"].([]any)
	if wahl > 0 && wahl <= len(c) {
		ev["choice"], ev["answer"] = wahl, c[wahl-1]
		if c[wahl-1] == "Annehmen" {
			r.Akte = append(r.Akte, Akt{Tat: map[string]any{"do": "spieler", "ja": true, "text": a.Tat["text"]}})
		}
	}
	r.melde(ev)
	return nil
}

// Sagt antwortet der Figur, mit der der Spieler zuletzt sprach, in eigenen Worten.
func (r *Regie) Sagt(satz string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	wer, nr := r.gespraech, 0
	if n := len(r.offen); n > 0 {
		wer, nr = wort(r.offen[n-1].Tat, "person"), r.offen[n-1].Nummer
		r.offen = nil
	}
	if wer == "" {
		return errors.New("der Spieler spricht gerade mit niemandem")
	}
	r.gespraech = wer
	if n := len(r.Akte); n > 0 && reZusage.MatchString(satz) {
		for _, a := range r.Akte[:n:n] {
			if a.Nummer == nr || strings.Contains(fmt.Sprint(a.Tat["choices"]), "Annehmen") {
				r.Akte = append(r.Akte, Akt{Tat: map[string]any{"do": "spieler", "ja": true, "text": a.Tat["text"]}})
			}
		}
	}
	r.melde(map[string]any{"event": "answered", "message": fmt.Sprint(nr), "person": wer, "in_their_own_words": true, "answer": satz})
	return nil
}

// Schiesst eroeffnet den Kampf gegen ein Schiff, dessen Kapitaen funken kann.
func (r *Regie) Schiesst() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Figuren["rhok_varr"], r.beschossen = "Rhok Varr", "rhok_varr"
	r.Huelle = 54
	r.melde(map[string]any{"event": "attacked", "what": "the player has opened fire on them", "class": "Corsair", "hull": 80, "ship": 3419, "ships_name": "BRT Corsair 23419", "person": "rhok_varr",
		"who":  map[string]any{"person": "rhok_varr", "name": "Rhok Varr", "title": "Captain", "nature": "Hot-headed, proud."},
		"note": "No recording speaks for them: only you do. At once, one short breathless line as that person (call with person, text)"})
}

// Gibt den Auftrag auf.
func (r *Regie) GibtAuf() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Auftrag == nil {
		return
	}
	ev := r.auftragsEreignis("mission_failed", map[string]any{"reason": "given up", "their_mission": auftragFehlt})
	r.Auftrag = nil
	r.melde(ev, map[string]any{"event": "mission_needed", "their_mission": auftragFehlt})
}
