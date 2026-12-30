//go:build windows

package lokal

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const ollamaWindowsZipURL = "https://github.com/ollama/ollama/releases/latest/download/ollama-windows-amd64.zip"

// InstalliereOllamaFallsNoetig prueft, ob Ollama installiert ist, und laedt
// und entpackt es unter Windows bei Bedarf vollautomatisch (headless ZIP, ohne GUI-Fenster).
func InstalliereOllamaFallsNoetig(ctx context.Context, fortschritt func(Fortschritt)) error {
	if _, err := FindeOllamaProgramm(); err == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	melde := func(phase string, pct float64, text string) {
		if fortschritt != nil {
			fortschritt(Fortschritt{Phase: phase, Prozent: pct, Text: text})
		}
	}
	melde("ollama_download", 0, "Schritt 1/3 – Ollama (headless) wird heruntergeladen …")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ollamaWindowsZipURL, nil)
	if err != nil {
		return fehlerfFormat("Ollama-Download konnte nicht vorbereitet werden: %v", err)
	}
	client := &http.Client{Timeout: 20 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return fehlerf("Ollama konnte nicht heruntergeladen werden: "+err.Error(),
			"Prüfe deine Internetverbindung oder installiere Ollama manuell von https://ollama.com/download.")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fehlerf(fmt.Sprintf("Ollama-Download lieferte HTTP %d.", resp.StatusCode),
			"Versuche es später erneut oder installiere Ollama von https://ollama.com/download.")
	}

	zielDir := eigenesProgramm()
	if zielDir == "" {
		la := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
		if la == "" {
			return fehlerf("LOCALAPPDATA ist nicht gesetzt.", "Installiere Ollama manuell von https://ollama.com/download.")
		}
		zielDir = filepath.Join(la, "Programs", "Ollama")
	}
	if err := os.MkdirAll(filepath.Dir(zielDir), 0o755); err != nil {
		return fehlerfFormat("Der Ordner für Ollama konnte nicht angelegt werden: %v", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(zielDir), "ollama-windows-*.zip")
	if err != nil {
		return fehlerfFormat("Temporäre Datei für Ollama konnte nicht erstellt werden: %v", err)
	}
	tmpPfad := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPfad)
	}()

	total := resp.ContentLength
	var geladen int64
	buf := make([]byte, 64*1024)
	var letzteMeldung time.Time
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := tmp.Write(buf[:n]); werr != nil {
				return fehlerfFormat("Ollama-Download konnte nicht geschrieben werden: %v", werr)
			}
			geladen += int64(n)
			if total > 0 && (time.Since(letzteMeldung) >= 250*time.Millisecond || rerr == io.EOF) {
				pct := float64(geladen) / float64(total) * 100
				if pct > 100 {
					pct = 100
				}
				melde("ollama_download", pct, fmt.Sprintf("Schritt 1/3 – Ollama (headless) wird heruntergeladen: %.0f %% (%s / %s)", pct, formatBytesDE(geladen), formatBytesDE(total)))
				letzteMeldung = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return fehlerf("Ollama-Download unterbrochen: "+rerr.Error(),
				"Prüfe deine Internetverbindung und versuche es erneut.")
		}
	}
	if err := tmp.Close(); err != nil {
		return fehlerfFormat("Ollama-ZIP-Datei konnte nicht geschlossen werden: %v", err)
	}
	if geladen < 10<<20 {
		return fehlerf("Die heruntergeladene Ollama-Datei ist zu klein oder beschädigt.",
			"Versuche es erneut oder installiere Ollama von https://ollama.com/download.")
	}

	melde("ollama_install", 0, "Schritt 2/3 – Ollama wird entpackt (ohne Zusatz-Fenster, bitte kurz warten) …")

	// Erst fertig entpacken, dann umbenennen: Bricht es ab, bleibt kein halbes Ollama.
	teil := zielDir + ".teil"
	_ = os.RemoveAll(teil)
	err = entpackeOllamaZip(tmpPfad, teil)
	if err == nil {
		err = fertigStellen(teil, zielDir)
	}
	if err != nil {
		_ = os.RemoveAll(teil)
		return fehlerf(
			fmt.Sprintf("Ollama konnte nicht entpackt werden: %v", err),
			"Prüfe den freien Speicherplatz oder installiere Ollama manuell von https://ollama.com/download.",
		)
	}

	if _, err := FindeOllamaProgramm(); err != nil {
		return fehlerf(
			"Ollama wurde entpackt, aber ollama.exe wurde noch nicht gefunden.",
			"Starte Wingvox einmal neu und drücke erneut auf „Lokale KI einrichten“.",
		)
	}
	return nil
}

func entpackeOllamaZip(zipPfad, zielDir string) error {
	r, err := zip.OpenReader(zipPfad)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := os.MkdirAll(zielDir, 0o755); err != nil {
		return err
	}
	sauberZiel := filepath.Clean(zielDir) + string(os.PathSeparator)
	for _, f := range r.File {
		zielPfad := filepath.Join(zielDir, f.Name)
		if !strings.HasPrefix(filepath.Clean(zielPfad)+string(os.PathSeparator), sauberZiel) && filepath.Clean(zielPfad) != filepath.Clean(zielDir) {
			return fmt.Errorf("ungueltiger ZIP-Pfad: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(zielPfad, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(zielPfad), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(zielPfad, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, f.Mode())
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, rc)
		closeOutErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeOutErr != nil {
			return closeOutErr
		}
	}
	return nil
}
