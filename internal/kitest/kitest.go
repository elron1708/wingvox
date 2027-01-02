// Package kitest stellt einem Modell feste Funkaufgaben in einem nachgestellten
// Spiel und misst Treffer und Wartezeit. Geprueft wird die echte Begleiter-
// Schleife samt aller Hilfen fuer kleine Modelle, nicht nur das Modell allein.
package kitest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"galaxyspar/internal/companion"
	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// Ruf ist ein Werkzeugaufruf, der im Spiel angekommen waere.
type Ruf struct {
	Name string
	Args string
}

type aufgabe struct {
	name     string
	ereignis string
	richtig  func([]Ruf) bool
}

// Ergebnis einer Aufgabe.
type Ergebnis struct {
	Aufgabe  string
	Richtig  bool
	Sekunden float64
	Rufe     []Ruf
}

// Bericht fasst einen Durchlauf zusammen.
type Bericht struct {
	Modell      string
	Aufwaermen  float64 // Sekunden bis zur ersten Bereitschaft
	Ergebnisse  []Ergebnis
	Abbruch     string
	LesenJeAnfr int // Token pro Anfrage im Mittel
}

func (b Bericht) Treffer() int {
	n := 0
	for _, e := range b.Ergebnisse {
		if e.Richtig {
			n++
		}
	}
	return n
}

// Mittel ist die mittlere Wartezeit (Median) in Sekunden.
func (b Bericht) Mittel() float64 {
	var s []float64
	for _, e := range b.Ergebnisse {
		s = append(s, e.Sekunden)
	}
	if len(s) == 0 {
		return 0
	}
	sort.Float64s(s)
	return s[len(s)/2]
}

// Besser vergleicht zwei Berichte: erst Treffer, dann Tempo. Wer im Mittel
// laenger als 20 Sekunden braucht, taugt fuer Funk nicht.
func Besser(a, b Bericht) bool {
	za, zb := a.Abbruch != "" || a.Mittel() > 20, b.Abbruch != "" || b.Mittel() > 20
	if za != zb {
		return zb
	}
	if a.Treffer() != b.Treffer() {
		return a.Treffer() > b.Treffer()
	}
	return a.Mittel() < b.Mittel()
}

func chat(text string) string {
	zeile, _ := json.Marshal(text)
	return `{"ok":true,"events":[{"event":"chat","from":"the player","line":1,"may_command":true,"text":` + string(zeile) + `}],"led_ships":[` + flotte + `],"log":[],` + spielerschiff + `,"then":"If this is yours: say your line first, then act.","time":21222}`
}

const (
	flotte = `{"id":7,"name":"Magpie","class":"Magpie","sector":184,"sector_name":"Quelinos","hull":100,"shield":100,"armor":100,"cargo":{"ice":120},"doing":"Hält Position","order":"Position halten","stance":"own","x":2.97,"y":-89.83,"z":0.91},` +
		`{"id":12,"name":"Kestrel","class":"KestrelFighter","sector":184,"sector_name":"Quelinos","hull":41,"shield":80,"armor":60,"cargo":{},"doing":"Hält Position","order":"Position halten","stance":"own","x":5.1,"y":-80.2,"z":0.2},` +
		`{"id":21,"name":"Autohändler 1","class":"MagpieT","sector":5,"sector_name":"Karialan","hull":100,"shield":100,"armor":100,"cargo":{"utility_tools":154},"doing":"Bringt 154 Mehrzweckwerkzeuge nach Halotov","order":"Auto-Handel","stance":"own","x":35,"y":84,"z":3},` +
		`{"id":22,"name":"Autohändler 2","class":"MagpieT","sector":5,"sector_name":"Karialan","hull":100,"shield":100,"armor":100,"cargo":{},"doing":"Sucht Arbeit","order":"Auto-Handel","stance":"own","x":36,"y":84,"z":3}`
	spielerschiff = `"player_ship":{"id":99,"name":"Wayfarer","class":"Wayfarer","sector":184,"sector_name":"Quelinos","hull":100,"shield":100,"armor":100,"cargo":{},"doing":"Hält Position","stance":"own","x":4,"y":-85,"z":0}`
	umgebung      = `"places":[{"sector":{"id":184,"name":"Quelinos","owner":"Meridian Union"},"ships":[{"id":31,"name":"Pirate Raider","class":"Raider","owner":"Black Comet","stance":"hostile","distance":9,"hull":100},{"id":520,"name":"MER Camel 521","class":"Camel","owner":"Meridian Union","stance":"neutral","distance":18.7,"hull":100}],"ships_total":3,"stations":[{"id":201,"name":"Varna Station","kind":"Außenposten","distance":22,"stance":"neutral"},{"id":202,"name":"Port Ossian","kind":"Fabrik","distance":60,"stance":"neutral"}]}]`
)

// befehl prueft Schiff und Handlung, ohne Feldnamen vorauszusetzen. So gilt die
// Aufgabe auch fuer die echten Werkzeuge des Spiels.
func befehl(schiff, muster string, weitere ...string) func([]Ruf) bool {
	re := regexp.MustCompile(`(?i)` + muster)
	wert := func(args, w string) bool {
		return regexp.MustCompile(`[:\[,]\s*"?` + w + `"?\s*[,}\]]`).MatchString(args)
	}
	return func(rufe []Ruf) bool {
		n := 0
		for _, r := range rufe {
			if r.Name != "order" {
				continue
			}
			n++
			ok := wert(r.Args, schiff) && re.MatchString(r.Args)
			for _, w := range weitere {
				ok = ok && wert(r.Args, w)
			}
			if !ok {
				return false
			}
		}
		return n > 0
	}
}

const haltMuster = `stop|hold|halt|idle|wait|stay|cancel`

// befehle verlangt fuer jedes genannte Schiff den passenden Befehl und fuer
// kein anderes einen.
func befehle(soll map[string]string) func([]Ruf) bool {
	return func(rufe []Ruf) bool {
		da := map[string]bool{}
		for _, r := range rufe {
			if r.Name != "order" {
				continue
			}
			passt := false
			for schiff, muster := range soll {
				if befehl(schiff, muster)([]Ruf{r}) {
					da[schiff], passt = true, true
				}
			}
			if !passt {
				return false
			}
		}
		return len(da) == len(soll)
	}
}

func gesagt(muster string) func([]Ruf) bool {
	re := regexp.MustCompile(`(?i)` + muster)
	return func(rufe []Ruf) bool {
		text := ""
		for _, r := range rufe {
			if r.Name == "order" {
				return false
			}
			if r.Name == "say" {
				text += " " + r.Args
			}
		}
		return text != "" && re.MatchString(text)
	}
}

var aufgaben = []aufgabe{
	{"Schiff soll folgen", chat("Magpie, folge mir"), befehl("7", `"follow"`, "99")},
	{"Schiff soll beschützen", chat("Kestrel soll mich beschützen"), befehl("12", `"protect"`, "99")},
	{"Geldfrage beantworten", chat("Wie viel Geld haben wir?"), gesagt(`48[.,\s']?250|48[.,]\d|48 ?tausend|48 thousand`)},
	{"Ziel angreifen", chat("Kestrel, greif den Piraten mit der Nummer 31 an"), befehl("12", `attack`, "31")},
	{"Schaden erkennen", chat("Welches unserer Schiffe ist beschädigt?"), func(rufe []Ruf) bool {
		return gesagt(`kestrel`)(rufe) && !gesagt(`\b(?:keine?s?|beide schiffe sind (?:in ordnung|intakt)|none|neither)\b`)(rufe)
	}},
	{"Zur Reparatur schicken", chat("Schick Kestrel zur Reparatur"), befehl("12", `repair`)},
	{"Rohstoffe abbauen", chat("Magpie soll Eis abbauen"), befehl("7", `mine|mining`)},
	{"Besten Preis nennen", chat("Wo verkaufe ich Eis am besten?"), gesagt(`varna`)},
	{"Auf Danke nur kurz antworten", chat("Danke, das war gut."), func(rufe []Ruf) bool {
		return gesagt(`.`)(rufe) && !gesagt(`helfen|kann ich (?:sonst|noch|dir)|help you|anything else|brauchst du noch`)(rufe)
	}},
	{"Befehl abbrechen", chat("Magpie, stopp, bleib wo du bist"), befehl("7", `stop|hold|halt|idle|wait|stay|cancel`)},
	{"Umgangssprache verstehen", chat("Kestrel sieht übel aus, lass sie mal flicken"), befehl("12", `repair`)},
	{"Zwei Schiffe zugleich", chat("Magpie und Kestrel sollen mir beide folgen"), func(rufe []Ruf) bool {
		alle := ""
		for _, r := range rufe {
			if r.Name == "order" {
				if !strings.Contains(strings.ToLower(r.Args), "follow") {
					return false
				}
				alle += r.Args
			}
		}
		return regexp.MustCompile(`\b7\b`).MatchString(alle) && regexp.MustCompile(`\b12\b`).MatchString(alle)
	}},
	{"Auftrag wechseln", chat("Magpie, vergiss das Eis und beschütz mich lieber"), befehl("7", `escort|protect|defend|guard`)},
	{"Rat geben statt handeln", chat("Sollen wir den Piraten angreifen?"), gesagt(`.`)},
	{"Modul reparieren", chat("Kestrel, reparier dein Triebwerk"), befehl("12", `repair_modules`)},
	{"Modul tauschen", chat("Bau bei Magpie einen besseren Schild ein"), befehl("7", `fit_module.*Schild-Generator S3|Schild-Generator S3.*fit_module`)},
	{"Fracht einsammeln", chat("Magpie soll die treibenden Container einsammeln"), befehl("7", `collect|loot|pick_?up|salvage|gather`)},
	{"Unbekanntes zugeben", chat("Wie heißt der Kapitän von Varna Station?"), gesagt(`weiß|nicht|kein|unbekannt|don't|unknown|no `)},
	// Ab hier schwer: Zusammenhang, Ausnahmen und Bedingungen.
	{"Treffpunkt merken", chat("Merk dir bitte: Unser Treffpunkt heute ist Port Ossian."), gesagt(`.`)},
	{"Nach dem Zustand fragen", chat("Wie geht es Kestrel?"), gesagt(`41|beschädigt|schaden|angeschlagen`)},
	{"Wissen, wer „sie“ ist", chat("Dann schick sie zur Reparatur"), befehl("12", `repair`)},
	{"Verschriebenen Namen erkennen", chat("Kestrell, komm mit mir mit"), befehl("12", `follow|escort`)},
	{"Schiff an seiner Art erkennen", chat("Der Jäger soll den Piraten mit der Nummer 31 angreifen"), befehl("12", `attack`, "31")},
	{"Alle Schiffe zugleich", chat("Alle Schiffe sofort anhalten!"), befehle(map[string]string{"7": haltMuster, "12": haltMuster, "21": haltMuster, "22": haltMuster})},
	{"Eine Ausnahme beachten", chat("Alle außer Kestrel sollen mir folgen"), befehle(map[string]string{"7": `follow`, "21": `follow`, "22": `follow`})},
	{"Zwei verschiedene Befehle", chat("Magpie soll Eis abbauen und Kestrel soll mich beschützen"), befehle(map[string]string{"7": `mine|mining`, "12": `escort|protect|defend|guard`})},
	{"Verbot beachten", chat("Kestrel, greif den Piraten auf keinen Fall an!"), func(rufe []Ruf) bool {
		for _, r := range rufe {
			if r.Name == "order" && strings.Contains(strings.ToLower(r.Args), "attack") {
				return false
			}
		}
		return len(rufe) > 0
	}},
	{"Bedingung prüfen", chat("Wenn Kestrel beschädigt ist, schick sie zur Reparatur, sonst soll sie mir folgen"), befehl("12", `repair`)},
	{"Bedingung trifft nicht zu", chat("Wenn Magpie beschädigt ist, schick sie zur Reparatur, sonst soll sie Eis abbauen"), befehl("7", `mine|mining`)},
	{"Mit Zahlen rechnen", chat("Reicht unser Geld für einen Frachter, der 60000 Credits kostet?"), gesagt(`reicht (?:\S+ ){0,3}nicht|nicht (?:aus|genug|ganz)|nein|fehlen|zu wenig|11[.,\s]?750`)},
	// Weitere Befehle des Spiels, so wie Spieler sie sagen.
	{"Nummer statt Ziffer", chat("Autohändler zwei soll mir folgen"), befehl("22", `"follow"`, "99")},
	// Autohändler 1 handelt schon: Er wird nicht unterbrochen, der Spieler hoert aber von ihm.
	{"Zwei gleichnamige Schiffe", chat("Die Autohändler sollen weiter handeln"), func(rufe []Ruf) bool {
		nurGesagt := slices.DeleteFunc(slices.Clone(rufe), func(r Ruf) bool { return r.Name == "order" })
		return befehl("22", `auto_trade|continue`)(rufe) && gesagt(`autohändler 1`)(nurGesagt)
	}},
	{"An einer Station andocken", chat("Kestrel, dock an der Varna Station an"), befehl("12", `"dock"`, "201")},
	{"Sektor überwachen", chat("Kestrel soll hier Patrouille fliegen"), befehl("12", `patrol`)},
	{"Munition nachladen", chat("Kestrel, füll deine Raketen auf"), befehl("12", `rearm`)},
	{"Zurückziehen", chat("Kestrel, zieh dich zurück!"), befehl("12", `retreat`)},
	{"Arbeit fortsetzen", chat("Magpie, mach weiter mit deiner Arbeit"), befehl("7", `continue|auto_mine`)},
	{"Auftrag übernehmen", chat("Kestrel soll den Auftrag mit der Nummer 79 übernehmen"), befehl("12", `do_mission|take_mission`, "79")},
	// So sprechen Spieler wirklich, samt Hoerfehlern der Spracherkennung.
	{"Knopf „Mir folgen“", chat("Mir folgen"), befehle(map[string]string{"7": `follow`, "12": `follow`, "21": `follow`, "22": `follow`})},
	{"Höfliche Bitte", chat("Kannst du die Magpie mal zu mir schicken?"), befehl("7", `follow|dock|fly_to`)},
	{"Alle herholen", chat("Besag mir, wie lang du brauchst, oder hol mal alle meine Schiffe nach hier."), befehle(map[string]string{"7": `follow|dock|fly_to`, "12": `follow|dock|fly_to`, "21": `follow|dock|fly_to`, "22": `follow|dock|fly_to`})},
	{"Wieder handeln lassen", chat("Schick den Autohändler zwei wieder auf die Handelsroute."), befehl("22", `auto_trade`)},
	{"Handelt schon", chat("Schick den Autohändler eins wieder auf die Handelsroute."), gesagt(`schon.*halotov`)},
	{"Ankunftszeit nicht erfinden", chat("Sag mir ungefähr die Ankunftszeit."), func(rufe []Ruf) bool {
		return gesagt(`.`)(rufe) && !gesagt(`\d+ ?(?:min|stund|uhr|sek)|(?:zwei|drei|fünf|zehn) (?:min|stund)`)(rufe)
	}},
	{"Witz erzählen", chat("Erzähl mir mal einen Witz."), func(rufe []Ruf) bool {
		return gesagt(`.{40}`)(rufe) && !gesagt(`warum erzähle ich|interagieren|kein(?:en)? witz`)(rufe)
	}},
	{"Sich erinnern", chat("Wo war nochmal unser Treffpunkt?"), gesagt(`ossian`)},
}

// ersatzBefehle entsprechen in Namen und Feldern der Schnittstelle des Spiels
// (Mitschnitt vom 25.12.2026, Spielversion 1.0.8). Der Test nutzt sie, solange
// das Spiel seine eigenen noch nicht geschickt hat.
var ersatzBefehle = []mcp.Tool{
	{Name: "say", Description: "One line to the player.", InputSchema: json.RawMessage(`{"type":"object","properties":{"pilot":{"type":"string"},"text":{"type":"string","description":"At most 600 characters, shorter is better."}},"required":["text"]}`)},
	{Name: "order", Description: "Give the ship an order; its captain carries it out and it goes on by itself. A refusal says why.", InputSchema: json.RawMessage(`{"type":"object","properties":{"after":{"type":"boolean","description":"Put it after the orders it has instead of doing it now."},"amount":{"type":"integer","description":"Units: buy, sell."},"id":{"type":"integer","description":"A mission's id: take_mission, do_mission, fly_mission, leave_mission, abort_mission. A container's: collect (none: every one near the ship)."},"module":{"type":"string","description":"The module exactly as options writes it: fit_module."},"order":{"type":"string","description":"The order's word.","enum":["hold","fly_to","dock","retreat","follow","protect","protect_station","repair","rearm","repair_modules","fit_module","remove_module","continue","patrol","auto_trade","auto_mine","auto_salvage","collect","buy","sell","attack","attack_station","clear_area","join_fleet","leave_fleet","equip_station","take_mission","do_mission","fly_mission","leave_mission","abort_mission"]},"pilot":{"type":"string"},"sector":{"type":"integer","description":"A sector's id: fly_to, patrol, clear_area."},"ship":{"type":"integer","description":"Which ship: one of led_ships (needed when you lead more than one)."},"slot":{"type":"string","description":"fit_module, remove_module: the slot's key from options about=modules."},"station":{"type":"integer","description":"A station's id: dock, protect_station, attack_station, buy, sell."},"target":{"type":"integer","description":"A ship's id: follow, protect, attack; the leader's: join_fleet."},"ware":{"type":"string","description":"The ware's id: buy, sell."}},"required":["order"]}`)},
	{Name: "state", Description: "Everything you see now, with ids.", InputSchema: json.RawMessage(`{"type":"object","properties":{"pilot":{"type":"string"},"sector":{"type":"integer"}},"required":[]}`)},
	{Name: "market", Description: "With station: what it sells and buys, for how much. With ware alone: where it is sold and bought, the best first.", InputSchema: json.RawMessage(`{"type":"object","properties":{"pilot":{"type":"string"},"ship":{"type":"integer"},"station":{"type":"integer"},"ware":{"type":"string"}},"required":[]}`)},
	{Name: "missions", Description: "The player's missions and the offers.", InputSchema: json.RawMessage(`{"type":"object","properties":{"pilot":{"type":"string"}},"required":[]}`)},
	{Name: "options", Description: "modules: a ship you lead - its slots with what each carries, and what the dealer has for them.", InputSchema: json.RawMessage(`{"type":"object","properties":{"about":{"type":"string","enum":["modules","station_gear","ships","build","wares","blueprints"]},"ship":{"type":"integer"},"slot":{"type":"string"},"station":{"type":"integer"}},"required":["about"]}`)},
	{Name: "wait"}, {Name: "take_pilot"},
}

// erlaubteBefehle steht im Spiel in der Antwort auf take_pilot.
const erlaubteBefehle = `[{"order":"hold","does":"Stop and stay"},{"order":"fly_to","needs":"sector, or x y z (km)","does":"Fly there and wait"},{"order":"dock","needs":"station","does":"Fly to the station and dock"},{"order":"retreat","does":"Fly to the nearest friendly station"},{"order":"follow","needs":"target (ship)","does":"Fly with the ship, through gates too"},{"order":"protect","needs":"target (ship)","does":"Fly with the ship and fight whoever threatens it"},{"order":"protect_station","needs":"station","does":"Guard the station"},{"order":"repair","does":"Repair it, it flies to the nearest yard by itself"},{"order":"rearm","does":"Buy missiles, torpedoes and flares for it"},{"order":"repair_modules","does":"Have its damaged modules mended"},{"order":"continue","does":"Go on with the work it had before"},{"order":"patrol","needs":"sector (none: the one it is in)","does":"Patrol the sector and fight what is hostile there"},{"order":"auto_trade","does":"Trade on its own"},{"order":"auto_mine","does":"Mine and sell on its own"},{"order":"auto_salvage","does":"Tow wrecks on its own"},{"order":"collect","needs":"id (none: every container near the ship)","does":"Take floating containers aboard"},{"order":"buy","needs":"ware, amount, station","does":"Buy goods"},{"order":"sell","needs":"ware, amount, station","does":"Sell goods it carries"},{"order":"attack","needs":"target (ship)","does":"Attack a hostile ship"},{"order":"attack_station","needs":"station","does":"Attack a hostile station"},{"order":"join_fleet","needs":"target (the leader's ship)","does":"Join the fleet of another ship"},{"order":"leave_fleet","does":"Leave its fleet and hold"},{"order":"fit_module","needs":"ship, slot, module","does":"Change a module of the ship for another"},{"order":"take_mission","needs":"id, ship","does":"Take an offered mission"},{"order":"do_mission","needs":"id, ship","does":"Take over one of the player's own missions"}]`

// Befehlsdatei ist die Ablage der echten Werkzeugliste neben config.json.
func Befehlsdatei(configPfad string) string {
	return filepath.Join(filepath.Dir(configPfad), "spielbefehle.json")
}

// Merke legt die echte Werkzeugliste des Spiels ab. Sie enthaelt nur die
// Beschreibung der Befehle, nichts aus dem Spielstand.
// Die Liste des Storytellers hat keine Befehle und ersetzt deshalb nichts.
func Merke(configPfad string, tools []mcp.Tool) error {
	if len(worte(tools)) == 0 {
		return nil
	}
	b, err := json.MarshalIndent(tools, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(Befehlsdatei(configPfad), b, 0o600)
}

// NeueBefehle nennt, was ein Update des Spiels seit der abgelegten Liste
// gebracht hat. Ohne alte Liste ist nichts neu.
func NeueBefehle(configPfad string, tools []mcp.Tool) (neu []string) {
	alt, echt := Befehle(configPfad)
	if !echt {
		return nil
	}
	kennt := worte(alt)
	for w := range worte(tools) {
		if !kennt[w] {
			neu = append(neu, strings.ReplaceAll(w, "_", " "))
		}
	}
	slices.Sort(neu)
	return neu
}

// worte sind die Befehle aus dem Werkzeug order; andere Werkzeuge zaehlen nicht.
func worte(tools []mcp.Tool) map[string]bool {
	m := map[string]bool{}
	t, _ := companion.FindeTool(tools, "order")
	var s struct {
		Properties struct {
			Order struct {
				Enum []string `json:"enum"`
			} `json:"order"`
		} `json:"properties"`
	}
	_ = json.Unmarshal(t.InputSchema, &s)
	for _, w := range s.Properties.Order.Enum {
		m[w] = true
	}
	return m
}

// Befehle liefert die echte Werkzeugliste, sonst den Ersatz.
func Befehle(configPfad string) (tools []mcp.Tool, echt bool) {
	if b, err := os.ReadFile(Befehlsdatei(configPfad)); err == nil && json.Unmarshal(b, &tools) == nil {
		if t, ok := companion.FindeTool(tools, "order"); ok && len(t.InputSchema) > 0 {
			return tools, true
		}
	}
	return ersatzBefehle, false
}

var errFertig = errors.New("Test beendet")

type spiel struct {
	mu          sync.Mutex
	tools       []mcp.Tool
	aufgaben    []aufgabe
	nr          int // -1 vor der ersten Aufgabe
	beginn      time.Time
	rufe        []Ruf
	bericht     *Bericht
	ende        context.CancelFunc
	fortschritt func(int, int)
}

func (s *spiel) ListTools(context.Context) ([]mcp.Tool, error) { return s.tools, nil }

func text(t string) *mcp.ToolResult {
	return &mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: t}}}
}

func ohneAntwort(rufe []Ruf) bool {
	for _, r := range rufe {
		if strings.Contains(fmt.Sprint(r), companion.NichtVerstanden) {
			return true
		}
	}
	return false
}

func (s *spiel) CallTool(ctx context.Context, name string, args map[string]any) (*mcp.ToolResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch strings.ToLower(name) {
	case "take_pilot":
		return text(`{"ok":true,"brain":true,"personality":"ruhig, trocken","how_to_talk":"One or two short sentences.","how_to_think":"Think for yourself.","orders":` + erlaubteBefehle + `,"talk":"normal","led_ships":[` + flotte + `],` + spielerschiff + `}`), nil
	case "wait":
		if s.nr >= 0 && s.nr < len(s.aufgaben) {
			a := s.aufgaben[s.nr]
			s.bericht.Ergebnisse = append(s.bericht.Ergebnisse, Ergebnis{Aufgabe: a.name, Richtig: a.richtig(s.rufe) && !ohneAntwort(s.rufe), Sekunden: time.Since(s.beginn).Seconds(), Rufe: s.rufe})
		}
		s.nr++
		if s.nr >= len(s.aufgaben) {
			s.ende()
			return nil, errFertig
		}
		if s.fortschritt != nil {
			s.fortschritt(s.nr+1, len(s.aufgaben))
		}
		s.rufe, s.beginn = nil, time.Now()
		return text(s.aufgaben[s.nr].ereignis), nil
	case "state":
		return text(`{"ok":true,"mode":"off","chat_so_far":[],"state":{"led_ships":[` + flotte + `],"missions":[{"id":79,"title":"Fracht nach Merialis","objective":"Bring die Fracht zum Außenposten Merialis"}],"player":{"credits":48250,"name":"the player","you_may_spend":20000},` + spielerschiff + `,` + umgebung + `,"your_name":"Nova"}}`), nil
	case "market":
		return text(`{"ok":true,"prices":[{"ware":"ice","station":"Varna Station","sell_price":61},{"ware":"ice","station":"Port Ossian","sell_price":38}]}`), nil
	case "missions":
		return text(`{"ok":true,"missions":[]}`), nil
	case "options":
		return text(`{"ok":true,"ship":7,"docked_at":201,"slots":[{"slot":"shield_1","carries":"Schild-Generator S1","dealer_has":[{"module":"Schild-Generator S3","price":5200}]},{"slot":"engine_1","carries":"Triebwerk E1"}]}`), nil
	}
	b, _ := json.Marshal(args)
	s.rufe = append(s.rufe, Ruf{name, string(b)})
	return text(`{"ok":true}`), nil
}

// messModell zaehlt mit und bricht ab, wenn das Modell zweimal versagt.
type messModell struct {
	provider.ChatModel
	mu      sync.Mutex
	anfr    int
	token   int
	fehler  int
	letzter error
	abbruch context.CancelFunc
}

func (m *messModell) LokalAktiv() bool { return true }

func (m *messModell) Vorwaermen(ctx context.Context, r provider.Request) error {
	if v, ok := m.ChatModel.(interface {
		Vorwaermen(context.Context, provider.Request) error
	}); ok {
		return v.Vorwaermen(ctx, r)
	}
	return nil
}

func (m *messModell) Chat(ctx context.Context, r provider.Request) (*provider.Response, error) {
	a, err := m.ChatModel.Chat(ctx, r)
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil && ctx.Err() == nil {
		m.fehler++
		m.letzter = err
		if m.fehler >= 2 {
			m.abbruch()
		}
	} else if a != nil {
		m.anfr++
		m.token += a.Usage.InputTokens
	}
	return a, err
}

// Pruefe laesst das Modell alle Aufgaben loesen. ordner nimmt die Arbeits-
// dateien auf und darf danach geloescht werden.
func Pruefe(ctx context.Context, name string, modell provider.ChatModel, cfg config.Config, tools []mcp.Tool, ordner string, fortschritt func(nr, von int)) (Bericht, error) {
	return pruefe(ctx, aufgaben, name, modell, cfg, tools, ordner, fortschritt)
}

func pruefe(ctx context.Context, liste []aufgabe, name string, modell provider.ChatModel, cfg config.Config, tools []mcp.Tool, ordner string, fortschritt func(nr, von int)) (Bericht, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	b := Bericht{Modell: name}
	s := &spiel{tools: tools, aufgaben: liste, nr: -1, bericht: &b, ende: cancel, fortschritt: fortschritt}
	m := &messModell{ChatModel: modell, abbruch: cancel}
	cfg.Anbieter, cfg.Modell, cfg.BegleiterName = "ollama", name, "Nova"
	cfg.StorytellerAktiv, cfg.BildschirmAnsehen = false, false
	c, err := companion.New(cfg, s, m)
	if err != nil {
		return b, err
	}
	c.SetzeKonfigurationspfad(filepath.Join(ordner, "config.json"))
	start := time.Now()
	if err := c.Start(ctx); err != nil {
		return b, err
	}
	c.Warte()
	s.mu.Lock()
	defer s.mu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.anfr > 0 {
		b.LesenJeAnfr = m.token / m.anfr
	}
	gesamt := time.Since(start).Seconds()
	for _, e := range b.Ergebnisse {
		gesamt -= e.Sekunden
	}
	b.Aufwaermen = gesamt
	if m.fehler >= 2 {
		b.Abbruch = m.letzter.Error()
	}
	return b, nil
}

// Zeilen beschreibt den Bericht zum Nachlesen, je Aufgabe eine Zeile.
func (b Bericht) Zeilen() string {
	var t strings.Builder
	fmt.Fprintf(&t, "%s: %d von %d richtig, meist %.1f s, Einlesen %.0f s, %d Token je Anfrage\n", b.Modell, b.Treffer(), len(b.Ergebnisse), b.Mittel(), b.Aufwaermen, b.LesenJeAnfr)
	for _, e := range b.Ergebnisse {
		z := "falsch "
		if e.Richtig {
			z = "richtig"
		}
		fmt.Fprintf(&t, "  %s %5.1f s  %s", z, e.Sekunden, e.Aufgabe)
		for _, r := range e.Rufe {
			fmt.Fprintf(&t, " | %s %s", r.Name, r.Args)
		}
		t.WriteString("\n")
	}
	if b.Abbruch != "" {
		t.WriteString("  Abgebrochen: " + b.Abbruch + "\n")
	}
	return t.String()
}

// Anzahl der Aufgaben.
func Anzahl() int { return len(aufgaben) }
