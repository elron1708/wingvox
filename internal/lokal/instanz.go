package lokal

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"galaxyspar/internal/provider"
	"galaxyspar/internal/startuplog"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"galaxyspar/internal/winproc"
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
	winproc.Hide(cmd)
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
	warteDone  chan struct{}
	eigene     bool
	gestartet  bool
	fuerAlle   bool // die Crew benutzt das grosse Modell mit
	alteAblage bool // Umzug ging nicht, siehe ablage.go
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

// NeueErzaehlerInstanz ist das zweite Ollama fuer den Storyteller.
func NeueErzaehlerInstanz() *Instanz {
	i := NeueInstanz()
	i.BasisURL = ErzaehlerBasisURL
	return i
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

func gueltigerKontext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

// zwischenspeicherMB begrenzt, wie viele schon gelesene Anfragen Ollama im
// Arbeitsspeicher aufhebt. Ohne Grenze waechst das beim Spielen bis auf 8 GB.
const zwischenspeicherMB = 1024

// OllamaUmgebung liefert die festen Server-Einstellungen fuer die eigene
// Instanz. LLAMA_ARG_CACHE_RAM reicht Ollama an llama-server weiter. Beide KV-Variablen zusammen sind noetig, sonst wird der KV-Cache-
// Typ still ignoriert.
func OllamaUmgebung() map[string]string {
	return map[string]string{
		"OLLAMA_HOST":              Host + ":" + itoa(Port),
		"OLLAMA_KV_CACHE_TYPE":     "q8_0",
		"OLLAMA_FLASH_ATTENTION":   "1",
		"OLLAMA_NUM_PARALLEL":      "1",
		"OLLAMA_MAX_LOADED_MODELS": "1", // nie zwei Modelle zugleich auf der Karte
		"LLAMA_ARG_CACHE_RAM":      itoa(zwischenspeicherMB),
	}
}

// umgebungBauen uebernimmt die vorhandene Umgebung und ersetzt die Ollama-Variablen.
func umgebungBauen(basis []string, extra map[string]string) []string {
	ersetzen := make(map[string]bool, len(extra))
	for k := range extra {
		ersetzen[strings.ToLower(k)] = true
	}
	out := make([]string, 0, len(basis)+len(extra))
	for _, e := range basis {
		name := e
		if idx := strings.IndexByte(e, '='); idx >= 0 {
			name = e[:idx]
		}
		if ersetzen[strings.ToLower(name)] {
			continue
		}
		out = append(out, e)
	}
	keys := make([]string, 0, len(extra))
	for k := range extra {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out = append(out, k+"="+extra[k])
	}
	return out
}

// FindeOllamaProgramm sucht das Ollama-Programm: erst GALAXY_SPAR_OLLAMA,
// dann den Wingvox-Ordner, dann PATH und die Windows-Standardpfade.
func FindeOllamaProgramm() (string, error) {
	if p := strings.TrimSpace(os.Getenv(EnvOllamaProgramm)); p != "" {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
		return "", fehlerf("Das per "+EnvOllamaProgramm+" gesetzte Ollama-Programm wurde nicht gefunden: "+p,
			"Setze "+EnvOllamaProgramm+" auf eine vorhandene Ollama-Programmdatei oder installiere Ollama von https://ollama.com/download.")
	}
	if ordner := eigenesProgramm(); ordner != "" && istDatei(ollamaDatei(ordner)) {
		return ollamaDatei(ordner), nil
	}
	if p, err := exec.LookPath("ollama"); err == nil {
		return p, nil
	}
	if runtime.GOOS == "windows" {
		for _, ordner := range alteProgramme() {
			if k := ollamaDatei(ordner); istDatei(k) {
				return k, nil
			}
		}
	}
	return "", fehlerf(
		"Ollama ist auf diesem Computer nicht installiert bzw. nicht gefunden worden.",
		"Installiere Ollama kostenlos von https://ollama.com/download. Danach das Programm neu starten und die Einrichtung noch einmal drücken.",
	)
}

// Erreichbar prueft, ob unter der Basis-URL bereits eine Ollama-Instanz antwortet.
func (i *Instanz) Erreichbar(ctx context.Context) bool {
	ctx = gueltigerKontext(ctx)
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
	ctx = gueltigerKontext(ctx)
	if err := ctx.Err(); err != nil {
		return false, false, err
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.Erreichbar(ctx) {
		if i.gestartet {
			return false, true, nil
		}
		// Laeuft der eigene Port schon (eigene Instanz von frueher), wiederverwenden.
		i.gestartet = true
		i.eigene = false
		return false, true, nil
	}
	if i.gestartet && i.eigene && i.prozess != nil {
		// Der frueher gestartete eigene Prozess antwortet nicht mehr; erst
		// aufraeumen, bevor neu gestartet wird.
		beendeMitWarten(i.prozess, i.warteDone, 1500*time.Millisecond)
		i.prozess = nil
		i.warteDone = nil
		i.eigene = false
		i.gestartet = false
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
	umgebung := OllamaUmgebung()
	if i.basis() == ErzaehlerBasisURL {
		umgebung["OLLAMA_HOST"] = Host + ":" + itoa(ErzaehlerPort)
		umgebung["OLLAMA_CONTEXT_LENGTH"] = itoa(ErzaehlerKontext)
		umgebung["OLLAMA_KEEP_ALIVE"] = "60m"
		// 4 GB bleiben auf der Karte frei: fuer die KI der Crew und fuer das Spiel.
		umgebung["OLLAMA_GPU_OVERHEAD"] = "4294967296"
		if i.fuerAlle {
			// Zwei Plaetze: Die Crew antwortet auch, waehrend der Storyteller
			// schreibt, und jeder behaelt seinen Verlauf im Speicher.
			umgebung["OLLAMA_NUM_PARALLEL"] = "2"
			umgebung["OLLAMA_GPU_OVERHEAD"] = "1073741824" // kein zweites Modell auf der Karte
		}
	}
	if ordner := eigeneModelle(); ordner != "" && !i.alteAblage {
		umgebung["OLLAMA_MODELS"] = ordner
	}
	env := umgebungBauen(os.Environ(), umgebung)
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
	done := make(chan struct{})
	i.warteDone = done
	go func() {
		defer startuplog.Recover("lokal-instanz-wait", false)
		defer close(done)
		_ = p.Wait()
	}()
	// Warten bis /api/tags antwortet.
	deadline := time.Now().Add(20 * time.Second)
	for {
		if ctx.Err() != nil {
			beendeMitWarten(p, i.warteDone, 1500*time.Millisecond)
			i.prozess = nil
			i.warteDone = nil
			i.eigene = false
			return false, false, ctx.Err()
		}
		if i.Erreichbar(ctx) {
			i.gestartet = true
			return true, false, nil
		}
		if time.Now().After(deadline) {
			beendeMitWarten(p, i.warteDone, 1500*time.Millisecond)
			i.prozess = nil
			i.warteDone = nil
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

func beendeMitWarten(p Prozess, done <-chan struct{}, warte time.Duration) {
	if p == nil {
		return
	}
	_ = p.Beenden()
	if done == nil {
		d := make(chan struct{})
		done = d
		go func() {
			defer startuplog.Recover("lokal-instanz-1", false)
			_ = p.Wait()
			close(d)
		}()
	}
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
		beendeMitWarten(i.prozess, i.warteDone, 3*time.Second)
	}
	i.prozess = nil
	i.warteDone = nil
	i.eigene = false
	i.gestartet = false
}

// FuerAlle legt fest, ob auch die Crew das grosse Modell benutzt. Laeuft Ollama
// noch anders, startet es beim naechsten Mal neu.
func (i *Instanz) FuerAlle(ja bool) {
	i.mu.Lock()
	anders := i.fuerAlle != ja
	i.fuerAlle = ja
	i.mu.Unlock()
	if anders {
		i.Stop()
	}
}

// Modelle liest die installierten Modelle ueber /api/tags der eigenen Instanz.
func (i *Instanz) Modelle(ctx context.Context) ([]string, error) {
	ctx = gueltigerKontext(ctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, i.basis()+"/api/tags", nil)
	if err != nil {
		return nil, err
	}
	resp, err := i.client().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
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
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&antwort); err != nil {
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
	ctx = gueltigerKontext(ctx)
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
		if zeile.Status == "success" {
			gesehen = true
		}
		p := Fortschritt{Phase: "pull", Modell: modell, Status: zeile.Status, Total: zeile.Total, Completed: zeile.Completed, Text: klarschriftPullStatus(zeile.Status)}
		if zeile.Total > 0 {
			p.Prozent = float64(zeile.Completed) / float64(zeile.Total) * 100
			if p.Prozent > 100 {
				p.Prozent = 100
			}
			if p.Prozent < 0 {
				p.Prozent = 0
			}
			p.Text = fmt.Sprintf("Herunterladen: %.0f %% (%s / %s)", p.Prozent, formatBytesDE(zeile.Completed), formatBytesDE(zeile.Total))
		}
		if fortschritt != nil {
			fortschritt(p)
		}
	}
	if err := scanner.Err(); err != nil {
		return fehlerfFormat("Der Download von %s wurde unterbrochen: %v", modell, err)
	}
	if !gesehen {
		return fehlerfFormat("Ollama /api/pull lieferte keine Abschlussbestätigung fuer %s.", modell)
	}
	return nil
}

const pullVersuche = 3

var pullPause = 5 * time.Second

// Hole laedt ein Modell aus dem Katalog bei Hugging Face und legt es danach unter
// seinem kurzen Namen an. Was schon da ist, wird nicht noch einmal geladen, auch
// wenn es frueher aus der Bibliothek von Ollama kam.
func (i *Instanz) Hole(ctx context.Context, m Modell, fortschritt func(Fortschritt)) error {
	if da, err := i.Modelle(ctx); err == nil && slices.Contains(da, m.ID) {
		return nil
	}
	if m.Quelle == "" {
		return fehlerf("Das Modell "+m.Anzeige+" bietet Wingvox nicht mehr an.", "Wähle unter KI ein anderes Modell.")
	}
	// Dan am 2.1.2027: Modelle kommen nur von Hugging Face, von nirgendwo anders.
	if !strings.HasPrefix(m.Quelle, "huggingface.co/") {
		return fehlerf("Wingvox lädt Modelle nur von Hugging Face.", "Wähle unter KI ein anderes Modell.")
	}
	// Hugging Face weist bei Andrang kurz ab (HTTP 429). Fertige Teile bleiben
	// liegen, ein neuer Versuch macht dort weiter.
	ctx = gueltigerKontext(ctx)
	err := i.Pull(ctx, m.Quelle, fortschritt)
	for n := 1; err != nil && n < pullVersuche && ctx.Err() == nil; n++ {
		select {
		case <-ctx.Done():
		case <-time.After(time.Duration(n) * pullPause):
			err = i.Pull(ctx, m.Quelle, fortschritt)
		}
	}
	if err != nil {
		return err
	}
	anlegen := map[string]any{"model": m.ID, "from": m.Quelle, "stream": false}
	if m.Vorlage != "" {
		anlegen["renderer"], anlegen["parser"] = m.Vorlage, m.Vorlage
	}
	payload, _ := json.Marshal(anlegen)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, i.basis()+"/api/create", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	hc := *i.client()
	hc.Timeout = 0
	resp, err := hc.Do(req)
	if err != nil {
		return fehlerf("Das Modell "+m.Anzeige+" konnte nicht angelegt werden: "+err.Error(), "Versuche es noch einmal. Der Download beginnt dabei nicht von vorn.")
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4000))
	if resp.StatusCode != http.StatusOK || !bytes.Contains(body, []byte(`"success"`)) {
		return fehlerf(
			fmt.Sprintf("Das Modell %s konnte nicht angelegt werden (HTTP %d): %s", m.Anzeige, resp.StatusCode, strings.TrimSpace(string(body))),
			"Vermutlich ist Ollama zu alt. Installiere die neueste Version von https://ollama.com/download und versuche es noch einmal.",
		)
	}
	return nil
}

func klarschriftPullStatus(status string) string {
	s := strings.TrimSpace(status)
	switch {
	case s == "pulling manifest":
		return "Lade Modell-Informationen …"
	case strings.HasPrefix(s, "verifying"):
		return "Prüfe Download …"
	case strings.HasPrefix(s, "writing"):
		return "Speichere Modell …"
	case s == "success":
		return "Download abgeschlossen."
	case strings.HasPrefix(s, "pulling "):
		return "Starte Download …"
	default:
		return s
	}
}

func formatBytesDE(b int64) string {
	if b >= 1<<30 {
		return strings.ReplaceAll(fmt.Sprintf("%.2f GB", float64(b)/(1<<30)), ".", ",")
	}
	if b >= 1<<20 {
		return fmt.Sprintf("%d MB", b/(1<<20))
	}
	return fmt.Sprintf("%d KB", (b+1023)/1024)
}

// ChatTest macht einen kleinen Chat-Aufruf ueber die eigene Instanz und
// entlaedt das Modell danach wieder.
func (i *Instanz) ChatTest(ctx context.Context, modell string, leise bool) error {
	ctx = gueltigerKontext(ctx)
	options := map[string]any{
		"num_ctx":          provider.LokalerKontext(leise),
		"num_predict":      16,
		"temperature":      0,
		"presence_penalty": 0,
	}
	if leise {
		options["num_gpu"] = 0
	}
	provider.OllamaLadewerte(modell, options)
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
	testClient := *i.client()
	if testClient.Timeout < 2*time.Minute {
		testClient.Timeout = 2 * time.Minute
	}
	resp, err := testClient.Do(req)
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
	if _, err := io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024)); err != nil {
		return fehlerf(
			"Der Verbindungs-Test mit "+modell+" wurde unterbrochen: "+err.Error(),
			"Prüfe, ob die eigene Ollama-Instanz läuft, und versuche es dann noch einmal.",
		)
	}
	// Modell sofort wieder entladen (Sitzungsende).
	entladeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	_ = i.Entlade(entladeCtx, modell)
	cancel()
	return nil
}

// GrakaAnteil sagt, wie viel Prozent des geladenen Modells auf der Grafikkarte
// liegen. ok ist false, wenn gerade nichts geladen ist.
func (i *Instanz) GrakaAnteil(ctx context.Context) (prozent int, ok bool) {
	req, err := http.NewRequestWithContext(gueltigerKontext(ctx), http.MethodGet, i.basis()+"/api/ps", nil)
	if err != nil {
		return 0, false
	}
	resp, err := i.client().Do(req)
	if err != nil {
		return 0, false
	}
	defer resp.Body.Close()
	var a struct {
		Models []struct {
			Size     int64 `json:"size"`
			SizeVRAM int64 `json:"size_vram"`
		} `json:"models"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&a) != nil || len(a.Models) == 0 || a.Models[0].Size <= 0 {
		return 0, false
	}
	return int(a.Models[0].SizeVRAM * 100 / a.Models[0].Size), true
}

// Entlade entlaedt ein Modell aktiv aus dem Speicher (keep_alive 0).
func (i *Instanz) Entlade(ctx context.Context, modell string) error {
	ctx = gueltigerKontext(ctx)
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
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fehlerfFormat("Ollama /api/generate meldete HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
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
