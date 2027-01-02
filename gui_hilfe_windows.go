//go:build windows

package main

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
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
)

// ---------- Automatischer Start bei Spielstart ----------

func (a *app) starteSpielWache() {
	if a.spielWache == nil {
		a.spielWache = spielwache.Neu(lokal.SpielLaeuft)
	}
	a.spielWache.SetzeAktiv(a.cfg.AutostartSpiel)
	if a.cfg.AutostartSpiel && !a.istAktiv() && !a.starting {
		a.warteAufSpiel = true
		a.setzeStatus(a.t("Warte auf Spielstart …"))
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
	default:
		if a.warteAufSpiel && !a.istAktiv() && !a.starting && !a.stopping && lokal.SpielLaeuft() {
			a.ui(func() {
				if a.beendet.Load() || !a.warteAufSpiel || a.istAktiv() || a.starting || a.stopping {
					return
				}
				a.starteBegleiterMit(true)
			})
		}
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
				a.setzeStatus(a.t("Warte auf den nächsten Spielstart …"))
				a.aktualisiereTrayStatus()
			}
		})
	}
}

// ---------- Protokoll-Datei ----------

func (a *app) oeffneProtokollDatei() {
	pfad := protokoll.Pfad(filepath.Dir(a.cfgPath))
	if a.logDatei != nil {
		weich(a.logDatei.Schreibe(a.t("Protokolldatei geöffnet.")))
	}
	if err := exec.Command("notepad.exe", pfad).Start(); err != nil {
		a.meldeFehler(a.t("Die Protokolldatei konnte nicht geöffnet werden: %s", err.Error()))
	}
}

// ---------- Probefunk ----------

// testChatSystemAnweisung ist die kurze, feste System-Anweisung fuer den
// Test-Chat: Rolle wie im Spielbetrieb, aber ohne Werkzeuge und ohne Spiel.
func (a *app) testChatSystemAnweisung() string {
	if a.aktuSprache() == "en" {
		return "You are a crew member in the game GALAXY UNWRITTEN talking to the player over ship radio. Answer the question in one to three sentences, in character, and end with your last fact. No game tools are available here."
	}
	return "Du bist ein Crewmitglied im Spiel GALAXY UNWRITTEN und sprichst mit dem Spieler über Bordfunk. Antworte auf die Frage in ein bis drei Sätzen, in deiner Rolle, und ende mit deiner letzten Tatsache. Hier stehen keine Spielwerkzeuge zur Verfügung."
}

// testChatFrage schickt eine einzelne Anfrage an das gewaehlte Modell, ohne
// Spiel, ohne Werkzeuge und mit kurzer fester System-Anweisung.
func (a *app) testChatFrage(ctx context.Context, cfg config.Config, frage string) (string, error) {
	if istQwen4(cfg) && !a.qwen4.Laeuft() {
		defer a.qwen4.Stop() // nur fuer diese Frage
	}
	model, err := a.modellBauen(ctx, cfg)
	if err != nil {
		return "", err
	}
	antwort, err := model.Chat(ctx, provider.Request{
		System:    a.testChatSystemAnweisung(),
		Messages:  []provider.Message{{Role: "user", Content: frage}},
		MaxTokens: 400,
	})
	if err != nil {
		return "", err
	}
	text := ""
	if antwort != nil {
		// Gleicher Filter wie im Spiel, damit der Test zeigt, was man spaeter hoert.
		text = companion.Funkspruch(antwort.Text, cfg.BegleiterName)
	}
	if text == "" {
		text = a.t("(leere Antwort)")
	}
	return text, nil
}

func (a *app) uebernehmeAnfrageStand(anzahl int) {
	if anzahl <= 0 {
		return
	}
	a.cfg.AnfragenDatum = time.Now().Format("2006-01-02")
	a.cfg.AnfragenHeute = anzahl
	a.aktSnap.AnfragenHeute = anzahl
}

// ---------- Erste Hilfe ("Etwas klappt nicht?") ----------

func (a *app) lokalModellBereit(ctx context.Context, cfg config.Config) error {
	if istQwen4(cfg) && lokal.Qwen4Da() {
		return nil
	}
	if !a.lokalInst.Erreichbar(ctx) {
		return errors.New(a.t("Die lokale Ollama-Instanz läuft gerade nicht."))
	}
	modelle, err := a.lokalInst.Modelle(ctx)
	if err != nil {
		return errors.New(a.t("Die lokale Ollama-Instanz antwortet nicht auf die Modellliste."))
	}
	modell := strings.TrimSpace(cfg.Modell)
	if modell == "" {
		modell = lokal.StandardModell().ID
	}
	if slices.Contains(modelle, modell) {
		return nil
	}
	return errors.New(a.t("Das lokale Modell %s ist noch nicht eingerichtet.", modell))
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
		_, err := a.testChatFrage(ctx, cfg, "Antworte nur mit OK.")
		if err != nil {
			miniErr = errors.New(provider.Redact(companion.AnbieterFehlerFuer(err, a.aktuSprache()).Error(), cfg.Schluessel))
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
				return errors.New(a.t("Die lokale Ollama-Instanz läuft gerade nicht."))
			}
			return nil
		},
		LokalNeuStarten: func(ctx context.Context) error {
			a.lokalInst.Stop()
			if err := a.lokalInst.StarteMit(ctx, lokalesModell(cfg), a.meldeUmzug()); err != nil {
				return err
			}
			if !a.lokalInst.Erreichbar(ctx) {
				return errors.New(a.t("Die lokale Ollama-Instanz antwortet nach dem Neustart nicht."))
			}
			a.ui(func() { a.protokolliere(a.t("Ollama-Instanz neu gestartet.")) })
			return nil
		},
		VerbindungTest: verbindung,
	}
}
