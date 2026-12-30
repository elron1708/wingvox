package selftest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"

	"galaxyspar/internal/texte"
	"galaxyspar/internal/updatecheck"
	"galaxyspar/internal/updater"
)

// runUpdater prueft Versionsvergleich, Pruefsummen, Austausch, Aufraeumen und
// Rueckrollung des Selbst-Updates gegen Testdateien in einem Temp-Ordner.
func runUpdater(basis string, ok func(string)) error {
	fail := func(format string, args ...any) error {
		return fmt.Errorf(format, args...)
	}

	// --- Versionsvergleich: neuer / gleich / aelter ---
	vergleiche := []struct {
		kandidat string
		aktuell  string
		erwartet bool
	}{
		{"v1.2.0", "1.1.1", true},
		{"1.2.0", "v1.2.0", false},
		{"1.1.1", "1.2.0", false},
		{"v2.0.0", "1.9.9", true},
	}
	for _, f := range vergleiche {
		got, err := updatecheck.VersionGroesser(f.kandidat, f.aktuell)
		if err != nil {
			return fail("Versionsvergleich %q/%q: %v", f.kandidat, f.aktuell, err)
		}
		if got != f.erwartet {
			return fail("Versionsvergleich %q > %q: erwartet %v, kam %v", f.kandidat, f.aktuell, f.erwartet, got)
		}
	}
	ok("Selbst-Update: Versionsvergleich (neuer/gleich/aelter) korrekt")

	// --- Pruefsumme: stimmig / abweichend ---
	upDir := filepath.Join(basis, "updater")
	mussOrdner(io.Discard, upDir)
	probe := filepath.Join(upDir, "probe.bin")
	probeInhalt := []byte("wingvox-selftest-pruefsumme")
	if err := os.WriteFile(probe, probeInhalt, 0o644); err != nil {
		return err
	}
	summe := sha256.Sum256(probeInhalt)
	richtig := hex.EncodeToString(summe[:])
	if got, err := updater.ParsePruefsumme(richtig + "  Wingvox.exe\n"); err != nil || got != richtig {
		return fail("Pruefsumme konnte nicht gelesen werden: %q (%v)", got, err)
	}
	if err := updater.PruefePruefsumme(probe, richtig+"  Wingvox.exe\n"); err != nil {
		return fail("Stimmige Pruefsumme wurde abgelehnt: %v", err)
	}
	falsch := strings.Repeat("0", 64)
	if err := updater.PruefePruefsumme(probe, falsch+"  Wingvox.exe\n"); err == nil {
		return fail("Abweichende Pruefsumme wurde akzeptiert")
	}
	ok("Selbst-Update: Pruefsummen-Pruefung (stimmig akzeptiert, abweichend abgelehnt)")

	// --- Kompletter Tausch-Ablauf inkl. Aufraeumen beim naechsten Start ---
	altInhalt := []byte("alte-wingvox-exe")
	neuInhalt := []byte("neue-wingvox-exe")
	zielDir := filepath.Join(upDir, "ziel")
	quelleDir := filepath.Join(upDir, "quelle")
	mussOrdner(io.Discard, zielDir)
	mussOrdner(io.Discard, quelleDir)
	exePfad := filepath.Join(zielDir, updater.ExeName)
	if err := os.WriteFile(exePfad, altInhalt, 0o755); err != nil {
		return err
	}
	quellePfad := filepath.Join(quelleDir, updater.ExeName)
	if err := os.WriteFile(quellePfad, neuInhalt, 0o755); err != nil {
		return err
	}
	var meldungen []string
	logf := func(format string, args ...any) {
		meldungen = append(meldungen, fmt.Sprintf(format, args...))
	}
	if err := updater.Tausche(exePfad, quellePfad, logf); err != nil {
		return fail("Austausch der Test-exe fehlgeschlagen: %v", err)
	}
	got, err := os.ReadFile(exePfad)
	if err != nil || string(got) != string(neuInhalt) {
		return fail("Nach dem Tausch liegt nicht die neue exe am Originalplatz: %q (%v)", got, err)
	}
	sicherung := exePfad + updater.SicherungEndung
	gotAlt, err := os.ReadFile(sicherung)
	if err != nil || string(gotAlt) != string(altInhalt) {
		return fail("Alte exe liegt nicht als %s vor: %q (%v)", filepath.Base(sicherung), gotAlt, err)
	}
	if !updater.RaeumeAlteSicherungAuf(exePfad, logf) {
		return fail("Alte Sicherung wurde beim naechsten Start nicht entfernt")
	}
	if _, err := os.Stat(sicherung); !os.IsNotExist(err) {
		return fail("Alte Sicherung ist nach dem Aufraeumen noch vorhanden")
	}
	gefunden := false
	for _, m := range meldungen {
		if strings.Contains(m, "[Updater]") && strings.Contains(m, "Alte Sicherung Wingvox.exe.alt entfernt") {
			gefunden = true
		}
	}
	if !gefunden {
		return fail("Startmeldung ueber entfernte Sicherung fehlt: %v", meldungen)
	}
	ok("Selbst-Update: Tausch inkl. Wingvox.exe.alt und Aufraeumen beim naechsten Start")

	// --- Vollstaendiger Download + Pruefsumme + Tausch + Start ---
	istNeu := []byte("release-wingvox-exe-neu")
	summeNeu := sha256.Sum256(istNeu)
	summeText := hex.EncodeToString(summeNeu[:]) + "  Wingvox.exe\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/Wingvox.exe":
			_, _ = w.Write(istNeu)
		case "/pruefsumme.txt":
			_, _ = w.Write([]byte(summeText))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	ziel2 := filepath.Join(upDir, "ziel2")
	mussOrdner(io.Discard, ziel2)
	exe2 := filepath.Join(ziel2, updater.ExeName)
	if err := os.WriteFile(exe2, altInhalt, 0o755); err != nil {
		return err
	}
	rel := updatecheck.Release{
		Version:       "v9.9.9",
		NeuerAls:      true,
		ExeURL:        srv.URL + "/Wingvox.exe",
		PruefsummeURL: srv.URL + "/pruefsumme.txt",
	}
	gestartet := 0
	var startArgs []string
	starteOK := func(pfad string, args []string) error {
		gestartet++
		startArgs = append([]string(nil), args...)
		if pfad != exe2 {
			return fmt.Errorf("falscher Startpfad: %s", pfad)
		}
		return nil
	}
	if err := updater.Installiere(context.Background(), exe2, rel, srv.Client(), logf, starteOK, []string{"--test"}); err != nil {
		return fail("Vollstaendiger Update-Ablauf fehlgeschlagen: %v", err)
	}
	if gestartet != 1 || len(startArgs) != 1 || startArgs[0] != "--test" {
		return fail("Neue Version wurde nicht korrekt gestartet: %d %v", gestartet, startArgs)
	}
	got, err = os.ReadFile(exe2)
	if err != nil || string(got) != string(istNeu) {
		return fail("Neue Release-exe wurde nicht installiert: %q (%v)", got, err)
	}
	if _, err := os.Stat(exe2 + updater.SicherungEndung); err != nil {
		return fail("Sicherung fehlt nach erfolgreichem Update: %v", err)
	}
	_ = updater.RaeumeAlteSicherungAuf(exe2, logf)
	ok("Selbst-Update: Download, Pruefsumme, Tausch und Start der neuen Version")

	// --- Rueckrollung, wenn die neue Version nicht startet ---
	ziel3 := filepath.Join(upDir, "ziel3")
	mussOrdner(io.Discard, ziel3)
	exe3 := filepath.Join(ziel3, updater.ExeName)
	if err := os.WriteFile(exe3, altInhalt, 0o755); err != nil {
		return err
	}
	starteFehler := func(string, []string) error { return fmt.Errorf("Start absichtlich fehlgeschlagen") }
	if err := updater.Installiere(context.Background(), exe3, rel, srv.Client(), logf, starteFehler, nil); err == nil {
		return fail("Update mit fehlgeschlagenem Start haette abbrechen muessen")
	}
	got, err = os.ReadFile(exe3)
	if err != nil || string(got) != string(altInhalt) {
		return fail("Rueckrollung hat die alte exe nicht wiederhergestellt: %q (%v)", got, err)
	}
	if _, err := os.Stat(exe3 + updater.SicherungEndung); !os.IsNotExist(err) {
		return fail("Sicherung liegt nach der Rueckrollung noch vor")
	}
	ok("Selbst-Update: Rueckrollung bei fehlgeschlagenem Start (alte exe wiederhergestellt)")

	// --- Abweichende Pruefsumme im vollstaendigen Ablauf: Abbruch + Log ---
	ziel4 := filepath.Join(upDir, "ziel4")
	mussOrdner(io.Discard, ziel4)
	exe4 := filepath.Join(ziel4, updater.ExeName)
	if err := os.WriteFile(exe4, altInhalt, 0o755); err != nil {
		return err
	}
	relFalsch := rel
	relFalsch.PruefsummeURL = srv.URL + "/falsche-pruefsumme.txt"
	srvFalsch := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/Wingvox.exe":
			_, _ = w.Write(istNeu)
		case "/falsche-pruefsumme.txt":
			_, _ = w.Write([]byte(falsch + "  Wingvox.exe\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srvFalsch.Close()
	relFalsch.ExeURL = srvFalsch.URL + "/Wingvox.exe"
	relFalsch.PruefsummeURL = srvFalsch.URL + "/falsche-pruefsumme.txt"
	starteNicht := func(string, []string) error {
		return fmt.Errorf("darf bei falscher Pruefsumme nicht starten")
	}
	var fehlerLogs []string
	logfFehler := func(format string, args ...any) {
		fehlerLogs = append(fehlerLogs, fmt.Sprintf(format, args...))
	}
	if err := updater.Installiere(context.Background(), exe4, relFalsch, srvFalsch.Client(), logfFehler, starteNicht, nil); err == nil {
		return fail("Update mit abweichender Pruefsumme haette abbrechen muessen")
	}
	got, err = os.ReadFile(exe4)
	if err != nil || string(got) != string(altInhalt) {
		return fail("Alte exe wurde bei Pruefsummenfehler veraendert: %q (%v)", got, err)
	}
	hatMeldung := false
	for _, m := range fehlerLogs {
		if strings.Contains(m, "[Updater]") && strings.Contains(m, "Prüfsumme") {
			hatMeldung = true
		}
	}
	if !hatMeldung {
		return fail("Pruefsummenfehler wurde nicht mit [Updater] protokolliert: %v", fehlerLogs)
	}
	ok("Selbst-Update: abweichende Pruefsumme bricht ab, alte exe bleibt, Fehler protokolliert")

	// --- Schalter-Texte ---
	for _, schluessel := range []string{
		"Automatische Updates",
		"Wingvox wurde auf Version %s aktualisiert.",
		"Automatisches Update fehlgeschlagen: %s Deine aktuelle Version %s läuft weiter.",
	} {
		if texte.T("en", schluessel) == schluessel {
			return fail("englische Uebersetzung fehlt fuer %q", schluessel)
		}
	}
	return nil
}
