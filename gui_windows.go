//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"galaxyspar/internal/companion"
	"galaxyspar/internal/config"
	"galaxyspar/internal/game"
	"galaxyspar/internal/lokal"
	"galaxyspar/internal/mitschnitt"
	"galaxyspar/internal/protokoll"
	"galaxyspar/internal/provider"
	"galaxyspar/internal/spielwache"
	"galaxyspar/internal/startuplog"
	"galaxyspar/internal/systemwerte"
	"galaxyspar/internal/texte"
	"galaxyspar/internal/updatecheck"
	"galaxyspar/internal/updater"
	"galaxyspar/internal/webui"

	"github.com/lxn/walk"
)

type logZeile struct {
	Zeit  string
	Text  string
	Am    time.Time
	Art   string // leer = Hinweis des Programms, "probe" = Probefunk
	Pilot string
}

type app struct {
	version string
	sprache string
	cfgPath string
	cfg     config.Config

	updateInfo updatecheck.Release

	// Infobereich (Tray)
	trayIcon    *walk.NotifyIcon
	trayStart   *walk.Action
	trayStop    *walk.Action
	trayTooltip string
	trayTexte   []trayText // fuer den sofortigen Sprachwechsel

	mw  *walk.MainWindow // unsichtbar: Nachrichtenschleife, Infobereich, Zwischenablage
	web *webFenster

	// Was die Oberflaeche anzeigt; nur im GUI-Thread.
	statusDetail string
	testText     string
	webFehler    string
	lokalProzent int
	lokalText    string
	grakaWarnung *webui.GrakaWarnung

	installierteLokalModelle []string
	lokalModelleGeprueft     bool
	lokalScanLaeuft          bool

	logDatei           *protokoll.Logger
	spielWache         *spielwache.Wache
	letzteWachPruefung time.Time
	autoVerbunden      bool
	warteAufSpiel      bool

	// Laufzeit
	spracheMu sync.RWMutex
	mu        sync.Mutex
	ctrl      *crewGroup
	lokalInst *lokal.Instanz
	qwen4     *lokal.Qwen4Server
	erzInst   *lokal.Instanz // zweites Ollama, nur fuer den Storyteller auf dem PC

	starting   bool
	stopping   bool
	busyLokal  bool
	testLaeuft bool

	// Abbruch von laufendem Verbindungsaufbau / lokaler Einrichtung
	startCancel  context.CancelFunc
	startAbbruch bool
	lokalCancel  context.CancelFunc

	guiLogs     []logZeile
	spielNeu    string // neue Befehle nach einem Update des Spiels
	spielNeuBis time.Time
	letzteLogs  []companion.LogEntry
	aktSnap     companion.Snapshot
	hatSnap     bool

	stopTicker  chan struct{}
	allowClose  bool
	closing     bool
	beendet     atomic.Bool
	wacheLaeuft atomic.Bool

	// Zwischengespeicherte Hardware-Erkennung (laeuft im Hintergrund, nie im GUI-Thread).
	grakaGB      int
	grakaBekannt bool
	grakaFertig  bool
	grakaLaeuft  bool
}

func runGUI(version string) (code int) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	startuplog.Log("GUI: Haupt-Thread gesperrt (LockOSThread)")
	debug.SetGCPercent(50) // lieber etwas oefter aufraeumen als mehr Speicher belegen
	defer func() {
		if r := recover(); r != nil {
			buf := make([]byte, 64*1024)
			n := runtime.Stack(buf, true)
			startuplog.LogPanic("GUI-Thread", r, buf[:n])
			startuplog.FehlerDialog("Wingvox konnte nicht ordnungsgemaess starten oder wurde unerwartet beendet.", fmt.Errorf("%v", r))
			code = 1
		}
	}()
	return runGUIIntern(version)
}

func runGUIIntern(version string) int {
	startuplog.Diagnosef("runGUI: Start, Version=%s", version)
	pfad := config.DefaultPath()
	startuplog.Log("GUI: Konfigurationspfad=%s", pfad)
	cfg, err := config.Load(pfad)
	ladefehler := ""
	if err != nil {
		ladefehler = err.Error()
		startuplog.Errorf("Konfiguration konnte nicht gelesen werden (%s): %v", pfad, err)
		cfg = config.Default()
	} else {
		startuplog.Log("GUI: Konfiguration geladen (anbieter=%s, sprache=%s, spielOrdnerGesetzt=%v)",
			cfg.Anbieter, texte.Normalisiere(cfg.Sprache), strings.TrimSpace(cfg.SpielOrdner) != "")
	}
	provider.SetzeLokalenKontext(cfg.LokalerKontext)
	if strings.TrimSpace(cfg.SpielOrdner) != "" {
		if err := os.Setenv(game.EnvGameDir, strings.TrimSpace(cfg.SpielOrdner)); err != nil {
			startuplog.Errorf("Spielordner konnte nicht als Umgebungsvariable gesetzt werden: %v", err)
		}
	}
	frei, allein := nurEinmal(5 * time.Second)
	if !allein {
		startuplog.Log("GUI: Wingvox laeuft schon, dieser Start endet")
		startuplog.ZeigeFehlerdialog("Wingvox", texte.T(cfg.Sprache, "Wingvox läuft schon. Du findest das Fenster unten in der Taskleiste oder neben der Uhr. Möchtest du eine andere Version starten, beende zuerst die laufende."))
		return 0
	}
	if len(cfg.Entfernt) > 0 { // alte Zugaenge samt Schluessel auch aus der Datei nehmen
		startuplog.Log("GUI: Nicht mehr angebotene Dienste: %s", strings.Join(cfg.Entfernt, ", "))
		if err := config.Save(pfad, cfg); err != nil {
			startuplog.Errorf("Einstellungen konnten nicht gespeichert werden: %v", err)
		}
	}
	defer frei()
	nachUpdate := false
	if exe, exeErr := os.Executable(); exeErr == nil {
		nachUpdate = updater.RaeumeAlteSicherungAuf(exe, startuplog.Log)
		if startuplog.Path() == "" { // nur wo Wingvox selbst nichts mitschreibt
			startuplog.LoescheAlteProtokolle(filepath.Dir(exe), filepath.Dir(pfad))
		}
	}
	if mitschneiden != "" {
		if err := mitschnitt.Beginne(filepath.Join(filepath.Dir(pfad), mitschnitt.DateiName), version); err != nil {
			startuplog.Errorf("Mitschnitt nicht moeglich: %v", err)
		}
		defer mitschnitt.Ende()
		defer systemwerte.Beginne()()
	}
	if err := lokal.SetzeAblage(filepath.Dir(pfad)); err != nil {
		startuplog.Errorf("Ollama und Modelle bleiben in der alten Ablage: %v", err)
	}
	if err := provider.LadeChatGPT(filepath.Join(filepath.Dir(pfad), "chatgpt-zugang.txt"), config.Geheim); err != nil {
		startuplog.Errorf("Der ChatGPT-Zugang ist nicht lesbar, bitte neu anmelden: %v", err)
	}
	a := &app{
		version:    version,
		sprache:    texte.Normalisiere(cfg.Sprache),
		cfgPath:    pfad,
		cfg:        cfg,
		lokalInst:  lokal.NeueInstanz(),
		erzInst:    lokal.NeueErzaehlerInstanz(),
		qwen4:      &lokal.Qwen4Server{},
		logDatei:   protokoll.Datei(filepath.Dir(pfad)),
		stopTicker: make(chan struct{}),
	}
	if !webAnzeigeVorhanden() {
		a.zeigeAnzeigeFehlt()
		return 1
	}
	if ladefehler == "" && a.cfg.OnboardingNoetig() {
		if res := updater.VorStartPruefen(context.Background(), a.version, a.cfg.AutoUpdate && mitschneiden == "", os.Args[1:], startuplog.Log); res.Aktualisiert {
			startuplog.Log("GUI: Vor-Start-Update auf %s installiert; beende alte Instanz", res.Version)
			return 0
		}
		// Die Oberflaeche fuehrt selbst durch die ersten Schritte.
		a.cfg.OnboardingAbschliessen()
		a.cfg.GeseheneVersion = version // wer neu ist, hat nichts verpasst
		weich(config.Save(pfad, a.cfg))
	}
	if err := a.baueHintergrundfenster(); err != nil {
		startuplog.Errorf("GUI: Hintergrundfenster konnte nicht angelegt werden: %v", err)
		startuplog.FehlerDialog("Wingvox konnte nicht starten.", err)
		return 1
	}
	if err := a.initTray(); err != nil {
		startuplog.Errorf("GUI: Infobereich konnte nicht eingerichtet werden: %v", err)
		a.protokolliere(a.t("Hinweis: Infobereich nicht verfügbar (%v). Wingvox läuft trotzdem."), err)
	} else {
		startuplog.Log("GUI: Infobereich eingerichtet")
	}
	startuplog.SafeGo("Update-Pruefung", a.pruefeUpdate)
	if ladefehler != "" {
		a.meldeFehler(a.t("Einstellungen konnten nicht gelesen werden: %s Was du jetzt tust: Prüfe die config.json oder starte mit Standardwerten.", ladefehler))
	}
	a.pruefeInstallierteLokalModelle()
	a.starteSpielWache()
	a.protokolliere(a.t("Wingvox %s gestartet."), version)
	if nachUpdate {
		a.protokolliere(a.t("Wingvox wurde auf Version %s aktualisiert."), version)
	}
	if err := a.starteWebOberflaeche(); err != nil {
		startuplog.Errorf("GUI: Oberflaeche konnte nicht geoeffnet werden: %v", err)
		startuplog.FehlerDialog(a.t("Das Fenster von Wingvox konnte nicht geöffnet werden. Starte den PC neu und versuche es noch einmal."), err)
		return 1
	}
	startuplog.Log("GUI: Oberflaeche gestartet")
	a.starteGrafikErkennung()
	startuplog.SafeGo("Ticker", a.ticker)
	startuplog.SafeGo("Modell-Listen", a.haltModelleAktuell)
	startuplog.SafeGo("OpenRouter-Limit", a.haltLimitAktuell)
	startuplog.Log("GUI: Nachrichtenschleife gestartet")
	rc := a.mw.Run()
	startuplog.Log("GUI: Nachrichtenschleife beendet: Code=%d (closing=%v)", rc, a.closing)
	if !a.closing {
		startuplog.Errorf("GUI: Nachrichtenschleife unerwartet beendet worden (Code=%d)", rc)
		a.beendet.Store(true)
	}
	return rc
}

// weich protokolliert Fehler von nicht kritischen UI-Aufrufen (z. B. SetText)
// statt sie stillschweigend zu verwerfen.
func weich(err error) {
	if err != nil {
		_, datei, zeile, _ := runtime.Caller(1)
		startuplog.Log("GUI-Hinweis %s:%d: %v", filepath.Base(datei), zeile, err)
	}
}

// ticker aktualisiert die Anzeige alle 500 ms aus dem Controller-Snapshot.
// Der Controller wird dabei nie aus dem GUI-Thread heraus aufgerufen.
func (a *app) ticker() {
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	var letzterC *crewGroup
	var letzteRev uint64
	for {
		select {
		case <-a.stopTicker:
			return
		case <-t.C:
			if a.wacheLaeuft.CompareAndSwap(false, true) {
				startuplog.SafeGo("Spielwache", func() {
					defer a.wacheLaeuft.Store(false)
					a.pruefeSpielWache()
				})
			}
			a.mu.Lock()
			c := a.ctrl
			a.mu.Unlock()
			if c == nil {
				letzterC = nil
				letzteRev = 0
				continue
			}
			rev := c.Revision()
			if letzterC == c && letzteRev == rev {
				continue
			}
			snap := c.Snapshot()
			letzterC = c
			letzteRev = rev
			a.ui(func() {
				if snap.Anbieter == "openrouter" {
					snap.AnfragenHeute = a.cfg.AnfragenHeute
				}
				a.uebernehmeSnapshot(snap)
				a.nimmEntlasseneHeraus(c)
				if !snap.Laeuft && !a.stopping {
					a.mu.Lock()
					same := a.ctrl == c
					a.mu.Unlock()
					if same {
						a.stoppeBegleiter()
					}
				}
			})
		}
	}
}

func (a *app) ui(f func()) {
	if a.mw == nil || a.beendet.Load() {
		return
	}
	a.mw.Synchronize(f)
}

func (a *app) protokolliere(text string, args ...any) {
	text = fmt.Sprintf(text, args...)
	text = protokoll.Bereinige(strings.TrimSpace(text))
	if text == "" {
		return
	}
	jetzt := time.Now()
	z := logZeile{Zeit: jetzt.Format("15:04:05"), Text: text, Am: jetzt}
	a.guiLogs = append(a.guiLogs, z)
	if len(a.guiLogs) > 400 {
		a.guiLogs = a.guiLogs[len(a.guiLogs)-400:]
	}
	if a.logDatei != nil {
		weich(a.logDatei.Schreibe(text))
	}
}

// baueHintergrundfenster legt das Fenster an, an dem Nachrichtenschleife,
// Infobereich und Zwischenablage haengen. Zu sehen ist es nie.
func (a *app) baueHintergrundfenster() error {
	mw, err := walk.NewMainWindow()
	if err != nil {
		return err
	}
	a.mw = mw
	weich(mw.SetTitle(AppName + " Hintergrund"))
	mw.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		if a.allowClose {
			return
		}
		startuplog.Log("GUI: Schliessen von aussen angefordert (reason=%v)", reason)
		*canceled = true
		a.schliessen()
	})
	return mw.SetLayout(walk.NewVBoxLayout())
}

// setzeStatus merkt sich den Satz, den die Oberflaeche beim Verbinden zeigt.
func (a *app) setzeStatus(detail string) {
	if detail != "" {
		a.statusDetail = detail
	}
	a.aktualisiereTrayStatus()
}

// nimmEntlasseneHeraus: Wen der Spieler im Spiel entlaesst, den sucht Wingvox
// beim naechsten Start nicht mehr.
func (a *app) nimmEntlasseneHeraus(c *crewGroup) {
	geaendert := false
	for _, n := range c.Entlassene() {
		geaendert = a.cfg.OhneBegleiter(n) || geaendert
	}
	if !geaendert {
		return
	}
	if err := a.sichere(); err != nil {
		startuplog.Errorf("GUI: Crew ohne entlassenen Begleiter nicht gespeichert: %v", err)
	}
}

func (a *app) uebernehmeSnapshot(snap companion.Snapshot) {
	a.aktSnap, a.hatSnap = snap, true
	if snap.Status == companion.StatusGetrennt && !a.stopping && a.cfg.AutostartSpiel &&
		(strings.Contains(snap.Fehler, "noch kein Spielstand geladen") ||
			strings.Contains(snap.Fehler, "no savegame is loaded") ||
			strings.Contains(strings.ToLower(snap.Technik), "wants an ai now")) {
		a.warteAufSpiel, a.autoVerbunden = true, false
		a.setzeStatus(a.t("Spiel läuft – warte auf geladenen Spielstand …"))
		return
	}
	a.setzeStatus(snap.StatusText)
	if snap.Fehler == "" {
		return
	}
	txt := strings.TrimSpace(snap.Fehler)
	if !strings.Contains(txt, "Was du jetzt tust:") && !strings.Contains(txt, "What to do now:") {
		tun := strings.TrimSpace(snap.WasTun)
		if tun == "" {
			tun = a.t("Klicke auf „Etwas klappt nicht?“. Wingvox prüft dann Spiel und KI.")
		}
		txt += " " + a.t("Was du jetzt tust:") + " " + tun
	}
	a.statusDetail = txt
	a.webFehler = txt // bleibt nach dem automatischen Stopp sichtbar
}

func (a *app) istAktiv() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ctrl != nil
}
