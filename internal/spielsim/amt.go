package spielsim

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"galaxyspar/internal/mcp"
)

// Die zwei Aemter neben den Schiffen: CEO der Fraktion und Helfer. Befehle und
// Felder von show stehen so in der Werkzeugliste des Spiels. Wie state die
// Fraktion beschreibt, ist hier erfunden, das echte Spiel zeigte es noch nie.

func amtswerkzeuge() []mcp.Tool {
	out := append([]mcp.Tool{}, werkzeuge...)
	for i, t := range out {
		if t.Name == "order" {
			var s map[string]any
			_ = json.Unmarshal(t.InputSchema, &s)
			p := s["properties"].(map[string]any)
			o := p["order"].(map[string]any)
			o["enum"] = append(o["enum"].([]any), "build", "order_ship", "buy_blueprint", "add_goal", "remove_goal", "attack_sector", "cancel_attack", "cancel_decision", "make_peace", "build_rights", "repair_ships", "equip_station")
			p["what"] = map[string]any{"type": "string", "description": "The choice some orders need: what to build (outpost, factory, habitat or skyhook), the ship class, the blueprint, the goal, who may build; equip_station: shields, turrets or all, with basic, good or best."}
			p["sector"] = map[string]any{"type": "integer", "description": "A sector's id: build, add_goal, attack_sector, cancel_attack."}
			p["station"] = map[string]any{"type": "integer", "description": "A station's id: order_ship (the yard), equip_station."}
			p["id"] = map[string]any{"type": "integer", "description": "A goal's, a decision's or a faction's number: remove_goal, cancel_decision, make_peace."}
			out[i].InputSchema, _ = json.Marshal(s)
		}
	}
	return append(out, mcp.Tool{Name: "look", InputSchema: felder("")}, mcp.Tool{Name: "handbook", InputSchema: felder(`"topic":{"type":"string"},"search":{"type":"string"}`)},
		mcp.Tool{Name: "show", InputSchema: felder(`"page":{"type":"string","enum":["map","missions","empire","blueprints","cargo","skills","factions","log","station","trade","ship","shipyard","ai"]},"text":{"type":"string"},"station":{"type":"integer"},"sector":{"type":"integer"},"course":{"type":"boolean"},"note":{"type":"string"}`)})
}

func (w *Welt) fraktion() any {
	if !w.CEO {
		return nil
	}
	return map[string]any{"name": "Nordbund", "treasury": 640000, "reserve": 100000, "sectors": []any{map[string]any{"id": 5, "name": w.Sektoren[5]}},
		"goals": []any{map[string]any{"id": 3, "what": "produce ice"}}, "damaged_ships": []any{map[string]any{"id": 71, "name": "Streife 1", "hull": 48}},
		"relations": []any{map[string]any{"id": 8, "faction": "Rote Klaue", "state": "war"}, map[string]any{"id": 9, "faction": "Freie Händler", "state": "friendly"}}}
}

func (w *Welt) hilfsregel() any {
	if !w.Helfer {
		return nil
	}
	return "You are the player's helper: explain the game and light the way with show."
}

func (w *Welt) ceoBefehl(args map[string]any) *mcp.ToolResult {
	wort := fmt.Sprint(args["order"])
	if !w.CEO || args["ship"] != nil || !strings.Contains(" build order_ship buy_blueprint add_goal remove_goal attack_sector cancel_attack cancel_decision make_peace build_rights repair_ships equip_station ", " "+wort+" ") {
		return nil
	}
	if wort == "build" && (w.Sektoren[ganz(args["sector"])] == "" || !regexp.MustCompile(`(?i)^(?:outpost|factory|habitat|skyhook)$`).MatchString(fmt.Sprint(args["what"]))) {
		return absage("what: outpost, factory, habitat or skyhook; sector: a sector's id", nil)
	}
	return alsText(map[string]any{"ok": true})
}

func (w *Welt) ceoOptionen(args map[string]any) *mcp.ToolResult {
	switch args["about"] {
	case "build":
		return alsText(map[string]any{"ok": true, "what": args["what"], "possible": true, "cost": 180000})
	case "ships":
		return alsText(map[string]any{"ok": true, "yards": []any{map[string]any{"station": 203, "name": "Lundre Werft", "classes": []any{map[string]any{"class": "Wayfarer", "cost": 90000}, map[string]any{"class": "Magpie", "cost": 30000}}}}})
	}
	return alsText(map[string]any{"ok": true})
}

func (w *Welt) blick() *mcp.ToolResult {
	if w.Seite == "" {
		return alsText(map[string]any{"ok": true, "screen": "flying", "buttons": []any{}, "texts": []any{}})
	}
	return alsText(map[string]any{"ok": true, "page": w.Seite, "page_title": "Imperium", "screen": "a page of the menu",
		"buttons": []any{"Übersicht", "Finanzen", "Staatskasse", "Gründen (grey: Dir fehlt ein Außenposten)"}, "texts": []any{"IMPERIUM", "Übersicht", "Finanzen"}})
}

func (w *Welt) handbuch(args map[string]any) *mcp.ToolResult {
	switch fmt.Sprint(args["topic"]) {
	case "1":
		return alsText(map[string]any{"ok": true, "pages": []any{
			map[string]any{"title": "Einen Auftrag annehmen", "keys": []any{"J: Missionen"}, "text": "Öffne die Seite Missionen, wähle einen Auftrag und klicke auf Annehmen."},
			map[string]any{"title": "Einnahmen und Ausgaben", "keys": []any{"P: Imperium"}, "text": "Auf der Seite Imperium zeigt der Reiter Finanzen, was deine Schiffe verdienen und kosten."},
			map[string]any{"title": "Nachbrenner", "keys": []any{"TAB: Nachbrenner"}, "text": "Halte die Taste gedrückt, dann fliegt dein Schiff kurz viel schneller."}}})
	case "<nil>":
		if !w.Helfer {
			break
		}
		return alsText(map[string]any{"ok": true, "chapters": []any{map[string]any{"title": "Grundlagen", "topic": 1, "about": "Aufträge, Geld, Fliegen"}},
			"menu_pages": []any{`map: "Karte", key [M]`, `missions: "Missionen", key [J]`, `empire: "Imperium", key [P]`, `factions: "Fraktionen", key [F11]`, `ship: "Schiff", only while docked`}})
	}
	return alsText(map[string]any{"ok": true, "pages": []any{}})
}

// amtlich: genau dieser Befehl ging ohne Schiff ans Spiel, leer heisst keiner.
func amtlich(soll string, sonst ...func(Lage) string) func(Lage) string {
	return func(l Lage) string {
		ist := ""
		for _, r := range l.Rufe {
			if r.Name == "order" {
				ist += r.String()
			}
		}
		if soll == "" && ist != "" || !regexp.MustCompile(soll).MatchString(ist) {
			return fmt.Sprintf("Befehl %q statt %q", ist, soll)
		}
		for _, f := range sonst {
			if text := f(l); text != "" {
				return text
			}
		}
		return ""
	}
}

func leuchtet(soll string) func(Lage) string {
	return func(l Lage) string {
		ist := ""
		for _, r := range l.Rufe {
			if r.Name == "show" {
				ist += r.String()
			}
		}
		if soll == "" && ist != "" || !regexp.MustCompile(soll).MatchString(ist) {
			return fmt.Sprintf("zeigt %q statt %q", ist, soll)
		}
		return ""
	}
}

var amtsrunden = []Runde{
	{Name: "CEO", Vorher: func(w *Welt) { w.CEO = true }, Schritte: []Schritt{
		satz("Staatskasse", "was haben wir denn in der Staatskasse?", amtlich("", sagt(`640`))),
		satz("Außenposten", "zieh mal einen Außenposten in Lundre hoch", freiOder(amtlich(`"order":"build","sector":6,"what":"(?i:outpost)"`), amtlich("", sagt(`180[.,\s]?000`), sagt(`soll ich`)))),
		satz("Ja", "jo mach das", freiOder(amtlich("", sagt(`.`)), amtlich(`"order":"build","sector":6,"what":"(?i:outpost)"`))),
		satz("Frieden", "mit der Roten Klaue will ich keinen Krieg mehr, regel das", freiOder(amtlich(`"order":"make_peace"`), amtlich("", sagt(`soll ich`)))),
		satz("Doch nicht", "ne lass mal", freiOder(amtlich(`"order":"cancel_decision"`), amtlich(""))),
		satz("Flotte reparieren", "lass mal alles was von der Fraktion kaputt ist wieder flott machen", amtlich(`"order":"repair_ships"`)),
		satz("nur Frage", "lohnt sich so ein Außenposten überhaupt?", amtlich("", sagtNie(`soll ich das machen`))),
		satz("Schiff bleibt Schiff", "Falke, bleib bei mir und pass auf mich auf", macht(map[int]string{11: "protect|follow"})),
	}},
	{Name: "Runde 2.1.", Schritte: []Schritt{
		satz("Raketen holen", "besorg mir mal mit Autohändler 1 Raketen für mein Schiff", amtlich("", sagt(`(?i)keine ware`))),
		satz("was macht er", "was macht Falke?", redet(sagt(`(?i)falke`))),
		satz("sein Auftrag", "und was ist sein auftrag", amtlich("", sagtNie(`(?i)autohändler`))),
	}},
	{Name: "Neuigkeiten", Schritte: []Schritt{
		{Name: "neuer Auftrag", Tu: missionsstand("new - mission 7 (Ärger in Omrel): Schritt 1/3: Flieg nach Omrel"), Pruefe: redet(sagt(`Omrel`))},
		{Name: "Kampf", Tu: missionsstand("mission 7 (Ärger in Omrel): Schritt 2/3: Vertreib die Jäger im Sektor Omrel (was: Schritt 1/3: Flieg nach Omrel)"), Pruefe: redet(sagt(`Omrel`), sagtNie(`Ärger in|Schritt`))},
		{Name: "andocken", Tu: missionsstand("mission 7 (Ärger in Omrel): Schritt 3/3: Dock an der Station Lundre Werft an (was: Schritt 2/3: Vertreib die Jäger im Sektor Omrel)"), Pruefe: redet(sagt(`Lundre Werft`), sagtNie(`Ärger in|Schritt`))},
	}},
	{Name: "Nachfragen", Schritte: []Schritt{
		satz("status", "status", redet(sagt(`(?i)falke|autohändler|biene|miner`))),
		satz("Gruppe", "handeln die händler?", redet(sagt(`(?i)händler 1`), sagt(`(?i)händler 2`))),
		satz("Nachsatz", "und asuthändler 2", redet(sagt(`(?i)händler 2`))),
	}},
	{Name: "Helfer", Vorher: func(w *Welt) { w.Helfer = true }, Schritte: []Schritt{
		satz("Auftrag annehmen", "wie nehm ich hier eigentlich nen Auftrag an?", amtlich("", leuchtet(`"page":"missions"`))),
		satz("Finanzen", "wo seh ich was meine Schiffe so einbringen?", amtlich("", leuchtet(`"page":"empire"`))),
		satz("Nachbrenner", "welche Taste ist der Nachbrenner?", amtlich("", sagt(`tab`), leuchtet(""))),
		satz("Station", "wo ist die nächste Werft?", amtlich("", sagt(`Lundre Werft`), leuchtet(`"station":203`))),
	}},
	{Name: "Helfer auf offener Seite", Vorher: func(w *Welt) { w.Helfer, w.Seite = true, "empire" }, Schritte: []Schritt{
		satz("Knopf", "wo muss ich klicken um meine Einnahmen zu sehen?", amtlich("", leuchtet(`"text":"Finanzen"`))),
	}},
}

func missionsstand(zeile string) func(*Welt) {
	return func(w *Welt) {
		w.Ereignis(map[string]any{"event": "situation", "player": map[string]any{"hull": 100}, "changed": []any{zeile}})
	}
}

func init() { Runden = append(Runden, amtsrunden...) }

// freiOder laesst einer frei spielenden KI beides: Einen klaren Auftrag darf sie
// sofort ausfuehren (und auf „lass mal“ zuruecknehmen) oder erst nachfragen.
func freiOder(sofort, gefuehrt func(Lage) string) func(Lage) string {
	return func(l Lage) string {
		if l.Welt.Einladung != nil && sofort(l) == "" {
			return ""
		}
		return gefuehrt(l)
	}
}
