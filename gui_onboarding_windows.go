//go:build windows

package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"galaxyspar/internal/companion"
	"galaxyspar/internal/config"
	"galaxyspar/internal/lokal"
	"galaxyspar/internal/provider"
	"galaxyspar/internal/startuplog"
	"github.com/lxn/walk"
)

const onboardingSchritte = 5

type onbText struct {
	ziel textZiel
	text string
}

// onboardingFenster ist das eigenstaendige Einrichtungsfenster beim ersten
// Start. Es ersetzt den frueheren Start-Assistenten im Hauptfenster.
type onboardingFenster struct {
	a         *app
	cfg       *config.Config
	cfgPath   string
	erstStart bool

	mw          *walk.MainWindow
	inhalt      *walk.Composite
	seiten      []*walk.Composite
	texte       []onbText
	schritt     int
	fertig      bool
	abgebrochen bool

	schrittLabel *walk.Label
	titelLabel   *walk.Label
	fortschritt  *walk.ProgressBar
	zurueckBtn   *walk.PushButton
	weiterBtn    *walk.PushButton
	abbrechenBtn *walk.PushButton

	spracheCombo *walk.ComboBox
	sprachen     []string

	mehrAnbieterBtn      *walk.PushButton
	mehrAnbieterSichtbar bool
	anbieterCombo        *walk.ComboBox
	anbieterIDs          []string
	keyEdit              *walk.LineEdit
	keyLabel             *walk.Label
	customBox            *walk.Composite
	customURLEdit        *walk.LineEdit
	customModellEdit     *walk.LineEdit
	kontoLabel           *walk.TextLabel
	openrouterHinweis    *walk.TextLabel
	lokalBox             *walk.Composite
	lokalModellCombo     *walk.ComboBox
	lokalModellIDs       []string
	lokalModellGewaehlt  bool
	lokalCPUCheck        *walk.CheckBox
	lokalCPUGewaehlt     bool
	lokalBtn             *walk.PushButton
	lokalInfo            *walk.TextLabel
	lokalFortschritt     *walk.ProgressBar
	lokalStatus          *walk.TextLabel
	lokalBusy            bool
	testBtn              *walk.PushButton
	testStatus           *walk.TextLabel

	nameEdit    *walk.LineEdit
	nameLabel   *walk.Label
	chatEdit    *walk.LineEdit
	chatBtn     *walk.PushButton
	chatAntwort *walk.TextEdit
	chatStatus  *walk.TextLabel
	chatLaeuft  bool

	autostartCheck  *walk.CheckBox
	autoUpdateCheck *walk.CheckBox
	lokalInst       *lokal.Instanz
}

func neuesOnboarding(a *app, cfg *config.Config, erstStart bool) *onboardingFenster {
	o := &onboardingFenster{a: a, cfg: cfg, cfgPath: a.cfgPath, erstStart: erstStart}
	o.lokalInst = lokal.NeueInstanz()
	a.mu.Lock()
	a.onGrafikFertig = func() {
		o.ui(func() {
			if o.mw != nil && !o.mw.IsDisposed() && o.schritt == 1 {
				o.zeigeAnbieterFelder()
			}
		})
	}
	a.mu.Unlock()
	a.starteGrafikErkennung()
	return o
}

func texteNormal(sprache string) string {
	if strings.EqualFold(strings.TrimSpace(sprache), "en") {
		return "en"
	}
	return "de"
}

func (o *onboardingFenster) t(text string, args ...any) string {
	o.a.setzeSprache(texteNormal(o.cfg.Sprache))
	return o.a.t(text, args...)
}

func (o *onboardingFenster) label(parent walk.Container, text string, font *walk.Font, col walk.Color) *walk.Label {
	l := pruefeWert(walk.NewLabel(parent))
	o.texte = append(o.texte, onbText{l, text})
	weich(l.SetText(o.t(text)))
	if font != nil {
		l.SetFont(font)
	}
	if col != 0 {
		l.SetTextColor(col)
	}
	return l
}

func (o *onboardingFenster) textLabel(parent walk.Container, text string, col walk.Color) *walk.TextLabel {
	l := pruefeWert(walk.NewTextLabel(parent))
	o.texte = append(o.texte, onbText{l, text})
	weich(l.SetText(o.t(text)))
	if col != 0 {
		l.SetTextColor(col)
	}
	return l
}

func (o *onboardingFenster) button(parent walk.Container, text string, font *walk.Font) *walk.PushButton {
	b := pruefeWert(walk.NewPushButton(parent))
	o.texte = append(o.texte, onbText{b, text})
	weich(b.SetText(o.t(text)))
	if font != nil {
		b.SetFont(font)
	}
	return b
}

func (o *onboardingFenster) aktualisiereTexte() {
	for _, e := range o.texte {
		weich(e.ziel.SetText(o.t(e.text)))
	}
	if o.spracheCombo != nil {
		idx := 0
		if texteNormal(o.cfg.Sprache) == "en" {
			idx = 1
		}
		weich(o.spracheCombo.SetCurrentIndex(idx))
	}
	if o.anbieterCombo != nil {
		o.zeigeAnbieterFelder()
	}
	o.zeigeSchritt()
}

func (o *onboardingFenster) neueSeite(layout walk.Layout) *walk.Composite {
	c := pruefeWert(walk.NewComposite(o.inhalt))
	weich(c.SetLayout(layout))
	o.seiten = append(o.seiten, c)
	return c
}

func (o *onboardingFenster) baue() error {
	mw, err := walk.NewMainWindow()
	if err != nil {
		return err
	}
	o.mw = mw
	weich(mw.SetTitle(AppName + " – " + o.t("Einrichtung")))
	weich(mw.SetMinMaxSize(walk.Size{Width: 620, Height: 460}, walk.Size{}))
	weich(mw.SetSize(walk.Size{Width: 760, Height: 560}))
	bg, err := walk.NewSolidColorBrush(farbeHintergrund)
	if err == nil {
		mw.SetBackground(bg)
	}
	if ico, ierr := walk.NewIconFromResourceId(2); ierr == nil {
		weich(mw.SetIcon(ico))
	}
	fTitel := pruefeWert(walk.NewFont("Segoe UI", 18, walk.FontBold))
	fNormal := pruefeWert(walk.NewFont("Segoe UI", 10, 0))
	fButton := pruefeWert(walk.NewFont("Segoe UI", 10, walk.FontBold))
	fKlein := pruefeWert(walk.NewFont("Segoe UI", 9, 0))

	lay := walk.NewVBoxLayout()
	weich(lay.SetMargins(walk.Margins{HNear: 20, VNear: 14, HFar: 20, VFar: 12}))
	weich(lay.SetSpacing(10))
	weich(mw.SetLayout(lay))

	o.titelLabel = o.label(mw, "Willkommen bei Wingvox", fTitel, farbeOrange)
	o.schrittLabel = o.label(mw, "", fKlein, farbeLeise)
	o.fortschritt = pruefeWert(walk.NewProgressBar(mw))
	o.fortschritt.SetRange(0, 100)
	o.fortschritt.SetValue(0)

	o.inhalt = pruefeWert(walk.NewComposite(mw))
	if cb, cerr := walk.NewSolidColorBrush(farbeKarte); cerr == nil {
		o.inhalt.SetBackground(cb)
	}
	weich(lay.SetStretchFactor(o.inhalt, 1))
	inhaltLay := walk.NewVBoxLayout()
	weich(inhaltLay.SetMargins(walk.Margins{HNear: 18, VNear: 16, HFar: 18, VFar: 16}))
	weich(inhaltLay.SetSpacing(10))
	weich(o.inhalt.SetLayout(inhaltLay))

	o.baueWillkommenUndSpracheSeite(fNormal, fKlein)
	o.baueZugangSeite(fNormal, fKlein)
	o.baueAnlegenSeite(fNormal, fKlein)
	o.baueVerbindenSeite(fNormal, fKlein)
	o.baueFertigSeite(fNormal, fKlein)

	fuss := pruefeWert(walk.NewComposite(mw))
	fussLay := walk.NewHBoxLayout()
	weich(fussLay.SetMargins(walk.Margins{}))
	weich(fussLay.SetSpacing(8))
	weich(fuss.SetLayout(fussLay))
	o.abbrechenBtn = o.button(fuss, "Abbrechen", fButton)
	o.abbrechenBtn.Clicked().Attach(func() { o.abbruch() })
	pruefeWert(walk.NewHSpacer(fuss))
	o.zurueckBtn = o.button(fuss, "Zurück", fButton)
	o.zurueckBtn.Clicked().Attach(func() { o.gehe(-1) })
	o.weiterBtn = o.button(fuss, "Weiter", fButton)
	o.weiterBtn.Clicked().Attach(func() {
		if o.schritt >= o.letzterSchritt() {
			o.abschliessen()
			return
		}
		o.gehe(1)
	})

	if o.erstStart && o.cfg.OnboardingSchritt > 0 && !o.cfg.OnboardingAbgeschlossen {
		fortsetzen := walk.MsgBox(mw, AppName+" – "+o.t("Einrichtung"),
			o.t("Deine Einrichtung war noch nicht fertig. Möchtest du weitermachen? Mit „Nein“ startest du die Einrichtung von vorn."),
			walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) == walk.DlgCmdYes
		if !fortsetzen {
			o.cfg.OnboardingNeuStarten()
			weich(o.cfgSpeichern())
			o.aktualisiereTexte()
		}
	}
	o.starteSchritt()
	o.zeigeSchritt()

	mw.Show()
	startuplog.Log("GUI: Hauptfenster sichtbar; Titel=%q", mw.Title())
	startuplog.Log("GUI: Nachrichtenschleife gestartet")
	rc := mw.Run()
	startuplog.Log("GUI: Nachrichtenschleife beendet: Code=%d (closing=true)", rc)
	if !o.fertig {
		o.abgebrochen = true
		o.speichere()
	}
	return nil
}

func (o *onboardingFenster) letzterSchritt() int { return onboardingSchritte - 1 }

func (o *onboardingFenster) ersterSchritt() int { return 0 }

func (o *onboardingFenster) starteSchritt() {
	step := o.cfg.OnboardingSchritt
	if step < o.ersterSchritt() {
		step = o.ersterSchritt()
	}
	if step > o.letzterSchritt() {
		step = o.letzterSchritt()
	}
	o.schritt = step
}

func (o *onboardingFenster) baueWillkommenUndSpracheSeite(fNormal, fKlein *walk.Font) {
	p := o.neueSeite(walk.NewVBoxLayout())
	sRow := pruefeWert(walk.NewComposite(p))
	sLay := walk.NewHBoxLayout()
	weich(sLay.SetMargins(walk.Margins{}))
	weich(sLay.SetSpacing(8))
	weich(sRow.SetLayout(sLay))
	o.label(sRow, "Sprache wählen:", fKlein, farbeText)
	o.spracheCombo = pruefeWert(walk.NewDropDownBox(sRow))
	o.spracheCombo.SetFont(fNormal)
	weich(sLay.SetStretchFactor(o.spracheCombo, 1))
	o.sprachen = []string{"Deutsch", "English"}
	weich(o.spracheCombo.SetModel(o.sprachen))
	if texteNormal(o.cfg.Sprache) == "en" {
		weich(o.spracheCombo.SetCurrentIndex(1))
	}
	o.spracheCombo.CurrentIndexChanged().Attach(func() {
		if o.spracheCombo == nil {
			return
		}
		sp := "de"
		if o.spracheCombo.CurrentIndex() == 1 {
			sp = "en"
		}
		if sp != texteNormal(o.cfg.Sprache) || !o.cfg.SpracheGewaehlt {
			o.cfg.Sprache = sp
			o.cfg.SpracheGewaehlt = true
			o.a.setzeSprache(sp)
			weich(o.cfgSpeichern())
			o.aktualisiereTexte()
		}
	})
	o.label(p, "Was ist Wingvox?", fNormal, farbeText)
	o.textLabel(p, "Du spielst Galaxy Unwritten. Wingvox ist dein KI-Begleiter: Es liest den Spielstand mit, denkt mit und antwortet dir im Spiel auf Deutsch oder Englisch.", farbeText)
	o.textLabel(p, "Eine KI kann sich irren. Prüfe wichtige Entscheidungen im Spiel selbst.", farbeOrange)
	o.textLabel(p, "Viele Begleiter gleichzeitig verbrauchen viel KI-Kontingent – auch bei kostenlosen Modellen. Fang am besten mit einem Begleiter an.", farbeText)
}

func (o *onboardingFenster) waehleAnbieterID(id string) {
	if o.anbieterCombo == nil {
		return
	}
	for i, v := range o.anbieterIDs {
		if v == id {
			weich(o.anbieterCombo.SetCurrentIndex(i))
			o.cfg.Anbieter = id
			if id == "ollama" {
				o.cfg.Modell = lokal.StandardModell().ID
			} else if pf, ok := provider.Preset(id); ok {
				o.cfg.Modell = pf.StandardModell
			} else {
				o.cfg.Modell = ""
			}
			weich(o.cfgSpeichern())
			o.zeigeAnbieterFelder()
			return
		}
	}
}

func (o *onboardingFenster) baueZugangSeite(fNormal, fKlein *walk.Font) {
	p := o.neueSeite(walk.NewVBoxLayout())
	o.label(p, "Zugang einrichten", fNormal, farbeText)
	o.textLabel(p, "Wähle einfach aus, wie Wingvox laufen soll – ohne Fachbegriffe:", farbeLeise)

	schnell := pruefeWert(walk.NewComposite(p))
	sLay := walk.NewHBoxLayout()
	weich(sLay.SetMargins(walk.Margins{}))
	weich(sLay.SetSpacing(8))
	weich(schnell.SetLayout(sLay))
	btnLokal := o.button(schnell, "Kostenlos auf meinem PC (automatisch für deine Grafikkarte)", fKlein)
	btnLokal.Clicked().Attach(func() { o.waehleAnbieterID("ollama") })
	btnNetz := o.button(schnell, "Cloud-KI (extra schlau & extrem tokensparend)", fKlein)
	btnNetz.Clicked().Attach(func() { o.waehleAnbieterID("nvidia") })

	o.mehrAnbieterSichtbar = o.cfg.Anbieter != "" && o.cfg.Anbieter != "ollama" && o.cfg.Anbieter != "nvidia"
	o.mehrAnbieterBtn = o.button(p, "Weitere Anbieter anzeigen …", fKlein)
	o.mehrAnbieterBtn.SetVisible(!o.mehrAnbieterSichtbar)
	o.mehrAnbieterBtn.Clicked().Attach(func() {
		o.mehrAnbieterSichtbar = true
		if o.anbieterCombo != nil {
			o.anbieterCombo.SetVisible(true)
		}
		if o.mehrAnbieterBtn != nil {
			o.mehrAnbieterBtn.SetVisible(false)
		}
	})

	combo := pruefeWert(walk.NewDropDownBox(p))
	combo.SetFont(fNormal)
	combo.SetVisible(o.mehrAnbieterSichtbar)
	o.anbieterCombo = combo
	namen := []string{}
	ids := []string{}
	hinzu := func(id string) {
		for _, v := range ids {
			if v == id {
				return
			}
		}
		pf, ok := provider.Preset(id)
		if !ok && id != "custom" {
			return
		}
		if id == "custom" {
			namen = append(namen, o.t("Eigener Endpunkt"))
		} else {
			namen = append(namen, o.t(pf.Name))
		}
		ids = append(ids, id)
	}
	hinzu("openrouter")
	hinzu("nvidia")
	hinzu("gemini")
	for _, pr := range provider.Presets() {
		if pr.ID != "custom" {
			hinzu(pr.ID)
		}
	}
	hinzu("custom")
	o.anbieterIDs = ids
	weich(combo.SetModel(namen))
	idx := 0
	for i, id := range ids {
		if id == o.cfg.Anbieter {
			idx = i
			break
		}
	}
	weich(combo.SetCurrentIndex(idx))
	combo.CurrentIndexChanged().Attach(func() {
		if o.anbieterCombo == nil {
			return
		}
		id := o.gewaehlterAnbieter()
		if id != o.cfg.Anbieter {
			o.cfg.Anbieter = id
			if pf, ok := provider.Preset(id); ok {
				o.cfg.Modell = pf.StandardModell
			} else {
				o.cfg.Modell = ""
			}
			weich(o.cfgSpeichern())
		}
		o.zeigeAnbieterFelder()
	})

	o.openrouterHinweis = o.textLabel(p, "OpenRouter nutzt automatisch nur kostenlose Modelle mit Bilderkennung. Du brauchst nur den Schlüssel.", farbeLeise)

	o.keyLabel = o.label(p, "API-Schlüssel", fKlein, farbeText)
	o.keyEdit = pruefeWert(walk.NewLineEdit(p))
	o.keyEdit.SetFont(fNormal)
	o.keyEdit.SetPasswordMode(true)
	weich(o.keyEdit.SetCueBanner(o.t("Schlüssel hier einfügen")))
	weich(o.keyEdit.SetText(o.cfg.Schluessel))
	o.keyEdit.EditingFinished().Attach(func() {
		o.cfg.Schluessel = strings.TrimSpace(o.keyEdit.Text())
		weich(o.cfgSpeichern())
	})

	o.customBox = pruefeWert(walk.NewComposite(p))
	cLay := walk.NewVBoxLayout()
	weich(cLay.SetMargins(walk.Margins{}))
	weich(cLay.SetSpacing(4))
	weich(o.customBox.SetLayout(cLay))
	o.label(o.customBox, "Basis-URL:", fKlein, farbeText)
	o.customURLEdit = pruefeWert(walk.NewLineEdit(o.customBox))
	o.customURLEdit.SetFont(fNormal)
	weich(o.customURLEdit.SetCueBanner(o.t("https://…/v1")))
	weich(o.customURLEdit.SetText(o.cfg.BasisURL))
	o.customURLEdit.EditingFinished().Attach(func() {
		o.cfg.BasisURL = strings.TrimSpace(o.customURLEdit.Text())
		weich(o.cfgSpeichern())
	})
	o.label(o.customBox, "Modell:", fKlein, farbeText)
	o.customModellEdit = pruefeWert(walk.NewLineEdit(o.customBox))
	o.customModellEdit.SetFont(fNormal)
	weich(o.customModellEdit.SetCueBanner(o.t("Modellname beim Anbieter")))
	weich(o.customModellEdit.SetText(o.cfg.Modell))
	o.customModellEdit.EditingFinished().Attach(func() {
		o.cfg.Modell = strings.TrimSpace(o.customModellEdit.Text())
		weich(o.cfgSpeichern())
	})
	o.kontoLabel = o.textLabel(p, "", farbeLeise)

	o.lokalBox = pruefeWert(walk.NewComposite(p))
	lbl := walk.NewVBoxLayout()
	weich(lbl.SetMargins(walk.Margins{}))
	weich(lbl.SetSpacing(6))
	weich(o.lokalBox.SetLayout(lbl))
	modellRow := pruefeWert(walk.NewComposite(o.lokalBox))
	mrl := walk.NewHBoxLayout()
	weich(mrl.SetMargins(walk.Margins{}))
	weich(mrl.SetSpacing(8))
	weich(modellRow.SetLayout(mrl))
	o.label(modellRow, "Modell wählen:", fKlein, farbeText)
	o.lokalModellCombo = pruefeWert(walk.NewComboBox(modellRow))
	o.lokalModellCombo.SetFont(fKlein)
	weich(mrl.SetStretchFactor(o.lokalModellCombo, 1))
	katalog := lokal.Auswahl(func(string) bool { return false })
	modellAnzeigen := make([]string, 0, len(katalog))
	o.lokalModellIDs = make([]string, 0, len(katalog))
	for _, m := range katalog {
		o.lokalModellIDs = append(o.lokalModellIDs, m.ID)
		modellAnzeigen = append(modellAnzeigen, fmt.Sprintf("%s (%s)", m.Anzeige, m.GroesseText))
	}
	weich(o.lokalModellCombo.SetModel(modellAnzeigen))
	weich(o.lokalModellCombo.SetCurrentIndex(0))
	o.lokalModellCombo.CurrentIndexChanged().Attach(func() {
		o.lokalModellGewaehlt = true
		o.aktualisiereLokalInfo()
	})
	o.lokalCPUCheck = pruefeWert(walk.NewCheckBox(o.lokalBox))
	o.lokalCPUCheck.SetFont(fKlein)
	const cpuText = "Auf dem Prozessor (CPU) ausführen (0 MB VRAM – empfohlen bis 12 GB Grafikkarte, damit das Spiel flüssig bleibt)"
	o.texte = append(o.texte, onbText{o.lokalCPUCheck, cpuText})
	weich(o.lokalCPUCheck.SetText(o.t(cpuText)))
	o.lokalCPUCheck.SetChecked(strings.EqualFold(o.cfg.GrakaSchonen, "leise"))
	o.lokalCPUCheck.CheckedChanged().Attach(func() {
		o.lokalCPUGewaehlt = true
		if o.lokalCPUCheck.Checked() {
			o.cfg.GrakaSchonen = "leise"
		} else {
			o.cfg.GrakaSchonen = "ausgewogen"
		}
		weich(o.cfgSpeichern())
	})
	o.lokalBtn = o.button(o.lokalBox, "Lokale KI einrichten (kostenlos, ohne Konto)", fKlein)
	o.lokalBtn.Clicked().Attach(func() { o.starteLokal() })
	o.lokalInfo = o.textLabel(o.lokalBox, "", farbeLeise)
	o.lokalFortschritt = pruefeWert(walk.NewProgressBar(o.lokalBox))
	o.lokalFortschritt.SetRange(0, 100)
	o.lokalFortschritt.SetVisible(false)
	o.lokalStatus = o.textLabel(o.lokalBox, "", farbeText)

	o.testBtn = o.button(p, "Verbindung testen", fKlein)
	o.testBtn.Clicked().Attach(func() { o.testVerbindung() })
	o.testStatus = o.textLabel(p, "Noch nicht getestet.", farbeLeise)
}

func (o *onboardingFenster) baueAnlegenSeite(fNormal, fKlein *walk.Font) {
	p := o.neueSeite(walk.NewVBoxLayout())
	o.label(p, "Begleiter im Spiel anlegen", fNormal, farbeText)
	o.textLabel(p, "1. Öffne Galaxy Unwritten und lade deinen Spielstand.", farbeText)
	o.textLabel(p, "2. Öffne im Spiel den Reiter „AI companions“.", farbeText)
	o.textLabel(p, "3. Lege dort beim ersten Mal einen neuen Begleiter an (danach verbindet sich Wingvox automatisch).", farbeText)
	o.textLabel(p, "4. Merke dir den Namen genau – du trägst ihn im nächsten Schritt hier ein.", farbeText)
	o.textLabel(p, "Wingvox wartet hier, bis du fertig bist. Drücke erst dann auf „Weiter“.", farbeOrange)
}

func (o *onboardingFenster) baueVerbindenSeite(fNormal, fKlein *walk.Font) {
	p := o.neueSeite(walk.NewVBoxLayout())
	o.label(p, "Begleiter verbinden", fNormal, farbeText)
	o.nameLabel = o.label(p, "Name deines Begleiters (genau wie im Spiel)", fKlein, farbeText)
	nameRow := pruefeWert(walk.NewComposite(p))
	nl := walk.NewHBoxLayout()
	weich(nl.SetMargins(walk.Margins{}))
	weich(nl.SetSpacing(6))
	weich(nameRow.SetLayout(nl))
	o.nameEdit = pruefeWert(walk.NewLineEdit(nameRow))
	o.nameEdit.SetFont(fNormal)
	weich(o.nameEdit.SetText(o.cfg.BegleiterName))
	weich(nl.SetStretchFactor(o.nameEdit, 1))
	o.nameEdit.TextChanged().Attach(func() {
		o.cfg.BegleiterName = strings.TrimSpace(o.nameEdit.Text())
		weich(o.cfgSpeichern())
		o.aktualisiereWeiterKnopf()
	})
	pasteBtn := o.button(nameRow, "Aus Einladung einfügen", fKlein)
	pasteBtn.Clicked().Attach(func() {
		txt, err := walk.Clipboard().Text()
		if err != nil || strings.TrimSpace(txt) == "" {
			walk.MsgBox(o.mw, AppName, o.t("Die Zwischenablage ist leer. Kopiere zuerst die Einladung im Spiel unter „AI companions“."), walk.MsgBoxOK|walk.MsgBoxIconInformation)
			return
		}
		name := ExtrahiereBegleiterName(txt)
		if name == "" {
			walk.MsgBox(o.mw, AppName, o.t("In der Zwischenablage wurde kein Begleiter-Name erkannt. Trage den Namen bitte direkt ein."), walk.MsgBoxOK|walk.MsgBoxIconInformation)
			return
		}
		weich(o.nameEdit.SetText(name))
	})
	zeile := pruefeWert(walk.NewComposite(p))
	zl := walk.NewHBoxLayout()
	weich(zl.SetMargins(walk.Margins{}))
	weich(zl.SetSpacing(6))
	weich(zeile.SetLayout(zl))
	o.chatEdit = pruefeWert(walk.NewLineEdit(zeile))
	o.chatEdit.SetFont(fNormal)
	weich(o.chatEdit.SetText(o.t("Hallo, bist du da?")))
	weich(zl.SetStretchFactor(o.chatEdit, 1))
	o.chatBtn = o.button(zeile, "Frage senden", fKlein)
	o.chatBtn.Clicked().Attach(func() { o.sendeTestChat() })
	o.chatStatus = o.textLabel(p, "Der Test-Chat ist eine kurze Probe: Stelle eine Frage und schau, ob eine Antwort kommt.", farbeLeise)
	o.chatAntwort = pruefeWert(walk.NewTextEdit(p))
	o.chatAntwort.SetFont(fNormal)
	weich(o.chatAntwort.SetReadOnly(true))
	weich(o.chatAntwort.SetText(""))
}

func (o *onboardingFenster) baueFertigSeite(fNormal, fKlein *walk.Font) {
	p := o.neueSeite(walk.NewVBoxLayout())
	o.label(p, "Fertig!", fNormal, farbeOrange)
	o.textLabel(p, "Alles ist eingerichtet. Du kannst Wingvox jetzt im Hauptfenster starten.", farbeText)
	o.autostartCheck = pruefeWert(walk.NewCheckBox(p))
	o.autostartCheck.SetFont(fNormal)
	weich(o.autostartCheck.SetText(o.t("Automatisch verbinden, wenn Galaxy Unwritten startet")))
	o.autostartCheck.SetChecked(o.cfg.AutostartSpiel)
	o.autostartCheck.CheckedChanged().Attach(func() {
		o.cfg.AutostartSpiel = o.autostartCheck.Checked()
		weich(o.cfgSpeichern())
	})
	o.textLabel(p, "Selbst-Update: Wingvox aktualisiert sich automatisch. Du kannst das hier oder später in den Einstellungen abschalten.", farbeText)
	o.autoUpdateCheck = pruefeWert(walk.NewCheckBox(p))
	o.autoUpdateCheck.SetFont(fNormal)
	weich(o.autoUpdateCheck.SetText(o.t("Selbst-Update aktiv")))
	o.autoUpdateCheck.SetChecked(o.cfg.AutoUpdate)
	o.autoUpdateCheck.CheckedChanged().Attach(func() {
		o.cfg.AutoUpdate = o.autoUpdateCheck.Checked()
		weich(o.cfgSpeichern())
	})
	o.textLabel(p, "Protokoll: Die Protokoll-Datei liegt im Wingvox-Ordner unter %LOCALAPPDATA%\\WingVox.", farbeText)
	o.textLabel(p, "Bei Problemen findest du im Hauptfenster den Erste-Hilfe-Knopf. Er prüft die häufigsten Ursachen der Reihe nach.", farbeText)
	o.textLabel(p, "Mit „Los geht's“ öffnet sich das Hauptfenster.", farbeLeise)
}

func (o *onboardingFenster) gewaehlterAnbieter() string {
	if o.anbieterCombo == nil {
		return o.cfg.Anbieter
	}
	i := o.anbieterCombo.CurrentIndex()
	if i < 0 || i >= len(o.anbieterIDs) {
		return o.cfg.Anbieter
	}
	return o.anbieterIDs[i]
}

func (o *onboardingFenster) zeigeAnbieterFelder() {
	if o.anbieterCombo == nil {
		return
	}
	id := o.gewaehlterAnbieter()
	istLokal := id == "ollama"
	o.keyLabel.SetVisible(!istLokal)
	o.keyEdit.SetVisible(!istLokal)
	o.openrouterHinweis.SetVisible(id == "openrouter")
	if o.customBox != nil {
		o.customBox.SetVisible(id == "custom")
	}
	if o.lokalBox != nil {
		o.lokalBox.SetVisible(istLokal)
	}
	if o.testBtn != nil {
		o.testBtn.SetVisible(!istLokal)
	}
	if o.testStatus != nil {
		o.testStatus.SetVisible(!istLokal)
	}
	if pf, ok := provider.Preset(id); ok {
		weich(o.kontoLabel.SetText(o.t(pf.KontoHinweis)))
		if pf.KontoLink != "" {
			weich(o.kontoLabel.SetText(o.t(pf.KontoHinweis) + "\n" + pf.KontoLink))
		}
	} else {
		weich(o.kontoLabel.SetText(o.t("Eigener Endpunkt: Trage Basis-URL, Modell und Schlüssel (falls nötig) ein.")))
	}
	if istLokal {
		if o.a.grakaIstFertig() {
			emp := lokal.EmpfehlungFuer(o.a.grakaDaten())
			if !o.lokalModellGewaehlt && o.lokalModellCombo != nil {
				for idx, mid := range o.lokalModellIDs {
					if mid == emp.Modell.ID {
						weich(o.lokalModellCombo.SetCurrentIndex(idx))
						break
					}
				}
			}
			if !o.lokalCPUGewaehlt && o.lokalCPUCheck != nil {
				o.lokalCPUCheck.SetChecked(strings.EqualFold(emp.GrakaSchonen, "leise"))
			}
		}
		o.aktualisiereLokalInfo()
	}
	o.aktualisiereWeiterKnopf()
}

func (o *onboardingFenster) gewaehltesLokalModell() lokal.Modell {
	if o.lokalModellCombo != nil {
		idx := o.lokalModellCombo.CurrentIndex()
		if idx >= 0 && idx < len(o.lokalModellIDs) {
			if m, ok := lokal.ModellNachID(o.lokalModellIDs[idx]); ok {
				return m
			}
		}
	}
	return lokal.EmpfehlungFuer(o.a.grakaDaten()).Modell
}

func (o *onboardingFenster) aktualisiereLokalInfo() {
	if o.lokalInfo == nil {
		return
	}
	gewaehlt := o.gewaehltesLokalModell()
	if !o.a.grakaIstFertig() {
		weich(o.lokalInfo.SetText(o.t("Gewählt: %s (%s). Grafikspeicher wird ermittelt …", gewaehlt.Anzeige, gewaehlt.GroesseText)))
		return
	}
	emp := lokal.EmpfehlungFuer(o.a.grakaDaten())
	hinweis := o.t("Empfehlung für deinen PC: %s", strings.TrimSpace(emp.Text(func(s string) string { return o.t(s) })))
	if gewaehlt.ID != emp.Modell.ID {
		hinweis += "\n" + o.t("Aktuell gewählt: %s (%s).", gewaehlt.Anzeige, gewaehlt.GroesseText)
	} else {
		hinweis += " " + o.t("Download: %s.", gewaehlt.GroesseText)
	}
	if strings.TrimSpace(gewaehlt.Beschreibung) != "" {
		hinweis += "\n" + o.t(gewaehlt.Beschreibung)
	}
	weich(o.lokalInfo.SetText(hinweis))
}

func (o *onboardingFenster) zeigeSchritt() {
	for i, p := range o.seiten {
		p.SetVisible(i == o.schritt)
	}
	anzahl := o.letzterSchritt() + 1
	titel := []string{"Willkommen bei Wingvox", "Zugang einrichten", "Begleiter im Spiel anlegen", "Begleiter verbinden", "Fertig!"}
	if o.schritt >= 0 && o.schritt < len(titel) {
		weich(o.titelLabel.SetText(o.t(titel[o.schritt])))
	}
	weich(o.schrittLabel.SetText(o.t("Schritt %d von %d", o.schritt+1, anzahl)))
	o.fortschritt.SetValue((o.schritt + 1) * 100 / anzahl)
	o.zurueckBtn.SetVisible(o.schritt > o.ersterSchritt())
	if o.schritt >= o.letzterSchritt() {
		weich(o.weiterBtn.SetText(o.t("Los geht's")))
	} else {
		weich(o.weiterBtn.SetText(o.t("Weiter")))
	}
	o.aktualisiereWeiterKnopf()
	if o.schritt == 1 {
		o.zeigeAnbieterFelder()
	}
}

func (o *onboardingFenster) aktualisiereWeiterKnopf() {
	if o.weiterBtn == nil {
		return
	}
	if o.schritt == 3 && o.nameEdit != nil && strings.TrimSpace(o.nameEdit.Text()) == "" {
		o.weiterBtn.SetEnabled(false)
		return
	}
	o.weiterBtn.SetEnabled(true)
}

func (o *onboardingFenster) gehe(delta int) {
	o.sammleFelder()
	neu := o.schritt + delta
	if neu < o.ersterSchritt() {
		neu = o.ersterSchritt()
	}
	if neu > o.letzterSchritt() {
		neu = o.letzterSchritt()
	}
	o.schritt = neu
	o.cfg.OnboardingFortschritt(o.schritt)
	weich(o.cfgSpeichern())
	o.zeigeSchritt()
}

func (o *onboardingFenster) sammleFelder() {
	if o.keyEdit != nil {
		o.cfg.Schluessel = strings.TrimSpace(o.keyEdit.Text())
	}
	if o.nameEdit != nil {
		o.cfg.BegleiterName = strings.TrimSpace(o.nameEdit.Text())
	}
	if o.anbieterCombo != nil {
		o.cfg.Anbieter = o.gewaehlterAnbieter()
	}
	if o.cfg.Anbieter == "custom" {
		if o.customURLEdit != nil {
			o.cfg.BasisURL = strings.TrimSpace(o.customURLEdit.Text())
		}
		if o.customModellEdit != nil {
			o.cfg.Modell = strings.TrimSpace(o.customModellEdit.Text())
		}
	}
}

func (o *onboardingFenster) cfgSpeichern() error {
	cfg := *o.cfg
	cfg.Normalize()
	err := config.Save(o.cfgPath, cfg)
	if err != nil {
		return err
	}
	*o.cfg = cfg
	return nil
}

func (o *onboardingFenster) speichere() {
	o.sammleFelder()
	o.cfg.OnboardingFortschritt(o.schritt)
	if !o.fertig && o.erstStart {
		o.cfg.OnboardingAbgeschlossen = false
	}
	weich(o.cfgSpeichern())
	o.a.cfg = *o.cfg
}

func (o *onboardingFenster) abbruch() {
	o.abgebrochen = true
	o.speichere()
	if o.mw != nil {
		o.mw.Close()
	}
}

func (o *onboardingFenster) abschliessen() {
	o.sammleFelder()
	if strings.TrimSpace(o.cfg.BegleiterName) == "" && o.nameEdit != nil {
		walk.MsgBox(o.mw, o.t("Name fehlt"), o.t("Bitte trage den Namen deines Begleiters ein, genau wie im Spiel."), walk.MsgBoxOK|walk.MsgBoxIconWarning)
		return
	}
	o.cfg.OnboardingAbschliessen()
	if err := o.cfgSpeichern(); err != nil {
		walk.MsgBox(o.mw, AppName, o.t("Die Einstellungen konnten nicht gespeichert werden: %s", err.Error()), walk.MsgBoxOK|walk.MsgBoxIconWarning)
		return
	}
	o.fertig = true
	o.a.cfg = *o.cfg
	if o.mw != nil {
		o.mw.Close()
	}
}

func (o *onboardingFenster) ui(f func()) {
	if o.mw == nil {
		return
	}
	o.mw.Synchronize(f)
}

func (o *onboardingFenster) starteLokal() {
	if o.lokalBusy {
		return
	}
	modell := o.gewaehltesLokalModell()
	frage := o.t("Lokale KI herunterladen? %s braucht %s. Der Download läuft nur auf deinem PC.", modell.Anzeige, modell.GroesseText)
	if walk.MsgBox(o.mw, o.t("Lokale KI einrichten"), frage, walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
		return
	}
	o.sammleFelder()
	o.cfg.Anbieter = "ollama"
	o.cfg.Modell = modell.ID
	if !o.cfg.SpracheGewaehlt {
		o.cfg.SpracheGewaehlt = true
	}
	if err := o.cfgSpeichern(); err != nil {
		weich(o.lokalStatus.SetText(o.t("Speichern fehlgeschlagen: %s", err.Error())))
		return
	}
	o.lokalBusy = true
	o.lokalBtn.SetEnabled(false)
	if o.lokalModellCombo != nil {
		o.lokalModellCombo.SetEnabled(false)
	}
	if o.lokalCPUCheck != nil {
		o.lokalCPUCheck.SetEnabled(false)
	}
	if o.weiterBtn != nil {
		o.weiterBtn.SetEnabled(false)
	}
	if o.zurueckBtn != nil {
		o.zurueckBtn.SetEnabled(false)
	}
	o.lokalFortschritt.SetVisible(true)
	o.lokalFortschritt.SetValue(0)
	weich(o.lokalStatus.SetText(o.t("Lokale KI wird vorbereitet …")))
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		defer startuplog.Recover("onboarding-lokal", true)
		defer cancel()
		var letzteZeit time.Time
		var letztePhase string
		fortschritt := func(f lokal.Fortschritt) {
			if f.Phase == letztePhase && time.Since(letzteZeit) < 250*time.Millisecond && f.Phase != "fertig" {
				return
			}
			letztePhase = f.Phase
			letzteZeit = time.Now()
			pct := int(f.Prozent)
			if pct < 0 {
				pct = 0
			}
			if pct > 100 {
				pct = 100
			}
			text := strings.TrimSpace(f.Text)
			if text == "" {
				text = strings.TrimSpace(f.Status)
			}
			if text == "" {
				text = fmt.Sprintf("Lokales Modell wird vorbereitet … %d %%", pct)
			}
			o.ui(func() {
				o.lokalFortschritt.SetValue(pct)
				weich(o.lokalStatus.SetText(o.t("%s", text)))
			})
		}
		einr := &lokal.Einrichter{}
		neu, err := lokal.Einrichten(ctx, einr, o.cfgPath, modell.ID, fortschritt)
		o.ui(func() {
			o.lokalBusy = false
			o.lokalBtn.SetEnabled(true)
			if o.lokalModellCombo != nil {
				o.lokalModellCombo.SetEnabled(true)
			}
			if o.lokalCPUCheck != nil {
				o.lokalCPUCheck.SetEnabled(true)
			}
			if o.zurueckBtn != nil {
				o.zurueckBtn.SetEnabled(o.schritt > o.ersterSchritt())
			}
			o.aktualisiereWeiterKnopf()
			if err != nil {
				o.lokalFortschritt.SetValue(0)
				o.lokalFortschritt.SetVisible(false)
				msg := err.Error()
				if !strings.Contains(msg, "Was du jetzt tust:") && !strings.Contains(msg, "What to do now:") {
					msg += " " + o.t("Was du jetzt tust: Prüfe die Internetverbindung, schließe das Spiel und versuche es erneut.")
				}
				weich(o.lokalStatus.SetText(o.t("%s", msg)))
				return
			}
			neu.OnboardingSchritt = o.schritt
			neu.Sprache = o.cfg.Sprache
			neu.SpracheGewaehlt = o.cfg.SpracheGewaehlt
			neu.OnboardingAbgeschlossen = o.cfg.OnboardingAbgeschlossen
			neu.BegleiterName = o.cfg.BegleiterName
			if o.lokalCPUCheck != nil {
				if o.lokalCPUCheck.Checked() {
					neu.GrakaSchonen = "leise"
				} else {
					neu.GrakaSchonen = "ausgewogen"
				}
			}
			// Windows-ProgressBar-Animation direkt auf 100% schnappen lassen.
			o.lokalFortschritt.SetValue(99)
			o.lokalFortschritt.SetValue(100)
			weich(o.lokalStatus.SetText(o.t("Fertig! %s ist eingerichtet und bereit. Klicke jetzt unten rechts auf „Weiter“.", modell.Anzeige)))
			*o.cfg = neu
			weich(o.cfgSpeichern())
			weich(o.anbieterCombo.SetCurrentIndex(o.indexAnbieter("ollama")))
			weich(o.testStatus.SetText(o.t("Lokal eingerichtet. Klicke jetzt unten rechts auf „Weiter“.")))
			if o.weiterBtn != nil {
				weich(o.weiterBtn.SetFocus())
			}
		})
	}()
}

func (o *onboardingFenster) indexAnbieter(id string) int {
	for i, v := range o.anbieterIDs {
		if v == id {
			return i
		}
	}
	return 0
}

func (o *onboardingFenster) testVerbindung() {
	o.sammleFelder()
	if err := o.cfgSpeichern(); err != nil {
		weich(o.testStatus.SetText(o.t("Speichern fehlgeschlagen: %s", err.Error())))
		return
	}
	cfg := *o.cfg
	o.testBtn.SetEnabled(false)
	weich(o.testStatus.SetText(o.t("Verbindung wird getestet …")))
	go func() {
		defer startuplog.Recover("onboarding-test", true)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		antwort, err := o.a.anbieterTesten(ctx, cfg)
		o.ui(func() {
			o.testBtn.SetEnabled(true)
			if err != nil {
				msg := companion.AnbieterFehlerFuer(err, cfg.Sprache)
				weich(o.testStatus.SetText(o.t("Verbindung fehlgeschlagen: %s", provider.Redact(msg.Error(), cfg.Schluessel))))
				return
			}
			weich(o.testStatus.SetText(o.t("Verbindung klappt: %s", strings.TrimSpace(antwort))))
		})
	}()
}

func (o *onboardingFenster) sendeTestChat() {
	if o.chatLaeuft {
		return
	}
	frage := strings.TrimSpace(o.chatEdit.Text())
	if frage == "" {
		weich(o.chatStatus.SetText(o.t("Bitte gib zuerst eine Frage ein.")))
		return
	}
	o.sammleFelder()
	if strings.TrimSpace(o.cfg.BegleiterName) == "" {
		weich(o.chatStatus.SetText(o.t("Bitte trage zuerst den Namen deines Begleiters ein.")))
		return
	}
	if err := o.cfgSpeichern(); err != nil {
		weich(o.chatStatus.SetText(o.t("Speichern fehlgeschlagen: %s", err.Error())))
		return
	}
	cfg := *o.cfg
	if _, err := cfg.Crew(); err != nil {
		weich(o.chatStatus.SetText(o.t("%s", err.Error())))
		return
	}
	o.chatLaeuft = true
	o.chatBtn.SetEnabled(false)
	if cfg.Anbieter == "ollama" {
		weich(o.chatStatus.SetText(o.t("Ollama wird gestartet …")))
	} else {
		weich(o.chatStatus.SetText(o.t("Anfrage wird gesendet …")))
	}
	weich(o.chatAntwort.SetText(""))
	go func() {
		defer startuplog.Recover("onboarding-chat", true)
		timeout := 90 * time.Second
		if cfg.Anbieter == "ollama" {
			timeout = 2 * time.Minute
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		antwort, _, _, err := o.a.testChatFrageMitStatus(ctx, cfg, frage, false, func(s string) {
			o.ui(func() {
				if o.mw != nil && !o.mw.IsDisposed() && o.chatLaeuft {
					weich(o.chatStatus.SetText(s))
				}
			})
		})
		o.ui(func() {
			o.chatLaeuft = false
			o.chatBtn.SetEnabled(true)
			if err != nil {
				msg := companion.AnbieterFehlerFuer(err, cfg.Sprache)
				weich(o.chatStatus.SetText(o.t("Test-Chat fehlgeschlagen: %s", provider.Redact(msg.Error(), cfg.Schluessel))))
				return
			}
			weich(o.chatAntwort.SetText(antwort))
			weich(o.chatStatus.SetText(o.t("Antwort erhalten. Du kannst weitere Fragen stellen oder auf „Weiter“ drücken.")))
		})
	}()
}

// oeffneOnboardingErneut startet das Einrichtungsfenster aus den Einstellungen.
func (a *app) oeffneOnboardingErneut() {
	if a.istAktiv() || a.starting {
		a.meldeFehler(a.t("Der Begleiter läuft gerade. Was du jetzt tust: Drücke zuerst auf „Stopp“ und starte die Einrichtung dann erneut."))
		return
	}
	vorher := a.cfg
	a.cfg.OnboardingNeuStarten()
	if err := config.Save(a.cfgPath, a.cfg); err != nil {
		a.meldeFehler(a.t("Die Einstellungen konnten nicht gespeichert werden: %s", err.Error()))
		a.cfg = vorher
		return
	}
	o := neuesOnboarding(a, &a.cfg, false)
	if err := o.baue(); err != nil {
		a.meldeFehler(a.t("Das Einrichtungsfenster konnte nicht geöffnet werden: %s", err.Error()))
		return
	}
	if o.fertig {
		a.cfg.OnboardingAbschliessen()
		_ = config.Save(a.cfgPath, a.cfg)
		a.setzeSprache(texteNormal(a.cfg.Sprache))
		a.ladeConfigInFelder()
		a.wendeAnbieterAn(false)
		a.aktualisiereBildHinweis()
		a.protokolliere(a.t("Einrichtung abgeschlossen."))
	} else if o.abgebrochen {
		// Aus den Einstellungen abgebrochen: bisherige Einrichtung bleibt nutzbar.
		neu := *o.cfg
		neu.OnboardingAbgeschlossen = vorher.OnboardingAbgeschlossen
		neu.OnboardingSchritt = 0
		if vorher.OnboardingAbgeschlossen {
			a.cfg = neu
			_ = config.Save(a.cfgPath, a.cfg)
			a.setzeSprache(texteNormal(a.cfg.Sprache))
			a.ladeConfigInFelder()
			a.wendeAnbieterAn(false)
		}
	}
}
