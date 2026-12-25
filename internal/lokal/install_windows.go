//go:build windows

package lokal

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"time"

	"galaxyspar/internal/winproc"
)

const ollamaWindowsInstallerURL = "https://ollama.com/download/OllamaSetup.exe"

// InstalliereOllamaFallsNoetig prueft, ob Ollama installiert ist, und laedt
// und installiert es unter Windows bei Bedarf vollautomatisch.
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
	melde("ollama_download", 0, "Schritt 1/3 – Ollama wird heruntergeladen …")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ollamaWindowsInstallerURL, nil)
	if err != nil {
		return fehlerfFormat("Ollama-Download konnte nicht vorbereitet werden: %v", err)
	}
	client := &http.Client{Timeout: 15 * time.Minute}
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

	tmp, err := os.CreateTemp("", "OllamaSetup-*.exe")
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
				melde("ollama_download", pct, fmt.Sprintf("Schritt 1/3 – Ollama wird heruntergeladen: %.0f %% (%s / %s)", pct, formatBytesDE(geladen), formatBytesDE(total)))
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
		return fehlerfFormat("Ollama-Setup-Datei konnte nicht geschlossen werden: %v", err)
	}
	if geladen < 1<<20 {
		return fehlerf("Die heruntergeladene Ollama-Datei ist zu klein oder beschädigt.",
			"Versuche es erneut oder installiere Ollama von https://ollama.com/download.")
	}
	// Pruefen, ob die Datei mit MZ (Windows-EXE) beginnt.
	f, err := os.Open(tmpPfad)
	if err == nil {
		var hdr [2]byte
		_, _ = io.ReadFull(f, hdr[:])
		_ = f.Close()
		if hdr[0] != 'M' || hdr[1] != 'Z' {
			return fehlerf("Die heruntergeladene Ollama-Datei ist keine gültige Windows-Anwendung.",
				"Versuche es erneut oder installiere Ollama von https://ollama.com/download.")
		}
	}

	melde("ollama_install", 0, "Schritt 2/3 – Ollama wird installiert (dauert ca. 20–30 Sek., bitte warten) …")
	cmd := exec.CommandContext(ctx, tmpPfad, "/VERYSILENT", "/NORESTART", "/SUPPRESSMSGBOXES")
	winproc.Hide(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fehlerf(
			fmt.Sprintf("Ollama-Installation fehlgeschlagen: %v (%s)", err, stringsTrim(string(out), 200)),
			"Installiere Ollama einmalig manuell von https://ollama.com/download und drücke danach erneut auf „Lokale KI einrichten“.",
		)
	}

	for i := 0; i < 10; i++ {
		if _, err := FindeOllamaProgramm(); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	return fehlerf(
		"Ollama wurde installiert, aber ollama.exe wurde noch nicht gefunden.",
		"Starte Wingvox einmal neu und drücke erneut auf „Lokale KI einrichten“.",
	)
}

func stringsTrim(s string, max int) string {
	b := []rune(s)
	if len(b) > max {
		return string(b[:max]) + "..."
	}
	return s
}
