// Package companion enthaelt die Begleiter-Schleife (Logik): take_pilot,
// Warten auf Ereignisse (wait continuous, Fallback wait seconds), Modell-Runden
// mit Werkzeugen, Verlauf-Kuerzung, look-Schalter und die Status-/Protokoll-
// Schnittstelle fuer die Oberflaeche. Nur Go-Standardbibliothek.
package companion

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"galaxyspar/internal/startuplog"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/game"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/mitschnitt"
	"galaxyspar/internal/protokoll"
	"galaxyspar/internal/provider"
	"galaxyspar/internal/texte"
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

// Snapshot ist der Zustand fuer die Oberflaeche.
type Snapshot struct {
	Status            string     `json:"status"` // getrennt, verbinde, wartet, arbeitet
	StatusText        string     `json:"statusText"`
	Laeuft            bool       `json:"laeuft"`
	Protokoll         []LogEntry `json:"protokoll"`
	LetztesEreignis   time.Time  `json:"letztesEreignis,omitempty"`
	Fehler            string     `json:"fehler,omitempty"`
	WasTun            string     `json:"wasTun,omitempty"`
	Technik           string     `json:"technik,omitempty"`
	BegleiterName     string     `json:"begleiterName"`
	Modell            string     `json:"modell"` // aktives Modell (z. B. OpenRouter)
	Anbieter          string     `json:"anbieter"`
	BildschirmAnsehen bool       `json:"bildschirmAnsehen"`
	WarteSekunden     int        `json:"warteSekunden"`
	AnfragenHeute     int        `json:"anfragenHeute"`
	TagesGrenze       int        `json:"tagesgrenze"`
	LogVersion        uint64     `json:"logVersion"`
	SitzungToken      int        `json:"sitzungToken"`  // in dieser Sitzung verbrauchte Token
	GespartToken      int        `json:"gespartToken"`  // grob geschaetzt durch Kuerzen gespart
	Geschwiegen       int        `json:"geschwiegen"`   // Ereignisse ohne Modellanfrage
	LetzterSpruch     string     `json:"letzterSpruch"` // zuletzt gesprochener Text
	LetzterSpruchAm   time.Time  `json:"letzterSpruchAm"`
	Entlassen         bool       `json:"entlassen,omitempty"` // es gibt ihn im Spiel nicht mehr
}

// Fehler ist ein uebersetzter Fehler mit einfacher Erklaerung und Tipp.
type Fehler struct {
	Titel   string
	WasTun  string
	Technik string
	Sprache string
	Ruhig   bool // normaler Zustand, im Protokoll nicht rot
	Belegt  bool // der Sitz im Spiel ist noch nicht frei
}

func (f *Fehler) Error() string {
	if f.WasTun != "" {
		return f.Titel + " " + texte.T(f.Sprache, "Was du jetzt tust:") + " " + f.WasTun
	}
	return f.Titel
}

// Controller steuert die Begleiter-Schleife. Alle Methoden sind sicher
// gleichzeitig aufrufbar (Oberflaeche pollt Snapshot waehrend die Schleife laeuft).
type Controller struct {
	mu         sync.Mutex
	spracheMu  sync.RWMutex
	sprache    string
	cfg        config.Config
	host       Host
	model      provider.ChatModel
	funk       funker
	status     string
	statusText string
	running    bool
	logs       []LogEntry
	fehler     string
	wasTun     string
	technik    string
	started    time.Time
	lastEvent  time.Time
	logVersion uint64
	stand      uint64
	cancel     context.CancelFunc
	done       chan struct{}

	configPfad string

	// nur im Schleifen-Goroutine benutzt
	dauerWartenAus      bool
	horch               *horcher // nil: wartet erst wieder, wenn er mit Denken fertig ist
	ohneHorcher         bool
	ansprache           atomic.Int64 // der wievielte Funkspruch an ihn: Nachgeholtes zum vorigen entfaellt
	sprachMitAnderem    string       // der Spieler meinte einen Kollegen, dieser hier hoerte nur zu
	handbuch            *wissen.Index
	handbuchPfad        string
	takePilotInfo       string
	hatSpielBriefing    bool
	aenderungen         []wissen.Aenderung // Neuerungen des Spiels, die neueste Version zuerst
	neueBefehle         map[string]string  // Befehle, die ein Update des Spiels gebracht hat
	lahmlegen           string             // Wort des Spiels fuer „lahmlegen“, falls es das anbietet
	huellen             map[string]float64 // je gefuehrtem Schiff die Huelle aus der letzten Meldung
	rueckzug            map[string]time.Time
	wolkePlan           string               // letzter Plan des Storytellers, falls er aus dem Verlauf faellt
	ohneRaketen         []string             // Stationen, an denen der Spieler keine bekam
	beistand            map[string]bool      // schon zum Spieler geschickt, solange Feinde da sind
	spielerWort         map[string]time.Time // wann der Spieler dem Schiff zuletzt etwas befahl
	feindeWeg           atomic.Int64         // steigt, wenn die Feinde beim Spieler weg sind
	hatBrain            bool                 // handelt im Spiel von allein
	istAssistent        bool
	ceoPlan             *ceoPlan // wartet auf das Ja des Spielers, siehe fraktion.go
	ceoGepflegt         time.Time
	crew                *Crew
	vorgabe             *deutung // vom Kollegen schon verstanden
	lese                *lesehilfe
	bedroht             map[string]bedrohung
	geflohen            map[string]time.Time // vor Feinden, siehe gefahr.go
	bleibt              map[string]time.Time // der Spieler hat es danach selbst wieder losgeschickt
	geschehen           geschehnis
	nummerOffen         *nummernfrage
	nachhaken           *nachfrage // wartet auf die Antwort des Spielers
	ortsfrage           ortsfrage
	thema               string // worum es in der letzten Frage ging
	themaWann           time.Time
	flieht              bool // Dauerbefehl: unter Beschuss in Sicherheit
	haeltAus            bool // der Spieler will keine Flucht bei Beschuss, auch nicht fuer Transporter
	nurHilfe            bool // nur antworten, wenn es eine Frage zum Spiel ist
	spruchNr            string
	abgegeben           bool // der Helfer antwortet
	festerBefehl        bool // Wingvox gibt ihn selbst, nicht das Modell
	uebernommen         bool
	nurAufAnfrage       bool
	aktuelleAnfrageChat bool
	letzteSchiffe       map[string]string
	letztesSayNorm      string
	letztesSayZeit      time.Time
	gespartZeichen      int
	sitzungToken        int

	// Funkdisziplin (siehe funk.go); nur im Schleifen-Goroutine benutzt
	kollegen             []string
	klasse               ereignisKlasse
	letzteAnfrage        time.Time // siehe sparen.go
	letzteSignatur       string
	verpasst             []string
	verpassteLage        string
	verpassteNeuigkeiten []string // „changed“ aus Lagen, die eine neuere ersetzt hat
	letzteSprueche       []spruch
	seiten               []wissen.Seite    // das ganze Handbuch des Spiels, siehe handbuch.go
	gelesen              []wissen.Seite    // Seiten, die zu dieser Frage schon vorlagen
	notierteAnleitung    map[string]string // Zweck -> Anleitung, die schon im Mitschnitt steht
	gefallen             map[string]bool   // Satzanfaenge dieser Sitzung, siehe abgenutzt
	sprueche             int
	sayErsatz            string
	rollenNachtrag       string

	// Gefuehrter Betrieb lokaler Modelle (siehe gefuehrt.go)
	buch            bordbuch
	deut            *deutung           // was der Spieler im aktuellen Satz will
	lern            lernstand          // aus Korrekturen Gelerntes, siehe lernen.go
	zuvor           string             // Satz davor und was daraus wurde
	vorrang         []func()           // siehe nimmVorrang
	geantwortet     bool               // die erste Antwort dieser Verbindung ist durch
	volleTools      []provider.ToolDef // siehe ungekuerzt.go
	denkenGemeldet  bool
	wolkeDanach     string   // Satz, den das Spiel an jede Meldung haengt
	wolkeEben       string   // letzte Meldung ohne die Lage, fuer den Nachtrag
	wolkeFrueher    []string // was der Spieler vor dem gekuerzten Verlauf sagte
	wolkeZuletzt    string
	wolkeLog        []string          // Logbuchzeilen, die das Cloud-Modell schon kennt
	wesen           string            // Charakter, den der Spieler festgelegt hat
	angebot         []befehlsart      // Befehle, die das Spiel gerade anbietet
	unbewaffnet     map[string]bool   // Schiffe, die im Kampf nicht helfen koennen
	absagen         map[string]string // je Schiff der Grund, warum es zuletzt nicht konnte
	erz             erzaehler         // siehe erzaehler.go
	spielerWill     bool              // im Spiel steht „Meldet sich: Oft“
	frage           string            // Text des Spielers im aktuellen Ereignis
	gehandelt       bool
	gemahnt         bool
	merkliste       *gedaechtnis // frueher Gesagtes, siehe gedaechtnis.go
	besprochenAm    time.Time
	besprochen      string          // Kennung des Schiffs, um das es zuletzt ging
	uebergangen     bool            // Befehl fuer ein ausgenommenes Schiff ausgelassen
	gemahntSchiff   bool            // schon an ein vergessenes Schiff erinnert
	befohlen        map[string]bool // Schiffe mit Befehl in dieser Runde
	gegeben         map[string]bool // Befehle dieser Runde, damit keiner doppelt laeuft
	neuGedacht      bool
	markt           bool // Preise fuer diesen Funkspruch schon nachgesehen
	kampf           beschuss
	erwaehnt        map[string]time.Time // Tatsachen, die der Spieler schon gehoert hat
	vorfaelle       map[string]time.Time // Schiffe, mit denen gerade etwas geschah
	gemeldet        meldung              // was er zuletzt von sich aus ueber Schiffe sagte
	offen           neuigkeit            // noch nicht gesagt, weil das Spiel gerade ablehnt
	plausch         int                  // reihum durch Themen und bemerkungsArten
	beschossen      string               // Kennung des beschossenen Spielerschiffs
	dringend        bool                 // Warnung, die keine Sprechpause abwartet
	verlust         schiffsverlust       // noch nicht gemeldet
	getrennt        atomic.Bool          // der Spieler hat ihn im Spiel getrennt
	entlassen       bool                 // waehrend der Sitzung entlassen, geschuetzt durch mu
	spielFehler     string               // Begruendung der letzten Absage des Spiels
	eingetragen     map[string]string    // je Schiff der Auftrag, den das Spiel nach dem letzten Befehl nannte
	laufend         map[string]string    // letzter Befehl je Schiff
	rueckrufe       map[string]rueckruf  // zurueckgerufene Schiffe, bis sie wirklich kommen
	zuletztBefohlen map[string]any
	eigenerZug      bool                     // der Befehl gehoert zu Auftragsflug oder Rueckkehr
	fluege          map[string]*auftragsflug // je Auftrag, siehe auftragsflug.go
	flugBlick       time.Time
	rueckkehrer     map[string]*rueckkehr // je Schiff, siehe rueckkehr.go
	rueckBlick      time.Time
	vorabAus        map[string]bool
	handbuchAntwort map[string]string // Seiten, die das Spiel auf eine Frage nannte
	gefragt         map[string]bool   // schon im Handbuch des Spiels gesucht

	// Einteilung und Aussetzer des KI-Dienstes (siehe haushalt.go)
	haushalt    *Haushalt
	pauseBis    time.Time
	pauseGesagt time.Time
	aussetzer   int

	// Zaehler fuer die Anzeige (mu)
	anzeigeToken    int
	anzeigeGespart  int
	geschwiegen     int
	letzterSpruch   string
	letzterSpruchAm time.Time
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
	sprache := texte.Normalisiere(cfg.Sprache)
	c := &Controller{
		cfg:        cfg,
		sprache:    sprache,
		host:       host,
		model:      model,
		status:     StatusGetrennt,
		statusText: texte.T(sprache, "Getrennt."),
	}
	return c, nil
}

// SetzeSprache schaltet die Sprache der Status- und Protokolltexte sofort um.
func (c *Controller) SetzeSprache(sprache string) {
	s := texte.Normalisiere(sprache)
	c.spracheMu.Lock()
	c.sprache = s
	c.spracheMu.Unlock()
	c.mu.Lock()
	c.cfg.Sprache = s
	if c.status == StatusGetrennt && strings.TrimSpace(c.statusText) != "" {
		c.statusText = texte.T(s, "Getrennt.")
	}
	c.stand++
	c.mu.Unlock()
}

func (c *Controller) spracheJetzt() string {
	c.spracheMu.RLock()
	defer c.spracheMu.RUnlock()
	return texte.Normalisiere(c.sprache)
}

// t uebersetzt einen Text in die aktuell gewaehlte Sprache.
func (c *Controller) t(text string, args ...any) string {
	return texte.T(c.spracheJetzt(), text, args...)
}

// SetzeKonfigurationspfad legt fest, wo der Tageszaehler bzw. handbuch.json
// lokal gespeichert werden (Standard: config.DefaultPath).
func (c *Controller) SetzeKonfigurationspfad(pfad string) {
	c.mu.Lock()
	if strings.TrimSpace(pfad) != "" {
		c.configPfad = pfad
		c.stand++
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
		sprache := c.spracheJetzt()
		titel := texte.T(sprache, "Kein Begleiter-Name eingetragen.")
		was := texte.T(sprache, "Trage den Namen ein, den dein Begleiter im Spiel hat, und drücke Start.")
		c.fehler = titel
		c.wasTun = was
		c.technik = ""
		c.stand++
		c.mu.Unlock()
		c.protokoll("fehler", titel+" "+texte.T(sprache, "Was du jetzt tust:")+" "+was)
		return &Fehler{Titel: titel, WasTun: was, Sprache: sprache}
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
	c.technik = ""
	c.started = time.Now()
	c.lastEvent = time.Time{}
	c.status = StatusVerbinde
	c.statusText = c.t("Verbindung zum Spiel wird aufgebaut.")
	c.dauerWartenAus = false
	c.entlassen = false
	c.getrennt.Store(false)
	c.stand++
	name := cfg.BegleiterName
	c.mu.Unlock()

	c.protokoll("info", c.t("Verbindung zum Spiel aufgebaut."))
	c.protokoll("info", c.t("Start: Begleiter %q wird übernommen.", name))
	go func() {
		defer startuplog.Recover("companion-1", false)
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

// WartetAufSpielstand: Er hoerte nur auf, weil gerade kein Spielstand geladen war.
func (c *Controller) WartetAufSpielstand() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.running && c.fehler != "" && c.fehler == ohneSpielstand(c.cfg.Sprache).Titel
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

// Revision steigt bei jeder sichtbaren Zustandsaenderung. Die Oberflaeche
// kann damit unveraenderte Snapshots ueberspringen.
func (c *Controller) Revision() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stand
}

// Snapshot liefert den kompletten Zustand fuer die Oberflaeche.
func (c *Controller) Snapshot() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	tagesGrenze := 0
	if p, ok := provider.Preset(c.cfg.Anbieter); ok {
		tagesGrenze = c.cfg.Tagesgrenze(p.ID, p.TagesGrenze)
	}
	s := Snapshot{
		Status:            c.status,
		StatusText:        c.statusText,
		Laeuft:            c.running,
		Protokoll:         append([]LogEntry(nil), c.logs...),
		LetztesEreignis:   c.lastEvent,
		Fehler:            c.fehler,
		WasTun:            c.wasTun,
		Technik:           c.technik,
		BegleiterName:     c.cfg.BegleiterName,
		Modell:            c.model.ActiveModel(),
		Anbieter:          c.cfg.Anbieter,
		BildschirmAnsehen: c.cfg.BildschirmAnsehen,
		WarteSekunden:     c.cfg.WarteSekunden,
		AnfragenHeute:     c.cfg.AnfragenHeute,
		TagesGrenze:       tagesGrenze,
		LogVersion:        c.logVersion,
		SitzungToken:      c.anzeigeToken,
		GespartToken:      c.anzeigeGespart,
		Geschwiegen:       c.geschwiegen,
		LetzterSpruch:     c.letzterSpruch,
		LetzterSpruchAm:   c.letzterSpruchAm,
		Entlassen:         c.entlassen,
	}
	if s.Protokoll == nil {
		s.Protokoll = []LogEntry{}
	}
	return s
}

// protokoll haengt einen Eintrag an; der Schluessel wird vorher entfernt.
func (c *Controller) protokoll(art, text string) {
	text = protokoll.Bereinige(provider.Redact(strings.TrimSpace(text), c.schluessel()))
	if text == "" {
		return
	}
	if r := []rune(text); len(r) > maxProtokollText {
		text = string(r[:maxProtokollText]) + " …"
	}
	entry := LogEntry{Zeit: time.Now(), Art: art, Text: text}
	if art != "ereignis" { // Ereignisse stehen schon ungekuerzt drin
		c.notiere("wingvox", map[string]any{"was": art, "text": text})
	}
	c.mu.Lock()
	konfig := c.configPfad
	c.logs = append(c.logs, entry)
	if len(c.logs) > maxLogEintraege {
		c.logs = append([]LogEntry(nil), c.logs[len(c.logs)-maxLogEintraege:]...)
	}
	c.logVersion++
	c.stand++
	c.mu.Unlock()
	if strings.TrimSpace(konfig) != "" {
		_ = protokoll.Datei(filepath.Dir(konfig)).Schreibe(text)
	}
}

// notiere ergaenzt den Mitschnitt der Testversion, aber nur am echten Spiel.
func (c *Controller) notiere(art string, felder map[string]any) {
	if _, echt := c.host.(*mcp.Client); !echt {
		return
	}
	felder["begleiter"] = c.cfg.BegleiterName
	mitschnitt.Notiz(art, felder)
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
	if c.status != status || c.statusText != text {
		c.status = status
		c.statusText = text
		c.stand++
	}
	c.mu.Unlock()
}

func (c *Controller) setzeFehler(titel, was, technik string) {
	// Schluessel darf niemals in Fehlermeldungen der Oberflaeche auftauchen.
	key := c.schluessel()
	titel = provider.Redact(titel, key)
	was = provider.Redact(was, key)
	technik = provider.Redact(technik, key)
	c.mu.Lock()
	c.fehler = titel
	c.wasTun = was
	c.technik = technik
	c.stand++
	c.mu.Unlock()
}

func (c *Controller) setzeLetztesEreignis(t time.Time) {
	c.mu.Lock()
	c.lastEvent = t
	c.stand++
	c.mu.Unlock()
}

func (c *Controller) lauf(ctx context.Context) {
	defer func() {
		c.mu.Lock()
		c.running = false
		c.cancel = nil
		c.stand++
		c.mu.Unlock()
	}()
	err := c.schleife(ctx)
	// Sitz im Spiel sauber freigeben (release_pilot), damit beim naechsten
	// Start kein 3-Minuten-Timeout ("Another AI is ... already") auftritt.
	if c.uebernommen && !c.getrennt.Load() {
		rctx, rcancel := context.WithTimeout(context.Background(), 2*time.Second)
		_, _ = c.host.CallTool(rctx, "release_pilot", map[string]any{"pilot": c.cfg.BegleiterName})
		rcancel()
		c.uebernommen = false
	}
	// Lokales Modell am Sitzungsende aktiv entladen (keep_alive 0).
	if entlader, ok := c.model.(interface{ Entlade(context.Context) error }); ok {
		ectx, ecancel := context.WithTimeout(context.Background(), 5*time.Second)
		if eerr := entlader.Entlade(ectx); eerr == nil {
			c.protokoll("info", c.t("Lokales Modell am Sitzungsende entladen."))
		}
		ecancel()
	}
	if ctx.Err() != nil {
		c.setzeStatus(StatusGetrennt, c.t("Gestoppt."))
		c.protokoll("info", c.t("Begleiter gestoppt."))
		return
	}
	fehlt, crewDa := false, false
	if c.getrennt.Load() {
		fehlt, crewDa = c.fehltImSpiel()
	}
	if fehlt {
		c.setzeStatus(StatusGetrennt, c.t("Im Spiel entlassen."))
		if c.uebernommen || crewDa {
			c.protokoll("info", c.t("Begleiter %q wurde im Spiel entlassen und ist nicht mehr in der Crew. Lädst du ihn wieder ein, fliegt er sofort wieder mit.", c.cfg.BegleiterName))
			c.mu.Lock()
			c.entlassen = true
			c.stand++
			c.mu.Unlock()
		} else {
			c.protokoll("info", c.t("Begleiter %q gibt es in diesem Spielstand nicht. Die übrige Crew fliegt ohne ihn.", c.cfg.BegleiterName))
		}
		return
	}
	if c.getrennt.Load() {
		c.setzeStatus(StatusGetrennt, c.t("Im Spiel getrennt."))
		c.protokoll("info", c.t("Begleiter %q wurde im Spiel getrennt. Soll er zurückkommen, klicke auf „Crew trennen“ und danach auf „Crew verbinden“.", c.cfg.BegleiterName))
		return
	}
	if err == nil {
		c.setzeStatus(StatusGetrennt, c.t("Beendet."))
		return
	}
	titel, was, technik := fehlerZerlegenSprache(err, c.spracheJetzt())
	c.setzeFehler(titel, was, technik)
	c.setzeStatus(StatusGetrennt, c.t("Fehler – siehe Meldung auf der Brücke."))
	text := titel
	if was != "" {
		text += " " + c.t("Was du jetzt tust:") + " " + was
	}
	if strings.TrimSpace(technik) != "" {
		text += " " + c.t("Technisch: %s", technik)
	}
	art := "fehler"
	var f *Fehler
	if errors.As(err, &f) && f.Ruhig {
		art = "info"
	}
	c.protokoll(art, text)
}

func fehlerZerlegenSprache(err error, sprache string) (string, string, string) {
	var f *Fehler
	if errors.As(err, &f) {
		return f.Titel, f.WasTun, f.Technik
	}
	return texte.T(sprache, "Beim Spiel ist ein Fehler aufgetreten."),
		texte.T(sprache, "Prüfe die Einstellungen, ob das Spiel läuft, und drücke dann wieder Start."),
		err.Error()
}

func (c *Controller) schleife(ctx context.Context) error {
	sprache := c.spracheJetzt()
	c.setzeStatus(StatusVerbinde, c.t("Werkzeuge des Spiels werden geladen."))
	tools, err := c.host.ListTools(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return &Fehler{
			Titel:   c.t("Die Werkzeuge des Spiels konnten nicht geladen werden."),
			WasTun:  c.t("Prüfe, ob das Spiel läuft und der Server gestartet ist, und drücke dann wieder Start."),
			Technik: kurzText(err.Error(), 300),
			Sprache: sprache,
		}
	}

	// take_pilot mit dem Namen aus der Konfiguration (Argumentname aus dem Schema).
	c.setzeStatus(StatusVerbinde, c.t("Begleiter %q wird übernommen.", c.cfg.BegleiterName))
	if err := c.uebernehmeGeduldig(ctx, tools); err != nil {
		if ctx.Err() != nil || c.getrennt.Load() {
			return nil
		}
		return err
	}
	if ctx.Err() != nil {
		return nil
	}
	c.protokoll("info", c.t("Begleiter %q übernommen. Ich warte auf Ereignisse aus dem Spiel.", c.cfg.BegleiterName))

	// Lokales Handbuch vorbereiten (nur zur Laufzeit, lokal neben config.json).
	c.handbuchVorbereiten(ctx, tools)

	// Werkzeugliste einmal beim Verbinden einfrieren: feste alphabetische
	// Reihenfolge, handbook entfernt, lokales nachschlagen ergaenzt.
	// "show" (Karte/UI einblenden) nur anbieten, wenn "Dein Assistent" aktiv ist
	// (oder im Selbsttest ohne vollstaendiges Spiel-Briefing).
	showErlaubt := !c.hatSpielBriefing || c.istAssistent
	sichtbar := ErlaubteToolsFuerRolleUndShow(tools, c.cfg.BildschirmAnsehen, IstStorytellerName(c.cfg.BegleiterName), showErlaubt)
	if c.istLokal() && c.kompakt() && !IstStorytellerName(c.cfg.BegleiterName) {
		sichtbar = KompakteTools(sichtbar)
	}
	modellTools := AlsProviderTools(sichtbar)
	if !c.istLokal() {
		sichtbar = ohneSitzwechsel(sichtbar)
		if t, ok := FindeTool(tools, "wait"); ok {
			sichtbar = append(sichtbar, t)
		}
		modellTools = wolkenWerkzeuge(sichtbar)
	}
	// Immer bereit: Sparschalter und Reserven wechseln auch mitten im Spiel.
	c.volleTools = wolkenWerkzeuge(ohneSitzwechsel(volleWerkzeuge(tools, c.cfg.BildschirmAnsehen, IstStorytellerName(c.cfg.BegleiterName))))
	if c.istLokal() {
		// Lokal kosten Beschreibungen kein Geld und werden nur einmal eingelesen.
		modellTools = AlsProviderToolsMit(sichtbar, 420)
	}
	if IstStorytellerName(c.cfg.BegleiterName) {
		// Der Storyteller schaut nie auf den Bildschirm.
	} else if c.cfg.BildschirmAnsehen {
		c.protokoll("info", c.t("Bildschirm ansehen ist erlaubt: das Werkzeug look ist für das Modell verfügbar."))
	} else {
		c.protokoll("info", c.t("Bildschirm ansehen ist aus: das Werkzeug look wird dem Modell nicht angeboten."))
	}
	if c.gefuehrterErzaehler() {
		modellTools = erzaehlWerkzeug()
	}
	c.protokoll("info", c.t("Werkzeuge für das Modell: %s", strings.Join(ToolNamen(sichtbar), ", ")))

	waitTool, ok := FindeTool(tools, "wait")
	if !ok {
		return &Fehler{
			Titel:   c.t("Das Spiel bietet das Werkzeug wait nicht an."),
			WasTun:  c.t("Prüfe, ob die richtige Spiel-Erweiterung (Server) geladen ist, und starte dann das Programm neu."),
			Sprache: sprache,
		}
	}

	c.vorwaermen(ctx, modellTools)
	c.meldeCrew()
	defer c.verlasseCrew()

	var history []provider.Message
	letztesEreignisNorm := ""
	var sitzGeholt time.Time
	defer func() { c.gibVorrangZurueck() }()
	ctx, hoerAuf := context.WithCancel(ctx)
	defer hoerAuf()
	c.horch = nil
	if c.cfg.LokalFrei && c.ungekuerzt() && !IstStorytellerName(c.cfg.BegleiterName) && !c.ohneHorcher {
		c.horch = neuerHorcher(func(raw string) bool { return c.chatEreignis(raw) != nil })
	}
	for {
		c.gibVorrangZurueck()
		if ctx.Err() != nil || c.getrennt.Load() {
			return nil
		}
		c.merkeMeldung(time.Now())
		if raw := c.erz.regie.anfang; raw != "" {
			c.erz.regie.anfang = ""
			c.erz.missionen.merkeMissionen(raw)
			c.fuehreRegie(ctx, tools, raw, time.Now())
		}
		c.setzeStatus(StatusWartet, c.t("Wartet auf das nächste Ereignis."))
		ereignis, err := c.naechstes(ctx, waitTool)
		if err != nil {
			if ctx.Err() != nil || c.getrennt.Load() {
				return nil
			}
			if spielZu(err.Error()) {
				return ohneSpielstand(sprache)
			}
			if sitzVerloren(err.Error()) && time.Since(sitzGeholt) > time.Minute {
				sitzGeholt = time.Now()
				c.protokoll("info", c.t("Verbindung zum Begleiter %q wird erneuert …", c.cfg.BegleiterName))
				if err := c.uebernehmeGeduldig(ctx, tools); err == nil {
					continue
				} else if ctx.Err() != nil || c.getrennt.Load() {
					return nil
				} else {
					return err
				}
			}
			return &Fehler{
				Titel:   c.t("Das Warten auf ein Ereignis hat nicht geklappt."),
				WasTun:  c.t("Prüfe, ob das Spiel noch läuft. Tippe im Spiel notfalls „continue“ und drücke Stopp und danach Start."),
				Technik: kurzText(err.Error(), 300),
				Sprache: sprache,
			}
		}
		if ctx.Err() != nil {
			return nil
		}
		// Gleiche Status-Meldung des Spiels hintereinander nur einmal uebernehmen
		// (auch wenn sich nur der Spiel-Zeitstempel "time" geaendert hat).
		norm := ereignisNormOhneZeit(ereignis)
		if norm != "" && norm == letztesEreignisNorm {
			c.protokoll("info", c.t("Gleiches Ereignis wie zuvor – nicht doppelt übernommen."))
			continue
		}
		letztesEreignisNorm = norm
		c.setzeLetztesEreignis(time.Now())
		c.protokoll("ereignis", c.t("Ereignis aus dem Spiel: %s", kurzText(ereignis, 300)))

		c.buch.lerne(ereignis)
		c.merkeVorfall(ereignis, time.Now())
		c.meldeCrew()
		c.merkeHaengende(ereignis, time.Now())
		c.merkeRedewunsch(ereignis)
		if IstStorytellerName(c.cfg.BegleiterName) {
			c.erz.lerne(ereignis)
			c.erz.missionen.merkeMissionen(ereignis)
			if c.beantworteAngebot(ctx, tools, ereignis, time.Now()) {
				continue
			}
			c.merkeWunsch(ereignis)
			c.schliesseHaengende(ctx, tools, time.Now())
		}
		c.klasse = c.klassifiziere(ereignis)
		c.frage, c.gehandelt, c.gemahnt, c.gemahntSchiff, c.befohlen = "", false, false, false, nil
		c.gegeben, c.zuletztBefohlen, c.neuGedacht, c.deut, c.abgegeben = nil, nil, false, nil, false
		c.aktuelleAnfrageChat = c.klasse == klasseSpieler || c.klasse == klasseUnbekannt && istSpielerChatEreignis(ereignis)
		if c.aktuelleAnfrageChat {
			c.ansprache.Add(1)
			c.nimmVorrang()
		}
		c.sprueche = 0
		jetzt := time.Now()
		ungefragt := !c.aktuelleAnfrageChat && c.klasse != klasseRolle && !IstStorytellerName(c.cfg.BegleiterName)
		spart := c.spart()
		darf := !(ungefragt && jetzt.Before(c.pauseBis)) &&
			!(ungefragt && !c.haushalt.darfUngefragt(spart, c.klasse == klasseGefahr, jetzt)) &&
			c.darfAnfragen(c.klasse) && !c.nichtsZuTun(ereignis) && !c.nurRoutine(ereignis) &&
			!(ungefragt && spart && c.sparWartet(c.klasse, ereignis, jetzt))
		if c.istLokal() && !IstStorytellerName(c.cfg.BegleiterName) {
			c.rettetSchiffe(ctx, tools, ereignis, jetzt)
			c.fliehtVorBeschuss(ctx, tools, ereignis, jetzt)
			c.merkeVerluste(ereignis, jetzt)
			if !c.aktuelleAnfrageChat {
				c.stehtBei(ctx, tools, jetzt)
			}
			if !c.aktuelleAnfrageChat && c.reagiertAufBedrohung(ctx, tools, ereignis, jetzt) {
				continue
			}
			c.pruefeRueckrufe(ctx, tools, ereignis, jetzt)
			c.schickeZurueck(ctx, tools, jetzt)
			c.fliegeAuftraege(ctx, tools, jetzt)
		}
		if c.istLokal() && !IstStorytellerName(c.cfg.BegleiterName) && c.warneBeiBeschuss(ctx, tools, ereignis, jetzt) {
			continue
		}
		gefuehrt := c.istLokal() && !IstStorytellerName(c.cfg.BegleiterName)
		if gefuehrt && !c.aktuelleAnfrageChat {
			// Diese Meldungen kosten keine Anfrage und halten ihre eigenen Pausen ein.
			if c.meldeUebergabe(ctx, tools, ereignis) || c.meldeFest(ctx, tools, ereignis, jetzt) {
				continue
			}
			if c.meldeBeobachtung(ctx, tools, ereignis, jetzt) {
				if c.sprueche == 0 && !darf {
					c.mu.Lock()
					c.geschwiegen++
					c.stand++
					c.mu.Unlock()
				}
				continue
			}
			if c.klasse == klasseRolle {
				c.merkeRolle(ereignis) // ein neuer Charakter ist kein Gespraechsthema
				continue
			}
			if nurMitgehoert(ereignis) {
				continue // sonst spricht er die Nachricht nur nach
			}
			if c.klasse == klasseKollege && !c.angesprochen(ereignis) {
				continue // sonst antworten sich zwei Begleiter endlos
			}
		}
		if !darf {
			c.merkeAusgelassen(c.klasse, ereignis)
			c.mu.Lock()
			c.geschwiegen++
			c.stand++
			c.mu.Unlock()
			continue
		}
		if c.gefuehrterErzaehler() {
			c.erz.missionen.takt.merke(ereignis, jetzt)
			c.entlasseHilfe(ctx, tools, jetzt)
			if c.fuehreRegie(ctx, tools, ereignis, jetzt) {
				continue
			}
			for offen := ereignis; offen != ""; offen = c.erz.danach {
				if err := c.erzaehleSzene(ctx, tools, modellTools, offen); err != nil || ctx.Err() != nil || c.getrennt.Load() {
					return err
				}
			}
			continue
		}
		if IstStorytellerName(c.cfg.BegleiterName) {
			t := &c.erz.missionen.takt
			t.merke(ereignis, jetzt)
			if nurMissionVerlangt(ereignis) && !planFehlt(ereignis) && (t.wartet(jetzt) > 0 || c.erz.missionen.angebotOffen(jetzt)) {
				c.protokoll("info", c.t("Der nächste Auftrag des Storytellers wartet noch, damit es nicht zu viele werden."))
				continue
			}
		}
		if c.funkerDran(ereignis, jetzt) {
			if err := c.funke(ctx, tools, ereignis); err != nil || ctx.Err() != nil || c.getrennt.Load() {
				return err
			}
			continue
		}
		c.letzteAnfrage = jetzt
		if c.klasse == klasseRolle {
			c.merkeRolle(ereignis)
		}
		nachtrag, nachtragAlt := "", ""
		if !IstStorytellerName(c.cfg.BegleiterName) {
			nachtrag, nachtragAlt = c.nachtrag(600)
		}
		zuKuerzen := ereignis
		if gefuehrt {
			zuKuerzen = c.schlankesFunkereignis(ereignis)
		}
		kompaktEreignis, rueckblick := "", ""
		if c.istLokal() {
			kompaktEreignis = c.komprimiereEreignisDelta(zuKuerzen)
		} else {
			if kompaktEreignis = strings.TrimSpace(ereignis); c.cfg.LokalFrei {
				kompaktEreignis = c.freiesEreignis(ereignis, history)
			} else if spart {
				kompaktEreignis, rueckblick = c.wolkenEreignis(ereignis)
			}
			rueckblick = EreignisNachrichtSprache(c.spracheJetzt(), rueckblick) + nachtragAlt
		}
		if gespart := len(ereignis) - len(kompaktEreignis); gespart > 0 {
			c.gespartZeichen += gespart
			if len(ereignis) >= 200 && gespart*100/len(ereignis) >= 20 {
				c.protokoll("info", c.t("Token-Sparfilter: Event %d → %d Zeichen (−%d %%).", len(ereignis), len(kompaktEreignis), gespart*100/len(ereignis)))
			}
		}
		nachricht := EreignisNachrichtSprache(c.spracheJetzt(), kompaktEreignis) + nachtrag + c.funkbericht()
		if !c.istLokal() && IstStorytellerName(c.cfg.BegleiterName) {
			nachricht = c.ohneMissionsdrang(nachricht, time.Now())
			nachricht += c.wessenSchiffe() + c.missionsLage(ereignis)
		}
		// Kleine Modelle vergessen gern das Nachschlagen: passenden Abschnitt
		// aus dem lokalen Handbuch gleich mitgeben (spart auch eine Runde).
		if c.aktuelleAnfrageChat {
			c.spielFehler, c.markt = "", false
			c.frage = c.spielerText(ereignis)
			if gefuehrt {
				c.frage = c.richtigGehoert(c.frage)
			}
			c.lern.gehoert++
		}
		if gefuehrt && c.frage != "" && c.nurGeraeusch(ereignis) {
			c.protokoll("info", c.t("Nur Geräusche im Mikrofon, darauf antwortet niemand: %s", kurzText(c.frage, 80)))
			continue
		}
		if gefuehrt && c.frage != "" && !c.fuerMich(ctx, ereignis) {
			c.protokoll("info", c.t("Das ist für einen anderen Begleiter, %s schweigt.", c.cfg.BegleiterName))
			c.merkeGesagtes("", time.Now())
			continue
		}
		if gefuehrt && c.frage != "" {
			antwort, erledigt := c.fuehreKlartextAus(ctx, tools, ereignis, false)
			if erledigt {
				c.zuvor = KuerzeText("„"+c.frage+"“", 200)
			} else if antwort, erledigt = c.beantworte(ctx, tools, ereignis); !erledigt && c.deut == nil {
				antwort, erledigt = c.fuehreKlartextAus(ctx, tools, ereignis, true)
			}
			if c.abgegeben {
				c.protokoll("info", c.t("Das ist für einen anderen Begleiter, %s schweigt.", c.cfg.BegleiterName))
				continue
			}
			if c.crew != nil && c.spruchNr != "" {
				c.crew.setze(c.spruchNr, c.cfg.BegleiterName, nil)
			}
			if erledigt {
				c.merkeGespraech(antwort)
				history = append(history, provider.Message{Role: "user", Content: "Spieler: " + c.frage}, provider.Message{Role: "assistant", Content: antwort})
				continue
			}
		}
		if c.frage != "" && (c.istLokal() || spart && c.knapp()) && !IstStorytellerName(c.cfg.BegleiterName) {
			nachricht += c.vorabblick(ctx, tools, c.frage)
			if c.istLokal() {
				c.merkeGespraech("")
				nachricht += c.moeglichkeiten(ctx, tools) + c.preise(ctx, tools) + c.absicht()
			}
		}
		if c.frage != "" && (c.kompakt() || c.istLokal()) && c.handbuch != nil && len(c.ziele()) == 0 {
			if istFrage(c.frage) && (c.deut == nil || c.deut.thema == "game") {
				if treffer := c.handbuchFuer(ctx, c.frage, tools); treffer != "" {
					nachricht += "\n" + c.t("Aus dem Handbuch. Steht die Antwort hier, gib sie genau so in einfachen Worten wieder, ohne Scherz. Sonst sag, dass du es nicht weißt:") + "\n" + KuerzeText(treffer, 900)
				}
			}
		}
		if gefuehrt && !c.aktuelleAnfrageChat && c.klasse != klasseRolle && !c.nurAufAnfrage {
			if c.klasse == klasseKollege {
				nachricht += "\n" + c.t("Ein anderer Begleiter spricht dich an. Antworte ihm mit say in einem kurzen Satz.")
			} else {
				nachricht += "\n" + c.t("Niemand hat dich gefragt. Sag mit say höchstens einen kurzen Satz zu dem, was gerade passiert ist. Nur Tatsachen von hier, kein Witz, kein Befehl.")
			}
		}
		if c.nurAufAnfrage && !c.aktuelleAnfrageChat {
			nachricht += "\n(Hinweis: Der Spieler hat 'Nur auf Anfrage' eingestellt – rufe say NICHT auf, solange er dich nicht anspricht.)"
		}

		c.sprachMitAnderem = ""
		if c.cfg.LokalFrei && !IstStorytellerName(c.cfg.BegleiterName) {
			nachricht += c.werIstWer()
			if c.aktuelleAnfrageChat {
				nachricht += "\n" + c.t("(Wingvox: Ruf order und say zusammen in einer Antwort auf, dann hört der Spieler dich sofort.)")
			} else if wem := c.sprachMit(ereignis); wem != "" && c.klasse != klasseGefahr {
				c.sprachMitAnderem = wem
				nachricht += "\n" + c.t("(Wingvox: Der Spieler sprach mit %s, nicht mit dir. Antworte nicht darauf und befiehl deswegen nichts.)", wem)
			}
		}
		c.setzeStatus(StatusArbeitet, c.denkText())
		history = append(history, provider.Message{Role: "user", Content: nachricht})
		history, err = c.modellTurn(ctx, history, modellTools, tools)
		c.geantwortet = c.geantwortet || err == nil
		if n := len(history); err == nil && c.funk.modell != nil && time.Now().Before(c.pauseBis) && (n == 0 || history[n-1].Role == "user") {
			err = c.funke(ctx, tools, ereignis) // der Dienst fiel aus, bevor jemand geantwortet hat
		}
		if gefuehrt && c.frage != "" && err == nil && ctx.Err() == nil && c.sprueche == 0 && !c.gehandelt && c.spielFehler == "" {
			c.sprich(ctx, tools, c.t(NichtVerstanden)) // nie schweigen
		}
		if gefuehrt {
			history = vergissLage(history, nachricht, c.frage, c.sprueche > 0 || c.gehandelt)
		} else if !c.istLokal() {
			if spart {
				history = wolkenRueckblick(history, nachricht, rueckblick)
			} else {
				history = ohneAlteBilder(history)
			}
		}
		if err == nil && !c.aktuelleAnfrageChat {
			history = c.kuerzeInRuhe(ctx, history)
		}
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
	}
}

// erzaehleSzene bearbeitet eine Meldung als Storyteller mit lokaler KI.
func (c *Controller) erzaehleSzene(ctx context.Context, tools []mcp.Tool, modellTools []provider.ToolDef, ereignis string) error {
	// Ist die gewaehlte Figur tot, spricht gleich eine andere.
	for versuch := 0; versuch < 3; versuch++ {
		auftrag := c.erzaehlauftrag(ctx, tools, ereignis, time.Now())
		if auftrag == "" {
			return nil
		}
		c.setzeStatus(StatusArbeitet, c.denkText())
		// Jede Szene steht fuer sich: Was zaehlt, steht im Auftrag. Ein Verlauf
		// liesse das Modell nur seine letzten Aufrufe nachahmen.
		_, err := c.modellTurn(ctx, []provider.Message{{Role: "user", Content: auftrag}}, modellTools, tools)
		c.geantwortet = c.geantwortet || err == nil
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if !c.erz.verstummt || c.getrennt.Load() {
			return nil
		}
	}
	return nil
}

// vergissLage laesst vom beantworteten Ereignis nur stehen, was gesagt wurde.
// Die Lage steht beim naechsten Mal neu dabei, alte Lagen fuellten sonst das
// Gedaechtnis eines lokalen Modells schon nach wenigen Minuten. Hat niemand
// etwas gehoert und ist nichts geschehen, faellt die ganze Runde weg.
func vergissLage(history []provider.Message, nachricht, frage string, geschehen bool) []provider.Message {
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role != "user" || history[i].Content != nachricht {
			continue
		}
		if !geschehen {
			return history[:i]
		}
		if frage != "" {
			history[i].Content = "Spieler: " + frage
		} else {
			history[i].Content = KuerzeText(nachricht, 240)
		}
		return history
	}
	return history
}

// ohneSpielstand: Das Spiel ist zu oder im Menue, Wingvox wartet dann darauf.
func ohneSpielstand(sprache string) *Fehler {
	return &Fehler{
		Titel:   texte.T(sprache, "Im Spiel ist noch kein Spielstand geladen."),
		WasTun:  texte.T(sprache, "Lade im Spiel deinen Spielstand. Sobald das Spiel bereit ist, verbindet sich Wingvox automatisch."),
		Sprache: sprache,
		Ruhig:   true,
	}
}

func spielZu(text string) bool {
	low := strings.ToLower(text)
	return strings.Contains(low, "wants an ai now") || strings.Contains(low, "no game is open now") || strings.Contains(low, "game has been closed") || strings.Contains(low, "loaded another game")
}

// istTrennung: Der Spieler hat im Spiel auf „Disconnect“ geklickt. Das gilt,
// Wingvox holt sich den Sitz nicht von selbst zurueck.
func istTrennung(text string) bool {
	low := strings.ToLower(text)
	return strings.Contains(low, "disconnected this companion") || strings.Contains(low, "sent you away")
}

func sitzVerloren(text string) bool {
	return strings.Contains(strings.ToLower(text), "take a pilot first")
}

// begleiterListe liest die Antwort von pilots. ok heisst: Es ist diese Liste.
func begleiterListe(text string) (namen []string, ok bool) {
	var doc struct {
		OK      *bool                    `json:"ok"`
		Pilots  *[]struct{ Name string } `json:"pilots"`
		Galaxie string                   `json:"galaxy"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(text)), &doc) != nil || doc.Pilots == nil || doc.OK != nil && !*doc.OK || doc.Galaxie == "" {
		return nil, false
	}
	for _, p := range *doc.Pilots {
		namen = append(namen, p.Name)
	}
	return namen, true
}

// fehltImSpiel fragt nach, ob es den Begleiter noch gibt. „Disconnect“ trennt
// ihn nur, entlassen steht er nicht mehr in der Liste. Im Zweifel gibt es ihn.
// crewDa heisst: Ein anderer aus der Crew steht in der Liste, es ist also
// derselbe Spielstand und kein fremder, in dem die ganze Crew fehlt.
func (c *Controller) fehltImSpiel() (fehlt, crewDa bool) {
	if IstStorytellerName(c.cfg.BegleiterName) {
		return false, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	res, err := c.host.CallTool(ctx, "pilots", map[string]any{})
	if err != nil || res == nil || res.IsError {
		return false, false
	}
	namen, ok := begleiterListe(res.Text())
	steht := func(name string) bool {
		return slices.ContainsFunc(namen, func(n string) bool {
			return strings.EqualFold(strings.TrimSpace(n), strings.TrimSpace(name))
		})
	}
	if !ok || steht(c.cfg.BegleiterName) {
		return false, false
	}
	return true, slices.ContainsFunc(c.kollegenNamen(), func(n string) bool { return !IstStorytellerName(n) && steht(n) })
}

// sitzTakt und sitzGeduld: Nach einem Neustart haelt das Spiel den alten Sitz
// noch bis zu drei Minuten fest.
var sitzTakt, sitzGeduld = 5 * time.Second, 200 * time.Second

// uebernehmeGeduldig wartet, bis das Spiel den Sitz der letzten Verbindung freigibt.
func (c *Controller) uebernehmeGeduldig(ctx context.Context, tools []mcp.Tool) error {
	ende := time.Now().Add(sitzGeduld)
	for gemeldet := false; ; gemeldet = true {
		err := c.uebernehme(ctx, tools)
		var f *Fehler
		if !errors.As(err, &f) || !f.Belegt || time.Now().After(ende) {
			if f != nil && !f.Belegt && !f.Ruhig {
				if fehlt, _ := c.fehltImSpiel(); fehlt {
					c.getrennt.Store(true) // entlassen, als Wingvox nicht lief
				}
			}
			return err
		}
		if !gemeldet {
			text := c.t("Das Spiel hält den Platz von %q noch für die letzte Verbindung fest. Wingvox verbindet sich gleich von selbst.", c.cfg.BegleiterName)
			c.setzeStatus(StatusVerbinde, text)
			c.protokoll("info", text)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(sitzTakt):
		}
	}
}

// uebernehme ruft take_pilot mit dem Begleiter-Namen auf.
func (c *Controller) uebernehme(ctx context.Context, tools []mcp.Tool) error {
	sprache := c.spracheJetzt()
	tool, ok := FindeTool(tools, "take_pilot")
	if !ok {
		return &Fehler{
			Titel:   c.t("Das Spiel bietet das Werkzeug take_pilot nicht an."),
			WasTun:  c.t("Prüfe, ob die richtige Spiel-Erweiterung geladen ist. Öffne im Spiel die Konsole mit /mcp oder tippe „pilot guide %s“ und starte dann neu.", c.cfg.BegleiterName),
			Sprache: sprache,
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
			Titel:   c.t("Begleiter %q konnte nicht übernommen werden.", name),
			WasTun:  c.t("Prüfe, ob der Name genau so im Spiel angelegt ist. Tippe im Spiel „continue“ und drücke dann Stopp und wieder Start."),
			Technik: kurzText(err.Error(), 300),
			Sprache: sprache,
		}
	}
	if res != nil {
		fehlerText := ""
		if res.IsError {
			fehlerText = strings.TrimSpace(res.Text())
		} else if jsonErr, ok := mcpFehlerAusText(res.Text()); ok {
			fehlerText = jsonErr
		}
		if fehlerText != "" || res.IsError {
			lowErr := strings.ToLower(fehlerText)
			if spielZu(lowErr) {
				return ohneSpielstand(sprache)
			}
			if strings.Contains(lowErr, "another ai is") || strings.Contains(lowErr, "another ai tells") {
				return &Fehler{
					Titel:   c.t("Begleiter %q ist im Spiel noch mit einer anderen Sitzung verbunden.", name),
					WasTun:  c.t("Klicke im Spiel bei %q auf „Disconnect“ (oder warte einen Moment, bis die alte Verbindung getrennt ist) und dann auf „Crew verbinden“.", name),
					Sprache: sprache,
					Belegt:  true,
				}
			}
			if fehlerText == "" {
				fehlerText = res.Text()
			}
			return &Fehler{
				Titel:   c.t("Begleiter %q konnte nicht übernommen werden.", name),
				WasTun:  c.t("Prüfe, ob der Name genau so im Spiel angelegt ist. Tippe im Spiel „continue“ und drücke dann Stopp und wieder Start."),
				Technik: kurzText(fehlerText, 300),
				Sprache: sprache,
			}
		}
		// Charakter, BRAIN (how_to_think), Sprechstil (how_to_talk), Helfer-
		// bzw. Storyteller-Anweisungen aus take_pilot fuer das Modell merken.
		c.uebernommen = true
		c.buch.lerne(res.Text())
		c.merkeRedewunsch(res.Text())
		c.hatBrain = strings.Contains(res.Text(), `"how_to_think"`)
		if IstStorytellerName(name) {
			c.erz.lerne(res.Text())
			c.merkeRegie(res.Text())
			if c.gefuehrterErzaehler() {
				c.erz.regie.anfang = momentAus(res.Text())
			}
		}
		maxBriefing := 2800
		if c.kompakt() {
			maxBriefing = 1600
		}
		istStory := IstStorytellerName(name)
		if istStory {
			maxBriefing = 11000 // Figuren und Aktionen, siehe erzaehlerBriefing
		}
		if !istStory {
			c.merkeBefehlsarten(res.Text())
		}
		if c.takePilotInfo == "" {
			briefing := ""
			if c.istLokal() && !istStory {
				briefing = begleiterBriefing(res.Text(), sprache)
			}
			if !c.istLokal() {
				if briefing = wolkenBriefing(res.Text()); !c.spart() {
					briefing = volleAnleitung(res.Text())
					c.verpassteLage = ersteLage(res.Text())
				}
			}
			if briefing == "" {
				briefing = extrahiereTakePilotBriefing(res.Text(), maxBriefing)
			}
			if briefing != "" {
				c.takePilotInfo = briefing
				c.hatSpielBriefing = true
				c.istAssistent = strings.Contains(strings.ToLower(res.Text()), `"how_to_help"`)
			}
			// Fuer den Storyteller zusaetzlich story(part="actions") laden,
			// falls die Aktionsliste nicht schon im take_pilot-Briefing stand.
			if istStory && !strings.Contains(c.takePilotInfo, "ERLAUBTE AKTIONEN") {
				if storyTool, hatStory := FindeTool(tools, "story"); hatStory {
					if aRes, aErr := c.host.CallTool(ctx, storyTool.Name, map[string]any{"part": "actions"}); aErr == nil && aRes != nil && !aRes.IsError {
						if actTxt := strings.TrimSpace(kompaktesJSON(aRes.Text())); actTxt != "" {
							if !c.ungekuerzt() {
								actTxt = KuerzeText(actTxt, 2800)
							}
							c.takePilotInfo += "\nERLAUBTE AKTIONEN (act – nutze NUR diese exakten do-Namen):\n" + actTxt
						}
					}
				}
			}
		}
	}
	return nil
}

func istAbsage(ergebnis string) bool {
	_, absage := mcpFehlerAusText(ergebnis)
	return absage
}

// mcpFehlerAusText erkennt JSON-Antworten wie {"ok":false,"error":"..."},
// auch wenn der MCP-Server IsError nicht gesetzt hat.
func mcpFehlerAusText(text string) (string, bool) {
	t := strings.TrimSpace(text)
	if !strings.HasPrefix(t, "{") {
		return "", false
	}
	var payload struct {
		OK    *bool  `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(t), &payload); err != nil {
		return "", false
	}
	if payload.OK != nil && !*payload.OK {
		msg := strings.TrimSpace(payload.Error)
		if msg == "" {
			msg = t
		}
		return msg, true
	}
	return "", false
}

// warten nutzt wait mit continuous=true. Lehnt der Server das ab oder gibt es
// einen Fehler, wird auf wait mit seconds=<WarteSekunden> gewechselt.
func (c *Controller) merkeTrennung(ja bool) {
	if ja {
		c.getrennt.Store(true)
	}
}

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
			c.merkeTrennung(istTrennung(text))
			return "", errors.New(text)
		}
		if grund, ok := mcpFehlerAusText(text); ok && (istTrennung(grund) || spielZu(grund)) {
			c.merkeTrennung(istTrennung(grund))
			return "", errors.New(grund)
		}
		if namen, liste := begleiterListe(text); liste && !strings.Contains(text, `"events"`) {
			// Ohne Sitz antwortet das Spiel auf wait mit der Liste der Begleiter.
			if !slices.ContainsFunc(namen, func(n string) bool { return strings.EqualFold(n, c.cfg.BegleiterName) }) {
				c.getrennt.Store(true)
			}
			return "", errors.New("take a pilot first")
		}
		return text, nil
	}
	ergebnis := func(text string) string {
		if strings.TrimSpace(text) == "" {
			return c.t("Etwas ist im Spiel passiert.")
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
			if c.getrennt.Load() || spielZu(err.Error()) || sitzVerloren(err.Error()) {
				return "", err
			}
			c.dauerWartenAus = true
			c.protokoll("info", c.t("Dauer-Warten (wait continuous) ging nicht: %s Ich warte ab jetzt in Schritten von %d Sekunden.", kurzText(err.Error(), 160), c.cfg.WarteSekunden))
		} else {
			c.dauerWartenAus = true
			c.protokoll("info", c.t("Das Werkzeug wait kennt kein continuous. Ich warte in Schritten von %d Sekunden.", c.cfg.WarteSekunden))
		}
	}

	sekName := WaitSekundenName(waitTool)
	txt, err := aufruf(map[string]any{sekName: c.cfg.WarteSekunden})
	if err != nil {
		return "", err
	}
	return ergebnis(txt), nil
}

// modellVerwaltetQuota erkennt Anbieter-Wrapper, die die Tagesanfragen selbst
// zaehlen. Der Wrapper der Begleiter-Gruppe meldet dies nur fuer OpenRouter.
func modellVerwaltetQuota(m provider.ChatModel) bool {
	if v, ok := m.(interface{ VerwaltetQuota() bool }); ok {
		return v.VerwaltetQuota()
	}
	_, ok := m.(interface{ ManagedQuota() })
	return ok
}

// modellTurn laesst das Modell so lange arbeiten, bis es nur noch Text oder
// say liefert (hoechstens MaxModellRunden Runden).
func (c *Controller) modellTurn(ctx context.Context, history []provider.Message, modellTools []provider.ToolDef, mcpTools []mcp.Tool) ([]provider.Message, error) {
	// System-Prompt und Werkzeugliste bleiben waehrend der Sitzung stabil.
	istLokal := c.istLokal()
	istStory := IstStorytellerName(c.cfg.BegleiterName)
	voll := c.ungekuerzt()
	systemPrompt := ""
	var format json.RawMessage
	gefuehrt := istLokal && !istStory
	if gefuehrt {
		systemPrompt = SystemPromptKompakt(c.spracheJetzt(), "")
	} else if istLokal && istStory {
		systemPrompt = c.systemPromptErzaehler()
		if c.erz.schreibtBuch {
			systemPrompt, modellTools = c.systemPromptBuch(), nil
		} else if c.erz.ziel != "" {
			systemPrompt, modellTools, format = c.systemPromptFigur(), nil, redeForm
		} else {
			// Festes JSON statt Werkzeugaufruf: Das kann jedes Modell.
			format, modellTools = erzaehlWerkzeug()[0].Schema, nil
		}
	} else if istLokal && c.kompakt() && !istStory {
		systemPrompt = SystemPromptKompakt(c.spracheJetzt(), c.cfg.BegleiterName)
	} else {
		systemPrompt = SystemPromptFuerRolle(c.spracheJetzt(), c.cfg.BildschirmAnsehen, istLokal, istStory)
		if !istLokal && !istStory && c.hatSpielBriefing {
			systemPrompt = wolkenRegeln(c.spracheJetzt(), c.cfg.BildschirmAnsehen)
		}
		if voll {
			systemPrompt, modellTools = c.freieAnweisung(istStory), c.volleTools
		}
		if istStory && !istLokal {
			systemPrompt = strings.TrimRight(systemPrompt, "\n") + "\n" + regieRegeln(c.spracheJetzt())
		}
	}
	eigenerPrompt := gefuehrt || istLokal && istStory
	if !eigenerPrompt {
		systemPrompt += c.spielBriefing()
	}
	fertig := 0 // so viele Nachrichten vorn aendern sich nicht mehr
	if !istLokal && !voll {
		systemPrompt += c.wolkenZusatz()
	}
	var image *provider.Message
	nachschlagenStichwort := map[string]string{}
	letzterFehlversuch := ""
	maxRunden, maxToken := MaxModellRunden, provider.StandardMaxTokens
	if istLokal && !istStory {
		maxToken = provider.OllamaNumPredict
	}
	if istLokal && istStory {
		maxRunden = 3 // eine Szene und hoechstens zwei Verbesserungen
	}
	if !istLokal {
		// Nur ein Schutz vor Endlosschleifen: Wer nachsieht, plant und handelt,
		// braucht mehrere Runden, und eine lange Szene darf nicht abreissen.
		maxRunden, maxToken = 16, wolkeAntwort
		if istStory {
			maxToken = wolkeSzenen
		}
		if voll {
			maxRunden = volleRunden
		}
	}
	angriffRunde := -1              // in dieser Runde wurde ein Angriff zurueckgehalten
	leereSuchen := 0                // am Stueck, sonst sucht eine frei spielende lokale KI endlos weiter
	erinnert := false               // schon gemahnt, dem Spieler zu antworten
	nurVertroestet := false         // zuletzt nur gesagt, dass er nachsieht
	umgesehen := 0                  // so viele Runden am Stueck sah sich der Storyteller nur um
	gefunkt, zumBefehl := false, "" // schon gesprochen; was er zum letzten gelungenen Befehl schrieb
	for runde := 0; runde < maxRunden; runde++ {
		if ctx.Err() != nil {
			return history, nil
		}
		maxMsg, maxZ := VerlaufMaxNachrichten, ToolErgebnisMaxZeichen
		if c.spart() {
			maxMsg = sparVerlauf
		}
		vorherZeichen := gesamtZeichen(history)
		if voll {
			if runde == 0 {
				n := len(history)
				if history = c.mitFrueherem(history, imGedaechtnis(history, c.gedaechtnis())); len(history) < n {
					c.wolkeLog = nil // die weggefallenen Zeilen darf das Spiel wieder nennen
					c.notiere("verlauf", map[string]any{"was": "gekürzt", "vorher": n, "nachher": len(history)})
				}
			}
			fertig = len(history)
		} else if !istLokal {
			// Gekuerzt wird nur vor der ersten Runde und dann gleich auf einmal: Jeder
			// Schnitt am Anfang kostet den Rabatt fuer das schon Gelesene.
			if runde == 0 && len(history) > 2*maxMsg {
				history = c.kuerzeGespraech(history, maxMsg)
				c.wolkeLog = nil // die weggefallenen Zeilen darf das Spiel wieder nennen
			}
			if runde == 0 {
				fertig = len(history) - 1
			}
		} else if !gefuehrt {
			history = TrimHistory(history, maxMsg, maxZ)
		} else if len(history) > VerlaufMaxNachrichten+6 {
			// In grossen Schritten kuerzen: Bei jedem Schnitt liest ein lokales
			// Modell den Verlauf neu ein.
			history = TrimHistory(history, 8, maxZ)
		}
		if gespart := vorherZeichen - gesamtZeichen(history); gespart > 0 {
			c.gespartZeichen += gespart
		}

		dienst := c.cfg.Anbieter
		if c.funk.dran {
			dienst = "ollama"
		} else {
			c.haushalt.zaehle(!c.aktuelleAnfrageChat)
			if !modellVerwaltetQuota(c.model) {
				c.zaehleAnfrage()
			}
		}
		messages := history
		if gefuehrt {
			messages = c.gefuehrteNachrichten(history)
		}
		if image != nil && voll {
			history = append(history, *image)
			messages, fertig, image = history, len(history), nil
		} else if image != nil {
			messages = append(append([]provider.Message(nil), history...), *image)
			image = nil
		}
		c.protokoll("info", c.t("Anfrage an Anbieter %s geschickt (Modell %s).", dienst, c.aktuellesModell()))
		gefragt := time.Now()
		req := provider.Request{
			System:      systemPrompt,
			Messages:    messages,
			Tools:       modellTools,
			Format:      format,
			Temperature: provider.StandardTemperatur,
			MaxTokens:   maxToken,
			Fertig:      fertig,
			Denken:      voll,
		}
		req.DenkKurz = !istLokal && !voll && c.aktuelleAnfrageChat
		if voll {
			req.Temperature = 0 // so, wie der Dienst es fuer das Modell vorsieht
		}
		if c.cfg.LokalFrei && !istStory {
			req.Messages = ohneAlteGedanken(messages)
		}
		denkt, genug := c.bisZumFunkspruch(ctx)
		antwort, err := c.modell().Chat(mitschnitt.MitHerkunft(denkt, c.cfg.BegleiterName, zweckDerRunde(istStory, c.erz.ziel), runde+1), req)
		c.notiereKI(zweckDerRunde(istStory, c.erz.ziel), runde+1, req, antwort, err, gefragt)
		gestoert := denkt.Err() != nil
		genug()
		if err != nil {
			if ctx.Err() != nil || gestoert {
				return history, nil // gleich kommt der Funkspruch
			}
			// Eine einzelne missglueckte Anfrage (z. B. ein vom Dienst abgelehnter
			// Werkzeugaufruf) beendet den Abend nicht; der Verlauf beginnt neu.
			if verschluckt(err) && c.aussetzer < 3 {
				c.funkpause(ctx, err, mcpTools)
				return nil, nil
			}
			if voruebergehend(err) {
				c.funkpause(ctx, err, mcpTools)
				return history, nil
			}
			return history, anbieterFehlerSprache(err, c.spracheJetzt())
		}
		if !c.funk.dran {
			c.aussetzer, c.pauseBis = 0, time.Time{}
		}
		if antwort == nil {
			return history, &Fehler{
				Titel:   c.t("Der Anbieter hat keine Antwort geliefert."),
				WasTun:  c.t("Prüfe den Anbieter und das Modell und starte den Begleiter neu."),
				Sprache: c.spracheJetzt(),
			}
		}

		if antwort.OhneDenken && !c.denkenGemeldet {
			c.denkenGemeldet = true
			c.protokoll("info", c.t("Der KI-Dienst nimmt das Nachdenken bei diesem Modell nicht an. Es antwortet ohne."))
		}
		if voll && antwort.FinishReason == "length" && len(antwort.ToolCalls) == 0 {
			c.protokoll("info", c.t("Die Antwort des Modells war zu lang und wurde vom KI-Dienst abgeschnitten."))
		}
		c.sitzungToken += antwort.Usage.InputTokens + antwort.Usage.OutputTokens
		c.mu.Lock()
		c.anzeigeToken = c.sitzungToken
		c.anzeigeGespart = c.gespartZeichen / 4
		c.stand++
		c.mu.Unlock()
		if istStory && istLokal && len(antwort.ToolCalls) == 0 {
			if tc, ok := c.alsFunkspruch(antwort.Text); ok {
				antwort.Text, antwort.ToolCalls = "", []provider.ToolCall{tc}
			}
		}
		if gefuehrt && c.nachgeplappert(antwort) {
			// Ohne den alten Verlauf hat das Modell nichts mehr zum Abschreiben.
			c.protokoll("info", c.t("Der Begleiter hat nur einen alten Spruch wiederholt und denkt noch einmal neu nach."))
			for i := len(history) - 1; i >= 0; i-- {
				if history[i].Role == "user" {
					history = history[i : i+1 : i+1]
					break
				}
			}
			continue
		}
		sparHinweis := ""
		if c.gespartZeichen >= 400 {
			sparHinweis = c.t(" · Sitzung: %d Token (~%d Token gespart)", c.sitzungToken, c.gespartZeichen/4)
		}
		c.protokoll("info", c.t("Antwort erhalten: Modell %s hat geantwortet%s%s.", c.aktuellesModell(), tokenHinweis(antwort.Usage, c.spracheJetzt()), sparHinweis))

		// Nachschlage-Ergebnisse bleiben nicht im Verlauf: sobald das Modell
		// sie in der naechsten Runde benutzt hat, wird nur die Notiz behalten.
		if !voll {
			ersetzeNachschlagenNotizen(history, nachschlagenStichwort)
		}

		history = append(history, provider.Message{
			Role:      "assistant",
			Content:   antwort.Text,
			ToolCalls: antwort.ToolCalls,
			Spur:      antwort.Spur,
		})

		if len(antwort.ToolCalls) == 0 {
			if !voll {
				ersetzeNachschlagenNotizen(history, nachschlagenStichwort)
			}
			text := strings.TrimSpace(antwort.Text)
			if c.cfg.LokalFrei && !istStory && (!gefunkt || nurVertroestet) && c.funkeText(ctx, zumBefehl, text, mcpTools, &image) {
				return history, nil
			}
			if c.cfg.LokalFrei && !istStory && (!gefunkt || nurVertroestet) && !erinnert && c.aktuelleAnfrageChat {
				erinnert = true
				history = append(history, provider.Message{Role: "user", Content: c.t("Der Spieler hat dich angesprochen und noch keine Antwort von dir bekommen. Antworte ihm jetzt mit say.")})
				continue
			}
			if istStory {
				if text != "" && runde == 0 {
					c.protokoll("info", c.t("Storyteller hat nur Text geschrieben – fordere Werkzeug-Aufruf (act) an."))
					history = append(history, provider.Message{
						Role:    "user",
						Content: "Du hast nur Text geschrieben, aber kein Werkzeug aufgerufen. Der Spieler sieht deinen Text nicht! Rufe jetzt das Werkzeug act mit actions: [{\"do\": ...}] auf, damit die Figur im Spiel antwortet oder handelt. Ist gerade nichts zu tun, rufe wait auf.",
					})
					continue
				}
				if text != "" {
					c.protokoll("info", c.t("Storyteller-Runde ohne Werkzeug beendet: %s", kurzText(text, 240)))
				} else {
					c.protokoll("info", c.t("Storyteller-Runde beendet."))
				}
			} else if gefuehrt && c.zusageOhneTat(text, mcpTools) {
				c.gemahnt, c.gemahntSchiff = true, c.gehandelt
				c.protokoll("info", c.t("Zusage ohne Befehl erkannt, der Begleiter soll erst handeln: %s", kurzText(text, 160)))
				history = append(history[:len(history)-1], provider.Message{Role: "user", Content: c.mahnung()})
				continue
			} else if istLokal && c.aktuelleAnfrageChat && !c.nurAufAnfrage && text != "" && !strings.HasPrefix(text, "{") && !istStillWort(text) {
				if _, hatSay := FindeTool(mcpTools, "say"); hatSay {
					argJSON, _ := json.Marshal(map[string]string{"text": KuerzeText(text, 600)})
					_ = c.fuehreToolAus(ctx, provider.ToolCall{ID: "auto-say", Name: "say", Arguments: string(argJSON)}, mcpTools, &image)
				} else {
					c.protokoll("gedanke", c.t("Text des Modells ohne say (wird nicht gesagt, nur protokolliert): %s", kurzText(text, 600)))
				}
			} else if gefuehrt && !c.nurAufAnfrage && reSayAlsText.MatchString(text) {
				// Das Modell wollte funken und hat den Aufruf nur als Text geschrieben.
				if _, hatSay := FindeTool(mcpTools, "say"); hatSay {
					argJSON, _ := json.Marshal(map[string]string{"text": KuerzeText(text, 600)})
					_ = c.fuehreToolAus(ctx, provider.ToolCall{ID: "auto-say", Name: "say", Arguments: string(argJSON)}, mcpTools, &image)
				}
			} else if text != "" {
				c.protokoll("gedanke", c.t("Text des Modells ohne say (wird nicht gesagt, nur protokolliert): %s", kurzText(text, 600)))
			} else {
				c.protokoll("info", c.t("Das Modell hat nichts gesagt und kein Werkzeug aufgerufen."))
			}
			return history, nil
		}

		nurSay := true
		// Befehl und Bestaetigung in einer Antwort: fertig, keine weitere Anfrage.
		hatSay, sonstiges, gescheitert, schlaegtNach := false, false, false, false
		gesagt := ""
		nurAct := istStory && len(antwort.ToolCalls) > 0
		if nurSehen := istStory && !slices.ContainsFunc(antwort.ToolCalls, func(tc provider.ToolCall) bool { return !strings.EqualFold(strings.TrimSpace(tc.Name), "see") }); nurSehen {
			umgesehen++
		} else {
			umgesehen = 0
		}
		if umgesehen > umsehenSchluss {
			c.protokoll("info", c.t("Der Storyteller sieht sich nur um und hört für jetzt auf."))
			return history[:len(history)-1], nil
		}
		assistent := len(history) - 1
		wartet, actGescheitert := false, false
		for tcIdx, tc := range antwort.ToolCalls {
			c.sayErsatz = ""
			if istStory && !istLokal {
				tc = c.alsAct(tc)
				history[assistent].ToolCalls[tcIdx] = tc
			}
			tName := strings.TrimSpace(tc.Name)
			if !istLokal && (strings.EqualFold(tName, "wait") || istStory && leererAkt(tc)) {
				hinweis := "Wingvox wartet. Das nächste Ereignis kommt als neue Nachricht."
				if wartet = !gescheitert && !actGescheitert; wartet && c.cfg.LokalFrei && !istStory {
					if !gefunkt && c.funkeText(ctx, zumBefehl, antwort.Text, mcpTools, &image) {
						gefunkt = true
					} else if c.aktuelleAnfrageChat && (!gefunkt || nurVertroestet) && !erinnert {
						wartet, erinnert = false, true
						hinweis = "Noch nicht gewartet: Der Spieler hat dich angesprochen und noch keine Antwort von dir bekommen. Antworte ihm jetzt mit say, mit dem, was du herausgefunden hast. Danach wait."
					}
				}
				if gescheitert || actGescheitert {
					// Die Absage soll das Modell noch sehen, bevor die Runde endet.
					hinweis = "Noch nicht gewartet: Der Befehl davor ging nicht. Lies die Antwort des Spiels und löse es anders oder sag dem Spieler ehrlich, warum es nicht geht. Danach wait."
				}
				history = append(history, provider.Message{Role: "tool", ToolCallID: tc.ID, Name: tc.Name, Content: c.t(hinweis)})
				continue
			}
			if !strings.EqualFold(tName, "say") {
				nurSay = false
			} else if (gefuehrt || c.cfg.LokalFrei) && gescheitert {
				// Die Bestaetigung waere falsch, der Befehl davor kam nicht an.
				history = append(history, provider.Message{Role: "tool", ToolCallID: tc.ID, Name: tc.Name,
					Content: c.t("Noch nicht gesprochen: Der Befehl davor ging nicht. Versuche es noch einmal oder sag ehrlich, warum es nicht geht.")})
				continue
			} else if gefuehrt {
				if gesagt := sayRohtext(tc.Arguments); c.zusageOhneTat(gesagt, mcpTools) {
					c.gemahnt, c.gemahntSchiff = true, c.gehandelt
					nurSay = false
					c.protokoll("info", c.t("Zusage ohne Befehl erkannt, der Begleiter soll erst handeln: %s", kurzText(gesagt, 160)))
					if len(antwort.ToolCalls) == 1 {
						// Der Fehlversuch bleibt nicht im Verlauf, sonst ahmt ihn das Modell den ganzen Abend nach.
						history = append(history[:assistent], provider.Message{Role: "user", Content: c.mahnung()})
						continue
					}
					history = append(history, provider.Message{Role: "tool", ToolCallID: tc.ID, Name: tc.Name,
						Content: c.mahnung()})
					continue
				}
			}
			if !strings.EqualFold(tName, "act") {
				nurAct = false
			}
			if c.angriffNurGefragt(tc, angriffRunde, runde) {
				angriffRunde, gescheitert = runde, true
				c.protokoll("info", c.t("Angriff zurückgehalten, der Spieler hat vielleicht nur gefragt."))
				history = append(history, provider.Message{Role: "tool", ToolCallID: tc.ID, Name: tc.Name, Content: c.t("Noch nicht befohlen. Der Spieler hat gefragt: „%s“ Will er nur deine Meinung, gib keinen Befehl und sag ihm deine Einschätzung. Will er den Angriff wirklich, gib den Befehl noch einmal.", c.frage)})
				continue
			}
			if umgesehen > umsehenRunden {
				history = append(history, provider.Message{Role: "tool", ToolCallID: tc.ID, Name: tc.Name,
					Content: c.t("Hinweis von Wingvox: Du hast dich genug umgesehen, see ist für diese Runde zu Ende. Handle jetzt mit act. Fehlt noch der Plan der Geschichte, schreib zuerst ihn (do: plan).")})
				continue
			}
			ergebnis := c.fuehreToolAus(ctx, tc, mcpTools, &image)
			// Im Verlauf steht nur, was wirklich gesprochen wurde – sonst ahmt
			// das Modell seine eigenen Floskeln nach.
			if c.sayErsatz != "" {
				history[assistent].ToolCalls[tcIdx].Arguments = c.sayErsatz
			}
			if strings.EqualFold(tName, "act") && (strings.Contains(ergebnis, `"ok":false`) || strings.Contains(ergebnis, `"ok": false`) || strings.HasPrefix(ergebnis, "Fehler:")) {
				nurAct, actGescheitert = false, true
			}
			if strings.Contains(ergebnis, c.t(regieGegnerFehlen)) {
				nurAct, actGescheitert = false, true // erst die Gegner, dann warten
			}
			switch strings.ToLower(tName) {
			case "say":
				hatSay, gefunkt = true, true
				gesagt = sayRohtext(tc.Arguments)
			case "order":
				if c.uebergangen {
					c.uebergangen = false // ausgenommenes Schiff, der Rest zaehlt
				} else if c.befehlGescheitert(ergebnis) {
					sonstiges, gescheitert = true, true
				} else if t := strings.TrimSpace(antwort.Text); t != "" {
					zumBefehl = t
				}
			default:
				sonstiges = true
			}
			if strings.EqualFold(tName, "nachschlagen") {
				nachschlagenStichwort[tc.ID] = stichwortAusArgumenten(argumentAlsMap(tc.Arguments))
			}
			if c.cfg.LokalFrei && !istStory {
				if !slices.Contains([]string{"say", "order", "show"}, strings.ToLower(tName)) {
					schlaegtNach = true // „ich sehe nach“ ist noch nicht die Antwort
				}
				if leereSuche(tName, ergebnis) {
					leereSuchen++
				} else {
					leereSuchen = 0
				}
				if leereSuchen >= sucheHinweisAb {
					ergebnis += "\n" + c.t("Das Handbuch hat dazu nichts. Such nicht weiter, antworte jetzt mit dem, was du weißt, und sag ehrlich, was du nicht weißt.")
				}
			}
			history = append(history, provider.Message{
				Role:       "tool",
				ToolCallID: tc.ID,
				Name:       tc.Name,
				Content:    ergebnis,
			})
			if ctx.Err() != nil || c.getrennt.Load() {
				return history, nil
			}
		}
		if hatSay {
			nurVertroestet = schlaegtNach
		}
		if leereSuchen >= sucheSchlussAb {
			c.protokoll("info", c.t("Der Begleiter sucht im Handbuch im Kreis und hört auf."))
			if _, da := FindeTool(mcpTools, "say"); da && c.aktuelleAnfrageChat && !gefunkt {
				c.sprich(ctx, mcpTools, c.t("Dazu finde ich nichts. Das weiß ich leider nicht."))
			}
			return history[:assistent], nil
		}
		if c.cfg.LokalFrei && !istStory && hatSay && !gescheitert && !schlaegtNach && c.freiFertig(gesagt) {
			return history, nil
		}
		if voll && !wartet {
			continue // das Modell sagt selbst, wann es fertig ist
		}
		if wartet {
			if !voll {
				ersetzeNachschlagenNotizen(history, nachschlagenStichwort)
			}
			return history, nil
		}
		if !istLokal && !istStory && nurSay && runde == 0 && c.frage != "" {
			continue // „say your line first, then act“: Auf den Satz darf noch die Tat folgen
		}
		if istStory && istLokal && c.erz.verstummt {
			return history, nil // die Figur ist tot, gleich spricht eine andere
		}
		if gefuehrt && gescheitert {
			// Wer zweimal genau dasselbe Unmoegliche versucht, versucht es auch ein drittes Mal.
			dieser := fmt.Sprint(antwort.ToolCalls)
			if dieser == letzterFehlversuch {
				c.protokoll("info", c.t("Derselbe Befehl ging zweimal nicht, der Begleiter gibt auf."))
				if _, da := FindeTool(mcpTools, "say"); da && c.aktuelleAnfrageChat {
					c.sprich(ctx, mcpTools, c.t("Das bekomme ich gerade nicht hin. Sag es mir bitte noch einmal anders."))
				}
				return history[:assistent], nil
			}
			letzterFehlversuch = dieser
		}
		if gefuehrt && !gescheitert {
			c.ergaenzeFlotte(ctx, mcpTools)
			// Befehl gegeben und den Satz dazu gleich mitgeschrieben: Den Satz
			// funken und fertig, statt dieselbe Frage noch einmal zu stellen.
			if text := strings.TrimSpace(antwort.Text); text != "" && c.gehandelt && !hatSay && !sonstiges && c.aktuelleAnfrageChat &&
				!c.nurAufAnfrage && len(c.offeneSchiffe()) == 0 && !strings.ContainsAny(text, "{}[]") && !istStillWort(text) {
				if _, da := FindeTool(mcpTools, "say"); da {
					argJSON, _ := json.Marshal(map[string]string{"text": KuerzeText(text, 600)})
					_ = c.fuehreToolAus(ctx, provider.ToolCall{ID: "auto-say", Name: "say", Arguments: string(argJSON)}, mcpTools, &image)
					ersetzeNachschlagenNotizen(history, nachschlagenStichwort)
					return history, nil
				}
			}
		}
		if istStory && c.erz.festgefahren {
			c.protokoll("info", c.t("Dieselbe Szene ging zweimal nicht. Der Storyteller wartet auf das nächste Ereignis."))
			c.erz.festgefahren = false
			return history, nil
		}
		if nurSay || nurAct || (hatSay && !sonstiges) {
			ersetzeNachschlagenNotizen(history, nachschlagenStichwort)
			return history, nil
		}
	}
	if !voll {
		ersetzeNachschlagenNotizen(history, nachschlagenStichwort)
	}
	c.protokoll("info", c.t("Nach %d Modell-Runden war das Modell noch nicht fertig. Ich warte auf das nächste Ereignis.", maxRunden))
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
	heute := time.Now().Format("2006-01-02")
	pfad := c.konfigurationspfad()
	c.mu.Lock()
	dienst := c.cfg.Anbieter
	if c.cfg.AnfragenDatum != heute {
		c.cfg.AnfragenDatum = heute
		c.cfg.AnfragenHeute = 0
	}
	c.cfg.AnfragenHeute++
	c.stand++
	c.mu.Unlock()
	// Jeder Dienst hat seinen eigenen Tageszaehler. AnfragenHeute in der Datei
	// gehoert allein OpenRouter, sonst frisst ein Dienst das Limit des anderen.
	if strings.TrimSpace(pfad) != "" {
		if n, err := config.ZaehleDienst(pfad, heute, dienst); err == nil {
			c.mu.Lock()
			c.cfg.AnfragenHeute = n
			c.mu.Unlock()
		}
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
		c.aenderungen = wissen.Aenderungen(spielOrdner)
		if n := wissen.SpielordnerEinlesen(idx, spielOrdner); n > 0 {
			geaendert = true
			c.protokoll("info", c.t("Lokales Handbuch: %d Abschnitt(e) aus dem Spielordner eingelesen.", n))
		}
	}

	tool, ok := FindeTool(tools, "handbook")
	if ok && !IstStorytellerName(c.cfg.BegleiterName) {
		if c.seiten = c.liesHandbuch(ctx, tool); len(c.seiten) > 0 {
			idx.Ersetzen(c.seiten)
			geaendert = true
			c.protokoll("info", c.t("Handbuch des Spiels gelesen: %d Seiten.", len(c.seiten)))
		}
	}
	if ok && len(idx.Abschnitte) == 0 {
		args := wissen.HandbuchUebersichtsArgumente(tool.InputSchema)
		res, err := c.host.CallTool(ctx, tool.Name, args)
		if err == nil && res != nil && !res.IsError {
			if n := idx.Einlesen(res.Text()); n > 0 {
				geaendert = true
				c.protokoll("info", c.t("Lokales Handbuch: %d Abschnitt(e) vom Spiel übernommen.", n))
			}
		}
	}
	if geaendert {
		_ = idx.Speichern(pfad)
	}
	c.handbuch = idx
	c.handbuchPfad = pfad
	if len(idx.Abschnitte) > 0 {
		c.protokoll("info", c.t("Lokales Nachschlagewerk bereit: %d Abschnitt(e).", len(idx.Abschnitte)))
	} else {
		c.protokoll("info", c.t("Lokales Nachschlagewerk ist noch leer; das Handbuch wird beim ersten Nachschlagen geholt."))
	}
}

// handbuchFuer sucht zur Frage des Spielers einen Abschnitt. Fehlt er, wird
// einmal das Handbuch des Spiels gefragt und das Ergebnis behalten: So waechst
// mit jeder Spielrunde das eigene Wissen, ganz ohne KI-Anfrage.
func (c *Controller) handbuchFuer(ctx context.Context, frage string, tools []mcp.Tool) string {
	if treffer := c.handbuch.Durchsuchen(frage); treffer != "" {
		return treffer
	}
	begriffe := wissen.Suchbegriffe(frage)
	tool, ok := FindeTool(tools, "handbook")
	if !ok || begriffe == "" || c.gefragt[begriffe] {
		return c.handbuchAntwort[begriffe]
	}
	if c.gefragt == nil {
		c.gefragt, c.handbuchAntwort = map[string]bool{}, map[string]string{}
	}
	c.gefragt[begriffe] = true
	res, err := c.host.CallTool(ctx, tool.Name, wissen.HandbuchSuchArgumente(tool.InputSchema, begriffe))
	if err != nil || res == nil || res.IsError {
		return ""
	}
	// Das Spiel sucht ueber alle Seiten und kennt die besten Treffer selbst.
	seiten := handbuchSeiten(res.Text())
	c.handbuchAntwort[begriffe] = seiten
	if c.handbuch.Einlesen(res.Text()) == 0 {
		return seiten
	}
	if err := c.handbuch.Speichern(c.handbuchPfad); err != nil {
		c.protokoll("info", c.t("Handbuch konnte nicht gespeichert werden: %s", err.Error()))
	}
	if treffer := c.handbuch.Durchsuchen(frage); treffer != "" {
		return treffer
	}
	return seiten
}

// handbuchSeiten nimmt die zwei besten Seiten aus der Antwort des Spiels.
func handbuchSeiten(raw string) string {
	var doc struct {
		Controls []string                       `json:"controls"`
		Pages    []struct{ Title, Text string } `json:"pages"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return ""
	}
	var teile []string
	for _, s := range doc.Pages[:min(2, len(doc.Pages))] {
		teile = append(teile, s.Title+": "+KuerzeText(s.Text, 280))
	}
	n := 0
	for _, taste := range doc.Controls {
		if n < 4 && !strings.Contains(taste, "Alternativ") {
			teile, n = append(teile, taste), n+1
		}
	}
	return strings.Join(teile, "\n")
}

// nachschlagen sucht zuerst lokal. Ist der Index leer, wird ausnahmsweise das
// Spiel-Werkzeug handbook aufgerufen, lokal ergaenzt und erneut gesucht.
func (c *Controller) nachschlagen(ctx context.Context, stichwort string, tools []mcp.Tool) string {
	stichwort = strings.TrimSpace(stichwort)
	if stichwort == "" {
		stichwort = "Übersicht"
	}
	if reNeuerung.MatchString(stichwort) || reNummer.MatchString(stichwort) {
		if text := c.neuerungenZu(stichwort); text != "" {
			return text
		}
	}
	if c.handbuch == nil {
		c.handbuch = wissen.Laden(wissen.PfadNeben(c.konfigurationspfad()))
	}
	if c.handbuch != nil && len(c.handbuch.Abschnitte) > 0 {
		if treffer := c.handbuch.Durchsuchen(stichwort); strings.TrimSpace(treffer) != "" {
			return treffer
		}

	}

	lokalVorhanden := c.handbuch != nil && len(c.handbuch.Abschnitte) > 0
	tool, ok := FindeTool(tools, "handbook")
	if !ok {
		if lokalVorhanden {
			return "Kein passender Abschnitt im lokalen Handbuch gefunden."
		}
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
		if lokalVorhanden {
			return "Kein passender Abschnitt im lokalen Handbuch gefunden."
		}
		return "Das Handbuch konnte nicht geladen werden."
	}
	roh := res.Text()
	if n := c.handbuch.Einlesen(roh); n > 0 {
		_ = c.handbuch.Speichern(c.handbuchPfad)
	}
	if treffer := c.handbuch.Durchsuchen(stichwort); strings.TrimSpace(treffer) != "" {
		return treffer
	}
	if lokalVorhanden {
		return "Kein passender Abschnitt im lokalen Handbuch gefunden."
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
	m := strings.TrimSpace(c.modell().ActiveModel())
	if m == "" {
		return c.t("(wird gewählt)")
	}
	return m
}

func tokenHinweis(u provider.Usage, sprache string) string {
	if u.InputTokens == 0 && u.OutputTokens == 0 {
		return ""
	}
	if u.CachedTokens > 0 {
		return texte.T(sprache, " (%d Eingabe-Token, davon %d vergünstigt, %d Ausgabe-Token)", u.InputTokens, u.CachedTokens, u.OutputTokens)
	}
	return texte.T(sprache, " (%d Eingabe-, %d Ausgabe-Token)", u.InputTokens, u.OutputTokens)
}

// fuehreToolAus prueft die Werkzeug-Erlaubnis erneut, ruft das Werkzeug auf
// und schreibt das Ergebnis ins Protokoll. Antworten ueber say werden mit
// "Begleiter sagt:" protokolliert; Modelltext ohne say nur als Gedanke.
func (c *Controller) fuehreToolAus(ctx context.Context, tc provider.ToolCall, mcpTools []mcp.Tool, image **provider.Message) string {
	name := strings.TrimSpace(tc.Name)
	istStory := IstStorytellerName(c.cfg.BegleiterName)
	if !istStory && (strings.EqualFold(name, "story") || strings.EqualFold(name, "see") || strings.EqualFold(name, "act")) {
		c.protokoll("info", c.t("Werkzeug %s gehört zu einer anderen Rolle – Hinweis an das Modell gegeben.", name))
		return c.t("Das Werkzeug %s gehört zu einer anderen Rolle und ist für %s nicht verfügbar. Nutze stattdessen say, show, state, missions, order oder nachschlagen.", name, c.cfg.BegleiterName)
	}
	showErlaubt := !c.hatSpielBriefing || c.istAssistent
	erlaubt := ErlaubteToolsFuerRolleUndShow(mcpTools, c.cfg.BildschirmAnsehen, istStory, showErlaubt)
	if c.ungekuerzt() {
		erlaubt = volleWerkzeuge(mcpTools, c.cfg.BildschirmAnsehen, istStory)
	}
	tool, ok := FindeTool(erlaubt, name)
	if !ok {
		c.protokoll("info", c.t("Werkzeug %q ist gesperrt oder unbekannt und wird nicht ausgeführt.", name))
		return c.t("Dieses Werkzeug ist nicht erlaubt oder unbekannt.")
	}
	args := argumentAlsMap(tc.Arguments)
	// Jede MCP-Verbindung gehoert genau einem Begleiter. Falls das Modell
	// versehentlich einen Schiffsnamen (z. B. "Wayfarer") ins optionale
	// pilot-Feld schreibt, korrigieren wir es auf den eigenen Begleiter.
	if pVal, hatPilot := args["pilot"]; hatPilot {
		if ps, ok := pVal.(string); ok && strings.TrimSpace(ps) != "" && !strings.EqualFold(strings.TrimSpace(ps), strings.TrimSpace(c.cfg.BegleiterName)) {
			args["pilot"] = c.cfg.BegleiterName
		}
	}
	if strings.EqualFold(tool.Name, "nachschlagen") {
		stichwort := stichwortAusArgumenten(args)
		ergebnis := c.nachschlagen(ctx, stichwort, mcpTools)
		c.protokoll("aktion", c.t("Lokales Nachschlagen: %s", kurzText(stichwort, 160)))
		return ergebnis
	}
	istSay := strings.EqualFold(tool.Name, "say")
	istAct := istStory && strings.EqualFold(tool.Name, "act")
	if istAct {
		if !c.istLokal() {
			c.sucheRegie(args["actions"])
		}
		problem := c.richteAktionen(args)
		if liste, ok := args["actions"].([]any); ok && problem == "" && c.istLokal() {
			if liste, problem = c.haelteHilfswort(liste); problem == "" {
				if args["actions"] = liste; len(liste) == 0 {
					problem = c.t("Der Spruch bestand nur aus einem Versprechen, das niemand hält. Antworte ehrlich, dass keine Schiffe kommen.")
				}
			}
		}
		if problem != "" {
			c.erz.festgefahren = c.erz.letzterFehler == problem
			c.erz.letzterFehler = problem
			c.protokoll("info", c.t("Der Storyteller verbessert seine Szene: %s", problem))
			return c.t("Fehler: %s", problem)
		}
		if !c.istLokal() {
			if problem := c.richteRegie(ctx, mcpTools, args); problem != "" {
				c.protokoll("info", c.t("Der Storyteller verbessert seine Szene: %s", kurzText(problem, 240)))
				return c.t("Fehler: %s", problem)
			}
		}
	}
	if c.istLokal() && !istStory {
		if strings.EqualFold(tool.Name, "look") && !c.aktuelleAnfrageChat {
			return c.t("Schau nur auf den Bildschirm, wenn der Spieler dich darum bittet.")
		}
		if problem := c.pruefeArgumente(tool, args); problem != "" && !istSay {
			c.protokoll("info", c.t("Eingabe für %s passt nicht (%s), der Begleiter korrigiert sie.", tool.Name, problem))
			return c.t("Nicht ausgeführt.") + " " + c.t("%s. Rufe %s noch einmal mit richtigen Werten auf.", problem, tool.Name)
		}
		if halt := c.pruefeBefehl(tool, args); halt != "" {
			return halt
		}
		if halt := c.verkaufe(ctx, tool, args, mcpTools); halt != "" {
			return halt
		}
		if strings.EqualFold(tool.Name, "order") && (c.gegeben[befehlsKennung(args)] ||
			!c.aktuelleAnfrageChat && c.laufend[fmt.Sprint(args["ship"])] == befehlsKennung(args)) {
			// Das Spiel stellt jeden gleichen Befehl hinten an, statt ihn zu ersetzen.
			c.protokoll("info", c.t("Gleicher Befehl wie zuvor, er wird nicht doppelt gegeben."))
			return c.t("Dieser Befehl läuft schon. Bestätige ihn nur noch mit einem kurzen say.")
		}
	}
	if istSay && c.sprachMitAnderem != "" {
		c.protokoll("info", c.t("Nicht gesprochen, der Spieler sprach mit %s.", c.sprachMitAnderem))
		return c.t("Nicht gesprochen: Der Spieler sprach mit %s, nicht mit dir. Sage jetzt nichts mehr.", c.sprachMitAnderem)
	}
	if istSay {
		var sayRaw string
		if k := SayArgumentName(tool); k != "" {
			if s, ok := args[k].(string); ok {
				sayRaw = strings.TrimSpace(s)
			}
		} else if s, ok := args["text"].(string); ok {
			sayRaw = strings.TrimSpace(s)
		}
		if sayRaw != "" {
			jetzt := time.Now()
			normSay := NormalisiereText(sayRaw)
			// Auf einen neuen Befehl darf wieder „Verstanden“ kommen.
			c.mu.Lock()
			neueFrage := c.aktuelleAnfrageChat && c.lastEvent.After(c.letztesSayZeit)
			c.mu.Unlock()
			if c.istLokal() && normSay == c.letztesSayNorm && !neueFrage && jetzt.Sub(c.letztesSayZeit) < 30*time.Second {
				c.protokoll("info", c.t("Gleiche Aussage wie vor wenigen Sekunden – nicht doppelt gesprochen."))
				return c.t("Bereits gesagt.")
			}
			spruchText, grund := c.pruefeFunkspruch(sayRaw, jetzt)
			feld := SayArgumentName(tool)
			if feld == "" {
				feld = "text"
			}
			if grund != "" {
				c.sayErsatz = sayArgumente(feld, "…")
				c.protokoll("info", c.t("Nicht gesprochen (%s): %s", c.t(grund), kurzText(sayRaw, 160)))
				return c.t("Nicht gesprochen. Sage jetzt nichts mehr.")
			}
			if c.istLokal() && !istStory && tc.ID != eigenerSpruch {
				spruchText = c.knappeAntwort(spruchText)
			}
			args[feld] = spruchText
			c.sayErsatz = sayArgumente(feld, spruchText)
		}
	}

	gerufen := time.Now()
	res, err := c.host.CallTool(ctx, tool.Name, args)
	c.pruefeStocken(tool.Name, time.Since(gerufen))
	if err != nil {
		if ctx.Err() != nil {
			return c.t("Abgebrochen.")
		}
		c.protokoll("fehler", c.t("Werkzeug %s meldete einen Fehler: %s", tool.Name, kurzText(err.Error(), 200)))
		return c.t("Fehler beim Werkzeug %s: %s", tool.Name, SaubereToolErgebnis(err.Error(), ToolErgebnisMaxZeichen))
	}
	if res == nil {
		return ""
	}
	if image != nil && !res.IsError && c.cfg.BildschirmAnsehen && strings.EqualFold(tool.Name, "look") {
		if !c.modellKannBilderSehen() {
			c.protokoll("info", c.t("Dieses Modell kann keine Spiel-Bilder sehen. Spielbilder werden deshalb weggelassen."))
		} else {
			for _, part := range res.Content {
				if part.Type != "image" {
					continue
				}
				if len(part.Data) > 8<<20 {
					c.protokoll("info", c.t("Spielbild wurde weggelassen: Bild ist groesser als 8 MB."))
					continue
				}
				daten, mime, cerr := KomprimiereBildBase64(part.Data)
				if cerr != nil {
					c.protokoll("info", c.t("Spielbild wurde weggelassen: %s", cerr.Error()))
					continue
				}
				*image = &provider.Message{Role: "user", Content: "Spielansicht (look)", Image: daten, MIME: mime}
				break
			}
		}
	}
	text := strings.TrimSpace(res.Text())
	jsonErrText, hatJSONErr := mcpFehlerAusText(text)
	if (res.IsError || hatJSONErr) && !strings.EqualFold(tool.Name, "take_pilot") {
		pruefText := strings.ToLower(text + " " + jsonErrText)
		istStory := IstStorytellerName(c.cfg.BegleiterName)
		pilotLow := strings.ToLower(strings.TrimSpace(c.cfg.BegleiterName))
		istBegleiterSessionVerloren := strings.Contains(pruefText, "you are not begleiter") ||
			(pilotLow != "" && strings.Contains(pruefText, "you are not "+pilotLow))
		istAndereRolle := strings.Contains(pruefText, "you are not ") && !istBegleiterSessionVerloren
		if (!istStory && strings.EqualFold(tool.Name, "act") && (strings.Contains(pruefText, "storyteller") || strings.Contains(pruefText, "take a pilot first"))) || istAndereRolle {
			c.protokoll("info", c.t("Werkzeug %s gehört zu einer anderen Rolle – Hinweis an das Modell gegeben.", tool.Name))
			return c.t("Das Werkzeug %s gehört zu einer anderen Rolle und ist für %s nicht verfügbar. Nutze stattdessen say, show, state, missions, order oder nachschlagen.", tool.Name, c.cfg.BegleiterName)
		}
		if strings.Contains(pruefText, "take a pilot first") && (istStory || !strings.Contains(pruefText, "storyteller")) {
			c.protokoll("info", c.t("Verbindung zum Begleiter %q wird erneuert …", c.cfg.BegleiterName))
			if uErr := c.uebernehme(ctx, mcpTools); uErr == nil {
				if retryRes, rErr := c.host.CallTool(ctx, tool.Name, args); rErr == nil && retryRes != nil {
					res = retryRes
					text = strings.TrimSpace(res.Text())
					jsonErrText, hatJSONErr = mcpFehlerAusText(text)
				}
			}
		}
	}
	if res.IsError || hatJSONErr {
		if hatJSONErr && jsonErrText != "" {
			if gruende := absagegruende(text); gruende != "" {
				jsonErrText += "\n" + gruende // „results says why“ hilft nur, wenn results dabeisteht
			}
			text = jsonErrText
		}
		if text == "" {
			text = c.t("unbekannter Fehler")
		}
		if istTrennung(text) {
			c.getrennt.Store(true)
			return c.t("Abgebrochen.")
		}
		c.spielFehler = text
		if strings.EqualFold(tool.Name, "order") && args["ship"] != nil {
			if c.absagen == nil {
				c.absagen = map[string]string{}
			}
			c.absagen[fmt.Sprint(args["ship"])] = KuerzeText(text, 160)
		}
		if istSay && (strings.Contains(strings.ToLower(text), "spoke on your own") || strings.Contains(strings.ToLower(text), "one line at a time")) {
			c.protokoll("info", c.t("Das Spiel lässt gerade keinen weiteren Spruch zu: %s", kurzText(text, 160)))
			if !c.istLokal() {
				return text
			}
			return c.t("say wurde vom Spiel abgelehnt, weil du gerade erst gesprochen hast. Wiederhole say jetzt nicht; führe nur falls nötig Befehle aus oder beende die Runde.")
		}
		if m := reAndererSprach.FindStringSubmatch(text); istSay && m != nil && !aehnlich(m[1], sayText(tool, args)) {
			// Nur der Abstand fehlt. Eine Antwort an den Spieler darf nicht verloren gehen.
			if c.aktuelleAnfrageChat && c.holeNach(ctx, mcpTools, sayText(tool, args)) {
				c.protokoll("info", c.t("Ein anderer Begleiter spricht gerade, die Antwort folgt gleich: %s", kurzText(sayText(tool, args), 160)))
				return c.t("Wird gleich gesprochen. Sage jetzt nichts mehr.")
			}
			c.protokoll("info", c.t("Ein anderer Begleiter spricht gerade, nicht gesprochen: %s", kurzText(sayText(tool, args), 160)))
			if !c.istLokal() {
				return text
			}
			return c.t("Nicht gesprochen. Sage jetzt nichts mehr.")
		} else if istSay && (m != nil || strings.Contains(strings.ToLower(text), "has just said the same")) {
			// Zwei Begleiter melden dasselbe Ereignis. Der Spieler hat den Satz schon gehoert.
			c.protokoll("info", c.t("Nicht doppelt gesprochen, ein anderer Begleiter war schneller: %s", kurzText(sayText(tool, args), 160)))
			if !c.istLokal() {
				return text
			}
			c.spielFehler = "" // erledigt, sonst kaeme derselbe Satz spaeter noch einmal
			c.merkeSpruch(sayText(tool, args), time.Now())
			return c.t("Nicht gesprochen. Sage jetzt nichts mehr.")
		}
		if istSay && strings.Contains(strings.ToLower(text), "only when spoken to") {
			c.nurAufAnfrage = true
			c.protokoll("info", c.t("say übersprungen (Nur auf Anfrage aktiv): %s", kurzText(text, 160)))
			return c.t("Der Spieler hat 'Nur auf Anfrage' gewählt. Rufe say nicht auf, solange er dich nicht anspricht.")
		}
		if istSay && strings.Contains(strings.ToLower(text), "on the radio") {
			if c.cfg.LokalFrei && c.aktuelleAnfrageChat {
				c.sagDanach(ctx, tool.Name, args)
				c.protokoll("info", c.t("Der Spieler ist im Funkgespräch, die Antwort folgt danach: %s", kurzText(sayText(tool, args), 160)))
				return c.t("Wird gesprochen, sobald das Funkgespräch zu Ende ist. Sage jetzt nichts mehr.")
			}
			c.protokoll("info", c.t("say übersprungen (Spieler im Funkgespräch): %s", kurzText(text, 160)))
			return c.t("Der Spieler spricht gerade im Funk. Wiederhole say jetzt nicht und beende die Runde.")
		}
		if istAct && c.bringeAngebot(ctx, tool, args, text) {
			return strings.Join(c.erz.missionen.bemerkt, " ")
		}
		if istAct {
			if neu, da := c.stattAnruf(ctx, tool, args, text); da {
				return c.ergebnisFuersModell(neu)
			}
			// Eine Absage gehoert zum Erzaehlen: Das Modell liest den Grund und macht es
			// anders. Rot erschien sie wie ein Fehler, den der Spieler beheben muss.
			c.protokoll("info", c.t("Das Spiel hat eine Szene abgelehnt: %s", kurzText(text, 240)))
			return c.t("Fehler: %s", c.ergebnisFuersModell(text)) + c.regieHinweis(args, text) + c.missionsHinweis(text)
		}
		c.protokoll("fehler", c.t("Werkzeug %s hat einen Fehler gemeldet: %s Was du jetzt tust: Prüfe die Eingabe des Modells oder drücke Stopp und Start.", tool.Name, kurzText(text, 200)))
		return c.t("Fehler: %s", c.ergebnisFuersModell(text))
	}

	if istSay {
		gesagt := sayText(tool, args)
		if gesagt == "" {
			gesagt = text
		}
		if gesagt == "" {
			gesagt = c.t("(leere Antwort)")
		}
		c.merkeSpruch(gesagt, time.Now())
		c.mu.Lock()
		c.letzterSpruch = gesagt
		c.letzterSpruchAm = time.Now()
		c.mu.Unlock()
		if c.crew != nil && strings.HasSuffix(strings.TrimSpace(gesagt), "?") {
			c.crew.merke(crewFrage, c.cfg.BegleiterName, time.Now())
		}
		c.protokoll("antwort", c.t("Begleiter sagt: %s", kurzText(gesagt, 800)))
		return text
	}
	if strings.EqualFold(tool.Name, "order") {
		c.merkeEingetragen(text)
	}
	if istAct {
		c.erz.missionen.takt.merkeAngelegt(args, text)
		c.bringeAngebot(ctx, tool, args, text)
		c.erz.missionen.merkeZiel(args, text)
		if neu, da := c.stattAnruf(ctx, tool, args, text); da {
			return c.ergebnisFuersModell(neu)
		}
		if rueck := c.merkeSzene(args, text); rueck != "" {
			return rueck + c.missionsHinweis(text)
		}
	}
	if strings.EqualFold(tool.Name, "order") {
		delete(c.absagen, fmt.Sprint(args["ship"]))
		c.gehandelt = true
		if o := textFeld(args, "order"); o != "follow" && o != "fly_to" {
			delete(c.rueckrufe, fmt.Sprint(args["ship"])) // ein neuer Befehl gilt
		}
		c.merkeEigenenWeg(args, time.Now())
		c.merkeBefohlen(args)
		if c.gegeben == nil {
			c.gegeben = map[string]bool{}
		}
		c.gegeben[befehlsKennung(args)] = true
		if c.laufend == nil {
			c.laufend = map[string]string{}
		}
		c.laufend[fmt.Sprint(args["ship"])] = befehlsKennung(args)
		c.zuletztBefohlen = args
		c.buch.befehl(args, time.Now())
	}
	if text == "" {
		c.protokoll("aktion", c.t("Werkzeug %s benutzt.", tool.Name))
	} else {
		c.protokoll("aktion", c.t("Werkzeug %s benutzt – Ergebnis: %s", tool.Name, kurzText(text, 160)))
	}
	if istAct {
		return c.ergebnisFuersModell(text) + c.regieHinweis(args, text) + c.missionsHinweis(text)
	}
	if istStory && !c.istLokal() {
		c.erz.missionen.merkeMissionen(text) // see nennt Orte mit Namen und Nummer
	}
	return c.ergebnisFuersModell(text)
}

// sayRohtext liest den Text eines say-Aufrufs, egal wie das Feld heisst.
func sayRohtext(argumente string) string {
	args := argumentAlsMap(argumente)
	for _, k := range []string{"text", "message", "content", "speech", "antwort"} {
		if s, ok := args[k].(string); ok {
			return s
		}
	}
	return ""
}

func sayArgumente(feld, text string) string {
	b, err := json.Marshal(map[string]string{feld: text})
	if err != nil {
		return "{}"
	}
	return string(b)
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

// AnbieterFehlerFuer liefert eine sprachabhaengige Klartext-Meldung mit Tipp.
func AnbieterFehlerFuer(err error, sprache string) error {
	return anbieterFehlerSprache(err, sprache)
}

func anbieterFehlerSprache(err error, sprache string) error {
	fehler := func(titel, was, technik string) *Fehler {
		return &Fehler{
			Titel:   texte.T(sprache, titel),
			WasTun:  texte.T(sprache, was),
			Technik: provider.Redact(kurzText(technik, 400), ""),
			Sprache: sprache,
		}
	}
	var ae *provider.APIError
	if errors.As(err, &ae) {
		technik := ae.Error()
		switch ae.Grund {
		case provider.GrundChatGPTAnmelden:
			return fehler(
				"Wingvox ist nicht mehr mit ChatGPT verbunden.",
				"Öffne KI und klicke noch einmal auf „Weiter mit ChatGPT“.",
				technik,
			)
		case provider.GrundChatGPTAbo:
			return fehler(
				"Dein ChatGPT-Konto kann hier nicht benutzt werden.",
				"Du brauchst ein bezahltes Abo (Plus oder Pro) und musst bei der Anmeldung die Nutzung des Abos erlauben. In manchen Ländern gibt es das nicht.",
				technik,
			)
		case provider.GrundChatGPTLimit:
			return fehler(
				"Das Limit deines ChatGPT-Abos ist erreicht.",
				"In den ChatGPT-Einstellungen siehst du, wann es weitergeht. Bis dahin kannst du unter KI einen anderen Weg wählen.",
				technik,
			)
		case provider.GrundChatGPTPause:
			return fehler(
				"ChatGPT nimmt gerade keine Anfragen von anderen Programmen an.",
				"Das liegt an OpenAI, nicht an dir. Warte ein paar Minuten oder wähle unter KI einen anderen Dienst.",
				technik,
			)
		}
		switch ae.Art {
		case "auth":
			return fehler(
				"Dein Schlüssel wurde abgelehnt. Prüfe ihn oder hole dir einen neuen.",
				"Öffne die Einstellungen, prüfe den Schlüssel auf Tippfehler und Leerzeichen oder hole dir beim Anbieter einen neuen Schlüssel und starte dann neu.",
				technik,
			)
		case "rate_limit":
			return fehler(
				"Der Anbieter macht gerade eine Pause (Limit erreicht). Wingvox wechselt bei OpenRouter automatisch das Modell oder wartet kurz.",
				"Warte einen Moment und drücke dann wieder Start.",
				technik,
			)
		case "network":
			return fehler(
				"Keine Verbindung zum Anbieter. Prüfe deine Internetverbindung.",
				"Prüfe deine Internetverbindung (und beim eigenen Endpunkt die Adresse) und drücke dann wieder Start.",
				technik,
			)
		case "balance":
			return fehler(
				"Dein Guthaben beim Anbieter ist leer.",
				"Lade beim Anbieter Guthaben auf oder wähle einen anderen Anbieter und drücke dann wieder Start.",
				technik,
			)
		case "model":
			return fehler(
				"Dieses Modell ist beim Anbieter gerade nicht verfügbar.",
				"Wähle ein anderes Modell oder prüfe den Modellnamen und drücke dann wieder Start.",
				technik,
			)
		case "bad_request":
			return fehler(
				"Der Anbieter konnte die Anfrage nicht annehmen.",
				"Prüfe Anbieter, Modell und Schlüssel und drücke dann wieder Start.",
				technik,
			)
		case "server":
			return fehler(
				"Der KI-Dienst antwortet gerade nicht.",
				"Das liegt meist am Dienst, nicht an dir. Warte ein paar Minuten oder wähle unter KI ein anderes Modell oder einen anderen Dienst.",
				technik,
			)
		}
		return fehler(
			"Beim Anbieter ist ein Fehler aufgetreten.",
			"Prüfe Anbieter, Modell, Schlüssel und Guthaben und drücke dann wieder Start.",
			technik,
		)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return fehler(
			"Der KI-Dienst antwortet gerade nicht.",
			"Das liegt meist am Dienst, nicht an dir. Warte ein paar Minuten oder wähle unter KI ein anderes Modell oder einen anderen Dienst.",
			"Zeitlimit erreicht",
		)
	}
	return fehler(
		"Beim Anbieter ist ein Fehler aufgetreten.",
		"Prüfe Anbieter, Modell, Schlüssel und Internetverbindung und drücke dann wieder Start.",
		err.Error(),
	)
}

// modellKannBilderSehen prueft, ob das aktive Modell Bilderkennung hat.
// OpenRouter nutzt nur noch kostenlose Vision-Modelle.
func (c *Controller) modellKannBilderSehen() bool {
	if b, ok := c.model.(interface{ SiehtBilder() bool }); ok {
		return b.SiehtBilder()
	}
	modell := strings.TrimSpace(c.cfg.Modell)
	if a := strings.TrimSpace(c.model.ActiveModel()); a != "" {
		modell = a
	}
	return provider.ModellKannBildSehen(c.cfg.Anbieter, modell)
}

var reSpielZeitstempel = regexp.MustCompile(`"time"\s*:\s*\d+\s*,?`)

func ereignisNormOhneZeit(ereignis string) string {
	ohne := reSpielZeitstempel.ReplaceAllString(ereignis, "")
	return NormalisiereText(ohne)
}

// extrahiereTakePilotBriefing verdichtet die Antwort von take_pilot auf die
// fuer Charakter, BRAIN, Helfer und Storyteller relevanten Felder.
// Enthaelt die Antwort keine solchen Felder (z. B. Minimal-Antwort im Selbsttest),
// wird "" zurueckgegeben, damit der Basis-SystemPrompt unveraendert bleibt.
func extrahiereTakePilotBriefing(raw string, maxZeichen int) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var doc map[string]any
	if json.Unmarshal([]byte(raw), &doc) == nil && doc != nil {
		relevante := []string{
			"personality", "how_to_talk", "how_to_think", "how_to_help",
			"how_to_tell", "led_ships", "orders", "actions", "your_role",
		}
		hatRelevantes := false
		for _, k := range relevante {
			if v, ok := doc[k]; ok && v != nil {
				hatRelevantes = true
				break
			}
		}
		if !hatRelevantes {
			return ""
		}
		if b := erzaehlerBriefing(doc); b != "" {
			return KuerzeText(b, maxZeichen)
		}
		delete(doc, "ok")
		delete(doc, "then")
		// Charakter, BRAIN, Sprechstil, Helfer- oder Storyteller-Steuerfelder
		// klar lesbar GANZ OBEN ausgeben, damit sie nie hinter "orders" oder
		// langen Listen abgeschnitten werden – und ALLE uebrigen Felder
		// (z. B. Spielername, Vergangenheit, Story-Wuensche, Gewichte, Tempo)
		// vollstaendig darunter erhalten bleiben.
		var kopf strings.Builder
		schreibeFeld := func(key, titel string) {
			v, ok := doc[key]
			if !ok || v == nil {
				return
			}
			var val string
			if s, ok := v.(string); ok {
				val = strings.TrimSpace(s)
			} else if b, err := json.Marshal(v); err == nil {
				val = string(b)
			}
			if val != "" {
				kopf.WriteString(titel)
				kopf.WriteString(": ")
				kopf.WriteString(val)
				kopf.WriteString("\n")
				delete(doc, key)
			}
		}
		if _, hatTell := doc["how_to_tell"]; hatTell {
			schreibeFeld("how_to_tell", "STORYTELLER-ANWEISUNG")
			schreibeFeld("player", "SPIELER & VERGANGENHEIT")
			schreibeFeld("asked_for", "SPIELER-WUNSCH")
			schreibeFeld("wish", "SPIELER-WUNSCH")
			schreibeFeld("past", "VERGANGENHEIT")
			schreibeFeld("language", "SPRACHE")
			schreibeFeld("actions", "ERLAUBTE AKTIONEN (act)")
			schreibeFeld("rules", "REGELN")
			schreibeFeld("recap", "ZUSAMMENFASSUNG")
		} else {
			schreibeFeld("personality", "DEIN CHARAKTER (unbedingt so sprechen und handeln)")
			schreibeFeld("how_to_talk", "SPRECHSTIL")
			schreibeFeld("how_to_think", "BRAIN")
			schreibeFeld("how_to_help", "HELFER-REGELN")
		}

		rest := ""
		if len(doc) > 0 {
			if compacted, err := json.Marshal(doc); err == nil {
				rest = string(compacted)
			}
		}
		gesamt := strings.TrimSpace(kopf.String())
		if rest != "" {
			if gesamt != "" {
				gesamt += "\n" + rest
			} else {
				gesamt = rest
			}
		}
		return KuerzeText(gesamt, maxZeichen)
	}
	return ""
}

// kompaktesJSON entfernt Einrueckungen und Zeilenumbrueche aus JSON-Ereignissen,
// um Eingabe-Tokens ohne Informationsverlust deutlich zu senken.
func kompaktesJSON(raw string) string {
	t := strings.TrimSpace(raw)
	if !strings.HasPrefix(t, "{") && !strings.HasPrefix(t, "[") {
		return raw
	}
	var v any
	if json.Unmarshal([]byte(t), &v) != nil {
		return raw
	}
	b, err := json.Marshal(v)
	if err != nil {
		return raw
	}
	return string(b)
}

// komprimiereEreignisDelta verkleinert wiederkehrende "situation"-Events:
// entfernt ueberfluessige Koordinaten/Standardwerte (100 % Huelle/Schild),
// streicht bei reinen Nicht-Chat-Ticks das verwirrende "then" ("say your line first")
// und meldet bei wiederholten Ticks nur noch geaenderte Schiffe als Delta.
func (c *Controller) komprimiereEreignisDelta(raw string) string {
	t := strings.TrimSpace(raw)
	if !strings.HasPrefix(t, "{") {
		return raw
	}
	var doc map[string]any
	if json.Unmarshal([]byte(t), &doc) != nil || doc == nil {
		return raw
	}
	geaendert := false
	if !istSpielerChatEreignis(raw) {
		if _, hatThen := doc["then"]; hatThen {
			delete(doc, "then")
			geaendert = true
		}
	}
	events, ok := doc["events"].([]any)
	if !ok || len(events) == 0 {
		if geaendert {
			if b, err := json.Marshal(doc); err == nil {
				return string(b)
			}
		}
		return kompaktesJSON(raw)
	}
	for _, evRaw := range events {
		ev, ok := evRaw.(map[string]any)
		if !ok {
			continue
		}
		ships, ok := ev["led_ships"].([]any)
		if !ok || len(ships) == 0 {
			continue
		}
		if c.letzteSchiffe == nil {
			c.letzteSchiffe = map[string]string{}
		}
		kompakt := make([]any, 0, len(ships))
		unveraendert := 0
		for _, sRaw := range ships {
			sm, ok := sRaw.(map[string]any)
			if !ok {
				kompakt = append(kompakt, sRaw)
				continue
			}
			// Ueberfluessige Felder streichen, die fuer Sprache/Befehle Rauschen sind.
			slim := map[string]any{}
			for _, k := range []string{"id", "name", "class", "sector_name", "doing", "order", "cargo"} {
				if v, exists := sm[k]; exists && v != nil {
					if m, isMap := v.(map[string]any); isMap && len(m) == 0 {
						continue
					}
					slim[k] = v
				}
			}
			for _, pct := range []string{"hull", "armor", "shield"} {
				if v, exists := sm[pct].(float64); exists && v < 100 {
					slim[pct] = v
				}
			}
			schluessel := fmt.Sprintf("%v|%v", slim["id"], slim["name"])
			sigBytes, _ := json.Marshal(slim)
			sig := string(sigBytes)
			if alt, bekannt := c.letzteSchiffe[schluessel]; bekannt && alt == sig {
				unveraendert++
				continue
			}
			c.letzteSchiffe[schluessel] = sig
			kompakt = append(kompakt, slim)
		}
		if len(kompakt) == 0 && unveraendert > 0 {
			ev["led_ships"] = fmt.Sprintf("alle %d Schiffe unveraendert", unveraendert)
		} else {
			ev["led_ships"] = kompakt
			if unveraendert > 0 {
				ev["unchanged_ships"] = unveraendert
			}
		}
		geaendert = true
	}
	if !geaendert {
		return kompaktesJSON(raw)
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return kompaktesJSON(raw)
	}
	return string(b)
}

func istSpielerChatEreignis(ereignis string) bool {
	low := strings.ToLower(ereignis)
	return strings.Contains(low, `"event":"chat"`) || strings.Contains(low, `"event": "chat"`) || strings.Contains(low, `"from": "the player"`) || strings.Contains(low, `"from":"the player"`)
}

func gesamtZeichen(msgs []provider.Message) int {
	n := 0
	for _, m := range msgs {
		n += len(m.Content)
	}
	return n
}
