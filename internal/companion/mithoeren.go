package companion

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// horcher haelt das Warten im Spiel offen, auch waehrend die KI rechnet. Dan sprach
// am 2.1.2027 Nova an, und sein Spruch lag bis zu 33 Sekunden im Spiel, weil Nova
// gerade ueber ein andockendes Handelsschiff nachdachte.
type horcher struct {
	mu      sync.Mutex
	laeuft  bool
	post    []gehoert
	neu     chan struct{}
	spieler chan struct{} // zu, sobald ein Funkspruch in der Post liegt
	gerufen bool
	nurRuhe bool                  // das Spiel laesst Befehle warten, solange wait offen ist
	ruft    func(raw string) bool // spricht der Spieler darin diesen Begleiter an?
}

type gehoert struct {
	raw string
	err error
}

func neuerHorcher(ruft func(string) bool) *horcher {
	return &horcher{neu: make(chan struct{}, 1), spieler: make(chan struct{}), ruft: ruft}
}

// naechstes liefert das naechste Ereignis. Ohne horcher wartet es selbst.
func (c *Controller) naechstes(ctx context.Context, waitTool mcp.Tool) (string, error) {
	h := c.horch
	if h == nil {
		return c.warten(ctx, waitTool)
	}
	for {
		h.mu.Lock()
		if len(h.post) > 0 {
			raw, err := h.nimm()
			h.mu.Unlock()
			return raw, err
		}
		if !h.laeuft {
			h.laeuft = true
			go c.horche(ctx, h, waitTool)
		}
		h.mu.Unlock()
		select {
		case <-h.neu:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
}

func (c *Controller) horche(ctx context.Context, h *horcher, waitTool mcp.Tool) {
	for {
		raw, err := c.warten(ctx, waitTool)
		ruft := err == nil && h.ruft(raw)
		h.mu.Lock()
		h.post = append(h.post, gehoert{raw, err})
		if ruft && !h.gerufen {
			h.gerufen = true
			close(h.spieler)
		}
		weiter := err == nil && !h.nurRuhe
		h.laeuft = weiter
		h.mu.Unlock()
		select {
		case h.neu <- struct{}{}:
		default:
		}
		if !weiter {
			return
		}
	}
}

// Das Spiel beantwortete pilots auch bei offenem wait, 545-mal in gut 0,1 Sekunden.
// Fuer order und say ist das nicht belegt. Dauert es lange, hoert er lieber nur noch
// zu, wenn er nichts anderes tut.
const werkzeugStockt = 5 * time.Second

func (c *Controller) pruefeStocken(werkzeug string, dauer time.Duration) {
	h := c.horch
	if h == nil || dauer < werkzeugStockt {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.nurRuhe {
		h.nurRuhe = true
		c.protokoll("info", c.t("%s brauchte %d Sekunden, während das Warten offen war. Wingvox hört ab jetzt nur noch zu, wenn der Begleiter nicht nachdenkt.", werkzeug, int(dauer.Seconds())))
	}
}

// nimm fasst zusammen, was waehrend des Rechnens ankam: eine Anfrage statt vieler.
// Zwei Funksprueche bleiben getrennt, sonst ginge der erste unter. Haelt mu.
func (h *horcher) nimm() (string, error) {
	erstes := h.post[0]
	h.post = h.post[1:]
	if erstes.err == nil {
		for len(h.post) > 0 && h.post[0].err == nil {
			beide, ok := verbindeEreignisse(erstes.raw, h.post[0].raw)
			if !ok {
				break
			}
			erstes.raw, h.post = beide, h.post[1:]
		}
	}
	if h.gerufen && !slices.ContainsFunc(h.post, func(g gehoert) bool { return g.err == nil && h.ruft(g.raw) }) {
		h.gerufen, h.spieler = false, make(chan struct{})
	}
	return erstes.raw, erstes.err
}

func hatFunkspruch(raw string) bool {
	return slices.ContainsFunc(ereignisse(raw), func(ev map[string]any) bool { return textFeld(ev, "event") == "chat" })
}

func liesDoc(raw string) (doc map[string]any) {
	d := json.NewDecoder(strings.NewReader(raw))
	d.UseNumber()
	_ = d.Decode(&doc)
	return doc
}

func ereignisse(raw string) (out []map[string]any) {
	liste, _ := liesDoc(raw)["events"].([]any)
	for _, e := range liste {
		if ev, ok := e.(map[string]any); ok {
			out = append(out, ev)
		}
	}
	return out
}

// verbindeEreignisse haengt zwei Meldungen des Spiels aneinander. Wo die Schiffe
// sind, sagt die neuere.
func verbindeEreignisse(alt, neu string) (string, bool) {
	a, b := liesDoc(alt), liesDoc(neu)
	vorher, ok1 := a["events"].([]any)
	nachher, ok2 := b["events"].([]any)
	if !ok1 || !ok2 || hatFunkspruch(alt) && hatFunkspruch(neu) {
		return "", false
	}
	if slices.ContainsFunc(nachher, istLagebericht) {
		vorher = slices.DeleteFunc(vorher, func(e any) bool { // ueberholt, ausser er nennt etwas Neues
			ev, _ := e.(map[string]any)
			return istLagebericht(e) && ev["changed"] == nil
		})
	}
	b["events"] = append(vorher, nachher...)
	if mit, ok := a["overheard"].([]any); ok {
		auch, _ := b["overheard"].([]any)
		b["overheard"] = append(mit, auch...)
	}
	var puffer bytes.Buffer
	e := json.NewEncoder(&puffer)
	e.SetEscapeHTML(false)
	if e.Encode(b) != nil {
		return "", false
	}
	return strings.TrimSpace(puffer.String()), true
}

func istLagebericht(e any) bool {
	ev, ok := e.(map[string]any)
	return ok && textFeld(ev, "event") == "situation"
}

// bisZumFunkspruch bricht eine Anfrage ab, die niemand verlangt hat, sobald der
// Spieler diesen Begleiter anspricht.
func (c *Controller) bisZumFunkspruch(ctx context.Context) (context.Context, context.CancelFunc) {
	if c.horch == nil || c.aktuelleAnfrageChat {
		return ctx, func() {}
	}
	c.horch.mu.Lock()
	ruf := c.horch.spieler
	c.horch.mu.Unlock()
	innen, ab := context.WithCancel(ctx)
	go func() {
		select {
		case <-ruf:
			ab()
		case <-innen.Done():
		}
	}()
	return innen, ab
}

// nurRoutine: Ein Schiff, das von selbst handelt oder abbaut, dockt an oder wechselt
// den Sektor. In Dans Runde gingen zwei Drittel der Rechenzeit an solche Meldungen,
// und am Ende stand immer nur wait. Sie kommen mit der naechsten Meldung mit.
func (c *Controller) nurRoutine(raw string) bool {
	if !c.cfg.LokalFrei || IstStorytellerName(c.cfg.BegleiterName) {
		return false
	}
	evs := ereignisse(raw)
	if len(evs) == 0 {
		return false
	}
	selbst := map[string]bool{}
	schiffe, _ := liesDoc(raw)["led_ships"].([]any)
	for _, e := range schiffe {
		if s, ok := e.(map[string]any); ok && s["automation"] != nil {
			selbst[fmt.Sprint(s["id"])] = true
		}
	}
	return !slices.ContainsFunc(evs, func(ev map[string]any) bool {
		return !slices.Contains([]string{"sector", "docked", "undocked"}, textFeld(ev, "event")) || !selbst[fmt.Sprint(ev["ship"])]
	})
}

// sprachMit nennt den Begleiter, den der Spieler gerade angesprochen hat, wenn dieser
// hier es nur mitgehoert hat. Wen er meint, waehlt der Spieler im Spiel aus, einen
// oder alle. „Mir nach, alle“ an Nova gilt darum nur Novas Schiffen.
func (c *Controller) sprachMit(raw string) (wem string) {
	if !c.cfg.LokalFrei || IstStorytellerName(c.cfg.BegleiterName) {
		return ""
	}
	liste, _ := liesDoc(raw)["overheard"].([]any)
	for _, e := range liste {
		if m, ok := e.(map[string]any); ok && m["may_command"] == false {
			if an := textFeld(m, "to"); an != "" && !strings.EqualFold(an, c.cfg.BegleiterName) && !strings.EqualFold(an, "you") && c.istKollege(an) {
				wem = an
			}
		}
	}
	return wem
}

// ohneAlteGedanken gibt nur die Gedanken der laufenden Runde zurueck. Las Qwen4 auch
// die frueheren wieder, schrieb es in 10 von 25 Runden denselben Gedanken noch einmal.
func ohneAlteGedanken(liste []provider.Message) []provider.Message {
	letzte := 0
	for i, m := range liste {
		if m.Role == "user" {
			letzte = i
		}
	}
	out := slices.Clone(liste)
	for i := range out[:letzte] {
		out[i].Spur = nil
	}
	return out
}

// OhneMithoeren laesst den Begleiter erst wieder zuhoeren, wenn er fertig gedacht
// hat. Das nachgestellte Spiel erkennt daran, dass er fertig ist.
func (c *Controller) OhneMithoeren() { c.ohneHorcher = true }

// Ein Funkgespraech dauert selten laenger, danach passt die Antwort nicht mehr.
var gespraechTakt, gespraechEnde = 4 * time.Second, 90 * time.Second

// sagDanach spricht eine Antwort, sobald das Spiel sie annimmt. Dan fragte nach
// Raketen, sprach gerade noch mit einer Auftraggeberin, und die Antwort war verloren.
func (c *Controller) sagDanach(ctx context.Context, say string, args map[string]any) {
	nr, takt, ende := c.ansprache.Load(), gespraechTakt, time.Now().Add(gespraechEnde)
	text := textFeld(args, "text")
	go func() {
		for time.Now().Before(ende) {
			select {
			case <-ctx.Done():
				return
			case <-time.After(takt):
			}
			if c.ansprache.Load() != nr {
				return // er hat inzwischen etwas Neues gesagt
			}
			if res, err := c.host.CallTool(ctx, say, args); err == nil && res != nil && !res.IsError && !istAbsage(res.Text()) {
				c.protokoll("antwort", c.t("Begleiter sagt: %s", text))
				return
			}
		}
	}()
}

// werIstWer sagt einer frei spielenden lokalen KI bei jeder Meldung, wer sie ist und
// wer der Spieler. RED sagte zu Dan „die Tempest fegt sie dir vom Leib“, dabei flog
// Dan die Tempest selbst. Alle Namen kommen aus dem Spiel.
func (c *Controller) werIstWer() string {
	namen := func(schiffe []map[string]any) string {
		var out []string
		for _, s := range nachKennung(schiffe) {
			if n := textFeld(s, "name"); n != "" && !c.istEigenes(s) {
				out = append(out, n)
			}
		}
		if len(out) == 0 {
			return c.t("keine Schiffe")
		}
		return strings.Join(out, ", ")
	}
	text := c.t("Du bist %s und führst: %s.", c.cfg.BegleiterName, namen(c.buch.mitKennung()))
	if n := textFeld(c.buch.spieler, "name"); n != "" {
		text += " " + c.t("Die %s fliegt der Spieler selbst. Sag dazu „du“ oder „dein Schiff“, nie ihren Namen, als wäre sie ein Helfer.", n)
	}
	for _, k := range c.andere() {
		if k.name != "" && !k.helfer && !IstStorytellerName(k.name) {
			text += " " + c.t("%s ist ein anderer Begleiter und führt: %s.", k.name, namen(k.schiffe))
		}
	}
	return "\n(Wingvox: " + text + ")"
}
