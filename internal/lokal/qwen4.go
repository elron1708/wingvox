package lokal

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"galaxyspar/internal/startuplog"
	"galaxyspar/internal/winproc"
)

// Qwen4Basis ist die Adresse, unter der Qwen4 auf diesem PC antwortet.
const (
	qwen4Port  = "11437"
	qwen4Adr   = "http://127.0.0.1:" + qwen4Port
	Qwen4Basis = qwen4Adr + "/v1"
)

// Qwen4Da sagt, ob das Modell fertig geladen ist.
func Qwen4Da() bool {
	ordner := Qwen4Ordner()
	for _, d := range Qwen4Dateien {
		if ordner == "" || !istDatei(filepath.Join(ordner, d.Name)) {
			return false
		}
	}
	return true
}

// Qwen4Fehlt sagt, wie viele Bytes vom Modell noch zu laden sind.
func Qwen4Fehlt(ordner string) int64 { return fehltVon(ordner, Qwen4Dateien...) }

func fehltVon(ordner string, dateien ...GrosseDatei) (fehlt int64) {
	for _, d := range dateien {
		pfad := filepath.Join(ordner, d.Name)
		if istDatei(pfad) {
			continue
		}
		fehlt += d.Bytes
		if st, err := os.Stat(pfad + ".teil"); err == nil {
			fehlt -= min(st.Size(), d.Bytes)
		}
	}
	return fehlt
}

// HoleQwen4 laedt das Modell. Ein abgebrochener Download geht spaeter weiter.
func HoleQwen4(ctx context.Context, fortschritt func(Fortschritt)) error {
	ordner := Qwen4Ordner()
	if ordner == "" {
		return errors.New("der Ordner für das Modell fehlt")
	}
	fehlt, spar := Qwen4Fehlt(ordner), sparFehlt(ordner)
	if spar {
		fehlt += fehltVon(ordner, sparZip) + 1e9 // ausgepackt knapp 1 GB
	}
	if fehlt == 0 {
		return nil
	}
	if err := os.MkdirAll(ordner, 0o755); err != nil {
		return err
	}
	const luft = 5e9
	if frei, ok := FreierPlatz(ordner); ok && frei*1e9 < float64(fehlt)+luft {
		return fehlerf(fmt.Sprintf("Auf dem Laufwerk sind nur %.0f GB frei, Qwen4 braucht noch %.0f GB.", frei, (float64(fehlt)+luft)/1e9), "Schaffe Platz und klicke noch einmal auf „Herunterladen“.")
	}
	var gesamt, davor int64
	for _, d := range Qwen4Dateien {
		gesamt += d.Bytes
	}
	for _, d := range Qwen4Dateien {
		err := HoleGross(ctx, ordner, d, func(g, _ int64) {
			if fortschritt != nil {
				stand := davor + g
				text := "Qwen4 wird heruntergeladen: " + formatBytesDE(stand) + " von " + formatBytesDE(gesamt)
				if g >= d.Bytes {
					text = "Qwen4 wird geprüft, das dauert ein paar Minuten …"
				}
				fortschritt(Fortschritt{Phase: "pull", Modell: Qwen4ID, Prozent: float64(stand) * 100 / float64(gesamt), Text: text})
			}
		})
		if err != nil {
			return err
		}
		davor += d.Bytes
	}
	if !spar {
		return nil
	}
	// Zuletzt, damit ein abgebrochener Modell-Download nicht daran haengt.
	return holeSpar(ctx, ordner, func(g, n int64) {
		if fortschritt != nil {
			fortschritt(Fortschritt{Phase: "pull", Modell: Qwen4ID, Prozent: float64(g) * 100 / float64(sparZip.Bytes),
				Text: "Zusatzprogramm für Qwen4 wird heruntergeladen: " + formatBytesDE(g) + " von " + formatBytesDE(sparZip.Bytes)})
		}
	})
}

// FreierSpeicher misst Grafikkarte und Arbeitsspeicher in GiB. vulkan gilt fuer
// Karten, die nicht von NVIDIA sind. Ohne brauchbare Karte ist karte 0.
func FreierSpeicher() (karte, ram float64, vulkan, ok bool) {
	ram, ok = FreierRAM()
	if !ok {
		return 0, 0, false, false
	}
	// Bei mehreren Karten zaehlt die mit dem meisten Platz.
	for _, zeile := range strings.Split(NvidiaSmi("memory.free"), "\n") {
		var mib float64
		if _, err := fmt.Sscan(zeile, &mib); err == nil {
			karte = max(karte, mib/1024)
		}
	}
	if karte > 0 {
		return karte, ram, false, true
	}
	// Grafik im Prozessor hat hoechstens ein, zwei GB eigenen Speicher, der Rest
	// waere Arbeitsspeicher: Das braechte nichts.
	gesamt, bekannt := GrafikspeicherGB()
	belegt, gemessen := GrafikBelegtGB()
	if bekannt && gemessen && gesamt >= 4 {
		return max(0, float64(gesamt)-belegt), ram, true, true
	}
	return 0, ram, false, true
}

// Qwen4Server ist das laufende Modell. Es endet mit Wingvox, auch nach einem Absturz.
type Qwen4Server struct {
	// Nur zum Messen (einem eigenen Prüfprogramm): weitere Schalter, ein anderes llama-server.
	Zusatz   []string
	Programm string

	mu   sync.Mutex
	cmd  *exec.Cmd
	ende chan struct{}
}

// Start laedt das Modell nach dem Plan und wartet, bis es antwortet.
func (s *Qwen4Server) Start(ctx context.Context, p Qwen4Plan) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.starte(ctx, p)
}

func (s *Qwen4Server) starte(ctx context.Context, p Qwen4Plan) error {
	s.stoppe()
	ordner := Qwen4Ordner()
	programm, err := s.Programm, error(nil)
	switch {
	case programm != "":
	case p.Stufen:
		programm, err = sparProgramm(ordner)
	default:
		programm, err = GrossesProgramm(ordner, p.Baustein())
	}
	if err != nil {
		return err
	}
	log, err := os.Create(filepath.Join(ordner, "qwen4-server.log"))
	if err != nil {
		return err
	}
	defer log.Close()
	args := append([]string{"-m", filepath.Join(ordner, Qwen4Dateien[0].Name), "--host", "127.0.0.1", "--port", qwen4Port}, p.Schalter()...)
	args = append(args, s.Zusatz...)
	cmd := exec.Command(programm, args...)
	winproc.Hide(cmd)
	cmd.Dir, cmd.Env = filepath.Dir(programm), os.Environ()
	if runtime.GOOS != "windows" {
		cmd.Env = append(cmd.Env, "LD_LIBRARY_PATH="+cmd.Dir)
	}
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		return err
	}
	mitsterben(cmd.Process)
	ende := make(chan struct{})
	s.cmd, s.ende = cmd, ende
	go func() {
		defer startuplog.Recover("qwen4-server", false)
		defer close(ende)
		_ = cmd.Wait()
	}()
	for {
		select {
		case <-ende:
			s.cmd = nil
			return errors.New("Qwen4 ließ sich nicht starten, siehe qwen4-server.log")
		case <-ctx.Done():
			s.stoppe()
			return ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
		if bereit(ctx) {
			startuplog.Log("Qwen4: Vorrang fuer das Spiel auf der Karte: %s", spielVorrang(cmd.Process))
			return nil
		}
	}
}

// Unter so viel freiem GB auf der Karte ruckelte das Spiel.
const qwen4Eng = 1.0

// Wache macht dem Spiel Platz: Wird es auf der Karte laenger eng, startet Qwen4 mit
// weniger Platz neu. pause haelt so lange neue Anfragen auf. Endet mit dem Modell.
func (s *Qwen4Server) Wache(p Qwen4Plan, takt time.Duration, frei func() (float64, bool), pause sync.Locker, melde func(Qwen4Plan)) {
	s.mu.Lock()
	cmd, ende := s.cmd, s.ende
	s.mu.Unlock()
	for eng := 0; cmd != nil; {
		select {
		case <-ende:
			return
		case <-time.After(takt):
		}
		if gb, ok := frei(); !ok || gb >= qwen4Eng {
			eng = 0
			continue
		}
		if eng++; eng < 2 {
			continue
		}
		kleiner, geht := p.Kleiner()
		if !geht {
			return
		}
		pause.Lock()
		s.mu.Lock()
		if s.cmd != cmd { // inzwischen beendet
			s.mu.Unlock()
			pause.Unlock()
			return
		}
		ctx, stopp := context.WithTimeout(context.Background(), 3*time.Minute)
		err := s.starte(ctx, kleiner)
		stopp()
		cmd, ende = s.cmd, s.ende
		s.mu.Unlock()
		pause.Unlock()
		if err != nil {
			startuplog.Error("Qwen4 kleiner starten: %v", err)
			return
		}
		p, eng = kleiner, 0
		melde(p)
	}
}

func bereit(ctx context.Context) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, qwen4Adr+"/health", nil)
	if err != nil {
		return false
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	_ = r.Body.Close()
	return r.StatusCode == http.StatusOK
}

// Laeuft sagt, ob das Modell gerade Speicher belegt.
func (s *Qwen4Server) Laeuft() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cmd != nil
}

// Stop beendet das Modell und gibt seinen Speicher frei.
func (s *Qwen4Server) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stoppe()
}

func (s *Qwen4Server) stoppe() {
	if s.cmd == nil {
		return
	}
	_ = s.cmd.Process.Kill()
	<-s.ende
	s.cmd = nil
}
