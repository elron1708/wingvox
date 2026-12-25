//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"galaxyspar/internal/companion"
	"galaxyspar/internal/lokal"
	"galaxyspar/internal/startuplog"
	"galaxyspar/internal/texte"
	"galaxyspar/internal/updatecheck"
	"galaxyspar/internal/updater"

	"github.com/lxn/walk"
)

type textZiel interface {
	SetText(string) error
}

type textEintrag struct {
	ziel  textZiel
	text  string
	label string
}

func (a *app) t(text string, args ...any) string {
	return texte.T(a.aktuSprache(), text, args...)
}

func (a *app) aktuSprache() string {
	a.spracheMu.RLock()
	s := a.sprache
	a.spracheMu.RUnlock()
	return s
}

func (a *app) setzeSprache(s string) {
	a.spracheMu.Lock()
	a.sprache = s
	a.spracheMu.Unlock()
}

// merkeText setzt einen uebersetzbaren Text und merkt sich das Steuerelement
// fuer den sofortigen Sprachwechsel.
func (a *app) merkeText(ziel textZiel, text string) {
	if ziel == nil {
		return
	}
	for i := range a.texte {
		if a.texte[i].ziel == ziel {
			if text == "" {
				a.texte = append(a.texte[:i], a.texte[i+1:]...)
			} else {
				a.texte[i].text = text
			}
			weich(ziel.SetText(a.t(text)))
			return
		}
	}
	if text != "" {
		a.texte = append(a.texte, textEintrag{ziel: ziel, text: text})
	}
	weich(ziel.SetText(a.t(text)))
}

func (a *app) wendeSpracheAn() {
	for _, e := range a.texte {
		weich(e.ziel.SetText(a.t(e.text)))
	}
	for i, p := range a.pages {
		lang := 0
		if a.aktuSprache() == "en" {
			lang = 1
		}
		weich(p.SetTitle("   " + a.pageNames[i][lang] + "   "))
	}
	a.aktualisiereBildschirmSchalter()
	a.aktualisiereTrayTexte()
	a.aktualisiereVerbindungsKnopf()
	if a.anbieterCombo != nil {
		a.wendeAnbieterAn(true)
	}
	a.aktualisiereAnbieterAnzeige()
	a.aktualisiereLokalEmpfehlung()
	a.aktualisiereCrewStatus()
	a.aktualisiereLogPilotFilter()
	if a.logArtFilter != nil {
		idx := a.logArtFilter.CurrentIndex()
		weich(a.logArtFilter.SetModel([]string{
			a.t("Alle Meldungen"),
			a.t("Antworten (💬)"),
			a.t("Fehler (⚠)"),
			a.t("Aktionen & Ereignisse"),
		}))
		if idx >= 0 {
			weich(a.logArtFilter.SetCurrentIndex(idx))
		}
	}
	a.setzeQuotaWarnung(a.aktSnap.AnfragenHeute, a.aktSnap.TagesGrenze)
	if a.hatSnap {
		a.zeigeSnapshot(a.aktSnap)
	} else if a.istAktiv() {
		a.setzeStatus(companion.StatusGetrennt, a.t("Nicht verbunden."))
	}
}

func (a *app) grakaDaten() (int, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.grakaFertig {
		return a.grakaGB, a.grakaBekannt
	}
	return 0, false
}

func (a *app) grakaIstFertig() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.grakaFertig
}

func (a *app) starteGrafikErkennung() {
	a.mu.Lock()
	if a.grakaFertig || a.grakaLaeuft {
		a.mu.Unlock()
		return
	}
	a.grakaLaeuft = true
	a.mu.Unlock()
	startuplog.Log("Grafik-Erkennung: Start im Hintergrund (versteckte Prozesse)")
	startuplog.SafeGo("Grafik-Erkennung", func() {
		gb, bekannt := lokal.GrafikspeicherGB()
		startuplog.Log("Grafik-Erkennung: Ergebnis GB=%d bekannt=%v", gb, bekannt)
		a.mu.Lock()
		a.grakaGB = gb
		a.grakaBekannt = bekannt
		a.grakaFertig = true
		a.grakaLaeuft = false
		cb := a.onGrafikFertig
		a.mu.Unlock()
		if cb != nil {
			cb()
		}
		a.ui(func() {
			a.nutzeGrafikkarte(gb, bekannt)
			a.aktualisiereLokalEmpfehlung()
			if a.anbieterCombo != nil && a.gewaehlterAnbieter() == "ollama" {
				a.aktualisiereModellVorschlaege("ollama", false)
			}
		})
	})
}

// nutzeGrafikkarte nimmt einmalig die alte Automatik zurueck, die auch PCs mit
// genug Grafikspeicher auf den langsamen Prozessor gestellt hat. Wer danach
// selbst wieder den Prozessor waehlt, behaelt ihn.
func (a *app) nutzeGrafikkarte(gb int, bekannt bool) {
	if a.cfg.GrakaUmgestellt || a.istAktiv() || a.starting || a.busyLokal {
		return
	}
	neu := a.cfg
	neu.GrakaUmgestellt = true
	if neu.GrakaSchonen == "leise" && lokal.GrakaReicht(gb, bekannt) {
		neu.GrakaSchonen = "ausgewogen"
		a.protokolliere(a.t("Die lokale KI nutzt jetzt deine Grafikkarte und antwortet damit viel schneller."))
	}
	if err := a.uebernehmeWebConfig(neu); err != nil {
		startuplog.Log("Grafikkarte: Umstellung nicht gespeichert: %v", err)
	}
}

func (a *app) aktualisiereLokalEmpfehlung() {
	if a.lokalEmpfehlung == nil {
		return
	}
	if !a.grakaFertig {
		weich(a.lokalEmpfehlung.SetText(a.t("Lokal auf deinem PC: Empfehlung wird im Hintergrund ermittelt …")))
		return
	}
	gb, bekannt := a.grakaDaten()
	emp := lokal.EmpfehlungFuer(gb, bekannt)
	weich(a.lokalEmpfehlung.SetText(a.t("Lokal auf deinem PC: empfohlen wird %s (%s, Modell %s). %s",
		emp.Modell.Anzeige, emp.Modell.GroesseText, emp.Modell.ID, emp.Text(func(s string) string { return texte.T(a.aktuSprache(), s) }))))
}

func (a *app) wechsleSprache(index int) {
	if a.loading {
		return
	}
	sprache := "de"
	if index == 1 {
		sprache = "en"
	}
	if sprache == a.aktuSprache() {
		return
	}
	a.setzeSprache(sprache)
	a.cfg.Sprache = sprache
	a.speichereStill()
	a.mu.Lock()
	ctrl := a.ctrl
	a.mu.Unlock()
	if ctrl != nil {
		ctrl.SetzeSprache(sprache)
	}
	a.wendeSpracheAn()
	if sprache == "en" {
		a.protokolliere("%s", a.t("Sprache auf Englisch umgestellt."))
	} else {
		a.protokolliere("%s", a.t("Sprache auf Deutsch umgestellt."))
	}
}

// ---------- Update-Hinweis ----------

func (a *app) baueUpdateBanner(parent walk.Container) {
	c, err := walk.NewComposite(parent)
	if err != nil {
		return
	}
	a.updateBanner = c
	c.SetBackground(a.bgBrush)
	lay := walk.NewHBoxLayout()
	weich(lay.SetMargins(walk.Margins{HNear: 10, VNear: 6, HFar: 10, VFar: 6}))
	weich(lay.SetSpacing(8))
	weich(c.SetLayout(lay))
	txt := pruefeWert(walk.NewTextLabel(c))
	txt.SetFont(a.schriftButton)
	txt.SetTextColor(farbeOrange)
	a.updateText = txt
	weich(lay.SetStretchFactor(txt, 1))
	openBtn := pruefeWert(walk.NewPushButton(c))
	openBtn.SetFont(a.schriftButton)
	a.updateOpenBtn = openBtn
	a.merkeText(openBtn, "Download öffnen")
	openBtn.Clicked().Attach(func() {
		if a.updateInfo.HTMLURL != "" {
			oeffneLink(a.updateInfo.HTMLURL)
		} else {
			oeffneLink("https://github.com/elron1708/wingvox/releases/latest")
		}
	})
	hideBtn := pruefeWert(walk.NewPushButton(c))
	hideBtn.SetFont(a.schriftButton)
	a.updateHideBtn = hideBtn
	a.merkeText(hideBtn, "Ausblenden")
	hideBtn.Clicked().Attach(func() {
		if a.updateBanner != nil {
			a.updateBanner.SetVisible(false)
		}
	})
	c.SetVisible(false)
}

func (a *app) updaterLogf(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	startuplog.Log("%s", msg)
	a.ui(func() {
		if !a.beendet.Load() {
			a.protokolliere("%s", msg)
		}
	})
}

func (a *app) pruefeUpdate() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	hinweis, err := updatecheck.Pruefe(ctx, a.version, nil)
	if err != nil || !hinweis.NeuerAls {
		// Offline oder API nicht erreichbar: still und ohne Stoerung bleiben.
		return
	}
	a.mu.Lock()
	autoUpdate := a.cfg.AutoUpdate
	a.mu.Unlock()
	if !autoUpdate {
		a.ui(func() {
			if a.beendet.Load() {
				return
			}
			a.zeigeUpdateHinweis(hinweis)
		})
		return
	}
	exe, err := os.Executable()
	if err != nil {
		a.updaterLogf("[Updater] Eigener Programmpfad konnte nicht ermittelt werden: %v", err)
		a.ui(func() {
			if !a.beendet.Load() {
				a.zeigeUpdateFehler(hinweis, err)
			}
		})
		return
	}
	installCtx, installCancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer installCancel()
	if err := updater.Installiere(installCtx, exe, hinweis, nil, a.updaterLogf, updater.Starte, os.Args[1:]); err != nil {
		a.ui(func() {
			if a.beendet.Load() {
				return
			}
			a.zeigeUpdateFehler(hinweis, err)
		})
		return
	}
	a.ui(func() {
		if a.beendet.Load() {
			return
		}
		a.protokolliere("%s", a.t("Wingvox wurde auf Version %s aktualisiert.", hinweis.Version))
		a.schliessen()
	})
}

func (a *app) pruefeUpdateManuell() {
	a.ui(func() {
		a.protokolliere("%s", a.t("Suche nach Updates …"))
	})
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	hinweis, err := updatecheck.Pruefe(ctx, a.version, nil)
	if err != nil {
		a.ui(func() {
			msg := a.t("Update-Prüfung fehlgeschlagen: %v", err)
			a.protokolliere("%s", msg)
			walk.MsgBox(a.mw, a.t("Update-Prüfung"), msg, walk.MsgBoxIconWarning)
		})
		return
	}
	if !hinweis.NeuerAls {
		a.ui(func() {
			msg := a.t("Wingvox ist bereits auf dem neuesten Stand (Version %s).", a.version)
			a.protokolliere("%s", msg)
			walk.MsgBox(a.mw, a.t("Update-Prüfung"), msg, walk.MsgBoxIconInformation)
		})
		return
	}
	exe, err := os.Executable()
	if err != nil {
		a.ui(func() {
			a.zeigeUpdateFehler(hinweis, err)
		})
		return
	}
	a.ui(func() {
		a.protokolliere("%s", a.t("Neue Version %s gefunden – wird geladen und installiert …", hinweis.Version))
	})
	installCtx, installCancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer installCancel()
	if err := updater.Installiere(installCtx, exe, hinweis, nil, a.updaterLogf, updater.Starte, os.Args[1:]); err != nil {
		a.ui(func() {
			if !a.beendet.Load() {
				a.zeigeUpdateFehler(hinweis, err)
			}
		})
		return
	}
	a.ui(func() {
		if a.beendet.Load() {
			return
		}
		a.protokolliere("%s", a.t("Wingvox wurde auf Version %s aktualisiert.", hinweis.Version))
		a.schliessen()
	})
}

func (a *app) zeigeUpdateHinweis(h updatecheck.Release) {
	a.updateInfo = h
	if a.updateText == nil || a.updateBanner == nil {
		return
	}
	a.merkeText(a.updateText, "Neue Version %s ist verfügbar – deine ist %s.")
	weich(a.updateText.SetText(a.t("Neue Version %s ist verfügbar – deine ist %s.", h.Version, a.version)))
	if a.updateOpenBtn != nil {
		a.updateOpenBtn.SetVisible(true)
	}
	a.updateBanner.SetVisible(true)
}

func (a *app) zeigeUpdateFehler(h updatecheck.Release, err error) {
	a.updateInfo = h
	if a.updateText == nil || a.updateBanner == nil {
		return
	}
	a.merkeText(a.updateText, "Automatisches Update fehlgeschlagen: %s Deine aktuelle Version %s läuft weiter.")
	weich(a.updateText.SetText(a.t("Automatisches Update fehlgeschlagen: %s Deine aktuelle Version %s läuft weiter.", err.Error(), a.version)))
	if a.updateOpenBtn != nil {
		a.updateOpenBtn.SetVisible(true)
	}
	a.updateBanner.SetVisible(true)
}

func (a *app) zeigeAktualisiertHinweis(version string) {
	a.updateInfo = updatecheck.Release{}
	if a.updateText == nil || a.updateBanner == nil {
		return
	}
	a.merkeText(a.updateText, "Wingvox wurde auf Version %s aktualisiert.")
	weich(a.updateText.SetText(a.t("Wingvox wurde auf Version %s aktualisiert.", version)))
	if a.updateOpenBtn != nil {
		a.updateOpenBtn.SetVisible(false)
	}
	a.updateBanner.SetVisible(true)
	time.AfterFunc(10*time.Second, func() {
		a.ui(func() {
			if a.beendet.Load() || a.updateBanner == nil {
				return
			}
			if a.updateInfo.Version == "" {
				a.updateBanner.SetVisible(false)
			}
		})
	})
}

// ---------- Infobereich (Tray) ----------

func (a *app) initTray() error {
	if a.mw == nil {
		return fmt.Errorf("Hauptfenster fehlt")
	}
	ni, err := walk.NewNotifyIcon(a.mw)
	if err != nil {
		return fmt.Errorf("Infobereich konnte nicht angelegt werden: %w", err)
	}
	a.trayIcon = ni

	// Eigenes Programm-Icon auch im Infobereich verwenden.
	if ico, err := walk.NewIconFromResourceId(2); err == nil {
		weich(ni.SetIcon(ico))
	} else {
		startuplog.Log("GUI: Ressourcen-Icon 2 nicht gefunden (%v), versuche Datei-Icon", err)
		if exe, e := os.Executable(); e == nil {
			if ico2, e2 := walk.NewIconExtractedFromFile(exe, 0, 0); e2 == nil {
				weich(ni.SetIcon(ico2))
			} else {
				startuplog.Log("GUI: Datei-Icon konnte nicht geladen werden: %v", e2)
			}
		} else {
			startuplog.Log("GUI: Programmdateipfad nicht ermittelbar: %v", e)
		}
	}

	menu := ni.ContextMenu()
	if menu == nil {
		return fmt.Errorf("Kontextmenue des Infobereichs fehlt")
	}
	a.trayMenu = menu
	neu := func(text string, fn func()) *walk.Action {
		act := walk.NewAction()
		weich(menu.Actions().Add(act))
		a.texte = append(a.texte, textEintrag{ziel: actionTextZiel{act}, text: text})
		weich(act.SetText(a.t(text)))
		act.Triggered().Attach(fn)
		return act
	}
	a.trayOpen = neu("Öffnen", func() { a.zeigeFenster() })
	a.trayStart = neu("Start", func() {
		a.zeigeFenster()
		a.starteBegleiter()
	})
	a.trayStop = neu("Stopp", func() {
		a.zeigeFenster()
		a.stoppeBegleiter()
	})
	weich(menu.Actions().Add(walk.NewSeparatorAction()))
	a.trayExit = neu("Beenden", func() { a.beenden() })
	ni.MouseUp().Attach(func(x, y int, button walk.MouseButton) {
		if button == walk.LeftButton {
			a.zeigeFenster()
		}
	})
	weich(ni.SetToolTip(a.t("Wingvox – gestoppt")))
	a.trayTooltip = a.t("Wingvox – gestoppt")
	startuplog.Diagnosef("Tray: Setze Symbol sichtbar")
	if err := ni.SetVisible(true); err != nil {
		return fmt.Errorf("Infobereich-Symbol konnte nicht angezeigt werden: %w", err)
	}
	a.aktualisiereTrayStatus()
	return nil
}

type actionTextZiel struct{ a *walk.Action }

func (z actionTextZiel) SetText(s string) error { return z.a.SetText(s) }

func (a *app) aktualisiereTrayTexte() {
	if a.trayIcon == nil {
		return
	}
	a.aktualisiereTrayStatus()
}

func (a *app) zeigeFenster() {
	if a.mw == nil {
		return
	}
	a.ui(func() {
		if a.web != nil {
			a.web.zeige()
			return
		}
		a.mw.Show()
		weich(a.mw.Activate())
		weich(a.mw.SetFocus())
	})
}

func (a *app) aktualisiereTrayStatus() {
	if a.trayIcon == nil {
		return
	}
	laeuft := a.istAktiv() || a.starting
	text := a.t("Wingvox – gestoppt")
	if laeuft {
		text = a.t("Wingvox – läuft")
	}
	if text != a.trayTooltip {
		a.trayTooltip = text
		weich(a.trayIcon.SetToolTip(text))
	}
	if a.trayStart != nil {
		weich(a.trayStart.SetEnabled(!laeuft && !a.stopping))
	}
	if a.trayStop != nil {
		weich(a.trayStop.SetEnabled(laeuft || a.stopping))
	}
}

// ---------- Schliessen / Minimieren / Beenden ----------

func (a *app) beenden() {
	if a.closing {
		return
	}
	a.schliessen()
}

func (a *app) schliessenAnfrage() {
	if a.trayIcon == nil {
		a.schliessen()
		return
	}
	if a.cfg.NichtMehrFragen {
		if a.cfg.MinimierenTray {
			a.mw.Hide()
			return
		}
		a.schliessen()
		return
	}
	res, nichtMehrFragen := a.frageSchliessen()
	if nichtMehrFragen {
		a.cfg.NichtMehrFragen = true
		a.cfg.MinimierenTray = res == 1
		a.speichereStill()
	}
	switch res {
	case 1:
		a.mw.Hide()
	case 2:
		a.schliessen()
	}
}

func (a *app) frageSchliessen() (int, bool) {
	dlg, err := walk.NewDialog(a.mw)
	if err != nil {
		return 1, false
	}
	defer dlg.Dispose()
	weich(dlg.SetTitle(a.t("Wingvox schließen")))
	weich(dlg.SetSize(walk.Size{Width: 470, Height: 220}))
	weich(dlg.SetMinMaxSize(walk.Size{Width: 420, Height: 190}, walk.Size{}))
	lay := walk.NewVBoxLayout()
	weich(lay.SetMargins(walk.Margins{HNear: 16, VNear: 14, HFar: 16, VFar: 14}))
	weich(lay.SetSpacing(10))
	weich(dlg.SetLayout(lay))

	frage := pruefeWert(walk.NewTextLabel(dlg))
	frage.SetFont(a.schriftNormal)
	weich(frage.SetText(a.t("Möchtest du Wingvox in den Infobereich minimieren oder ganz beenden?")))
	cb := pruefeWert(walk.NewCheckBox(dlg))
	cb.SetFont(a.schriftNormal)
	weich(cb.SetText(a.t("Nicht mehr fragen (Auswahl merken)")))

	zeile := pruefeWert(walk.NewComposite(dlg))
	rowLay := walk.NewHBoxLayout()
	weich(rowLay.SetMargins(walk.Margins{}))
	weich(rowLay.SetSpacing(8))
	weich(zeile.SetLayout(rowLay))
	pruefeWert(walk.NewHSpacer(zeile))
	minBtn := pruefeWert(walk.NewPushButton(zeile))
	minBtn.SetFont(a.schriftButton)
	weich(minBtn.SetText(a.t("In den Infobereich")))
	minBtn.Clicked().Attach(func() { dlg.Close(1) })
	exitBtn := pruefeWert(walk.NewPushButton(zeile))
	exitBtn.SetFont(a.schriftButton)
	weich(exitBtn.SetText(a.t("Beenden")))
	exitBtn.Clicked().Attach(func() { dlg.Close(2) })
	weich(dlg.SetDefaultButton(minBtn))
	weich(dlg.SetCancelButton(minBtn))
	dlg.Run()
	res := dlg.Result()
	if res != 2 {
		res = 1
	}
	return res, cb.Checked()
}

func (a *app) fehlerMitSchritt(err error, schritt string) string {
	if err == nil {
		return ""
	}
	msg := strings.TrimSpace(err.Error())
	if strings.Contains(msg, "Was du jetzt tust:") || strings.Contains(msg, "What to do now:") {
		return msg
	}
	if schritt == "" {
		schritt = "Prüfe deine Eingaben und versuche es noch einmal."
	}
	return msg + " " + a.t("Was du jetzt tust:") + " " + a.t(schritt)
}

// ---------- Sprachelemente fuer Quellen und Formulare ----------

func (a *app) zeigeQuotaLinks(warnung, link bool) {
	if a.quotaWarnung != nil && a.quotaWarnSichtbar != warnung {
		a.quotaWarnSichtbar = warnung
		a.quotaWarnung.SetVisible(warnung)
	}
	if a.quotaLink != nil && a.quotaLinkSichtbar != link {
		a.quotaLinkSichtbar = link
		a.quotaLink.SetVisible(link)
	}
}

func (a *app) setzeQuotaWarnung(heute, grenze int) {
	if a.quotaWarnung == nil {
		return
	}
	if a.gewaehlterAnbieter() != "openrouter" || grenze <= 0 {
		if a.quotaWarnText != "" {
			a.quotaWarnText = ""
			weich(a.quotaWarnung.SetText(""))
		}
		a.zeigeQuotaLinks(false, false)
		return
	}
	if heute >= grenze {
		txt := a.t("Tageslimit erreicht – morgen geht es weiter oder Guthaben aufladen")
		if txt != a.quotaWarnText {
			a.quotaWarnText = txt
			weich(a.quotaWarnung.SetText(txt))
		}
		a.zeigeQuotaLinks(true, true)
		if a.quotaLink != nil {
			linkText := a.t("Guthaben aufladen")
			if linkText != a.quotaLinkText {
				a.quotaLinkText = linkText
				weich(a.quotaLink.SetText(`<a href="https://openrouter.ai/settings/credits">` + linkText + `</a>`))
			}
		}
		return
	}
	abWarnung := grenze - 10
	if abWarnung < 1 {
		abWarnung = 1
	}
	if heute >= abWarnung {
		rest := grenze - heute
		if rest < 0 {
			rest = 0
		}
		txt := a.t("Noch ca. %d kostenlose Anfragen heute übrig", rest)
		if txt != a.quotaWarnText {
			a.quotaWarnText = txt
			weich(a.quotaWarnung.SetText(txt))
		}
		a.zeigeQuotaLinks(true, false)
		return
	}
	if a.quotaWarnText != "" {
		a.quotaWarnText = ""
		weich(a.quotaWarnung.SetText(""))
	}
	a.zeigeQuotaLinks(false, false)
}

func (a *app) ladeSpracheInCombo() {
	if a.spracheCombo == nil {
		return
	}
	if a.aktuSprache() == "en" {
		weich(a.spracheCombo.SetCurrentIndex(1))
	} else {
		weich(a.spracheCombo.SetCurrentIndex(0))
	}
}

func (a *app) kontoLinkURL() string {
	if a.gewaehlterAnbieter() == "openrouter" {
		return "https://openrouter.ai/settings/credits"
	}
	return ""
}
