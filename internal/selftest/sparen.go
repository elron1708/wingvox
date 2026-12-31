package selftest

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"galaxyspar/internal/companion"
	"galaxyspar/internal/config"
	"galaxyspar/internal/game"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
	"galaxyspar/internal/wissen"
)

func textErg(s string) *mcp.ToolResult {
	return &mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: s}}}
}

type sparHost struct {
	mu       sync.Mutex
	tools    []mcp.Tool
	handbook string
	calls    []string
	waitN    int
}

func (h *sparHost) ListTools(ctx context.Context) ([]mcp.Tool, error) {
	return h.tools, nil
}

func (h *sparHost) CallTool(ctx context.Context, name string, arguments map[string]any) (*mcp.ToolResult, error) {
	h.mu.Lock()
	h.calls = append(h.calls, name)
	h.mu.Unlock()
	switch name {
	case "wait":
		h.mu.Lock()
		h.waitN++
		n := h.waitN
		h.mu.Unlock()
		if n == 1 {
			return textErg("Ein Ereignis ist passiert."), nil
		}
		<-ctx.Done()
		return nil, ctx.Err()
	case "take_pilot":
		return textErg("pilot uebernommen"), nil
	case "handbook":
		return textErg(h.handbook), nil
	case "say":
		return textErg("gesagt"), nil
	case "show":
		return textErg("   **Ort**    mit    vielen   Leerzeichen   \n\n\n  und Zeilen  "), nil
	}
	return textErg("ok"), nil
}

type sparModell struct {
	mu     sync.Mutex
	reqs   []provider.Request
	script []func(cancel context.CancelFunc) *provider.Response
	active string
	cancel context.CancelFunc
}

func (m *sparModell) Chat(ctx context.Context, req provider.Request) (*provider.Response, error) {
	m.mu.Lock()
	kopie := req
	kopie.Messages = append([]provider.Message(nil), req.Messages...)
	kopie.Tools = append([]provider.ToolDef(nil), req.Tools...)
	m.reqs = append(m.reqs, kopie)
	i := len(m.reqs) - 1
	m.mu.Unlock()
	if i < len(m.script) {
		return m.script[i](m.cancel), nil
	}
	return &provider.Response{Text: "Fertig."}, nil
}

func (m *sparModell) ActiveModel() string          { return m.active }
func (m *sparModell) Models() []provider.ModelInfo { return nil }

func sparTools() []mcp.Tool {
	obj := func(props string) json.RawMessage {
		return json.RawMessage(`{"type":"object","properties":{` + props + `}}`)
	}
	return []mcp.Tool{
		{Name: "wait", InputSchema: obj(`"continuous":{"type":"boolean"},"seconds":{"type":"number"}`)},
		{Name: "take_pilot", InputSchema: obj(`"pilot":{"type":"string"}`)},
		{Name: "say", InputSchema: obj(`"text":{"type":"string"}`)},
		{Name: "handbook", Description: "Spiel-Handbuch", InputSchema: obj(`"thema":{"type":"string"}`)},
		{Name: "show", InputSchema: obj(`""`)},
		{Name: "look", InputSchema: obj(`""`)},
	}
}

func warteAufEnde(c *companion.Controller) {
	ende := time.Now().Add(3 * time.Second)
	for time.Now().Before(ende) {
		if !c.Snapshot().Laeuft {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	c.Stop()
}

// runSparen ergaenzt den Selbsttest um Spar-Tricks, Cache-Stabilitaet, lokales
// Nachschlagewerk und den OpenRouter-Tageszaehler.
func runSparen(basis string, ok func(string)) error {
	// --- Ergebnis-Saeuberung und Duplikat-Filter ---
	roh := "  **Hallo**    Welt \n\n\n  ---  \n\n  `Hallo`   Welt  "
	sauber := companion.SaubereToolErgebnis(roh, 400)
	if strings.Contains(sauber, "  ") || strings.Contains(sauber, "\n\n") ||
		strings.Contains(sauber, "**") || strings.Contains(sauber, "---") {
		return fmt.Errorf("Ergebnis nicht sauber: %q", sauber)
	}
	if !strings.Contains(sauber, "Hallo Welt") {
		return fmt.Errorf("Ergebnis-Saeuberung hat Inhalt verloren: %q", sauber)
	}
	lang := strings.Repeat("wort ", 200)
	gekappt := companion.SaubereToolErgebnis(lang, companion.ToolErgebnisMaxZeichen)
	if utf8.RuneCountInString(gekappt) > companion.ToolErgebnisMaxZeichen {
		return fmt.Errorf("Ergebnis nicht auf 400 Zeichen gekappt: %d", utf8.RuneCountInString(gekappt))
	}
	if companion.NormalisiereText("Hallo   Welt\n\n") != companion.NormalisiereText("hallo welt") {
		return fmt.Errorf("Duplikat-Normalisierung unterscheidet gleiche Inhalte")
	}
	dup := []provider.Message{
		{Role: "user", Content: "Der Ort ist   ruhig."},
		{Role: "user", Content: "der ort ist ruhig."},
		{Role: "assistant", Content: "Antwort."},
	}
	gefiltert := companion.TrimHistory(dup, companion.VerlaufMaxNachrichten, companion.ToolErgebnisMaxZeichen)
	if len(gefiltert) != 2 {
		return fmt.Errorf("Duplikat-Filter: erwartet 2 Nachrichten, waren %d", len(gefiltert))
	}
	var viele []provider.Message
	for i := 0; i < 8; i++ {
		viele = append(viele,
			provider.Message{Role: "user", Content: "Ereignis"},
			provider.Message{Role: "assistant", ToolCalls: []provider.ToolCall{{ID: "c", Name: "show"}}},
			provider.Message{Role: "tool", ToolCallID: "c", Name: "show", Content: "Ort"},
			provider.Message{Role: "assistant", Content: "Antwort"},
		)
	}
	kompakt := companion.TrimHistory(viele, companion.VerlaufMaxNachrichten, companion.ToolErgebnisMaxZeichen)
	if len(kompakt) > companion.VerlaufMaxNachrichten {
		return fmt.Errorf("gleitendes Fenster zu gross: %d", len(kompakt))
	}
	hatNotiz := false
	for _, m := range kompakt {
		if m.Role == "system" && strings.Contains(m.Content, "Früher in dieser Sitzung") {
			hatNotiz = true
		}
	}
	if !hatNotiz {
		return fmt.Errorf("Sammel-Notiz fuer herausgefallene Nachrichten fehlt")
	}
	ok("Spar-Tricks: Ergebnis-Saeuberung, 400-Zeichen-Kappung, Duplikat-Filter und Sammel-Notiz")

	// --- Lokales Handbuch + Cache + Verlauf-Ersetzung ---
	cfgDir := filepath.Join(basis, "cfg-b2")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		return err
	}
	cfgPfad := filepath.Join(cfgDir, config.DateiName)
	spielDir := filepath.Join(basis, "spiel-b2")
	if err := os.MkdirAll(spielDir, 0o755); err != nil {
		return err
	}
	altPfad, hattePfad := os.LookupEnv(game.EnvGameDir)
	_ = os.Setenv(game.EnvGameDir, spielDir)
	defer func() {
		if hattePfad {
			_ = os.Setenv(game.EnvGameDir, altPfad)
		} else {
			_ = os.Unsetenv(game.EnvGameDir)
		}
	}()

	host := &sparHost{
		tools: sparTools(),
		handbook: "# Grundlagen\nDer Kompass zeigt die Richtung im All.\n\n" +
			"# Energie\nSolarzellen liefern Strom fuer die Systeme an Bord.\n\n" +
			"# Handel\nWaren werden an Stationen getauscht.",
	}
	model := &sparModell{active: "testmodell"}
	var cancelRef context.CancelFunc
	model.script = []func(context.CancelFunc) *provider.Response{
		func(context.CancelFunc) *provider.Response {
			return &provider.Response{ToolCalls: []provider.ToolCall{{ID: "n1", Name: "nachschlagen", Arguments: `{"stichwort":"Solarzellen"}`}}}
		},
		func(context.CancelFunc) *provider.Response {
			return &provider.Response{ToolCalls: []provider.ToolCall{{ID: "s1", Name: "show", Arguments: `{}`}}}
		},
		func(context.CancelFunc) *provider.Response {
			cancelRef()
			return &provider.Response{Text: "Fertig."}
		},
	}
	cfg := config.Default()
	cfg.Anbieter = "gemini"
	cfg.BegleiterName = "Spar"
	cfg.Modell = "testmodell"
	cfg.BildschirmAnsehen = false
	cfg.SparModus = true // nur dann ersetzt das lokale Nachschlagen das Handbuch
	ctrl, err := companion.New(cfg, host, model)
	if err != nil {
		return err
	}
	ctrl.SetzeKonfigurationspfad(cfgPfad)
	ctx, cancel := context.WithCancel(context.Background())
	cancelRef = cancel
	model.cancel = cancel
	if err := ctrl.Start(ctx); err != nil {
		return err
	}
	warteAufEnde(ctrl)
	cancel()

	model.mu.Lock()
	reqs := append([]provider.Request(nil), model.reqs...)
	model.mu.Unlock()
	if len(reqs) < 3 {
		return fmt.Errorf("Handbuch-Test: zu wenige Modellanfragen (%d)", len(reqs))
	}
	// handbook-Spielwerkzeug wird dem Modell nicht angeboten, nachschlagen schon.
	hatNach, hatHandbuch := false, false
	var toolNamen []string
	for _, t := range reqs[0].Tools {
		toolNamen = append(toolNamen, t.Name)
		if t.Name == "nachschlagen" {
			hatNach = true
		}
		if strings.EqualFold(t.Name, "handbook") {
			hatHandbuch = true
		}
	}
	if !hatNach || hatHandbuch {
		return fmt.Errorf("Tool-Filter falsch: nachschlagen=%v handbook=%v (%v)", hatNach, hatHandbuch, toolNamen)
	}
	// Feste alphabetische Reihenfolge.
	for i := 1; i < len(toolNamen); i++ {
		if toolNamen[i-1] > toolNamen[i] {
			return fmt.Errorf("Werkzeugliste nicht alphabetisch: %v", toolNamen)
		}
	}
	// Cache: System-Prompt + Tool-JSON zweimal serialisiert sind gleich.
	ser := func(r provider.Request) string {
		b, _ := json.Marshal(struct {
			System string
			Tools  []provider.ToolDef
		}{r.System, r.Tools})
		return string(b)
	}
	if ser(reqs[0]) != ser(reqs[1]) || reqs[0].System != reqs[1].System ||
		!strings.HasPrefix(reqs[0].System, companion.SystemPrompt(false)) { // dahinter steht nur noch die Lesehilfe
		return fmt.Errorf("Cache-Praefix (System+Tools) ist zwischen zwei Anfragen nicht identisch")
	}
	// Nachschlage-Ergebnis War im 2. Request als Ausschnitt da, im 3. durch Notiz ersetzt.
	hatAusschnitt := false
	for _, m := range reqs[1].Messages {
		if m.Role == "tool" && m.Name == "nachschlagen" && strings.Contains(m.Content, "Solarzellen") {
			hatAusschnitt = true
		}
	}
	if !hatAusschnitt {
		return fmt.Errorf("Nachschlage-Ergebnis fehlt in der Anfrage nach dem Werkzeugaufruf")
	}
	hatNotiz2, hatVollText := false, false
	for _, m := range reqs[2].Messages {
		if m.Role == "tool" && m.Name == "nachschlagen" {
			if m.Content == "(nachgeschlagen: Solarzellen)" {
				hatNotiz2 = true
			}
			if strings.Contains(m.Content, "Solarzellen liefern Strom") {
				hatVollText = true
			}
		}
	}
	if !hatNotiz2 || hatVollText {
		return fmt.Errorf("Verlauf-Ersetzung durch Notiz fehlgeschlagen (Notiz=%v Volltext=%v)", hatNotiz2, hatVollText)
	}
	// Lokale Datei handbuch.json liegt neben config.json und ist durchsuchbar.
	idx := wissen.Laden(wissen.PfadNeben(cfgPfad))
	treffer := idx.Durchsuchen("Solarzellen")
	if !strings.Contains(treffer, "Solarzellen") {
		return fmt.Errorf("Lokales Handbuch nicht gespeichert/durchsuchbar: %q", treffer)
	}
	if len([]rune(treffer)) > wissen.ErgebnisMaxZeichen+5 {
		return fmt.Errorf("Nachschlage-Ausschnitt zu lang: %d", len([]rune(treffer)))
	}
	ok("Lokales Nachschlagewerk: handbook-Abruf, Abschnitt-Suche, Tool-Filter, Verlaufs-Notiz, handbuch.json")

	// --- OpenRouter-Tageszaehler im Controller ---
	cfgDir2 := filepath.Join(basis, "cfg-or")
	if err := os.MkdirAll(cfgDir2, 0o755); err != nil {
		return err
	}
	cfgPfad2 := filepath.Join(cfgDir2, config.DateiName)
	cfg2 := config.Default()
	cfg2.Anbieter = "openrouter"
	cfg2.BegleiterName = "Spar"
	cfg2.Modell = "test/free"
	cfg2.AnfragenDatum = "2000-01-01"
	cfg2.AnfragenHeute = 7
	if err := config.Save(cfgPfad2, cfg2); err != nil {
		return err
	}
	host2 := &sparHost{tools: sparTools(), handbook: host.handbook}
	model2 := &sparModell{active: "test/free"}
	var cancel2 context.CancelFunc
	model2.script = []func(context.CancelFunc) *provider.Response{
		func(context.CancelFunc) *provider.Response {
			return &provider.Response{ToolCalls: []provider.ToolCall{{ID: "s1", Name: "show", Arguments: `{}`}}}
		},
		func(context.CancelFunc) *provider.Response {
			cancel2()
			return &provider.Response{Text: "Fertig."}
		},
	}
	ctrl2, err := companion.New(cfg2, host2, model2)
	if err != nil {
		return err
	}
	ctrl2.SetzeKonfigurationspfad(cfgPfad2)
	ctx2, cancelB := context.WithCancel(context.Background())
	cancel2 = cancelB
	model2.cancel = cancelB
	if err := ctrl2.Start(ctx2); err != nil {
		return err
	}
	warteAufEnde(ctrl2)
	cancelB()
	snap := ctrl2.Snapshot()
	if snap.AnfragenHeute != 2 || snap.TagesGrenze != 50 {
		return fmt.Errorf("OpenRouter-Zaehler falsch: AnfragenHeute=%d TagesGrenze=%d", snap.AnfragenHeute, snap.TagesGrenze)
	}
	gespeichert, err := config.Load(cfgPfad2)
	if err != nil {
		return err
	}
	if gespeichert.AnfragenHeute != 2 || gespeichert.AnfragenDatum != time.Now().Format("2006-01-02") {
		return fmt.Errorf("OpenRouter-Zaehler nicht mit Datum persistiert: %+v", gespeichert)
	}
	ok("OpenRouter-Zaehler: Tageswechsel zurueckgesetzt, 2 Anfragen gezaehlt, Datum+Tagesgrenze im Snapshot/config.json")
	return nil
}
