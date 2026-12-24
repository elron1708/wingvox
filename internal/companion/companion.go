// Package companion enthaelt die Begleiter-Schleife (Logik): take_pilot,
// Warten auf Ereignisse (wait continuous, Fallback wait seconds), Modell-Runden
// mit Werkzeugen, Verlauf-Kuerzung, look-Schalter und die Status-/Protokoll-
// Schnittstelle fuer die Oberflaeche (Paket C). Nur Go-Standardbibliothek.
package companion

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/game"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
	"galaxyspar/internal/wissen"
)

// Status-Zustaende des Begleiters.
const (
	StatusGetrennt = "getrennt"
	StatusVerbinde = "verbinde"
	StatusWartet   = "wartet"
	StatusArbeitet = "arbeitet"
)

// Spar-Grenzen aus dem Auftrag (VerlaufMaxNachrichten und
// ToolErgebnisMaxZeichen stehen in history.go).
const (
	MaxModellRunden  = 6
	maxLogEintraege  = 500
	maxProtokollText = 1200
)

// Host ist der Teil des MCP-Clients, den die Begleiter-Schleife braucht.
// *mcp.Client erfuellt diese Schnittstelle.
type Host interface {
	ListTools(ctx context.Context) ([]mcp.Tool, error)
	CallTool(ctx context.Context, name string, arguments map[string]any) (*mcp.ToolResult, error)
}

// LogEntry ist ein Protokoll-Eintrag in einfacher Sprache.
type LogEntry struct {
	Zeit time.Time `json:"zeit"`
	Art  string    `json:"art"` // antwort, ereignis, aktion, info, fehler, gedanke
	Text string    `json:"text"`
}

// Snapshot ist der Zustand fuer die Oberflaeche (Paket C).
type Snapshot struct {
	Status            string     `json:"status"` // getrennt, verbinde, wartet, arbeitet
	StatusText        string     `json:"statusText"`
	Laeuft            bool       `json:"laeuft"`
	Protokoll         []LogEntry `json:"protokoll"`
	LetztesEreignis   time.Time  `json:"letztesEreignis,omitempty"`
	Fehler            string     `json:"fehler,omitempty"`
	WasTun            string     `json:"wasTun,omitempty"`
	BegleiterName     string     `json:"begleiterName"`
	Modell            string     `json:"modell"` // aktives Modell (z. B. OpenRouter)
	Anbieter          string     `json:"anbieter"`
	BildschirmAnsehen bool       `json:"bildschirmAnsehen"`
	WarteSekunden     int        `json:"warteSekunden"`
	AnfragenHeute     int        `json:"anfragenHeute"`
	TagesGrenze       int        `json:"tagesgrenze"`
	LogVersion        uint64     `json:"logVersion"`
}

// Fehler ist ein uebersetzter Fehler mit einfacher Erklaerung und Tipp.
type Fehler struct {
	Titel  string
	WasTun string
}

func (f *Fehler) Error() string {
	if f.WasTun != "" {
		return f.Titel + " Was du jetzt tust: " + f.WasTun
	}
	return f.Titel
}

// Controller steuert die Begleiter-Schleife. Alle Methoden sind sicher
// gleichzeitig aufrufbar (Oberflaeche pollt Snapshot waehrend die Schleife laeuft).
type Controller struct {
	mu         sync.Mutex
	cfg        config.Config
	host       Host
	model      provider.ChatModel
	status     string
	statusText string
	running    bool
	logs       []LogEntry
	fehler     string
	wasTun     string
	started    time.Time
	lastEvent  time.Time
	logVersion uint64
	cancel     context.CancelFunc
	done       chan struct{}

	configPfad string

	// nur im Schleifen-Goroutine benutzt
	dauerWartenAus bool
	handbuch       *wissen.Index
	handbuchPfad   string
}

// New baut einen Controller. cfg wird kopiert und normalisiert. Der Schluessel
// wird nie in Protokoll oder Fehler geschrieben.
func New(cfg config.Config, host Host, model provider.ChatModel) (*Controller, error) {
	if host == nil {
		return nil, errors.New("kein MCP-Client angegeben")
	}
	if model == nil {
		return nil, errors.New("kein Anbieter-Client angegeben")
	}
	cfg.Normalize()
	if _, ok := provider.Preset(cfg.Anbieter); !ok {
		return nil, fmt.Errorf("unbekannter Anbieter %q", cfg.Anbieter)
	}
	heute := time.Now().Format("2006-01-02")
	if cfg.AnfragenDatum != heute {
		cfg.AnfragenDatum = heute
		cfg.AnfragenHeute = 0
	}
	c := &Controller{
		cfg:        cfg,
		host:       host,
		model:      model,
		status:     StatusGetrennt,
		statusText: "Getrennt.",
		configPfad: config.DefaultPath(),
	}
	return c, nil
}

// SetzeKonfigurationspfad legt fest, wo der Tageszaehler bzw. handbuch.json
// lokal gespeichert werden (Standard: config.DefaultPath).
func (c *Controller) SetzeKonfigurationspfad(pfad string) {
	c.mu.Lock()
	if strings.TrimSpace(pfad) != "" {
		c.configPfad = pfad
	}
	c.mu.Unlock()
}

func (c *Controller) konfigurationspfad() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if strings.TrimSpace(c.configPfad) == "" {
		return config.DefaultPath()
	}
	return c.configPfad
}

// Start startet die Begleiter-Schleife im Hintergrund. Laeuft sie schon,
// passiert nichts (nil).
func (c *Controller) Start(ctx context.Context) error {
	c.mu.Lock()
	if c.running {
		c.mu.Unlock()
		return nil
	}
	cfg := c.cfg
	cfg.Normalize()
	c.cfg = cfg
	if strings.TrimSpace(cfg.BegleiterName) == "" {
		titel := "Kein Begleiter-Name eingetragen."
		was := "Trage den Namen ein, den dein Begleiter im Spiel hat, und drücke Start."
		c.fehler = titel
		c.wasTun = was
		c.mu.Unlock()
		c.protokoll("fehler", titel+" Was du jetzt tust: "+was)
		return &Fehler{Titel: titel, WasTun: was}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	c.running = true
	c.cancel = cancel
	c.done = done
	c.logs = nil
	c.logVersion++
	c.fehler = ""
	c.wasTun = ""
	c.started = time.Now()
	c.lastEvent = time.Time{}
	c.status = StatusVerbinde
	c.statusText = "Verbindung zum Spiel wird aufgebaut."
	c.dauerWartenAus = false
	name := cfg.BegleiterName
	c.mu.Unlock()

	c.protokoll("info", fmt.Sprintf("Start: Begleiter %q wird übernommen.", name))
	go func() {
		defer close(done)
		c.lauf(runCtx)
	}()
	return nil
}

// Stop beendet die Schleife und wartet kurz (bis 15 Sekunden) auf ihr Ende.
func (c *Controller) Stop() {
	c.mu.Lock()
	cancel := c.cancel
	done := c.done
	c.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	if done != nil {
		select {
		case <-done:
		case <-time.After(15 * time.Second):
		}
	}
}

// Warte wartet bis die laufende Schleife beendet ist (fuer Tests).
func (c *Controller) Warte() {
	c.mu.Lock()
	done := c.done
	c.mu.Unlock()
	if done != nil {
		<-done
	}
}

// Status liefert den aktuellen Status-Text.
func (c *Controller) Status() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.status
}

// Protokoll liefert eine Kopie aller Protokoll-Eintraege (aelteste zuerst).
func (c *Controller) Protokoll() []LogEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]LogEntry(nil), c.logs...)
}

// Snapshot liefert den kompletten Zustand fuer die Oberflaeche.
func (c *Controller) Snapshot() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	tagesGrenze := 0
	if p, ok := provider.Preset(c.cfg.Anbieter); ok {
		tagesGrenze = p.TagesGrenze
	}
	s := Snapshot{
		Status:            c.status,
		StatusText:        c.statusText,
		Laeuft:            c.running,
		Protokoll:         append([]LogEntry(nil), c.logs...),
		LetztesEreignis:   c.lastEvent,
		Fehler:            c.fehler,
		WasTun:            c.wasTun,
		BegleiterName:     c.cfg.BegleiterName,
		Modell:            c.model.ActiveModel(),
		Anbieter:          c.cfg.Anbieter,
		BildschirmAnsehen: c.cfg.BildschirmAnsehen,
		WarteSekunden:     c.cfg.WarteSekunden,
		AnfragenHeute:     c.cfg.AnfragenHeute,
		TagesGrenze:       tagesGrenze,
		LogVersion:        c.logVersion,
	}
	if s.Protokoll == nil {
		s.Protokoll = []LogEntry{}
	}
	return s
}

// protokoll haengt einen Eintrag an; der Schluessel wird vorher entfernt.
func (c *Controller) protokoll(art, text string) {
	text = provider.Redact(strings.TrimSpace(text), c.schluessel())
	if text == "" {
		return
	}
	if r := []rune(text); len(r) > maxProtokollText {
		text = string(r[:maxProtokollText]) + " …"
	}
	entry := LogEntry{Zeit: time.Now(), Art: art, Text: text}
	c.mu.Lock()
	c.logs = append(c.logs, entry)
	if len(c.logs) > maxLogEintraege {
		c.logs = append([]LogEntry(nil), c.logs[len(c.logs)-maxLogEintraege:]...)
	}
	c.logVersion++
	c.mu.Unlock()
}

func (c *Controller) schluessel() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg.Schluessel
}

func (c *Controller) setzeStatus(status, text string) {
	if status == "" {
		status = "getrennt"
	}
	c.mu.Lock()
	c.status = status
	c.statusText = text
	c.mu.Unlock()
}

func (c *Controller) setzeFehler(titel, was string) {
	// Schluessel darf niemals in Fehlermeldungen der Oberflaeche auftauchen.
	key := c.schluessel()
	titel = provider.Redact(titel, key)
	was = provider.Redact(was, key)
	c.mu.Lock()
	c.fehler = titel
	c.wasTun = was
	c.mu.Unlock()
}

func (c *Controller) setzeLetztesEreignis(t time.Time) {
	c.mu.Lock()
	c.lastEvent = t
	c.mu.Unlock()
}

func (c *Controller) lauf(ctx context.Context) {
	defer func() {
		c.mu.Lock()
		c.running = false
		c.cancel = nil
		c.mu.Unlock()
	}()
	err := c.schleife(ctx)
	// Lokales Modell am Sitzungsende aktiv entladen (keep_alive 0).
	if entlader, ok := c.model.(interface{ Entlade(context.Context) error }); ok {
		ectx, ecancel := context.WithTimeout(context.Background(), 5*time.Second)
		if eerr := entlader.Entlade(ectx); eerr == nil {
			c.protokoll("info", "Lokales Modell am Sitzungsende entladen.")
		}
		ecancel()
	}
	if ctx.Err() != nil {
		c.setzeStatus(StatusGetrennt, "Gestoppt.")
		c.protokoll("info", "Begleiter gestoppt.")
		return
	}
	if err == nil {
		c.setzeStatus(StatusGetrennt, "Beendet.")
		return
	}
	titel, was := fehlerZerlegen(err)
	c.setzeFehler(titel, was)
	c.setzeStatus(StatusGetrennt, "Fehler – siehe Protokoll.")
	text := titel
	if was != "" {
		text += " Was du jetzt tust: " + was
	}
	c.protokoll("fehler", text)
}

func fehlerZerlegen(err error) (string, string) {
	var f *Fehler
	if errors.As(err, &f) {
		return f.Titel, f.WasTun
	}
	return "Fehler: " + err.Error(), "Prüfe die Einstellungen, ob das Spiel läuft, und drücke dann wieder Start."
}

func (c *Controller) schleife(ctx context.Context) error {
	c.setzeStatus(StatusVerbinde, "Werkzeuge des Spiels werden geladen.")
	tools, err := c.host.ListTools(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return &Fehler{
			Titel:  "Die Werkzeuge des Spiels konnten nicht geladen werden: " + kurzText(err.Error(), 200),
			WasTun: "Prüfe, ob das Spiel läuft und der MCP-Server gestartet ist, und drücke dann wieder Start.",
		}
	}

	// take_pilot mit dem Namen aus der Konfiguration (Argumentname aus dem Schema).
	c.setzeStatus(StatusVerbinde, fmt.Sprintf("Begleiter %q wird übernommen.", c.cfg.BegleiterName))
	if err := c.uebernehme(ctx, tools); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	if ctx.Err() != nil {
		return nil
	}
	c.protokoll("info", fmt.Sprintf("Begleiter %q übernommen. Ich warte auf Ereignisse aus dem Spiel.", c.cfg.BegleiterName))

	// Lokales Handbuch vorbereiten (nur zur Laufzeit, lokal neben config.json).
	c.handbuchVorbereiten(ctx, tools)

	// Werkzeugliste einmal beim Verbinden einfrieren: feste alphabetische
	// Reihenfolge, handbook entfernt, lokales nachschlagen ergaenzt.
	sichtbar := ErlaubteTools(tools, c.cfg.BildschirmAnsehen)
	modellTools := AlsProviderTools(sichtbar)
	if c.cfg.BildschirmAnsehen {
		c.protokoll("info", "Bildschirm ansehen ist erlaubt: das Werkzeug look ist für das Modell verfügbar.")
	} else {
		c.protokoll("info", "Bildschirm ansehen ist aus: das Werkzeug look wird dem Modell nicht angeboten.")
	}
	c.protokoll("info", "Werkzeuge für das Modell: "+strings.Join(ToolNamen(sichtbar), ", "))

	waitTool, ok := FindeTool(tools, "wait")
	if !ok {
		return &Fehler{
			Titel:  "Das Spiel bietet das Werkzeug wait nicht an.",
			WasTun: "Prüfe, ob die richtige Spiel-Erweiterung (MCP-Server) geladen ist, und starte dann das Programm neu.",
		}
	}

	var history []provider.Message
	letztesEreignisNorm := ""
	for {
		if ctx.Err() != nil {
			return nil
		}
		c.setzeStatus(StatusWartet, "Wartet auf das nächste Ereignis.")
		ereignis, err := c.warten(ctx, waitTool)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return &Fehler{
				Titel:  "Das Warten auf ein Ereignis hat nicht geklappt: " + kurzText(err.Error(), 200),
				WasTun: "Prüfe, ob das Spiel noch läuft. Tippe im Spiel notfalls „continue“ und drücke Stopp und danach Start.",
			}
		}
		if ctx.Err() != nil {
			return nil
		}
		// Gleiche Status-Meldung des Spiels hintereinander nur einmal uebernehmen.
		norm := NormalisiereText(ereignis)
		if norm != "" && norm == letztesEreignisNorm {
			c.protokoll("info", "Gleiches Ereignis wie zuvor – nicht doppelt übernommen.")
			continue
		}
		letztesEreignisNorm = norm
		c.setzeLetztesEreignis(time.Now())
		c.protokoll("ereignis", "Ereignis aus dem Spiel: "+kurzText(ereignis, 300))

		c.setzeStatus(StatusArbeitet, "Denkt über das Ereignis nach.")
		history = append(history, provider.Message{Role: "user", Content: EreignisNachricht(ereignis)})
		history, err = c.modellTurn(ctx, history, modellTools, tools)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
	}
}

// uebernehme ruft take_pilot mit dem Begleiter-Namen auf.
func (c *Controller) uebernehme(ctx context.Context, tools []mcp.Tool) error {
	tool, ok := FindeTool(tools, "take_pilot")
	if !ok {
		return &Fehler{
			Titel:  "Das Spiel bietet das Werkzeug take_pilot nicht an.",
			WasTun: "Prüfe, ob die richtige Spiel-Erweiterung geladen ist. Öffne im Spiel die Konsole mit /mcp oder tippe „pilot guide " + c.cfg.BegleiterName + "“ und starte dann neu.",
		}
	}
	argName := TakePilotArgumentName(tool)
	name := c.cfg.BegleiterName
	res, err := c.host.CallTool(ctx, tool.Name, map[string]any{argName: name})
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return &Fehler{
			Titel:  fmt.Sprintf("Begleiter %q konnte nicht übernommen werden: %s", name, kurzText(err.Error(), 200)),
			WasTun: "Prüfe, ob der Name genau so im Spiel angelegt ist. Tippe im Spiel „continue“ und drücke dann Stopp und wieder Start.",
		}
	}
	if res != nil && res.IsError {
		return &Fehler{
			Titel:  fmt.Sprintf("Begleiter %q konnte nicht übernommen werden: %s", name, kurzText(res.Text(), 200)),
			WasTun: "Prüfe, ob der Name genau so im Spiel angelegt ist. Tippe im Spiel „continue“ und drücke dann Stopp und wieder Start.",
		}
	}
	return nil
}

// warten nutzt wait mit continuous=true. Lehnt der Server das ab oder gibt es
// einen Fehler, wird auf wait mit seconds=<WarteSekunden> gewechselt.
func (c *Controller) warten(ctx context.Context, waitTool mcp.Tool) (string, error) {
	aufruf := func(args map[string]any) (string, error) {
		res, err := c.host.CallTool(ctx, waitTool.Name, args)
		if err != nil {
			return "", err
		}
		if res == nil {
			return "", errors.New("leere Antwort")
		}
		text := strings.TrimSpace(res.Text())
		if res.IsError {
			if text == "" {
				text = "wait hat einen Fehler gemeldet"
			}
			return "", errors.New(text)
		}
		return text, nil
	}
	ergebnis := func(text string) string {
		if strings.TrimSpace(text) == "" {
			return "Etwas ist im Spiel passiert."
		}
		return text
	}

	if !c.dauerWartenAus {
		if WaitHatContinuous(waitTool) {
			txt, err := aufruf(map[string]any{"continuous": true})
			if err == nil {
				return ergebnis(txt), nil
			}
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			c.dauerWartenAus = true
			c.protokoll("info", fmt.Sprintf("Dauer-Warten (wait continuous) ging nicht: %s Ich warte ab jetzt in Schritten von %d Sekunden.", kurzText(err.Error(), 160), c.cfg.WarteSekunden))
		} else {
			c.dauerWartenAus = true
			c.protokoll("info", fmt.Sprintf("Das Werkzeug wait kennt kein continuous. Ich warte in Schritten von %d Sekunden.", c.cfg.WarteSekunden))
		}
	}

	sekName := WaitSekundenName(waitTool)
	txt, err := aufruf(map[string]any{sekName: c.cfg.WarteSekunden})
	if err != nil {
		return "", err
	}
	return ergebnis(txt), nil
}

// modellTurn laesst das Modell so lange arbeiten, bis es nur noch Text oder
// say liefert (hoechstens MaxModellRunden Runden).
func (c *Controller) modellTurn(ctx context.Context, history []provider.Message, modellTools []provider.ToolDef, mcpTools []mcp.Tool) ([]provider.Message, error) {
	// System-Prompt und Werkzeugliste bleiben waehrend der Sitzung byte-gleich.
	systemPrompt := SystemPrompt(c.cfg.BildschirmAnsehen)
	nachschlagenStichwort := map[string]string{}
	for runde := 0; runde < MaxModellRunden; runde++ {
		if ctx.Err() != nil {
			return history, nil
		}
		// Verlauf kuerzen: letzte 12 Nachrichten, Werkzeug-Ergebnisse auf 400 Zeichen.
		history = TrimHistory(history, VerlaufMaxNachrichten, ToolErgebnisMaxZeichen)

		c.zaehleAnfrage()
		antwort, err := c.model.Chat(ctx, provider.Request{
			System:      systemPrompt,
			Messages:    history,
			Tools:       modellTools,
			Temperature: provider.StandardTemperatur,
			MaxTokens:   provider.StandardMaxTokens,
		})
		if err != nil {
			if ctx.Err() != nil {
				return history, nil
			}
			return history, anbieterFehler(err)
		}
		if antwort == nil {
			return history, &Fehler{
				Titel:  "Der Anbieter hat keine Antwort geliefert.",
				WasTun: "Prüfe den Anbieter und das Modell und starte den Begleiter neu.",
			}
		}

		c.protokoll("info", fmt.Sprintf("Modell %s hat geantwortet%s.", c.aktuellesModell(), tokenHinweis(antwort.Usage)))

		// Nachschlage-Ergebnisse bleiben nicht im Verlauf: sobald das Modell
		// sie in der naechsten Runde benutzt hat, wird nur die Notiz behalten.
		ersetzeNachschlagenNotizen(history, nachschlagenStichwort)

		history = append(history, provider.Message{
			Role:      "assistant",
			Content:   antwort.Text,
			ToolCalls: antwort.ToolCalls,
		})

		if len(antwort.ToolCalls) == 0 {
			ersetzeNachschlagenNotizen(history, nachschlagenStichwort)
			if strings.TrimSpace(antwort.Text) != "" {
				c.protokoll("gedanke", "Text des Modells ohne say (wird nicht gesagt, nur protokolliert): "+kurzText(antwort.Text, 600))
			} else {
				c.protokoll("info", "Das Modell hat nichts gesagt und kein Werkzeug aufgerufen.")
			}
			return history, nil
		}

		nurSay := true
		for _, tc := range antwort.ToolCalls {
			if !strings.EqualFold(strings.TrimSpace(tc.Name), "say") {
				nurSay = false
			}
			ergebnis := c.fuehreToolAus(ctx, tc, mcpTools)
			if strings.EqualFold(strings.TrimSpace(tc.Name), "nachschlagen") {
				nachschlagenStichwort[tc.ID] = stichwortAusArgumenten(argumentAlsMap(tc.Arguments))
			}
			history = append(history, provider.Message{
				Role:       "tool",
				ToolCallID: tc.ID,
				Name:       tc.Name,
				Content:    ergebnis,
			})
			if ctx.Err() != nil {
				return history, nil
			}
		}
		if nurSay {
			ersetzeNachschlagenNotizen(history, nachschlagenStichwort)
			return history, nil
		}
	}
	ersetzeNachschlagenNotizen(history, nachschlagenStichwort)
	c.protokoll("info", fmt.Sprintf("Nach %d Modell-Runden war das Modell noch nicht fertig. Ich warte auf das nächste Ereignis.", MaxModellRunden))
	return history, nil
}

// ersetzeNachschlagenNotizen ersetzt die Ergebnisse lokaler Nachschlagen-
// Aufrufe durch die kurze Ein-Zeilen-Notiz.
func ersetzeNachschlagenNotizen(history []provider.Message, stichworte map[string]string) {
	for i := range history {
		m := &history[i]
		if m.Role != "tool" || !strings.EqualFold(strings.TrimSpace(m.Name), "nachschlagen") {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(m.Content), "(nachgeschlagen:") {
			continue
		}
		sw := stichworte[m.ToolCallID]
		if strings.TrimSpace(sw) == "" {
			sw = "?"
		}
		m.Content = "(nachgeschlagen: " + sw + ")"
	}
}

// zaehleAnfrage fuehrt den OpenRouter-Tageszaehler und speichert ihn in config.json.
func (c *Controller) zaehleAnfrage() {
	if !strings.EqualFold(strings.TrimSpace(c.cfg.Anbieter), "openrouter") {
		return
	}
	heute := time.Now().Format("2006-01-02")
	pfad := c.konfigurationspfad()
	c.mu.Lock()
	if c.cfg.AnfragenDatum != heute {
		c.cfg.AnfragenDatum = heute
		c.cfg.AnfragenHeute = 0
	}
	c.cfg.AnfragenHeute++
	cfg := c.cfg
	c.mu.Unlock()
	if strings.TrimSpace(pfad) != "" {
		_ = config.Save(pfad, cfg)
	}
}

// handbuchVorbereiten laedt den lokalen Index, liest passende Dateien aus dem
// Spielordner und versucht einmalig, das Handbuch ueber das Spiel-Werkzeug zu
// holen und lokal zu speichern. Inhalte bleiben ausschliesslich beim Nutzer.
func (c *Controller) handbuchVorbereiten(ctx context.Context, tools []mcp.Tool) {
	pfad := wissen.PfadNeben(c.konfigurationspfad())
	idx := wissen.Laden(pfad)
	geaendert := false

	if spielOrdner, err := game.FindGameDir(); err == nil && spielOrdner != "" {
		if n := wissen.SpielordnerEinlesen(idx, spielOrdner); n > 0 {
			geaendert = true
			c.protokoll("info", fmt.Sprintf("Lokales Handbuch: %d Abschnitt(e) aus dem Spielordner eingelesen.", n))
		}
	}

	if tool, ok := FindeTool(tools, "handbook"); ok {
		args := wissen.HandbuchUebersichtsArgumente(tool.InputSchema)
		res, err := c.host.CallTool(ctx, tool.Name, args)
		if err == nil && res != nil && !res.IsError {
			if n := idx.Einlesen(res.Text()); n > 0 {
				geaendert = true
				c.protokoll("info", fmt.Sprintf("Lokales Handbuch: %d Abschnitt(e) vom Spiel übernommen.", n))
			}
		}
	}
	if geaendert || len(idx.Abschnitte) > 0 {
		if err := idx.Speichern(pfad); err == nil {
			geaendert = true
		}
	}
	_ = geaendert
	c.handbuch = idx
	c.handbuchPfad = pfad
	if len(idx.Abschnitte) > 0 {
		c.protokoll("info", fmt.Sprintf("Lokales Nachschlagewerk bereit: %d Abschnitt(e).", len(idx.Abschnitte)))
	} else {
		c.protokoll("info", "Lokales Nachschlagewerk ist noch leer; das Handbuch wird beim ersten Nachschlagen geholt.")
	}
}

// nachschlagen sucht zuerst lokal. Ist der Index leer, wird ausnahmsweise das
// Spiel-Werkzeug handbook aufgerufen, lokal ergaenzt und erneut gesucht.
func (c *Controller) nachschlagen(ctx context.Context, stichwort string, tools []mcp.Tool) string {
	stichwort = strings.TrimSpace(stichwort)
	if stichwort == "" {
		stichwort = "Übersicht"
	}
	if c.handbuch == nil {
		c.handbuch = wissen.Laden(wissen.PfadNeben(c.konfigurationspfad()))
	}
	if c.handbuch != nil && len(c.handbuch.Abschnitte) > 0 {
		if treffer := c.handbuch.Durchsuchen(stichwort); strings.TrimSpace(treffer) != "" {
			return treffer
		}
		return "Kein passender Abschnitt zu „" + stichwort + "“ im lokalen Handbuch gefunden."
	}

	tool, ok := FindeTool(tools, "handbook")
	if !ok {
		return "Das lokale Handbuch ist leer und das Spiel bietet kein handbook-Werkzeug an."
	}
	if c.handbuch == nil {
		c.handbuch = &wissen.Index{}
	}
	if strings.TrimSpace(c.handbuchPfad) == "" {
		c.handbuchPfad = wissen.PfadNeben(c.konfigurationspfad())
	}
	res, err := c.host.CallTool(ctx, tool.Name, wissen.HandbuchSuchArgumente(tool.InputSchema, stichwort))
	if err != nil || res == nil || res.IsError || strings.TrimSpace(res.Text()) == "" {
		return "Das Handbuch konnte nicht geladen werden."
	}
	roh := res.Text()
	if n := c.handbuch.Einlesen(roh); n > 0 {
		_ = c.handbuch.Speichern(c.handbuchPfad)
	}
	if treffer := c.handbuch.Durchsuchen(stichwort); strings.TrimSpace(treffer) != "" {
		return treffer
	}
	return wissen.Kuerzen(roh, wissen.ErgebnisMaxZeichen)
}

func stichwortAusArgumenten(args map[string]any) string {
	for _, k := range []string{"stichwort", "query", "suche", "thema", "topic", "text", "begriff"} {
		if v, ok := args[k]; ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	for _, v := range args {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return "Übersicht"
}

func (c *Controller) aktuellesModell() string {
	m := strings.TrimSpace(c.model.ActiveModel())
	if m == "" {
		return "(wird gewählt)"
	}
	return m
}

func tokenHinweis(u provider.Usage) string {
	if u.InputTokens == 0 && u.OutputTokens == 0 {
		return ""
	}
	return fmt.Sprintf(" (%d Eingabe-, %d Ausgabe-Token)", u.InputTokens, u.OutputTokens)
}

// fuehreToolAus prueft die Werkzeug-Erlaubnis erneut, ruft das Werkzeug auf
// und schreibt das Ergebnis ins Protokoll. Antworten ueber say werden mit
// "Begleiter sagt:" protokolliert; Modelltext ohne say nur als Gedanke.
func (c *Controller) fuehreToolAus(ctx context.Context, tc provider.ToolCall, mcpTools []mcp.Tool) string {
	name := strings.TrimSpace(tc.Name)
	erlaubt := ErlaubteTools(mcpTools, c.cfg.BildschirmAnsehen)
	tool, ok := FindeTool(erlaubt, name)
	if !ok {
		c.protokoll("info", fmt.Sprintf("Werkzeug %q ist gesperrt oder unbekannt und wird nicht ausgeführt.", name))
		return "Dieses Werkzeug ist nicht erlaubt oder unbekannt."
	}
	args := argumentAlsMap(tc.Arguments)
	if strings.EqualFold(tool.Name, "nachschlagen") {
		stichwort := stichwortAusArgumenten(args)
		ergebnis := c.nachschlagen(ctx, stichwort, mcpTools)
		c.protokoll("aktion", "Lokales Nachschlagen: "+kurzText(stichwort, 160))
		return ergebnis
	}
	istSay := strings.EqualFold(tool.Name, "say")

	res, err := c.host.CallTool(ctx, tool.Name, args)
	if err != nil {
		if ctx.Err() != nil {
			return "Abgebrochen."
		}
		c.protokoll("fehler", fmt.Sprintf("Werkzeug %s meldete einen Fehler: %s", tool.Name, kurzText(err.Error(), 200)))
		return "Fehler beim Werkzeug " + tool.Name + ": " + SaubereToolErgebnis(err.Error(), ToolErgebnisMaxZeichen)
	}
	if res == nil {
		return ""
	}
	text := strings.TrimSpace(res.Text())
	if res.IsError {
		if text == "" {
			text = "unbekannter Fehler"
		}
		c.protokoll("fehler", fmt.Sprintf("Werkzeug %s hat einen Fehler gemeldet: %s Was du jetzt tust: Prüfe die Eingabe des Modells oder drücke Stopp und Start.", tool.Name, kurzText(text, 200)))
		return "Fehler: " + SaubereToolErgebnis(text, ToolErgebnisMaxZeichen)
	}

	if istSay {
		gesagt := sayText(tool, args)
		if gesagt == "" {
			gesagt = text
		}
		if gesagt == "" {
			gesagt = "(leere Antwort)"
		}
		c.protokoll("antwort", "Begleiter sagt: "+kurzText(gesagt, 800))
		return text
	}
	if text == "" {
		c.protokoll("aktion", "Werkzeug "+tool.Name+" benutzt.")
	} else {
		c.protokoll("aktion", "Werkzeug "+tool.Name+" benutzt – Ergebnis: "+kurzText(text, 160))
	}
	// Spar-Trick: erst Formatierung/Leerraum saeubern, dann auf 400 Zeichen kappen.
	return SaubereToolErgebnis(text, ToolErgebnisMaxZeichen)
}

// sayText liest den gesprochenen Text aus den Argumenten des say-Aufrufs.
func sayText(tool mcp.Tool, args map[string]any) string {
	if len(args) == 0 {
		return ""
	}
	if key := SayArgumentName(tool); key != "" {
		if s, ok := args[key].(string); ok {
			return strings.TrimSpace(s)
		}
	}
	for _, k := range []string{"text", "message", "content", "speech", "antwort"} {
		if s, ok := args[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	// Einziger Textwert, egal wie das Feld heisst.
	if len(args) == 1 {
		for _, v := range args {
			if s, ok := v.(string); ok {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

// anbieterFehler uebersetzt Anbieter-Fehler in einfache Sprache mit Tipp.
func anbieterFehler(err error) error {
	var ae *provider.APIError
	if errors.As(err, &ae) {
		switch ae.Art {
		case "auth":
			return &Fehler{
				Titel:  "Der API-Schlüssel wurde nicht akzeptiert: " + kurzText(ae.Error(), 240),
				WasTun: "Prüfe, ob der Schlüssel vollständig und ohne Leerzeichen eingetragen ist. Hole notfalls einen neuen Schlüssel und trage ihn neu ein.",
			}
		case "rate_limit":
			return &Fehler{
				Titel:  "Der Anbieter ist gerade am Limit (zu viele Anfragen): " + kurzText(ae.Error(), 240),
				WasTun: "Warte eine Minute und drücke dann wieder Start. Bei OpenRouter sind alle kostenlosen Modelle ausprobiert worden; warte, bis das Tageslimit zurückgesetzt ist, oder wähle einen anderen Anbieter.",
			}
		case "model":
			return &Fehler{
				Titel:  "Das Modell wurde nicht gefunden oder abgelehnt: " + kurzText(ae.Error(), 240),
				WasTun: "Prüfe den Modellnamen (beim freien Endpunkt) oder wähle ein anderes Modell. Bei OpenRouter waren alle freien Modelle betroffen; versuche es später noch einmal.",
			}
		case "network":
			return &Fehler{
				Titel:  "Der Anbieter ist nicht erreichbar: " + kurzText(ae.Error(), 240),
				WasTun: "Prüfe deine Internetverbindung. Bei Ollama muss das Programm auf deinem eigenen PC laufen. Drücke danach wieder Start.",
			}
		}
		return &Fehler{
			Titel:  "Der Anbieter meldet einen Fehler: " + kurzText(ae.Error(), 260),
			WasTun: "Prüfe Anbieter, Modell, Schlüssel und Guthaben und drücke dann wieder Start.",
		}
	}
	return &Fehler{
		Titel:  "Der Anbieter meldet einen Fehler: " + kurzText(err.Error(), 260),
		WasTun: "Prüfe Anbieter, Modell, Schlüssel und Internetverbindung und drücke dann wieder Start.",
	}
}
