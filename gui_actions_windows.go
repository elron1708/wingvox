//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"galaxyspar/internal/companion"
	"galaxyspar/internal/config"
	"galaxyspar/internal/game"
	"galaxyspar/internal/kitest"
	"galaxyspar/internal/lokal"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
	"galaxyspar/internal/startuplog"
	"galaxyspar/internal/texte"
	"galaxyspar/internal/winproc"
	"github.com/lxn/walk"
)

// ---------- Einstellungen lesen/schreiben ----------

func (a *app) sammleConfig(strict bool) (config.Config, error) {
	cfg, err := config.Load(a.cfgPath)
	if err != nil {
		cfg = config.Default()
	}
	id := a.gewaehlterAnbieter()
	cfg.Anbieter = id
	cfg.BegleiterName = strings.TrimSpace(a.nameEdit.Text())
	for i, e := range a.crew {
		cfg.Weitere[i] = strings.TrimSpace(e.Text())
	}
	if a.storytellerCheck != nil {
		cfg.StorytellerAktiv = a.storytellerCheck.Checked()
	}
	if strict {
		if _, err := cfg.Crew(); err != nil {
			return cfg, err
		}
	}
	cfg.BildschirmAnsehen = a.cfg.BildschirmAnsehen
	cfg.EinfuehrungZu = a.cfg.EinfuehrungZu
	cfg.Sprache = a.aktuSprache()
	cfg.NichtMehrFragen = a.cfg.NichtMehrFragen
	cfg.MinimierenTray = a.cfg.MinimierenTray
	cfg.AutostartSpiel = a.cfg.AutostartSpiel
	cfg.AutoUpdate = a.cfg.AutoUpdate
	cfg.SparModus = a.cfg.SparModus
	cfg.FallbackLokal = a.cfg.FallbackLokal
	cfg.DunkelModus = a.cfg.DunkelModus
	cfg.KlassischeOberflaeche = a.cfg.KlassischeOberflaeche
	cfg.SchluesselAblage = a.cfg.SchluesselAblage
	cfg.Schriftstufe = a.cfg.Schriftstufe
	cfg.StimmeTippZu = a.cfg.StimmeTippZu
	cfg.GrakaUmgestellt = a.cfg.GrakaUmgestellt
	cfg.OnboardingAbgeschlossen = a.cfg.OnboardingAbgeschlossen
	cfg.LokalEingerichtet = a.cfg.LokalEingerichtet
	if a.grakaCombo.CurrentIndex() == 1 {
		cfg.GrakaSchonen = "leise"
	} else {
		cfg.GrakaSchonen = "ausgewogen"
	}
	cfg.SpielOrdner = strings.TrimSpace(a.spielOrdnerEdit.Text())
	if cfg.SpielOrdner != "" {
		weich(os.Setenv(game.EnvGameDir, cfg.SpielOrdner))
	}

	// Warte-Sekunden
	wtxt := strings.TrimSpace(a.warteEdit.Text())
	if wtxt == "" {
		if cfg.WarteSekunden <= 0 {
			cfg.WarteSekunden = config.StandardWarteSekunden
		}
	} else if n, e := strconv.Atoi(wtxt); e != nil || n < 1 || n > 3600 {
		if strict {
			return cfg, fmt.Errorf(a.t("Die Warte-Sekunden müssen eine ganze Zahl von 1 bis 3600 sein. Was du jetzt tust: Trage unter „Mehr Einstellungen“ eine Zahl zwischen 1 und 3600 ein, zum Beispiel 300."))
		}
		if cfg.WarteSekunden <= 0 {
			cfg.WarteSekunden = config.StandardWarteSekunden
		}
	} else {
		cfg.WarteSekunden = n
	}

	// Anbieter, Schluessel, Modell
	cfg.Modell = a.gewaehltesModellID()
	key := strings.TrimSpace(a.keyEdit.Text())
	switch id {
	case "ollama":
		cfg.Schluessel = ""
		if cfg.Modell == "" {
			gb, bekannt := a.grakaDaten()
			emp := lokal.EmpfehlungFuer(gb, bekannt)
			cfg.Modell = emp.Modell.ID
		}
	case "custom":
		cfg.BasisURL = strings.TrimSpace(a.customURL.Text())
		if ck := strings.TrimSpace(a.customKey.Text()); ck != "" {
			cfg.Schluessel = ck
		} else {
			cfg.Schluessel = key
		}
		if cm := strings.TrimSpace(a.customModell.Text()); cm != "" {
			cfg.Modell = cm
		}
	default:
		cfg.Schluessel = key
	}
	cfg.Normalize()

	if strict {
		if cfg.BegleiterName == "" {
			return cfg, fmt.Errorf(a.t("Es ist noch kein Begleiter dabei. Was du jetzt tust: Lade im Spiel unter „AI companions“ einen Begleiter ein. Wingvox findet ihn dann selbst."))
		}
		switch id {
		case "custom":
			if cfg.BasisURL == "" {
				return cfg, fmt.Errorf(a.t("Es fehlt die Basis-URL für deinen eigenen Endpunkt. Was du jetzt tust: Öffne „Mehr Einstellungen“ und trage bei „Basis-URL“ die Adresse deines Anbieters ein (beginnt mit https://)."))
			}
			if cfg.Modell == "" {
				return cfg, fmt.Errorf(a.t("Es fehlt der Modellname für deinen eigenen Endpunkt. Was du jetzt tust: Öffne „Mehr Einstellungen“ und trage bei „Modell“ den Namen ein, den dein Anbieter verlangt."))
			}
		case "ollama":
			// kein Schluessel noetig
		default:
			if cfg.Schluessel == "" {
				p, ok := provider.Preset(id)
				if !ok {
					return cfg, fmt.Errorf("Unbekannter Anbieter %q in den Einstellungen.", id)
				}
				return cfg, fmt.Errorf(a.t("Es fehlt noch dein Schlüssel für %s. Was du jetzt tust: Öffne „KI“ und folge dort der Anleitung (%s)."), p.Name, p.KontoLink)
			}
		}
	}

	if err := config.Save(a.cfgPath, cfg); err != nil {
		if strict {
			return cfg, fmt.Errorf(a.t("Die Einstellungen konnten nicht in config.json gespeichert werden (%v). Was du jetzt tust: Prüfe, ob der Ordner %s beschreibbar ist, und versuche es noch einmal."), err, a.cfgPath)
		}
		return cfg, fmt.Errorf(a.t("Die Einstellungen konnten nicht gespeichert werden (%v). Was du jetzt tust: Prüfe, ob der Ordner %s beschreibbar ist."), err, a.cfgPath)
	}
	a.cfg = cfg
	return cfg, nil
}

func (a *app) speichereStill() {
	if a.loading {
		return
	}
	if _, err := a.sammleConfig(false); err != nil {
		a.protokolliere(a.t("%s"), err.Error())
	}
	a.aktualisiereAnbieterAnzeige()
}

// ---------- Modellliste / Anbieter ----------

func (a *app) gewaehltesModellID() string {
	if a.modellCombo == nil {
		return ""
	}
	txt := strings.TrimSpace(a.modellCombo.Text())
	idx := a.modellCombo.CurrentIndex()
	if idx >= 0 && idx < len(a.modellIDs) && idx < len(a.modellLabels) && txt == a.modellLabels[idx] {
		return a.modellIDs[idx]
	}
	for i, lbl := range a.modellLabels {
		if txt == lbl && i < len(a.modellIDs) {
			return a.modellIDs[i]
		}
	}
	return txt
}

func (a *app) lokalModellInstalliert(id string) bool {
	id = strings.TrimSpace(id)
	if id == "" {
		return false
	}
	if a.lokalModelleGeprueft && lokal.ModellVorhanden(a.installierteLokalModelle, id) {
		return true
	}
	// Auf der Platte steht auch, was noch in der alten Ablage liegt.
	return lokal.ModellVorhanden(lokal.ModelleAufPlatte(), id)
}

func (a *app) pruefeInstallierteLokalModelleAsync() {
	if a.lokalScanLaeuft {
		return
	}
	a.lokalScanLaeuft = true
	go func() {
		defer startuplog.Recover("lokal_scan", true)
		ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		defer cancel()
		inst := lokal.NeueInstanz()
		var liste []string
		geprueft := false
		if inst.Erreichbar(ctx) {
			if m, err := inst.Modelle(ctx); err == nil {
				liste = m
				geprueft = true
			}
		}
		a.ui(func() {
			a.lokalScanLaeuft = false
			if a.beendet.Load() {
				return
			}
			if geprueft {
				a.installierteLokalModelle = liste
				a.lokalModelleGeprueft = true
				if a.gewaehlterAnbieter() == "ollama" {
					a.aktualisiereModellVorschlaege("ollama", false)
					a.aktualisiereLokalStatus()
				}
			}
		})
	}()
}

func (a *app) aktualisiereModellHinweisAusAuswahl() {
	if a.modellHinweis == nil {
		return
	}
	id := a.gewaehlterAnbieter()
	selID := a.gewaehltesModellID()
	switch id {
	case "ollama":
		gb, bekannt := a.grakaDaten()
		emp := lokal.EmpfehlungFuer(gb, bekannt)
		hinweis := fmt.Sprintf(a.t("Empfohlen für deinen PC: %s (%s)."), emp.Modell.Anzeige, emp.Modell.GroesseText)
		if m, ok := lokal.ModellNachID(selID); ok && strings.TrimSpace(m.Beschreibung) != "" {
			hinweis += "\n" + a.t(m.Beschreibung)
		}
		weich(a.modellHinweis.SetText(hinweis))
	case "custom":
		weich(a.modellHinweis.SetText(a.t("Basis-URL, Schlüssel und Modell für deinen eigenen Endpunkt trägst du hier unten ein.")))
	default:
		p, ok := provider.Preset(id)
		if !ok {
			return
		}
		if p.StandardModell == "" {
			weich(a.modellHinweis.SetText(a.t("Leer lassen = automatisch: Das Programm wählt ein kostenloses Modell und merkt sich das aktive Modell.")))
		} else {
			weich(a.modellHinweis.SetText(a.t("Leer lassen = automatisch (%s). Du kannst auch ein anderes Modell aus der Liste wählen oder eintippen.", p.StandardModell)))
		}
	}
}

func (a *app) aktualisiereModellVorschlaege(id string, initial bool) {
	aktuell := a.gewaehltesModellID()
	if initial {
		if c := strings.TrimSpace(a.cfg.Modell); c != "" {
			aktuell = c
		}
	}
	var items []string
	var ids []string
	enthaelt := func(list []string, s string) bool {
		for _, v := range list {
			if strings.EqualFold(v, s) {
				return true
			}
		}
		return false
	}
	hinweis := ""
	switch id {
	case "ollama":
		for _, m := range lokal.Auswahl(a.lokalModellInstalliert) {
			ids = append(ids, m.ID)
			if a.lokalModellInstalliert(m.ID) {
				items = append(items, fmt.Sprintf("✓ %s — %s", a.t(m.Anzeige), a.t("installiert")))
			} else if a.lokalModelleGeprueft {
				items = append(items, fmt.Sprintf("○ %s — %s (%s)", a.t(m.Anzeige), a.t("noch nicht geladen"), m.GroesseText))
			} else {
				items = append(items, fmt.Sprintf("%s (%s)", a.t(m.Anzeige), m.GroesseText))
			}
		}
		for _, extra := range a.installierteLokalModelle {
			extra = strings.TrimSpace(extra)
			if extra == "" || enthaelt(ids, extra) {
				continue
			}
			ids = append(ids, extra)
			items = append(items, fmt.Sprintf("✓ %s — %s", extra, a.t("installiert")))
		}
		gb, bekannt := a.grakaDaten()
		emp := lokal.EmpfehlungFuer(gb, bekannt)
		if aktuell == "" || (!enthaelt(ids, aktuell) && !a.lokalModellInstalliert(aktuell)) {
			aktuell = emp.Modell.ID
		}
		hinweis = fmt.Sprintf(a.t("Empfohlen für deinen PC: %s (%s)."), emp.Modell.Anzeige, emp.Modell.GroesseText)
		if m, ok := lokal.ModellNachID(aktuell); ok && strings.TrimSpace(m.Beschreibung) != "" {
			hinweis += "\n" + a.t(m.Beschreibung)
		}
	case "custom":
		if aktuell != "" {
			items = append(items, aktuell)
			ids = append(ids, aktuell)
		}
		hinweis = a.t("Basis-URL, Schlüssel und Modell für deinen eigenen Endpunkt trägst du hier unten ein.")
		if strings.TrimSpace(a.customModell.Text()) == "" && aktuell != "" {
			weich(a.customModell.SetText(aktuell))
		}
	default:
		p, ok := provider.Preset(id)
		if !ok {
			startuplog.Errorf("GUI: Unbekannter Anbieter-Preset %q bei Modellvorschlaegen", id)
			a.modellIDs = nil
			a.modellLabels = nil
			weich(a.modellCombo.SetModel([]string{}))
			return
		}
		if p.StandardModell != "" {
			items = append(items, p.StandardModell)
			ids = append(ids, p.StandardModell)
		}
		for _, m := range p.Alternativen {
			if !enthaelt(ids, m) {
				items = append(items, m)
				ids = append(ids, m)
			}
		}
		if aktuell != "" && !enthaelt(ids, aktuell) {
			items = append(items, aktuell)
			ids = append(ids, aktuell)
		}
		if p.StandardModell == "" {
			hinweis = a.t("Leer lassen = automatisch: Das Programm wählt ein kostenloses Modell und merkt sich das aktive Modell.")
		} else {
			hinweis = a.t("Leer lassen = automatisch (%s). Du kannst auch ein anderes Modell aus der Liste wählen oder eintippen.", p.StandardModell)
		}
	}
	a.modellIDs = ids
	a.modellLabels = items
	vorherLoading := a.loading
	a.loading = true
	if len(items) > 0 {
		weich(a.modellCombo.SetModel(items))
	} else {
		weich(a.modellCombo.SetModel([]string{}))
	}
	selIdx := -1
	for i, mid := range ids {
		if strings.EqualFold(mid, aktuell) {
			selIdx = i
			break
		}
	}
	if selIdx >= 0 {
		weich(a.modellCombo.SetCurrentIndex(selIdx))
		weich(a.modellCombo.SetText(items[selIdx]))
	} else {
		weich(a.modellCombo.SetText(aktuell))
	}
	a.loading = vorherLoading
	weich(a.modellHinweis.SetText(hinweis))
	a.aktualisiereBildHinweis()
}

// aktualisiereBildHinweis zeigt in einfacher Sprache, wenn das gewaehlte
// Modell keine Spielbilder sehen kann; solche Bilder werden weggelassen.
func (a *app) aktualisiereBildHinweis() {
	if a.bildHinweis == nil {
		return
	}
	anbieter := "gemini"
	if a.anbieterCombo != nil {
		anbieter = a.gewaehlterAnbieter()
	}
	modell := a.configModellFuerAnzeige()
	if provider.ModellKannBildSehen(anbieter, modell) {
		weich(a.bildHinweis.SetText(""))
		a.bildHinweis.SetVisible(false)
		return
	}
	weich(a.bildHinweis.SetText(provider.BildHinweisText(a.aktuSprache())))
	a.bildHinweis.SetVisible(true)
}

// zeigeInfo zeigt die fuenf Verantwortungs-Saetze wortgleich zum README.
func (a *app) zeigeInfo() {
	text := AppName + "\n" + texte.Untertitel(a.aktuSprache()) + "\n\n" + strings.Join(texte.VerantwortungsSaetze(a.aktuSprache()), "\n\n") +
		"\n\n" + a.t("Lizenz: GNU GPLv3 (freie/Open-Source-Software; wer Wingvox verändert und weitergibt, muss den Code offen und unter GPLv3 lassen; vollständiger Text in LICENSE).")
	walk.MsgBox(a.mw, AppName+" – Info", text, walk.MsgBoxIconInformation)
}

func (a *app) zeigeKontoHilfe() {
	id := a.gewaehlterAnbieter()
	if id == "ollama" {
		weich(a.anleitungLabel.SetText(a.t("Für den Lokal-Modus brauchst du kein Konto und keinen Schlüssel. Klicke in Schritt 1 auf „Lokal einrichten“.")))
		return
	}
	p, ok := provider.Preset(id)
	if !ok || id == "custom" {
		weich(a.anleitungLabel.SetText(a.t("Für einen eigenen Endpunkt brauchst du kein Konto bei uns. Frage bei deinem Anbieter nach Schlüssel, Basis-URL und Modellname.")))
		return
	}
	text := a.t(strings.TrimSpace(p.KontoHinweis))
	if link := strings.TrimSpace(p.KontoLink); link != "" {
		if text != "" {
			text += "\n"
		}
		text += a.t("Offizieller Link: %s (wird im Browser geöffnet)", link)
	}
	if text == "" {
		text = a.t("Eine Anleitung ist für diesen Anbieter leider nicht hinterlegt. Was du jetzt tust: Frage beim Anbieter nach einem API-Schlüssel oder wähle oben OpenRouter oder Google Gemini.")
	}
	weich(a.anleitungLabel.SetText(text))
	a.protokolliere("%s", a.t("Kurzanleitung für %s angezeigt.", a.t(p.Name)))
	if link := strings.TrimSpace(p.KontoLink); link != "" {
		oeffneLink(link)
	}
}

func oeffneLink(url string) {
	if strings.TrimSpace(url) == "" {
		return
	}
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	winproc.Hide(cmd)
	weich(cmd.Start())
}

func (a *app) waehleSpielordner() {
	dlg := new(walk.FileDialog)
	dlg.Title = a.t("Spielordner von Galaxy Unwritten wählen")
	dlg.InitialDirPath = strings.TrimSpace(a.spielOrdnerEdit.Text())
	if dlg.InitialDirPath == "" {
		dlg.InitialDirPath = strings.TrimSpace(os.Getenv(game.EnvGameDir))
	}
	accepted, err := dlg.ShowBrowseFolder(a.mw)
	if err != nil {
		a.protokolliere(a.t("Der Ordner-Dialog konnte nicht geöffnet werden (%v). Was du jetzt tust: Versuche es noch einmal oder starte das Programm neu."), err)
		return
	}
	if !accepted || strings.TrimSpace(dlg.FilePath) == "" {
		return
	}
	pfad := strings.TrimSpace(dlg.FilePath)
	weich(a.spielOrdnerEdit.SetText(pfad))
	weich(os.Setenv(game.EnvGameDir, pfad))
	a.cfg.SpielOrdner = pfad
	if _, e := a.sammleConfig(false); e != nil {
		a.protokolliere(a.t("%s"), e.Error())
		return
	}
	a.protokolliere(a.t("Spielordner gesetzt: %s. Der Ordner wird ab jetzt für die Erkennung benutzt."), pfad)
}

// ---------- Fehlertexte ----------

func fehlerMitSchritt(err error, schritt string) string {
	if err == nil {
		return ""
	}
	msg := strings.TrimSpace(err.Error())
	if strings.Contains(msg, "Was du jetzt tust:") {
		return msg
	}
	if schritt == "" {
		schritt = "Prüfe deine Eingaben und versuche es noch einmal."
	}
	return msg + " Was du jetzt tust: " + schritt
}

func (a *app) zeigeTestStatus(text string) {
	weich(a.testStatusLabel.SetText(text))
}

func (a *app) meldeFehler(text string) {
	a.protokolliere(a.t("%s"), text)
	a.webFehler = text
	a.zeigeTestStatus("⚠ " + text)
	weich(a.statusDetail.SetText(text))
}

// ---------- Lokal einrichten ----------

func (a *app) starteLokalEinrichtung() {
	selID := a.gewaehltesModellID()
	if m, ok := lokal.ModellNachID(selID); ok {
		a.starteLokalEinrichtungMit(m, false)
		return
	}
	if selID != "" {
		a.starteLokalEinrichtungMit(lokal.Modell{ID: selID, Anzeige: selID, GroesseText: a.t("unbekannte Größe")}, false)
		return
	}
	gb, bekannt := a.grakaDaten()
	emp := lokal.EmpfehlungFuer(gb, bekannt)
	a.starteLokalEinrichtungMit(emp.Modell, false)
}

func (a *app) starteLokalEinrichtungMit(modell lokal.Modell, wechsel bool) {
	if a.busyLokal {
		return
	}
	if a.istAktiv() || a.starting {
		a.meldeFehler(a.t("Der Begleiter läuft gerade. Was du jetzt tust: Drücke zuerst auf „Stopp“ und richte dann lokal ein."))
		return
	}
	if _, err := a.sammleConfig(false); err != nil {
		a.meldeFehler(a.fehlerMitSchritt(err, "Prüfe deine Eingaben und versuche es noch einmal."))
		return
	}
	if !a.bestaetigeLokalDownload(modell, wechsel) {
		return
	}
	a.busyLokal = true
	a.setzeLokalButtons(false)
	a.aktualisiereVerbindungsKnopf()
	a.lokalFortschritt.SetValue(0)
	a.lokalFortschritt.SetVisible(true)
	a.protokolliere(a.t("Lokale KI einrichten gestartet: %s, ca. %s. Das kann je nach Internet etwas dauern."), modell.Anzeige, modell.GroesseText)

	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.lokalCancel = cancel
	a.mu.Unlock()
	go func() {
		defer startuplog.Recover("actions_windows-go-1", true)
		defer cancel()
		var letzterText string
		letzterBlock := -1
		letzteZeit := time.Time{}
		fortschritt := func(f lokal.Fortschritt) {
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
				text = fmt.Sprintf(a.t("Lokales Modell wird vorbereitet … %d %%"), pct)
			}
			block := pct / 5
			if text == letzterText && block == letzterBlock && time.Since(letzteZeit) < 3*time.Second {
				return
			}
			letzterText, letzterBlock, letzteZeit = text, block, time.Now()
			a.ui(func() {
				a.lokalFortschritt.SetValue(pct)
				if a.lokalStatusLabel != nil {
					a.lokalStatusLabel.SetVisible(true)
					weich(a.lokalStatusLabel.SetText(a.t("%s", text)))
				}
				a.protokolliere(a.t("%s"), text)
			})
		}
		einr := &lokal.Einrichter{}
		neu, err := lokal.Einrichten(ctx, einr, a.cfgPath, modell.ID, fortschritt)
		a.ui(func() {
			a.mu.Lock()
			a.lokalCancel = nil
			a.mu.Unlock()
			a.busyLokal = false
			a.aktualisiereVerbindungsKnopf()
			if err != nil {
				a.lokalFortschritt.SetValue(0)
				a.lokalFortschritt.SetVisible(false)
				msg := a.fehlerMitSchritt(err, "Prüfe deine Internetverbindung, schließe das Spiel (falls es läuft) und drücke erneut auf „Lokale KI einrichten“.")
				a.meldeFehler(msg)
				return
			}
			a.lokalFortschritt.SetValue(100)
			neu.LokalEingerichtet = true
			a.ladeWerteNachLokal(neu)
			a.aktualisiereLokalStatus()
			a.protokolliere(a.t("Lokale KI ist eingerichtet: %s ist geladen und bereit. Du kannst jetzt „Verbindung testen“ drücken."), neu.Modell)
			a.zeigeTestStatus(a.t("Lokale KI ist eingerichtet. Drücke jetzt auf „Verbindung testen“."))
		})
	}()
}

// bestaetigeLokalDownload zeigt vor dem Download Modell und Groesse an.
func (a *app) bestaetigeLokalDownload(modell lokal.Modell, wechsel bool) bool {
	if a.lokalOhneRueckfrage {
		return true
	}
	text := a.t("Lokale KI einrichten: %s\n\nDownload-Groesse: %s\nDer Download braucht Internet, dauert je nach Leitung einige Minuten und belegt dauerhaft Speicherplatz auf deinem PC.", modell.Anzeige, modell.GroesseText)
	if wechsel {
		text = a.t("Stärkeres lokales Modell einrichten: %s\n\nDownload-Groesse: %s\nACHTUNG: Das 8B-Modell braucht mindestens 16 GB Grafikspeicher, ist langsamer und belastet die Grafikkarte deutlich mehr. Auf schwächeren PCs besser beim 4B-Modell bleiben.", modell.Anzeige, modell.GroesseText)
	}
	res := walk.MsgBox(a.mw, AppName+" – "+a.t("Lokale KI einrichten"), text, walk.MsgBoxIconQuestion|walk.MsgBoxYesNo)
	return res == walk.DlgCmdYes
}

func (a *app) ladeWerteNachLokal(neu config.Config) {
	a.loading = true
	a.cfg = neu
	if a.cfg.Anbieter == "" {
		a.cfg.Anbieter = "ollama"
	}
	for i, id := range a.anbieterIDs {
		if id == a.cfg.Anbieter {
			weich(a.anbieterCombo.SetCurrentIndex(i))
			break
		}
	}
	if neu.Schluessel == "" {
		weich(a.keyEdit.SetText(""))
		weich(a.customKey.SetText(""))
	}
	if neu.Modell != "" {
		weich(a.modellCombo.SetText(neu.Modell))
	}
	if neu.GrakaSchonen == "leise" {
		weich(a.grakaCombo.SetCurrentIndex(1))
	} else {
		weich(a.grakaCombo.SetCurrentIndex(0))
	}
	a.loading = false
	a.wendeAnbieterAn(false)
	a.aktualisiereAnbieterAnzeige()
	// Die uebrigen Eingaben (Name, Wartezeit, Schalter) mit dem neuen Stand sichern.
	a.speichereStill()
	a.aktualisiereLokalStatus()
}

// ---------- Anbieter- und Spielpruefung ----------

func lokalesModell(cfg config.Config) string {
	if m := strings.TrimSpace(cfg.Modell); m != "" {
		return m
	}
	return lokal.StandardModell().ID
}

// meldeUmzug schreibt alle 20 Prozent ins Protokoll, wie weit das Kopieren in
// den Wingvox-Ordner ist.
func (a *app) meldeUmzug() func(lokal.Fortschritt) {
	letzter := -1
	return func(f lokal.Fortschritt) {
		if stufe := int(f.Prozent) / 20; stufe != letzter {
			letzter = stufe
			a.ui(func() { a.protokolliere(a.t("%s"), f.Text) })
		}
	}
}

func (a *app) modellBauen(ctx context.Context, cfg config.Config) (provider.ChatModel, error) {
	if cfg.Anbieter == "ollama" {
		inst := a.lokalInst
		if err := inst.StarteMit(ctx, lokalesModell(cfg), a.meldeUmzug()); err != nil {
			return nil, err
		}
		modelle, err := inst.Modelle(ctx)
		if err != nil {
			return nil, fmt.Errorf(a.t("Die lokale Ollama-Instanz antwortet gerade nicht. Was du jetzt tust: Prüfe im Task-Manager, ob das Programm noch läuft, starte es notfalls neu und drücke „Verbindung testen“."))
		}
		modell := lokalesModell(cfg)
		gefunden := false
		for _, m := range modelle {
			if m == modell {
				gefunden = true
				break
			}
		}
		if !gefunden {
			return nil, fmt.Errorf(a.t("Das lokale Modell %s ist auf diesem PC noch nicht eingerichtet. Was du jetzt tust: Klicke unter KI bei „Auf deinem eigenen PC“ auf „Herunterladen“ und warte, bis der Balken voll ist."), modell)
		}
	}
	m, err := provider.New(provider.Settings{
		Preset:       cfg.Anbieter,
		APIKey:       cfg.Schluessel,
		Model:        cfg.Modell,
		BaseURL:      cfg.BasisURL,
		GrakaSchonen: cfg.GrakaSchonen,
	})
	if err != nil {
		msg := provider.Redact(err.Error(), cfg.Schluessel)
		return nil, fmt.Errorf(a.t("%s"), msg)
	}
	if router, ok := m.(*provider.OpenRouterClient); ok {
		a.zaehleOpenRouter(router)
	}
	if cfg.Anbieter == "ollama" {
		cfg.FallbackLokal = false
		if len(reserveDienste(cfg)) == 0 {
			return m, nil
		}
	}
	name := cfg.Anbieter
	if p, ok := provider.Preset(name); ok {
		name = p.Name
	}
	kette := neueKette(m, a.t(name), a.reserven(cfg))
	kette.onWechsel = func(dienst string) {
		a.ui(func() { a.protokolliere("%s", a.t("Der KI-Dienst macht Pause. Weiter geht es mit: %s", dienst)) })
	}
	return kette, nil
}

// reserven sind die weiteren kostenlosen Dienste mit hinterlegtem Schluessel
// und zuletzt, falls gewuenscht, das lokale Modell.
func (a *app) reserven(cfg config.Config) []*kettenGlied {
	var out []*kettenGlied
	for _, id := range reserveDienste(cfg) {
		p, _ := provider.Preset(id)
		rc := cfg
		rc.Anbieter, rc.Schluessel, rc.Modell = id, cfg.SchluesselAblage[id], ""
		out = append(out, &kettenGlied{name: a.t(p.Name), bauen: func(context.Context) (provider.ChatModel, error) {
			m, err := provider.New(provider.Settings{Preset: rc.Anbieter, APIKey: rc.Schluessel})
			if router, ok := m.(*provider.OpenRouterClient); ok {
				a.zaehleOpenRouter(router)
			}
			return m, err
		}})
	}
	if cfg.FallbackLokal {
		graka := cfg.GrakaSchonen
		out = append(out, &kettenGlied{name: a.t("Lokale KI"), bauen: func(bctx context.Context) (provider.ChatModel, error) {
			if err := a.lokalInst.StarteMit(bctx, "", a.meldeUmzug()); err != nil {
				return nil, err
			}
			modelle, err := a.lokalInst.Modelle(bctx)
			if err != nil || len(modelle) == 0 {
				return nil, fmt.Errorf("kein lokales Modell verfuegbar")
			}
			ziel := modelle[0]
			if id := lokal.StandardModell().ID; lokal.ModellVorhanden(modelle, id) {
				ziel = id
			}
			return provider.New(provider.Settings{Preset: "ollama", Model: ziel, GrakaSchonen: graka})
		}})
	}
	return out
}

func (a *app) zaehleOpenRouter(router *provider.OpenRouterClient) {
	router.BeforeAttempt = func() error {
		p, _ := provider.Preset("openrouter")
		n, err := config.Reserve(a.cfgPath, time.Now().Format("2006-01-02"), p.TagesGrenze)
		if err == nil {
			a.ui(func() { a.uebernehmeAnfrageStand(n, router.ActiveModel()) })
		}
		return err
	}
}

func (a *app) anbieterTesten(ctx context.Context, cfg config.Config) (string, error) {
	if cfg.Anbieter == "ollama" {
		inst := a.lokalInst
		if err := inst.StarteMit(ctx, lokalesModell(cfg), a.meldeUmzug()); err != nil {
			return "", err
		}
		modelle, err := inst.Modelle(ctx)
		if err != nil {
			return "", fmt.Errorf(a.t("Die lokale Ollama-Instanz antwortet gerade nicht. Was du jetzt tust: Klicke auf „Lokal einrichten“ oder starte das Programm neu."))
		}
		modell := lokalesModell(cfg)
		gefunden := false
		for _, m := range modelle {
			if m == modell {
				gefunden = true
				break
			}
		}
		if !gefunden {
			return "", fmt.Errorf(a.t("Das lokale Modell %s fehlt noch. Was du jetzt tust: Klicke unter KI bei „Auf deinem eigenen PC“ auf „Herunterladen“ und warte, bis es fertig ist."), modell)
		}
		if err := inst.ChatTest(ctx, modell, cfg.GrakaSchonen == "leise"); err != nil {
			return "", fmt.Errorf(a.t("%s"), a.fehlerMitSchritt(err, "Klicke auf „Lokal einrichten“ oder wähle ein kleineres Modell."))
		}
		return "lokal, Modell " + modell, nil
	}
	m, err := a.modellBauen(ctx, cfg)
	if err != nil {
		return "", err
	}
	antwort, err := m.Chat(ctx, provider.Request{
		Messages:  []provider.Message{{Role: "user", Content: "Antworte nur mit dem Wort OK."}},
		MaxTokens: 16,
	})
	if err != nil {
		af := companion.AnbieterFehlerFuer(err, a.aktuSprache())
		msg := af.Error()
		if f, ok := af.(*companion.Fehler); ok && strings.TrimSpace(f.Technik) != "" {
			msg += " (Technisch: " + f.Technik + ")"
		}
		msg = provider.Redact(msg, cfg.Schluessel)
		return "", fmt.Errorf("%s", msg)
	}
	modell := ""
	if antwort != nil {
		modell = antwort.Model
	}
	if modell == "" {
		modell = cfg.Modell
	}
	if modell == "" {
		modell = a.t("automatisch")
	}
	return modell, nil
}

func (a *app) spielVerbinden(ctx context.Context, begleiter string) (*mcp.Client, []mcp.Tool, error) {
	dir, err := game.FindGameDir()
	if err != nil {
		return nil, nil, err
	}
	launch, err := game.Detect(dir, game.StandardEntpackBasis())
	if err != nil {
		return nil, nil, fmt.Errorf(a.t("%s"), a.fehlerMitSchritt(err, "Trage unter „Einstellungen“ den richtigen Spielordner ein."))
	}
	return a.verbindePilot(ctx, launch, begleiter)
}
func (a *app) verbindePilot(ctx context.Context, launch game.Launch, begleiter string) (*mcp.Client, []mcp.Tool, error) {
	launch = launch.Resolve(begleiter)
	client, err := mcp.Start(ctx, mcp.Config{Command: launch.Command, Args: launch.Args, Dir: launch.Dir, Env: launch.Env})
	if err != nil {
		return nil, nil, fmt.Errorf(a.t("Der MCP-Server des Spiels konnte nicht gestartet werden. Was du jetzt tust: Prüfe den Spielordner unter „Einstellungen“ und ob das Spiel vollständig installiert ist."))
	}
	if _, err := client.Initialize(ctx); err != nil {
		weich(client.Close())
		return nil, nil, fmt.Errorf(a.t("Der MCP-Server des Spiels hat sich nicht gemeldet. Was du jetzt tust: Prüfe, ob das Spiel vollständig installiert ist, und wähle notfalls den Spielordner neu."))
	}
	tools, err := client.ListTools(ctx)
	if err != nil {
		weich(client.Close())
		return nil, nil, fmt.Errorf(a.t("Die Werkzeugliste des Spiels konnte nicht gelesen werden. Was du jetzt tust: Prüfe den Spielordner und versuche es noch einmal."))
	}
	weich(kitest.Merke(a.cfgPath, tools)) // damit der KI-Test die echten Befehle kennt
	return client, tools, nil
}

// ---------- Verbindung testen ----------

func (a *app) starteVerbindungstest() {
	if a.testLaeuft {
		return
	}
	if a.busyLokal {
		a.zeigeTestStatus(a.t("Die lokale Einrichtung läuft noch. Was du jetzt tust: Warte, bis der Fortschrittsbalken fertig ist, und teste dann erneut."))
		a.protokolliere(a.t("Verbindungstest verschoben: Die lokale Einrichtung läuft noch. Was du jetzt tust: Warte, bis der Fortschrittsbalken fertig ist."))
		return
	}
	if a.starting || a.stopping {
		return
	}
	cfg, err := a.sammleConfig(true)
	if err != nil {
		a.meldeFehler(a.fehlerMitSchritt(err, "Prüfe deine Eingaben in den Schritten 1 bis 3."))
		return
	}
	a.testLaeuft = true
	a.testBtn.SetEnabled(false)
	weich(a.testBtn.SetText(a.t("Teste …")))
	a.zeigeTestStatus(a.t("Prüfe Anbieter und Spiel … bitte warten."))
	a.protokolliere(a.t("Verbindungstest gestartet. Prüfe Anbieter und Spiel."))
	go func() {
		defer startuplog.Recover("actions_windows-go-2", true)
		anbieterCtx, anbieterAbbrechen := context.WithTimeout(context.Background(), 120*time.Second)
		modell, anbieterErr := a.anbieterTesten(anbieterCtx, cfg)
		anbieterAbbrechen()
		spielCtx, spielAbbrechen := context.WithTimeout(context.Background(), 45*time.Second)
		client, tools, spielErr := a.spielVerbinden(spielCtx, cfg.BegleiterName)
		spielAbbrechen()
		if spielErr == nil && client != nil {
			weich(client.Close())
		}
		a.ui(func() {
			a.testLaeuft = false
			a.testBtn.SetEnabled(true)
			weich(a.testBtn.SetText(a.t("Verbindung testen")))
			switch {
			case anbieterErr == nil && spielErr == nil:
				msg := fmt.Sprintf(a.t("Alles bereit - du kannst starten. Anbieter: in Ordnung (%s). Spiel: gefunden, %d Werkzeuge."), modell, len(tools))
				a.zeigeTestStatus(msg)
				a.protokolliere(a.t("%s"), msg)
			case anbieterErr != nil && spielErr == nil:
				msg := "Anbieter: " + a.fehlerMitSchritt(anbieterErr, "Öffne „KI“ und verbinde den Dienst dort noch einmal.") +
					"\nSpiel: in Ordnung, " + strconv.Itoa(len(tools)) + " Werkzeuge."
				a.zeigeTestStatus("⚠ " + msg)
				a.protokolliere(a.t("Test nicht bestanden. %s"), msg)
			case anbieterErr == nil && spielErr != nil:
				msg := "Anbieter: in Ordnung (" + modell + ").\nSpiel: " + a.fehlerMitSchritt(spielErr, "Prüfe den Spielordner und ob das Spiel installiert ist.")
				a.zeigeTestStatus("⚠ " + msg)
				a.protokolliere(a.t("Test nicht bestanden. %s"), msg)
			default:
				msg := "Noch nicht bereit:\n• Anbieter: " + a.fehlerMitSchritt(anbieterErr, "Öffne „KI“ und verbinde den Dienst dort noch einmal.") +
					"\n• Spiel: " + a.fehlerMitSchritt(spielErr, "Prüfe den Spielordner und ob das Spiel installiert ist.") +
					"\nWas du jetzt tust: Löse zuerst den Anbieter-Hinweis, danach den Spiel-Hinweis, und drücke dann erneut auf „Verbindung testen“."
				a.zeigeTestStatus("⚠ " + msg)
				a.protokolliere(a.t("Test nicht bestanden. %s"), msg)
			}
		})
	}()
}

// ---------- Start / Stopp ----------

func (a *app) starteBegleiter() {
	a.starteBegleiterMit(false)
}

func (a *app) starteBegleiterMit(automatisch bool) {
	if a.testLaeuft {
		return
	}
	if a.starting || a.stopping || a.istAktiv() {
		return
	}
	a.autoVerbunden = automatisch
	a.warteAufSpiel = false
	a.statusSchluessel = ""
	if a.busyLokal {
		a.autoVerbunden = false
		a.warteAufSpiel = false
		a.meldeFehler(a.t("Die lokale Einrichtung läuft noch. Was du jetzt tust: Warte, bis sie fertig ist, und drücke dann auf „Jetzt starten“."))
		return
	}
	cfg, err := a.sammleConfig(true)
	if err != nil {
		a.autoVerbunden = false
		a.warteAufSpiel = false
		a.meldeFehler(a.fehlerMitSchritt(err, "Prüfe die Angaben in den Schritten 1 bis 3."))
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	a.starting = true
	a.mu.Lock()
	a.startAbbruch = false
	a.startCancel = cancel
	a.mu.Unlock()
	a.aktSnap = companion.Snapshot{}
	a.hatSnap = false
	a.aktualisiereVerbindungsKnopf()
	a.setzeStatus(companion.StatusVerbinde, "Anbieter und Spiel werden verbunden …")
	a.protokolliere(a.t("Begleiter wird gestartet. Anbieter und Spiel werden verbunden."))
	go func() {
		defer startuplog.Recover("actions_windows-go-3", true)
		defer cancel()
		model, err := a.modellBauen(ctx, cfg)
		if err != nil {
			a.startFehlgeschlagen(err)
			return
		}
		ctrl, err := a.neueCrew(ctx, cfg, model)
		if err != nil {
			a.startFehlgeschlagen(err)
			return
		}
		// Zuweisung und Start atomar mit dem Abbruch-Flag: ein Stopp waehrend
		// des Verbindungsaufbaus kann so nie ins Leere laufen.
		a.mu.Lock()
		if a.startAbbruch {
			a.mu.Unlock()
			ctrl.Stop()
			a.startAbgebrochen()
			return
		}

		if err := ctrl.Start(context.Background()); err != nil {
			a.mu.Unlock()
			ctrl.Stop()
			a.ui(func() {
				a.mu.Lock()
				a.startCancel = nil
				a.mu.Unlock()
				a.starting = false
				a.autoVerbunden = false
				a.warteAufSpiel = a.cfg.AutostartSpiel && automatisch
				if a.warteAufSpiel {
					a.setzeStatus(companion.StatusGetrennt, a.t("Warte auf den nächsten Spielstart …"))
				}
				a.aktualisiereVerbindungsKnopf()
				a.meldeFehler(a.fehlerMitSchritt(err, "Prüfe deine Angaben und drücke erneut auf „Jetzt starten“."))
			})
			return
		}
		a.ctrl = ctrl

		a.startCancel = nil
		a.mu.Unlock()
		a.ui(func() {
			a.starting = false
			a.aktualisiereVerbindungsKnopf()
			a.protokolliere(a.t("Verbindung zum Spiel aufgebaut."))
			if automatisch {
				a.protokolliere(a.t("Automatisch verbunden."))
			}
			// Beim naechsten Oeffnen ist der gefuehrte Start eingeklappt.
			a.cfg.EinfuehrungZu = true
			a.speichereStill()
		})
	}()
}

func (a *app) startAbgebrochen() {
	a.ui(func() {
		a.mu.Lock()
		a.startAbbruch = false
		a.startCancel = nil
		a.mu.Unlock()
		a.starting = false
		a.autoVerbunden = false
		a.warteAufSpiel = a.cfg.AutostartSpiel
		if a.warteAufSpiel {
			a.setzeStatus(companion.StatusGetrennt, a.t("Warte auf den nächsten Spielstart …"))
		} else {
			a.setzeStatus(companion.StatusGetrennt, "Nicht verbunden. Drücke „Start“, wenn du wieder loslegen willst.")
		}
		a.aktualisiereVerbindungsKnopf()
		a.protokolliere(a.t("Start abgebrochen."))
	})
}

func (a *app) startFehlgeschlagen(err error) {
	msg := a.fehlerMitSchritt(err, "Prüfe Anbieter, Schlüssel und Spielordner und versuche es noch einmal.")
	a.ui(func() {
		a.mu.Lock()
		abbruch := a.startAbbruch
		if abbruch {
			a.startAbbruch = false
		}
		a.startCancel = nil
		a.mu.Unlock()
		if abbruch {
			a.starting = false
			a.autoVerbunden = false
			a.warteAufSpiel = a.cfg.AutostartSpiel
			if a.warteAufSpiel {
				a.setzeStatus(companion.StatusGetrennt, a.t("Warte auf den nächsten Spielstart …"))
			} else {
				a.setzeStatus(companion.StatusGetrennt, "Nicht verbunden. Drücke „Start“, wenn du wieder loslegen willst.")
			}
			a.aktualisiereVerbindungsKnopf()
			a.protokolliere(a.t("Start abgebrochen."))
			return
		}
		a.starting = false
		a.autoVerbunden = false
		a.aktualisiereVerbindungsKnopf()
		a.meldeFehler(msg)
	})
}

func (a *app) stoppeBegleiter() {
	if a.stopping {
		return
	}
	a.mu.Lock()
	ctrl := a.ctrl
	client := a.client
	if ctrl == nil && client == nil {
		if a.starting {
			a.startAbbruch = true
			cancel := a.startCancel
			a.mu.Unlock()
			if cancel != nil {
				cancel()
			}
			a.aktualisiereVerbindungsKnopf()
			return
		}
		a.mu.Unlock()
		if a.cfg.AutostartSpiel {
			a.autoVerbunden = false
			a.warteAufSpiel = true
			a.setzeStatus(companion.StatusGetrennt, a.t("Warte auf den nächsten Spielstart …"))
			a.aktualisiereVerbindungsKnopf()
		}
		return
	}
	a.mu.Unlock()
	a.stopping = true
	a.aktualisiereVerbindungsKnopf()
	a.protokolliere(a.t("Begleiter wird gestoppt …"))
	go func() {
		defer startuplog.Recover("actions_windows-go-4", true)
		if ctrl != nil {
			ctrl.Stop()
		}
		if client != nil {
			weich(client.Close())
		}
		a.ui(func() {
			a.mu.Lock()
			if a.ctrl == ctrl {
				a.ctrl = nil
			}
			if a.client == client {
				a.client = nil
			}
			a.mu.Unlock()
			a.stopping = false
			// Letzten Protokollstand behalten, damit nichts verloren geht.
			a.letzteLogs = append([]companion.LogEntry(nil), a.aktSnap.Protokoll...)
			a.hatSnap = false
			a.aktSnap = companion.Snapshot{}
			if frisch, err := config.Load(a.cfgPath); err == nil {
				// Zaehlerstand (z. B. OpenRouter-Anfragen heute) uebernehmen.
				a.cfg.AnfragenHeute = frisch.AnfragenHeute
				a.cfg.AnfragenDatum = frisch.AnfragenDatum
				if strings.TrimSpace(frisch.Modell) != "" && a.cfg.Anbieter == "openrouter" {
					a.cfg.Modell = frisch.Modell
				}
			}
			a.autoVerbunden = false
			if a.warteAufSpiel {
				a.setzeStatus(companion.StatusGetrennt, a.t("Warte auf den nächsten Spielstart …"))
			} else {
				a.setzeStatus(companion.StatusGetrennt, "Nicht verbunden. Drücke „Start“, wenn du wieder loslegen willst.")
			}
			a.aktualisiereProtokoll()
			a.protokolliere(a.t("Begleiter gestoppt."))
			a.aktualisiereVerbindungsKnopf()
			a.aktualisiereAnbieterAnzeige()
		})
	}()
}

// ---------- Schliessen ----------

func (a *app) schliessen() {
	if a.closing {
		return
	}
	startuplog.Log("GUI: Schliessen eingeleitet")
	a.closing = true
	a.beendet.Store(true)
	if !a.loading {
		if _, err := a.sammleConfig(false); err != nil {
			// Beim Schliessen nicht mehr stoeren; Einstellungen bleiben dann unveraendert.
			weich(err)
		}
	}
	close(a.stopTicker)
	a.mu.Lock()
	ctrl := a.ctrl
	client := a.client
	// Laufende Verbindungsaufbauten/Downloads sauber abbrechen, damit Schliessen
	// nicht auf Timeouts warten muss.
	a.startAbbruch = true
	startCancel := a.startCancel
	lokalCancel := a.lokalCancel
	a.mu.Unlock()
	if startCancel != nil {
		startCancel()
	}
	if lokalCancel != nil {
		lokalCancel()
	}
	go func() {
		defer startuplog.Recover("actions_windows-go-5", true)
		if ctrl != nil {
			ctrl.Stop()
		}
		if client != nil {
			weich(client.Close())
		}
		if a.lokalInst != nil {
			a.lokalInst.Stop()
		}
		if a.web != nil {
			a.web.srv.Stop()
		}
		startuplog.Log("GUI: Aufraeumen abgeschlossen")
		a.mw.Synchronize(func() {
			a.allowClose = true
			if a.web != nil {
				a.web.zerstoere()
			}
			if a.trayIcon != nil {
				weich(a.trayIcon.Dispose())
			}
			startuplog.Log("GUI: Schliesse Hauptfenster kontrolliert")
			weich(a.mw.Close())
		})
	}()
}
