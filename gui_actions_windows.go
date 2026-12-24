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
	"galaxyspar/internal/lokal"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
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
	cfg.BildschirmAnsehen = a.cfg.BildschirmAnsehen
	cfg.EinfuehrungZu = a.cfg.EinfuehrungZu
	if a.grakaCombo.CurrentIndex() == 1 {
		cfg.GrakaSchonen = "leise"
	} else {
		cfg.GrakaSchonen = "ausgewogen"
	}
	cfg.SpielOrdner = strings.TrimSpace(a.spielOrdnerEdit.Text())
	if cfg.SpielOrdner != "" {
		_ = os.Setenv(game.EnvGameDir, cfg.SpielOrdner)
	}

	// Warte-Sekunden
	wtxt := strings.TrimSpace(a.warteEdit.Text())
	if wtxt == "" {
		if cfg.WarteSekunden <= 0 {
			cfg.WarteSekunden = config.StandardWarteSekunden
		}
	} else if n, e := strconv.Atoi(wtxt); e != nil || n < 1 || n > 3600 {
		if strict {
			return cfg, fmt.Errorf("Die Warte-Sekunden müssen eine ganze Zahl von 1 bis 3600 sein. Was du jetzt tust: Trage unter „Mehr Einstellungen“ eine Zahl zwischen 1 und 3600 ein, zum Beispiel 300.")
		}
		if cfg.WarteSekunden <= 0 {
			cfg.WarteSekunden = config.StandardWarteSekunden
		}
	} else {
		cfg.WarteSekunden = n
	}

	// Anbieter, Schluessel, Modell
	cfg.Modell = strings.TrimSpace(a.modellCombo.Text())
	key := strings.TrimSpace(a.keyEdit.Text())
	switch id {
	case "ollama":
		cfg.Schluessel = ""
		if cfg.Modell == "" {
			gb, bekannt := lokal.GrafikspeicherGB()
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
			return cfg, fmt.Errorf("Es fehlt noch der Name deines Begleiters. Was du jetzt tust: Trage in Schritt 3 den Namen ein, den dein Begleiter im Spiel unter „AI companions“ hat.")
		}
		switch id {
		case "custom":
			if cfg.BasisURL == "" {
				return cfg, fmt.Errorf("Es fehlt die Basis-URL für deinen eigenen Endpunkt. Was du jetzt tust: Öffne „Mehr Einstellungen“ und trage bei „Basis-URL“ die Adresse deines Anbieters ein (beginnt mit https://).")
			}
			if cfg.Modell == "" {
				return cfg, fmt.Errorf("Es fehlt der Modellname für deinen eigenen Endpunkt. Was du jetzt tust: Öffne „Mehr Einstellungen“ und trage bei „Modell“ den Namen ein, den dein Anbieter verlangt.")
			}
		case "ollama":
			// kein Schluessel noetig
		default:
			if cfg.Schluessel == "" {
				p, _ := provider.Preset(id)
				return cfg, fmt.Errorf("Es fehlt noch dein Schlüssel für %s. Was du jetzt tust: Trage ihn in Schritt 2 ein. Falls du noch kein Konto hast, drücke auf „Ich habe noch kein Konto“ – dort steht die Anleitung mit Link (%s).", p.Name, p.KontoLink)
			}
		}
	}

	if err := config.Save(a.cfgPath, cfg); err != nil {
		if strict {
			return cfg, fmt.Errorf("Die Einstellungen konnten nicht in config.json gespeichert werden (%v). Was du jetzt tust: Prüfe, ob der Ordner %s beschreibbar ist, und versuche es noch einmal.", err, a.cfgPath)
		}
		return cfg, fmt.Errorf("Die Einstellungen konnten nicht gespeichert werden (%v). Was du jetzt tust: Prüfe, ob der Ordner %s beschreibbar ist.", err, a.cfgPath)
	}
	a.cfg = cfg
	return cfg, nil
}

func (a *app) speichereStill() {
	if a.loading {
		return
	}
	if _, err := a.sammleConfig(false); err != nil {
		a.protokolliere("%s", err.Error())
	}
	a.aktualisiereAnbieterAnzeige()
}

// ---------- Modellliste / Anbieter ----------

func (a *app) aktualisiereModellVorschlaege(id string, initial bool) {
	aktuell := strings.TrimSpace(a.modellCombo.Text())
	if initial {
		if c := strings.TrimSpace(a.cfg.Modell); c != "" {
			aktuell = c
		}
	}
	var items []string
	enthaelt := func(list []string, s string) bool {
		for _, v := range list {
			if v == s {
				return true
			}
		}
		return false
	}
	hinweis := ""
	switch id {
	case "ollama":
		for _, m := range lokal.Katalog {
			items = append(items, m.ID)
		}
		gb, bekannt := lokal.GrafikspeicherGB()
		emp := lokal.EmpfehlungFuer(gb, bekannt)
		if aktuell == "" || !enthaelt(items, aktuell) {
			aktuell = emp.Modell.ID
		}
		hinweis = fmt.Sprintf("Empfohlen für deinen PC: %s (%s). Die Modelle sind fest im Lokal-Modus hinterlegt.", emp.Modell.Anzeige, emp.Modell.GroesseText)
	case "custom":
		if aktuell != "" {
			items = append(items, aktuell)
		}
		hinweis = "Basis-URL, Schlüssel und Modell für deinen eigenen Endpunkt trägst du hier unten ein."
		if strings.TrimSpace(a.customModell.Text()) == "" && aktuell != "" {
			a.customModell.SetText(aktuell)
		}
	default:
		p, _ := provider.Preset(id)
		if p.StandardModell != "" {
			items = append(items, p.StandardModell)
		}
		for _, m := range p.Alternativen {
			if !enthaelt(items, m) {
				items = append(items, m)
			}
		}
		if aktuell != "" && !enthaelt(items, aktuell) {
			items = append(items, aktuell)
		}
		if p.StandardModell == "" {
			hinweis = "Leer lassen = automatisch: Das Programm wählt ein kostenloses Modell und merkt sich das aktive Modell."
		} else {
			hinweis = "Leer lassen = automatisch (" + p.StandardModell + "). Du kannst auch ein anderes Modell aus der Liste wählen oder eintippen."
		}
	}
	if len(items) > 0 {
		_ = a.modellCombo.SetModel(items)
	} else {
		_ = a.modellCombo.SetModel([]string{})
	}
	_ = a.modellCombo.SetText(aktuell)
	a.modellHinweis.SetText(hinweis)
}

// zeigeInfo zeigt die fuenf Verantwortungs-Saetze wortgleich zum README.
func (a *app) zeigeInfo() {
	text := AppName + "\n" + AppUntertitel + "\n\n" + strings.Join(VerantwortungsSaetze, "\n\n") +
		"\n\nLizenz: GNU GPLv3 (freie/Open-Source-Software; wer Wingvox verändert und weitergibt, muss den Code offen und unter GPLv3 lassen; vollständiger Text in LICENSE)."
	walk.MsgBox(a.mw, AppName+" – Info", text, walk.MsgBoxIconInformation)
}

func (a *app) zeigeKontoHilfe() {
	id := a.gewaehlterAnbieter()
	if id == "ollama" {
		a.anleitungLabel.SetText("Für den Lokal-Modus brauchst du kein Konto und keinen Schlüssel. Klicke in Schritt 1 auf „Lokal einrichten“.")
		return
	}
	p, ok := provider.Preset(id)
	if !ok || id == "custom" {
		a.anleitungLabel.SetText("Für einen eigenen Endpunkt brauchst du kein Konto bei uns. Frage bei deinem Anbieter nach Schlüssel, Basis-URL und Modellname.")
		return
	}
	text := strings.TrimSpace(p.KontoHinweis)
	if link := strings.TrimSpace(p.KontoLink); link != "" {
		if text != "" {
			text += "\n"
		}
		text += "Offizieller Link: " + link + " (wird im Browser geöffnet)"
	}
	if text == "" {
		text = "Eine Anleitung ist für diesen Anbieter leider nicht hinterlegt. Was du jetzt tust: Frage beim Anbieter nach einem API-Schlüssel oder wähle oben OpenRouter oder Google Gemini."
	}
	a.anleitungLabel.SetText(text)
	a.protokolliere("Kurzanleitung für %s angezeigt.", p.Name)
	if link := strings.TrimSpace(p.KontoLink); link != "" {
		oeffneLink(link)
	}
}

func oeffneLink(url string) {
	if strings.TrimSpace(url) == "" {
		return
	}
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func (a *app) waehleSpielordner() {
	dlg := new(walk.FileDialog)
	dlg.Title = "Spielordner von Galaxy Unwritten wählen"
	dlg.InitialDirPath = strings.TrimSpace(a.spielOrdnerEdit.Text())
	if dlg.InitialDirPath == "" {
		dlg.InitialDirPath = strings.TrimSpace(os.Getenv(game.EnvGameDir))
	}
	accepted, err := dlg.ShowBrowseFolder(a.mw)
	if err != nil {
		a.protokolliere("Der Ordner-Dialog konnte nicht geöffnet werden (%v). Was du jetzt tust: Versuche es noch einmal oder starte das Programm neu.", err)
		return
	}
	if !accepted || strings.TrimSpace(dlg.FilePath) == "" {
		return
	}
	pfad := strings.TrimSpace(dlg.FilePath)
	a.spielOrdnerEdit.SetText(pfad)
	_ = os.Setenv(game.EnvGameDir, pfad)
	a.cfg.SpielOrdner = pfad
	if _, e := a.sammleConfig(false); e != nil {
		a.protokolliere("%s", e.Error())
		return
	}
	a.protokolliere("Spielordner gesetzt: %s. Der Ordner wird ab jetzt für die Erkennung benutzt.", pfad)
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
	a.testStatusLabel.SetText(text)
}

func (a *app) meldeFehler(text string) {
	a.protokolliere("%s", text)
	a.zeigeTestStatus("⚠ " + text)
	a.statusDetail.SetText(text)
}

// ---------- Lokal einrichten ----------

func (a *app) starteLokalEinrichtung() {
	if a.busyLokal {
		return
	}
	if a.istAktiv() || a.starting {
		a.meldeFehler("Der Begleiter läuft gerade. Was du jetzt tust: Drücke zuerst auf „Stopp“ und richte dann lokal ein.")
		return
	}
	if _, err := a.sammleConfig(false); err != nil {
		a.meldeFehler(fehlerMitSchritt(err, "Prüfe deine Eingaben und versuche es noch einmal."))
		return
	}
	gb, bekannt := lokal.GrafikspeicherGB()
	emp := lokal.EmpfehlungFuer(gb, bekannt)
	a.busyLokal = true
	a.lokalBtn.SetEnabled(false)
	a.aktualisiereVerbindungsKnopf()
	a.lokalFortschritt.SetValue(0)
	a.lokalFortschritt.SetVisible(true)
	a.protokolliere("Lokal einrichten gestartet: %s, ca. %s. Das kann je nach Internet etwas dauern.", emp.Modell.Anzeige, emp.Modell.GroesseText)

	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.lokalCancel = cancel
	a.mu.Unlock()
	go func() {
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
				text = fmt.Sprintf("Lokales Modell wird vorbereitet … %d %%", pct)
			}
			block := pct / 5
			if text == letzterText && block == letzterBlock && time.Since(letzteZeit) < 3*time.Second {
				return
			}
			letzterText, letzterBlock, letzteZeit = text, block, time.Now()
			a.ui(func() {
				a.lokalFortschritt.SetValue(pct)
				a.protokolliere("%s", text)
			})
		}
		einr := &lokal.Einrichter{}
		neu, err := lokal.Einrichten(ctx, einr, a.cfgPath, emp.Modell.ID, fortschritt)
		a.ui(func() {
			a.mu.Lock()
			a.lokalCancel = nil
			a.mu.Unlock()
			a.busyLokal = false
			a.aktualisiereVerbindungsKnopf()
			if err != nil {
				a.lokalFortschritt.SetValue(0)
				msg := fehlerMitSchritt(err, "Prüfe deine Internetverbindung, schließe das Spiel (falls es läuft) und drücke erneut auf „Lokal einrichten“.")
				a.meldeFehler(msg)
				return
			}
			a.lokalFortschritt.SetValue(100)
			a.ladeWerteNachLokal(neu)
			a.protokolliere("Lokal einrichten fertig: %s ist geladen und bereit. Du kannst jetzt „Verbindung testen“ drücken.", neu.Modell)
			a.zeigeTestStatus("Lokales Modell ist eingerichtet. Drücke jetzt auf „Verbindung testen“.")
		})
	}()
}

func (a *app) ladeWerteNachLokal(neu config.Config) {
	a.loading = true
	a.cfg = neu
	if a.cfg.Anbieter == "" {
		a.cfg.Anbieter = "ollama"
	}
	for i, id := range a.anbieterIDs {
		if id == a.cfg.Anbieter {
			_ = a.anbieterCombo.SetCurrentIndex(i)
			break
		}
	}
	if neu.Schluessel == "" {
		a.keyEdit.SetText("")
		a.customKey.SetText("")
	}
	if neu.Modell != "" {
		_ = a.modellCombo.SetText(neu.Modell)
	}
	if neu.GrakaSchonen == "leise" {
		_ = a.grakaCombo.SetCurrentIndex(1)
	} else {
		_ = a.grakaCombo.SetCurrentIndex(0)
	}
	a.loading = false
	a.wendeAnbieterAn(false)
	a.aktualisiereAnbieterAnzeige()
	// Die uebrigen Eingaben (Name, Wartezeit, Schalter) mit dem neuen Stand sichern.
	a.speichereStill()
}

// ---------- Anbieter- und Spielpruefung ----------

func (a *app) modellBauen(ctx context.Context, cfg config.Config) (provider.ChatModel, error) {
	if cfg.Anbieter == "ollama" {
		inst := a.lokalInst
		if _, _, err := inst.StartetOderPrueft(ctx); err != nil {
			return nil, err
		}
		modelle, err := inst.Modelle(ctx)
		if err != nil {
			return nil, fmt.Errorf("Die lokale Ollama-Instanz antwortet gerade nicht. Was du jetzt tust: Prüfe im Task-Manager, ob das Programm noch läuft, starte es notfalls neu und drücke „Verbindung testen“.")
		}
		modell := strings.TrimSpace(cfg.Modell)
		if modell == "" {
			modell = lokal.StandardModell().ID
		}
		gefunden := false
		for _, m := range modelle {
			if m == modell {
				gefunden = true
				break
			}
		}
		if !gefunden {
			return nil, fmt.Errorf("Das lokale Modell %s ist auf diesem PC noch nicht eingerichtet. Was du jetzt tust: Klicke in Schritt 1 auf „Lokal einrichten“ und warte, bis der Fortschrittsbalken fertig ist.", modell)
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
		return nil, fmt.Errorf("%s", msg)
	}
	return m, nil
}

func (a *app) anbieterTesten(ctx context.Context, cfg config.Config) (string, error) {
	if cfg.Anbieter == "ollama" {
		inst := a.lokalInst
		if _, _, err := inst.StartetOderPrueft(ctx); err != nil {
			return "", err
		}
		modelle, err := inst.Modelle(ctx)
		if err != nil {
			return "", fmt.Errorf("Die lokale Ollama-Instanz antwortet gerade nicht. Was du jetzt tust: Klicke auf „Lokal einrichten“ oder starte das Programm neu.")
		}
		modell := strings.TrimSpace(cfg.Modell)
		if modell == "" {
			modell = lokal.StandardModell().ID
		}
		gefunden := false
		for _, m := range modelle {
			if m == modell {
				gefunden = true
				break
			}
		}
		if !gefunden {
			return "", fmt.Errorf("Das lokale Modell %s fehlt noch. Was du jetzt tust: Klicke in Schritt 1 auf „Lokal einrichten“ und warte, bis es fertig ist.", modell)
		}
		if err := inst.ChatTest(ctx, modell, cfg.GrakaSchonen == "leise"); err != nil {
			return "", fmt.Errorf("%s", fehlerMitSchritt(err, "Klicke auf „Lokal einrichten“ oder wähle ein kleineres Modell."))
		}
		return "lokal, Modell " + modell, nil
	}
	m, err := a.modellBauen(ctx, cfg)
	if err != nil {
		return "", err
	}
	antwort, err := m.Chat(ctx, provider.Request{
		Messages:  []provider.Message{{Role: "user", Content: "Antworte nur mit dem Wort OK."}},
		MaxTokens: 8,
	})
	if err != nil {
		msg := provider.Redact(err.Error(), cfg.Schluessel)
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
		modell = "automatisch"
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
		return nil, nil, fmt.Errorf("%s", fehlerMitSchritt(err, "Klicke unter „Mehr Einstellungen“ auf „Spielordner wählen“ und wähle den richtigen Ordner."))
	}
	launch = launch.Resolve(begleiter)
	client, err := mcp.Start(ctx, mcp.Config{Command: launch.Command, Args: launch.Args, Dir: launch.Dir, Env: launch.Env})
	if err != nil {
		return nil, nil, fmt.Errorf("Der MCP-Server des Spiels konnte nicht gestartet werden. Was du jetzt tust: Prüfe den Spielordner unter „Mehr Einstellungen“ und ob das Spiel vollständig installiert ist.")
	}
	if _, err := client.Initialize(ctx); err != nil {
		client.Close()
		return nil, nil, fmt.Errorf("Der MCP-Server des Spiels hat sich nicht gemeldet. Was du jetzt tust: Prüfe, ob das Spiel vollständig installiert ist, und wähle notfalls den Spielordner neu.")
	}
	tools, err := client.ListTools(ctx)
	if err != nil {
		client.Close()
		return nil, nil, fmt.Errorf("Die Werkzeugliste des Spiels konnte nicht gelesen werden. Was du jetzt tust: Prüfe den Spielordner und versuche es noch einmal.")
	}
	return client, tools, nil
}

// ---------- Verbindung testen ----------

func (a *app) starteVerbindungstest() {
	if a.testLaeuft {
		return
	}
	if a.busyLokal {
		a.zeigeTestStatus("Die lokale Einrichtung läuft noch. Was du jetzt tust: Warte, bis der Fortschrittsbalken fertig ist, und teste dann erneut.")
		a.protokolliere("Verbindungstest verschoben: Die lokale Einrichtung läuft noch. Was du jetzt tust: Warte, bis der Fortschrittsbalken fertig ist.")
		return
	}
	if a.starting || a.stopping {
		return
	}
	cfg, err := a.sammleConfig(true)
	if err != nil {
		a.meldeFehler(fehlerMitSchritt(err, "Prüfe deine Eingaben in den Schritten 1 bis 3."))
		return
	}
	a.testLaeuft = true
	a.testBtn.SetEnabled(false)
	a.testBtn.SetText("Teste …")
	a.zeigeTestStatus("Prüfe Anbieter und Spiel … bitte warten.")
	a.protokolliere("Verbindungstest gestartet. Prüfe Anbieter und Spiel.")
	go func() {
		anbieterCtx, anbieterAbbrechen := context.WithTimeout(context.Background(), 120*time.Second)
		modell, anbieterErr := a.anbieterTesten(anbieterCtx, cfg)
		anbieterAbbrechen()
		spielCtx, spielAbbrechen := context.WithTimeout(context.Background(), 45*time.Second)
		client, tools, spielErr := a.spielVerbinden(spielCtx, cfg.BegleiterName)
		spielAbbrechen()
		if spielErr == nil && client != nil {
			client.Close()
		}
		a.ui(func() {
			a.testLaeuft = false
			a.testBtn.SetEnabled(true)
			a.testBtn.SetText("Verbindung testen")
			switch {
			case anbieterErr == nil && spielErr == nil:
				msg := fmt.Sprintf("Alles bereit - du kannst starten. Anbieter: in Ordnung (%s). Spiel: gefunden, %d Werkzeuge.", modell, len(tools))
				a.zeigeTestStatus(msg)
				a.protokolliere("%s", msg)
			case anbieterErr != nil && spielErr == nil:
				msg := "Anbieter: " + fehlerMitSchritt(anbieterErr, "Prüfe Schlüssel und Anbieter in Schritt 1 und 2.") +
					"\nSpiel: in Ordnung, " + strconv.Itoa(len(tools)) + " Werkzeuge."
				a.zeigeTestStatus("⚠ " + msg)
				a.protokolliere("Test nicht bestanden. %s", msg)
			case anbieterErr == nil && spielErr != nil:
				msg := "Anbieter: in Ordnung (" + modell + ").\nSpiel: " + fehlerMitSchritt(spielErr, "Prüfe den Spielordner und ob das Spiel installiert ist.")
				a.zeigeTestStatus("⚠ " + msg)
				a.protokolliere("Test nicht bestanden. %s", msg)
			default:
				msg := "Noch nicht bereit:\n• Anbieter: " + fehlerMitSchritt(anbieterErr, "Prüfe Schlüssel und Anbieter in Schritt 1 und 2.") +
					"\n• Spiel: " + fehlerMitSchritt(spielErr, "Prüfe den Spielordner und ob das Spiel installiert ist.") +
					"\nWas du jetzt tust: Löse zuerst den Anbieter-Hinweis, danach den Spiel-Hinweis, und drücke dann erneut auf „Verbindung testen“."
				a.zeigeTestStatus("⚠ " + msg)
				a.protokolliere("Test nicht bestanden. %s", msg)
			}
		})
	}()
}

// ---------- Start / Stopp ----------

func (a *app) starteBegleiter() {
	if a.starting || a.stopping || a.istAktiv() {
		return
	}
	if a.busyLokal {
		a.meldeFehler("Die lokale Einrichtung läuft noch. Was du jetzt tust: Warte, bis sie fertig ist, und drücke dann auf „Jetzt starten“.")
		return
	}
	cfg, err := a.sammleConfig(true)
	if err != nil {
		a.meldeFehler(fehlerMitSchritt(err, "Prüfe die Angaben in den Schritten 1 bis 3."))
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
	a.protokolliere("Begleiter wird gestartet. Anbieter und Spiel werden verbunden.")
	go func() {
		defer cancel()
		model, err := a.modellBauen(ctx, cfg)
		if err != nil {
			a.startFehlgeschlagen(err)
			return
		}
		client, _, err := a.spielVerbinden(ctx, cfg.BegleiterName)
		if err != nil {
			a.startFehlgeschlagen(err)
			return
		}
		ctrl, err := companion.New(cfg, client, model)
		if err != nil {
			client.Close()
			a.startFehlgeschlagen(err)
			return
		}
		// Zuweisung und Start atomar mit dem Abbruch-Flag: ein Stopp waehrend
		// des Verbindungsaufbaus kann so nie ins Leere laufen.
		a.mu.Lock()
		if a.startAbbruch {
			a.mu.Unlock()
			client.Close()
			a.startAbgebrochen()
			return
		}
		ctrl.SetzeKonfigurationspfad(a.cfgPath)
		if err := ctrl.Start(context.Background()); err != nil {
			a.mu.Unlock()
			client.Close()
			a.ui(func() {
				a.mu.Lock()
				a.startCancel = nil
				a.mu.Unlock()
				a.starting = false
				a.aktualisiereVerbindungsKnopf()
				a.meldeFehler(fehlerMitSchritt(err, "Prüfe deine Angaben und drücke erneut auf „Jetzt starten“."))
			})
			return
		}
		a.ctrl = ctrl
		a.client = client
		a.startCancel = nil
		a.mu.Unlock()
		a.ui(func() {
			a.starting = false
			a.aktualisiereVerbindungsKnopf()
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
		a.setzeStatus(companion.StatusGetrennt, "Nicht verbunden. Drücke „Start“, wenn du wieder loslegen willst.")
		a.aktualisiereVerbindungsKnopf()
		a.protokolliere("Start abgebrochen.")
	})
}

func (a *app) startFehlgeschlagen(err error) {
	msg := fehlerMitSchritt(err, "Prüfe Anbieter, Schlüssel und Spielordner und versuche es noch einmal.")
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
			a.setzeStatus(companion.StatusGetrennt, "Nicht verbunden. Drücke „Start“, wenn du wieder loslegen willst.")
			a.aktualisiereVerbindungsKnopf()
			a.protokolliere("Start abgebrochen.")
			return
		}
		a.starting = false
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
		return
	}
	a.mu.Unlock()
	a.stopping = true
	a.aktualisiereVerbindungsKnopf()
	a.protokolliere("Begleiter wird gestoppt …")
	go func() {
		if ctrl != nil {
			ctrl.Stop()
		}
		if client != nil {
			client.Close()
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
			a.setzeStatus(companion.StatusGetrennt, "Nicht verbunden. Drücke „Start“, wenn du wieder loslegen willst.")
			a.aktualisiereProtokoll()
			a.protokolliere("Begleiter gestoppt.")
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
	a.closing = true
	a.beendet.Store(true)
	if !a.loading {
		if _, err := a.sammleConfig(false); err != nil {
			// Beim Schliessen nicht mehr stoeren; Einstellungen bleiben dann unveraendert.
			_ = err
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
		if ctrl != nil {
			ctrl.Stop()
		}
		if client != nil {
			client.Close()
		}
		if a.lokalInst != nil {
			a.lokalInst.Stop()
		}
		a.mw.Synchronize(func() {
			a.allowClose = true
			_ = a.mw.Close()
		})
	}()
}
