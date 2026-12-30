//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"galaxyspar/internal/lokal"
	"galaxyspar/internal/startuplog"
	"galaxyspar/internal/texte"
	"galaxyspar/internal/updatecheck"
	"galaxyspar/internal/updater"

	"github.com/lxn/walk"
)

type trayText struct {
	punkt *walk.Action
	text  string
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
		a.mu.Unlock()
		a.ui(func() { a.nutzeGrafikkarte(gb, bekannt) })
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

// ---------- Update-Hinweis ----------

func (a *app) updaterLogf(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	startuplog.Log("%s", msg)
	a.ui(func() {
		if !a.beendet.Load() {
			a.protokolliere("%s", msg)
		}
	})
}

// pruefeUpdate laeuft beim Start. Ohne Internet bleibt es still.
func (a *app) pruefeUpdate() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	h, err := updatecheck.Pruefe(ctx, a.version, nil)
	if err != nil || !h.NeuerAls {
		return
	}
	a.ui(func() {
		a.updateInfo = h
		if a.cfg.AutoUpdate && mitschneiden == "" { // sonst ersetzt sich die Testversion und loescht ihren Mitschnitt
			startuplog.SafeGo("Update-Einspielen", func() { a.spieleUpdateEin(h) })
		}
	})
}

// spieleUpdateEin laedt die neue Version, startet sie und beendet diese hier.
func (a *app) spieleUpdateEin(h updatecheck.Release) {
	exe, err := os.Executable()
	if err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		err = updater.Installiere(ctx, exe, h, nil, a.updaterLogf, updater.Starte, os.Args[1:])
	}
	a.ui(func() {
		if err != nil {
			a.updateInfo = h
			a.webFehler = a.t("Automatisches Update fehlgeschlagen: %s Deine aktuelle Version %s läuft weiter.", err.Error(), a.version)
			a.protokolliere("%s", a.webFehler)
			return
		}
		a.protokolliere("%s", a.t("Wingvox wurde auf Version %s aktualisiert.", h.Version))
		a.schliessen()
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
	neu := func(text string, fn func()) *walk.Action {
		act := walk.NewAction()
		weich(menu.Actions().Add(act))
		a.trayTexte = append(a.trayTexte, trayText{act, text})
		weich(act.SetText(a.t(text)))
		act.Triggered().Attach(fn)
		return act
	}
	neu("Öffnen", a.zeigeFenster)
	a.trayStart = neu("Start", func() {
		a.zeigeFenster()
		a.starteBegleiter()
	})
	a.trayStop = neu("Stopp", func() {
		a.zeigeFenster()
		a.stoppeBegleiter()
	})
	weich(menu.Actions().Add(walk.NewSeparatorAction()))
	neu("Beenden", a.schliessen)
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

func (a *app) zeigeFenster() {
	a.ui(func() {
		if a.web != nil {
			a.web.zeige()
		}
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
