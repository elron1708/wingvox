package main

import (
	"bufio"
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
	"runtime"
	"time"

	"galaxyspar/internal/lokal"
	"galaxyspar/internal/winproc"
)

// Feste Ausgabe von Strata (MIT), damit sich die Messung nicht unter der Hand
// aendert. Das Installationsskript prueft seinerseits Pruefsumme und Signatur.
const (
	strataQuelle    = "https://github.com/Niko1221/Strata/releases/download/v0.2.49"
	strataSkriptSHA = "231b6323ecd99b42ac645056a9c5d162b2e1610ad6d4a8956b24de996c86dde9"
	strataPlatzGB   = 45.0
	strataPort      = "11439"
)

type strata struct {
	ordner, befehl string
	env            []string
}

func strataLauf(ctx context.Context) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	wurzel := filepath.Dir(exe)
	if len(os.Args) > 1 {
		wurzel = os.Args[1]
	}
	if err := lokal.SetzeAblage(wurzel); err != nil {
		return err
	}
	adresse = "http://127.0.0.1:" + strataPort
	s := neuesStrata(filepath.Join(wurzel, "KI", "Strata"))
	fmt.Println("Strata mit Qwen4 auf diesem PC messen")
	fmt.Println("Ordner:", s.ordner)
	fertigDatei := filepath.Join(s.ordner, "eingerichtet.txt")
	_, err = os.Stat(fertigDatei)
	eingerichtet := err == nil
	if !eingerichtet {
		if frei, ok := freierPlatz(wurzel); ok && frei < strataPlatzGB {
			fmt.Printf("Auf dem Laufwerk sind nur %.0f GB frei. Ganz neu braucht Strata etwa %.0f GB.\n", frei, strataPlatzGB)
			if _, err := os.Stat(filepath.Join(s.ordner, "Modelle")); err != nil {
				return fmt.Errorf("zu wenig Platz")
			}
		}
	}
	if err := s.installiere(ctx); err != nil {
		return err
	}
	s.stoppe()
	defer s.stoppe()
	if !eingerichtet {
		fmt.Println("\nJetzt lädt Strata den Rechenkern und das Modell, zusammen rund 28 GB. Danach startet es einmal zur Probe.")
		if err := s.starte(ctx, 3072, true, os.Stdout); err != nil {
			return err
		}
		s.stoppe()
		if err := os.WriteFile(fertigDatei, []byte(time.Now().Format(time.DateTime)), 0o644); err != nil {
			return err
		}
	}
	if !lokal.SpielLaeuft() && runtime.GOOS == "windows" {
		fmt.Println("\nAlles ist bereit. Starte jetzt das Spiel und lade deinen Spielstand. Wingvox bleibt zu.")
		fmt.Println("Danach hier die Eingabetaste drücken.")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	}

	f, err := os.Create(filepath.Join(wurzel, "strata-messung.txt"))
	if err != nil {
		return err
	}
	defer f.Close()
	b := bericht{f}
	b.zeile("Strata-Messung %s, %d Prozessorkerne", time.Now().Format("02.01.2006 15:04"), runtime.NumCPU())
	b.zeile("Spiel läuft: %v", lokal.SpielLaeuft())
	b.zeile("Grafikkarte (Name, MB gesamt, MB belegt): %s", lokal.NvidiaSmi("name,memory.total,memory.used"))
	ram, _ := freierRAM()
	b.zeile("Arbeitsspeicher frei: %.1f GB", ram)
	for _, v := range []struct {
		name    string
		sparsam bool
		mtp     bool
	}{
		{"sparsam, mit Vorhersage", true, true},
		{"sparsam, ohne Vorhersage", true, false},
		{"3 GB der Karte bleiben frei, mit Vorhersage", false, true},
	} {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		reserve := strataReserve(karteFreiMB(), v.sparsam)
		b.zeile("\n== %s (Strata lässt %d MB der Karte frei)", v.name, reserve)
		if err := s.messe(ctx, b, reserve, v.mtp); err != nil {
			b.zeile("geht nicht: %v", err)
		}
		s.stoppe()
	}
	b.zeile("\nFertig.")
	return nil
}

func karteFreiMB() int {
	var mb int
	_, _ = fmt.Sscan(lokal.NvidiaSmi("memory.free"), &mb)
	return mb
}

// strataReserve sagt, wie viel der Karte frei bleiben soll. Sparsam heisst:
// Strata bekommt etwa 4,5 GB, so wenig wie die kleine KI samt Gespraech.
func strataReserve(freiMB int, sparsam bool) int {
	if sparsam {
		return max(3072, freiMB-4608)
	}
	return 3072
}

func neuesStrata(ordner string) strata {
	s := strata{ordner: ordner, befehl: filepath.Join(ordner, "terminal", "current", "bin", "strata.cmd")}
	if runtime.GOOS != "windows" {
		s.befehl = filepath.Join(ordner, "bin", "strata")
	}
	s.env = append(os.Environ(), "STRATA_DATA_DIR="+ordner, "STRATA_FEED="+strataQuelle, "STRATA_UPDATE_FEED="+strataQuelle+"/strata-feed.json", "STRATA_NO_PATH=1")
	return s
}

func (s strata) installiere(ctx context.Context) error {
	if _, err := os.Stat(s.befehl); err == nil {
		return nil
	}
	if runtime.GOOS != "windows" {
		return errors.New("Strata fehlt in " + s.ordner)
	}
	if err := os.MkdirAll(s.ordner, 0o755); err != nil {
		return err
	}
	skript := filepath.Join(s.ordner, "install.ps1")
	if err := holeSkript(ctx, strataQuelle+"/install.ps1", skript, strataSkriptSHA); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", skript)
	cmd.Env, cmd.Stdout, cmd.Stderr = s.env, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("Strata ließ sich nicht einrichten: %w", err)
	}
	if _, err := os.Stat(s.befehl); err != nil {
		return fmt.Errorf("Strata ließ sich nicht einrichten: %w", err)
	}
	return nil
}

func holeSkript(ctx context.Context, url, ziel, sha string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	daten, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	if summe := sha256.Sum256(daten); r.StatusCode != http.StatusOK || hex.EncodeToString(summe[:]) != sha {
		return fmt.Errorf("das Installationsskript von Strata ist nicht das erwartete (%s)", r.Status)
	}
	return os.WriteFile(ziel, daten, 0o644)
}

func (s strata) startArgs(reserveMB int, mtp bool) []string {
	schalter := "off"
	if mtp {
		schalter = "on"
	}
	return []string{"launch", "--yes", "--no-tui", "--restart", "--family", "qwen4-35b-a3b", "--model", "Compact",
		"--data-dir", filepath.Join(s.ordner, "Modelle"), "--context", "32k", "--vision", "off", "--parallel", "1",
		"--tune", "skip", "--ple", "q4", "--effort", "low", "--mtp", schalter, "--access", "local", "--no-api-key", "--port", strataPort,
		"--vram-reserve-mib", fmt.Sprint(reserveMB)}
}

func (s strata) starte(ctx context.Context, reserveMB int, mtp bool, aus io.Writer) error {
	log, err := os.OpenFile(filepath.Join(s.ordner, "messung.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer log.Close()
	fmt.Fprintln(log, "\n=====", time.Now().Format(time.DateTime), reserveMB, mtp)
	cmd := exec.CommandContext(ctx, s.befehl, s.startArgs(reserveMB, mtp)...)
	cmd.Env = s.env
	// Der Server laeuft nach dem Start weiter und kann die Ausgabe offen halten.
	cmd.WaitDelay = 5 * time.Second
	cmd.Stdout = io.MultiWriter(log, aus)
	cmd.Stderr = cmd.Stdout
	if err := cmd.Run(); err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return fmt.Errorf("Strata startet nicht (%w), siehe KI\\Strata\\messung.log", err)
	}
	return nil
}

func (s strata) messe(ctx context.Context, b bericht, reserveMB int, mtp bool) error {
	ctx, ende := context.WithTimeout(ctx, 12*time.Minute)
	defer ende()
	start := time.Now()
	if err := s.starte(ctx, reserveMB, mtp, io.Discard); err != nil {
		return err
	}
	b.zeile("geladen in %.0f s", time.Since(start).Seconds())
	return befrage(ctx, b)
}

func (s strata) stoppe() {
	ctx, ende := context.WithTimeout(context.Background(), time.Minute)
	defer ende()
	cmd := exec.CommandContext(ctx, s.befehl, "launch", "--stop")
	cmd.Env, cmd.WaitDelay = s.env, 5*time.Second
	winproc.Hide(cmd)
	_ = cmd.Run()
}
