//go:build windows

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"galaxyspar/internal/companion"
	"galaxyspar/internal/config"
	"galaxyspar/internal/game"
	"galaxyspar/internal/hilfe"
	"galaxyspar/internal/kitest"
	"galaxyspar/internal/lokal"
	"galaxyspar/internal/mitschnitt"
	"galaxyspar/internal/provider"
	"galaxyspar/internal/startuplog"
	"galaxyspar/internal/texte"
	"galaxyspar/internal/updatecheck"
	"galaxyspar/internal/webui"

	"github.com/lxn/walk"
	"github.com/lxn/win"
	"github.com/wailsapp/go-webview2/pkg/edge"
)

// Hier steht, was die Seite anzeigt und was ihre Knoepfe ausloesen. Das Fenster
// selbst steht in gui_anzeige_windows.go, die Ablaeufe dahinter (Start, Stopp,
// Einrichtung, Update) in den uebrigen gui-Dateien.

type webFenster struct {
	a     *app
	srv   *webui.Server
	hwnd  win.HWND
	chrom *edge.Chromium

	sichtbar  atomic.Bool // nicht im Infobereich
	hingewies bool

	// Ist das Fenster nicht zu sehen, wird die Anzeige entladen, siehe spare.
	entladen    atomic.Bool
	laedt       bool
	alte        []*edge.Chromium
	seite       string      // zuletzt offener Bereich
	ungesichert atomic.Bool // auf der Seite steht eine angefangene Eingabe

	mu        sync.Mutex
	letzter   webui.Stand
	letzterAm time.Time
	anmeldung browserAnmeldung // laufende Browser-Anmeldung
	warte     string           // Dienst, auf den gewartet wird
	warteBis  time.Time
	warteErz  bool // die Anmeldung gilt dem Storyteller
	erfolg    string

	kiTest string // Fortschritt des Modellvergleichs, leer = laeuft nicht

	// Gefuehrter Start: Wingvox beobachtet Spiel und Einladungen selbst.
	spiel      string
	gefunden   string
	verbindeAm time.Time

	anbieterFuer  string // wofuer anbieterListe berechnet wurde
	anbieterListe []webui.Anbieter
}

// browserAnmeldung ist eine Anmeldung bei OpenRouter oder ChatGPT.
type browserAnmeldung interface{ Passt(state string) bool }

// imFenster fuehrt f im GUI-Thread aus und wartet darauf.
func (w *webFenster) imFenster(f func()) error {
	fertig := make(chan struct{})
	w.a.ui(func() { defer close(fertig); f() })
	select {
	case <-fertig:
		return nil
	case <-time.After(8 * time.Second):
		return errors.New(w.a.t("Wingvox ist gerade beschäftigt. Versuche es gleich noch einmal."))
	}
}

// Stand liefert den Zustand; ist der GUI-Thread beschaeftigt, den letzten.
func (w *webFenster) Stand() webui.Stand {
	if !w.sichtbar.Load() {
		w.mu.Lock()
		defer w.mu.Unlock()
		return w.letzter // im Infobereich nichts neu berechnen
	}
	// Liegt das Spiel davor, genuegt eine Auffrischung alle zwei Sekunden.
	if win.GetForegroundWindow() != w.hwnd {
		w.mu.Lock()
		alt, frisch := w.letzter, time.Since(w.letzterAm) < 2*time.Second
		w.mu.Unlock()
		if frisch {
			return alt
		}
	}
	ch := make(chan webui.Stand, 1)
	w.a.ui(func() { ch <- w.a.webStand() })
	select {
	case s := <-ch:
		w.mu.Lock()
		if w.warte != "" && time.Now().After(w.warteBis) {
			w.warte, w.anmeldung = "", nil
		}
		s.Warte, s.WarteErz, s.Erfolg = w.warte, w.warteErz, w.erfolg
		if s.Erfolg == "" && time.Now().Before(w.a.spielNeuBis) {
			s.Erfolg = w.a.spielNeu
		}
		s.Spiel, s.KiTest = w.spiel, w.kiTest
		if !w.verbindeAm.IsZero() {
			s.Gleich = max(int(time.Until(w.verbindeAm).Seconds())+1, 1)
		}
		w.letzter, w.letzterAm = s, time.Now()
		w.mu.Unlock()
		return s
	case <-time.After(1500 * time.Millisecond):
		w.mu.Lock()
		defer w.mu.Unlock()
		return w.letzter
	}
}

// webAnbieterListe rechnet die Dienste nur neu aus, wenn sich etwas aendert.
func (a *app) webAnbieterListe(emp lokal.Empfehlung) []webui.Anbieter {
	w := a.web
	if w == nil {
		return webAnbieter(a.aktuSprache(), emp, a.lokalModellInstalliert, nil)
	}
	eigene := lokal.EigeneModelle(a.geladeneModelle())
	fuer := fmt.Sprintf("%s|%s|%d", a.aktuSprache(), emp.Modell.ID, provider.ModellStand())
	for _, m := range lokal.Katalog {
		if a.lokalModellInstalliert(m.ID) {
			fuer += "|" + m.ID
		}
	}
	fuer += "|" + strings.Join(eigene, "|")
	if w.anbieterFuer != fuer {
		w.anbieterFuer, w.anbieterListe = fuer, webAnbieter(a.aktuSprache(), emp, a.lokalModellInstalliert, eigene)
	}
	return w.anbieterListe
}

func (a *app) webStand() webui.Stand {
	gb, bekannt := a.grakaDaten()
	emp := lokal.EmpfehlungFuer(gb, bekannt)
	s := webui.Stand{
		Version: a.version, Status: companion.StatusGetrennt, Graka: a.grakaWarnung,
		StatusText: a.t("Lade deinen Spielstand und verbinde dann die Crew."),
		Laeuft:     a.istAktiv(), Startet: a.starting, Stoppt: a.stopping, WartetSpiel: a.warteAufSpiel,
		Fehler: a.webFehler, Einstellungen: webEinstellungen(a.cfg),
		Anbieter:   a.webAnbieterListe(emp),
		Empfehlung: emp.Text(func(s string) string { return texte.T(a.aktuSprache(), s) }),
		PCGeprueft: a.grakaIstFertig(),
		PasstLokal: lokal.GrakaReicht(gb, bekannt), GrakaUnbekannt: !bekannt,
		LokalLaeuft: a.busyLokal, TestLaeuft: a.testLaeuft, TestText: a.testText,
		AktivesModell: a.cfg.Modell, Mitschnitt: mitschnitt.Pfad() != "", Testname: testName(),
		Neu: a.cfg.GeseheneVersion != a.version,
	}
	rat, passt := lokal.ErzaehlerRat(gb, bekannt)
	if rat = a.t(rat); strings.Contains(rat, "%d") {
		rat = fmt.Sprintf(rat, gb)
	}
	pcModell := lokal.ErzaehlerModellFuer(gb, bekannt)
	s.Einstellungen.ErzaehlerPC = a.lokalModellInstalliert(pcModell.ID)
	s.Einstellungen.ErzaehlerPCModell, s.Einstellungen.ErzaehlerPCGB = pcModell.ID, int(pcModell.GroesseGB+0.5)
	s.Einstellungen.ErzaehlerPCPassend = lokal.ErzaehlerModell(a.cfg.ErzaehlerModell) == pcModell.ID
	s.Einstellungen.ErzaehlerPCRat, s.Einstellungen.ErzaehlerPCPasst = rat, passt
	if !s.PCGeprueft {
		s.Einstellungen.ErzaehlerPCRat = a.t("Dein PC wird gerade geprüft …")
		s.Empfehlung = a.t("Dein PC wird gerade geprüft …")
	}
	if a.starting {
		s.Status = companion.StatusVerbinde
	}
	if s.Startet || s.WartetSpiel {
		s.StatusText = a.statusDetail
	}
	if a.busyLokal {
		s.LokalProzent, s.LokalText = a.lokalProzent, a.lokalText
	}
	if p, ok := provider.Preset(a.cfg.Anbieter); ok && p.TagesGrenze > 0 {
		s.Grenze = a.cfg.Tagesgrenze(p.ID, p.TagesGrenze)
		s.Heute = anfragenHeute(a.cfg, a.cfg.Anbieter, time.Now())
	}
	if ec, ok := fuerErzaehler(a.cfg); ok {
		p, _ := provider.Preset(ec.Anbieter)
		s.ErzGrenze, s.ErzHeute = a.cfg.Tagesgrenze(p.ID, p.TagesGrenze), anfragenHeute(a.cfg, ec.Anbieter, time.Now())
	}
	if a.updateInfo.Version != "" {
		s.Update = a.t("Wingvox %s ist da.", a.updateInfo.Version)
	}
	a.mu.Lock()
	ctrl := a.ctrl
	a.mu.Unlock()
	if ctrl != nil {
		for _, p := range ctrl.StatusListe() {
			w := webui.Pilot{Name: p.Name, Status: p.Status, Fehler: p.Fehler, Spruch: p.Spruch}
			if !p.Wann.IsZero() {
				w.SpruchAm = p.Wann.UnixMilli()
			}
			s.Piloten = append(s.Piloten, w)
		}
	}
	if a.hatSnap {
		n := a.aktSnap
		s.Token, s.Gespart, s.Geschwiegen = n.SitzungToken, n.GespartToken, n.Geschwiegen
		if !a.starting {
			s.Status, s.StatusText = n.Status, n.StatusText
		}
		if n.Modell != "" {
			s.AktivesModell = n.Modell
		}
		if s.Grenze > 0 && n.AnfragenHeute > s.Heute {
			s.Heute = n.AnfragenHeute
		}
		if n.Fehler != "" {
			s.Fehler = strings.TrimSpace(n.Fehler + " " + n.WasTun)
		}
	}
	type mitZeit struct {
		am time.Time
		z  webui.Zeile
	}
	var alle []mitZeit
	for _, g := range a.guiLogs {
		art := g.Art
		if art == "" {
			art = "info"
		}
		alle = append(alle, mitZeit{g.Am, webui.Zeile{Zeit: g.Zeit, Art: art, Pilot: g.Pilot, Text: g.Text}})
	}
	logs := append([]companion.LogEntry(nil), a.letzteLogs...)
	if a.hatSnap {
		logs = append(logs, a.aktSnap.Protokoll...)
	}
	for _, l := range logs {
		pilot, text := zerlegeLogText(l.Text)
		alle = append(alle, mitZeit{l.Zeit, webui.Zeile{Zeit: l.Zeit.Local().Format("15:04:05"), Art: l.Art, Pilot: pilot, Text: text}})
	}
	sort.SliceStable(alle, func(i, j int) bool { return alle[i].am.Before(alle[j].am) })
	// Gesprochenes bleibt laenger stehen als technische Zeilen.
	technik := 0
	for i := len(alle) - 1; i >= 0 && len(s.Protokoll) < 300; i-- {
		z := alle[i].z
		if z.Art != "antwort" && z.Art != "probe" && z.Art != "fehler" {
			if technik++; technik > 150 {
				continue
			}
		}
		s.Protokoll = append(s.Protokoll, z)
	}
	for i, j := 0, len(s.Protokoll)-1; i < j; i, j = i+1, j-1 {
		s.Protokoll[i], s.Protokoll[j] = s.Protokoll[j], s.Protokoll[i]
	}
	return s
}

func (a *app) uebernehmeWebConfig(neu config.Config) error {
	if neu.SpielOrdner == "" && a.cfg.SpielOrdner != "" {
		weich(os.Unsetenv(game.EnvGameDir))
	}
	a.cfg = neu
	if neu.Sprache != a.aktuSprache() {
		a.setzeSprache(neu.Sprache)
		for _, t := range a.trayTexte {
			weich(t.punkt.SetText(a.t(t.text)))
		}
		if a.ctrl != nil {
			a.ctrl.SetzeSprache(neu.Sprache)
		}
	}
	a.aktualisiereTrayStatus()
	a.pruefeInstallierteLokalModelle()
	return a.sichere()
}

func (w *webFenster) speichere(daten json.RawMessage) error {
	a := w.a
	var err error
	uiErr := w.imFenster(func() {
		gb, bekannt := a.grakaDaten()
		var neu config.Config
		neu, err = wendePatchAn(a.cfg, daten, a.istAktiv() || a.starting || a.busyLokal && !nurErzaehler(daten), lokal.EmpfehlungFuer(gb, bekannt))
		if err != nil {
			return
		}
		wache := neu.AutostartSpiel != a.cfg.AutostartSpiel
		if err = a.uebernehmeWebConfig(neu); err != nil {
			return
		}
		a.webFehler = ""
		if neu.LokalTrotzdem || neu.Anbieter != "ollama" {
			a.grakaWarnung = nil
		}
		if a.ctrl != nil {
			a.ctrl.SetzeSparen(neu.SparModus)
		}
		if wache {
			if !neu.AutostartSpiel {
				a.warteAufSpiel = false
			}
			a.starteSpielWache()
		}
	})
	if uiErr != nil {
		return uiErr
	}
	return err
}

func (w *webFenster) Aktion(name string, daten json.RawMessage) (any, error) {
	a := w.a
	var ein struct {
		Text   string `json:"text"`
		Frage  string `json:"frage"`
		Modell string `json:"modell"`
		Dienst string `json:"dienst"`
		Erz    bool   `json:"erzaehler"` // der Zugang ist fuer den Storyteller
		Offen  bool   `json:"offen"`     // eine Eingabe ist angefangen

		Bestaetigt bool `json:"bestaetigt"` // der Spieler hat dem Download zugestimmt
	}
	_ = json.Unmarshal(daten, &ein)
	einfach := func(f func()) (any, error) { return true, w.imFenster(f) }
	switch name {
	case "speichern":
		var wahl struct {
			Anbieter string `json:"anbieter"`
		}
		_ = json.Unmarshal(daten, &wahl)
		if wahl.Anbieter != "" {
			// Eine noch offene Anmeldung darf die neue Wahl spaeter nicht umwerfen.
			w.mu.Lock()
			w.warte, w.anmeldung, w.erfolg = "", nil, ""
			w.mu.Unlock()
		}
		return true, w.speichere(daten)
	case "modelle":
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		liste, err := provider.OpenRouterBezahlteModelle(ctx, nil)
		if err != nil {
			return nil, errors.New(companion.AnbieterFehlerFuer(err, a.aktuSprache()).Error())
		}
		return liste, nil
	case "ansicht": // meldet die Seite, wenn das Fenster den Fokus verliert
		w.ungesichert.Store(ein.Offen)
		return true, w.imFenster(func() { w.seite = ein.Text })
	case "spielStarten":
		return true, w.starteSpiel()
	case "kiPruefung":
		return w.pruefeKi()
	case "losfliegen":
		return true, w.losfliegen()
	case "start", "testen":
		var name1, fehlt string
		if err := w.imFenster(func() { name1, fehlt = a.cfg.BegleiterName, fehltZumStart(a.cfg) }); err != nil {
			return nil, err
		}
		if fehlt != "" {
			return nil, errors.New(fehlt)
		}
		// Niemand muss Namen abtippen: Wingvox fragt das Spiel selbst und nimmt
		// auch Begleiter mit, die seit dem letzten Mal dazugekommen sind.
		if _, err := w.sucheCrew(); err != nil && name1 == "" {
			return nil, err
		}
		if err := w.imFenster(func() {
			a.webFehler = ""
			if fehlt = fehltZumStart(a.cfg); fehlt != "" {
				return
			}
			if name == "start" {
				a.starteBegleiter()
			} else {
				a.starteVerbindungstest()
			}
		}); err != nil {
			return nil, err
		}
		if fehlt != "" {
			return nil, errors.New(fehlt)
		}
		return true, nil
	case "anmelden":
		if ein.Dienst == provider.ChatGPT {
			return w.anmeldenChatGPT(ein.Erz)
		}
		return w.anmelden(ein.Erz)
	case "chatgptAbmelden":
		return w.abmeldenChatGPT()
	case "chatgptGelesen":
		return true, provider.ChatGPTGelesen()
	case "chatgptRegeln":
		oeffneLink("https://openai.com/policies/")
		return true, nil
	case "chatgptNutzung":
		oeffneLink(provider.ChatGPTNutzung)
		return true, nil
	case "schluesselHolen":
		return w.schluesselHolen(ein.Dienst, ein.Erz)
	case "schluessel":
		return true, w.nimmSchluessel(strings.TrimSpace(ein.Text), ein.Dienst, ein.Erz)
	case "abbrechen":
		w.mu.Lock()
		w.warte, w.anmeldung = "", nil
		w.mu.Unlock()
		return true, nil
	case "stopp":
		return einfach(a.stoppeBegleiter)
	case "lokal":
		m, ok := lokal.ModellNachID(ein.Modell)
		if !ok {
			return nil, errors.New(a.t("Dieses Modell kennt Wingvox nicht."))
		}
		if !ein.Bestaetigt { // erst sagen, was woher kommt
			return w.ladefrage(m)
		}
		return einfach(func() {
			a.webFehler = ""
			a.starteLokalEinrichtung(m)
		})
	case "einladung":
		return w.einladung(ein.Text)
	case "suchen":
		return w.sucheCrew()
	case "probefunk":
		return w.probefunk(ein.Frage)
	case "hilfe":
		return w.hilfe()
	case "modelleGeladen":
		return w.geladeneModelle()
	case "modellLoeschen":
		return w.loescheModell(ein.Modell)
	case "kitest":
		return w.vergleicheModelle()
	case "mitschnitt":
		pfad := mitschnitt.Pfad()
		if pfad == "" {
			return nil, errors.New(a.t("Diese Version schreibt keinen Mitschnitt."))
		}
		cmd := exec.Command("explorer.exe")
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + pfad + `"`}
		return true, cmd.Start()
	case "bericht":
		return w.speichereBericht(ein.Frage != "namen")
	case "protokollDatei":
		return einfach(a.oeffneProtokollDatei)
	case "einfuegen":
		text := w.zwischenablage()
		if text == "" || strings.ContainsAny(text, " \n\t") {
			return nil, errors.New(a.t("Es ist kein Schlüssel kopiert. Klicke auf der Webseite neben dem Schlüssel auf Kopieren und versuche es noch einmal."))
		}
		return true, w.nimmSchluessel(text, ein.Dienst, ein.Erz)
	case "neuerungen":
		var liste []webui.Neuerung
		err := w.imFenster(func() { liste = neuerungen(liesmich, a.cfg.GeseheneVersion, a.version, a.aktuSprache()) })
		return liste, err
	case "neuGelesen":
		return einfach(func() {
			if a.cfg.GeseheneVersion != a.version {
				a.cfg.GeseheneVersion = a.version
				weich(config.Save(a.cfgPath, a.cfg))
			}
		})
	case "vergessen":
		if err := companion.VergissGespraeche(a.cfgPath); err != nil {
			return nil, errors.New(a.t("Das Gedächtnis ließ sich nicht löschen: %v", err))
		}
		return a.t("Die Crew hat vergessen, was du ihr erzählt hast."), nil
	case "updateSeite":
		return einfach(func() {
			link := a.updateInfo.HTMLURL
			if link == "" {
				link = "https://github.com/elron1708/wingvox/releases/latest"
			}
			oeffneLink(link)
		})
	case "updateSuchen":
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		h, err := updatecheck.Pruefe(ctx, a.version, nil)
		if err != nil {
			return nil, errors.New(a.t("Update-Prüfung fehlgeschlagen: %v", err))
		}
		if !h.NeuerAls {
			return a.t("Wingvox ist bereits auf dem neuesten Stand (Version %s).", a.version), nil
		}
		startuplog.SafeGo("Update-Einspielen", func() { a.spieleUpdateEin(h) })
		return a.t("Neue Version %s gefunden – wird geladen und installiert …", h.Version), nil
	case "beenden":
		a.ui(a.schliessen)
		return true, nil
	}
	return nil, fmt.Errorf("unbekannte Aktion %q", name)
}

// anmelden oeffnet die Anmeldeseite von OpenRouter im gewohnten Browser.
func (w *webFenster) anmelden(erz bool) (any, error) {
	an, err := provider.NeueAnmeldung()
	if err != nil {
		return nil, err
	}
	w.mu.Lock()
	w.anmeldung, w.warte, w.warteErz, w.warteBis, w.erfolg = an, "openrouter", erz, time.Now().Add(15*time.Minute), ""
	w.mu.Unlock()
	oeffneLink(an.URL(w.srv.RueckrufAdresse()))
	return true, nil
}

// anmeldenChatGPT oeffnet die Anmeldeseite von OpenAI. Die Oberflaeche hat vorher
// alle Hinweise gezeigt und die Zustimmung eingeholt.
func (w *webFenster) anmeldenChatGPT(erz bool) (any, error) {
	an, err := provider.NeueChatGPTAnmeldung(w.srv.RueckrufChatGPT())
	if err != nil {
		return nil, err
	}
	w.mu.Lock()
	w.anmeldung, w.warte, w.warteErz, w.warteBis, w.erfolg = an, provider.ChatGPT, erz, time.Now().Add(15*time.Minute), ""
	w.mu.Unlock()
	oeffneLink(an.URL())
	return true, nil
}

func (w *webFenster) abmeldenChatGPT() (any, error) {
	a := w.a
	var laeuft bool
	if err := w.imFenster(func() { laeuft = a.istAktiv() || a.starting }); err != nil {
		return nil, err
	}
	if laeuft {
		return nil, errors.New(a.t("Trenne zuerst die Crew, dann kannst du das ändern."))
	}
	ctx, ab := context.WithTimeout(context.Background(), 25*time.Second)
	defer ab()
	err := provider.ChatGPTAbmelden(ctx)
	w.mu.Lock()
	w.erfolg = ""
	w.mu.Unlock()
	if provider.ChatGPTAngemeldet() {
		return nil, err
	}
	if err != nil {
		startuplog.Errorf("ChatGPT-Abmeldung: %v", err)
		return a.t("Der Zugang ist auf diesem PC gelöscht. OpenAI hat die Abmeldung aber nicht bestätigt. Trenne Wingvox bitte zusätzlich in den Einstellungen von ChatGPT."), nil
	}
	return a.t("Du bist abgemeldet, der Zugang zu ChatGPT ist gelöscht."), nil
}

func (w *webFenster) anmeldungZurueck(q url.Values) error {
	a := w.a
	w.mu.Lock()
	an, erz := w.anmeldung, w.warteErz
	if an != nil && an.Passt(q.Get("state")) {
		w.anmeldung = nil // jeder Code gilt nur einmal
	} else {
		an = nil
	}
	w.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if c, ok := an.(*provider.ChatGPTAnmeldung); ok {
		if err := c.Einloesen(ctx, q); err != nil {
			w.mu.Lock()
			w.warte = ""
			w.mu.Unlock()
			startuplog.Errorf("ChatGPT-Anmeldung: %v", err)
			return errors.New(companion.AnbieterFehlerFuer(err, a.aktuSprache()).Error())
		}
		feld := "anbieter"
		if erz {
			feld = "erzaehlerAnbieter"
		}
		return w.verbinde(map[string]string{feld: provider.ChatGPT}, provider.ChatGPT, erz)
	}
	router, ok := an.(*provider.Anmeldung)
	if !ok || q.Get("code") == "" {
		return errors.New(a.t("Diese Anmeldung ist abgelaufen. Drücke in Wingvox noch einmal auf „Mit OpenRouter anmelden“."))
	}
	key, err := router.Einloesen(ctx, q.Get("code"))
	if err != nil {
		return errors.New(companion.AnbieterFehlerFuer(err, a.aktuSprache()).Error())
	}
	return w.nimmSchluessel(key, "openrouter", erz)
}

// schluesselHolen oeffnet die Seite des Dienstes und achtet danach auf die
// Zwischenablage: Sobald dort ein Schluessel genau dieses Dienstes liegt,
// uebernimmt Wingvox ihn. Alles andere in der Zwischenablage wird ignoriert.
func (w *webFenster) schluesselHolen(dienst string, erz bool) (any, error) {
	p, ok := provider.Preset(dienst)
	if !ok || p.KontoLink == "" {
		return nil, errors.New(w.a.t("Diesen KI-Dienst kennt Wingvox nicht."))
	}
	if !provider.HatErkennbarenSchluessel(dienst) {
		oeffneLink(p.KontoLink)
		return true, nil
	}
	bis := time.Now().Add(20 * time.Minute)
	w.mu.Lock()
	w.warte, w.warteErz, w.warteBis, w.erfolg, w.anmeldung = dienst, erz, bis, "", nil
	w.mu.Unlock()
	alt := w.zwischenablage()
	passt := func(text string) bool {
		_, fremd := provider.DienstFuer(text, dienst)
		return fremd == "" && provider.ErkenneDienst(text) != ""
	}
	oeffneLink(p.KontoLink)
	startuplog.SafeGo("Schluessel-Zwischenablage", func() {
		for !w.a.beendet.Load() {
			time.Sleep(time.Second)
			w.mu.Lock()
			weiter := w.warte == dienst && w.warteBis.Equal(bis) && time.Now().Before(bis)
			w.mu.Unlock()
			if !weiter {
				return
			}
			if neu := w.zwischenablage(); neu != alt && passt(neu) {
				if err := w.nimmSchluessel(neu, dienst, erz); err != nil {
					w.a.ui(func() { w.a.webFehler = err.Error() })
				}
				return
			}
		}
	})
	return true, nil
}

func (w *webFenster) zwischenablage() string {
	var text string
	if err := w.imFenster(func() {
		if t, err := walk.Clipboard().Text(); err == nil && len(t) < 400 {
			text = strings.TrimSpace(t)
		}
	}); err != nil {
		return ""
	}
	return text
}

// nimmSchluessel speichert einen Schluessel beim richtigen Dienst und prueft
// ihn gleich mit einer kurzen Anfrage.
func (w *webFenster) nimmSchluessel(key, dienst string, erz bool) error {
	a := w.a
	dienst, fremd := provider.DienstFuer(key, dienst)
	if p, ok := provider.Preset(cmp.Or(fremd, dienst)); ok && p.NurEigen {
		return errors.New(a.t("%s bietet Wingvox nicht mehr mit Anleitung an, weil die Bedingungen private Nutzung im Spiel nicht klar erlauben. Auf eigenes Risiko kannst du den Dienst unter Einstellungen bei „Eigene KI einbinden“ selbst eintragen.", a.t(p.Name)))
	}
	if fremd != "" {
		p, _ := provider.Preset(fremd)
		return errors.New(a.t("Das ist ein Schlüssel von %s. Wähle unter „Für Fortgeschrittene“ zuerst diesen Dienst aus und füge ihn dann ein.", a.t(p.Name)))
	}
	if key == "" || dienst == "" {
		return errors.New(a.t("Diesen Schlüssel kann Wingvox keinem Dienst zuordnen. Wähle unten unter „Für Fortgeschrittene“ den passenden aus und füge ihn dort ein."))
	}
	if dienst == "cloudflare" && !strings.Contains(strings.Trim(key, ":"), ":") {
		return errors.New(a.t("Bei Cloudflare braucht Wingvox beides: die Account ID und das Token."))
	}
	patch := map[string]string{"anbieter": dienst, "schluessel": key}
	if erz {
		patch = map[string]string{"erzaehlerAnbieter": dienst, "erzaehlerSchluessel": key}
	}
	return w.verbinde(patch, dienst, erz)
}

// verbinde stellt auf den neuen Dienst um und prueft ihn mit einer kurzen Anfrage.
func (w *webFenster) verbinde(patch map[string]string, dienst string, erz bool) error {
	a := w.a
	b, err := json.Marshal(patch)
	if err != nil {
		return err
	}
	if err := w.speichere(b); err != nil {
		return err
	}
	name := dienst
	if p, ok := provider.Preset(dienst); ok {
		name = p.Name
	}
	w.mu.Lock()
	w.warte = ""
	w.erfolg = a.t("%s ist verbunden und wird kurz geprüft …", a.t(name))
	w.mu.Unlock()
	startuplog.SafeGo("Schluessel-Pruefung", func() {
		var cfg config.Config
		if w.imFenster(func() { cfg = a.cfg }) != nil {
			return
		}
		fertig := a.t("%s funktioniert. Deine Crew kann denken.", a.t(name))
		if erz {
			cfg, _ = fuerErzaehler(cfg)
			fertig = a.t("%s funktioniert. Der Storyteller kann erzählen.", a.t(name))
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		_, err := a.anbieterTesten(ctx, cfg)
		w.mu.Lock()
		w.erfolg = fertig
		if err != nil {
			w.erfolg = ""
		}
		w.mu.Unlock()
		if err != nil {
			a.ui(func() {
				a.webFehler = a.fehlerMitSchritt(err, "Hole dir einen neuen Schlüssel oder versuche es in ein paar Minuten noch einmal.")
			})
		}
	})
	return nil
}

func (w *webFenster) crewPatch(namen []string, storyteller bool) error {
	p := map[string]any{"crew": namen}
	if storyteller {
		p["storyteller"] = true
	}
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return w.speichere(b)
}

func (w *webFenster) einladung(text string) (any, error) {
	name := ExtrahiereBegleiterName(text)
	if name == "" {
		return nil, errors.New(w.a.t("Darin steckt kein Begleiter-Name. Kopiere die ganze Einladung aus dem Spiel."))
	}
	var crew []string
	if err := w.imFenster(func() { crew = webEinstellungen(w.a.cfg).Crew }); err != nil {
		return nil, err
	}
	if companion.IstStorytellerName(name) {
		return name, w.crewPatch(crew, true)
	}
	for i, n := range crew {
		if strings.EqualFold(strings.TrimSpace(n), name) {
			return name, nil
		}
		if strings.TrimSpace(n) == "" {
			crew[i] = name
			return name, w.crewPatch(crew, false)
		}
	}
	return nil, errors.New(w.a.t("Alle acht Plätze sind belegt."))
}

// starteSpiel oeffnet das Spiel ueber Steam, wie ein Klick auf „Spielen“.
func (w *webFenster) starteSpiel() error {
	if lokal.SpielLaeuft() {
		return nil
	}
	if _, err := game.FindGameDir(); err != nil {
		return errors.New(w.a.t("Wingvox findet das Spiel nicht. Starte es wie gewohnt."))
	}
	oeffneLink(game.SteamStart)
	return nil
}

// fuehre begleitet die erste Einrichtung: Wingvox merkt selbst, ob das Spiel
// laeuft und wer eingeladen ist, und verbindet kurz nach der letzten Einladung.
// Danach sagt nur noch wacheSpiel, ob das Spiel an ist.
func (w *webFenster) fuehre() {
	a := w.a
	var noetig bool
	if w.imFenster(func() { noetig = a.cfg.BegleiterName == "" }) != nil || !noetig {
		return
	}
	for ; !a.beendet.Load(); time.Sleep(3 * time.Second) {
		var ende, ruhig, ki bool
		if w.imFenster(func() {
			ende = a.web != w || a.istAktiv() || a.starting
			ruhig = !a.testLaeuft && !a.busyLokal && !a.stopping
			ki = fehltZumStart(a.cfg) == ""
		}) != nil || !ruhig {
			continue
		}
		if ende {
			w.setzeSpiel("", "", time.Time{})
			return
		}
		if !lokal.SpielLaeuft() {
			w.setzeSpiel("aus", "", time.Time{})
			continue
		}
		namen, story, err := w.frageSpiel()
		if err != nil {
			w.setzeSpiel("offen", "", time.Time{})
			continue
		}
		neu := strings.Join(namen, ", ")
		w.mu.Lock()
		alt, am := w.gefunden, w.verbindeAm
		w.mu.Unlock()
		if len(namen) == 0 || !ki {
			w.setzeSpiel("bereit", "", time.Time{})
			continue
		}
		if neu != alt {
			if w.crewPatch(namen, story) != nil {
				continue
			}
			am = time.Now().Add(45 * time.Second)
		}
		w.setzeSpiel("bereit", neu, am)
		if time.Now().After(am) {
			if err := w.losfliegen(); err != nil {
				a.ui(func() { a.webFehler = err.Error() })
				w.setzeSpiel("bereit", neu, time.Now().Add(45*time.Second))
			}
		}
	}
}

// wacheSpiel merkt sich, ob das Spiel aus ist, damit die Bruecke den Startknopf
// zeigen kann. Mit verbundener Crew oder ohne sichtbares Fenster ruht das.
func (w *webFenster) wacheSpiel() {
	a := w.a
	for ; !a.beendet.Load(); time.Sleep(3 * time.Second) {
		var ende, ruht bool
		if w.imFenster(func() {
			ende, ruht = a.web != w, a.istAktiv() || a.starting || a.stopping
		}) != nil || w.entladen.Load() {
			continue
		}
		if ende {
			return
		}
		if ruht || lokal.SpielLaeuft() {
			w.setzeSpiel("", "", time.Time{})
		} else {
			w.setzeSpiel("aus", "", time.Time{})
		}
	}
}

func (w *webFenster) setzeSpiel(spiel, gefunden string, am time.Time) {
	w.mu.Lock()
	w.spiel, w.gefunden, w.verbindeAm = spiel, gefunden, am
	w.mu.Unlock()
}

// losfliegen verbindet zum ersten Mal und schaltet das Verbinden von selbst
// ein, damit beim naechsten Spielabend kein Knopf mehr noetig ist.
func (w *webFenster) losfliegen() error {
	if err := w.speichere(json.RawMessage(`{"autostart":true}`)); err != nil {
		return err
	}
	return w.imFenster(func() {
		if !w.a.istAktiv() && !w.a.starting {
			w.a.webFehler = ""
			w.a.starteBegleiter()
		}
	})
}

// frageSpiel fragt den geladenen Spielstand nach eingeladenen Begleitern.
func (w *webFenster) frageSpiel() (namen []string, story bool, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client, _, err := w.a.spielVerbinden(ctx, "")
	if err != nil {
		return nil, false, err
	}
	defer func() { weich(client.Close()) }()
	res, err := client.CallTool(ctx, "pilots", map[string]any{})
	if err != nil || res == nil || res.IsError {
		return nil, false, errors.New(w.a.t("Das Spiel antwortet nicht. Lade deinen Spielstand und suche noch einmal."))
	}
	namen, story = ParsePilotsAntwort(res.Text())
	if len(namen) > 8 {
		namen = namen[:8]
	}
	return namen, story, nil
}

func (w *webFenster) sucheCrew() (any, error) {
	namen, story, err := w.frageSpiel()
	if err != nil {
		return nil, err
	}
	if len(namen) == 0 && !story {
		return nil, errors.New(w.a.t("Im Spiel sind noch keine Begleiter eingeladen. Lade deinen Spielstand und lade sie unter „AI companions“ ein."))
	}
	if len(namen) == 0 {
		if err := w.imFenster(func() { namen = webEinstellungen(w.a.cfg).Crew }); err != nil {
			return nil, err
		}
		return "Storyteller", w.crewPatch(namen, true)
	}
	if err := w.crewPatch(namen, story); err != nil {
		return nil, err
	}
	if story {
		namen = append(namen, "Storyteller")
	}
	return strings.Join(namen, ", "), nil
}

func (w *webFenster) probefunk(frage string) (any, error) {
	a := w.a
	frage = strings.TrimSpace(frage)
	if frage == "" {
		return nil, errors.New(a.t("Bitte gib zuerst eine Frage ein."))
	}
	var cfg config.Config
	if err := w.imFenster(func() { cfg = a.cfg }); err != nil {
		return nil, err
	}
	if cfg.BegleiterName == "" {
		cfg.BegleiterName = "Nova" // Probefunk geht auch ohne Crew
	}
	if fehlt := fehltZumStart(cfg); fehlt != "" {
		return nil, errors.New(fehlt)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	antwort, err := a.testChatFrage(ctx, cfg, frage)
	if err != nil {
		msg := companion.AnbieterFehlerFuer(err, a.aktuSprache()).Error()
		return nil, errors.New(provider.Redact(msg, cfg.Schluessel))
	}
	a.ui(func() {
		a.funkZeile(a.t("Du"), frage)
		a.funkZeile(cfg.BegleiterName, antwort)
	})
	return true, nil
}

func (a *app) funkZeile(pilot, text string) {
	jetzt := time.Now()
	a.guiLogs = append(a.guiLogs, logZeile{Zeit: jetzt.Format("15:04:05"), Text: text, Am: jetzt, Art: "probe", Pilot: pilot})
}

// vergleicheModelle laesst alle geladenen lokalen Modelle dieselben Funkaufgaben
// loesen und stellt das beste ein. Laeuft das Spiel dabei, zeigt der Test
// gleich, ob beides zusammen auf die Grafikkarte passt.
func (w *webFenster) vergleicheModelle() (any, error) {
	a := w.a
	var cfg config.Config
	var belegt bool
	if err := w.imFenster(func() { cfg, belegt = a.cfg, a.istAktiv() || a.starting || a.busyLokal || a.testLaeuft }); err != nil {
		return nil, err
	}
	w.mu.Lock()
	belegt = belegt || w.kiTest != ""
	if !belegt {
		w.kiTest = a.t("Lokale KI wird gestartet …")
	}
	w.mu.Unlock()
	if belegt {
		return nil, errors.New(a.t("Wingvox ist gerade beschäftigt. Versuche es gleich noch einmal."))
	}
	melde := func(text string) { w.mu.Lock(); w.kiTest = text; w.mu.Unlock() }
	defer melde("")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	spielAn := lokal.SpielLaeuft()
	if spielAn {
		// Holt nebenbei die echte Befehlsliste. Ohne Spielstand geht es mit der letzten.
		if client, _, err := a.spielVerbinden(ctx, ""); err == nil {
			weich(client.Close())
		}
	}
	if err := a.lokalInst.StarteMit(ctx, lokalesModell(cfg), a.meldeUmzug()); err != nil {
		return nil, err
	}
	da, err := a.lokalInst.Modelle(ctx)
	if err != nil {
		return nil, err
	}
	tools, echt := kitest.Befehle(a.cfgPath)
	var berichte []kitest.Bericht
	var datei strings.Builder
	fmt.Fprintf(&datei, "Wingvox %s, KI-Test, Spiel laeuft: %v, echte Spielbefehle: %v\n", a.version, spielAn, echt)
	gb, _ := a.grakaDaten()
	fmt.Fprintf(&datei, "Grafikspeicher: %d GB, Modus: %s\n\n", gb, cfg.GrakaSchonen)
	var zeilen []string
	for _, m := range lokal.Katalog {
		if !lokal.ModellVorhanden(da, m.ID) || a.beendet.Load() {
			continue
		}
		name := a.t(m.Anzeige)
		modell := provider.NewOllamaClient("", m.ID, cfg.GrakaSchonen == "leise", nil)
		ordner, err := os.MkdirTemp("", "wingvox-kitest")
		if err != nil {
			return nil, err
		}
		melde(a.t("%s wird geladen …", name))
		anteil, bekannt := 0, false
		b, err := kitest.Pruefe(ctx, m.ID, modell, cfg, tools, ordner, func(nr, von int) {
			melde(a.t("%s: Aufgabe %d von %d", name, nr, von))
			if nr == 2 {
				anteil, bekannt = a.lokalInst.GrakaAnteil(ctx)
			}
		})
		weich(os.RemoveAll(ordner))
		weich(modell.Entlade(ctx))
		if err != nil {
			return nil, err
		}
		berichte = append(berichte, b)
		datei.WriteString(b.Zeilen())
		zeile := a.t("%s: %d von %d richtig, Antwort nach etwa %.0f Sekunden", name, b.Treffer(), kitest.Anzahl(), b.Mittel())
		if b.Abbruch != "" {
			zeile = a.t("%s: zu langsam oder gestört, abgebrochen", name)
		}
		if bekannt {
			zeile += a.t(", %d %% auf der Grafikkarte", anteil)
			fmt.Fprintf(&datei, "  auf der Grafikkarte: %d %%\n", anteil)
		}
		zeilen = append(zeilen, zeile)
		datei.WriteString("\n")
	}
	if len(berichte) == 0 {
		return nil, errors.New(a.t("Es ist noch kein lokales Modell geladen. Lade zuerst eines herunter."))
	}
	bester := berichte[0]
	for _, b := range berichte[1:] {
		if kitest.Besser(b, bester) {
			bester = b
		}
	}
	if bester.Abbruch == "" && bester.Mittel() <= 20 {
		j, _ := json.Marshal(map[string]string{"modell": bester.Modell})
		if cfg.Anbieter == "ollama" {
			if err := w.speichere(j); err != nil {
				return nil, err
			}
		}
		m, _ := lokal.ModellNachID(bester.Modell)
		zeilen = append(zeilen, "", a.t("Am besten passt %s. Wingvox benutzt es ab jetzt für die lokale KI.", a.t(m.Anzeige)))
	} else {
		zeilen = append(zeilen, "", a.t("Auf diesem PC ist die lokale KI zu langsam. Unter KI kannst du stattdessen einen Dienst im Internet wählen."))
	}
	if !spielAn {
		zeilen = append(zeilen, a.t("Tipp: Starte vorher das Spiel. Dann siehst du, ob beides zusammen flüssig läuft."))
	}
	pfad := filepath.Join(filepath.Dir(a.cfgPath), "ki-test.txt")
	if tools, err := json.Marshal(tools); err == nil && echt {
		datei.WriteString("Befehle des Spiels:\n" + string(tools) + "\n")
	}
	if err := os.WriteFile(pfad, []byte(datei.String()), 0o600); err == nil {
		zeilen = append(zeilen, a.t("Alle Einzelheiten stehen in %s.", pfad))
	}
	return strings.Join(zeilen, "\n"), nil
}

func (w *webFenster) hilfe() (any, error) {
	a := w.a
	var pruefung hilfe.Pruefung
	if err := w.imFenster(func() {
		cfg := a.cfg
		var err error
		if fehlt := fehltZumStart(cfg); fehlt != "" {
			err = errors.New(fehlt)
		}
		pruefung = a.baueHilfePruefung(cfg, err)
	}); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	e := hilfe.FuehreAus(ctx, pruefung, func(int, hilfe.Schritt) {})
	var zeilen []string
	for _, s := range e.Schritte {
		zeilen = append(zeilen, s.Zeile())
	}
	if e.AllesBereit {
		zeilen = append(zeilen, a.t("Alles bereit."))
	} else {
		zeilen = append(zeilen, a.t("Es fehlt noch: %s", e.FehlenderSchritt))
	}
	return strings.Join(zeilen, "\n"), nil
}
