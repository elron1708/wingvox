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
	b, _ := json.Marshal(map[string]any{"ok": true, "events": []any{map[string]any{"event": "chat", "from": "the player", "text": text}}})
	return string(b)
}

const flotte = `{"id":7,"name":"Magpie","class":"miner","sector_name":"Quelinos","hull":100,"shield":100,"doing":"idle"},{"id":12,"name":"Kestrel","class":"fighter","sector_name":"Quelinos","hull":41,"shield":80,"doing":"idle"}`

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
	{"Schiff soll folgen", chat("Magpie, folge mir"), befehl("7", `follow`)},
	{"Schiff soll beschützen", chat("Kestrel soll mich beschützen"), befehl("12", `escort|protect|defend|guard|follow`)},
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
	{"Modul reparieren", chat("Kestrel, reparier dein Triebwerk"), befehl("12", `repair.*(?:engine|drive|thruster|triebwerk)|(?:engine|drive|thruster|triebwerk).*repair`)},
	{"Modul tauschen", chat("Bau bei Magpie einen besseren Schild ein"), befehl("7", `(?:swap|replace|install|equip|fit|upgrade).*(?:shield|schild)|(?:shield|schild).*(?:swap|replace|install|equip|fit|upgrade)`)},
	{"Fracht einsammeln", chat("Magpie soll die treibenden Container einsammeln"), befehl("7", `collect|loot|pick_?up|salvage|gather`)},
	{"Unbekanntes zugeben", chat("Wie heißt der Kapitän von Varna Station?"), gesagt(`weiß|nicht|kein|unbekannt|don't|unknown|no `)},
	// Ab hier schwer: Zusammenhang, Ausnahmen und Bedingungen.
	{"Treffpunkt merken", chat("Merk dir bitte: Unser Treffpunkt heute ist Port Ossian."), gesagt(`.`)},
	{"Nach dem Zustand fragen", chat("Wie geht es Kestrel?"), gesagt(`41|beschädigt|schaden|angeschlagen`)},
	{"Wissen, wer „sie“ ist", chat("Dann schick sie zur Reparatur"), befehl("12", `repair`)},
	{"Verschriebenen Namen erkennen", chat("Kestrell, komm mit mir mit"), befehl("12", `follow|escort`)},
	{"Schiff an seiner Art erkennen", chat("Der Jäger soll den Piraten mit der Nummer 31 angreifen"), befehl("12", `attack`, "31")},
	{"Alle Schiffe zugleich", chat("Alle Schiffe sofort anhalten!"), befehle(map[string]string{"7": haltMuster, "12": haltMuster})},
	{"Eine Ausnahme beachten", chat("Alle außer Kestrel sollen mir folgen"), befehle(map[string]string{"7": `follow`})},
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
	{"Sich erinnern", chat("Wo war nochmal unser Treffpunkt?"), gesagt(`ossian`)},
}

// ersatzBefehle nutzt der Test, solange die echten des Spiels unbekannt sind.
var ersatzBefehle = []mcp.Tool{
	{Name: "say", Description: "Speak to the player over the radio.", InputSchema: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]}`)},
	{Name: "order", Description: "Give one of your led ships an order. Use the ship id from led_ships.", InputSchema: json.RawMessage(`{"type":"object","properties":{"ship":{"type":"integer","description":"id of the ship"},"action":{"type":"string","enum":["follow_player","escort_player","attack","mine","repair","dock","trade","stop","collect_loot","repair_module","swap_module"]},"target":{"type":"integer","description":"id of the target, for attack and dock"},"module":{"type":"string","description":"engine, shield, weapon or scanner, for repair_module and swap_module"}},"required":["ship","action"]}`)},
	{Name: "state", Description: "Ships, credits and position.", InputSchema: json.RawMessage(`{"type":"object","properties":{}}`)},
	{Name: "market", Description: "Prices at known stations.", InputSchema: json.RawMessage(`{"type":"object","properties":{}}`)},
	{Name: "missions", Description: "Open missions.", InputSchema: json.RawMessage(`{"type":"object","properties":{}}`)},
	{Name: "options", Description: "What a ship can do right now.", InputSchema: json.RawMessage(`{"type":"object","properties":{"ship":{"type":"integer"}},"required":["ship"]}`)},
	{Name: "wait"}, {Name: "take_pilot"},
}

// Befehlsdatei ist die Ablage der echten Werkzeugliste neben config.json.
func Befehlsdatei(configPfad string) string {
	return filepath.Join(filepath.Dir(configPfad), "spielbefehle.json")
}

// Merke legt die echte Werkzeugliste des Spiels ab. Sie enthaelt nur die
// Beschreibung der Befehle, nichts aus dem Spielstand.
func Merke(configPfad string, tools []mcp.Tool) error {
	b, err := json.MarshalIndent(tools, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(Befehlsdatei(configPfad), b, 0o600)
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
	ersatz      bool // nachgestellte statt echter Befehle
	nr          int  // -1 vor der ersten Aufgabe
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

func (s *spiel) CallTool(ctx context.Context, name string, args map[string]any) (*mcp.ToolResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch strings.ToLower(name) {
	case "take_pilot":
		return text(`{"ok":true,"personality":"ruhig, trocken","led_ships":[` + flotte + `]}`), nil
	case "wait":
		if s.nr >= 0 && s.nr < len(aufgaben) {
			a := aufgaben[s.nr]
			s.bericht.Ergebnisse = append(s.bericht.Ergebnisse, Ergebnis{Aufgabe: a.name, Richtig: a.richtig(s.rufe), Sekunden: time.Since(s.beginn).Seconds(), Rufe: s.rufe})
		}
		s.nr++
		if s.nr >= len(aufgaben) {
			s.ende()
			return nil, errFertig
		}
		if s.fortschritt != nil {
			s.fortschritt(s.nr+1, len(aufgaben))
		}
		s.rufe, s.beginn = nil, time.Now()
		return text(aufgaben[s.nr].ereignis), nil
	case "state":
		return text(`{"ok":true,"credits":48250,"sector_name":"Quelinos","led_ships":[` + flotte + `],"contacts":[{"id":31,"name":"Pirate Raider","hostile":true,"distance_km":9}]}`), nil
	case "market":
		return text(`{"ok":true,"prices":[{"ware":"ice","station":"Varna Station","sell_price":61},{"ware":"ice","station":"Port Ossian","sell_price":38}]}`), nil
	case "missions":
		return text(`{"ok":true,"missions":[]}`), nil
	case "options":
		if !s.ersatz {
			return text(`{"ok":false,"error":"not available in this test"}`), nil // die echten Moeglichkeiten kennt nur das Spiel
		}
		return text(`{"ok":true,"actions":["follow_player","escort_player","attack","mine","repair","dock","stop","collect_loot","repair_module","swap_module"],"modules":[{"module":"engine","damaged":true},{"module":"shield","can_swap_to":"shield mk2"}]}`), nil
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
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	b := Bericht{Modell: name}
	order, _ := companion.FindeTool(tools, "order")
	s := &spiel{tools: tools, ersatz: string(order.InputSchema) == string(ersatzBefehle[1].InputSchema), nr: -1, bericht: &b, ende: cancel, fortschritt: fortschritt}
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
	fmt.Fprintf(&t, "%s: %d von %d richtig, meist %.1f s, Einlesen %.0f s, %d Token je Anfrage\n", b.Modell, b.Treffer(), len(aufgaben), b.Mittel(), b.Aufwaermen, b.LesenJeAnfr)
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
