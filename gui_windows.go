//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"galaxyspar/internal/companion"
	"galaxyspar/internal/config"
	"galaxyspar/internal/game"
	"galaxyspar/internal/lokal"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/protokoll"
	"galaxyspar/internal/provider"
	"galaxyspar/internal/spielwache"
	"galaxyspar/internal/startuplog"
	"galaxyspar/internal/texte"
	"galaxyspar/internal/updatecheck"
	"galaxyspar/internal/updater"

	"github.com/lxn/walk"
	"github.com/lxn/win"
)

var (
	farbeHintergrund = walk.RGB(243, 246, 250) // heller Hintergrund
	farbeText        = walk.RGB(22, 43, 68)    // dunkle Schrift
	farbeLeise       = walk.RGB(65, 87, 113)   // Hinweise
	farbeOrange      = walk.RGB(183, 70, 9)    // Akzent
)

type logZeile struct {
	Zeit string
	Text string
}

type app struct {
	pages     []*walk.TabPage
	pageNames [][2]string
	version   string
	sprache   string
	cfgPath   string
	cfg       config.Config
	firstRun  bool

	// Sprache / Update-Hinweis
	spracheCombo  *walk.ComboBox
	updateBanner  *walk.Composite
	updateText    *walk.TextLabel
	updateOpenBtn *walk.PushButton
	updateHideBtn *walk.PushButton
	updateInfo    updatecheck.Release
	nachUpdate    bool

	// Infobereich (Tray)
	trayIcon    *walk.NotifyIcon
	trayMenu    *walk.Menu
	trayOpen    *walk.Action
	trayStart   *walk.Action
	trayStop    *walk.Action
	trayExit    *walk.Action
	trayAktiv   bool
	trayTooltip string

	// uebersetzbare Texte fuer den sofortigen Sprachwechsel
	texte []textEintrag

	mw               *walk.MainWindow
	bgBrush          walk.Brush
	schriftTitel     *walk.Font
	schriftAbschnitt *walk.Font
	schriftNormal    *walk.Font
	schriftButton    *walk.Font
	schriftGross     *walk.Font

	// gefuehrter Start
	startBereich      *walk.Composite
	anbieterCombo     *walk.ComboBox
	anbieterIDs       []string
	anbieterHinweis   *walk.TextLabel
	openrouterHinweis *walk.TextLabel
	lokalBox          *walk.Composite
	lokalEmpfehlung   *walk.TextLabel
	lokalBtn          *walk.PushButton
	lokalFortschritt  *walk.ProgressBar
	keyBereich        *walk.Composite
	keyLabel          *walk.Label
	keyEdit           *walk.LineEdit
	keinKontoBtn      *walk.PushButton
	anleitungLabel    *walk.TextLabel
	keinKeyLabel      *walk.TextLabel
	crew              [7]*walk.LineEdit
	nameEdit          *walk.LineEdit
	testBtn           *walk.PushButton
	testStatusLabel   *walk.TextLabel

	// Steuerung
	statusLabel       *walk.Label
	statusDetail      *walk.TextLabel
	technikLabel      *walk.TextLabel
	controlBtn        *walk.PushButton
	beendenBtn        *walk.PushButton
	modellInfo        *walk.Label
	quotaInfo         *walk.Label
	quotaWarnung      *walk.TextLabel
	quotaLink         *walk.LinkLabel
	quotaWarnSichtbar bool
	quotaLinkSichtbar bool
	quotaWarnText     string

	// Protokoll
	protokoll *walk.TextEdit

	// Mehr Einstellungen
	settingsBereich *walk.Composite
	modellCombo     *walk.ComboBox
	modellHinweis   *walk.TextLabel
	bildHinweis     *walk.TextLabel
	customURL       *walk.LineEdit
	customKey       *walk.LineEdit
	customModell    *walk.LineEdit
	warteEdit       *walk.LineEdit
	bildschirmBtn   *walk.PushButton
	grakaLabel      *walk.Label
	grakaCombo      *walk.ComboBox
	spielOrdnerEdit *walk.LineEdit
	ordnerBtn       *walk.PushButton
	autostartCheck  *walk.CheckBox
	autoUpdateCheck *walk.CheckBox
	lokalBtn2       *walk.PushButton

	lokalStatusLabel *walk.TextLabel
	lokalWechselBtn  *walk.PushButton
	testChatEdit     *walk.LineEdit
	testChatAntwort  *walk.TextEdit
	testChatStatus   *walk.TextLabel
	testChatBtn      *walk.PushButton
	hilfeBtn         *walk.PushButton
	protokollBtn     *walk.PushButton
	infoLabel        *walk.TextLabel

	logDatei           *protokoll.Logger
	spielWache         *spielwache.Wache
	letzteWachPruefung time.Time
	autoVerbunden      bool
	warteAufSpiel      bool
	testChatLaeuft     bool

	// Laufzeit
	spracheMu sync.RWMutex
	mu        sync.Mutex
	ctrl      *crewGroup
	client    *mcp.Client
	lokalInst *lokal.Instanz

	starting   bool
	stopping   bool
	busyLokal  bool
	testLaeuft bool

	// Abbruch von laufendem Verbindungsaufbau / lokaler Einrichtung
	startCancel  context.CancelFunc
	startAbbruch bool
	lokalCancel  context.CancelFunc

	guiLogs       []logZeile
	letzteLogs    []companion.LogEntry
	lastProtokoll string
	aktSnap       companion.Snapshot
	hatSnap       bool

	// Anzeige-Zwischenspeicher: vermeidet unnoetige Neuzeichnungen im Leerlauf.
	gezeigteLogVersion uint64
	statusSchluessel   string
	quotaLinkText      string
	statusDetailText   string
	quotaModellText    string
	quotaZaehlerText   string
	quotaSichtbar      bool
	quotaSichtGesetzt  bool

	stopTicker  chan struct{}
	allowClose  bool
	closing     bool
	loading     bool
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
	_, statErr := os.Stat(pfad)
	firstRun := errors.Is(statErr, os.ErrNotExist)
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
	if strings.TrimSpace(cfg.SpielOrdner) != "" {
		if err := os.Setenv(game.EnvGameDir, strings.TrimSpace(cfg.SpielOrdner)); err != nil {
			startuplog.Errorf("Spielordner konnte nicht als Umgebungsvariable gesetzt werden: %v", err)
		}
	}
	nachUpdate := false
	if exe, exeErr := os.Executable(); exeErr == nil {
		nachUpdate = updater.RaeumeAlteSicherungAuf(exe, startuplog.Log)
	}
	a := &app{
		version:    version,
		sprache:    texte.Normalisiere(cfg.Sprache),
		cfgPath:    pfad,
		cfg:        cfg,
		firstRun:   firstRun,
		nachUpdate: nachUpdate,
		lokalInst:  lokal.NeueInstanz(),
		logDatei:   protokoll.Neu(protokoll.Pfad(filepath.Dir(pfad))),
		stopTicker: make(chan struct{}),
	}
	if ladefehler == "" && a.cfg.OnboardingNoetig() {
		startuplog.Log("GUI: Erster Start oder Einrichtung offen; oeffne Onboarding-Fenster")
		onb := neuesOnboarding(a, &a.cfg, true)
		if err := onb.baue(); err != nil {
			startuplog.Errorf("GUI: Onboarding-Fenster konnte nicht aufgebaut werden: %v", err)
			startuplog.FehlerDialog("Das Einrichtungsfenster konnte nicht aufgebaut werden.", err)
			return 1
		}
		if !onb.fertig {
			startuplog.Log("GUI: Onboarding abgebrochen; Fortschritt gespeichert")
			startuplog.Log("GUI: Aufraeumen abgeschlossen")
			return 0
		}
		cfg = a.cfg
		startuplog.Log("GUI: Onboarding abgeschlossen")
	}
	startuplog.Log("GUI: Baue Hauptfenster")
	if err := a.baueFenster(); err != nil {
		startuplog.Errorf("GUI: Hauptfenster konnte nicht aufgebaut werden: %v", err)
		startuplog.FehlerDialog("Das Wingvox-Fenster konnte nicht aufgebaut werden.", err)
		return 1
	}
	startuplog.Log("GUI: Hauptfenster aufgebaut")
	if err := a.initTray(); err != nil {
		startuplog.Errorf("GUI: Infobereich konnte nicht eingerichtet werden: %v", err)
		a.protokolliere(a.t("Hinweis: Infobereich nicht verfügbar (%v). Wingvox läuft trotzdem."), err)
	} else {
		startuplog.Log("GUI: Infobereich eingerichtet")
	}
	startuplog.SafeGo("Update-Pruefung", a.pruefeUpdate)
	if ladefehler != "" {
		a.protokolliere(a.t("Einstellungen konnten nicht gelesen werden: %s Was du jetzt tust: Prüfe die config.json oder starte mit Standardwerten."), ladefehler)
	}
	a.loading = true
	a.ladeConfigInFelder()
	a.wendeAnbieterAn(true)
	a.aktualisiereBildschirmSchalter()
	a.aktualisiereVerbindungsKnopf()
	a.loading = false
	if a.anbieterIDs != nil && a.gewaehlterAnbieter() == "ollama" {
		weich(a.anbieterCombo.SetCurrentIndex(a.anbieterCombo.CurrentIndex()))
	}
	a.aktualisiereLokalStatus()
	a.starteSpielWache()
	a.aktualisiereLokalEmpfehlung()
	a.protokolliere(a.t("Wingvox %s gestartet."), version)
	a.leeresProtokoll()
	a.mw.Show()
	if a.nachUpdate {
		a.zeigeAktualisiertHinweis(version)
	}
	weich(a.mw.SetFocus())
	if err := a.mw.Activate(); err != nil {
		startuplog.Log("GUI: Aktivieren lieferte: %v", err)
	}
	startuplog.Log("GUI: Hauptfenster sichtbar; Titel=%q", a.mw.Title())
	a.starteGrafikErkennung()
	startuplog.SafeGo("Ticker", a.ticker)
	startuplog.Log("GUI: Nachrichtenschleife gestartet")
	rc := a.mw.Run()
	startuplog.Log("GUI: Nachrichtenschleife beendet: Code=%d (closing=%v)", rc, a.closing)
	if !a.closing {
		startuplog.Errorf("GUI: Nachrichtenschleife unerwartet beendet worden (Code=%d)", rc)
		a.beendet.Store(true)
	}
	return rc
}

func muss(err error) {
	if err != nil {
		startuplog.Errorf("GUI-Aufbau fehlgeschlagen: %v", err)
		panic(err)
	}
}

// pruefeWert bricht bei einem Fehler beim GUI-Aufbau nicht still ab, sondern
// protokolliert ihn und beendet den Aufbau mit sichtbarem Fehlerdialog.
func pruefeWert[T any](v T, err error) T {
	if err != nil {
		_, datei, zeile, _ := runtime.Caller(1)
		startuplog.Errorf("GUI-Aufbau %s:%d fehlgeschlagen: %v", filepath.Base(datei), zeile, err)
		panic(fmt.Errorf("%s:%d: %w", filepath.Base(datei), zeile, err))
	}
	return v
}

// weich protokolliert Fehler von nicht kritischen UI-Aufrufen (z. B. SetText)
// statt sie stillschweigend zu verwerfen.
func weich(err error) {
	if err != nil {
		_, datei, zeile, _ := runtime.Caller(1)
		startuplog.Log("GUI-Hinweis %s:%d: %v", filepath.Base(datei), zeile, err)
	}
}

func (a *app) baueFenster() error {
	// Waehrend des Aufbaus duerfen Steuerelement-Callbacks nichts speichern.
	a.loading = true
	mw, err := walk.NewMainWindow()
	if err != nil {
		return err
	}
	a.mw = mw
	weich(mw.SetTitle(AppName))

	bg, err := walk.NewSolidColorBrush(farbeHintergrund)
	if err != nil {
		return err
	}
	a.bgBrush = bg
	mw.SetBackground(bg)
	weich(mw.SetMinMaxSize(walk.Size{Width: 740, Height: 520}, walk.Size{}))
	weich(mw.SetSize(walk.Size{Width: 920, Height: 720}))

	if ico, err := walk.NewIconFromResourceId(2); err == nil {
		weich(mw.SetIcon(ico))
	} else if exe, e := os.Executable(); e == nil {
		if ico2, e2 := walk.NewIconExtractedFromFile(exe, 0, 0); e2 == nil {
			weich(mw.SetIcon(ico2))
		}
	}

	a.schriftTitel = pruefeWert(walk.NewFont("Segoe UI", 20, walk.FontBold))
	a.schriftAbschnitt = pruefeWert(walk.NewFont("Segoe UI", 12, walk.FontBold))
	a.schriftNormal = pruefeWert(walk.NewFont("Segoe UI", 10, 0))
	a.schriftButton = pruefeWert(walk.NewFont("Segoe UI", 10, walk.FontBold))
	a.schriftGross = pruefeWert(walk.NewFont("Segoe UI", 12, walk.FontBold))
	mw.SetFont(a.schriftNormal)

	layout := walk.NewVBoxLayout()
	weich(layout.SetMargins(walk.Margins{HNear: 18, VNear: 14, HFar: 18, VFar: 12}))
	weich(layout.SetSpacing(8))
	if err := mw.SetLayout(layout); err != nil {
		return err
	}

	kopfKnoepfe, err := walk.NewComposite(mw)
	if err != nil {
		return err
	}
	kopfKnoepfeLay := walk.NewHBoxLayout()
	weich(kopfKnoepfeLay.SetMargins(walk.Margins{}))
	weich(kopfKnoepfeLay.SetSpacing(8))
	weich(kopfKnoepfe.SetLayout(kopfKnoepfeLay))

	a.mustLabel(kopfKnoepfe, AppName, a.schriftTitel, farbeOrange)
	pruefeWert(walk.NewHSpacer(kopfKnoepfe))
	anleitungBtn, err := walk.NewPushButton(kopfKnoepfe)
	if err != nil {
		return err
	}
	anleitungBtn.SetFont(a.schriftButton)
	a.merkeText(anleitungBtn, "Anleitung")
	anleitungBtn.Clicked().Attach(func() { a.zeigeAnleitung() })

	pruefeWert(walk.NewHSpacer(kopfKnoepfe))
	sprachLbl := pruefeWert(walk.NewLabel(kopfKnoepfe))
	sprachLbl.SetFont(a.schriftNormal)
	a.merkeText(sprachLbl, "Sprache / Language:")
	sprachCombo := pruefeWert(walk.NewDropDownBox(kopfKnoepfe))
	weich(sprachCombo.SetMinMaxSize(walk.Size{Width: 120}, walk.Size{Width: 160}))
	sprachCombo.SetFont(a.schriftNormal)
	weich(sprachCombo.SetModel([]string{"Deutsch", "English"}))
	weich(sprachCombo.SetCurrentIndex(0))
	a.spracheCombo = sprachCombo
	sprachCombo.CurrentIndexChanged().Attach(func() {
		if a.spracheCombo != nil {
			a.wechsleSprache(a.spracheCombo.CurrentIndex())
		}
	})
	a.ladeSpracheInCombo()

	// Update-Hinweis (wird nur bei neuerer Version sichtbar)
	a.baueUpdateBanner(mw)

	// Bereich 1: gefuehrter Start
	a.baueSteuerung(mw)
	tabs := pruefeWert(walk.NewTabWidget(mw))
	weich(layout.SetStretchFactor(tabs, 5))
	page := func(de, en string, scroll bool) walk.Container {
		t := pruefeWert(walk.NewTabPage())
		a.pages = append(a.pages, t)
		a.pageNames = append(a.pageNames, [2]string{de, en})
		title := de
		if a.aktuSprache() == "en" {
			title = en
		}
		muss(t.SetTitle("   " + title + "   "))
		muss(t.SetLayout(walk.NewVBoxLayout()))
		muss(tabs.Pages().Add(t))
		if !scroll {
			return t
		}
		v := pruefeWert(walk.NewScrollView(t))
		v.SetScrollbars(false, true)
		l := walk.NewVBoxLayout()
		muss(l.SetSpacing(10))
		muss(v.SetLayout(l))
		return v
	}
	// Der fruehere Start-Assistent im Hauptfenster ist durch das eigene
	// Onboarding-Fenster ersetzt. Die Felder bleiben fuer Konfiguration und
	// Aktionen im Hintergrund bestehen, werden aber nicht mehr angezeigt.
	setup := pruefeWert(walk.NewComposite(mw))
	setup.SetVisible(false)
	a.baueStartBereich(setup)
	crew := page("Besatzung", "Crew", true)
	a.mustLabel(crew, "02   –   08     •     Galaxy Unwritten", a.schriftNormal, farbeOrange)
	hint := "Platz 1 ist der Begleiter aus der Einrichtung. Weitere Begleiter im Spiel einladen und die Namen hier exakt übernehmen. Leere Plätze bleiben frei. Alle teilen Modell und Tageslimit."
	a.mustTextLabel(crew, hint, farbeLeise)
	grid := a.newFormGrid(crew)
	for i := range a.crew {
		e := pruefeWert(walk.NewLineEdit(grid.parent))
		a.crew[i] = e
		e.SetFont(a.schriftNormal)
		e.EditingFinished().Attach(func() { a.speichereStill() })
		grid.addRow(a, fmt.Sprintf("%02d", i+2), e)
	}
	pruefeWert(walk.NewVSpacer(crew))
	a.baueChat(page("Testchat", "Test chat", false))
	logs := page("Protokoll", "Activity", false)
	te := pruefeWert(walk.NewTextEditWithStyle(logs, win.WS_VSCROLL|win.ES_AUTOVSCROLL))
	a.protokoll = te
	muss(te.SetReadOnly(true))
	te.SetFont(a.schriftNormal)
	settings := page("Einstellungen", "Settings", true)
	a.baueEinstellungen(settings)
	pruefeWert(walk.NewVSpacer(settings))
	muss(tabs.SetCurrentIndex(0))
	// Info-Fusszeile mit Info-Knopf (zeigt die fuenf Verantwortungs-Saetze).
	fussZeile := pruefeWert(walk.NewComposite(mw))
	fussLay := walk.NewHBoxLayout()
	weich(fussLay.SetMargins(walk.Margins{}))
	weich(fussLay.SetSpacing(8))
	weich(fussZeile.SetLayout(fussLay))
	lbl := pruefeWert(walk.NewTextLabel(fussZeile))
	a.infoLabel = lbl
	lbl.SetFont(a.schriftNormal)
	lbl.SetTextColor(farbeLeise)
	weich(lbl.SetText("Galaxy Unwritten   ·   Wingvox " + a.version))
	weich(fussLay.SetStretchFactor(lbl, 1))
	hilfeBtn := pruefeWert(walk.NewPushButton(fussZeile))
	a.hilfeBtn = hilfeBtn
	hilfeBtn.SetFont(a.schriftButton)
	a.merkeText(hilfeBtn, "Geht nicht? Hier prüfen")
	hilfeBtn.Clicked().Attach(func() { a.zeigeErsteHilfe() })
	logBtn := pruefeWert(walk.NewPushButton(fussZeile))
	a.protokollBtn = logBtn
	logBtn.SetFont(a.schriftButton)
	a.merkeText(logBtn, "Protokoll-Datei öffnen")
	logBtn.Clicked().Attach(func() { a.oeffneProtokollDatei() })
	infoBtn := pruefeWert(walk.NewPushButton(fussZeile))
	infoBtn.SetFont(a.schriftButton)
	a.merkeText(infoBtn, "Info")
	infoBtn.Clicked().Attach(func() { a.zeigeInfo() })

	mw.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		startuplog.Log("GUI: Fenster-Schliessen angefordert (reason=%v, allowClose=%v)", reason, a.allowClose)
		if a.allowClose {
			return
		}
		*canceled = true
		a.schliessenAnfrage()
	})

	return nil
}

// zeigeAnleitung oeffnet ein eigenes Fenster mit der fest eingebauten,
// scrollbaren Schritt-fuer-Schritt-Anleitung.
func (a *app) zeigeAnleitung() {
	anleitung := texte.Anleitung(a.aktuSprache())
	dlg, err := walk.NewDialog(a.mw)
	if err != nil {
		walk.MsgBox(a.mw, AppName+" – "+a.t("Anleitung"), anleitung, walk.MsgBoxIconInformation)
		return
	}
	defer dlg.Dispose()
	weich(dlg.SetTitle(AppName + " – " + a.t("Anleitung")))
	weich(dlg.SetMinMaxSize(walk.Size{Width: 560, Height: 420}, walk.Size{}))
	weich(dlg.SetSize(walk.Size{Width: 780, Height: 700}))
	lay := walk.NewVBoxLayout()
	weich(lay.SetMargins(walk.Margins{HNear: 14, VNear: 12, HFar: 14, VFar: 12}))
	weich(lay.SetSpacing(8))
	weich(dlg.SetLayout(lay))

	te, err := walk.NewTextEditWithStyle(dlg, win.WS_VSCROLL|win.ES_AUTOVSCROLL)
	if err == nil {
		weich(te.SetReadOnly(true))
		te.SetFont(a.schriftNormal)
		weich(te.SetText(anleitung))
		weich(lay.SetStretchFactor(te, 1))
	}

	zeile := pruefeWert(walk.NewComposite(dlg))
	zeileLay := walk.NewHBoxLayout()
	weich(zeileLay.SetMargins(walk.Margins{}))
	weich(zeileLay.SetSpacing(8))
	weich(zeile.SetLayout(zeileLay))
	pruefeWert(walk.NewHSpacer(zeile))
	schliessenBtn := pruefeWert(walk.NewPushButton(zeile))
	schliessenBtn.SetFont(a.schriftButton)
	a.merkeText(schliessenBtn, "Schließen")
	schliessenBtn.Clicked().Attach(func() { dlg.Accept() })
	weich(dlg.SetCancelButton(schliessenBtn))
	dlg.Run()
}

func (a *app) baueStartBereich(parent walk.Container) {
	c := pruefeWert(walk.NewComposite(parent))
	a.startBereich = c
	lay := walk.NewVBoxLayout()
	weich(lay.SetMargins(walk.Margins{}))
	weich(lay.SetSpacing(9))
	weich(c.SetLayout(lay))

	a.mustLabel(c, "Schritt 1: Anbieter wählen", a.schriftAbschnitt, farbeText)

	combo := pruefeWert(walk.NewDropDownBox(c))
	a.anbieterCombo = combo
	combo.SetFont(a.schriftNormal)
	namen := []string{}
	ids := []string{}
	// Empfohlene zuerst, danach alle Presets aus Paket B, "Eigener Endpunkt" zuletzt.
	hinzu := func(id string) {
		for _, vorhanden := range ids {
			if vorhanden == id {
				return
			}
		}
		p, ok := provider.Preset(id)
		if !ok && id != "custom" {
			return
		}
		if id == "custom" {
			namen = append(namen, a.t("Eigener Endpunkt"))
		} else {
			namen = append(namen, a.t(p.Name))
		}
		ids = append(ids, id)
	}
	hinzu("openrouter")
	hinzu("gemini")
	for _, p := range provider.Presets() {
		if p.ID == "custom" {
			continue
		}
		hinzu(p.ID)
	}
	hinzu("custom")
	a.anbieterIDs = ids
	weich(combo.SetModel(namen))
	combo.CurrentIndexChanged().Attach(func() {
		if a.loading {
			return
		}
		neuID := a.gewaehlterAnbieter()
		if neuID != a.cfg.Anbieter {
			a.cfg.BildschirmAnsehen = false
			a.aktualisiereBildschirmSchalter()
			weich(a.keyEdit.SetText(""))
			weich(a.customKey.SetText(""))
			// Modell passt nicht mehr zum neuen Anbieter: neu vorschlagen lassen.
			weich(a.modellCombo.SetText(""))
			if neuID == "custom" {
				weich(a.modellCombo.SetText(strings.TrimSpace(a.customModell.Text())))
			}
		}
		a.wendeAnbieterAn(false)
		a.speichereStill()
	})

	a.anbieterHinweis = a.mustTextLabel(c, "", farbeLeise)
	a.openrouterHinweis = a.mustTextLabel(c, "", farbeOrange)
	if p, ok := provider.Preset("openrouter"); ok && strings.TrimSpace(p.TagesHinweis) != "" {
		weich(a.openrouterHinweis.SetText(a.t(p.TagesHinweis)))
	} else {
		weich(a.openrouterHinweis.SetText(a.t("Bei OpenRouter gibt es kostenlose Modelle mit einer Tagesgrenze (ca. 50 Anfragen pro Tag).")))
	}

	// Lokal-Box
	lb := pruefeWert(walk.NewComposite(c))
	a.lokalBox = lb
	lbLay := walk.NewVBoxLayout()
	weich(lbLay.SetMargins(walk.Margins{}))
	weich(lbLay.SetSpacing(9))
	weich(lb.SetLayout(lbLay))
	a.lokalEmpfehlung = a.mustTextLabel(lb, "", farbeText)
	a.aktualisiereLokalEmpfehlung()
	lbtn := pruefeWert(walk.NewPushButton(lb))
	a.lokalBtn = lbtn
	lbtn.SetFont(a.schriftGross)
	a.merkeText(lbtn, "Lokale KI einrichten (kostenlos, ohne Konto)")
	lbtn.Clicked().Attach(func() { a.starteLokalEinrichtung() })
	pb := pruefeWert(walk.NewProgressBar(lb))
	a.lokalFortschritt = pb
	pb.SetRange(0, 100)
	pb.SetValue(0)
	a.lokalStatusLabel = a.mustTextLabel(lb, "", farbeOrange)
	a.lokalStatusLabel.SetVisible(false)
	wbtn := pruefeWert(walk.NewPushButton(lb))
	a.lokalWechselBtn = wbtn
	wbtn.SetFont(a.schriftButton)
	a.merkeText(wbtn, "Auf stärkeres Modell wechseln (Qwen3 8B, ca. 5,2 GB)")
	wbtn.SetVisible(false)
	wbtn.Clicked().Attach(func() { a.starteLokalWechsel() })

	// Schritt 2: Schluessel
	a.mustLabel(c, "Schritt 2: Schlüssel", a.schriftAbschnitt, farbeText)
	kb := pruefeWert(walk.NewComposite(c))
	a.keyBereich = kb
	kbLay := walk.NewHBoxLayout()
	weich(kbLay.SetMargins(walk.Margins{}))
	weich(kbLay.SetSpacing(8))
	weich(kb.SetLayout(kbLay))
	a.keyLabel = a.mustLabel(kb, "Schlüssel:", a.schriftNormal, farbeText)
	a.keyEdit = pruefeWert(walk.NewLineEdit(kb))
	a.keyEdit.SetPasswordMode(true)
	a.keyEdit.SetFont(a.schriftNormal)
	weich(a.keyEdit.SetCueBanner(a.t("Dein API-Schlüssel (bleibt lokal)")))
	weich(kbLay.SetStretchFactor(a.keyEdit, 3))
	a.keyEdit.EditingFinished().Attach(func() {
		if a.gewaehlterAnbieter() == "custom" {
			weich(a.customKey.SetText(a.keyEdit.Text()))
		}
		a.speichereStill()
	})
	a.keinKontoBtn = pruefeWert(walk.NewPushButton(kb))
	a.keinKontoBtn.SetFont(a.schriftButton)
	a.merkeText(a.keinKontoBtn, "Ich habe noch kein Konto")
	a.keinKontoBtn.Clicked().Attach(func() { a.zeigeKontoHilfe() })
	a.anleitungLabel = a.mustTextLabel(c, "", farbeLeise)
	a.keinKeyLabel = a.mustTextLabel(c, "Für Lokal brauchst du keinen Schlüssel – alles läuft auf deinem PC.", farbeLeise)

	// Schritt 3: Name
	a.mustLabel(c, "Schritt 3: Name deines Begleiters", a.schriftAbschnitt, farbeText)
	grid := a.newFormGrid(c)
	a.nameEdit = pruefeWert(walk.NewLineEdit(grid.parent))
	a.nameEdit.SetFont(a.schriftNormal)
	weich(a.nameEdit.SetCueBanner(a.t("z. B. Nova")))
	a.nameEdit.EditingFinished().Attach(func() { a.speichereStill() })
	grid.addRow(a, "Name:", a.nameEdit)
	a.mustTextLabel(c, "Lege den Begleiter im Spiel unter „AI companions“ mit genau diesem Namen an.", farbeLeise)

	// Schritt 4: Test + Start
	a.mustLabel(c, "Schritt 4: Verbindung testen und starten", a.schriftAbschnitt, farbeText)
	tbtn := pruefeWert(walk.NewPushButton(c))
	a.testBtn = tbtn
	tbtn.SetFont(a.schriftButton)
	a.merkeText(tbtn, "Verbindung testen")
	tbtn.Clicked().Attach(func() { a.starteVerbindungstest() })
	a.testStatusLabel = a.mustTextLabel(c, "", farbeText)
}

func (a *app) baueSteuerung(parent walk.Container) {

	row := pruefeWert(walk.NewComposite(parent))
	rowLay := walk.NewHBoxLayout()
	weich(rowLay.SetMargins(walk.Margins{}))
	weich(rowLay.SetSpacing(12))
	weich(row.SetLayout(rowLay))

	a.statusLabel = a.mustLabel(row, "○ Getrennt", a.schriftAbschnitt, farbeText)
	weich(rowLay.SetStretchFactor(a.statusLabel, 2))
	a.controlBtn = pruefeWert(walk.NewPushButton(row))
	a.controlBtn.SetFont(a.schriftGross)
	a.merkeText(a.controlBtn, "Start")
	a.controlBtn.Clicked().Attach(func() {
		if a.istAktiv() || a.starting || a.stopping {
			a.stoppeBegleiter()
		} else {
			a.starteBegleiter()
		}
	})
	weich(rowLay.SetStretchFactor(a.controlBtn, 1))

	a.beendenBtn = pruefeWert(walk.NewPushButton(row))
	a.beendenBtn.SetFont(a.schriftButton)
	a.merkeText(a.beendenBtn, "Beenden")
	a.beendenBtn.Clicked().Attach(func() { a.beenden() })

	a.statusDetail = a.mustTextLabel(parent, "", farbeLeise)
	a.technikLabel = a.mustTextLabel(parent, "", farbeLeise)
	a.modellInfo = a.mustLabel(parent, "", a.schriftNormal, farbeText)
	a.quotaInfo = a.mustLabel(parent, "", a.schriftNormal, farbeText)
	a.quotaWarnung = a.mustTextLabel(parent, "", farbeOrange)
	a.quotaWarnung.SetVisible(false)
	link := pruefeWert(walk.NewLinkLabel(parent))
	a.quotaLink = link
	link.SetFont(a.schriftNormal)
	weich(link.SetText(`<a href="https://openrouter.ai/settings/credits">` + a.t("Guthaben aufladen") + `</a>`))
	link.SetVisible(false)
	link.LinkActivated().Attach(func(l *walk.LinkLabelLink) {
		url := l.URL()
		if strings.TrimSpace(url) == "" {
			url = a.kontoLinkURL()
		}
		oeffneLink(url)
	})

}
func (a *app) baueChat(parent walk.Container) {
	// Begleiter testen: kleine Eingabe direkt im Hauptfenster, ohne Spielstart.
	a.mustLabel(parent, "Begleiter testen", a.schriftAbschnitt, farbeOrange)
	chatRow := pruefeWert(walk.NewComposite(parent))
	chatLay := walk.NewHBoxLayout()
	weich(chatLay.SetMargins(walk.Margins{}))
	weich(chatLay.SetSpacing(8))
	weich(chatRow.SetLayout(chatLay))
	a.testChatEdit = pruefeWert(walk.NewLineEdit(chatRow))
	a.testChatEdit.SetFont(a.schriftNormal)
	weich(a.testChatEdit.SetCueBanner(a.t("Frage an den Begleiter (ohne Spielstart) …")))
	weich(chatLay.SetStretchFactor(a.testChatEdit, 1))
	a.testChatEdit.KeyPress().Attach(func(key walk.Key) {
		if key == walk.KeyReturn {
			a.starteTestChat()
		}
	})
	a.testChatBtn = pruefeWert(walk.NewPushButton(chatRow))
	a.testChatBtn.SetFont(a.schriftButton)
	a.merkeText(a.testChatBtn, "Begleiter testen")
	a.testChatBtn.Clicked().Attach(func() { a.starteTestChat() })
	ans := pruefeWert(walk.NewTextEdit(parent))
	a.testChatAntwort = ans
	weich(ans.SetReadOnly(true))
	ans.SetFont(a.schriftNormal)
	weich(ans.SetMinMaxSize(walk.Size{Width: 0, Height: 52}, walk.Size{}))
	a.testChatStatus = a.mustTextLabel(parent, "", farbeLeise)
	weich(a.testChatStatus.SetText(a.t("Antwort erscheint hier. Fragen zählen beim Tageszähler mit.")))
}

func (a *app) baueEinstellungen(parent walk.Container) {
	c := pruefeWert(walk.NewComposite(parent))
	a.settingsBereich = c
	lay := walk.NewVBoxLayout()
	weich(lay.SetMargins(walk.Margins{}))
	weich(lay.SetSpacing(9))
	weich(c.SetLayout(lay))

	grid := a.newFormGrid(c)
	a.modellCombo = pruefeWert(walk.NewComboBox(grid.parent))
	a.modellCombo.SetFont(a.schriftNormal)
	a.modellCombo.EditingFinished().Attach(func() {
		if a.gewaehlterAnbieter() == "custom" {
			weich(a.customModell.SetText(strings.TrimSpace(a.modellCombo.Text())))
		}
		a.speichereStill()
	})
	a.modellCombo.EditingFinished().Attach(func() { a.aktualisiereBildHinweis() })
	grid.addRow(a, "Modell (Handwahl):", a.modellCombo)
	a.modellHinweis = a.mustTextLabel(grid.parent, "", farbeLeise)
	grid.addFull(a.modellHinweis)
	a.bildHinweis = a.mustTextLabel(grid.parent, "", farbeOrange)
	grid.addFull(a.bildHinweis)

	a.mustLabel(c, "Eigener Endpunkt (nur für „Eigener Endpunkt“):", a.schriftNormal, farbeOrange)
	grid2 := a.newFormGrid(c)
	a.customURL = pruefeWert(walk.NewLineEdit(grid2.parent))
	a.customURL.SetFont(a.schriftNormal)
	weich(a.customURL.SetCueBanner(a.t("https://…/v1")))
	a.customURL.TextChanged().Attach(func() {
		if !a.loading && a.gewaehlterAnbieter() == "custom" {
			weich(a.customKey.SetText(""))
			a.cfg.BildschirmAnsehen = false
			a.aktualisiereBildschirmSchalter()
			weich(a.keyEdit.SetText(""))
		}
	})
	a.customURL.EditingFinished().Attach(func() { a.speichereStill() })
	grid2.addRow(a, "Basis-URL:", a.customURL)
	a.customKey = pruefeWert(walk.NewLineEdit(grid2.parent))
	a.customKey.SetPasswordMode(true)
	a.customKey.SetFont(a.schriftNormal)
	weich(a.customKey.SetCueBanner(a.t("Schlüssel (falls nötig)")))
	a.customKey.EditingFinished().Attach(func() {
		if a.gewaehlterAnbieter() == "custom" {
			weich(a.keyEdit.SetText(a.customKey.Text()))
		}
		a.speichereStill()
	})
	grid2.addRow(a, "Schlüssel:", a.customKey)
	a.customModell = pruefeWert(walk.NewLineEdit(grid2.parent))
	a.customModell.SetFont(a.schriftNormal)
	weich(a.customModell.SetCueBanner(a.t("Modellname beim Anbieter")))
	a.customModell.EditingFinished().Attach(func() {
		if a.gewaehlterAnbieter() == "custom" {
			weich(a.modellCombo.SetText(strings.TrimSpace(a.customModell.Text())))
		}
		a.speichereStill()
	})
	grid2.addRow(a, "Modell:", a.customModell)

	grid3 := a.newFormGrid(c)
	a.warteEdit = pruefeWert(walk.NewLineEdit(grid3.parent))
	a.warteEdit.SetFont(a.schriftNormal)
	weich(a.warteEdit.SetCueBanner("Standard: " + strconv.Itoa(config.StandardWarteSekunden)))
	a.warteEdit.EditingFinished().Attach(func() { a.speichereStill() })
	grid3.addRow(a, "Warte-Sekunden:", a.warteEdit)

	bBtn := pruefeWert(walk.NewPushButton(grid3.parent))
	a.bildschirmBtn = bBtn
	bBtn.SetFont(a.schriftButton)
	bBtn.Clicked().Attach(func() {
		if !a.cfg.BildschirmAnsehen {
			msg := "Alle Begleiter dürfen Spielbilder an das ausgewählte Modell senden. Bei Cloud-Anbietern verlassen die Bilder deinen PC. Erlauben?"
			if a.aktuSprache() == "en" {
				msg = "All companions may send game screenshots to the selected model. Cloud providers receive these images. Allow?"
			}
			if walk.MsgBox(a.mw, AppName, msg, walk.MsgBoxYesNo|walk.MsgBoxIconWarning|walk.MsgBoxDefButton2) != walk.DlgCmdYes {
				return
			}
		}
		a.cfg.BildschirmAnsehen = !a.cfg.BildschirmAnsehen
		a.aktualisiereBildschirmSchalter()
		a.speichereStill()
	})
	grid3.addRow(a, "Bildschirm ansehen:", bBtn)

	gLabel := a.mustLabel(grid3.parent, "Grafikkarte schonen:", a.schriftNormal, farbeText)
	a.grakaLabel = gLabel
	gCombo := pruefeWert(walk.NewDropDownBox(grid3.parent))
	a.grakaCombo = gCombo
	gCombo.SetFont(a.schriftNormal)
	weich(gCombo.SetModel([]string{a.t("ausgewogen (Grafikkarte nutzen)"), a.t("leise (Grafikkarte schonen)")}))
	weich(gCombo.SetCurrentIndex(0))
	gCombo.CurrentIndexChanged().Attach(func() {
		if a.loading {
			return
		}
		if gCombo.CurrentIndex() == 1 {
			a.cfg.GrakaSchonen = "leise"
		} else {
			a.cfg.GrakaSchonen = "ausgewogen"
		}
		a.speichereStill()
	})
	grid3.addRow(a, "Grafikkarte schonen:", gCombo)

	ordnerRow := walk.NewHBoxLayout()
	weich(ordnerRow.SetMargins(walk.Margins{}))
	weich(ordnerRow.SetSpacing(8))
	ordnerC := pruefeWert(walk.NewComposite(grid3.parent))
	weich(ordnerC.SetLayout(ordnerRow))
	a.spielOrdnerEdit = pruefeWert(walk.NewLineEdit(ordnerC))
	weich(a.spielOrdnerEdit.SetReadOnly(true))
	a.spielOrdnerEdit.SetFont(a.schriftNormal)
	weich(ordnerRow.SetStretchFactor(a.spielOrdnerEdit, 3))
	a.ordnerBtn = pruefeWert(walk.NewPushButton(ordnerC))
	a.ordnerBtn.SetFont(a.schriftButton)
	a.merkeText(a.ordnerBtn, "Spielordner wählen …")
	a.ordnerBtn.Clicked().Attach(func() { a.waehleSpielordner() })
	grid3.addRow(a, "Spielordner:", ordnerC)

	a.autostartCheck = pruefeWert(walk.NewCheckBox(grid3.parent))
	a.autostartCheck.SetFont(a.schriftNormal)
	a.merkeText(a.autostartCheck, "Automatisch starten, wenn Galaxy Unwritten startet")
	a.autostartCheck.SetChecked(a.cfg.AutostartSpiel)
	a.autostartCheck.CheckedChanged().Attach(func() {
		if a.loading {
			return
		}
		a.cfg.AutostartSpiel = a.autostartCheck.Checked()
		a.speichereStill()
		if a.spielWache != nil {
			a.spielWache.SetzeAktiv(a.cfg.AutostartSpiel)
		}
		if a.cfg.AutostartSpiel {
			a.protokolliere(a.t("Automatischer Start bei Spielstart aktiviert."))
		} else {
			a.warteAufSpiel = false
			a.autoVerbunden = false
			if !a.istAktiv() && !a.starting && !a.stopping {
				a.setzeStatus(companion.StatusGetrennt, a.t("Nicht verbunden. Drücke „Start“, wenn du wieder loslegen willst."))
			}
			a.protokolliere(a.t("Automatischer Start bei Spielstart deaktiviert."))
		}
	})
	grid3.addFull(a.autostartCheck)

	a.autoUpdateCheck = pruefeWert(walk.NewCheckBox(grid3.parent))
	a.autoUpdateCheck.SetFont(a.schriftNormal)
	a.merkeText(a.autoUpdateCheck, "Automatische Updates")
	a.autoUpdateCheck.SetChecked(a.cfg.AutoUpdate)
	a.autoUpdateCheck.CheckedChanged().Attach(func() {
		if a.loading {
			return
		}
		a.mu.Lock()
		a.cfg.AutoUpdate = a.autoUpdateCheck.Checked()
		aktiv := a.cfg.AutoUpdate
		a.mu.Unlock()
		a.speichereStill()
		if aktiv {
			a.protokolliere(a.t("Automatische Updates aktiviert."))
		} else {
			a.protokolliere(a.t("Automatische Updates deaktiviert."))
		}
	})
	grid3.addFull(a.autoUpdateCheck)

	lb2 := pruefeWert(walk.NewPushButton(grid3.parent))
	a.lokalBtn2 = lb2
	lb2.SetFont(a.schriftButton)
	a.merkeText(lb2, "Lokale KI einrichten (kostenlos, ohne Konto)")
	lb2.Clicked().Attach(func() { a.starteLokalEinrichtung() })
	grid3.addFull(lb2)

	onbBtn := pruefeWert(walk.NewPushButton(grid3.parent))
	onbBtn.SetFont(a.schriftButton)
	a.merkeText(onbBtn, "Einrichtung erneut durchlaufen")
	onbBtn.Clicked().Attach(func() { a.oeffneOnboardingErneut() })
	grid3.addFull(onbBtn)
}

type formGrid struct {
	parent *walk.Composite
	g      *walk.GridLayout
	row    int
}

func (a *app) newFormGrid(parent walk.Container) *formGrid {
	c := pruefeWert(walk.NewComposite(parent))
	g := walk.NewGridLayout()
	weich(g.SetMargins(walk.Margins{}))
	weich(g.SetSpacing(6))
	weich(c.SetLayout(g))
	weich(g.SetColumnStretchFactor(0, 1))
	weich(g.SetColumnStretchFactor(1, 5))
	return &formGrid{parent: c, g: g, row: 0}
}

func (f *formGrid) addFull(w walk.Widget) {
	weich(f.g.SetRange(w, walk.Rectangle{X: 0, Y: f.row, Width: 2, Height: 1}))
	f.row++
}

func (f *formGrid) addRow(a *app, text string, w walk.Widget) {
	l := a.mustLabel(f.parent, text, nil, farbeText)
	weich(f.g.SetRange(l, walk.Rectangle{X: 0, Y: f.row, Width: 1, Height: 1}))
	weich(f.g.SetRange(w, walk.Rectangle{X: 1, Y: f.row, Width: 1, Height: 1}))
	f.row++
}

func (a *app) mustLabel(parent walk.Container, text string, font *walk.Font, col walk.Color) *walk.Label {
	l, err := walk.NewLabel(parent)
	muss(err)
	a.merkeText(l, text)
	if font != nil {
		l.SetFont(font)
	}
	if col != 0 {
		l.SetTextColor(col)
	}
	return l
}

func (a *app) mustTextLabel(parent walk.Container, text string, col walk.Color) *walk.TextLabel {
	tl, err := walk.NewTextLabel(parent)
	muss(err)
	a.merkeText(tl, text)
	if col != 0 {
		tl.SetTextColor(col)
	}
	return tl
}

// wendeAnbieterAn aktualisiert sichtbare Felder, Hinweise und Modellvorschlaege
// fuer den gewaehlten Anbieter.
func (a *app) wendeAnbieterAn(initial bool) {
	if a.loading && !initial {
		return
	}
	id := a.gewaehlterAnbieter()
	idx := -1
	for i, v := range a.anbieterIDs {
		if v == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		// Unbekannter Anbieter aus alter Config: auf Gemini zurueckfallen.
		id = "gemini"
		for i, v := range a.anbieterIDs {
			if v == id {
				idx = i
				break
			}
		}
	}
	if idx >= 0 && a.anbieterCombo.CurrentIndex() != idx {
		weich(a.anbieterCombo.SetCurrentIndex(idx))
	}

	p, presetOK := provider.Preset(id)
	if !presetOK {
		startuplog.Errorf("GUI: Unbekannter Anbieter-Preset %q in den Einstellungen", id)
	}
	hinweis := ""
	if id == "custom" {
		hinweis = a.t("Freier OpenAI-kompatibler Endpunkt: Basis-URL, Schlüssel (falls nötig) und Modell unten eintragen.")
	} else {
		hinweis = strings.TrimSpace(a.t(p.KostenSatz) + " " + a.t(p.Hinweis))
	}
	weich(a.anbieterHinweis.SetText(hinweis))
	if id == "openrouter" {
		if ps, ok := provider.Preset("openrouter"); ok && strings.TrimSpace(ps.TagesHinweis) != "" {
			weich(a.openrouterHinweis.SetText(a.t(ps.TagesHinweis)))
		} else {
			weich(a.openrouterHinweis.SetText(a.t("Bei OpenRouter gibt es kostenlose Modelle mit einer Tagesgrenze (ca. 50 Anfragen pro Tag).")))
		}
	}
	a.openrouterHinweis.SetVisible(id == "openrouter")
	a.lokalBox.SetVisible(id == "ollama")
	a.keyBereich.SetVisible(id != "ollama")
	a.keinKeyLabel.SetVisible(id == "ollama")
	a.grakaLabel.SetVisible(id == "ollama")
	a.grakaCombo.SetVisible(id == "ollama")
	if id == "custom" {
		weich(a.keyLabel.SetText(a.t("Schlüssel (falls nötig):")))
	} else {
		weich(a.keyLabel.SetText(a.t("Schlüssel:")))
	}
	if id == "custom" && !initial {
		if strings.TrimSpace(a.customKey.Text()) == "" && a.keyEdit.Text() != "" {
			weich(a.customKey.SetText(a.keyEdit.Text()))
		}
		if strings.TrimSpace(a.customModell.Text()) == "" && a.modellCombo.Text() != "" {
			weich(a.customModell.SetText(a.modellCombo.Text()))
		}
		if strings.TrimSpace(a.customURL.Text()) == "" && a.cfg.BasisURL != "" {
			weich(a.customURL.SetText(a.cfg.BasisURL))
		}
	}
	weich(a.anleitungLabel.SetText(a.t("")))
	a.aktualisiereModellVorschlaege(id, false)
	a.aktualisiereAnbieterAnzeige()
}

func (a *app) gewaehlterAnbieter() string {
	i := a.anbieterCombo.CurrentIndex()
	if i >= 0 && i < len(a.anbieterIDs) {
		return a.anbieterIDs[i]
	}
	return "gemini"
}

func (a *app) ladeConfigInFelder() {
	c := a.cfg
	idx := 0
	for i, id := range a.anbieterIDs {
		if id == c.Anbieter {
			idx = i
			break
		}
	}
	weich(a.anbieterCombo.SetCurrentIndex(idx))
	weich(a.keyEdit.SetText(c.Schluessel))
	weich(a.customKey.SetText(c.Schluessel))
	weich(a.nameEdit.SetText(c.BegleiterName))
	for i, e := range a.crew {
		weich(e.SetText(c.Weitere[i]))
	}
	weich(a.customURL.SetText(c.BasisURL))
	weich(a.warteEdit.SetText(strconv.Itoa(c.WarteSekunden)))
	weich(a.bildschirmBtn.SetText(a.bildschirmText(c.BildschirmAnsehen)))
	if a.autoUpdateCheck != nil {
		a.autoUpdateCheck.SetChecked(c.AutoUpdate)
	}
	a.ladeSpracheInCombo()
	if c.GrakaSchonen == "leise" {
		weich(a.grakaCombo.SetCurrentIndex(1))
	} else {
		weich(a.grakaCombo.SetCurrentIndex(0))
	}
	if strings.TrimSpace(c.SpielOrdner) != "" {
		weich(a.spielOrdnerEdit.SetText(c.SpielOrdner))
	} else {
		weich(a.spielOrdnerEdit.SetText(os.Getenv(game.EnvGameDir)))
	}
	weich(a.modellCombo.SetText(c.Modell))
	if c.Anbieter == "custom" {
		weich(a.customModell.SetText(c.Modell))
	} else {
		weich(a.customModell.SetText(""))
	}
}

func (a *app) bildschirmText(an bool) string {
	if an {
		return a.t("Bildschirm ansehen: AN")
	}
	return a.t("Bildschirm ansehen: AUS (Standard)")
}

func (a *app) aktualisiereBildschirmSchalter() {
	if a.bildschirmBtn != nil {
		weich(a.bildschirmBtn.SetText(a.bildschirmText(a.cfg.BildschirmAnsehen)))
	}
}

// ticker aktualisiert die Anzeige alle 500 ms aus dem Controller-Snapshot.
// Der Controller wird dabei nie aus dem GUI-Thread heraus aufgerufen.
func (a *app) ticker() {
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	hatteController := false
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
				// Im Leerlauf keine Oberflaeche wecken; nur einmal nach dem Stopp
				// den Zustand zuruecksetzen.
				if hatteController {
					hatteController = false
					a.ui(func() { a.zeigeOhneController() })
				}
				continue
			}
			hatteController = true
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
				a.aktSnap = snap
				a.hatSnap = true
				a.zeigeSnapshot(snap)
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
	z := logZeile{Zeit: time.Now().Format("15:04:05"), Text: text}
	a.guiLogs = append(a.guiLogs, z)
	if len(a.guiLogs) > 400 {
		a.guiLogs = a.guiLogs[len(a.guiLogs)-400:]
	}
	if a.logDatei != nil {
		weich(a.logDatei.Schreibe(text))
	}
	a.aktualisiereProtokoll()
}

func (a *app) leeresProtokoll() {
	a.aktualisiereProtokoll()
}

func (a *app) aktualisiereProtokoll() {
	if a.protokoll == nil {
		return
	}
	alle := make([]companion.LogEntry, 0, len(a.letzteLogs)+64)
	alle = append(alle, a.letzteLogs...)
	if a.hatSnap {
		alle = append(alle, a.aktSnap.Protokoll...)
	}
	sort.SliceStable(alle, func(i, j int) bool { return alle[i].Zeit.Before(alle[j].Zeit) })
	var b strings.Builder
	for _, z := range a.guiLogs {
		fmt.Fprintf(&b, "[%s] %s\r\n", z.Zeit, z.Text)
	}
	for _, z := range alle {
		if z.Text == "" {
			continue
		}
		zeit := ""
		if !z.Zeit.IsZero() {
			zeit = z.Zeit.Local().Format("15:04:05")
		}
		marke := ""
		switch z.Art {
		case "antwort":
			marke = "💬 "
		case "fehler":
			marke = "⚠ "
		case "aktion":
			marke = "▶ "
		}
		fmt.Fprintf(&b, "[%s] %s%s\r\n", zeit, marke, z.Text)
	}
	neu := b.String()
	if neu == a.lastProtokoll {
		return
	}
	a.lastProtokoll = neu
	weich(a.protokoll.SetText(neu))
	l := len([]rune(neu))
	a.protokoll.SetTextSelection(l, l)
	a.protokoll.ScrollToCaret()
}

func (a *app) zeigeOhneController() {
	// Timer laeuft weiter; Anzeige bleibt stabil.
	if a.istAktiv() {
		return
	}
	// Falls der Controller inzwischen weg ist: Status zuruecksetzen.
	if a.hatSnap && !a.starting && !a.stopping {
		a.setzeStatus("getrennt", a.t("Nicht verbunden."))
	}
	if !a.hatSnap {
		a.zeigeIdleInfo()
	}
}

func (a *app) zeigeIdleInfo() {
	a.aktualisiereAnbieterAnzeige()
}

func (a *app) setzeStatus(status, detail string) {
	if status == companion.StatusGetrennt && a.warteAufSpiel {
		schluessel := status + "|warte"
		if schluessel != a.statusSchluessel {
			a.statusSchluessel = schluessel
			weich(a.statusLabel.SetText("○ " + a.t("Warte auf Spielstart …")))
			a.statusLabel.SetTextColor(farbeLeise)
		}
		weich(a.statusDetail.SetText(detail))
		return
	}
	if (status == companion.StatusWartet || status == companion.StatusArbeitet) && a.autoVerbunden {
		schluessel := status + "|auto"
		if schluessel != a.statusSchluessel {
			a.statusSchluessel = schluessel
			weich(a.statusLabel.SetText("● " + a.t("Automatisch verbunden")))
			a.statusLabel.SetTextColor(farbeOrange)
		}
		if detail != "" && detail != a.statusDetailText {
			a.statusDetailText = detail
			weich(a.statusDetail.SetText(detail))
		}
		a.aktualisiereTrayStatus()
		return
	}
	sym, text := a.statusSymbol(status)
	schluessel := status + "|" + sym + " " + text
	if schluessel != a.statusSchluessel {
		a.statusSchluessel = schluessel
		weich(a.statusLabel.SetText(sym + " " + text))
		switch status {
		case companion.StatusWartet, companion.StatusArbeitet:
			a.statusLabel.SetTextColor(farbeOrange)
		case companion.StatusVerbinde:
			a.statusLabel.SetTextColor(farbeText)
		default:
			a.statusLabel.SetTextColor(farbeLeise)
		}
	}
	if detail != "" && detail != a.statusDetailText {
		a.statusDetailText = detail
		weich(a.statusDetail.SetText(detail))
	}
	a.aktualisiereTrayStatus()
}

func (a *app) statusSymbol(status string) (string, string) {
	switch status {
	case companion.StatusVerbinde:
		return "◌", a.t("Verbinde …")
	case companion.StatusWartet:
		return "●", a.t("Wartet auf das Spiel")
	case companion.StatusArbeitet:
		return "◆", a.t("Arbeitet")
	default:
		return "○", a.t("Getrennt")
	}
}

func (a *app) zeigeSnapshot(snap companion.Snapshot) {
	a.setzeStatus(snap.Status, snap.StatusText)
	if snap.Fehler != "" {
		txt := strings.TrimSpace(snap.Fehler)
		if !strings.Contains(txt, "Was du jetzt tust:") && !strings.Contains(txt, "What to do now:") {
			tun := strings.TrimSpace(snap.WasTun)
			if tun == "" {
				tun = a.t("Lies die Meldung im Protokoll und drücke danach „Start“ oder „Verbindung testen“.")
			}
			txt += " " + a.t("Was du jetzt tust:") + " " + tun
		}
		weich(a.statusDetail.SetText(txt))
		if a.technikLabel != nil {
			weich(a.technikLabel.SetText(snap.Technik))
		}
	} else if a.technikLabel != nil {
		weich(a.technikLabel.SetText(""))
	}
	if snap.Modell != "" {
		a.cfg.Modell = snap.Modell
	}
	a.aktualisiereQuota(snap.AnfragenHeute, snap.TagesGrenze, snap.Modell)
	if snap.LogVersion != a.gezeigteLogVersion {
		a.gezeigteLogVersion = snap.LogVersion
		a.aktualisiereProtokoll()
	}
	if !a.runStatusErlaubt() {
		a.aktualisiereVerbindungsKnopf()
	}
}

func (a *app) aktualisiereQuota(heute, grenze int, modell string) {
	id := a.gewaehlterAnbieter()
	istOR := id == "openrouter" || a.aktSnap.Anbieter == "openrouter"
	if !a.quotaSichtGesetzt || istOR != a.quotaSichtbar {
		a.quotaSichtbar = istOR
		a.quotaSichtGesetzt = true
		a.modellInfo.SetVisible(istOR)
		a.quotaInfo.SetVisible(istOR)
	}
	if !istOR {
		a.zeigeQuotaLinks(false, false)
		return
	}
	if modell == "" {
		modell = strings.TrimSpace(a.modellCombo.Text())
	}
	if modell == "" {
		modell = a.t("automatisch (kostenloses Modell)")
	}
	if grenze <= 0 {
		if p, ok := provider.Preset("openrouter"); ok && p.TagesGrenze > 0 {
			grenze = p.TagesGrenze
		} else {
			grenze = 50
		}
	}
	if txt := a.t("Aktives Modell: %s", modell); txt != a.quotaModellText {
		a.quotaModellText = txt
		weich(a.modellInfo.SetText(txt))
	}
	if txt := a.t("Anfragen heute: %d von ca. %d", heute, grenze); txt != a.quotaZaehlerText {
		a.quotaZaehlerText = txt
		weich(a.quotaInfo.SetText(txt))
	}
	a.setzeQuotaWarnung(heute, grenze)
}

func (a *app) aktualisiereAnbieterAnzeige() {
	id := a.gewaehlterAnbieter()
	if id == "openrouter" {
		heute, grenze, modell := a.cfg.AnfragenHeute, 0, a.configModellFuerAnzeige()
		if p, ok := provider.Preset("openrouter"); ok {
			grenze = p.TagesGrenze
		}
		if a.hatSnap {
			heute, grenze, modell = a.aktSnap.AnfragenHeute, a.aktSnap.TagesGrenze, a.aktSnap.Modell
		}
		a.aktualisiereQuota(heute, grenze, modell)
	} else {
		a.modellInfo.SetVisible(false)
		a.quotaInfo.SetVisible(false)
		a.zeigeQuotaLinks(false, false)
	}
}

func (a *app) configModellFuerAnzeige() string {
	if strings.TrimSpace(a.modellCombo.Text()) != "" {
		return strings.TrimSpace(a.modellCombo.Text())
	}
	return a.cfg.Modell
}

func (a *app) istAktiv() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ctrl != nil
}

func (a *app) runStatusErlaubt() bool {
	return !a.starting && !a.stopping
}

// setzeEinstellungenAktiv sperrt Eingaben, die nur beim Start gelesen werden,
// solange der Begleiter laeuft (kein Anbieter-/Modellwechsel im Betrieb).
func (a *app) setzeEinstellungenAktiv(aktiv bool) {
	if a.anbieterCombo == nil {
		return
	}
	a.anbieterCombo.SetEnabled(aktiv)
	a.keyEdit.SetEnabled(aktiv)
	a.testBtn.SetEnabled(aktiv)
	a.hilfeBtn.SetEnabled(aktiv)
	if a.modellCombo != nil {
		a.modellCombo.SetEnabled(aktiv)
	}
	if a.customURL != nil {
		a.customURL.SetEnabled(aktiv)
		a.customKey.SetEnabled(aktiv)
		a.customModell.SetEnabled(aktiv)
	}
	if a.warteEdit != nil {
		a.warteEdit.SetEnabled(aktiv)
	}
	if a.bildschirmBtn != nil {
		a.bildschirmBtn.SetEnabled(aktiv)
	}
	if a.grakaCombo != nil {
		a.grakaCombo.SetEnabled(aktiv)
	}
	if a.nameEdit != nil {
		a.nameEdit.SetEnabled(aktiv)
		for _, e := range a.crew {
			e.SetEnabled(aktiv)
		}
	}
	if a.spielOrdnerEdit != nil {
		a.spielOrdnerEdit.SetEnabled(aktiv)
		a.ordnerBtn.SetEnabled(aktiv)
	}
	a.setzeLokalButtons(aktiv && !a.busyLokal)
}

func (a *app) aktualisiereVerbindungsKnopf() {
	a.mu.Lock()
	aktiv := a.ctrl != nil
	a.mu.Unlock()
	if a.starting {
		a.setzeEinstellungenAktiv(false)
		if a.startAbbruch {
			weich(a.controlBtn.SetText(a.t("Abbruch …")))
			a.controlBtn.SetEnabled(false)
		} else {
			weich(a.controlBtn.SetText(a.t("Abbrechen")))
			a.controlBtn.SetEnabled(true)
		}
		return
	}
	if a.stopping {
		a.setzeEinstellungenAktiv(false)
		weich(a.controlBtn.SetText(a.t("Stoppt …")))
		a.controlBtn.SetEnabled(false)
		return
	}
	a.controlBtn.SetEnabled(true)
	if aktiv {
		a.setzeEinstellungenAktiv(false)
		weich(a.controlBtn.SetText(a.t("Stopp")))
	} else {
		a.setzeEinstellungenAktiv(true)
		weich(a.controlBtn.SetText(a.t("Start")))
	}
}
