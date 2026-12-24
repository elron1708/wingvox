package selftest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"galaxyspar/internal/config"
	"galaxyspar/internal/hilfe"
	"galaxyspar/internal/protokoll"
	"galaxyspar/internal/spielwache"
	"galaxyspar/internal/texte"
)

// runNachtrag2 prueft die Punkte 6 bis 15 aus NACHTRAG-2 (Anleitung,
// Protokolldatei, Ein-Klick-Einrichtung, Auto-Start, Test-Chat, Erste Hilfe).
func runNachtrag2(tmp string, ok func(string)) error {
	fail := func(format string, args ...any) error {
		return fmt.Errorf(format, args...)
	}

	de := texte.Anleitung("de")
	en := texte.Anleitung("en")
	for _, abschnitt := range []string{
		"Anleitung für deine lokale KI",
		"Anbieter-Vergleich",
		"feinabgestimmt für das Spiel",
		"Lokale KI einrichten (kostenlos, ohne Konto)",
		"Protokoll",
		"Automatisch starten",
		"Begleiter testen",
		"Geht nicht? Hier prüfen",
	} {
		if !strings.Contains(de, abschnitt) {
			return fail("DE-Anleitung enthaelt %q nicht", abschnitt)
		}
	}
	for _, abschnitt := range []string{
		"Guide to your local AI",
		"Provider comparison",
		"fine-tuned for the game",
		"Set up local AI (free, no account)",
		"Log file",
		"Start automatically",
		"Test companion",
		"Not working? Check here",
	} {
		if !strings.Contains(en, abschnitt) {
			return fail("EN-Anleitung enthaelt %q nicht", abschnitt)
		}
	}
	if strings.Contains(de, "q8_0") || strings.Contains(de, "keep_alive") {
		return fail("DE-Anleitung enthaelt noch Technik-Kauderwelsch (q8_0/keep_alive)")
	}
	ok("Anleitung DE/EN: lokale KI, Anbieter-Vergleich, Optimierungen, Protokoll, Test-Chat, Erste Hilfe")

	for _, name := range []string{"ANLEITUNG.md", "ANLEITUNG-EN.md"} {
		var inhalt []byte
		var err error
		for _, pfad := range []string{name, filepath.Join("programm", name), filepath.Join("..", name)} {
			if inhalt, err = os.ReadFile(pfad); err == nil {
				break
			}
		}
		if err != nil {
			return fail("%s nicht lesbar: %v", name, err)
		}
		text := string(inhalt)
		if name == "ANLEITUNG.md" {
			for _, s := range []string{"Anleitung für deine lokale KI", "Anbieter-Vergleich", "Lokale KI einrichten (kostenlos, ohne Konto)", "Geht nicht? Hier prüfen", "feinabgestimmt"} {
				if !strings.Contains(text, s) {
					return fail("%s enthaelt %q nicht", name, s)
				}
			}
		} else {
			for _, s := range []string{"Guide to your local AI", "Provider comparison", "Set up local AI (free, no account)", "Not working? Check here", "fine-tuned"} {
				if !strings.Contains(text, s) {
					return fail("%s enthaelt %q nicht", name, s)
				}
			}
		}
	}
	ok("ANLEITUNG.md und ANLEITUNG-EN.md enthalten die neuen grossen Abschnitte")

	// Protokoll-Datei: schreiben, Schluessel entfernen, Rotation bei 1 MB -> .alt
	logPfad := protokoll.Pfad(tmp)
	logger := protokoll.Neu(logPfad)
	if err := logger.Schreibe("Teste Anfrage mit Schluessel sk-ant-abcdefghijklmnopqrstuvwxyz1234567890ABCDEF"); err != nil {
		return fail("Protokoll schreiben: %v", err)
	}
	roh, err := os.ReadFile(logPfad)
	if err != nil {
		return fail("Protokoll nicht lesbar: %v", err)
	}
	if strings.Contains(string(roh), "sk-ant-abcdefghijklmnopqrstuvwxyz1234567890ABCDEF") {
		return fail("Protokoll enthaelt den API-Schluessel im Klartext")
	}
	if !strings.Contains(string(roh), "[") || !strings.Contains(string(roh), "Teste Anfrage") {
		return fail("Protokoll enthaelt keinen Zeitstempel/Text: %q", string(roh))
	}
	altPfad := strings.TrimSuffix(logPfad, ".txt") + ".alt"
	_ = os.Remove(altPfad)
	gross := strings.Repeat("x", 1024*1024)
	if err := os.WriteFile(logPfad, []byte(gross), 0o644); err != nil {
		return fail("grosses Protokoll anlegen: %v", err)
	}
	if err := logger.Schreibe("nach Rotation"); err != nil {
		return fail("Protokoll Rotation: %v", err)
	}
	if _, err := os.Stat(altPfad); err != nil {
		return fail("alte Protokolldatei wurde nicht nach %s rotiert: %v", altPfad, err)
	}
	neuInhalt, err := os.ReadFile(logPfad)
	if err != nil || !strings.Contains(string(neuInhalt), "nach Rotation") || len(neuInhalt) > 4096 {
		return fail("Protokoll nach Rotation falsch (Laenge %d, err %v)", len(neuInhalt), err)
	}
	ok("Protokoll-Datei: Zeitstempel, Schluessel entfernt, Rotation bei 1 MB nach .alt")

	// Konfiguration: neue Schalter ueberstehen Speichern/Laden.
	cfgPfad := filepath.Join(tmp, "cfg-nachtrag.json")
	cfg := config.Default()
	cfg.AutostartSpiel = true
	cfg.LokalEingerichtet = true
	if err := config.Save(cfgPfad, cfg); err != nil {
		return fail("Config speichern: %v", err)
	}
	geladen, err := config.Load(cfgPfad)
	if err != nil {
		return fail("Config laden: %v", err)
	}
	if !geladen.AutostartSpiel || !geladen.LokalEingerichtet {
		return fail("AutostartSpiel/LokalEingerichtet gingen beim Speichern verloren")
	}
	ok("Konfiguration: AutostartSpiel und LokalEingerichtet werden gespeichert")

	// Auto-Start-Wache: startet bei Spielstart, stoppt bei Spielende (auch ohne manuellen Stopp).
	laeuft := false
	w := spielwache.Neu(func() bool { return laeuft })
	if w.Pruefe() != spielwache.Nichts {
		return fail("inaktive Wache darf nichts melden")
	}
	w.SetzeAktiv(true)
	if w.Pruefe() != spielwache.Nichts {
		return fail("ohne Spiel darf die Wache nicht starten")
	}
	laeuft = true
	if w.Pruefe() != spielwache.BegleiterStarten {
		return fail("Spielstart wurde nicht erkannt")
	}
	if w.Pruefe() != spielwache.Nichts {
		return fail("Spielstart darf nur einmal starten")
	}
	laeuft = false
	if w.Pruefe() != spielwache.BegleiterStoppen {
		return fail("Spielende muss den automatisch gestarteten Begleiter trennen")
	}
	if w.Pruefe() != spielwache.Nichts {
		return fail("Spielende darf nur einmal stoppen")
	}
	ok("Auto-Start: Start bei Spielstart, Trennung bei Spielende, Schalter wirkt")

	// Erste Hilfe: Pruefschritte der Reihe nach, Reparatur und klare Ansage.
	var reihenfolge []string
	lokalLaeuft := false
	p := hilfe.Pruefung{
		LokalModus: true,
		SpielFinden: func() (string, error) {
			reihenfolge = append(reihenfolge, "spiel")
			return `C:\Spiel`, nil
		},
		SchluesselTest: func(context.Context) error {
			reihenfolge = append(reihenfolge, "schluessel")
			return nil
		},
		ModellTest: func(context.Context) error {
			reihenfolge = append(reihenfolge, "modell")
			if !lokalLaeuft {
				return fmt.Errorf("modell braucht ollama")
			}
			return nil
		},
		LokalPruefen: func(context.Context) error {
			reihenfolge = append(reihenfolge, "lokal")
			if !lokalLaeuft {
				return fmt.Errorf("ollama aus")
			}
			return nil
		},
		LokalNeuStarten: func(context.Context) error {
			reihenfolge = append(reihenfolge, "neustart")
			lokalLaeuft = true
			return nil
		},
		VerbindungTest: func(context.Context) error {
			reihenfolge = append(reihenfolge, "verbindung")
			return nil
		},
	}
	erg := hilfe.FuehreAus(context.Background(), p, nil)
	erwartet := []string{"spiel", "modell", "lokal", "neustart", "lokal", "modell", "verbindung"}
	if len(reihenfolge) != len(erwartet) {
		return fail("Erste-Hilfe-Reihenfolge falsch: %v", reihenfolge)
	}
	for i := range erwartet {
		if reihenfolge[i] != erwartet[i] {
			return fail("Erste-Hilfe-Reihenfolge falsch: %v", reihenfolge)
		}
	}
	if !erg.AllesBereit {
		return fail("Erste Hilfe muesste nach erfolgreicher Reparatur 'Alles bereit' melden: %+v", erg)
	}
	// Fehlendes Modell wird klar benannt.
	fehlt := hilfe.FuehreAus(context.Background(), hilfe.Pruefung{
		SpielFinden:    func() (string, error) { return `C:\Spiel`, nil },
		SchluesselTest: func(context.Context) error { return nil },
		ModellTest:     func(context.Context) error { return fmt.Errorf("modell fehlt") },
		VerbindungTest: func(context.Context) error { return nil },
	}, nil)
	if fehlt.AllesBereit || !strings.Contains(fehlt.FehlenderSchritt, "Modell") {
		return fail("Erste Hilfe meldet falschen fehlenden Schritt: %+v", fehlt)
	}
	ok("Erste Hilfe: Pruefschritte der Reihe nach, Reparatur, klare Ansage des fehlenden Schritts")

	// Uebersetzungen fuer die neuen Oberflaechen-Texte vorhanden.
	for _, schluessel := range []string{
		"Lokale KI einrichten (kostenlos, ohne Konto)",
		"Lokale KI ist eingerichtet",
		"Automatisch starten, wenn Galaxy Unwritten startet",
		"Automatisch verbunden",
		"Geht nicht? Hier prüfen",
		"Begleiter testen",
		"Antwort erscheint hier. Fragen zählen beim Tageszähler mit.",
		"Alles bereit.",
		"Es fehlt noch: %s",
		"Prüfung läuft …",
		"Spiel gefunden?",
		"Schlüssel gültig? (Mini-Testanfrage)",
		"Modell/Anbieter erreichbar?",
		"Lokale KI läuft? (nur Lokal-Modus)",
		"Verbindung zum Spiel?",
		"Lokale KI läuft (falls Lokal-Modus)?",
	} {
		if texte.T("en", schluessel) == schluessel {
			return fail("englische Uebersetzung fehlt fuer %q", schluessel)
		}
	}
	ok("Englische Uebersetzungen fuer alle neuen Oberflaechen-Texte vorhanden")
	return nil
}
