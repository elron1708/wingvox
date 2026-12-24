//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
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
	"galaxyspar/internal/provider"

	"github.com/lxn/walk"
	"github.com/lxn/win"
)

var (
	farbeHintergrund = walk.RGB(10, 24, 40)    // dunkles Glas-Blau
	farbeText        = walk.RGB(232, 241, 250) // helle Schrift
	farbeLeise       = walk.RGB(155, 182, 207) // Hinweise
	farbeOrange      = walk.RGB(255, 138, 42)  // Akzent
)

type logZeile struct {
	Zeit string
	Text string
}

type app struct {
	version  string
	cfgPath  string
	cfg      config.Config
	firstRun bool

	mw               *walk.MainWindow
	bgBrush          walk.Brush
	schriftTitel     *walk.Font
	schriftAbschnitt *walk.Font
	schriftNormal    *walk.Font
	schriftButton    *walk.Font
	schriftGross     *walk.Font

	// gefuehrter Start
	startBereich      *walk.Composite
	startToggle       *walk.PushButton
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
	nameEdit          *walk.LineEdit
	testBtn           *walk.PushButton
	testStatusLabel   *walk.TextLabel
	startBigBtn       *walk.PushButton

	// Steuerung
	statusLabel  *walk.Label
	statusDetail *walk.TextLabel
	controlBtn   *walk.PushButton
	modellInfo   *walk.Label
	quotaInfo    *walk.Label

	// Protokoll
	protokoll *walk.TextEdit

	// Mehr Einstellungen
	settingsToggle  *walk.PushButton
	settingsBereich *walk.Composite
	modellCombo     *walk.ComboBox
	modellHinweis   *walk.TextLabel
	customURL       *walk.LineEdit
	customKey       *walk.LineEdit
	customModell    *walk.LineEdit
	warteEdit       *walk.LineEdit
	bildschirmBtn   *walk.PushButton
	grakaLabel      *walk.Label
	grakaCombo      *walk.ComboBox
	spielOrdnerEdit *walk.LineEdit
	ordnerBtn       *walk.PushButton

	infoLabel *walk.TextLabel

	// Laufzeit
	mu        sync.Mutex
	ctrl      *companion.Controller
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
	statusDetailText   string
	quotaModellText    string
	quotaZaehlerText   string
	quotaSichtbar      bool
	quotaSichtGesetzt  bool

	stopTicker chan struct{}
	allowClose bool
	closing    bool
	loading    bool
	beendet    atomic.Bool
}

func runGUI(version string) int {
	pfad := config.DefaultPath()
	_, statErr := os.Stat(pfad)
	firstRun := errors.Is(statErr, os.ErrNotExist)
	cfg, err := config.Load(pfad)
	ladefehler := ""
	if err != nil {
		ladefehler = err.Error()
		cfg = config.Default()
	}
	if strings.TrimSpace(cfg.SpielOrdner) != "" {
		_ = os.Setenv(game.EnvGameDir, strings.TrimSpace(cfg.SpielOrdner))
	}
	a := &app{
		version:    version,
		cfgPath:    pfad,
		cfg:        cfg,
		firstRun:   firstRun,
		lokalInst:  lokal.NeueInstanz(),
		stopTicker: make(chan struct{}),
	}
	if err := a.baueFenster(); err != nil {
		fmt.Fprintln(os.Stderr, "Fenster konnte nicht aufgebaut werden:", err)
		return 1
	}
	if ladefehler != "" {
		a.protokolliere("Einstellungen konnten nicht gelesen werden: %s Was du jetzt tust: Prüfe die config.json oder starte mit Standardwerten.", ladefehler)
	}
	a.loading = true
	a.ladeConfigInFelder()
	a.wendeAnbieterAn(true)
	a.aktualisiereBildschirmSchalter()
	a.aktualisiereVerbindungsKnopf()
	a.loading = false
	if !firstRun && cfg.EinfuehrungZu {
		a.startBereich.SetVisible(false)
		a.startToggle.SetText("Erste Schritte anzeigen")
	} else {
		a.startBereich.SetVisible(true)
		a.startToggle.SetText("Erste Schritte ausblenden")
	}
	if a.anbieterIDs != nil && a.gewaehlterAnbieter() == "ollama" {
		a.anbieterCombo.SetCurrentIndex(a.anbieterCombo.CurrentIndex())
	}
	a.leeresProtokoll()
	go a.ticker()
	a.mw.Run()
	return 0
}

func muss(err error) {
	if err != nil {
		panic(err)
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
	mw.SetTitle(AppName)

	bg, err := walk.NewSolidColorBrush(farbeHintergrund)
	if err != nil {
		return err
	}
	a.bgBrush = bg
	mw.SetBackground(bg)
	mw.SetMinMaxSize(walk.Size{Width: 820, Height: 640}, walk.Size{})
	_ = mw.SetSize(walk.Size{Width: 980, Height: 900})

	if ico, err := walk.NewIconFromResourceId(2); err == nil {
		mw.SetIcon(ico)
	} else if exe, e := os.Executable(); e == nil {
		if ico2, e2 := walk.NewIconExtractedFromFile(exe, 0, 0); e2 == nil {
			mw.SetIcon(ico2)
		}
	}

	a.schriftTitel, _ = walk.NewFont("Segoe UI", 20, walk.FontBold)
	a.schriftAbschnitt, _ = walk.NewFont("Segoe UI", 12, walk.FontBold)
	a.schriftNormal, _ = walk.NewFont("Segoe UI", 10, 0)
	a.schriftButton, _ = walk.NewFont("Segoe UI", 10, walk.FontBold)
	a.schriftGross, _ = walk.NewFont("Segoe UI", 12, walk.FontBold)
	mw.SetFont(a.schriftNormal)

	layout := walk.NewVBoxLayout()
	_ = layout.SetMargins(walk.Margins{HNear: 18, VNear: 14, HFar: 18, VFar: 12})
	_ = layout.SetSpacing(8)
	if err := mw.SetLayout(layout); err != nil {
		return err
	}

	// Kopf
	kopfZeile, _ := walk.NewComposite(mw)
	kopfLayout := walk.NewVBoxLayout()
	_ = kopfLayout.SetMargins(walk.Margins{})
	_ = kopfLayout.SetSpacing(0)
	_ = kopfZeile.SetLayout(kopfLayout)
	_ = mustLabel(kopfZeile, AppName, a.schriftTitel, farbeOrange)
	_ = mustLabel(kopfZeile, AppUntertitel, a.schriftNormal, farbeLeise)

	// Umschalter fuer den gefuehrten Start und Knopf fuer die Anleitung. Beide
	// liegen ausserhalb des Bereichs, damit sie auch eingeklappt sichtbar bleiben.
	kopfKnoepfe, err := walk.NewComposite(mw)
	if err != nil {
		return err
	}
	kopfKnoepfeLay := walk.NewHBoxLayout()
	_ = kopfKnoepfeLay.SetMargins(walk.Margins{})
	_ = kopfKnoepfeLay.SetSpacing(8)
	_ = kopfKnoepfe.SetLayout(kopfKnoepfeLay)

	toggle, err := walk.NewPushButton(kopfKnoepfe)
	if err != nil {
		return err
	}
	a.startToggle = toggle
	toggle.SetFont(a.schriftButton)
	toggle.SetText("Erste Schritte ausblenden")
	toggle.Clicked().Attach(func() {
		sichtbar := !a.startBereich.Visible()
		a.startBereich.SetVisible(sichtbar)
		a.cfg.EinfuehrungZu = !sichtbar
		if sichtbar {
			a.startToggle.SetText("Erste Schritte ausblenden")
		} else {
			a.startToggle.SetText("Erste Schritte anzeigen")
		}
		a.speichereStill()
	})
	_ = kopfKnoepfeLay.SetStretchFactor(toggle, 1)

	anleitungBtn, err := walk.NewPushButton(kopfKnoepfe)
	if err != nil {
		return err
	}
	anleitungBtn.SetFont(a.schriftButton)
	anleitungBtn.SetText("Anleitung")
	anleitungBtn.Clicked().Attach(func() { a.zeigeAnleitung() })

	// Bereich 1: gefuehrter Start
	a.baueStartBereich(mw)

	// Steuerung
	a.baueSteuerung(mw)

	// Protokoll
	_ = mustLabel(mw, "Protokoll", a.schriftAbschnitt, farbeOrange)
	te, err := walk.NewTextEdit(mw)
	if err != nil {
		return err
	}
	a.protokoll = te
	te.SetReadOnly(true)
	te.SetFont(a.schriftNormal)
	// Textfeld bleibt hell fuer guten Kontrast; dunkler Hintergrund dominiert das Fenster.
	mainLayout, _ := mw.Layout().(*walk.BoxLayout)
	if mainLayout != nil {
		_ = mainLayout.SetStretchFactor(te, 3)
	}

	// Mehr Einstellungen
	a.baueEinstellungen(mw)

	// Info-Fusszeile mit Info-Knopf (zeigt die fuenf Verantwortungs-Saetze).
	fussZeile, _ := walk.NewComposite(mw)
	fussLay := walk.NewHBoxLayout()
	_ = fussLay.SetMargins(walk.Margins{})
	_ = fussLay.SetSpacing(8)
	_ = fussZeile.SetLayout(fussLay)
	lbl, _ := walk.NewTextLabel(fussZeile)
	a.infoLabel = lbl
	lbl.SetFont(a.schriftNormal)
	lbl.SetTextColor(farbeLeise)
	lbl.SetText("Inoffizielles Fan-Werkzeug. Nicht vom Entwickler von Galaxy Unwritten erstellt oder unterstützt.\n" +
		"Hinweis: Dein Schlüssel bleibt lokal. Es werden keine Daten hochgeladen – nur die Anfragen an den von dir gewählten Anbieter.")
	_ = fussLay.SetStretchFactor(lbl, 1)
	infoBtn, _ := walk.NewPushButton(fussZeile)
	infoBtn.SetFont(a.schriftButton)
	infoBtn.SetText("Info")
	infoBtn.Clicked().Attach(func() { a.zeigeInfo() })

	mw.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		if a.allowClose {
			return
		}
		*canceled = true
		a.schliessen()
	})

	return nil
}

// zeigeAnleitung oeffnet ein eigenes Fenster mit der fest eingebauten,
// scrollbaren Schritt-fuer-Schritt-Anleitung.
func (a *app) zeigeAnleitung() {
	dlg, err := walk.NewDialog(a.mw)
	if err != nil {
		walk.MsgBox(a.mw, AppName+" – Anleitung", anleitungText, walk.MsgBoxIconInformation)
		return
	}
	defer dlg.Dispose()
	dlg.SetTitle(AppName + " – Anleitung")
	_ = dlg.SetMinMaxSize(walk.Size{Width: 560, Height: 420}, walk.Size{})
	_ = dlg.SetSize(walk.Size{Width: 780, Height: 700})
	lay := walk.NewVBoxLayout()
	_ = lay.SetMargins(walk.Margins{HNear: 14, VNear: 12, HFar: 14, VFar: 12})
	_ = lay.SetSpacing(8)
	_ = dlg.SetLayout(lay)

	te, err := walk.NewTextEditWithStyle(dlg, win.WS_VSCROLL|win.ES_AUTOVSCROLL)
	if err == nil {
		te.SetReadOnly(true)
		te.SetFont(a.schriftNormal)
		_ = te.SetText(anleitungText)
		_ = lay.SetStretchFactor(te, 1)
	}

	zeile, _ := walk.NewComposite(dlg)
	zeileLay := walk.NewHBoxLayout()
	_ = zeileLay.SetMargins(walk.Margins{})
	_ = zeileLay.SetSpacing(8)
	_ = zeile.SetLayout(zeileLay)
	_, _ = walk.NewHSpacer(zeile)
	schliessenBtn, _ := walk.NewPushButton(zeile)
	schliessenBtn.SetFont(a.schriftButton)
	schliessenBtn.SetText("Schließen")
	schliessenBtn.Clicked().Attach(func() { dlg.Accept() })
	_ = dlg.SetCancelButton(schliessenBtn)
	dlg.Run()
}

func (a *app) baueStartBereich(parent walk.Container) {
	c, err := walk.NewComposite(parent)
	if err != nil {
		return
	}
	a.startBereich = c
	lay := walk.NewVBoxLayout()
	_ = lay.SetMargins(walk.Margins{})
	_ = lay.SetSpacing(4)
	_ = c.SetLayout(lay)

	_ = mustLabel(c, "Schritt 1: Anbieter wählen", a.schriftAbschnitt, farbeText)
	_ = mustTextLabel(c, "Am einfachsten ohne Kosten: OpenRouter (nur kostenlose Modelle) oder der Lokal-Modus. Bei Google Gemini ist die Gratis-Stufe in der EU (EWR) oft eingeschränkt.", farbeOrange)

	combo, err := walk.NewDropDownBox(c)
	if err != nil {
		return
	}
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
			namen = append(namen, "Eigener Endpunkt")
		} else {
			namen = append(namen, p.Name)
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
	_ = combo.SetModel(namen)
	combo.CurrentIndexChanged().Attach(func() {
		if a.loading {
			return
		}
		neuID := a.gewaehlterAnbieter()
		if neuID != a.cfg.Anbieter {
			// Modell passt nicht mehr zum neuen Anbieter: neu vorschlagen lassen.
			_ = a.modellCombo.SetText("")
			if neuID == "custom" {
				_ = a.modellCombo.SetText(strings.TrimSpace(a.customModell.Text()))
			}
		}
		a.wendeAnbieterAn(false)
		a.speichereStill()
	})

	a.anbieterHinweis = mustTextLabel(c, "", farbeLeise)
	a.openrouterHinweis = mustTextLabel(c, "", farbeOrange)
	if p, ok := provider.Preset("openrouter"); ok && strings.TrimSpace(p.TagesHinweis) != "" {
		a.openrouterHinweis.SetText(p.TagesHinweis)
	} else {
		a.openrouterHinweis.SetText("Bei OpenRouter gibt es kostenlose Modelle mit einer Tagesgrenze (ca. 50 Anfragen pro Tag).")
	}

	// Lokal-Box
	lb, _ := walk.NewComposite(c)
	a.lokalBox = lb
	lbLay := walk.NewVBoxLayout()
	_ = lbLay.SetMargins(walk.Margins{})
	_ = lbLay.SetSpacing(4)
	_ = lb.SetLayout(lbLay)
	gb, bekannt := lokal.GrafikspeicherGB()
	emp := lokal.EmpfehlungFuer(gb, bekannt)
	a.lokalEmpfehlung = mustTextLabel(lb,
		fmt.Sprintf("Lokal auf deinem PC: empfohlen wird %s (%s, Modell %s). %s",
			emp.Modell.Anzeige, emp.Modell.GroesseText, emp.Modell.ID, emp.Text),
		farbeText)
	lbtn, _ := walk.NewPushButton(lb)
	a.lokalBtn = lbtn
	lbtn.SetFont(a.schriftButton)
	lbtn.SetText("Lokal einrichten")
	lbtn.Clicked().Attach(func() { a.starteLokalEinrichtung() })
	pb, _ := walk.NewProgressBar(lb)
	a.lokalFortschritt = pb
	pb.SetRange(0, 100)
	pb.SetValue(0)

	// Schritt 2: Schluessel
	_ = mustLabel(c, "Schritt 2: Schlüssel", a.schriftAbschnitt, farbeText)
	kb, _ := walk.NewComposite(c)
	a.keyBereich = kb
	kbLay := walk.NewHBoxLayout()
	_ = kbLay.SetMargins(walk.Margins{})
	_ = kbLay.SetSpacing(8)
	_ = kb.SetLayout(kbLay)
	a.keyLabel = mustLabel(kb, "Schlüssel:", a.schriftNormal, farbeText)
	a.keyEdit, _ = walk.NewLineEdit(kb)
	a.keyEdit.SetPasswordMode(true)
	a.keyEdit.SetFont(a.schriftNormal)
	a.keyEdit.SetCueBanner("Dein API-Schlüssel (bleibt lokal)")
	_ = kbLay.SetStretchFactor(a.keyEdit, 3)
	a.keyEdit.EditingFinished().Attach(func() {
		if a.gewaehlterAnbieter() == "custom" {
			a.customKey.SetText(a.keyEdit.Text())
		}
		a.speichereStill()
	})
	a.keinKontoBtn, _ = walk.NewPushButton(kb)
	a.keinKontoBtn.SetFont(a.schriftButton)
	a.keinKontoBtn.SetText("Ich habe noch kein Konto")
	a.keinKontoBtn.Clicked().Attach(func() { a.zeigeKontoHilfe() })
	a.anleitungLabel = mustTextLabel(c, "", farbeLeise)
	a.keinKeyLabel = mustTextLabel(c, "Für Lokal brauchst du keinen Schlüssel – alles läuft auf deinem PC.", farbeLeise)

	// Schritt 3: Name
	_ = mustLabel(c, "Schritt 3: Name deines Begleiters", a.schriftAbschnitt, farbeText)
	grid := newFormGrid(c)
	a.nameEdit, _ = walk.NewLineEdit(grid.parent)
	a.nameEdit.SetFont(a.schriftNormal)
	a.nameEdit.SetCueBanner("z. B. Nova")
	a.nameEdit.EditingFinished().Attach(func() { a.speichereStill() })
	grid.addRow("Name:", a.nameEdit)
	_ = mustTextLabel(c, "Lege den Begleiter im Spiel unter „AI companions“ mit genau diesem Namen an.", farbeLeise)

	// Schritt 4: Test + Start
	_ = mustLabel(c, "Schritt 4: Verbindung testen und starten", a.schriftAbschnitt, farbeText)
	tbtn, _ := walk.NewPushButton(c)
	a.testBtn = tbtn
	tbtn.SetFont(a.schriftButton)
	tbtn.SetText("Verbindung testen")
	tbtn.Clicked().Attach(func() { a.starteVerbindungstest() })
	a.testStatusLabel = mustTextLabel(c, "", farbeText)
	sbtn, _ := walk.NewPushButton(c)
	a.startBigBtn = sbtn
	sbtn.SetFont(a.schriftGross)
	sbtn.SetText("Jetzt starten")
	sbtn.Clicked().Attach(func() { a.starteBegleiter() })
}

func (a *app) baueSteuerung(parent walk.Container) {
	_ = mustLabel(parent, "Steuerung", a.schriftAbschnitt, farbeOrange)
	row, _ := walk.NewComposite(parent)
	rowLay := walk.NewHBoxLayout()
	_ = rowLay.SetMargins(walk.Margins{})
	_ = rowLay.SetSpacing(12)
	_ = row.SetLayout(rowLay)

	a.statusLabel = mustLabel(row, "○ Getrennt", a.schriftAbschnitt, farbeText)
	_ = rowLay.SetStretchFactor(a.statusLabel, 2)
	a.controlBtn, _ = walk.NewPushButton(row)
	a.controlBtn.SetFont(a.schriftGross)
	a.controlBtn.SetText("Start")
	a.controlBtn.Clicked().Attach(func() {
		if a.istAktiv() || a.starting || a.stopping {
			a.stoppeBegleiter()
		} else {
			a.starteBegleiter()
		}
	})
	_ = rowLay.SetStretchFactor(a.controlBtn, 1)

	a.statusDetail = mustTextLabel(parent, "", farbeLeise)
	a.modellInfo = mustLabel(parent, "", a.schriftNormal, farbeText)
	a.quotaInfo = mustLabel(parent, "", a.schriftNormal, farbeText)
}

func (a *app) baueEinstellungen(parent walk.Container) {
	tgl, _ := walk.NewPushButton(parent)
	a.settingsToggle = tgl
	tgl.SetFont(a.schriftButton)
	tgl.SetText("Mehr Einstellungen anzeigen")
	tgl.Clicked().Attach(func() {
		sichtbar := !a.settingsBereich.Visible()
		a.settingsBereich.SetVisible(sichtbar)
		if sichtbar {
			tgl.SetText("Mehr Einstellungen ausblenden")
		} else {
			tgl.SetText("Mehr Einstellungen anzeigen")
		}
	})

	c, _ := walk.NewComposite(parent)
	a.settingsBereich = c
	c.SetVisible(false)
	lay := walk.NewVBoxLayout()
	_ = lay.SetMargins(walk.Margins{})
	_ = lay.SetSpacing(4)
	_ = c.SetLayout(lay)

	grid := newFormGrid(c)
	a.modellCombo, _ = walk.NewComboBox(grid.parent)
	a.modellCombo.SetFont(a.schriftNormal)
	a.modellCombo.EditingFinished().Attach(func() {
		if a.gewaehlterAnbieter() == "custom" {
			a.customModell.SetText(strings.TrimSpace(a.modellCombo.Text()))
		}
		a.speichereStill()
	})
	grid.addRow("Modell (Handwahl):", a.modellCombo)
	a.modellHinweis = mustTextLabel(grid.parent, "", farbeLeise)
	grid.addFull(a.modellHinweis)

	_ = mustLabel(c, "Eigener Endpunkt (nur für „Eigener Endpunkt“):", a.schriftNormal, farbeOrange)
	grid2 := newFormGrid(c)
	a.customURL, _ = walk.NewLineEdit(grid2.parent)
	a.customURL.SetFont(a.schriftNormal)
	a.customURL.SetCueBanner("https://…/v1")
	a.customURL.EditingFinished().Attach(func() { a.speichereStill() })
	grid2.addRow("Basis-URL:", a.customURL)
	a.customKey, _ = walk.NewLineEdit(grid2.parent)
	a.customKey.SetPasswordMode(true)
	a.customKey.SetFont(a.schriftNormal)
	a.customKey.SetCueBanner("Schlüssel (falls nötig)")
	a.customKey.EditingFinished().Attach(func() {
		if a.gewaehlterAnbieter() == "custom" {
			a.keyEdit.SetText(a.customKey.Text())
		}
		a.speichereStill()
	})
	grid2.addRow("Schlüssel:", a.customKey)
	a.customModell, _ = walk.NewLineEdit(grid2.parent)
	a.customModell.SetFont(a.schriftNormal)
	a.customModell.SetCueBanner("Modellname beim Anbieter")
	a.customModell.EditingFinished().Attach(func() {
		if a.gewaehlterAnbieter() == "custom" {
			_ = a.modellCombo.SetText(strings.TrimSpace(a.customModell.Text()))
		}
		a.speichereStill()
	})
	grid2.addRow("Modell:", a.customModell)

	grid3 := newFormGrid(c)
	a.warteEdit, _ = walk.NewLineEdit(grid3.parent)
	a.warteEdit.SetFont(a.schriftNormal)
	a.warteEdit.SetCueBanner("Standard: " + strconv.Itoa(config.StandardWarteSekunden))
	a.warteEdit.EditingFinished().Attach(func() { a.speichereStill() })
	grid3.addRow("Warte-Sekunden:", a.warteEdit)

	bBtn, _ := walk.NewPushButton(grid3.parent)
	a.bildschirmBtn = bBtn
	bBtn.SetFont(a.schriftButton)
	bBtn.Clicked().Attach(func() {
		a.cfg.BildschirmAnsehen = !a.cfg.BildschirmAnsehen
		a.aktualisiereBildschirmSchalter()
		a.speichereStill()
	})
	grid3.addRow("Bildschirm ansehen:", bBtn)

	gLabel := mustLabel(grid3.parent, "Grafikkarte schonen:", a.schriftNormal, farbeText)
	a.grakaLabel = gLabel
	gCombo, _ := walk.NewDropDownBox(grid3.parent)
	a.grakaCombo = gCombo
	gCombo.SetFont(a.schriftNormal)
	_ = gCombo.SetModel([]string{"ausgewogen (Grafikkarte nutzen)", "leise (Grafikkarte schonen)"})
	gCombo.SetCurrentIndex(0)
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
	grid3.addRow("Grafikkarte schonen:", gCombo)

	ordnerRow := walk.NewHBoxLayout()
	ordnerRow.SetMargins(walk.Margins{})
	_ = ordnerRow.SetSpacing(8)
	ordnerC, _ := walk.NewComposite(grid3.parent)
	_ = ordnerC.SetLayout(ordnerRow)
	a.spielOrdnerEdit, _ = walk.NewLineEdit(ordnerC)
	a.spielOrdnerEdit.SetReadOnly(true)
	a.spielOrdnerEdit.SetFont(a.schriftNormal)
	_ = ordnerRow.SetStretchFactor(a.spielOrdnerEdit, 3)
	a.ordnerBtn, _ = walk.NewPushButton(ordnerC)
	a.ordnerBtn.SetFont(a.schriftButton)
	a.ordnerBtn.SetText("Spielordner wählen …")
	a.ordnerBtn.Clicked().Attach(func() { a.waehleSpielordner() })
	grid3.addRow("Spielordner:", ordnerC)
}

type formGrid struct {
	parent *walk.Composite
	g      *walk.GridLayout
	row    int
}

func newFormGrid(parent walk.Container) *formGrid {
	c, _ := walk.NewComposite(parent)
	g := walk.NewGridLayout()
	g.SetMargins(walk.Margins{})
	_ = g.SetSpacing(6)
	_ = c.SetLayout(g)
	_ = g.SetColumnStretchFactor(0, 1)
	_ = g.SetColumnStretchFactor(1, 5)
	return &formGrid{parent: c, g: g, row: 0}
}

func (f *formGrid) addFull(w walk.Widget) {
	_ = f.g.SetRange(w, walk.Rectangle{X: 0, Y: f.row, Width: 2, Height: 1})
	f.row++
}

func (f *formGrid) addRow(text string, w walk.Widget) {
	l := mustLabel(f.parent, text, nil, farbeText)
	_ = f.g.SetRange(l, walk.Rectangle{X: 0, Y: f.row, Width: 1, Height: 1})
	_ = f.g.SetRange(w, walk.Rectangle{X: 1, Y: f.row, Width: 1, Height: 1})
	f.row++
}

func mustLabel(parent walk.Container, text string, font *walk.Font, col walk.Color) *walk.Label {
	l, err := walk.NewLabel(parent)
	muss(err)
	_ = l.SetText(text)
	if font != nil {
		l.SetFont(font)
	}
	if col != 0 {
		l.SetTextColor(col)
	}
	return l
}

func mustTextLabel(parent walk.Container, text string, col walk.Color) *walk.TextLabel {
	tl, err := walk.NewTextLabel(parent)
	muss(err)
	_ = tl.SetText(text)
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
		_ = a.anbieterCombo.SetCurrentIndex(idx)
	}

	p, _ := provider.Preset(id)
	hinweis := ""
	if id == "custom" {
		hinweis = "Freier OpenAI-kompatibler Endpunkt: Basis-URL, Schlüssel (falls nötig) und Modell unten eintragen."
	} else {
		hinweis = strings.TrimSpace(p.KostenSatz + " " + p.Hinweis)
	}
	a.anbieterHinweis.SetText(hinweis)
	a.openrouterHinweis.SetVisible(id == "openrouter")
	a.lokalBox.SetVisible(id == "ollama")
	a.keyBereich.SetVisible(id != "ollama")
	a.keinKeyLabel.SetVisible(id == "ollama")
	a.grakaLabel.SetVisible(id == "ollama")
	a.grakaCombo.SetVisible(id == "ollama")
	if id == "custom" {
		a.keyLabel.SetText("Schlüssel (falls nötig):")
	} else {
		a.keyLabel.SetText("Schlüssel:")
	}
	if id == "custom" && !initial {
		if strings.TrimSpace(a.customKey.Text()) == "" && a.keyEdit.Text() != "" {
			a.customKey.SetText(a.keyEdit.Text())
		}
		if strings.TrimSpace(a.customModell.Text()) == "" && a.modellCombo.Text() != "" {
			a.customModell.SetText(a.modellCombo.Text())
		}
		if strings.TrimSpace(a.customURL.Text()) == "" && a.cfg.BasisURL != "" {
			a.customURL.SetText(a.cfg.BasisURL)
		}
	}
	a.anleitungLabel.SetText("")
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
	_ = a.anbieterCombo.SetCurrentIndex(idx)
	a.keyEdit.SetText(c.Schluessel)
	a.customKey.SetText(c.Schluessel)
	a.nameEdit.SetText(c.BegleiterName)
	a.customURL.SetText(c.BasisURL)
	a.warteEdit.SetText(strconv.Itoa(c.WarteSekunden))
	a.bildschirmBtn.SetText(bildschirmText(c.BildschirmAnsehen))
	if c.GrakaSchonen == "leise" {
		_ = a.grakaCombo.SetCurrentIndex(1)
	} else {
		_ = a.grakaCombo.SetCurrentIndex(0)
	}
	if strings.TrimSpace(c.SpielOrdner) != "" {
		a.spielOrdnerEdit.SetText(c.SpielOrdner)
	} else {
		a.spielOrdnerEdit.SetText(os.Getenv(game.EnvGameDir))
	}
	_ = a.modellCombo.SetText(c.Modell)
	if c.Anbieter == "custom" {
		a.customModell.SetText(c.Modell)
	} else {
		a.customModell.SetText("")
	}
}

func bildschirmText(an bool) string {
	if an {
		return "Bildschirm ansehen: AN"
	}
	return "Bildschirm ansehen: AUS (Standard)"
}

func (a *app) aktualisiereBildschirmSchalter() {
	if a.bildschirmBtn != nil {
		a.bildschirmBtn.SetText(bildschirmText(a.cfg.BildschirmAnsehen))
	}
}

// ticker aktualisiert die Anzeige alle 500 ms aus dem Controller-Snapshot.
// Der Controller wird dabei nie aus dem GUI-Thread heraus aufgerufen.
func (a *app) ticker() {
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	hatteController := false
	for {
		select {
		case <-a.stopTicker:
			return
		case <-t.C:
			a.mu.Lock()
			c := a.ctrl
			a.mu.Unlock()
			if c == nil {
				// Im Leerlauf keine Oberflaeche wecken; nur einmal nach dem Stopp
				// den Zustand zuruecksetzen.
				if hatteController {
					hatteController = false
					a.ui(func() { a.zeigeOhneController() })
				}
				continue
			}
			hatteController = true
			snap := c.Snapshot()
			a.ui(func() {
				a.aktSnap = snap
				a.hatSnap = true
				a.zeigeSnapshot(snap)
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
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	z := logZeile{Zeit: time.Now().Format("15:04:05"), Text: text}
	a.guiLogs = append(a.guiLogs, z)
	if len(a.guiLogs) > 400 {
		a.guiLogs = a.guiLogs[len(a.guiLogs)-400:]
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
	_ = a.protokoll.SetText(neu)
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
		a.setzeStatus("getrennt", "Nicht verbunden.")
	}
	if !a.hatSnap {
		a.zeigeIdleInfo()
	}
}

func (a *app) zeigeIdleInfo() {
	a.aktualisiereAnbieterAnzeige()
}

func (a *app) setzeStatus(status, detail string) {
	sym, text := statusSymbol(status)
	schluessel := status + "|" + sym + " " + text
	if schluessel != a.statusSchluessel {
		a.statusSchluessel = schluessel
		a.statusLabel.SetText(sym + " " + text)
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
		a.statusDetail.SetText(detail)
	}
}

func statusSymbol(status string) (string, string) {
	switch status {
	case companion.StatusVerbinde:
		return "◌", "Verbinde …"
	case companion.StatusWartet:
		return "●", "Wartet auf das Spiel"
	case companion.StatusArbeitet:
		return "◆", "Arbeitet"
	default:
		return "○", "Getrennt"
	}
}

func (a *app) zeigeSnapshot(snap companion.Snapshot) {
	a.setzeStatus(snap.Status, snap.StatusText)
	if snap.Fehler != "" {
		txt := strings.TrimSpace(snap.Fehler)
		if !strings.Contains(txt, "Was du jetzt tust:") {
			tun := strings.TrimSpace(snap.WasTun)
			if tun == "" {
				tun = "Lies die Meldung im Protokoll und drücke danach „Start“ oder „Verbindung testen“."
			}
			txt += " Was du jetzt tust: " + tun
		}
		a.statusDetail.SetText(txt)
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
		return
	}
	if modell == "" {
		modell = strings.TrimSpace(a.modellCombo.Text())
	}
	if modell == "" {
		modell = "automatisch (kostenloses Modell)"
	}
	if grenze <= 0 {
		if p, ok := provider.Preset("openrouter"); ok && p.TagesGrenze > 0 {
			grenze = p.TagesGrenze
		} else {
			grenze = 50
		}
	}
	if txt := "Aktives Modell: " + modell; txt != a.quotaModellText {
		a.quotaModellText = txt
		a.modellInfo.SetText(txt)
	}
	if txt := fmt.Sprintf("Anfragen heute: %d von ca. %d", heute, grenze); txt != a.quotaZaehlerText {
		a.quotaZaehlerText = txt
		a.quotaInfo.SetText(txt)
	}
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
	}
	if a.spielOrdnerEdit != nil {
		a.spielOrdnerEdit.SetEnabled(aktiv)
		a.ordnerBtn.SetEnabled(aktiv)
	}
	if a.lokalBtn != nil {
		a.lokalBtn.SetEnabled(aktiv && !a.busyLokal)
	}
}

func (a *app) aktualisiereVerbindungsKnopf() {
	a.mu.Lock()
	aktiv := a.ctrl != nil
	a.mu.Unlock()
	if a.starting {
		a.setzeEinstellungenAktiv(false)
		if a.startAbbruch {
			a.controlBtn.SetText("Abbruch …")
			a.controlBtn.SetEnabled(false)
		} else {
			a.controlBtn.SetText("Abbrechen")
			a.controlBtn.SetEnabled(true)
		}
		a.startBigBtn.SetText("Verbinde …")
		a.startBigBtn.SetEnabled(false)
		return
	}
	if a.stopping {
		a.setzeEinstellungenAktiv(false)
		a.controlBtn.SetText("Stoppt …")
		a.controlBtn.SetEnabled(false)
		a.startBigBtn.SetEnabled(false)
		return
	}
	a.controlBtn.SetEnabled(true)
	a.startBigBtn.SetEnabled(true)
	if aktiv {
		a.setzeEinstellungenAktiv(false)
		a.controlBtn.SetText("Stopp")
		a.startBigBtn.SetText("Läuft bereits")
		a.startBigBtn.SetEnabled(false)
	} else {
		a.setzeEinstellungenAktiv(true)
		a.controlBtn.SetText("Start")
		a.startBigBtn.SetText("Jetzt starten")
		a.startBigBtn.SetEnabled(true)
	}
}
