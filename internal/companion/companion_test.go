package companion

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// --- Test-Doubles ---------------------------------------------------------

type toolCall struct {
	name string
	args map[string]any
}

type fakeHost struct {
	mu             sync.Mutex
	tools          []mcp.Tool
	calls          []toolCall
	continuousN    int
	secondsN       int
	blockStarted   chan struct{}
	blockOnce      sync.Once
	takeErr        error
	ergebnisLaenge int
}

func (h *fakeHost) ListTools(ctx context.Context) ([]mcp.Tool, error) {
	return h.tools, nil
}

func (h *fakeHost) CallTool(ctx context.Context, name string, args map[string]any) (*mcp.ToolResult, error) {
	kopie := map[string]any{}
	for k, v := range args {
		kopie[k] = v
	}
	h.mu.Lock()
	h.calls = append(h.calls, toolCall{name: name, args: kopie})
	var contN, secN int
	if name == "wait" {
		if c, _ := args["continuous"].(bool); c {
			h.continuousN++
			contN = h.continuousN
		} else {
			h.secondsN++
			secN = h.secondsN
		}
	}
	h.mu.Unlock()

	switch name {
	case "wait":
		if c, _ := args["continuous"].(bool); c {
			if contN == 1 {
				return textErgebnis("Ereignis 1: Ein Fremder grüßt dich."), nil
			}
			return fehlerErgebnis("continuous wird nicht unterstützt"), nil
		}
		if secN == 1 {
			return textErgebnis("Ereignis 2: Eine Tür geht auf."), nil
		}
		h.blockOnce.Do(func() {
			if h.blockStarted != nil {
				close(h.blockStarted)
			}
		})
		<-ctx.Done()
		return nil, ctx.Err()
	case "take_pilot":
		if h.takeErr != nil {
			return nil, h.takeErr
		}
		return textErgebnis("ok"), nil
	case "say":
		return textErgebnis("gesagt"), nil
	case "show":
		n := h.ergebnisLaenge
		if n <= 0 {
			n = 600
		}
		return textErgebnis(strings.Repeat("s", n)), nil
	default:
		return textErgebnis("erledigt"), nil
	}
}

func (h *fakeHost) aufrufe() []toolCall {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]toolCall(nil), h.calls...)
}

func textErgebnis(s string) *mcp.ToolResult {
	return &mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: s}}}
}

func fehlerErgebnis(s string) *mcp.ToolResult {
	return &mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: s}}, IsError: true}
}

func testWerkzeuge() []mcp.Tool {
	return []mcp.Tool{
		{Name: "pilots", InputSchema: []byte(`{"type":"object","properties":{}}`)},
		{Name: "take_pilot", InputSchema: []byte(`{"type":"object","properties":{"name":{"type":"string"}},"required":["name"]}`)},
		{Name: "wait", InputSchema: []byte(`{"type":"object","properties":{"continuous":{"type":"boolean"},"seconds":{"type":"integer"}}}`)},
		{Name: "say", InputSchema: []byte(`{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]}`)},
		{Name: "look", InputSchema: []byte(`{"type":"object","properties":{"target":{"type":"string"}}}`)},
		{Name: "show", InputSchema: []byte(`{"type":"object","properties":{"text":{"type":"string"}}}`)},
		{Name: "handbook", InputSchema: []byte(`{"type":"object","properties":{}}`)},
	}
}

type fakeModel struct {
	mu     sync.Mutex
	calls  int
	reqs   []provider.Request
	fehler error
}

func (m *fakeModel) ActiveModel() string { return "test-modell" }
func (m *fakeModel) Models() []provider.ModelInfo {
	return []provider.ModelInfo{{ID: "test-modell", Name: "Testmodell", Free: true}}
}

func (m *fakeModel) Chat(ctx context.Context, req provider.Request) (*provider.Response, error) {
	m.mu.Lock()
	m.calls++
	n := m.calls
	m.reqs = append(m.reqs, kopiereAnfrage(req))
	f := m.fehler
	m.mu.Unlock()
	if f != nil {
		return nil, f
	}
	switch n {
	case 1:
		// Modell versucht look, obwohl der Schalter AUS ist.
		return &provider.Response{
			Text:      "Ich schaue kurz.",
			ToolCalls: []provider.ToolCall{{ID: "t1", Name: "look", Arguments: `{"target":"raum"}`}},
		}, nil
	case 2:
		return &provider.Response{
			ToolCalls: []provider.ToolCall{{ID: "t2", Name: "say", Arguments: `{"text":"Hallo Spieler, ich bin Stern."}`}},
		}, nil
	case 3:
		return &provider.Response{
			ToolCalls: []provider.ToolCall{
				{ID: "t3", Name: "show", Arguments: `{"text":"Karte"}`},
				{ID: "t4", Name: "say", Arguments: `{"text":"Karte gezeigt."}`},
			},
		}, nil
	case 4:
		return &provider.Response{Text: "Nur Text ohne Tool"}, nil
	default:
		<-ctx.Done()
		return nil, ctx.Err()
	}
}

func (m *fakeModel) anfragen() []provider.Request {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]provider.Request(nil), m.reqs...)
}

func kopiereAnfrage(req provider.Request) provider.Request {
	req.Tools = append([]provider.ToolDef(nil), req.Tools...)
	msgs := make([]provider.Message, len(req.Messages))
	for i, m := range req.Messages {
		msgs[i] = m
		msgs[i].ToolCalls = append([]provider.ToolCall(nil), m.ToolCalls...)
	}
	req.Messages = msgs
	return req
}

// --- Tests ----------------------------------------------------------------

func TestSchemasUndLookSchalter(t *testing.T) {
	tools := testWerkzeuge()
	tp, _ := FindeTool(tools, "take_pilot")
	if got := TakePilotArgumentName(tp); got != "name" {
		t.Fatalf("take_pilot-Argumentname: erwartet name, kam %q", got)
	}
	// Ueblicher Name "pilot" wird bevorzugt.
	tp2 := mcp.Tool{Name: "take_pilot", InputSchema: []byte(`{"type":"object","properties":{"pilot":{"type":"string"},"extra":{"type":"string"}},"required":["pilot","extra"]}`)}
	if got := TakePilotArgumentName(tp2); got != "pilot" {
		t.Fatalf("take_pilot-Argumentname: erwartet pilot, kam %q", got)
	}
	if got := TakePilotArgumentName(mcp.Tool{Name: "take_pilot"}); got != "pilot" {
		t.Fatalf("Fallback-Argumentname: erwartet pilot, kam %q", got)
	}

	wait, _ := FindeTool(tools, "wait")
	if !WaitHatContinuous(wait) {
		t.Fatalf("wait mit continuous-Eigenschaft nicht erkannt")
	}
	ohneCont := mcp.Tool{Name: "wait", InputSchema: []byte(`{"type":"object","properties":{"seconds":{"type":"integer"}}}`)}
	if WaitHatContinuous(ohneCont) {
		t.Fatalf("wait ohne continuous-Eigenschaft falsch erkannt")
	}
	if got := WaitSekundenName(ohneCont); got != "seconds" {
		t.Fatalf("WaitSekundenName: %q", got)
	}

	mitLook := ErlaubteToolsFuerRolleUndShow(tools, true, false, true)
	ohneLook := ErlaubteToolsFuerRolleUndShow(tools, false, false, true)
	if _, ok := FindeTool(mitLook, "look"); !ok {
		t.Fatalf("look muss bei Schalter AN in der Liste sein")
	}
	if _, ok := FindeTool(ohneLook, "look"); ok {
		t.Fatalf("look muss bei Schalter AUS entfernt sein")
	}
	if len(ohneLook) != len(tools)-3 {
		t.Fatalf("ErlaubteTools entfernt falsche Anzahl: %d statt %d", len(tools)-3, len(ohneLook))
	}
	pt := AlsProviderTools(ohneLook)
	for _, p := range pt {
		if p.Name == "wait" || p.Name == "take_pilot" || p.Name == "look" {
			t.Fatalf("look darf nicht an den Anbieter gehen")
		}
	}

	mitStoryTools := append(append([]mcp.Tool{}, tools...),
		mcp.Tool{Name: "story"},
		mcp.Tool{Name: "see"},
		mcp.Tool{Name: "act"},
	)
	begleiterTools := ErlaubteToolsFuerRolleUndShow(mitStoryTools, false, false, true)
	for _, banned := range []string{"story", "see", "act"} {
		if _, ok := FindeTool(begleiterTools, banned); ok {
			t.Fatalf("%s darf fuer normale Begleiter nicht angeboten werden", banned)
		}
	}
	storytellerTools := ErlaubteToolsFuerRolleUndShow(mitStoryTools, false, true, true)
	for _, needed := range []string{"story", "see", "act"} {
		if _, ok := FindeTool(storytellerTools, needed); !ok {
			t.Fatalf("%s muss fuer Storyteller angeboten werden", needed)
		}
	}
	if _, ok := FindeTool(storytellerTools, "say"); ok {
		t.Fatalf("say darf fuer Storyteller nicht angeboten werden")
	}
	cDelta := &Controller{}
	ev1 := `{"ok":true,"events":[{"event":"situation","led_ships":[{"id":1,"name":"Magpie 1","hull":100,"armor":100,"shield":100,"x":1,"y":2,"z":3,"sector_name":"Quelinos","doing":"Eis","cargo":{}}]}]}`
	d1 := cDelta.komprimiereEreignisDelta(ev1)
	if strings.Contains(d1, `"x":`) || strings.Contains(d1, `"hull":100`) {
		t.Fatalf("Situation-Rauschen nicht entfernt: %s", d1)
	}
	d2 := cDelta.komprimiereEreignisDelta(ev1)
	if !strings.Contains(d2, "unveraendert") {
		t.Fatalf("Delta beim zweiten identischen Tick nicht erkannt: %s", d2)
	}
}

func TestVerlaufKuerzen(t *testing.T) {
	lang := strings.Repeat("ä", 1000)
	var verlauf []provider.Message
	for i := 0; i < 10; i++ {
		id := "call-" + string(rune('a'+i))
		verlauf = append(verlauf,
			provider.Message{Role: "user", Content: "Ereignis " + string(rune('A'+i))},
			provider.Message{Role: "assistant", ToolCalls: []provider.ToolCall{{ID: id, Name: "look", Arguments: `{}`}}},
			provider.Message{Role: "tool", ToolCallID: id, Name: "look", Content: lang},
			provider.Message{Role: "assistant", Content: "Antwort " + string(rune('A'+i))},
		)
	}
	gekuerzt := TrimHistory(verlauf, VerlaufMaxNachrichten, ToolErgebnisMaxZeichen)
	if len(gekuerzt) > VerlaufMaxNachrichten {
		t.Fatalf("zu lang: %d Nachrichten (max %d)", len(gekuerzt), VerlaufMaxNachrichten)
	}
	if len(gekuerzt) == 0 {
		t.Fatalf("Verlauf leer")
	}
	if gekuerzt[0].Role == "tool" {
		t.Fatalf("Verlauf beginnt mit Werkzeug-Ergebnis (verwaist)")
	}
	if !strings.HasPrefix(gekuerzt[0].Content, "Ereignis ") {
		t.Fatalf("Verlauf beginnt nicht mit Ereignis: %+v", gekuerzt[0])
	}
	letzte := gekuerzt[len(gekuerzt)-1]
	if letzte.Role != "assistant" || letzte.Content != "Antwort J" {
		t.Fatalf("letzte Nachricht falsch: %+v", letzte)
	}
	for _, m := range gekuerzt {
		if m.Role == "tool" {
			if m.ToolCallID == "call-j" {
				if m.Content != lang {
					t.Fatal("Ergebnis zum laufenden Ereignis wurde gekuerzt")
				}
				continue
			}
			if utf8.RuneCountInString(m.Content) > ToolErgebnisMaxZeichen {
				t.Fatalf("Werkzeug-Ergebnis nicht auf %d Zeichen gekappt: %d", ToolErgebnisMaxZeichen, utf8.RuneCountInString(m.Content))
			}
			if !strings.HasSuffix(m.Content, "…") {
				t.Fatalf("gekapptes Ergebnis ohne Auslassungszeichen")
			}
		}
	}
	// Original darf nicht veraendert werden.
	if utf8.RuneCountInString(verlauf[2].Content) != 1000 {
		t.Fatalf("Original-Verlauf wurde veraendert")
	}
}

type entladeModel struct {
	*fakeModel
	entladen bool
}

func (m *entladeModel) Entlade(context.Context) error {
	m.entladen = true
	return nil
}

func TestSitzungsendeEntlaedtLokalesModell(t *testing.T) {
	t.Setenv("GALAXY_SPAR_CONFIG", t.TempDir()+"/config.json")
	host := &fakeHost{tools: testWerkzeuge(), blockStarted: make(chan struct{})}
	model := &entladeModel{fakeModel: &fakeModel{}}
	cfg := config.Config{Anbieter: "ollama", Modell: "qwen3.5:4b-q4_K_M", BegleiterName: "Stern", WarteSekunden: 7}
	ctrl, err := New(cfg, host, model)
	if err != nil {
		t.Fatal(err)
	}
	if err := ctrl.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-host.blockStarted:
	case <-time.After(5 * time.Second):
		ctrl.Stop()
		t.Fatal("Schleife kam nicht bis zum Warten")
	}
	ctrl.Stop()
	ctrl.Warte()
	if !model.entladen {
		t.Fatal("Lokales Modell wurde am Sitzungsende nicht entladen")
	}
}

func TestBegleiterSchleifeKomplett(t *testing.T) {
	t.Setenv("GALAXY_SPAR_CONFIG", t.TempDir()+"/config.json")
	host := &fakeHost{tools: testWerkzeuge(), blockStarted: make(chan struct{})}
	model := &fakeModel{}
	cfg := config.Config{
		Anbieter:          "gemini",
		Schluessel:        "schluessel-total-geheim-123",
		BegleiterName:     "Stern",
		BildschirmAnsehen: false,
		WarteSekunden:     7,
		SparModus:         true,
	}
	ctrl, err := New(cfg, host, model)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := ctrl.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}

	select {
	case <-host.blockStarted:
	case <-time.After(5 * time.Second):
		ctrl.Stop()
		t.Fatalf("Schleife kam nicht bis zum zweiten Warten. Logs: %+v", ctrl.Snapshot().Protokoll)
	}

	// Waehrend des Wartens: Status "wartet" und laeuft.
	snap := ctrl.Snapshot()
	if !snap.Laeuft || snap.Status != StatusWartet {
		t.Fatalf("Status waehrend Warten falsch: running=%v status=%q", snap.Laeuft, snap.Status)
	}
	if snap.LetztesEreignis.IsZero() {
		t.Fatalf("LetztesEreignis nicht gesetzt")
	}
	ctrl.Stop()
	ctrl.Warte()

	snap = ctrl.Snapshot()
	if snap.Laeuft || snap.Status != StatusGetrennt {
		t.Fatalf("Status nach Stopp falsch: running=%v status=%q", snap.Laeuft, snap.Status)
	}

	// --- Host-Aufrufe pruefen ---
	calls := host.aufrufe()
	if len(calls) == 0 || calls[0].name != "take_pilot" {
		t.Fatalf("erster Aufruf muss take_pilot sein: %+v", calls)
	}
	if calls[0].args["name"] != "Stern" {
		t.Fatalf("take_pilot Argument falsch: %+v", calls[0].args)
	}
	var waits []toolCall
	for _, c := range calls {
		if c.name == "look" {
			t.Fatalf("look wurde trotz Schalter AUS aufgerufen: %+v", c)
		}
		if c.name == "wait" {
			waits = append(waits, c)
		}
	}
	if len(waits) != 4 {
		t.Fatalf("erwartet 4 wait-Aufrufe (2x continuous, 2x seconds), kamen %d: %+v", len(waits), waits)
	}
	if waits[0].args["continuous"] != true || waits[1].args["continuous"] != true {
		t.Fatalf("erst continuous=true versuchen: %+v", waits[:2])
	}
	if waits[2].args["seconds"] != 7 || waits[3].args["seconds"] != 7 {
		t.Fatalf("Fallback muss seconds=7 nutzen: %+v", waits[2:])
	}
	if _, hatCont := waits[2].args["continuous"]; hatCont {
		t.Fatalf("Fallback-Aufruf darf kein continuous enthalten")
	}

	// --- Modell-Anfragen pruefen ---
	reqs := model.anfragen()
	if len(reqs) != 4 {
		t.Fatalf("erwartet 4 Modell-Anfragen, kamen %d", len(reqs))
	}
	for i, r := range reqs {
		if r.Temperature != provider.StandardTemperatur {
			t.Fatalf("Anfrage %d: Temperatur %v statt %v", i+1, r.Temperature, provider.StandardTemperatur)
		}
		if r.MaxTokens != wolkeAntwort {
			t.Fatalf("Anfrage %d: MaxTokens %d statt %d", i+1, r.MaxTokens, wolkeAntwort)
		}
		if !strings.Contains(r.System, "say") || !strings.Contains(r.System, "GALAXY UNWRITTEN") {
			t.Fatalf("System-Prompt unvollstaendig: %q", r.System)
		}
		for _, tl := range r.Tools {
			if tl.Name == "look" {
				t.Fatalf("Anfrage %d: look wurde dem Modell angeboten, obwohl Schalter AUS", i+1)
			}
		}
	}
	// look ist aus, den Sitz verwaltet Wingvox selbst.
	if len(reqs[0].Tools) != 4 {
		t.Fatalf("Modell muss 4 Werkzeuge ohne look und pilots sehen, sind %d", len(reqs[0].Tools))
	}
	// Anfrage 2: look-Aufruf wurde abgelehnt und als Tool-Ergebnis zurueckgegeben.
	letzte1 := reqs[1].Messages[len(reqs[1].Messages)-1]
	if letzte1.Role != "tool" || letzte1.ToolCallID != "t1" || !strings.Contains(letzte1.Content, "nicht erlaubt") {
		t.Fatalf("abgelehnter look-Aufruf nicht sauber zurueckgegeben: %+v", letzte1)
	}
	// Anfrage 3 enthaelt das zweite Ereignis.
	letzte2 := reqs[2].Messages[len(reqs[2].Messages)-1]
	if letzte2.Role != "user" || !strings.Contains(letzte2.Content, "Ereignis 2") {
		t.Fatalf("zweites Ereignis fehlt im Verlauf: %+v", letzte2)
	}
	// Anfrage 4: Ein Cloud-Modell liest das ganze show-Ergebnis.
	var showMsg *provider.Message
	for i := range reqs[3].Messages {
		m := &reqs[3].Messages[i]
		if m.Role == "tool" && m.Name == "show" {
			showMsg = m
		}
	}
	if showMsg == nil {
		t.Fatalf("show-Ergebnis fehlt im Verlauf: %+v", reqs[3].Messages)
	}
	if utf8.RuneCountInString(showMsg.Content) < 600 {
		t.Fatalf("show-Ergebnis gekappt: %d", utf8.RuneCountInString(showMsg.Content))
	}
	for i, r := range reqs {
		if len(r.Messages) > VerlaufMaxNachrichten {
			t.Fatalf("Anfrage %d: %d Nachrichten (max %d)", i+1, len(r.Messages), VerlaufMaxNachrichten)
		}
	}

	// --- Protokoll pruefen ---
	var alleTexte []string
	hatSay1, hatSay2, hatGedanke, hatFallback, hatLookGesperrt := false, false, false, false, false
	for _, e := range snap.Protokoll {
		alleTexte = append(alleTexte, e.Text)
		if e.Art == "antwort" && e.Text == "Begleiter sagt: Hallo Spieler, ich bin Stern." {
			hatSay1 = true
		}
		if e.Art == "antwort" && e.Text == "Begleiter sagt: Karte gezeigt." {
			hatSay2 = true
		}
		if e.Art == "antwort" && strings.Contains(e.Text, "Nur Text") {
			t.Fatalf("Modelltext ohne say darf nicht als Antwort protokolliert werden: %q", e.Text)
		}
		if e.Art == "gedanke" && strings.Contains(e.Text, "Nur Text ohne Tool") && strings.Contains(e.Text, "ohne say") {
			hatGedanke = true
		}
		if strings.Contains(e.Text, "Dauer-Warten") && strings.Contains(e.Text, "7 Sekunden") {
			hatFallback = true
		}
		if strings.Contains(e.Text, "gesperrt oder unbekannt") && strings.Contains(e.Text, "look") {
			hatLookGesperrt = true
		}
	}
	if !hatSay1 || !hatSay2 {
		t.Fatalf("say-Antworten fehlen im Protokoll: say1=%v say2=%v logs=%+v", hatSay1, hatSay2, snap.Protokoll)
	}
	if !hatGedanke {
		t.Fatalf("Modelltext ohne say nicht als Gedanke protokolliert")
	}
	if !hatFallback {
		t.Fatalf("Fallback-Log (continuous -> seconds) fehlt")
	}
	if !hatLookGesperrt {
		t.Fatalf("look-Sperre nicht protokolliert")
	}
	alle := strings.Join(alleTexte, "\n")
	if strings.Contains(alle, cfg.Schluessel) {
		t.Fatalf("Schluessel ist im Protokoll gelandet!")
	}
}

func TestStartOhneNameUndSchluesselImFehler(t *testing.T) {
	model := &fakeModel{}
	host := &fakeHost{tools: testWerkzeuge(), blockStarted: make(chan struct{})}
	ctrl, err := New(config.Config{Anbieter: "gemini", BegleiterName: "  "}, host, model)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := ctrl.Start(context.Background()); err == nil {
		t.Fatalf("Start ohne Begleiter-Name muss fehlschlagen")
	}
	snap := ctrl.Snapshot()
	if snap.Laeuft {
		t.Fatalf("Controller darf nach fehlgeschlagenem Start nicht laufen")
	}
	if snap.Fehler == "" || snap.WasTun == "" {
		t.Fatalf("Fehler/WasTun fehlen: %+v", snap)
	}

	// Schluessel in einer Fehlermeldung des Spiels/Anbieters wird unkenntlich gemacht.
	geheim := "sk-super-geheim-987654"
	host2 := &fakeHost{tools: testWerkzeuge(), blockStarted: make(chan struct{}), takeErr: errors.New("kaputt mit " + geheim)}
	model2 := &fakeModel{}
	ctrl2, err := New(config.Config{Anbieter: "gemini", Schluessel: geheim, BegleiterName: "Stern", WarteSekunden: 7}, host2, model2)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := ctrl2.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	ctrl2.Warte()
	snap2 := ctrl2.Snapshot()
	if snap2.Laeuft {
		t.Fatalf("Controller muss nach Fehler beendet sein")
	}
	if snap2.Fehler == "" || snap2.WasTun == "" {
		t.Fatalf("Fehler/WasTun fehlen nach Anbieter-/Spiel-Fehler: %+v", snap2)
	}
	alle := snap2.Fehler + "\n" + snap2.WasTun
	for _, e := range snap2.Protokoll {
		alle += "\n" + e.Text
	}
	if strings.Contains(alle, geheim) {
		t.Fatalf("Schluessel steht in Fehler/Protokoll: %s", alle)
	}
	if !strings.Contains(alle, "***") {
		t.Fatalf("Schluessel nicht als *** unkenntlich gemacht: %s", alle)
	}
}

func TestTrimToolSequence(t *testing.T) {
	h := []provider.Message{{Role: "user", Content: "start"}}
	for i := range 8 {
		id := string(rune('a' + i))
		h = append(h, provider.Message{Role: "assistant", ToolCalls: []provider.ToolCall{{ID: id}}}, provider.Message{Role: "tool", ToolCallID: id})
	}
	h = TrimHistory(h, 12, 400)
	for i, m := range h {
		if m.Role == "tool" && (i == 0 || len(h[i-1].ToolCalls) != 1 || h[i-1].ToolCalls[0].ID != m.ToolCallID) {
			t.Fatal("split pair")
		}
	}
}

func TestSystemPromptSprache(t *testing.T) {
	de := SystemPromptSprache("de", false)
	if !strings.Contains(de, "GALAXY UNWRITTEN") || !strings.Contains(de, "Deutsch") {
		t.Fatalf("unexpected DE prompt: %s", de)
	}
	en := SystemPromptSprache("en", true)
	if !strings.Contains(en, "You are a calm, helpful companion") || !strings.Contains(en, "look tool") {
		t.Fatalf("unexpected EN prompt: %s", en)
	}
	if ev := EreignisNachrichtSprache("en", ""); !strings.Contains(ev, "New event from the game") {
		t.Fatalf("unexpected EN event message: %s", ev)
	}
}

func TestAlsProviderToolsKuerztBeschreibungMitSchemaErhalt(t *testing.T) {
	lang := "Steuert das Schiff zu einem Zielpunkt im aktuellen Sektor.   " +
		strings.Repeat("Sehr ausführliche Zusatzbeschreibung für das Handbuch und weitere Details. ", 4)
	schema := json.RawMessage(`{"type":"object","properties":{"ziel":{"type":"string","enum":["station","tor"]}},"required":["ziel"]}`)
	tools := []mcp.Tool{{
		Name:        "fly_to",
		Description: lang,
		InputSchema: schema,
	}}
	out := AlsProviderTools(tools)
	if len(out) != 1 {
		t.Fatalf("erwartet 1 Tool, bekam %d", len(out))
	}
	if len([]rune(out[0].Description)) > 180 {
		t.Fatalf("Beschreibung nicht gekürzt: %d Zeichen", len([]rune(out[0].Description)))
	}
	if string(out[0].Schema) != string(schema) {
		t.Fatalf("Schema wurde verändert: %s", string(out[0].Schema))
	}
	// Determinismus (wichtig für Prefix-Caching).
	out2 := AlsProviderTools(tools)
	if out[0].Description != out2[0].Description {
		t.Fatalf("Beschreibung nicht deterministisch: %q != %q", out[0].Description, out2[0].Description)
	}
}

func TestMCPFehlerAusText(t *testing.T) {
	if msg, ok := mcpFehlerAusText(`{"ok":false,"error":"No game on this computer wants an AI now."}`); !ok || msg != "No game on this computer wants an AI now." {
		t.Fatalf("unerwartet: ok=%v msg=%q", ok, msg)
	}
	if _, ok := mcpFehlerAusText(`{"ok":true}`); ok {
		t.Fatalf("ok:true darf kein Fehler sein")
	}
	if _, ok := mcpFehlerAusText(`normaler text`); ok {
		t.Fatalf("normaler Text darf kein JSON-Fehler sein")
	}
}

type customCallHost struct {
	callFn func(name string, args map[string]any) (*mcp.ToolResult, error)
}

func (h *customCallHost) ListTools(ctx context.Context) ([]mcp.Tool, error) {
	return nil, nil
}

func (h *customCallHost) CallTool(ctx context.Context, name string, args map[string]any) (*mcp.ToolResult, error) {
	return h.callFn(name, args)
}

func TestUebernehmeErkenntJSONFehlerOhneSpielstand(t *testing.T) {
	h := &customCallHost{
		callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
			return &mcp.ToolResult{
				IsError: false,
				Content: []mcp.Content{{
					Type: "text",
					Text: `{ "ok": false, "error": "No game on this computer wants an AI now. The player loads a game..." }`,
				}},
			}, nil
		},
	}
	c, _ := New(config.Config{BegleiterName: "Nova", Sprache: "de"}, h, &fakeModel{})
	err := c.uebernehme(context.Background(), []mcp.Tool{{Name: "take_pilot"}})
	if err == nil {
		t.Fatalf("erwartete Fehler bei ok:false")
	}
	var f *Fehler
	if !errors.As(err, &f) {
		t.Fatalf("erwartete *Fehler, bekam %T: %v", err, err)
	}
	if !strings.Contains(f.Titel, "noch kein Spielstand geladen") {
		t.Fatalf("unerwarteter Titel: %q", f.Titel)
	}
	if f.Technik != "" {
		t.Fatalf("Technik-JSON soll nicht angezeigt werden, bekam %q", f.Technik)
	}
}

func TestFuehreToolAusErneuertPilotBeiTakePilotFirst(t *testing.T) {
	sayCalls := 0
	takeCalls := 0
	h := &customCallHost{
		callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
			switch name {
			case "take_pilot":
				takeCalls++
				return &mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: `{"ok":true}`}}}, nil
			case "say":
				sayCalls++
				if sayCalls == 1 {
					return &mcp.ToolResult{
						IsError: false,
						Content: []mcp.Content{{
							Type: "text",
							Text: `{ "ok": false, "error": "You are not Begleiter now. Take a pilot first: pilots, then take_pilot" }`,
						}},
					}, nil
				}
				return &mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: `{"ok":true,"done":true}`}}}, nil
			}
			return &mcp.ToolResult{}, nil
		},
	}
	c, _ := New(config.Config{BegleiterName: "Nova", Sprache: "de"}, h, &fakeModel{})
	tools := []mcp.Tool{{Name: "take_pilot"}, {Name: "say"}}
	res := c.fuehreToolAus(context.Background(), provider.ToolCall{Name: "say", Arguments: `{"text":"Hallo"}`}, tools, nil)
	if takeCalls != 1 {
		t.Fatalf("erwartete 1 automatisches take_pilot, bekam %d", takeCalls)
	}
	if sayCalls != 2 {
		t.Fatalf("erwartete 2 say-Aufrufe (Fehler + Retry), bekam %d", sayCalls)
	}
	if !strings.Contains(res, `"done":true`) {
		t.Fatalf("unerwartetes Ergebnis nach Retry: %q", res)
	}
}

func TestActStorytellerOhneRetake(t *testing.T) {
	takeCalls := 0
	h := &customCallHost{
		callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
			if name == "take_pilot" {
				takeCalls++
			}
			return &mcp.ToolResult{
				IsError: false,
				Content: []mcp.Content{{
					Type: "text",
					Text: `{ "ok": false, "error": "You are not Storyteller now. Take a pilot first: pilots, then take_pilot" }`,
				}},
			}, nil
		},
	}
	c, _ := New(config.Config{BegleiterName: "Nova", Sprache: "de"}, h, &fakeModel{})
	tools := []mcp.Tool{{Name: "take_pilot"}, {Name: "act"}}
	res := c.fuehreToolAus(context.Background(), provider.ToolCall{Name: "act", Arguments: `{}`}, tools, nil)
	if takeCalls != 0 {
		t.Fatalf("act darf kein take_pilot ausloesen, bekam %d", takeCalls)
	}
	if !strings.Contains(res, "anderen Rolle") {
		t.Fatalf("unerwartete Antwort bei act: %q", res)
	}
}

func TestSystemPromptLokalOhneZweiSaetzeLimit(t *testing.T) {
	for _, istLokal := range []bool{true, false} {
		de := SystemPromptMitModus("de", false, istLokal)
		if strings.Contains(de, "zwei kurze Sätze") {
			t.Fatalf("2-Saetze-Begrenzung darf nicht mehr vorkommen (lokal=%v): %s", istLokal, de)
		}
		if !strings.Contains(de, "1 bis 600 Zeichen") {
			t.Fatalf("erwartete 1-600 Zeichen Regel (lokal=%v): %s", istLokal, de)
		}
	}
	story := SystemPromptFuerRolle("de", false, false, true)
	if !strings.Contains(story, "ERZÄHLER") || !strings.Contains(story, "act") {
		t.Fatalf("Storyteller-Prompt fehlt: %s", story)
	}
}

func TestUebernehmeErkenntAnotherAIAlready(t *testing.T) {
	h := &customCallHost{
		callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
			return &mcp.ToolResult{
				IsError: false,
				Content: []mcp.Content{{
					Type: "text",
					Text: `{ "ok": false, "error": "Another AI is Nova already" }`,
				}},
			}, nil
		},
	}
	c, _ := New(config.Config{BegleiterName: "Nova", Sprache: "de"}, h, &fakeModel{})
	err := c.uebernehme(context.Background(), []mcp.Tool{{Name: "take_pilot"}})
	if err == nil {
		t.Fatalf("erwartete Fehler bei Another AI is Nova already")
	}
	var f *Fehler
	if !errors.As(err, &f) {
		t.Fatalf("erwartete *Fehler, bekam %T: %v", err, err)
	}
	if !strings.Contains(f.Titel, "anderen Sitzung verbunden") {
		t.Fatalf("unerwarteter Titel: %q", f.Titel)
	}
	if !strings.Contains(f.WasTun, "Disconnect") {
		t.Fatalf("erwartete Disconnect-Hinweis in WasTun: %q", f.WasTun)
	}
	if f.Technik != "" {
		t.Fatalf("Technik-JSON soll nicht angezeigt werden, bekam %q", f.Technik)
	}
}

func TestSeeWayfarerOhneRetake(t *testing.T) {
	takeCalls := 0
	h := &customCallHost{
		callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
			if name == "take_pilot" {
				takeCalls++
			}
			return &mcp.ToolResult{
				IsError: false,
				Content: []mcp.Content{{
					Type: "text",
					Text: `{ "ok": false, "error": "You are not Wayfarer now. Take a pilot first: pilots, then take_pilot" }`,
				}},
			}, nil
		},
	}
	c, _ := New(config.Config{BegleiterName: "Nova", Sprache: "de"}, h, &fakeModel{})
	tools := []mcp.Tool{{Name: "take_pilot"}, {Name: "see"}}
	res := c.fuehreToolAus(context.Background(), provider.ToolCall{Name: "see", Arguments: `{}`}, tools, nil)
	if takeCalls != 0 {
		t.Fatalf("see/Wayfarer darf kein take_pilot ausloesen, bekam %d", takeCalls)
	}
	if !strings.Contains(res, "anderen Rolle") {
		t.Fatalf("unerwartete Antwort bei see: %q", res)
	}
}

func TestEreignisNormOhneZeit(t *testing.T) {
	e1 := `{"ok":true,"events":[{"time":15791,"player":{"ship":1305,"sector":49}}]}`
	e2 := `{"ok":true,"events":[{"time":15858,"player":{"ship":1305,"sector":49}}]}`
	if ereignisNormOhneZeit(e1) != ereignisNormOhneZeit(e2) {
		t.Fatalf("identische Status-Ticks mit anderer time muessen gleich normalisieren")
	}
}
