package lokal

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/provider"
)

func TestOllamaUmgebungUndStart(t *testing.T) {
	var gotName string
	var gotArgs, gotEnv []string
	var beendet bool
	var mu sync.Mutex
	inst := &Instanz{
		BasisURL: "http://127.0.0.1:1", // unerreichbar: Start wird simuliert
		Starter: func(name string, args []string, env []string) (Prozess, error) {
			mu.Lock()
			gotName, gotArgs, gotEnv = name, args, env
			mu.Unlock()
			return &fakeProzess{beenden: func() { mu.Lock(); beendet = true; mu.Unlock() }}, nil
		},
	}
	t.Setenv(EnvOllamaProgramm, "/tmp/fake-ollama")
	// Fake-Programmdatei anlegen.
	pfad := filepath.Join(t.TempDir(), "ollama")
	if err := os.WriteFile(pfad, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvOllamaProgramm, pfad)
	t.Setenv("OLLAMA_KV_CACHE_TYPE", "f16")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	_, _, err := inst.StartetOderPrueft(ctx)
	if err == nil {
		// Erwartet Timeout/Fehler, da der Fake-Server nicht antwortet;
		// entscheidend sind Aufruf und Umgebung.
	}
	mu.Lock()
	defer mu.Unlock()
	if gotName != pfad || len(gotArgs) != 1 || gotArgs[0] != "serve" {
		t.Fatalf("Startbefehl falsch: %s %v", gotName, gotArgs)
	}
	envMap := map[string]string{}
	for _, e := range gotEnv {
		if k, v, ok := strings.Cut(e, "="); ok {
			envMap[k] = v
		}
	}
	want := map[string]string{
		"OLLAMA_HOST":            "127.0.0.1:11435",
		"OLLAMA_KV_CACHE_TYPE":   "q8_0",
		"OLLAMA_FLASH_ATTENTION": "1",
		"OLLAMA_NUM_PARALLEL":    "1",
	}
	for k, v := range want {
		if envMap[k] != v {
			t.Errorf("Env %s=%q, erwartet %q", k, envMap[k], v)
		}
	}
	if !beendet {
		t.Errorf("Prozess nach fehlgeschlagenem Start nicht beendet")
	}
}

type fakeProzess struct {
	beenden func()
}

func (f *fakeProzess) Start() error { return nil }
func (f *fakeProzess) Wait() error  { return nil }
func (f *fakeProzess) Beenden() error {
	if f.beenden != nil {
		f.beenden()
	}
	return nil
}

func TestEmpfehlung(t *testing.T) {
	faelle := []struct {
		vram    int
		bekannt bool
		modell  string
		modus   string
	}{
		{16, true, "wingvox-nemotron-bolt:e4b", "ausgewogen"},
		{15, true, "wingvox-nemotron-bolt:e4b", "ausgewogen"},
		{24, true, "wingvox-nemotron-bolt:e4b", "ausgewogen"},
		{12, true, "wingvox-nemotron-bolt:e2b", "ausgewogen"},
		{8, true, "wingvox-nemotron-bolt:e2b", "ausgewogen"},
		{6, true, "wingvox-nemotron-bolt:e2b", "leise"},
		{0, false, "wingvox-nemotron-bolt:e2b", "ausgewogen"},
	}
	for _, f := range faelle {
		e := EmpfehlungFuer(f.vram, f.bekannt)
		if e.Modell.ID != f.modell || e.GrakaSchonen != f.modus {
			t.Errorf("Empfehlung(%d,%v)=%s/%s, erwartet %s/%s", f.vram, f.bekannt, e.Modell.ID, e.GrakaSchonen, f.modell, f.modus)
		}
	}
	for _, m := range Katalog {
		if m.Groesse == "14B" || !m.FuerGeschichte() && m.ID != Qwen4ID && !strings.Contains(strings.ToLower(m.ID+m.Quelle), "q4_k_m") {
			t.Errorf("Katalog enthaelt unerlaubtes Modell: %+v", m)
		}
		if !m.Veraltet && m.ID != Qwen4ID && !strings.HasPrefix(m.Quelle, "huggingface.co/") {
			t.Errorf("%s kommt nicht von Hugging Face: %q", m.ID, m.Quelle)
		}
	}
	// Stärker-Modell hat Warntext, Lizenz-Alternative ist MIT.
	for _, m := range Katalog {
		if m.Rolle == "staerker" && m.Warntext == "" {
			t.Errorf("Stärker-Modell ohne Warntext")
		}
		if m.Rolle == "lizenz" && m.Lizenz != "MIT" {
			t.Errorf("Lizenz-Alternative nicht MIT: %s", m.Lizenz)
		}
	}
}

func TestPullFortschrittUndEinrichten(t *testing.T) {
	var pullAufrufe int
	var letzterChat map[string]any
	var entladen bool
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			_, _ = w.Write([]byte(`{"models":[{"name":"qwen3.5:4b-q4_K_M"}]}`))
		case "/api/pull":
			pullAufrufe++
			fl, _ := w.(http.Flusher)
			for _, z := range []string{
				`{"status":"pulling manifest"}`,
				`{"status":"pulling abc","total":100,"completed":50}`,
				`{"status":"pulling abc","total":100,"completed":100}`,
				`{"status":"success"}`,
			} {
				fmt.Fprintln(w, z)
				if fl != nil {
					fl.Flush()
				}
			}
		case "/api/create":
			fmt.Fprintln(w, `{"status":"success"}`)
		case "/api/chat":
			_ = json.NewDecoder(r.Body).Decode(&letzterChat)
			_, _ = w.Write([]byte(`{"model":"qwen3.5:4b-q4_K_M","message":{"role":"assistant","content":"ok"},"done_reason":"stop"}`))
		case "/api/generate":
			var p map[string]any
			_ = json.NewDecoder(r.Body).Decode(&p)
			if v, ok := p["keep_alive"].(float64); ok && v == 0 {
				entladen = true
			}
			_, _ = w.Write([]byte(`{"done":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	inst := &Instanz{BasisURL: ts.URL, Starter: func(string, []string, []string) (Prozess, error) {
		t.Fatal("Starter darf bei laufendem Port nicht aufgerufen werden")
		return nil, nil
	}}
	gestartet, wieder, err := inst.StartetOderPrueft(context.Background())
	if err != nil || gestartet || !wieder {
		t.Fatalf("Wiederverwendung fehlgeschlagen: gestartet=%v wieder=%v err=%v", gestartet, wieder, err)
	}
	var phasen []string
	var prozente []float64
	err = inst.Pull(context.Background(), "qwen3.5:4b-q4_K_M", func(p Fortschritt) {
		phasen = append(phasen, p.Phase)
		if p.Prozent > 0 {
			prozente = append(prozente, p.Prozent)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(prozente) < 2 || prozente[0] != 50 || prozente[len(prozente)-1] != 100 {
		t.Fatalf("Pull-Fortschritt falsch: %v", prozente)
	}
	modelle, err := inst.Modelle(context.Background())
	if err != nil || !ModellVorhanden(modelle, "qwen3.5:4b-q4_K_M") {
		t.Fatalf("Modelle falsch: %v err=%v", modelle, err)
	}

	cfgPfad := filepath.Join(t.TempDir(), "config.json")
	cfg := config.Default()
	cfg.Anbieter = "gemini"
	if err := config.Save(cfgPfad, cfg); err != nil {
		t.Fatal(err)
	}
	pullAufrufe = 0
	var fortschritte []Fortschritt
	e := &Einrichter{Instanz: inst, SpielLaeuft: func() bool { return false }, GPU: func() (int, bool) { return 4, true }}
	neu, err := Einrichten(context.Background(), e, cfgPfad, StandardModell().ID, func(f Fortschritt) {
		fortschritte = append(fortschritte, f)
	})
	if err != nil {
		t.Fatal(err)
	}
	if neu.Anbieter != "ollama" || neu.Modell != StandardModell().ID || neu.BasisURL != BasisURL || neu.GrakaSchonen != "leise" {
		t.Fatalf("Config nicht gesetzt: %+v", neu)
	}
	if len(fortschritte) == 0 || fortschritte[0].Phase != "groesse" || !strings.Contains(fortschritte[0].Text, "ungefähr") {
		t.Fatalf("Groessenangabe vor Download fehlt: %+v", fortschritte)
	}
	if pullAufrufe != 1 {
		t.Fatalf("Pull-Aufrufe: %d", pullAufrufe)
	}
	opts, _ := letzterChat["options"].(map[string]any)
	if opts["num_ctx"].(float64) != NumCtxCPU || opts["temperature"].(float64) != 0 || opts["presence_penalty"].(float64) != 0 {
		t.Fatalf("Anfragewerte falsch: %v", opts)
	}
	if opts["num_gpu"].(float64) != 0 {
		t.Fatalf("leise: num_gpu nicht 0: %v", opts)
	}
	if opts["num_batch"].(float64) != provider.OllamaNumBatch {
		t.Fatalf("num_batch fehlt, Ollama laedt dann neu: %v", opts)
	}
	if letzterChat["think"] != false || letzterChat["keep_alive"] != "30m" {
		t.Fatalf("think/keep_alive falsch: %v", letzterChat)
	}
	if !entladen {
		t.Fatalf("Verbindungs-Test hat Modell nicht entladen")
	}
}

func TestSpielStartWaehrendDownloadBrichtAb(t *testing.T) {
	var spiel atomic.Bool
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			_, _ = w.Write([]byte(`{"models":[{"name":"qwen3.5:4b-q4_K_M"}]}`))
		case "/api/pull":
			fl, _ := w.(http.Flusher)
			fmt.Fprintln(w, `{"status":"pulling layer","total":100,"completed":10}`)
			if fl != nil {
				fl.Flush()
			}
			spiel.Store(true)
			<-r.Context().Done()
		case "/api/chat":
			t.Errorf("Chat-Test darf nach Spielstart nicht laufen")
			http.Error(w, "nein", 500)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	inst := &Instanz{BasisURL: ts.URL}
	e := &Einrichter{Instanz: inst, SpielLaeuft: func() bool { return spiel.Load() }}
	cfgPfad := filepath.Join(t.TempDir(), "config.json")
	_, err := Einrichten(context.Background(), e, cfgPfad, StandardModell().ID, nil)
	if err == nil || !strings.Contains(err.Error(), "Spiel gestartet") {
		t.Fatalf("Spielstart waehrend Download blockiert nicht: %v", err)
	}
	if _, statErr := os.Stat(cfgPfad); !os.IsNotExist(statErr) {
		t.Fatalf("Config darf nach abgebrochenem Download nicht geschrieben sein")
	}
}

func TestSpielBlockiertEinrichten(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("Bei laufendem Spiel darf kein Aufruf kommen: %s", r.URL.Path)
		http.Error(w, "nein", 500)
	}))
	defer ts.Close()
	inst := &Instanz{BasisURL: ts.URL}
	e := &Einrichter{Instanz: inst, SpielLaeuft: func() bool { return true }}
	cfgPfad := filepath.Join(t.TempDir(), "config.json")
	_, err := Einrichten(context.Background(), e, cfgPfad, StandardModell().ID, nil)
	if err == nil || !strings.Contains(err.Error(), "erst nach dem Spielen") {
		t.Fatalf("Spiel blockiert Download nicht: %v", err)
	}
}

// Ein Modell wird bei Hugging Face geladen und dann mit seiner Vorlage unter dem
// kurzen Namen angelegt. Alte Ollama-Versionen kennen
// die Vorlage nicht; dann braucht der Spieler einen klaren naechsten Schritt.
func TestHoleLegtFremdesModellAn(t *testing.T) {
	var geladen, angelegt map[string]any
	antwort := `{"status":"success"}`
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/pull":
			_ = json.NewDecoder(r.Body).Decode(&geladen)
			fmt.Fprintln(w, `{"status":"success"}`)
		case "/api/create":
			_ = json.NewDecoder(r.Body).Decode(&angelegt)
			fmt.Fprintln(w, antwort)
		}
	}))
	defer ts.Close()
	inst := &Instanz{BasisURL: ts.URL}
	m, ok := ModellNachID("wingvox-nemotron-bolt:e4b")
	if !ok {
		t.Fatal("Nemotron fehlt im Katalog")
	}
	if err := inst.Hole(context.Background(), m, nil); err != nil {
		t.Fatal(err)
	}
	if geladen["model"] != m.Quelle || angelegt["model"] != m.ID || angelegt["from"] != m.Quelle || angelegt["renderer"] != m.Vorlage {
		t.Fatalf("geladen %v, angelegt %v", geladen, angelegt)
	}
	antwort = `{"error":"unknown renderer"}`
	if err := inst.Hole(context.Background(), m, nil); err == nil || !strings.Contains(err.Error(), "zu alt") {
		t.Fatalf("Fehler ohne naechsten Schritt: %v", err)
	}
}

// Wer ein Modell schon hat, auch aus der Bibliothek von Ollama, laedt es nicht
// noch einmal. Ohne eigene Vorlage gilt die der Quelle.
func TestHoleLaedtNurWasFehlt(t *testing.T) {
	var aufrufe []string
	var angelegt map[string]any
	m, _ := ModellNachID("qwen3:4b-instruct-2507-q4_K_M") // ohne eigene Vorlage
	da := m.ID
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			fmt.Fprintf(w, `{"models":[{"name":%q}]}`, da)
			return
		}
		aufrufe = append(aufrufe, r.URL.Path)
		if r.URL.Path == "/api/create" {
			_ = json.NewDecoder(r.Body).Decode(&angelegt)
		}
		fmt.Fprintln(w, `{"status":"success"}`)
	}))
	defer ts.Close()
	inst := &Instanz{BasisURL: ts.URL}
	if err := inst.Hole(context.Background(), m, nil); err != nil || len(aufrufe) != 0 {
		t.Fatalf("Vorhandenes Modell neu geladen: %v %v", aufrufe, err)
	}
	da = "anderes:1b"
	if err := inst.Hole(context.Background(), m, nil); err != nil || len(aufrufe) != 2 {
		t.Fatalf("Fehlendes Modell nicht geladen: %v %v", aufrufe, err)
	}
	if _, ok := angelegt["renderer"]; ok {
		t.Fatalf("Leere Vorlage mitgeschickt: %v", angelegt)
	}
	aufrufe = nil
	alt, _ := ModellNachID("qwen3:8b-q4_K_M")
	if err := inst.Hole(context.Background(), alt, nil); err == nil || len(aufrufe) != 0 {
		t.Fatalf("Ueberholtes Modell geladen: %v %v", aufrufe, err)
	}
}

// Eine kurze Abweisung von Hugging Face bricht die Einrichtung nicht ab.
func TestHoleVersuchtEsNochEinmal(t *testing.T) {
	alt := pullPause
	pullPause = time.Millisecond
	defer func() { pullPause = alt }()
	var pulls, abweisungen int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/pull" {
			if pulls++; pulls <= abweisungen {
				fmt.Fprintln(w, `{"error":"429: "}`)
				return
			}
		}
		fmt.Fprintln(w, `{"status":"success"}`)
	}))
	defer ts.Close()
	inst := &Instanz{BasisURL: ts.URL}
	abweisungen = 2
	if err := inst.Hole(context.Background(), StandardModell(), nil); err != nil || pulls != 3 {
		t.Fatalf("nach %d Versuchen: %v", pulls, err)
	}
	pulls, abweisungen = 0, 99
	if err := inst.Hole(context.Background(), StandardModell(), nil); err == nil || pulls != pullVersuche {
		t.Fatalf("Dauerfehler: %d Versuche, %v", pulls, err)
	}
}
