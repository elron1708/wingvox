package lokal

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// EnvOllamaProgramm ueberschreibt die Suche nach der Ollama-Programmdatei
// (auf Linux fuer Tests, z. B. ein Fake-Startskript).
const EnvOllamaProgramm = "GALAXY_SPAR_OLLAMA"

// Prozess ist die minimale Prozess-Schnittstelle, damit Tests den Start
// injizieren koennen.
type Prozess interface {
	Start() error
	Wait() error
	Beenden() error
}

// ProzessStarter startet ein Programm. Im Test wird ein Fake-Starter gesetzt.
type ProzessStarter func(name string, args []string, env []string) (Prozess, error)

type execProzess struct{ cmd *exec.Cmd }

func (p *execProzess) Start() error { return p.cmd.Start() }
func (p *execProzess) Wait() error  { return p.cmd.Wait() }

func (p *execProzess) Beenden() error {
	if p.cmd.Process == nil {
		return nil
	}
	// Sauber beenden: unter Unix SIGINT, sonst Kill ueber Process.Kill.
	if runtime.GOOS != "windows" {
		if err := p.cmd.Process.Signal(os.Interrupt); err == nil {
			return nil
		}
	}
	return p.cmd.Process.Kill()
}

// SofortBeenden beendet den Prozess ohne Aufraeumen (Fallback nach Zeitlimit).
func (p *execProzess) SofortBeenden() error {
	if p.cmd.Process == nil {
		return nil
	}
	return p.cmd.Process.Kill()
}

func standardStarter(name string, args []string, env []string) (Prozess, error) {
	cmd := exec.Command(name, args...)
	cmd.Env = env
	return &execProzess{cmd: cmd}, nil
}

// Instanz verwaltet die EIGENE Ollama-Instanz auf 127.0.0.1:11435.
type Instanz struct {
	BasisURL string
	Starter  ProzessStarter
	HTTP     *http.Client

	mu         sync.Mutex
	prozess    Prozess
	eigene     bool
	gestartet  bool
	Programm   string
	LetzterLog string
}

// NeueInstanz baut eine Instanz mit Standardwerten.
func NeueInstanz() *Instanz {
	return &Instanz{
		BasisURL: BasisURL,
		Starter:  standardStarter,
		HTTP:     &http.Client{Timeout: 10 * time.Second},
	}
}

func (i *Instanz) basis() string {
	if strings.TrimSpace(i.BasisURL) == "" {
		return BasisURL
	}
	return strings.TrimRight(strings.TrimSpace(i.BasisURL), "/")
}

func (i *Instanz) client() *http.Client {
	if i.HTTP != nil {
		return i.HTTP
	}
	return &http.Client{Timeout: 10 * time.Second}
}

// OllamaUmgebung liefert die festen Server-Einstellungen fuer die eigene
// Instanz. Beide KV-Variablen zusammen sind noetig, sonst wird der KV-Cache-
// Typ still ignoriert.
func OllamaUmgebung() map[string]string {
	return map[string]string{
		"OLLAMA_HOST":            Host + ":" + itoa(Port),
		"OLLAMA_KV_CACHE_TYPE":   "q8_0",
		"OLLAMA_FLASH_ATTENTION": "1",
		"OLLAMA_NUM_PARALLEL":    "1",
	}
}

// umgebungBauen uebernimmt die vorhandene Umgebung und ersetzt die Ollama-Variablen.
func umgebungBauen(basis []string, extra map[string]string) []string {
	out := make([]string, 0, len(basis)+len(extra))
	for _, e := range basis {
		name := e
		if idx := strings.IndexByte(e, '='); idx >= 0 {
			name = e[:idx]
		}
		if _, ersetzen := extra[name]; ersetzen {
			continue
		}
		// OLLAMA_MODELS bewusst behalten, damit dieselbe Modellablage genutzt wird.
		out = append(out, e)
	}
	for k, v := range extra {
		out = append(out, k+"="+v)
	}
	return out
}

// FindeOllamaProgramm sucht das Ollama-Programm: erst GALAXY_SPAR_OLLAMA,
// dann PATH, dann Windows-Standardpfade.
func FindeOllamaProgramm() (string, error) {
	if p := strings.TrimSpace(os.Getenv(EnvOllamaProgramm)); p != "" {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
		return "", fehlerf("Das per "+EnvOllamaProgramm+" gesetzte Ollama-Programm wurde nicht gefunden: "+p,
			"Setze "+EnvOllamaProgramm+" auf eine vorhandene Ollama-Programmdatei oder installiere Ollama von https://ollama.com/download.")
	}
	if p, err := exec.LookPath("ollama"); err == nil {
		return p, nil
	}
	if runtime.GOOS == "windows" {
		var kandidaten []string
		if la := os.Getenv("LOCALAPPDATA"); la != "" {
			kandidaten = append(kandidaten, filepath.Join(la, "Programs", "Ollama", "ollama.exe"))
		}
		if pf := os.Getenv("ProgramFiles"); pf != "" {
			kandidaten = append(kandidaten, filepath.Join(pf, "Ollama", "ollama.exe"))
		}
		for _, k := range kandidaten {
			if st, err := os.Stat(k); err == nil && !st.IsDir() {
				return k, nil
			}
		}
	}
	return "", fehlerf(
		"Ollama ist auf diesem Computer nicht installiert bzw. nicht gefunden worden.",
		"Installiere Ollama kostenlos von https://ollama.com/download (dieses Programm lädt Ollama nicht selbst herunter). Danach das Programm neu starten und die Einrichtung noch einmal drücken.",
	)
}

// Erreichbar prueft, ob unter der Basis-URL bereits eine Ollama-Instanz antwortet.
func (i *Instanz) Erreichbar(ctx context.Context) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, i.basis()+"/api/tags", nil)
	if err != nil {
		return false
	}
	resp, err := i.client().Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode == http.StatusOK
}

// StartetOderPrueft startet die eigene Instanz oder verwendet eine bereits
// laufende eigene Instanz auf dem eigenen Port wieder.
func (i *Instanz) StartetOderPrueft(ctx context.Context) (gestartet bool, wiederverwendet bool, err error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.gestartet {
		return false, true, nil
	}
	// Laeuft der eigene Port schon (eigene Instanz von frueher), wiederverwenden.
	if i.Erreichbar(ctx) {
		i.gestartet = true
		i.eigene = false
		return false, true, nil
	}
	programm, err := FindeOllamaProgramm()
	if err != nil {
		return false, false, err
	}
	i.Programm = programm
	starter := i.Starter
	if starter == nil {
		starter = standardStarter
	}
	env := umgebungBauen(os.Environ(), OllamaUmgebung())
	p, err := starter(programm, []string{"serve"}, env)
	if err != nil {
		return false, false, fehlerfFormat("Ollama konnte nicht gestartet werden: %v", err)
	}
	if err := p.Start(); err != nil {
		return false, false, fehlerf(
			"Ollama konnte nicht gestartet werden: "+err.Error(),
			"Prüfe, ob Ollama richtig installiert ist (https://ollama.com/download) und ob der Port 11435 frei ist.",
		)
	}
	i.prozess = p
	i.eigene = true
	// Warten bis /api/tags antwortet.
	deadline := time.Now().Add(20 * time.Second)
	for {
		if ctx.Err() != nil {
			beendeMitNachdruck(p, 1500*time.Millisecond)
			i.prozess = nil
			i.eigene = false
			return false, false, ctx.Err()
		}
		if i.Erreichbar(ctx) {
			i.gestartet = true
			return true, false, nil
		}
		if time.Now().After(deadline) {
			beendeMitNachdruck(p, 1500*time.Millisecond)
			i.prozess = nil
			i.eigene = false
			return false, false, fehlerf(
				"Die eigene Ollama-Instanz auf 127.0.0.1:11435 wurde nicht rechtzeitig erreichbar.",
				"Prüfe, ob Ollama gestartet werden kann (z. B. im Terminal „ollama serve“) und ob ein anderes Programm den Port 11435 blockiert.",
			)
		}
		select {
		case <-ctx.Done():
		case <-time.After(150 * time.Millisecond):
		}
	}
}

// beendeMitNachdruck bittet den Prozess hoeflich zu beenden und beendet ihn
// nach dem Zeitlimit hart, damit weder Prozess noch Wait-Goroutine haengen.
func beendeMitNachdruck(p Prozess, warte time.Duration) {
	if p == nil {
		return
	}
	_ = p.Beenden()
	done := make(chan struct{})
	go func() {
		_ = p.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(warte):
		if kb, ok := p.(interface{ SofortBeenden() error }); ok {
			_ = kb.SofortBeenden()
			select {
			case <-done:
			case <-time.After(time.Second):
			}
		}
	}
}

// Stop beendet die eigene Instanz sauber. Eine wiederverwendete fremde
// Nutzer-Instanz wird nie beendet, und der Port 11434 bleibt unangetastet.
func (i *Instanz) Stop() {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.prozess != nil && i.eigene {
		beendeMitNachdruck(i.prozess, 3*time.Second)
	}
	i.prozess = nil
	i.eigene = false
	i.gestartet = false
}

// Modelle liest die installierten Modelle ueber /api/tags der eigenen Instanz.
func (i *Instanz) Modelle(ctx context.Context) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, i.basis()+"/api/tags", nil)
	if err != nil {
		return nil, err
	}
	resp, err := i.client().Do(req)
	if err != nil {
		return nil, fehlerf(
			"Die eigene Ollama-Instanz auf 127.0.0.1:11435 ist nicht erreichbar.",
			"Drücke erneut auf Lokal prüfen. Ist Ollama installiert? Hilfe gibt es unter https://ollama.com/download.",
		)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fehlerfFormat("Ollama /api/tags meldete HTTP %d.", resp.StatusCode)
	}
	var antwort struct {
		Models []struct {
			Name  string `json:"name"`
			Model string `json:"model"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&antwort); err != nil {
		return nil, fehlerfFormat("Ollama /api/tags lieferte keine gueltige Antwort: %v", err)
	}
	namen := make([]string, 0, len(antwort.Models))
	for _, m := range antwort.Models {
		n := strings.TrimSpace(m.Name)
		if n == "" {
			n = strings.TrimSpace(m.Model)
		}
		if n != "" {
			namen = append(namen, n)
		}
	}
	return namen, nil
}

// Fortschritt ist ein Pull-Fortschritt fuer den Callback.
type Fortschritt struct {
	Phase     string  `json:"phase"` // "groesse", "pull", "test", "fertig"
	Status    string  `json:"status"`
	Modell    string  `json:"modell,omitempty"`
	Total     int64   `json:"total,omitempty"`
	Completed int64   `json:"completed,omitempty"`
	Prozent   float64 `json:"prozent,omitempty"`
	Text      string  `json:"text,omitempty"`
}

// Pull laedt ein Modell ueber die EIGENE Instanz (/api/pull) mit Fortschritt.
func (i *Instanz) Pull(ctx context.Context, modell string, fortschritt func(Fortschritt)) error {
	payload, _ := json.Marshal(map[string]any{"model": modell, "stream": true})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, i.basis()+"/api/pull", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	hc := *i.client()
	// Pull kann lange dauern; Timeout nur fuer den Gesamtkontext.
	hc.Timeout = 0
	resp, err := hc.Do(req)
	if err != nil {
		return fehlerf(
			"Das Modell "+modell+" konnte nicht geladen werden: "+err.Error(),
			"Prüfe die Internetverbindung und ob die eigene Ollama-Instanz läuft, und versuche es dann noch einmal.",
		)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
		return fehlerfFormat("Ollama /api/pull meldete HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	gesehen := false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var zeile struct {
			Status    string `json:"status"`
			Total     int64  `json:"total"`
			Completed int64  `json:"completed"`
			Error     string `json:"error"`
		}
		if err := json.Unmarshal([]byte(line), &zeile); err != nil {
			continue
		}
		if zeile.Error != "" {
			return fehlerf(
				"Das Modell "+modell+" konnte nicht geladen werden: "+zeile.Error,
				"Prüfe den Modellnamen, die Internetverbindung und den freien Speicherplatz und versuche es dann noch einmal.",
			)
		}
		gesehen = true
		p := Fortschritt{Phase: "pull", Modell: modell, Status: zeile.Status, Total: zeile.Total, Completed: zeile.Completed, Text: zeile.Status}
		if zeile.Total > 0 {
			p.Prozent = float64(zeile.Completed) / float64(zeile.Total) * 100
			if p.Prozent > 100 {
				p.Prozent = 100
			}
		}
		if fortschritt != nil {
			fortschritt(p)
		}
	}
	if err := scanner.Err(); err != nil {
		return fehlerfFormat("Der Download von %s wurde unterbrochen: %v", modell, err)
	}
	if !gesehen {
		return fehlerfFormat("Ollama /api/pull lieferte keinen Fortschritt fuer %s.", modell)
	}
	return nil
}

// ChatTest macht einen kleinen Chat-Aufruf ueber die eigene Instanz und
// entlaedt das Modell danach wieder.
func (i *Instanz) ChatTest(ctx context.Context, modell string, leise bool) error {
	options := map[string]any{
		"num_ctx":          NumCtx,
		"num_predict":      16,
		"temperature":      0,
		"presence_penalty": 0,
	}
	if leise {
		options["num_gpu"] = 0
	}
	payload := map[string]any{
		"model":      modell,
		"stream":     false,
		"think":      false,
		"keep_alive": KeepAliveSitzung,
		"messages": []map[string]string{
			{"role": "user", "content": "Antworte nur mit: ok"},
		},
		"options": options,
	}
	daten, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, i.basis()+"/api/chat", bytes.NewReader(daten))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := i.client().Do(req)
	if err != nil {
		return fehlerf(
			"Der Verbindungs-Test mit "+modell+" hat nicht geklappt: "+err.Error(),
			"Prüfe, ob die eigene Ollama-Instanz läuft und das Modell installiert ist, und versuche es dann noch einmal.",
		)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 400))
		return fehlerf(
			fmt.Sprintf("Der Verbindungs-Test mit %s meldete HTTP %d: %s", modell, resp.StatusCode, strings.TrimSpace(string(body))),
			"Prüfe, ob das Modell vollständig geladen wurde, und drücke dann erneut auf Einrichten.",
		)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
	// Modell sofort wieder entladen (Sitzungsende).
	_ = i.Entlade(ctx, modell)
	return nil
}

// Entlade entlaedt ein Modell aktiv aus dem Speicher (keep_alive 0).
func (i *Instanz) Entlade(ctx context.Context, modell string) error {
	payload, _ := json.Marshal(map[string]any{"model": modell, "keep_alive": 0})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, i.basis()+"/api/generate", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := i.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return nil
}

// CheckErgebnis ist das Ergebnis des Lokal-Checks.
type CheckErgebnis struct {
	Erreichbar        bool       `json:"erreichbar"`
	Gestartet         bool       `json:"gestartet"`
	Wiederverwendet   bool       `json:"wiederverwendet"`
	Modelle           []string   `json:"modelle"`
	GrafikspeicherGB  int        `json:"grafikspeicherGB"`
	GPUUnbekannt      bool       `json:"gpuUnbekannt"`
	SpielLaeuft       bool       `json:"spielLaeuft"`
	Empfehlung        Empfehlung `json:"-"`
	EmpfehlungText    string     `json:"empfehlung"`
	EmpfohlenesModell string     `json:"empfohlenesModell"`
	Hinweis           string     `json:"hinweis,omitempty"`
	WasTun            string     `json:"wasTun,omitempty"`
}

// LokalCheck prueft die eigene Instanz, liest Modelle und ermittelt die Empfehlung.
func LokalCheck(ctx context.Context, inst *Instanz) CheckErgebnis {
	if inst == nil {
		inst = NeueInstanz()
	}
	erg := CheckErgebnis{SpielLaeuft: SpielLaeuft()}
	vram, bekannt := GrafikspeicherGB()
	erg.GrafikspeicherGB = vram
	erg.GPUUnbekannt = !bekannt
	erg.Empfehlung = EmpfehlungFuer(vram, bekannt)
	erg.EmpfehlungText = erg.Empfehlung.Text
	erg.EmpfohlenesModell = erg.Empfehlung.Modell.ID
	gestartet, wieder, err := inst.StartetOderPrueft(ctx)
	if err != nil {
		if f, ok := err.(*Fehler); ok {
			erg.Hinweis = f.Titel
			erg.WasTun = f.WasTun
		} else {
			erg.Hinweis = err.Error()
		}
		return erg
	}
	erg.Gestartet = gestartet
	erg.Wiederverwendet = wieder
	erg.Erreichbar = true
	modelle, err := inst.Modelle(ctx)
	if err != nil {
		if f, ok := err.(*Fehler); ok {
			erg.Hinweis = f.Titel
			erg.WasTun = f.WasTun
		} else {
			erg.Hinweis = err.Error()
		}
		return erg
	}
	if modelle == nil {
		modelle = []string{}
	}
	erg.Modelle = modelle
	return erg
}

// ModellVorhanden prueft, ob ein Modellname in der Tag-Liste ist (mit/ohne :latest).
func ModellVorhanden(modelle []string, id string) bool {
	id = strings.TrimSpace(id)
	for _, m := range modelle {
		if m == id || strings.TrimSuffix(m, ":latest") == strings.TrimSuffix(id, ":latest") {
			return true
		}
	}
	return false
}

// FehlerAlsText liefert Titel und WasTun fuer die Oberflaeche.
func FehlerAlsText(err error) (string, string) {
	var f *Fehler
	if errors.As(err, &f) {
		return f.Titel, f.WasTun
	}
	return fmt.Sprint(err), ""
}
