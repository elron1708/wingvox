package companion

import (
	"context"
	"encoding/json"
	"fmt"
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
	if strings.EqualFold(strings.TrimSpace(c.cfg.Anbieter), "ollama") {
		return true
	}
	l, ok := c.model.(interface{ LokalAktiv() bool })
	return ok && l.LokalAktiv()
}

// ---------- Bordbuch: das Gedaechtnis ausserhalb des Verlaufs ----------

type bordbuch struct {
	schiffe map[string]map[string]any // Kennung -> wichtige Felder
	befehle []string                  // zuletzt gegebene Befehle
	notizen []string                  // was sich die Crew merken soll
	geld    float64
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
		for k, e := range x {
			if liste, ok := e.([]any); ok && k == "led_ships" {
				b.schiffeMerken(liste)
				continue
			}
			b.suche(e)
		}
	}
}

func (b *bordbuch) schiffeMerken(ships []any) {
	for _, s := range ships {
		m, ok := s.(map[string]any)
		if !ok {
			continue
		}
		if b.schiffe == nil {
			b.schiffe = map[string]map[string]any{}
		}
		kurz := map[string]any{}
		for _, k := range []string{"id", "name", "class", "sector_name", "doing", "order", "hull", "shield", "cargo"} {
			if v, ok := m[k]; ok && feldGesetzt(v) {
				kurz[k] = v
			}
		}
		// Aus „hull 41“ allein schliessen kleine Modelle nicht auf einen Schaden.
		if h, ok := m["hull"].(float64); ok && h > 1 && h < 100 {
			kurz["zustand"] = fmt.Sprintf("beschädigt, nur noch %.0f %% Hülle", h)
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

func (b *bordbuch) text(sprache string) string {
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
			teile = append(teile, titelS+KuerzeText(liste, 900))
		}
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
		res, err := c.host.CallTool(ctx, tool.Name, map[string]any{})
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
	`\bich (?:\S+ )?(?:fliege|greife|eskortiere|begleite|folge|lade|verkaufe|kaufe|docke|repariere|schicke|sende|sammle|baue|hole|bringe|kehre|übernehme|verteidige|beschütze|nehme)\b`,
	`\b(?:wird erledigt|wird gemacht|bin unterwegs|bin dran|mach(?:e)? ich|mache mich auf|kurs (?:liegt an|gesetzt|steht)|auf dem weg|zu befehl)\b`,
	`\bi(?:'m|'ll| am| will) (?:\S+ )?(?:on it|on my way|fly|flying|attack|attacking|escort|escorting|follow|following|dock|docking|sell|selling|buy|buying|mine|mining|send|sending|head|heading|return|returning|repair|repairing|defend|defending)\b`,
	`\b(?:course set|will do|on my way|right away|consider it done)\b`,
}, "|"))

// zusageOhneTat meldet, dass der Begleiter etwas verspricht, ohne in dieser
// Runde einen Befehl gegeben zu haben. Cloud-Modellen passiert das selten,
// kleinen Modellen staendig. Hoechstens eine Rueckgabe pro Ereignis.
func (c *Controller) zusageOhneTat(text string, tools []mcp.Tool) bool {
	if text == "" || !c.aktuelleAnfrageChat || c.frage == "" || istFrage(c.frage) {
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
	if lage := c.buch.text(c.spracheJetzt()); lage != "" {
		for i := len(out) - 1; i > 0; i-- {
			if out[i].Role == "user" {
				out[i].Content += "\n" + lage
				break
			}
		}
	}
	return out
}

// vorwaermen laesst das lokale Modell Regeln, Werkzeuge und Rolle schon beim
// Verbinden einlesen, damit die erste Antwort nicht darauf warten muss.
func (c *Controller) vorwaermen(ctx context.Context, tools []provider.ToolDef) {
	v, ok := c.model.(interface {
		Vorwaermen(context.Context, provider.Request) error
	})
	if !ok || !c.istLokal() || IstStorytellerName(c.cfg.BegleiterName) {
		return
	}
	c.setzeStatus(StatusVerbinde, c.t("Lokale KI liest sich ein. Das dauert beim ersten Mal etwas."))
	start := time.Now()
	err := v.Vorwaermen(ctx, provider.Request{
		System:      SystemPromptKompakt(c.spracheJetzt(), ""),
		Messages:    []provider.Message{c.rollenNachricht()},
		Tools:       tools,
		Temperature: provider.StandardTemperatur,
	})
	if err == nil {
		c.protokoll("info", c.t("Lokale KI ist bereit (%d Sekunden eingelesen).", int(time.Since(start).Seconds())))
	}
}
