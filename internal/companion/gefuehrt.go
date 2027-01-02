package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// Gefuehrter Betrieb fuer lokale Modelle. Ein lokales Modell bekommt dieselben
// Werkzeuge, dieselben Ereignisse und dieselbe Rolle wie ein Cloud-Modell. Was
// grosse Modelle von selbst tun, uebernimmt hier das Programm: vorher
// nachsehen, sich die Lage merken, Eingaben pruefen und darauf achten, dass
// auf eine Zusage auch der Befehl folgt.

// istLokal meldet, ob gerade ein Modell auf dem eigenen PC antwortet (auch
// nach dem automatischen Wechsel am Tageslimit).
func (c *Controller) istLokal() bool {
	if c.funk.dran || strings.EqualFold(strings.TrimSpace(c.cfg.Anbieter), "ollama") {
		return true
	}
	l, ok := c.model.(interface{ LokalAktiv() bool })
	return ok && l.LokalAktiv()
}

// ---------- Bordbuch: das Gedaechtnis ausserhalb des Verlaufs ----------

type bordbuch struct {
	ceo      bool                      // fuehrt die Fraktion des Spielers
	fraktion map[string]any            // was das Spiel ueber sie meldet
	arbeit   map[string]string         // je Schiff die letzte selbststaendige Arbeit
	schiffe  map[string]map[string]any // Kennung -> wichtige Felder
	befehle  []string                  // zuletzt gegebene Befehle
	notizen  []string                  // was sich die Crew merken soll
	geld     float64
	feinde   float64           // Feinde beim Spieler, zuletzt gemeldet
	spieler  map[string]any    // Schiff, in dem der Spieler sitzt
	budget   float64           // was der Begleiter ausgeben darf
	waren    map[string]string // Schluessel -> Name in der Sprache des Spielers
	kollegen []kollege         // andere Begleiter laut Lage des Spiels
	gegend   []gegend          // Sektoren, in denen der Spieler und seine Schiffe sind, siehe lagebild.go
	anzahl   int               // so viele Schiffe fuehrt er laut Spiel
}

// lerne merkt sich die eigenen Schiffe aus jeder Antwort des Spiels, egal an
// welcher Stelle led_ships steht (Uebernahme, Lagebericht oder Ereignis).
func (b *bordbuch) lerne(raw string) {
	var doc any
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) == nil {
		b.suche(doc)
	}
}

func (b *bordbuch) suche(v any) {
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			b.suche(e)
		}
	case map[string]any:
		if g, ok := x["credits"].(float64); ok {
			b.geld = g
		}
		if d, ok := x["you_may_spend"].(float64); ok {
			b.budget = d
		}
		if n, ok := x["ships_you_lead"].(float64); ok {
			b.anzahl = int(n)
		}
		for _, s := range alsListe(x["taken_back"]) {
			if m, ok := s.(map[string]any); ok {
				b.schiffWeg(m["ship"])
			}
		}
		b.fraktionMerken(x)
		if liste, ok := x["places"].([]any); ok {
			b.gegendMerken(liste)
		}
		if liste, ok := x["other_companions"].([]any); ok {
			b.kollegenMerken(liste)
		}
		for k, e := range x {
			if m, ok := e.(map[string]any); ok && (k == "player_ship" || k == "player" && m["ship"] != nil) {
				b.merkeSpieler(m)
			}
			if liste, ok := e.([]any); ok && (k == "led_ships" || k == "your_ships") {
				b.schiffeMerken(liste)
				continue
			}
			b.suche(e)
		}
	}
}

// merkeSpieler: „Folge mir“ braucht die Kennung des Schiffs, das der Spieler fliegt.
var reAngedockt = regexp.MustCompile(`(?i)angedockt|docked`)

func (b *bordbuch) merkeSpieler(m map[string]any) {
	s := map[string]any{"id": m["id"], "name": m["name"], "sector": m["sector"], "sector_name": m["sector_name"], "docked_at": m["docked_at"], "hull": m["hull"],
		"class": m["class"], "doing": m["doing"], "shield": m["shield"], "armor": m["armor"], "missiles": m["missiles"], "cargo": m["cargo"], "x": m["x"], "y": m["y"], "z": m["z"]}
	if n, ok := m["hostile_ships_near"].(float64); ok {
		b.feinde = n
	}
	if m["ship"] != nil { // Fassung aus „situation“
		s["id"], s["name"] = m["ship"], m["ship_name"]
	}
	if s["docked_at"] == nil && b.spieler != nil && reAngedockt.MatchString(textFeld(m, "doing")) {
		s["docked_at"] = b.spieler["docked_at"] // diese Fassung nennt die Station nur im Klartext
	}
	if s["id"] != nil {
		b.spieler = s
	}
}

// spielerText nennt den Ausgaberahmen nur, wenn der Spieler etwas will.
// Ungefragt verkauft ihn ein kleines Modell sonst als Kontostand.
func (b *bordbuch) spielerText(sprache string, gefragt bool) string {
	if b.spieler == nil {
		return ""
	}
	text := fmt.Sprintf("Schiff des Spielers: %v, id %v, Sektor %v (id %v), Hülle %v %%", b.spieler["name"], b.spieler["id"], b.spieler["sector_name"], b.spieler["sector"], b.spieler["hull"])
	if b.spieler["docked_at"] != nil {
		text += fmt.Sprintf(", angedockt an Station %v", b.spieler["docked_at"])
	}
	if b.geld > 0 {
		text += fmt.Sprintf(". Kontostand des Spielers: %.0f Credits", b.geld)
	}
	if b.budget > 0 && gefragt {
		text += fmt.Sprintf(". Dein Ausgaberahmen für Befehle (nicht der Kontostand): %.0f Credits", b.budget)
	}
	if sprache == "en" {
		text = strings.NewReplacer("Schiff des Spielers:", "The player's ship:", "Sektor", "sector", "Hülle", "hull", "angedockt an Station", "docked at station", "Dein Ausgaberahmen für Befehle (nicht der Kontostand)", "Your spending limit for orders (not the account balance)", "Kontostand des Spielers", "The player's account balance").Replace(text)
	}
	return text
}

func (b *bordbuch) schiffWeg(id any) {
	maps.DeleteFunc(b.schiffe, func(_ string, s map[string]any) bool { return fmt.Sprint(s["id"]) == fmt.Sprint(id) })
}

func (b *bordbuch) schiffeMerken(ships []any) {
	if b.anzahl > 0 && len(ships) >= b.anzahl {
		// Die Liste ist vollstaendig: Was fehlt, fuehrt jetzt ein anderer.
		b.schiffe = nil
	}
	for _, s := range ships {
		m, ok := s.(map[string]any)
		if !ok {
			continue
		}
		if b.schiffe == nil {
			b.schiffe = map[string]map[string]any{}
		}
		kurz := map[string]any{}
		for _, k := range []string{"id", "name", "class", "sector", "sector_name", "docked_at", "doing", "order", "hull", "shield", "cargo", "cargo_free_m3", "stopped"} {
			if v, ok := m[k]; ok && feldGesetzt(v) {
				kurz[k] = v
			}
		}
		if n, ok := m["missiles"].(float64); ok {
			kurz["missiles"] = n // auch 0 ist eine Auskunft
		}
		b.lerneWaren(textFeld(m, "doing"), m["cargo"])
		if a := arbeitAus(textFeld(m, "order")); a != "" && m["id"] != nil {
			if b.arbeit == nil {
				b.arbeit = map[string]string{}
			}
			b.arbeit[fmt.Sprint(m["id"])] = a
		}
		// Aus „hull 41“ allein schliessen kleine Modelle nicht auf einen Schaden.
		if h, ok := m["hull"].(float64); ok && h > 1 && h < 100 {
			kurz["zustand"] = fmt.Sprintf("beschädigt, nur noch %.0f %% Hülle", h)
		}
		if m["id"] != nil && textFeld(m, "name") != "" {
			b.schiffWeg(m["id"]) // der Spieler kann es umbenannt haben
		}
		b.schiffe[fmt.Sprint(m["id"], "|", m["name"])] = kurz
	}
}

func (b *bordbuch) befehl(args map[string]any, jetzt time.Time) {
	daten, err := json.Marshal(args)
	if err != nil {
		return
	}
	b.befehle = append(b.befehle, jetzt.Format("15:04")+" "+KuerzeText(string(daten), 140))
	if len(b.befehle) > 5 {
		b.befehle = b.befehle[len(b.befehle)-5:]
	}
}

var reZustand = regexp.MustCompile(`"zustand":"beschädigt, nur noch (\d+) % Hülle"`)

func (b *bordbuch) text(sprache string, gefragt bool) string {
	if len(b.schiffe) == 0 && len(b.befehle) == 0 && len(b.notizen) == 0 {
		return ""
	}
	titelS, titelB, titelN := "Deine Schiffe: ", "Deine letzten Befehle: ", "Das sollst du dir merken: "
	if sprache == "en" {
		titelS, titelB, titelN = "Your ships: ", "Your latest orders: ", "You were told to remember: "
	}
	var teile []string
	if len(b.schiffe) > 0 {
		schluessel := make([]string, 0, len(b.schiffe))
		for k := range b.schiffe {
			schluessel = append(schluessel, k)
		}
		sort.Strings(schluessel)
		liste := make([]map[string]any, 0, len(schluessel))
		for _, k := range schluessel {
			liste = append(liste, b.schiffe[k])
		}
		if daten, err := json.Marshal(liste); err == nil {
			liste := string(daten)
			if sprache == "en" {
				liste = reZustand.ReplaceAllString(liste, `"zustand":"damaged, only $1 % hull"`)
			}
			teile = append(teile, titelS+KuerzeText(liste, 2400))
		}
	}
	if s := b.spielerText(sprache, gefragt); s != "" {
		teile = append(teile, s)
	}
	if len(b.befehle) > 0 {
		teile = append(teile, titelB+strings.Join(b.befehle, "; "))
	}
	if len(b.notizen) > 0 {
		teile = append(teile, titelN+strings.Join(b.notizen, " / "))
	}
	return strings.Join(teile, "\n")
}

// schiffsID findet die Kennung zu einem Schiffsnamen.
func (b *bordbuch) schiffsID(name string) (any, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "player", "the player", "spieler", "me", "player_ship":
		return b.spieler["id"], b.spieler["id"] != nil
	}
	if n, _ := b.spieler["name"].(string); n != "" && strings.EqualFold(n, strings.TrimSpace(name)) {
		return b.spieler["id"], true
	}
	for _, s := range b.schiffe {
		if n, _ := s["name"].(string); strings.EqualFold(strings.TrimSpace(n), strings.TrimSpace(name)) {
			id, ok := s["id"]
			return id, ok
		}
	}
	return nil, false
}

// ---------- Vorabblick: nachsehen, bevor das Modell antwortet ----------

var vorabThemen = []struct {
	werkzeug string
	muster   *regexp.Regexp
}{
	{"state", regexp.MustCompile(`(?i).`)},
	{"missions", regexp.MustCompile(`(?i)mission|auftr[aä]g|\bjobs?\b|contract|lieferung|delivery`)},
	{"market", regexp.MustCompile(`(?i)preis|kauf|handel|markt|gewinn|price|\bbuy|\bsell|trade|market|profit`)},
}

func (c *Controller) vorabblick(ctx context.Context, tools []mcp.Tool, frage string) string {
	var teile []string
	for _, v := range vorabThemen {
		if c.vorabAus[v.werkzeug] || !v.muster.MatchString(frage) {
			continue
		}
		tool, ok := FindeTool(tools, v.werkzeug)
		if !ok {
			continue
		}
		if schema, ok := leseSchema(tool); ok && len(schema.Required) > 0 {
			continue
		}
		args := map[string]any{}
		if v.werkzeug == "market" {
			if args, ok = c.marktArgumente(tool); !ok {
				continue
			}
		}
		res, err := c.host.CallTool(ctx, tool.Name, args)
		if ctx.Err() != nil {
			return ""
		}
		text := ""
		if err == nil && res != nil && !res.IsError {
			text = strings.TrimSpace(res.Text())
			if _, fehler := mcpFehlerAusText(text); fehler {
				text = ""
			}
		}
		if text == "" {
			if c.vorabAus == nil {
				c.vorabAus = map[string]bool{}
			}
			c.vorabAus[v.werkzeug] = true
			continue
		}
		c.buch.lerne(text)
		if v.werkzeug == "state" {
			if lage := c.lagebild(text, frage); lage != "" {
				if lage = strings.TrimSpace(lage); lage != "" {
					teile = append(teile, lage)
				}
				continue
			}
		}
		if v.werkzeug == "missions" {
			if brett := c.missionsbrett(text); brett != "" {
				teile = append(teile, brett)
				continue
			}
		}
		if v.werkzeug == "state" && !reGefahrFrage.MatchString(frage) {
			text = ohneUmgebung(text)
		}
		teile = append(teile, v.werkzeug+": "+SaubereToolErgebnis(kompaktesJSON(text), 700))
	}
	if len(teile) == 0 {
		return ""
	}
	return "\n" + c.t("Eben nachgesehen:") + "\n" + strings.Join(teile, "\n")
}

// ---------- Eingaben pruefen, bevor sie ins Spiel gehen ----------

type feldSchema struct {
	Type json.RawMessage `json:"type"`
	Enum []any           `json:"enum"`
}

func (f feldSchema) typ() string {
	var s string
	if json.Unmarshal(f.Type, &s) == nil {
		return s
	}
	var l []string
	if json.Unmarshal(f.Type, &l) == nil {
		for _, t := range l {
			if t != "null" {
				return t
			}
		}
	}
	return ""
}

func schlicht(s string) string {
	return strings.NewReplacer("_", "", "-", "", " ", "").Replace(strings.ToLower(strings.TrimSpace(s)))
}

// pruefeArgumente gleicht die Argumente mit dem Schema des Spiels ab: Feldnamen
// und feste Werte in anderer Schreibweise, Zahlen als Text, Schiffsname statt
// Kennung. Bleibt etwas falsch, beschreibt problem genau, was erwartet wird.
func (c *Controller) pruefeArgumente(tool mcp.Tool, args map[string]any) (problem string) {
	schema, ok := leseSchema(tool)
	if !ok || len(schema.Properties) == 0 {
		return ""
	}
	for k, v := range args {
		if _, bekannt := schema.Properties[k]; bekannt {
			continue
		}
		for p := range schema.Properties {
			if _, belegt := args[p]; !belegt && schlicht(p) == schlicht(k) {
				args[p] = v
				delete(args, k)
				break
			}
		}
	}
	var fehler []string
	for name, raw := range schema.Properties {
		v, da := args[name]
		if !da {
			continue
		}
		var f feldSchema
		if json.Unmarshal(raw, &f) != nil {
			continue
		}
		text, istText := v.(string)
		switch f.typ() {
		case "integer", "number":
			if istText {
				if n, err := strconv.ParseFloat(strings.TrimSpace(text), 64); err == nil {
					args[name] = n
				} else if id, ok := c.buch.schiffsID(text); ok {
					args[name] = id
				} else {
					fehler = append(fehler, c.t("%s muss eine Zahl sein", name))
				}
			}
		case "boolean":
			if istText {
				if b, err := strconv.ParseBool(strings.ToLower(strings.TrimSpace(text))); err == nil {
					args[name] = b
				}
			}
		case "string":
			switch x := v.(type) {
			case float64:
				args[name] = strconv.FormatFloat(x, 'f', -1, 64)
			case bool:
				args[name] = strconv.FormatBool(x)
			}
		case "array":
			if _, istListe := v.([]any); !istListe && v != nil {
				args[name] = []any{v}
			}
		}
		if len(f.Enum) > 0 {
			passt := false
			ist := fmt.Sprint(args[name])
			for _, e := range f.Enum {
				if fmt.Sprint(e) == ist {
					passt = true
					break
				}
			}
			for _, e := range f.Enum {
				if !passt && schlicht(fmt.Sprint(e)) == schlicht(ist) {
					args[name], passt = e, true
				}
			}
			if !passt {
				werte := make([]string, 0, len(f.Enum))
				for _, e := range f.Enum {
					werte = append(werte, fmt.Sprint(e))
				}
				fehler = append(fehler, c.t("%s muss einer dieser Werte sein: %s", name, KuerzeText(strings.Join(werte, ", "), 300)))
			}
		}
	}
	for _, r := range schema.Required {
		if v, da := args[r]; !da || v == nil {
			fehler = append(fehler, c.t("%s fehlt", r))
		}
	}
	sort.Strings(fehler)
	return strings.Join(fehler, "; ")
}

// ---------- Zusage und Tat ----------

// reZusage erkennt Saetze, mit denen ein Begleiter eine Handlung ankuendigt.
var reZusage = regexp.MustCompile(`(?i)` + strings.Join([]string{
	`\bich (?:\S+ )?(?:(?:flieg|greif|eskortier|begleit|folg|lad|verkauf|kauf|dock|reparier|schick|send|bau|hol|bring|kehr|übernehm|verteidig|beschütz|nehm)e?|sammle)\b`,
	`\b(?:wird erledigt|wird gemacht|bin unterwegs|bin dran|mach(?:e)? ich|mache mich auf|kurs (?:liegt an|gesetzt|steht)|auf dem weg|zu befehl)\b`,
	`\bi(?:'m|'ll| am| will) (?:\S+ )?(?:on it|on my way|fly|flying|attack|attacking|escort|escorting|follow|following|dock|docking|sell|selling|buy|buying|mine|mining|send|sending|head|heading|return|returning|repair|repairing|defend|defending)\b`,
	`\b(?:course set|will do|on my way|right away|consider it done)\b`,
}, "|"))

// zusageOhneTat meldet, dass der Begleiter etwas verspricht, ohne in dieser
// Runde einen Befehl gegeben zu haben. Cloud-Modellen passiert das selten,
// kleinen Modellen staendig. Hoechstens eine Rueckgabe pro Ereignis.
func (c *Controller) zusageOhneTat(text string, tools []mcp.Tool) bool {
	if text == "" || !c.aktuelleAnfrageChat || c.frage == "" || istFrage(c.frage) && !c.istBitte() {
		return false
	}
	if _, ok := FindeTool(tools, "order"); !ok {
		return false
	}
	if c.gehandelt {
		return !c.gemahntSchiff && len(c.offeneSchiffe()) > 0
	}
	return !c.gemahnt && (reZusage.MatchString(text) || c.istBefehl() || c.wennSonst())
}

// ---------- Aufbau der Anfrage ----------

// rollenNachricht steht vor dem Verlauf. System-Text und Werkzeuge bleiben so
// fuer die ganze Crew gleich, und das Modell muss sie nur einmal einlesen.
func (c *Controller) rollenNachricht() provider.Message {
	text := c.t("Du heißt %s.", c.cfg.BegleiterName)
	if c.takePilotInfo != "" {
		text += "\n" + c.takePilotInfo
	}
	if c.rollenNachtrag != "" {
		text += "\n" + c.t("Neue Vorgaben des Spielers (gelten zuerst):") + "\n" + c.rollenNachtrag
	}
	return provider.Message{Role: "user", Content: text}
}

func (c *Controller) gefuehrteNachrichten(history []provider.Message) []provider.Message {
	out := make([]provider.Message, 0, len(history)+1)
	out = append(out, c.rollenNachricht())
	out = append(out, history...)
	if lage := c.buch.text(c.spracheJetzt(), c.aktuelleAnfrageChat); lage != "" {
		for i := len(out) - 1; i > 0; i-- {
			if out[i].Role == "user" {
				out[i].Content += "\n" + lage
				break
			}
		}
	}
	return out
}

// denkText kuendigt an, dass die erste Antwort einer lokalen KI laenger dauert.
func (c *Controller) denkText() string {
	if !c.geantwortet && (c.istLokal() || c.cfg.LokalFrei) {
		return c.t("Denkt nach. Die erste Antwort kann länger dauern, danach geht es meist schneller.")
	}
	return c.t("Denkt über das Ereignis nach.")
}

// vorwaermen laesst das lokale Modell Regeln, Werkzeuge und Rolle schon beim
// Verbinden einlesen, damit die erste Antwort nicht darauf warten muss.
func (c *Controller) vorwaermen(ctx context.Context, tools []provider.ToolDef) {
	v, ok := c.model.(interface {
		Vorwaermen(context.Context, provider.Request) error
	})
	frei := c.cfg.LokalFrei && c.ungekuerzt()
	if !ok || !c.istLokal() && !frei || IstStorytellerName(c.cfg.BegleiterName) {
		return
	}
	anfrage := provider.Request{
		System:      SystemPromptKompakt(c.spracheJetzt(), ""),
		Messages:    []provider.Message{c.rollenNachricht()},
		Tools:       tools,
		Temperature: provider.StandardTemperatur,
	}
	if frei { // Wort fuer Wort der Anfang der ersten echten Anfrage
		anfrage = c.freierAnfang(nil)
	}
	c.setzeStatus(StatusVerbinde, c.t("Die KI auf deinem PC liest sich ein. Das dauert je nach PC Sekunden bis Minuten. Danach antwortet sie meist schneller."))
	start := time.Now()
	err := v.Vorwaermen(ctx, anfrage)
	if err == nil {
		c.protokoll("info", c.t("Lokale KI ist bereit (%d Sekunden eingelesen).", int(time.Since(start).Seconds())))
	}
}
