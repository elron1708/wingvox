//go:build windows

package main

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"galaxyspar/internal/companion"
	"galaxyspar/internal/config"
	"galaxyspar/internal/game"
	"galaxyspar/internal/hilfe"
	"galaxyspar/internal/lokal"
	"galaxyspar/internal/protokoll"
	"galaxyspar/internal/provider"
	"galaxyspar/internal/spielwache"
	"galaxyspar/internal/startuplog"
	"github.com/lxn/walk"
)

// ---------- Lokale KI: Knoepfe, Status und Modellwechsel ----------

func (a *app) setzeLokalButtons(aktiv bool) {
	for _, b := range []*walk.PushButton{a.lokalBtn, a.lokalBtn2, a.lokalWechselBtn} {
		if b != nil {
			b.SetEnabled(aktiv && !a.busyLokal)
		}
	}
}

func (a *app) aktualisiereLokalStatus() {
	if a.lokalStatusLabel == nil {
		return
	}
	id := ""
	modell := ""
	if a.modellCombo != nil {
		id = a.gewaehlterAnbieter()
		modell = strings.TrimSpace(a.modellCombo.Text())
	}
	istLokal := id == "ollama" && modell != "" && a.cfg.LokalEingerichtet
	a.lokalStatusLabel.SetVisible(istLokal)
	if a.lokalWechselBtn != nil {
		zeigeWechsel := istLokal && modell != "qwen3:8b-q4_K_M" && !a.busyLokal
		a.lokalWechselBtn.SetVisible(zeigeWechsel)
		a.lokalWechselBtn.SetEnabled(zeigeWechsel)
	}
	if istLokal {
		weich(a.lokalStatusLabel.SetText(a.t("Lokale KI ist eingerichtet.")))
		a.merkeText(a.lokalBtn, "Lokale KI ist eingerichtet")
		a.merkeText(a.lokalBtn2, "Lokale KI ist eingerichtet")
	} else {
		a.merkeText(a.lokalBtn, "Lokale KI einrichten (kostenlos, ohne Konto)")
		a.merkeText(a.lokalBtn2, "Lokale KI einrichten (kostenlos, ohne Konto)")
	}
}

// ---------- Automatischer Start bei Spielstart ----------

func (a *app) starteSpielWache() {
	if a.spielWache == nil {
		a.spielWache = spielwache.Neu(lokal.SpielLaeuft)
	}
	a.spielWache.SetzeAktiv(a.cfg.AutostartSpiel)
	if a.cfg.AutostartSpiel && !a.istAktiv() && !a.starting {
		a.warteAufSpiel = true
		a.setzeStatus(companion.StatusGetrennt, a.t("Warte auf Spielstart …"))
	}
}

func (a *app) pruefeSpielWache() {
	if a.spielWache == nil || !a.spielWache.Aktiv() {
		return
	}
	if time.Since(a.letzteWachPruefung) < 5*time.Second {
		return
	}
	a.letzteWachPruefung = time.Now()
	switch a.spielWache.Pruefe() {
	case spielwache.BegleiterStarten:
		if a.istAktiv() || a.starting || a.stopping {
			return
		}
		a.ui(func() {
			if a.beendet.Load() || a.istAktiv() || a.starting || a.stopping {
				return
			}
			a.protokolliere(a.t("Spielstart erkannt. Begleiter wird automatisch verbunden."))
			a.starteBegleiterMit(true)
		})
	case spielwache.BegleiterStoppen:
		a.ui(func() {
			if a.beendet.Load() {
				return
			}
			a.warteAufSpiel = true
			a.autoVerbunden = false
			if a.istAktiv() || a.starting || a.stopping {
				a.protokolliere(a.t("Spielende erkannt. Begleiter wird getrennt."))
				a.stoppeBegleiter()
			} else {
				a.setzeStatus(companion.StatusGetrennt, a.t("Warte auf den nächsten Spielstart …"))
				a.aktualisiereVerbindungsKnopf()
			}
		})
	}
}

// ---------- Protokoll-Datei ----------

func (a *app) protokollPfad() string {
	return protokoll.Pfad(filepath.Dir(a.cfgPath))
}

func (a *app) oeffneProtokollDatei() {
	pfad := a.protokollPfad()
	if a.logDatei != nil {
		weich(a.logDatei.Schreibe(a.t("Protokolldatei geöffnet.")))
	}
	if err := exec.Command("notepad.exe", pfad).Start(); err != nil {
		a.meldeFehler(a.t("Die Protokolldatei konnte nicht geöffnet werden: %s", err.Error()))
	}
}

// ---------- Begleiter testen (Eingabefeld im Hauptfenster) ----------

func (a *app) starteTestChat() {
	if a.testChatLaeuft || a.testChatEdit == nil {
		return
	}
	frage := strings.TrimSpace(a.testChatEdit.Text())
	if frage == "" {
		weich(a.testChatStatus.SetText(a.t("Bitte gib zuerst eine Frage ein.")))
		return
	}
	cfg, err := a.sammleConfig(true)
	if err != nil {
		a.meldeFehler(a.fehlerMitSchritt(err, "Prüfe die Angaben in den Schritten 1 bis 3."))
		return
	}
	a.testChatLaeuft = true
	a.testChatBtn.SetEnabled(false)
	weich(a.testChatStatus.SetText(a.t("Modell antwortet …")))
	weich(a.testChatAntwort.SetText(""))
	a.zaehleTagesAnfrageUI(cfg)
	go func() {
		defer startuplog.Recover("nachtrag_windows-go-1", true)
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		beginn := time.Now()
		antwort, ein, aus, e := a.testChatFrage(ctx, cfg, frage, false)
		dauer := time.Since(beginn)
		a.ui(func() {
			a.testChatLaeuft = false
			a.testChatBtn.SetEnabled(true)
			if e != nil {
				msg := companion.AnbieterFehlerFuer(e, a.sprache).Error()
				msg = provider.Redact(msg, cfg.Schluessel)
				weich(a.testChatAntwort.SetText(""))
				weich(a.testChatStatus.SetText("⚠ " + msg))
				a.protokolliere(a.t("Begleiter-Test fehlgeschlagen: %s"), msg)
				return
			}
			weich(a.testChatAntwort.SetText(antwort))
			status := a.testChatStatusText(cfg, dauer, ein, aus, frage, antwort)
			weich(a.testChatStatus.SetText(status))
			a.protokolliere(a.t("Begleiter-Test erfolgreich: %s"), status)
		})
	}()
}

// testChatSystemAnweisung ist die kurze, feste System-Anweisung fuer den
// Test-Chat: Rolle wie im Spielbetrieb, aber ohne Werkzeuge und ohne Spiel.
func (a *app) testChatSystemAnweisung() string {
	if a.sprache == "en" {
		return "You are a calm, helpful companion for the game GALAXY UNWRITTEN. Answer briefly and plainly in at most two short sentences. No game tools are available here."
	}
	return "Du bist ein ruhiger, hilfsbereiter Begleiter für das Spiel GALAXY UNWRITTEN. Antworte knapp, sachlich und in höchstens zwei kurzen Sätzen. Hier stehen keine Spielwerkzeuge zur Verfügung."
}

// testChatFrage schickt eine einzelne Anfrage an das gewaehlte Modell, ohne
// Spiel, ohne Werkzeuge und mit kurzer fester System-Anweisung.
func (a *app) testChatFrage(ctx context.Context, cfg config.Config, frage string, zaehlen bool) (string, int, int, error) {
	model, err := a.modellBauen(ctx, cfg)
	if err != nil {
		return "", 0, 0, err
	}
	antwort, err := model.Chat(ctx, provider.Request{
		System:    a.testChatSystemAnweisung(),
		Messages:  []provider.Message{{Role: "user", Content: frage}},
		MaxTokens: 400,
	})
	if err != nil {
		return "", 0, 0, err
	}
	text := ""
	if antwort != nil {
		text = strings.TrimSpace(antwort.Text)
	}
	if text == "" {
		text = a.t("(leere Antwort)")
	}
	ein, aus := 0, 0
	if antwort != nil {
		ein = antwort.Usage.InputTokens
		aus = antwort.Usage.OutputTokens
	}
	if ein == 0 && aus == 0 {
		ein = grobeTokens(frage)
		aus = grobeTokens(text)
	}
	if zaehlen && cfg.Anbieter == "openrouter" {
		anzahl := a.zaehleTagesAnfrageDatei(cfg)
		modell := cfg.Modell
		a.ui(func() { a.uebernehmeAnfrageStand(anzahl, modell) })
	}
	return text, ein, aus, nil
}

func (a *app) testChatStatusText(cfg config.Config, dauer time.Duration, ein, aus int, frage, antwort string) string {
	if cfg.Anbieter == "ollama" {
		return a.t("Antwort in %.1f s · lokal, keine Kosten", dauer.Seconds())
	}
	if ein == 0 && aus == 0 {
		ein = grobeTokens(frage)
		aus = grobeTokens(antwort)
	}
	gesamt := ein + aus
	return a.t("Antwort in %.1f s · ca. %d Tokens · grob geschätzt ca. %.4f $ · Modell: %s",
		dauer.Seconds(), gesamt, kostenSchaetzung(cfg.Anbieter, ein, aus), cfg.Modell)
}

func kostenSchaetzung(anbieter string, ein, aus int) float64 {
	var inProMio, outProMio float64
	switch anbieter {
	case "openrouter", "groq", "cerebras", "ollama":
		return 0
	case "deepseek", "openai", "anthropic":
		inProMio, outProMio = 0.10, 0.50
	case "mistral":
		inProMio, outProMio = 0.15, 0.60
	case "xai":
		inProMio, outProMio = 1.25, 2.50
	case "gemini":
		inProMio, outProMio = 0.10, 0.40
	default:
		inProMio, outProMio = 0.50, 1.50
	}
	return float64(ein)/1e6*inProMio + float64(aus)/1e6*outProMio
}

func grobeTokens(text string) int {
	n := len([]rune(strings.TrimSpace(text)))
	if n == 0 {
		return 0
	}
	return (n + 3) / 4
}

// zaehleTagesAnfrageDatei erhoeht den Tageszaehler (OpenRouter) in config.json.
// Der Aufruf darf aus einem Hintergrund-Thread kommen; die Oberflaeche wird
// getrennt ueber uebernehmeAnfrageStand aktualisiert.
func (a *app) zaehleTagesAnfrageDatei(cfg config.Config) int {
	if cfg.Anbieter != "openrouter" {
		return 0
	}
	cur, err := config.Load(a.cfgPath)
	if err != nil {
		cur = cfg
	}
	heute := time.Now().Format("2006-01-02")
	if cur.AnfragenDatum != heute {
		cur.AnfragenDatum = heute
		cur.AnfragenHeute = 0
	}
	cur.AnfragenHeute++
	if config.Save(a.cfgPath, cur) != nil {
		return 0
	}
	return cur.AnfragenHeute
}

func (a *app) uebernehmeAnfrageStand(anzahl int, modell string) {
	if anzahl <= 0 {
		return
	}
	a.cfg.AnfragenDatum = time.Now().Format("2006-01-02")
	a.cfg.AnfragenHeute = anzahl
	a.aktSnap.AnfragenHeute = anzahl
	if p, ok := provider.Preset("openrouter"); ok {
		a.aktualisiereQuota(anzahl, p.TagesGrenze, modell)
	}
}

// zaehleTagesAnfrageUI zaehlt im UI-Thread vor dem Start der Testanfrage.
func (a *app) zaehleTagesAnfrageUI(cfg config.Config) {
	anzahl := a.zaehleTagesAnfrageDatei(cfg)
	a.uebernehmeAnfrageStand(anzahl, cfg.Modell)
}

// ---------- Erste Hilfe ("Geht nicht? Hier prüfen") ----------

func (a *app) lokalModellBereit(ctx context.Context, cfg config.Config) error {
	if !a.lokalInst.Erreichbar(ctx) {
		return fmt.Errorf(a.t("Die lokale Ollama-Instanz läuft gerade nicht."))
	}
	modelle, err := a.lokalInst.Modelle(ctx)
	if err != nil {
		return fmt.Errorf(a.t("Die lokale Ollama-Instanz antwortet nicht auf die Modellliste."))
	}
	modell := strings.TrimSpace(cfg.Modell)
	if modell == "" {
		modell = lokal.StandardModell().ID
	}
	for _, m := range modelle {
		if m == modell {
			return nil
		}
	}
	return fmt.Errorf(a.t("Das lokale Modell %s ist noch nicht eingerichtet.", modell))
}

func (a *app) baueHilfePruefung(cfg config.Config, cfgErr error) hilfe.Pruefung {
	lokalModus := cfgErr == nil && cfg.Anbieter == "ollama"
	var miniGelaufen bool
	var miniErr error
	miniTest := func(ctx context.Context) error {
		if miniGelaufen {
			return miniErr
		}
		miniGelaufen = true
		if cfgErr != nil {
			miniErr = cfgErr
			return miniErr
		}
		_, _, _, err := a.testChatFrage(ctx, cfg, "Antworte nur mit OK.", true)
		if err != nil {
			miniErr = fmt.Errorf("%s", provider.Redact(companion.AnbieterFehlerFuer(err, a.sprache).Error(), cfg.Schluessel))
		} else {
			miniErr = nil
		}
		return miniErr
	}
	verbindung := func(ctx context.Context) error {
		if a.istAktiv() {
			return nil
		}
		if cfgErr != nil {
			return cfgErr
		}
		client, _, err := a.spielVerbinden(ctx, cfg.BegleiterName)
		if err != nil {
			return err
		}
		weich(client.Close())
		return nil
	}
	return hilfe.Pruefung{
		T:           func(text string) string { return a.t(text) },
		LokalModus:  lokalModus,
		SpielFinden: game.FindGameDir,
		SchluesselTest: func(ctx context.Context) error {
			if lokalModus {
				return nil
			}
			return miniTest(ctx)
		},
		ModellTest: func(ctx context.Context) error {
			if lokalModus {
				return a.lokalModellBereit(ctx, cfg)
			}
			return miniTest(ctx)
		},
		LokalPruefen: func(ctx context.Context) error {
			if !a.lokalInst.Erreichbar(ctx) {
				return fmt.Errorf(a.t("Die lokale Ollama-Instanz läuft gerade nicht."))
			}
			return nil
		},
		LokalNeuStarten: func(ctx context.Context) error {
			a.lokalInst.Stop()
			if _, _, err := a.lokalInst.StartetOderPrueft(ctx); err != nil {
				return err
			}
			if !a.lokalInst.Erreichbar(ctx) {
				return fmt.Errorf(a.t("Die lokale Ollama-Instanz antwortet nach dem Neustart nicht."))
			}
			a.ui(func() { a.protokolliere(a.t("Ollama-Instanz neu gestartet.")) })
			return nil
		},
		VerbindungTest: verbindung,
	}
}

func (a *app) zeigeErsteHilfe() {
	dlg, err := walk.NewDialog(a.mw)
	if err != nil {
		a.meldeFehler(err.Error())
		return
	}
	defer dlg.Dispose()
	weich(dlg.SetTitle(AppName + " – " + a.t("Geht nicht? Hier prüfen")))
	weich(dlg.SetSize(walk.Size{Width: 760, Height: 470}))
	weich(dlg.SetMinMaxSize(walk.Size{Width: 620, Height: 400}, walk.Size{}))
	lay := walk.NewVBoxLayout()
	weich(lay.SetMargins(walk.Margins{HNear: 16, VNear: 14, HFar: 16, VFar: 14}))
	weich(lay.SetSpacing(10))
	weich(dlg.SetLayout(lay))

	a.mustLabel(dlg, "Geht nicht? Hier prüfen", a.schriftAbschnitt, farbeOrange)
	te, err := walk.NewTextEdit(dlg)
	if err != nil {
		return
	}
	weich(te.SetReadOnly(true))
	te.SetFont(a.schriftNormal)
	weich(te.SetMinMaxSize(walk.Size{Width: 0, Height: 220}, walk.Size{}))
	ergebnisLabel := pruefeWert(walk.NewTextLabel(dlg))
	ergebnisLabel.SetFont(a.schriftGross)
	ergebnisLabel.SetTextColor(farbeText)

	fuss := pruefeWert(walk.NewComposite(dlg))
	fLay := walk.NewHBoxLayout()
	weich(fLay.SetMargins(walk.Margins{}))
	weich(fLay.SetSpacing(10))
	weich(fuss.SetLayout(fLay))
	pruefBtn := pruefeWert(walk.NewPushButton(fuss))
	pruefBtn.SetFont(a.schriftButton)
	a.merkeText(pruefBtn, "Erneut prüfen")
	schliessenBtn := pruefeWert(walk.NewPushButton(fuss))
	schliessenBtn.SetFont(a.schriftButton)
	a.merkeText(schliessenBtn, "Schließen")
	laufend := false
	schliessenBtn.Clicked().Attach(func() {
		if laufend {
			return
		}
		dlg.Accept()
	})

	lines := make([]string, 5)
	run := func() {
		if laufend {
			return
		}
		laufend = true
		pruefBtn.SetEnabled(false)
		for i := range lines {
			lines[i] = ""
		}
		weich(te.SetText(a.t("Prüfung läuft …")))
		weich(ergebnisLabel.SetText(""))
		cfg, cfgErr := a.sammleConfig(true)
		pruefung := a.baueHilfePruefung(cfg, cfgErr)
		go func() {
			defer startuplog.Recover("nachtrag_windows-go-2", true)
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			e := hilfe.FuehreAus(ctx, pruefung, func(i int, s hilfe.Schritt) {
				dlg.Synchronize(func() {
					if i >= 0 && i < len(lines) {
						lines[i] = s.Zeile()
						weich(te.SetText(strings.Join(lines, "\r\n")))
					}
				})
			})
			dlg.Synchronize(func() {
				laufend = false
				pruefBtn.SetEnabled(true)
				if e.AllesBereit {
					weich(ergebnisLabel.SetText("✓ " + a.t("Alles bereit.")))
					ergebnisLabel.SetTextColor(farbeText)
					a.protokolliere(a.t("Erste-Hilfe-Prüfung: Alles bereit."))
				} else {
					weich(ergebnisLabel.SetText("⚠ " + a.t("Es fehlt noch: %s", e.FehlenderSchritt)))
					ergebnisLabel.SetTextColor(farbeOrange)
					a.protokolliere(a.t("Erste-Hilfe-Prüfung: Es fehlt noch: %s"), e.FehlenderSchritt)
				}
			})
		}()
	}
	pruefBtn.Clicked().Attach(run)
	dlg.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		if laufend {
			*canceled = true
		}
	})
	run()
	dlg.Run()
}
