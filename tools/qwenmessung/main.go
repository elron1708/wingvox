// Command qwenmessung laedt Qwen4 35B und misst auf diesem PC, wie schnell es
// neben dem Spiel antwortet. Es gehoert in den Ordner von Wingvox und aendert
// nichts an dessen Einstellungen.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"galaxyspar/internal/lokal"
	"galaxyspar/internal/winproc"
)

var adresse = "http://127.0.0.1:11437"

const (
	platzGB    = 27.0
	berichtTxt = "qwen4-messung.txt"
)

type variante struct {
	name string
	prog string
	args []string
	env  []string
}

type bericht struct{ datei io.Writer }

func (b bericht) zeile(format string, a ...any) {
	s := fmt.Sprintf(format, a...)
	fmt.Println(s)
	fmt.Fprintln(b.datei, s)
}

func main() {
	ctx, ende := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	messen := lauf
	if strings.Contains(strings.ToLower(filepath.Base(os.Args[0])), "strata") {
		messen = strataLauf
	}
	err := messen(ctx)
	ende()
	if err != nil {
		fmt.Println("\nAbgebrochen:", err)
	}
	fmt.Println("\nZum Schließen die Eingabetaste drücken.")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
}

func lauf(ctx context.Context) error {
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
	if _, err := lokal.FindeOllamaProgramm(); err != nil {
		return fmt.Errorf("Ollama fehlt. Lege dieses Programm in den Ordner, in dem Wingvox.exe liegt (%w)", err)
	}
	ordner := lokal.Qwen4Ordner()
	fmt.Println("Qwen4 auf diesem PC messen")
	fmt.Println("Ordner:", ordner)
	if err := hole(ctx, ordner); err != nil {
		return err
	}

	f, err := os.Create(filepath.Join(wurzel, berichtTxt))
	if err != nil {
		return err
	}
	defer f.Close()
	b := bericht{f}
	b.zeile("Messung %s, %d Prozessorkerne", time.Now().Format("02.01.2006 15:04"), runtime.NumCPU())
	b.zeile("Spiel läuft: %v", lokal.SpielLaeuft())
	b.zeile("Grafikkarte (Name, MB gesamt, MB belegt): %s", lokal.NvidiaSmi("name,memory.total,memory.used"))
	frei, ramBekannt := freierRAM()
	b.zeile("Arbeitsspeicher frei: %.1f GB", frei)

	karte := ""
	if lokal.NvidiaSmi("name") != "" {
		karte = "cuda_v13"
	}
	programm, err := lokal.GrossesProgramm(ordner, karte)
	if err != nil {
		return err
	}
	cacheGB := 6.0
	if ramBekannt {
		cacheGB = min(10, max(2, frei-4))
	}
	liste := varianten(ordner, programm, cacheGB)
	var karteMB float64
	if _, err := fmt.Sscan(lokal.NvidiaSmi("memory.free"), &karteMB); err == nil && ramBekannt {
		plan := lokal.PlaneQwen4(karteMB/1024, frei)
		b.zeile("Automatik bei %.1f GB freier Karte: %+v", karteMB/1024, plan)
		if plan.Geht {
			liste = append([]variante{automatik(ordner, plan)}, liste...)
		}
	}
	for _, v := range liste {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		b.zeile("\n== %s", v.name)
		if err := miss(ctx, b, ordner, v); err != nil {
			b.zeile("geht nicht: %v", err)
		}
	}
	b.zeile("\nFertig.")
	return nil
}

func hole(ctx context.Context, ordner string) error {
	var fehlt int64
	for _, d := range lokal.Qwen4Dateien {
		if _, err := os.Stat(filepath.Join(ordner, d.Name)); err != nil {
			fehlt += d.Bytes
			if st, err := os.Stat(filepath.Join(ordner, d.Name+".teil")); err == nil {
				fehlt -= st.Size()
			}
		}
	}
	if fehlt > 0 {
		fmt.Printf("Es fehlen noch %.1f GB. Du kannst jederzeit schließen, beim nächsten Start geht es weiter.\n", float64(fehlt)/1e9)
		if err := os.MkdirAll(ordner, 0o755); err != nil {
			return err
		}
		if frei, ok := freierPlatz(ordner); ok && frei < float64(fehlt)/1e9+platzGB-24 {
			return fmt.Errorf("zu wenig Platz auf dem Laufwerk: %.0f GB frei", frei)
		}
	}
	for i, d := range lokal.Qwen4Dateien {
		if err := lokal.HoleGross(ctx, ordner, d, anzeige(fmt.Sprintf("Qwen4, Teil %d von 2", i+1))); err != nil {
			return err
		}
	}
	if runtime.GOOS != "windows" {
		return nil
	}
	return lokal.HoleNjae(ctx, ordner, anzeige("njae"))
}

func anzeige(was string) func(int64, int64) {
	var zuletzt time.Time
	return func(g, n int64) {
		if g < n && time.Since(zuletzt) < time.Second {
			return
		}
		zuletzt = time.Now()
		fmt.Printf("\r%s: %.1f von %.1f GB   ", was, float64(g)/1e9, float64(n)/1e9)
		if g >= n {
			fmt.Println("\nPrüfe die Datei …")
		}
	}
}

// automatik ist die Verteilung, die Wingvox selbst waehlen wuerde.
func automatik(ordner string, p lokal.Qwen4Plan) variante {
	v := varianten(ordner, "", max(p.CacheGB, 1))[0]
	v.name, v.args = fmt.Sprintf("Automatik: Experten von %d Schichten auf der Karte, %.1f GB im Arbeitsspeicher", p.AufKarte, p.CacheGB), p.Schalter()
	if !p.VonSSD {
		v.env = nil // alles passt, dann rechnet llama.cpp allein
	}
	return v
}

func varianten(ordner, ollama string, cacheGB float64) []variante {
	njae := lokal.NjaeOrdner(ordner)
	datei, programm := lokal.NjaeDatei, "llama-server.exe"
	if runtime.GOOS != "windows" {
		datei, programm = "libggml-moe-cache.so", "llama-server"
	}
	programm = filepath.Join(njae, "llama", programm)
	plugin := []string{
		"GGML_BACKEND_PATH=" + filepath.Join(njae, datei),
		"NJAE_GGUF=" + filepath.Join(ordner, lokal.Qwen4Dateien[0].Name),
		fmt.Sprintf("NJAE_SIZE_GIB=%.1f", cacheGB),
		"NJAE_PROFILE=" + filepath.Join(ordner, "spiel.profil"),
		"NJAE_STATS=1",
	}
	return []variante{
		{fmt.Sprintf("njae, %.1f GB im Arbeitsspeicher", cacheGB), programm, []string{"--cpu-moe"}, plugin},
		{"Ollama allein, alle Experten im Arbeitsspeicher", ollama, []string{"--cpu-moe"}, nil},
		{"Ollama allein, Experten nach freiem Speicher verteilt", ollama, []string{"--moe-cache-fit"}, nil},
		{"njae, dazu die häufigsten Experten auf der Karte (Versuch)", programm, []string{"--cpu-moe"}, append(plugin[:len(plugin):len(plugin)], "NJAE_HYBRID=auto")},
	}
}

func miss(ctx context.Context, b bericht, ordner string, v variante) error {
	ctx, ende := context.WithTimeout(ctx, 12*time.Minute)
	defer ende()
	log, err := os.OpenFile(filepath.Join(ordner, "qwen4-server.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer log.Close()
	fmt.Fprintln(log, "\n=====", time.Now().Format(time.DateTime), v.name)

	args := append([]string{"-m", filepath.Join(ordner, lokal.Qwen4Dateien[0].Name), "--host", "127.0.0.1", "--port", "11437",
		"-c", "32768", "-np", "1", "--jinja", "--reasoning-budget", "400", "-cram", "1024"}, v.args...)
	cmd := exec.Command(v.prog, args...)
	winproc.Hide(cmd)
	cmd.Dir = filepath.Dir(v.prog)
	cmd.Env = append(os.Environ(), v.env...)
	if runtime.GOOS != "windows" {
		cmd.Env = append(cmd.Env, "LD_LIBRARY_PATH="+cmd.Dir)
	}
	cmd.Stdout, cmd.Stderr = log, log
	start := time.Now()
	if err := cmd.Start(); err != nil {
		return err
	}
	mitsterben(cmd.Process)
	vorbei := make(chan error, 1)
	go func() { vorbei <- cmd.Wait() }()
	beendet := false
	defer func() {
		if !beendet {
			_ = cmd.Process.Kill()
			<-vorbei
		}
	}()
	for bereit := false; !bereit; {
		select {
		case err := <-vorbei:
			beendet = true
			return fmt.Errorf("llama-server hat sich beendet (%v), siehe qwen4-server.log", err)
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
		if r, err := http.Get(adresse + "/health"); err == nil {
			bereit = r.StatusCode == http.StatusOK
			_ = r.Body.Close()
		}
	}
	b.zeile("geladen in %.0f s", time.Since(start).Seconds())

	return befrage(ctx, b)
}

func befrage(ctx context.Context, b bericht) error {
	schiffe := 130
	if len(os.Args) > 2 { // kurze Probe ohne Grafikkarte
		schiffe = 10
	}
	regeln := lageText(schiffe)
	verlauf := []map[string]string{{"role": "system", "content": regeln}}
	for i, frage := range []string{
		"Welches Schiff hat den vollsten Frachtraum und wohin würdest du es schicken? Antworte wie am Funk in zwei Sätzen.",
		"Und wer soll bei Gefahr zuerst weg? Antworte wieder kurz.",
		"Meinst du, wir packen zwei Fregatten? Sag nur deine Einschätzung.",
	} {
		verlauf = append(verlauf, map[string]string{"role": "user", "content": frage})
		a, err := frageKI(ctx, verlauf)
		if err != nil {
			return err
		}
		verlauf = append(verlauf, map[string]string{"role": "assistant", "content": a.text})
		b.zeile("Frage %d: %.1f s | gelesen %d Token mit %.0f/s | geschrieben %d Token mit %.1f/s", i+1, a.dauer.Seconds(), a.T.PromptN, a.T.PromptPS, a.T.PredN, a.T.PredPS)
		b.zeile("   %s", strings.Join(strings.Fields(a.text), " "))
	}
	frei, _ := freierRAM()
	b.zeile("Karte (MB gesamt, MB belegt): %s | Arbeitsspeicher frei: %.1f GB", lokal.NvidiaSmi("memory.total,memory.used"), frei)
	return nil
}

type antwort struct {
	text  string
	dauer time.Duration
	T     struct {
		PromptN  int     `json:"prompt_n"`
		PromptPS float64 `json:"prompt_per_second"`
		PredN    int     `json:"predicted_n"`
		PredPS   float64 `json:"predicted_per_second"`
	}
}

func frageKI(ctx context.Context, verlauf []map[string]string) (a antwort, err error) {
	koerper, err := json.Marshal(map[string]any{"messages": verlauf, "max_tokens": 700, "temperature": 0.1, "thinking_budget_tokens": 400})
	if err != nil {
		return a, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, adresse+"/v1/chat/completions", bytes.NewReader(koerper))
	if err != nil {
		return a, err
	}
	req.Header.Set("Content-Type", "application/json")
	start := time.Now()
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return a, err
	}
	defer r.Body.Close()
	var d struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Timings json.RawMessage `json:"timings"`
		Error   any             `json:"error"`
	}
	if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
		return a, err
	}
	if len(d.Choices) == 0 {
		return a, fmt.Errorf("keine Antwort: %v", d.Error)
	}
	a.text, a.dauer = d.Choices[0].Message.Content, time.Since(start)
	if len(d.Timings) == 0 {
		return a, nil
	}
	return a, json.Unmarshal(d.Timings, &a.T)
}

// lageText ist etwa so lang wie Einladung, Werkzeuge und Lage im Spiel.
func lageText(schiffe int) string {
	var s strings.Builder
	s.WriteString("Du bist Begleiter in einem Weltraumspiel und sprichst kurz am Funk, auf Deutsch. Das ist die Lage deiner Flotte:\n")
	arten := []string{"Frachter", "Miner", "Jäger", "Korvette"}
	for i := 1; i <= schiffe; i++ {
		fmt.Fprintf(&s, "- Schiff %d, %s, Sektor %d, Hülle %d Prozent, Schilde %d Prozent, Fracht %d von 800 Kubikmeter, Auftrag: %s\n",
			i, arten[i%4], i%17, 40+i*7%60, i*13%100, i*37%800, []string{"wartet", "baut Eis ab", "fliegt zur Station", "begleitet den Spieler"}[i*3%4])
	}
	return s.String()
}
