package selftest

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"galaxyspar/internal/config"
	"galaxyspar/internal/lokal"
	"galaxyspar/internal/provider"
)

type lokalProzess struct {
	beendet bool
	onStart func()
}

func (p *lokalProzess) Start() error {
	if p.onStart != nil {
		p.onStart()
	}
	return nil
}
func (p *lokalProzess) Wait() error    { return nil }
func (p *lokalProzess) Beenden() error { p.beendet = true; return nil }

func runLokal(basis string, ok func(string)) error {
	// Fake-Ollama bevorzugt auf 127.0.0.1:11435, sonst injizierbare Basis-URL.
	ln, err := net.Listen("tcp", "127.0.0.1:11435")
	portHinweis := "Fake-Ollama auf 127.0.0.1:11435"
	if err != nil {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return err
		}
		portHinweis = "Fake-Ollama auf injizierter Basis-URL " + ln.Addr().String()
	}
	var mu sync.Mutex
	var pulls int
	var letzterChat map[string]any
	var letztesEntladen map[string]any
	serverBereit := false
	mux := http.NewServeMux()
	mux.HandleFunc("/api/create", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"success"}`))
	})
	mux.HandleFunc("/api/tags", func(w http.ResponseWriter, r *http.Request) {
		if !serverBereit {
			http.Error(w, "noch nicht gestartet", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"models":[{"name":"qwen3.5:4b-q4_K_M"}]}`))
	})
	mux.HandleFunc("/api/pull", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		pulls++
		mu.Unlock()
		fl, _ := w.(http.Flusher)
		for _, z := range []string{
			`{"status":"pulling manifest"}`,
			`{"status":"pulling layer","total":100,"completed":40}`,
			`{"status":"pulling layer","total":100,"completed":100}`,
			`{"status":"success"}`,
		} {
			fmt.Fprintln(w, z)
			if fl != nil {
				fl.Flush()
			}
		}
	})
	mux.HandleFunc("/api/chat", func(w http.ResponseWriter, r *http.Request) {
		var p map[string]any
		_ = json.NewDecoder(r.Body).Decode(&p)
		mu.Lock()
		letzterChat = p
		mu.Unlock()
		_, _ = w.Write([]byte(`{"model":"qwen3.5:4b-q4_K_M","message":{"role":"assistant","content":"{\"tool\":\"say\",\"arguments\":{\"text\":\"Hallo\"}}"},"done_reason":"stop"}`))
	})
	mux.HandleFunc("/api/generate", func(w http.ResponseWriter, r *http.Request) {
		var p map[string]any
		_ = json.NewDecoder(r.Body).Decode(&p)
		mu.Lock()
		letztesEntladen = p
		mu.Unlock()
		_, _ = w.Write([]byte(`{"done":true}`))
	})
	server := &http.Server{Handler: mux}
	go func() { _ = server.Serve(ln) }()
	defer server.Close()
	fakeURL := "http://" + ln.Addr().String()

	// --- Instanz-Start-Logik mit injizierbarem Prozess-Starter ---
	ollamaDatei := filepath.Join(basis, "fake-ollama")
	if err := os.WriteFile(ollamaDatei, []byte("fake"), 0o755); err != nil {
		return err
	}
	altOllama, hatteOllama := os.LookupEnv(lokal.EnvOllamaProgramm)
	_ = os.Setenv(lokal.EnvOllamaProgramm, ollamaDatei)
	defer func() {
		if hatteOllama {
			_ = os.Setenv(lokal.EnvOllamaProgramm, altOllama)
		} else {
			_ = os.Unsetenv(lokal.EnvOllamaProgramm)
		}
	}()
	var startName string
	var startArgs, startEnv []string
	proc := &lokalProzess{onStart: func() { serverBereit = true }}
	inst := &lokal.Instanz{
		BasisURL: fakeURL,
		Starter: func(name string, args []string, env []string) (lokal.Prozess, error) {
			startName, startArgs, startEnv = name, args, env
			return proc, nil
		},
	}
	gestartet, wieder, err := inst.StartetOderPrueft(context.Background())
	if err != nil || !gestartet || wieder {
		return fmt.Errorf("Instanz-Start fehlgeschlagen: gestartet=%v wieder=%v err=%v", gestartet, wieder, err)
	}
	if startName != ollamaDatei || len(startArgs) != 1 || startArgs[0] != "serve" {
		return fmt.Errorf("Ollama-Startbefehl falsch: %s %v", startName, startArgs)
	}
	envMap := map[string]string{}
	for _, e := range startEnv {
		if k, v, ok := strings.Cut(e, "="); ok {
			envMap[k] = v
		}
	}
	for k, want := range map[string]string{
		"OLLAMA_HOST":              "127.0.0.1:11435",
		"OLLAMA_KV_CACHE_TYPE":     "q8_0",
		"OLLAMA_FLASH_ATTENTION":   "1",
		"OLLAMA_NUM_PARALLEL":      "1",
		"OLLAMA_MAX_LOADED_MODELS": "1",
		"LLAMA_ARG_CACHE_RAM":      "1024",
	} {
		if envMap[k] != want {
			return fmt.Errorf("Ollama-Umgebung %s=%q, erwartet %q", k, envMap[k], want)
		}
	}
	// Zweite Instanz auf demselben Port wird wiederverwendet (kein zweiter Start).
	inst2 := &lokal.Instanz{
		BasisURL: fakeURL,
		Starter: func(string, []string, []string) (lokal.Prozess, error) {
			return nil, fmt.Errorf("darf nicht erneut starten")
		},
	}
	g2, w2, err := inst2.StartetOderPrueft(context.Background())
	if err != nil || g2 || !w2 {
		return fmt.Errorf("laufende eigene Instanz nicht wiederverwendet: %v %v %v", g2, w2, err)
	}
	inst.Stop()
	if !proc.beendet {
		return fmt.Errorf("eigene Instanz wurde beim Stop nicht beendet")
	}
	ok(portHinweis + ": Start mit OLLAMA_HOST/KV_CACHE_TYPE/FLASH_ATTENTION/NUM_PARALLEL, Wiederverwendung, sauberes Beenden")

	// --- Pull-Fortschritt ---
	var prozente []float64
	instLaufend := &lokal.Instanz{BasisURL: fakeURL}
	if err := instLaufend.Pull(context.Background(), "qwen3.5:4b-q4_K_M", func(f lokal.Fortschritt) {
		if f.Prozent > 0 {
			prozente = append(prozente, f.Prozent)
		}
	}); err != nil {
		return err
	}
	if len(prozente) < 2 || prozente[len(prozente)-1] != 100 {
		return fmt.Errorf("Pull-Fortschritt unvollstaendig: %v", prozente)
	}
	ok("Pull ueber eigene Instanz mit Fortschritts-Callback (40 %, 100 %, success)")

	// --- Empfehlungs-Regeln ---
	if e := lokal.EmpfehlungFuer(16, true); e.Modell.Groesse != "4B" || e.GrakaSchonen != "ausgewogen" {
		return fmt.Errorf("Empfehlung ab 15 GB falsch: %+v", e)
	}
	if e := lokal.EmpfehlungFuer(12, true); e.Modell.ID != lokal.StandardModell().ID || e.GrakaSchonen != "ausgewogen" {
		return fmt.Errorf("Empfehlung 8-12 GB falsch: %+v", e)
	}
	if e := lokal.EmpfehlungFuer(6, true); e.GrakaSchonen != "leise" {
		return fmt.Errorf("Empfehlung 6 GB falsch: %+v", e)
	}
	if e := lokal.EmpfehlungFuer(0, false); e.GrakaSchonen != "ausgewogen" {
		return fmt.Errorf("Empfehlung unbekannt falsch: %+v", e)
	}
	std := lokal.StandardModell()
	if std.ID != "wingvox-nemotron-bolt:e2b" {
		return fmt.Errorf("Standardmodell falsch: %s", std.ID)
	}
	ok("Empfehlungs-Regeln: ab 8 GB und unbekannt Grafikkarte, darunter Prozessor; Standard Nemotron E2B")

	// --- Einrichtung: Groesse, Pull, Config, Verbindungstest ---
	cfgDir := filepath.Join(basis, "cfg-lokal")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		return err
	}
	cfgPfad := filepath.Join(cfgDir, config.DateiName)
	if err := config.Save(cfgPfad, config.Default()); err != nil {
		return err
	}
	pulls = 0
	letzterChat = nil
	letztesEntladen = nil
	var phasen []string
	var groesseText string
	ein := &lokal.Einrichter{
		Instanz:     instLaufend,
		SpielLaeuft: func() bool { return false },
		GPU:         func() (int, bool) { return 4, true },
	}
	neu, err := lokal.Einrichten(context.Background(), ein, cfgPfad, std.ID, func(f lokal.Fortschritt) {
		phasen = append(phasen, f.Phase)
		if f.Phase == "groesse" {
			groesseText = f.Text
		}
	})
	if err != nil {
		return err
	}
	if neu.Modell != std.ID {
		return fmt.Errorf("Einrichten lieferte falsches Modell: %s", neu.Modell)
	}
	if pulls != 1 {
		return fmt.Errorf("Pull-Anzahl bei Einrichtung: %d", pulls)
	}
	if !strings.Contains(groesseText, "ungefähr") || !strings.Contains(groesseText, "3,4 GB") {
		return fmt.Errorf("Groessenangabe vor Download fehlt: %q", groesseText)
	}
	if len(phasen) == 0 || phasen[0] != "groesse" || phasen[len(phasen)-1] != "fertig" {
		return fmt.Errorf("Fortschrittsphasen falsch: %v", phasen)
	}
	gespeichert, err := config.Load(cfgPfad)
	if err != nil {
		return err
	}
	if gespeichert.Anbieter != "ollama" || gespeichert.Modell != std.ID || gespeichert.BasisURL != lokal.BasisURL || gespeichert.GrakaSchonen != "leise" {
		return fmt.Errorf("Config nach Einrichtung falsch: %+v", gespeichert)
	}
	if letzterChat == nil {
		return fmt.Errorf("Verbindungs-Test (Chat) fehlte")
	}
	if letztesEntladen == nil || letztesEntladen["keep_alive"].(float64) != 0 {
		return fmt.Errorf("Modell nach Verbindungs-Test nicht entladen: %v", letztesEntladen)
	}
	ok("Einrichten: Groesse vorher, Pull, Config (ollama/11435/leise), kurzer Chat-Test, Entladen")

	// --- Spiel-Erkennung blockiert Download/Modellwechsel ---
	pullsVorher := pulls
	einSpiel := &lokal.Einrichter{
		Instanz:     instLaufend,
		SpielLaeuft: func() bool { return true },
	}
	if _, err := lokal.Einrichten(context.Background(), einSpiel, cfgPfad, lokal.Katalog[2].ID, nil); err == nil ||
		!strings.Contains(err.Error(), "erst nach dem Spielen") {
		return fmt.Errorf("Spiel blockiert Einrichtung nicht: %v", err)
	}
	if pulls != pullsVorher {
		return fmt.Errorf("Download trotz laufendem Spiel gestartet")
	}
	ok("Spiel-Erkennung blockiert Download und Modell-Wechsel ('erst nach dem Spielen')")

	// --- Anfrage-Werte, JSON-Schema-Zwang, leise/ausgewogen, Entladen ---
	c, err := provider.NewOllamaClient(fakeURL, "qwen3:4b-instruct-2507-q4_K_M", true, nil), error(nil)
	if err != nil {
		return err
	}
	antwort, err := c.Chat(context.Background(), provider.Request{
		System:   "Fester System-Prompt",
		Messages: []provider.Message{{Role: "user", Content: "Ereignis"}},
		Tools: []provider.ToolDef{{
			Name:        "say",
			Description: "sagt etwas",
			Schema:      json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}}}`),
		}},
		Temperature: 0.7,
		MaxTokens:   2000,
	})
	if err != nil {
		return err
	}
	opts, _ := letzterChat["options"].(map[string]any)
	if opts["num_ctx"].(float64) != provider.OllamaNumCtxCPU || opts["temperature"].(float64) != provider.OllamaTemperatur ||
		opts["presence_penalty"].(float64) != provider.OllamaPresencePen || opts["num_predict"].(float64) != provider.OllamaNumPredict ||
		opts["num_gpu"].(float64) != 0 {
		return fmt.Errorf("Anfragewerte leise falsch: %v", opts)
	}
	if letzterChat["keep_alive"] != "30m" || letzterChat["think"] != false {
		return fmt.Errorf("keep_alive/think falsch: %v", letzterChat)
	}
	if _, ok := letzterChat["format"]; ok {
		return fmt.Errorf("format darf bei nativen Tools nicht gesetzt sein: %v", letzterChat["format"])
	}
	if tools, ok := letzterChat["tools"].([]any); !ok || len(tools) == 0 {
		return fmt.Errorf("native tools fehlen: %v", letzterChat["tools"])
	}
	if len(antwort.ToolCalls) != 1 || antwort.ToolCalls[0].Name != "say" {
		return fmt.Errorf("Tool-Aufruf nicht erkannt: %+v", antwort.ToolCalls)
	}
	if err := c.Entlade(context.Background()); err != nil {
		return err
	}
	if letztesEntladen["keep_alive"].(float64) != 0 {
		return fmt.Errorf("Entladen mit keep_alive 0 fehlgeschlagen: %v", letztesEntladen)
	}
	letzterChat = nil
	cLeise, err := provider.NewOllamaClient(fakeURL, "qwen3:4b-instruct-2507-q4_K_M", false, nil), error(nil)
	if err != nil {
		return err
	}
	if _, err := cLeise.Chat(context.Background(), provider.Request{Messages: []provider.Message{{Role: "user", Content: "Hi"}}}); err != nil {
		return err
	}
	if _, hat := letzterChat["options"].(map[string]any)["num_gpu"]; hat {
		return fmt.Errorf("ausgewogen setzt num_gpu: %v", letzterChat["options"])
	}
	fabrik, err := provider.New(provider.Settings{Preset: "ollama", Model: std.ID, GrakaSchonen: "leise"})
	if err != nil {
		return err
	}
	_ = fabrik
	ok("Anfragewerte: num_ctx 8192, Temperatur 0.4, Presence 0.2, think aus, num_predict 600, keep_alive 30m, num_gpu 0 bei leise, native tools, Entladen")

	return nil
}
