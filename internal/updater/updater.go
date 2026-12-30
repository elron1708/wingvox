// Package updater laedt eine neuere Wingvox.exe, prueft ihre SHA-256-Summe
// und tauscht die laufende Programmdatei sicher aus.
package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"galaxyspar/internal/updatecheck"
)

const (
	// SicherungEndung ist die Endung der alten Programmdatei waehrend des Tauschs.
	SicherungEndung = ".alt"
	// PruefsummeName ist der Dateiname der Pruefsumme im Release.
	PruefsummeName = "pruefsumme.txt"
	// ExeName ist der Name der Windows-Programmdatei im Release.
	ExeName = "Wingvox.exe"

	maxDownloadGroesse   = 300 << 20 // 300 MB Obergrenze fuer die exe
	maxPruefsummeGroesse = 256 << 10
)

// Logger nimmt bereits mit "[Updater]" gepraefixte Meldungen entgegen.
type Logger func(format string, args ...any)

func melde(logf Logger, format string, args ...any) {
	if logf != nil {
		logf("[Updater] "+format, args...)
	}
}

// ParsePruefsumme liest die erste SHA-256-Hexsumme aus pruefsumme.txt.
// Unterstuetzt sowohl "hash  Wingvox.exe" als auch eine reine Hashzeile.
func ParsePruefsumme(inhalt string) (string, error) {
	for _, zeile := range strings.Split(inhalt, "\n") {
		zeile = strings.TrimSpace(strings.TrimPrefix(zeile, "\ufeff"))
		if zeile == "" || strings.HasPrefix(zeile, "#") {
			continue
		}
		felder := strings.Fields(zeile)
		if len(felder) == 0 {
			continue
		}
		kandidat := strings.TrimPrefix(strings.ToLower(felder[0]), "\\")
		// Auch das BSD-Format "SHA256 (datei) = <hash>" akzeptieren.
		if len(kandidat) != sha256.Size*2 && len(felder) >= 3 && felder[len(felder)-2] == "=" {
			kandidat = strings.TrimPrefix(strings.ToLower(felder[len(felder)-1]), "\\")
		}
		if len(kandidat) != sha256.Size*2 {
			continue
		}
		if _, err := hex.DecodeString(kandidat); err != nil {
			continue
		}
		return kandidat, nil
	}
	return "", errors.New("pruefsumme.txt enthaelt keine gueltige SHA-256-Summe")
}

// PruefePruefsumme berechnet die SHA-256-Summe der Datei und vergleicht sie
// mit dem Inhalt von pruefsumme.txt.
func PruefePruefsumme(datei, inhalt string) error {
	erwartet, err := ParsePruefsumme(inhalt)
	if err != nil {
		return err
	}
	erhalten, err := DateiPruefsumme(datei)
	if err != nil {
		return fmt.Errorf("SHA-256 konnte nicht berechnet werden: %w", err)
	}
	if erhalten != erwartet {
		return fmt.Errorf("Prüfsumme stimmt nicht überein (erwartet %s, erhalten %s)", erwartet, erhalten)
	}
	return nil
}

// DateiPruefsumme liefert die SHA-256-Summe einer Datei als Kleinbuchstaben-Hex.
func DateiPruefsumme(datei string) (string, error) {
	f, err := os.Open(datei)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// RaeumeAlteSicherungAuf entfernt eine beim Update liegengebliebene
// Wingvox.exe.alt beim Start der neuen Version. Auf Windows kann die alte
// Instanz die Datei noch kurz geoeffnet halten; deshalb wird kurz gewartet.
// Rueckgabe true bedeutet: eine alte Sicherung wurde erkannt und entfernt.
func RaeumeAlteSicherungAuf(exe string, logf Logger) bool {
	if strings.TrimSpace(exe) == "" {
		return false
	}
	sicherung := exe + SicherungEndung
	if _, err := os.Stat(sicherung); err != nil {
		return false
	}
	var err error
	for versuch := 0; versuch < 50; versuch++ {
		err = os.Remove(sicherung)
		if err == nil {
			melde(logf, "Alte Sicherung %s entfernt", filepath.Base(sicherung))
			return true
		}
		if os.IsNotExist(err) {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
	melde(logf, "Alte Sicherung %s konnte nicht entfernt werden: %v", filepath.Base(sicherung), err)
	return false
}

// Tausche ersetzt exe durch neu. Die bisherige exe wandert zuerst nach
// exe+".alt"; schlaegt das Einsetzen der neuen Datei fehl, wird die alte
// Programmdatei sofort wiederhergestellt.
func Tausche(exe, neu string, logf Logger) error {
	if strings.TrimSpace(exe) == "" || strings.TrimSpace(neu) == "" {
		return errors.New("Dateipfad fuer den Austausch fehlt")
	}
	exe = filepath.Clean(exe)
	neu = filepath.Clean(neu)
	ordner := filepath.Dir(exe)

	// Erst in denselben Ordner wie die Ziel-exe kopieren, damit das
	// abschliessende Umbenennen nicht an Laufwerksgrenzen scheitert.
	staging, err := os.CreateTemp(ordner, ".wingvox-neu-*")
	if err != nil {
		melde(logf, "Austausch fehlgeschlagen: neue Programmdatei kann nicht vorbereitet werden: %v", err)
		return fmt.Errorf("neue Programmdatei kann nicht vorbereitet werden: %w", err)
	}
	stagingPfad := staging.Name()
	stagingOK := false
	defer func() {
		if !stagingOK {
			_ = os.Remove(stagingPfad)
		}
	}()
	in, err := os.Open(neu)
	if err != nil {
		_ = staging.Close()
		melde(logf, "Austausch fehlgeschlagen: neue Programmdatei nicht lesbar: %v", err)
		return fmt.Errorf("neue Programmdatei nicht lesbar: %w", err)
	}
	_, cpErr := io.Copy(staging, in)
	_ = in.Close()
	syncErr := staging.Sync()
	closeErr := staging.Close()
	if cpErr != nil {
		melde(logf, "Austausch fehlgeschlagen: neue Programmdatei konnte nicht kopiert werden: %v", cpErr)
		return fmt.Errorf("neue Programmdatei konnte nicht kopiert werden: %w", cpErr)
	}
	if syncErr != nil {
		melde(logf, "Austausch fehlgeschlagen: neue Programmdatei konnte nicht gesichert werden: %v", syncErr)
		return fmt.Errorf("neue Programmdatei konnte nicht gesichert werden: %w", syncErr)
	}
	if closeErr != nil {
		melde(logf, "Austausch fehlgeschlagen: neue Programmdatei konnte nicht geschrieben werden: %v", closeErr)
		return fmt.Errorf("neue Programmdatei konnte nicht geschrieben werden: %w", closeErr)
	}
	_ = os.Chmod(stagingPfad, 0o755)

	sicherung := exe + SicherungEndung
	if err := os.Remove(sicherung); err != nil && !os.IsNotExist(err) {
		melde(logf, "Austausch fehlgeschlagen: alte Sicherung %s ist nicht entfernbar: %v", filepath.Base(sicherung), err)
		return fmt.Errorf("alte Sicherung %s ist nicht entfernbar: %w", filepath.Base(sicherung), err)
	}
	if err := os.Rename(exe, sicherung); err != nil {
		melde(logf, "Austausch fehlgeschlagen: laufende Programmdatei kann nicht umbenannt werden: %v", err)
		return fmt.Errorf("laufende Programmdatei kann nicht umbenannt werden: %w", err)
	}
	if err := os.Rename(stagingPfad, exe); err != nil {
		melde(logf, "Austausch fehlgeschlagen: neue Programmdatei kann nicht eingesetzt werden: %v", err)
		if rbErr := os.Rename(sicherung, exe); rbErr != nil {
			melde(logf, "Rückrollung fehlgeschlagen: %s muss von Hand nach %s zurueckkopiert werden: %v", filepath.Base(sicherung), filepath.Base(exe), rbErr)
			return fmt.Errorf("neue Programmdatei kann nicht eingesetzt werden (%v); Rückrollung fehlgeschlagen: %w", err, rbErr)
		}
		melde(logf, "Rückrollung erfolgreich: alte %s wiederhergestellt", filepath.Base(exe))
		return fmt.Errorf("neue Programmdatei kann nicht eingesetzt werden: %w", err)
	}
	stagingOK = true
	return nil
}

// Zurueckrollen stellt nach einem fehlgeschlagenen Start die alte exe aus
// exe+".alt" wieder her. Die neue Datei wird dabei entfernt.
func Zurueckrollen(exe string, logf Logger) error {
	if strings.TrimSpace(exe) == "" {
		return errors.New("Dateipfad fuer die Rueckrollung fehlt")
	}
	exe = filepath.Clean(exe)
	sicherung := exe + SicherungEndung
	if _, err := os.Stat(sicherung); err != nil {
		return fmt.Errorf("keine Sicherung %s vorhanden: %w", filepath.Base(sicherung), err)
	}
	weg := exe + ".fehlgeschlagen"
	beiseite := false
	if _, err := os.Stat(exe); err == nil {
		_ = os.Remove(weg)
		if mvErr := os.Rename(exe, weg); mvErr == nil {
			beiseite = true
		} else if rmErr := os.Remove(exe); rmErr != nil && !os.IsNotExist(rmErr) {
			return fmt.Errorf("neue Programmdatei kann nicht beiseitegelegt werden: %v (%w)", rmErr, mvErr)
		}
	}
	if err := os.Rename(sicherung, exe); err != nil {
		// Als letzte Rettung wenigstens zurueckkopieren, damit nie eine
		// lauffaehige exe fehlt.
		if cpErr := kopiereDatei(sicherung, exe); cpErr != nil {
			if beiseite {
				// Auch die neue Datei nicht verlieren: zurueck an ihren Platz,
				// falls die alte Sicherung nicht wiederherstellbar ist.
				_ = os.Rename(weg, exe)
			}
			return fmt.Errorf("alte Programmdatei kann nicht wiederhergestellt werden: %v (%w)", err, cpErr)
		}
		_ = os.Chmod(exe, 0o755)
	}
	if beiseite {
		_ = os.Remove(weg)
	}
	melde(logf, "Rückrollung erfolgreich: alte %s wiederhergestellt", filepath.Base(exe))
	return nil
}

func kopiereDatei(quelle, ziel string) error {
	in, err := os.Open(quelle)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(ziel)
	if err != nil {
		return err
	}
	_, cpErr := io.Copy(out, in)
	closeErr := out.Close()
	if cpErr != nil {
		_ = os.Remove(ziel)
		return cpErr
	}
	if closeErr != nil {
		_ = os.Remove(ziel)
		return closeErr
	}
	return nil
}

// Installiere laedt die Release-exe und pruefsumme.txt in einen Temp-Ordner,
// prueft die SHA-256-Summe, tauscht die laufende exe aus und startet die neue
// Version. Schlaegt ein Schritt fehl, wird sauber abgebrochen und die alte
// Version bleibt nutzbar.
func Installiere(ctx context.Context, exe string, rel updatecheck.Release, hc *http.Client, logf Logger, starte func(string, []string) error, args []string) error {
	if !rel.NeuerAls {
		return nil
	}
	if strings.TrimSpace(exe) == "" {
		err := errors.New("Eigener Programmpfad fehlt")
		melde(logf, "Update abgebrochen: %v", err)
		return err
	}
	if strings.TrimSpace(rel.ExeURL) == "" || strings.TrimSpace(rel.PruefsummeURL) == "" {
		err := errors.New("Release enthaelt nicht sowohl Wingvox.exe als auch pruefsumme.txt")
		melde(logf, "Update abgebrochen: %v", err)
		return err
	}
	if hc == nil {
		hc = &http.Client{Timeout: 5 * time.Minute}
	} else if hc.Timeout <= 0 {
		kopie := *hc
		kopie.Timeout = 5 * time.Minute
		hc = &kopie
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if _, hatFrist := ctx.Deadline(); !hatFrist {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
	}
	if starte == nil {
		starte = Starte
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	tmp, err := os.MkdirTemp("", "wingvox-update-*")
	if err != nil {
		melde(logf, "Update abgebrochen: Temp-Ordner kann nicht angelegt werden: %v", err)
		return fmt.Errorf("Temp-Ordner kann nicht angelegt werden: %w", err)
	}
	defer os.RemoveAll(tmp)

	exeTemp := filepath.Join(tmp, ExeName)
	if err := ladeDatei(ctx, hc, rel.ExeURL, exeTemp, maxDownloadGroesse); err != nil {
		melde(logf, "Download der neuen %s fehlgeschlagen: %v", ExeName, err)
		return fmt.Errorf("Download der neuen %s fehlgeschlagen: %w", ExeName, err)
	}
	sumTemp := filepath.Join(tmp, PruefsummeName)
	if err := ladeDatei(ctx, hc, rel.PruefsummeURL, sumTemp, maxPruefsummeGroesse); err != nil {
		melde(logf, "Download von %s fehlgeschlagen: %v", PruefsummeName, err)
		return fmt.Errorf("Download von %s fehlgeschlagen: %w", PruefsummeName, err)
	}
	sumInhalt, err := os.ReadFile(sumTemp)
	if err != nil {
		melde(logf, "%s konnte nicht gelesen werden: %v", PruefsummeName, err)
		return fmt.Errorf("%s konnte nicht gelesen werden: %w", PruefsummeName, err)
	}
	if err := PruefePruefsumme(exeTemp, string(sumInhalt)); err != nil {
		melde(logf, "Prüfsummenfehler: %v. Update abgebrochen, alte Version bleibt erhalten.", err)
		return err
	}
	if err := ctx.Err(); err != nil {
		melde(logf, "Update abgebrochen: %v", err)
		return err
	}

	if err := Tausche(exe, exeTemp, logf); err != nil {
		return err
	}
	if err := starte(exe, args); err != nil {
		melde(logf, "Start der neuen Version fehlgeschlagen: %v", err)
		if rbErr := Zurueckrollen(exe, logf); rbErr != nil {
			melde(logf, "Rückrollung fehlgeschlagen: %v", rbErr)
			return fmt.Errorf("Start der neuen Version fehlgeschlagen (%v); Rückrollung fehlgeschlagen: %w", err, rbErr)
		}
		return fmt.Errorf("Start der neuen Version fehlgeschlagen: %w", err)
	}
	melde(logf, "Version %s installiert und gestartet", strings.TrimSpace(rel.Version))
	return nil
}

func ladeDatei(ctx context.Context, hc *http.Client, url, ziel string, maxBytes int64) error {
	if maxBytes <= 0 {
		return errors.New("unzulaessige Groessenbegrenzung")
	}
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
	}
	if hc == nil {
		hc = &http.Client{Timeout: 5 * time.Minute}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Wingvox-Updater")
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("Server antwortet mit Status %d", resp.StatusCode)
	}
	f, err := os.Create(ziel)
	if err != nil {
		return err
	}
	n, cpErr := io.Copy(f, io.LimitReader(resp.Body, maxBytes+1))
	closeErr := f.Close()
	if cpErr != nil {
		_ = os.Remove(ziel)
		return cpErr
	}
	if n > maxBytes {
		_ = os.Remove(ziel)
		return fmt.Errorf("Datei ist groesser als erlaubt (%d MB)", maxBytes>>20)
	}
	if closeErr != nil {
		_ = os.Remove(ziel)
		return closeErr
	}
	return nil
}

// Starte startet die neue Programmdatei als eigenstaendigen Prozess.
func Starte(exe string, args []string) error {
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	cmd.Env = os.Environ()
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
