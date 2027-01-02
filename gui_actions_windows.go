//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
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
	"galaxyspar/internal/winproc"
)

// ---------- Einstellungen pruefen und speichern ----------

// sichere bringt a.cfg in Ordnung und schreibt sie auf die Platte.
func (a *app) sichere() error {
	cfg := a.cfg
	cfg.Normalize()
	if _, ok := provider.Preset(cfg.Anbieter); !ok {
		startuplog.Errorf("GUI: Unbekannter KI-Dienst %q in den Einstellungen", cfg.Anbieter)
		cfg.Anbieter, cfg.Modell, cfg.Schluessel = "openrouter", "", cfg.SchluesselAblage["openrouter"]
	}
	if cfg.Anbieter == "ollama" {
		cfg.Schluessel = ""
		// Modelle aus alten Versionen, die es nicht mehr gibt, weichen der Empfehlung.
		_, bekannt := lokal.ModellNachID(cfg.Modell)
		if cfg.Modell == "" || !bekannt && a.grakaIstFertig() && !a.lokalModellInstalliert(cfg.Modell) {
			cfg.Modell = lokal.EmpfehlungFuer(a.grakaDaten()).Modell.ID
		}
	}
	provider.SetzeLokalenKontext(cfg.LokalerKontext)
	if cfg.SpielOrdner != "" {
		weich(os.Setenv(game.EnvGameDir, cfg.SpielOrdner))
	}
	if err := config.Save(a.cfgPath, cfg); err != nil {
		return fmt.Errorf(a.t("Die Einstellungen konnten nicht gespeichert werden (%v). Was du jetzt tust: Prüfe, ob der Ordner %s beschreibbar ist."), err, a.cfgPath)
	}
	if stand, err := config.Load(a.cfgPath); err == nil {
		cfg.AnfragenDatum, cfg.AnfragenHeute, cfg.AnfragenJe = stand.AnfragenDatum, stand.AnfragenHeute, stand.AnfragenJe
	}
	a.cfg = cfg
	return nil
}

func (a *app) speichereStill() {
	if err := a.sichere(); err != nil {
		a.protokolliere("%s", err.Error())
	}
}

// startbereit sichert die Einstellungen und nennt, was zum Verbinden noch fehlt.
func (a *app) startbereit() error {
	if a.cfg.BegleiterName == "" {
		return errors.New(a.t("Es ist noch kein Begleiter dabei. Was du jetzt tust: Lade im Spiel unter „AI companions“ einen Begleiter ein. Wingvox findet ihn dann selbst."))
	}
	if _, err := a.cfg.Crew(); err != nil {
		return err
	}
	if fehlt := fehltZumStart(a.cfg); fehlt != "" {
		return errors.New(fehlt)
	}
	return a.sichere()
}

// ---------- Lokale Modelle ----------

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

func (a *app) geladeneModelle() []string {
	if a.lokalModelleGeprueft {
		liste := a.installierteLokalModelle
		if lokal.Qwen4Fertig() {
			liste = append(slices.Clone(liste), lokal.Qwen4ID)
		}
		return liste
	}
	return lokal.ModelleAufPlatte()
}

func (a *app) pruefeInstallierteLokalModelle() {
	if a.lokalScanLaeuft || a.cfg.Anbieter != "ollama" {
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
			}
		})
	}()
}

func oeffneLink(url string) {
	if strings.TrimSpace(url) == "" {
		return
	}
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	winproc.Hide(cmd)
	weich(cmd.Start())
}

// ---------- Fehlertexte ----------

func (a *app) meldeFehler(text string) {
	a.protokolliere("%s", text)
	a.webFehler, a.testText, a.statusDetail = text, "⚠ "+text, text
}

// ---------- Lokal einrichten ----------

// starteLokalEinrichtung laedt Ollama und das Modell; gefragt hat die Seite schon.
func (a *app) starteLokalEinrichtung(modell lokal.Modell) {
	if a.busyLokal {
		return
	}
	if a.istAktiv() || a.starting {
		a.meldeFehler(a.t("Die Crew ist gerade verbunden. Was du jetzt tust: Klicke zuerst auf „Crew trennen“ und lade dann das Modell."))
		return
	}
	if err := a.sichere(); err != nil {
		a.meldeFehler(err.Error())
		return
	}
	a.busyLokal = true
	a.lokalProzent, a.lokalText = 0, a.t("Lokale KI wird gestartet …")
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
			pct := min(max(int(f.Prozent), 0), 100)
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
				a.lokalProzent, a.lokalText = pct, text
				a.protokolliere("%s", text)
			})
		}
		einr := &lokal.Einrichter{}
		neu, err := lokal.Einrichten(ctx, einr, a.cfgPath, modell.ID, fortschritt)
		a.ui(func() {
			a.mu.Lock()
			a.lokalCancel = nil
			a.mu.Unlock()
			a.busyLokal = false
			if err != nil {
				a.meldeFehler(a.fehlerMitSchritt(err, "Prüfe deine Internetverbindung, schließe das Spiel (falls es läuft) und klicke unter KI noch einmal auf „Herunterladen“."))
				// Kommt Qwen4 nicht ganz an, ist Nemotron trotzdem schon bereit.
				if modell.ID != lokal.Qwen4ID || neu.Anbieter != "ollama" || neu.Modell == "" {
					return
				}
			}
			neu.LokalEingerichtet = true
			// Den Storyteller darf man waehrend des Ladens einrichten.
			neu.SchluesselAblage = a.cfg.SchluesselAblage
			if !modell.FuerGeschichte() {
				neu.ErzaehlerAnbieter, neu.ErzaehlerModell = a.cfg.ErzaehlerAnbieter, a.cfg.ErzaehlerModell
			}
			a.cfg = neu
			a.speichereStill()
			a.pruefeInstallierteLokalModelle()
			if err != nil {
				return
			}
			a.protokolliere(a.t("Lokale KI ist eingerichtet: %s ist geladen und bereit."), modell.ID)
			a.testText = a.t("Lokale KI ist eingerichtet.")
		})
	}()
}

// ---------- Anbieter- und Spielpruefung ----------

// meldeUmzug schreibt alle 20 Prozent ins Protokoll, wie weit das Kopieren in
// den Wingvox-Ordner ist.
func (a *app) meldeUmzug() func(lokal.Fortschritt) {
	letzter := -1
	return func(f lokal.Fortschritt) {
		if stufe := int(f.Prozent) / 20; stufe != letzter {
			letzter = stufe
			a.ui(func() { a.protokolliere("%s", f.Text) })
		}
	}
}

// haltModelleAktuell fragt die verbundenen Dienste, welche Modelle es noch gibt.
func (a *app) haltModelleAktuell() {
	for {
		var cfg config.Config
		fertig := make(chan struct{})
		a.ui(func() { cfg = a.cfg; close(fertig) })
		<-fertig
		for _, p := range provider.Presets() {
			if key := schluesselFuer(cfg, p.ID); key != "" {
				provider.AktualisiereModelle(context.Background(), nil, p.ID, key)
			}
		}
		a.ui(a.raeumeModelle)
		time.Sleep(time.Hour)
	}
}

// haltLimitAktuell liest alle zehn Minuten das echte Tageslimit bei OpenRouter,
// nach einem neuen Schluessel innerhalb einer halben Minute.
func (a *app) haltLimitAktuell() {
	letzter, naechste := "", time.Time{}
	for ; ; time.Sleep(30 * time.Second) {
		var key string
		fertig := make(chan struct{})
		a.ui(func() { key = schluesselFuer(a.cfg, "openrouter"); close(fertig) })
		<-fertig
		if key == "" || key == letzter && time.Now().Before(naechste) {
			continue
		}
		letzter, naechste = key, time.Now().Add(10*time.Minute)
		limit, benutzt, ok := provider.OpenRouterTageslimit(context.Background(), nil, key)
		if !ok {
			continue
		}
		a.ui(func() {
			if schluesselFuer(a.cfg, "openrouter") != key {
				return
			}
			tag := time.Now().Format("2006-01-02")
			if err := config.MerkeOpenRouter(a.cfgPath, tag, limit, benutzt); err == nil {
				a.cfg = a.cfg.MitOpenRouter(tag, limit, benutzt)
			}
		})
	}
}

// raeumeModelle stellt ein abgeschaltetes Modell auf die Automatik zurueck.
func (a *app) raeumeModelle() {
	neu, weg := ohneAlteModelle(a.cfg)
	if len(weg) == 0 {
		return
	}
	a.cfg = neu
	weich(a.sichere())
	for _, m := range weg {
		a.protokolliere("%s", a.t("Das Modell %s gibt es beim KI-Dienst nicht mehr. Wingvox wählt jetzt automatisch.", m))
	}
}

const ollamaStumm = "Die lokale Ollama-Instanz antwortet gerade nicht. Was du jetzt tust: Klicke unter KI, „Für Fortgeschrittene“, auf „Prüfen und reparieren“ oder starte Wingvox neu."

func (a *app) modellBauen(ctx context.Context, cfg config.Config) (provider.ChatModel, error) {
	if cfg.BasisURL == lokal.Qwen4Basis {
		return provider.NewQwen4Client(cfg.BasisURL, cfg.Modell), nil
	}
	if istQwen4(cfg) {
		if !a.qwen4.Laeuft() {
			if err := a.starteQwen4(ctx); err != nil {
				return nil, err
			}
		}
		return provider.NewQwen4Client(lokal.Qwen4Basis, lokal.Qwen4ID), nil
	}
	if cfg.Anbieter != "ollama" {
		provider.AktualisiereModelle(ctx, nil, cfg.Anbieter, cfg.Schluessel)
		if provider.ModellAbgeschaltet(cfg.Anbieter, cfg.Modell) {
			cfg.Modell = ""
			a.ui(a.raeumeModelle)
		}
	}
	gemeinsam := cfg.Anbieter == "ollama" && cfg.BasisURL == lokal.ErzaehlerBasisURL
	if cfg.Anbieter == "ollama" {
		inst := a.lokalInst
		if gemeinsam {
			inst.Stop() // das kleine Modell gibt seinen Platz frei
			inst = a.erzInst
			inst.FuerAlle(true)
		}
		if err := inst.StarteMit(ctx, lokalesModell(cfg), a.meldeUmzug()); err != nil {
			return nil, err
		}
		modelle, err := inst.Modelle(ctx)
		if err != nil {
			return nil, errors.New(a.t(ollamaStumm))
		}
		if modell := lokalesModell(cfg); !slices.Contains(modelle, modell) {
			return nil, fmt.Errorf(a.t("Das lokale Modell %s ist auf diesem PC noch nicht eingerichtet. Was du jetzt tust: Klicke unter KI bei „Auf deinem eigenen PC“ auf „Herunterladen“ und warte, bis der Balken voll ist."), modell)
		}
	}
	if cfg.Anbieter == "custom" && cfg.BasisURL == lokal.ErzaehlerBasisURL+"/v1" {
		if err := a.erzInst.StarteMit(ctx, cfg.Modell, a.meldeUmzug()); err != nil {
			return nil, err
		}
		modelle, err := a.erzInst.Modelle(ctx)
		if err != nil {
			return nil, errors.New(a.t(ollamaStumm))
		}
		if !slices.Contains(modelle, cfg.Modell) {
			return nil, errors.New(a.t("Das große Modell für den Storyteller fehlt auf diesem PC. Was du jetzt tust: Lade es unter KI beim Storyteller noch einmal herunter."))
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
		return nil, errors.New(msg)
	}
	if gemeinsam {
		m = provider.NewGemeinsamerOllama(cfg.BasisURL, cfg.Modell, lokal.ErzaehlerKontext)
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
		rc.Anbieter, rc.Schluessel, rc.Modell = id, schluesselFuer(cfg, id), ""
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
			if lage, knapp := a.grakaKnapp(bctx, cfg, lokal.StandardModell().ID); knapp {
				a.ui(func() {
					a.protokolliere("%s", a.t("Die lokale KI springt nicht ein: Die Grafikkarte ist voll (%.0f von %.0f GB belegt), das Spiel würde stark ruckeln.", lage.BelegtGB, lage.GesamtGB))
				})
				return nil, errGrakaVoll
			}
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
			a.ui(func() { a.uebernehmeAnfrageStand(n) })
		}
		return err
	}
}

func (a *app) anbieterTesten(ctx context.Context, cfg config.Config) (string, error) {
	if istQwen4(cfg) {
		_, err := a.fragQwen4(ctx)
		return "lokal, Qwen4 35B", err
	}
	if cfg.Anbieter == "ollama" {
		inst := a.lokalInst
		if err := inst.StarteMit(ctx, lokalesModell(cfg), a.meldeUmzug()); err != nil {
			return "", err
		}
		modelle, err := inst.Modelle(ctx)
		if err != nil {
			return "", errors.New(a.t(ollamaStumm))
		}
		modell := lokalesModell(cfg)
		if !slices.Contains(modelle, modell) {
			return "", fmt.Errorf(a.t("Das lokale Modell %s fehlt noch. Was du jetzt tust: Klicke unter KI bei „Auf deinem eigenen PC“ auf „Herunterladen“ und warte, bis es fertig ist."), modell)
		}
		if err := inst.ChatTest(ctx, modell, cfg.GrakaSchonen == "leise"); err != nil {
			return "", errors.New(a.fehlerMitSchritt(err, "Klicke unter KI, „Für Fortgeschrittene“, auf „Prüfen und reparieren“ oder wähle ein kleineres Modell."))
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
		return "", errors.New(msg)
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
		return nil, nil, errors.New(a.fehlerMitSchritt(err, "Trage unter „Einstellungen“ den richtigen Spielordner ein."))
	}
	return a.verbindePilot(ctx, launch, begleiter)
}
func (a *app) verbindePilot(ctx context.Context, launch game.Launch, begleiter string) (*mcp.Client, []mcp.Tool, error) {
	launch = launch.Resolve(begleiter)
	client, err := mcp.Start(ctx, mcp.Config{Command: launch.Command, Args: launch.Args, Dir: launch.Dir, Env: launch.Env})
	if err != nil {
		return nil, nil, errors.New(a.t("Der MCP-Server des Spiels konnte nicht gestartet werden. Was du jetzt tust: Prüfe den Spielordner unter „Einstellungen“ und ob das Spiel vollständig installiert ist."))
	}
	if _, err := client.Initialize(ctx); err != nil {
		weich(client.Close())
		return nil, nil, errors.New(a.t("Der MCP-Server des Spiels hat sich nicht gemeldet. Was du jetzt tust: Prüfe, ob das Spiel vollständig installiert ist, und wähle notfalls den Spielordner neu."))
	}
	tools, err := client.ListTools(ctx)
	if err != nil {
		weich(client.Close())
		return nil, nil, errors.New(a.t("Die Werkzeugliste des Spiels konnte nicht gelesen werden. Was du jetzt tust: Prüfe den Spielordner und versuche es noch einmal."))
	}
	if neu := kitest.NeueBefehle(a.cfgPath, tools); len(neu) > 0 {
		a.ui(func() { a.meldeSpielUpdate(neu) })
	}
	weich(kitest.Merke(a.cfgPath, tools)) // damit der KI-Test die echten Befehle kennt
	return client, tools, nil
}

// meldeSpielUpdate sagt dem Spieler, was seine Crew seit dem Update des Spiels neu kann.
func (a *app) meldeSpielUpdate(neu []string) {
	a.spielNeu = a.t("Das Spiel hat ein Update bekommen. Neue Befehle für deine Crew: %s. Sag einfach in deinen Worten, was sie tun soll.", strings.Join(neu, ", "))
	a.spielNeuBis = time.Now().Add(10 * time.Minute)
	a.protokolliere("%s", a.spielNeu)
}

// ---------- Verbindung testen ----------

func (a *app) starteVerbindungstest() {
	if a.testLaeuft {
		return
	}
	if a.busyLokal {
		a.testText = a.t("Die lokale Einrichtung läuft noch. Was du jetzt tust: Warte, bis der Fortschrittsbalken fertig ist, und teste dann erneut.")
		a.protokolliere(a.t("Verbindungstest verschoben: Die lokale Einrichtung läuft noch. Was du jetzt tust: Warte, bis der Fortschrittsbalken fertig ist."))
		return
	}
	if a.starting || a.stopping {
		return
	}
	if err := a.startbereit(); err != nil {
		a.meldeFehler(a.fehlerMitSchritt(err, "Prüfe deine Angaben unter KI und Crew."))
		return
	}
	cfg := a.cfg
	a.testLaeuft = true
	a.testText = a.t("Prüfe Anbieter und Spiel … bitte warten.")
	a.protokolliere(a.t("Verbindungstest gestartet. Prüfe Anbieter und Spiel."))
	go func() {
		defer startuplog.Recover("actions_windows-go-2", true)
		anbieterCtx, anbieterAbbrechen := context.WithTimeout(context.Background(), 5*time.Minute)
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
			switch {
			case anbieterErr == nil && spielErr == nil:
				msg := fmt.Sprintf(a.t("Alles bereit - du kannst starten. Anbieter: in Ordnung (%s). Spiel: gefunden, %d Werkzeuge."), modell, len(tools))
				a.testText = msg
				a.protokolliere("%s", msg)
			case anbieterErr != nil && spielErr == nil:
				msg := "Anbieter: " + a.fehlerMitSchritt(anbieterErr, "Öffne „KI“ und verbinde den Dienst dort noch einmal.") +
					"\nSpiel: in Ordnung, " + strconv.Itoa(len(tools)) + " Werkzeuge."
				a.testText = "⚠ " + msg
				a.protokolliere(a.t("Test nicht bestanden. %s"), msg)
			case anbieterErr == nil && spielErr != nil:
				msg := "Anbieter: in Ordnung (" + modell + ").\nSpiel: " + a.fehlerMitSchritt(spielErr, "Prüfe den Spielordner und ob das Spiel installiert ist.")
				a.testText = "⚠ " + msg
				a.protokolliere(a.t("Test nicht bestanden. %s"), msg)
			default:
				msg := "Noch nicht bereit:\n• Anbieter: " + a.fehlerMitSchritt(anbieterErr, "Öffne „KI“ und verbinde den Dienst dort noch einmal.") +
					"\n• Spiel: " + a.fehlerMitSchritt(spielErr, "Prüfe den Spielordner und ob das Spiel installiert ist.") +
					"\nWas du jetzt tust: Löse zuerst den Anbieter-Hinweis, danach den Spiel-Hinweis, und drücke dann erneut auf „Verbindung testen“."
				a.testText = "⚠ " + msg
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
	if a.busyLokal {
		a.autoVerbunden = false
		a.warteAufSpiel = false
		a.meldeFehler(a.t("Die lokale Einrichtung läuft noch. Was du jetzt tust: Warte, bis sie fertig ist, und klicke dann auf „Crew verbinden“."))
		return
	}
	if err := a.startbereit(); err != nil {
		a.autoVerbunden = false
		a.warteAufSpiel = false
		a.meldeFehler(a.fehlerMitSchritt(err, "Prüfe deine Angaben unter KI und Crew."))
		return
	}
	cfg := a.cfg
	geduld := 180 * time.Second
	if istQwen4(cfg) {
		geduld = 7 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), geduld)
	a.starting = true
	a.grakaWarnung = nil
	a.mu.Lock()
	a.startAbbruch = false
	a.startCancel = cancel
	a.mu.Unlock()
	a.aktSnap = companion.Snapshot{}
	a.hatSnap = false
	a.aktualisiereTrayStatus()
	a.setzeStatus("Anbieter und Spiel werden verbunden …")
	a.protokolliere(a.t("Begleiter wird gestartet. Anbieter und Spiel werden verbunden."))
	go func() {
		defer startuplog.Recover("actions_windows-go-3", true)
		defer cancel()
		cfg = a.mitQwen4(ctx, cfg)
		if cfg.Anbieter == "ollama" {
			if lage, knapp := a.grakaKnapp(ctx, cfg, lokalesModell(cfg)); knapp {
				a.startOhnePlatz(lage, lokalesModell(cfg))
				return
			}
		}
		klein := cfg
		gb, bekannt := a.grakaDaten()
		cfg, einer := einModell(cfg, gb, bekannt)
		model, err := a.modellBauen(ctx, cfg)
		if einer && err != nil && ctx.Err() == nil {
			// Die Crew fliegt dann wie bisher mit dem kleinen Modell.
			a.erzInst.FuerAlle(false)
			cfg, einer = klein, false
			model, err = a.modellBauen(ctx, cfg)
		}
		if einer {
			a.ui(func() {
				a.protokolliere(a.t("Deine Grafikkarte reicht für ein großes Modell: Crew und Storyteller benutzen dasselbe."))
			})
		} else {
			a.erzInst.FuerAlle(false)
		}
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
					a.setzeStatus(a.t("Warte auf den nächsten Spielstart …"))
				}
				a.aktualisiereTrayStatus()
				a.meldeFehler(a.fehlerMitSchritt(err, "Prüfe deine Angaben und klicke noch einmal auf „Crew verbinden“."))
			})
			return
		}
		a.ctrl = ctrl

		a.startCancel = nil
		a.mu.Unlock()
		startuplog.SafeGo("Grafikspeicher", func() { a.beobachteGraka(ctrl) })
		a.ui(func() {
			a.starting = false
			a.aktualisiereTrayStatus()
			a.protokolliere(a.t("Verbindung zum Spiel aufgebaut."))
			if automatisch {
				a.protokolliere(a.t("Automatisch verbunden."))
			}
		})
	}()
}

// startBeendet raeumt nach einem Verbindungsaufbau auf, aus dem nichts wurde.
// Nur im GUI-Thread aufrufen.
func (a *app) startBeendet() (abbruch bool) {
	a.mu.Lock()
	abbruch = a.startAbbruch
	a.startAbbruch = false
	a.startCancel = nil
	a.mu.Unlock()
	a.starting = false
	a.autoVerbunden = false
	return abbruch
}

func (a *app) startAbgebrochen() {
	a.ui(func() {
		a.startBeendet()
		a.zeigeAbbruch()
	})
}

func (a *app) zeigeAbbruch() {
	a.warteAufSpiel = a.cfg.AutostartSpiel
	a.zeigeGetrennt()
	a.aktualisiereTrayStatus()
	a.protokolliere(a.t("Start abgebrochen."))
}

func (a *app) zeigeGetrennt() {
	if a.warteAufSpiel {
		a.setzeStatus(a.t("Warte auf den nächsten Spielstart …"))
	} else {
		a.setzeStatus("Nicht verbunden. Klicke auf „Crew verbinden“, wenn du wieder loslegen willst.")
	}
}

func (a *app) startFehlgeschlagen(err error) {
	a.qwen4.Stop()
	msg := a.fehlerMitSchritt(err, "Prüfe Anbieter, Schlüssel und Spielordner und versuche es noch einmal.")
	a.ui(func() {
		if a.startBeendet() {
			a.zeigeAbbruch()
			return
		}
		a.aktualisiereTrayStatus()
		a.meldeFehler(msg)
	})
}

func (a *app) stoppeBegleiter() {
	if a.stopping {
		return
	}
	a.mu.Lock()
	ctrl := a.ctrl
	if ctrl == nil {
		if a.starting {
			a.startAbbruch = true
			cancel := a.startCancel
			a.mu.Unlock()
			if cancel != nil {
				cancel()
			}
			a.aktualisiereTrayStatus()
			return
		}
		a.mu.Unlock()
		if a.cfg.AutostartSpiel {
			a.autoVerbunden = false
			a.warteAufSpiel = true
			a.setzeStatus(a.t("Warte auf den nächsten Spielstart …"))
			a.aktualisiereTrayStatus()
		}
		return
	}
	a.mu.Unlock()
	a.stopping = true
	a.aktualisiereTrayStatus()
	a.protokolliere(a.t("Begleiter wird gestoppt …"))
	go func() {
		defer startuplog.Recover("actions_windows-go-4", true)
		ctrl.Stop()
		a.ui(func() {
			a.mu.Lock()
			if a.ctrl == ctrl {
				a.ctrl = nil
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
			a.zeigeGetrennt()
			a.protokolliere(a.t("Begleiter gestoppt."))
			a.aktualisiereTrayStatus()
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
	weich(a.sichere()) // beim Schliessen nicht mehr stoeren
	close(a.stopTicker)
	a.mu.Lock()
	ctrl := a.ctrl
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
		if a.lokalInst != nil {
			a.lokalInst.Stop()
		}
		if a.erzInst != nil {
			a.erzInst.Stop()
		}
		a.qwen4.Stop()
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
			startuplog.Log("GUI: Schliesse kontrolliert")
			weich(a.mw.Close())
		})
	}()
}
