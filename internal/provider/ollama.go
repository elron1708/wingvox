package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"galaxyspar/internal/mitschnitt"
)

// Feste Anfrage-Werte des Lokal-Modus (Ollama).
const (
	OllamaBasisURL    = "http://127.0.0.1:11435"
	OllamaNumCtx      = 8192
	OllamaNumCtxCPU   = 8192 // Regeln, alle Werkzeuge und Verlauf muessen hineinpassen
	OllamaNumPredict  = 600
	OllamaNumBatch    = 512 // Vorgabe 1024: Der Rechenpuffer auf der Karte ist damit nur halb so gross
	OllamaKeepAlive   = "30m"
	OllamaTemperatur  = 0.4 // Befehle sollen stimmen, der Ton kommt aus der Rolle
	OllamaPresencePen = 0.2 // hoeher straft Schiffsnamen und Werkzeugfelder ab
)

// OllamaClient spricht die EIGENE Ollama-Instanz auf 127.0.0.1:11435 ueber
// die native Chat-API (/api/chat) an. Er erzwingt die festen Anfrage-Werte,
// ein Semaphor (nur eine Anfrage gleichzeitig), native Werkzeug-Aufrufe (tools)
// und entlaedt das Modell am Sitzungsende (keep_alive 0).
type OllamaClient struct {
	gemeinsam int // Kontext eines Modells, das auch der Storyteller benutzt, 0: eigenes
	baseURL   string
	model     string
	leise     bool // true: num_gpu=0 (nur CPU, "Grafikkarte schonen: leise")
	hc        *http.Client

	sem            chan struct{} // Semaphor: Kapazitaet 1
	letzteBelegung time.Time
}

// Die Kontextgroesse ist waehlbar (Meldung 19 auf GitHub). 0 heisst automatisch.
var gewaehlterKontext atomic.Int64

// SetzeLokalenKontext gilt ab der naechsten Anfrage. Ollama laedt das Modell dann neu.
func SetzeLokalenKontext(n int) { gewaehlterKontext.Store(int64(n)) }

// LokalerKontext muss ueberall derselbe sein, sonst laedt Ollama staendig neu.
func LokalerKontext(leise bool) int {
	if n := int(gewaehlterKontext.Load()); n > 0 {
		return n
	}
	if leise {
		return OllamaNumCtxCPU
	}
	return OllamaNumCtx
}

// NewOllamaClient baut den Lokal-Client. Die Basis-URL wird intern auf den
// eigenen Port 11435 gesetzt, sofern nichts anderes (nur fuer Tests) uebergeben wird.
func NewOllamaClient(baseURL, model string, leise bool, hc *http.Client) *OllamaClient {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = OllamaBasisURL
	}
	if hc == nil {
		hc = &http.Client{Timeout: 300 * time.Second}
	}
	return &OllamaClient{
		baseURL: baseURL,
		model:   strings.TrimSpace(model),
		leise:   leise,
		hc:      hc,
		sem:     make(chan struct{}, 1),
	}
}

// NewGemeinsamerOllama spricht mit einem Ollama, dessen Modell sich die Crew mit
// dem Storyteller teilt. Der legt beim Start fest, wie das Modell geladen wird.
// Eigene Ladewerte liessen Ollama die 19 GB bei jedem Wechsel neu laden.
func NewGemeinsamerOllama(baseURL, model string, kontext int) *OllamaClient {
	c := NewOllamaClient(baseURL, model, false, nil)
	c.gemeinsam = kontext
	return c
}

func (c *OllamaClient) ActiveModel() string { return c.model }

// Models liefert die installierten Modelle ueber /api/tags der eigenen Instanz.
func (c *OllamaClient) Models() []ModelInfo {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/tags", nil)
	if err != nil {
		return nil
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	var antwort struct {
		Models []struct {
			Name  string `json:"name"`
			Model string `json:"model"`
		} `json:"models"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&antwort) != nil {
		return nil
	}
	out := make([]ModelInfo, 0, len(antwort.Models))
	for _, m := range antwort.Models {
		name := m.Name
		if name == "" {
			name = m.Model
		}
		if name != "" {
			out = append(out, ModelInfo{ID: name, Name: name, Free: true})
		}
	}
	return out
}

type ollamaMessage struct {
	Images    []string         `json:"images,omitempty"`
	Role      string           `json:"role"`
	Content   string           `json:"content"`
	ToolCalls []ollamaToolCall `json:"tool_calls,omitempty"`
	ToolName  string           `json:"tool_name,omitempty"`
}

type ollamaToolCall struct {
	Function struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"function"`
}

// Chat stellt eine Anfrage an die eigene Ollama-Instanz.
func (c *OllamaClient) Chat(ctx context.Context, req Request) (*Response, error) {
	return c.chat(ctx, req, ollamaGeduld)
}

// ollamaGeduld: Laenger wartet im Funk niemand auf eine Antwort.
var ollamaGeduld = 90 * time.Second

func (c *OllamaClient) stoerung(art, text string) error {
	return &APIError{Anbieter: "Lokale KI", Art: art, Nachricht: text}
}

func (c *OllamaClient) chat(ctx context.Context, req Request, geduld time.Duration) (*Response, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Nur eine Anfrage gleichzeitig (Semaphor).
	select {
	case c.sem <- struct{}{}:
		defer func() { <-c.sem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	mitPlan := gemmaArt(c.model) && len(req.Tools) > 0 && len(req.Format) == 0
	if mitPlan {
		req.System += planHinweis(req.Tools)
		req.Messages = planVerlauf(req.Messages)
		req.Format = planForm(req.Tools)
	}
	messages := make([]ollamaMessage, 0, len(req.Messages)+1)
	if strings.TrimSpace(req.System) != "" {
		messages = append(messages, ollamaMessage{Role: "system", Content: req.System})
	}
	for _, m := range req.Messages {
		om := ollamaMessage{Role: m.Role, Content: m.Content}
		if m.Image != "" {
			om.Images = []string{m.Image}
		}
		if m.Role == "tool" {
			om.ToolName = m.Name
		}
		for _, tc := range m.ToolCalls {
			var otc ollamaToolCall
			otc.Function.Name = tc.Name
			args := strings.TrimSpace(tc.Arguments)
			if args == "" {
				args = "{}"
			}
			// arguments muss ein JSON-Objekt sein.
			var probe map[string]any
			if json.Unmarshal([]byte(args), &probe) != nil {
				args = "{}"
			}
			otc.Function.Arguments = json.RawMessage(args)
			om.ToolCalls = append(om.ToolCalls, otc)
		}
		messages = append(messages, om)
	}

	numPredict := req.MaxTokens
	if numPredict <= 0 || numPredict > OllamaNumPredict {
		numPredict = OllamaNumPredict
	}
	numCtx := LokalerKontext(c.leise)
	options := map[string]any{
		"num_ctx":          numCtx,
		"num_predict":      numPredict,
		"temperature":      OllamaTemperatur,
		"presence_penalty": OllamaPresencePen,
		"top_p":            0.8,
		"top_k":            20,
	}
	if gemmaArt(c.model) {
		// Die Strafe fuer Wiederholungen kostet diese Modelle die Satzzeichen.
		options["presence_penalty"], options["top_p"], options["top_k"] = 0, 0.95, 64
	}
	OllamaLadewerte(c.model, options)
	if req.Eindeutig {
		options["temperature"] = 0
	}
	// Auch mit Grafikkarte: Passt nicht alles hinein, rechnet der Prozessor mit.
	options["num_thread"] = cpuKerneNebenDemSpiel(runtime.NumCPU())
	if c.leise {
		options["num_gpu"] = 0
	}
	if c.gemeinsam > 0 {
		numCtx = c.gemeinsam
		for _, k := range []string{"num_ctx", "num_batch", "num_thread", "use_mmap"} {
			delete(options, k)
		}
	}

	payload := map[string]any{
		"model":      c.model,
		"stream":     false,
		"think":      false,
		"keep_alive": OllamaKeepAlive,
		"messages":   messages,
		"options":    options,
	}
	if len(req.Format) > 0 {
		payload["format"] = req.Format
	}
	if len(req.Tools) > 0 && !mitPlan {
		tools := make([]map[string]any, 0, len(req.Tools))
		for _, t := range req.Tools {
			schema := schemaOderLeer(t.Schema)
			tools = append(tools, map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        t.Name,
					"description": t.Description,
					"parameters":  schema,
				},
			})
		}
		payload["tools"] = tools
	}

	daten, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	aussen := ctx
	ctx, cancel := context.WithTimeout(ctx, geduld)
	defer cancel()
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/chat", bytes.NewReader(daten))
	if err != nil {
		return nil, err
	}
	hreq.Header.Set("Content-Type", "application/json")
	notiere := mitschnitt.KIAnfrage(ctx, hreq.URL.String(), daten)
	resp, err := c.hc.Do(hreq)
	if err != nil {
		notiere(0, nil, err)
		return nil, c.lesefehler(aussen, ctx, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	notiere(resp.StatusCode, body, err)
	if err != nil {
		return nil, c.lesefehler(aussen, ctx, err)
	}
	if resp.StatusCode != http.StatusOK {
		art := "bad_request"
		if resp.StatusCode >= 500 {
			art = "server" // zum Beispiel zu wenig Speicher
		}
		return nil, c.stoerung(art, fmt.Sprintf("Ollama meldete HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body))))
	}
	var antwort struct {
		Model   string `json:"model"`
		Message struct {
			Role      string           `json:"role"`
			Content   string           `json:"content"`
			ToolCalls []ollamaToolCall `json:"tool_calls"`
		} `json:"message"`
		DoneReason    string `json:"done_reason"`
		PromptEvalCnt int    `json:"prompt_eval_count"`
		EvalCount     int    `json:"eval_count"`
		LoadDauer     int64  `json:"load_duration"`
		LeseDauer     int64  `json:"prompt_eval_duration"`
		SchreibDauer  int64  `json:"eval_duration"`
	}
	if err := json.Unmarshal(body, &antwort); err != nil {
		return nil, c.stoerung("parse", "Ollama lieferte keine gueltige Antwort: "+err.Error())
	}
	out := &Response{
		Text:         strings.TrimSpace(antwort.Message.Content),
		Model:        antwort.Model,
		FinishReason: antwort.DoneReason,
		Usage:        Usage{InputTokens: antwort.PromptEvalCnt, OutputTokens: antwort.EvalCount},
		Messung:      &Messung{KontextGrenze: numCtx, Laden: time.Duration(antwort.LoadDauer), Lesen: time.Duration(antwort.LeseDauer), Schreiben: time.Duration(antwort.SchreibDauer)},
	}
	// Die Semaphore schuetzt letzteBelegung mit.
	if time.Since(c.letzteBelegung) > belegungsTakt {
		c.letzteBelegung = time.Now()
		out.Messung.ModellBytes, out.Messung.GrafikBytes = c.belegung(aussen)
	}
	if out.Model == "" {
		out.Model = c.model
	}
	for idx, tc := range antwort.Message.ToolCalls {
		name := tc.Function.Name
		if name == "" {
			continue
		}
		args := strings.TrimSpace(string(tc.Function.Arguments))
		if args == "" || args == "null" {
			args = "{}"
		}
		out.ToolCalls = append(out.ToolCalls, ToolCall{
			ID:        fmt.Sprintf("ollama-%d", idx),
			Name:      name,
			Arguments: args,
		})
	}
	if mitPlan {
		if rufe := planRufe(out.Text); len(rufe) > 0 {
			out.ToolCalls, out.Text = rufe, ""
		}
	}
	// Kleine Modelle schreiben Aufrufe manchmal als Text statt als Aufruf.
	if len(out.ToolCalls) == 0 && len(req.Tools) > 0 {
		if rufe, rest := aufrufeAusText(out.Text, req.Tools); len(rufe) > 0 {
			out.ToolCalls, out.Text = rufe, rest
		}
	}
	// JSON-Schema-Zwang: Content kann das Werkzeug-Objekt {"tool":..,"arguments":..} sein.
	if len(out.ToolCalls) == 0 && len(req.Tools) > 0 && strings.HasPrefix(out.Text, "{") {
		var huelle struct {
			Tool      string          `json:"tool"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if json.Unmarshal([]byte(out.Text), &huelle) == nil && huelle.Tool != "" {
			args := strings.TrimSpace(string(huelle.Arguments))
			if args == "" || args == "null" {
				args = "{}"
			}
			out.ToolCalls = append(out.ToolCalls, ToolCall{
				ID:        "ollama-0",
				Name:      huelle.Tool,
				Arguments: args,
			})
			out.Text = ""
		} else if hatTool(req.Tools, "say") {
			if sayArgs, ok := extrahiereAbgeschnittenesSay(out.Text); ok {
				out.ToolCalls = append(out.ToolCalls, ToolCall{
					ID:        "ollama-0",
					Name:      "say",
					Arguments: sayArgs,
				})
				out.Text = ""
			}
		}
	}
	return out, nil
}

const belegungsTakt = 5 * time.Minute

// belegung fragt, wie viel vom Modell auf der Grafikkarte liegt.
func (c *OllamaClient) belegung(ctx context.Context) (gesamt, grafik int64) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/ps", nil)
	if err != nil {
		return 0, 0
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return 0, 0
	}
	defer resp.Body.Close()
	var ps struct {
		Models []struct {
			Name     string `json:"name"`
			Size     int64  `json:"size"`
			SizeVRAM int64  `json:"size_vram"`
		} `json:"models"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&ps) != nil {
		return 0, 0
	}
	for _, m := range ps.Models {
		if m.Name == c.model {
			return m.Size, m.SizeVRAM
		}
	}
	return 0, 0
}

func (c *OllamaClient) lesefehler(aussen, innen context.Context, err error) error {
	if aussen.Err() != nil {
		return aussen.Err()
	}
	if innen.Err() != nil {
		return c.stoerung("network", "Die KI auf diesem PC ist zu langsam. Öffne in Wingvox „KI“ und wähle „Mit OpenRouter anmelden“.")
	}
	return c.stoerung("network", "Ollama ist auf "+c.baseURL+" nicht erreichbar: "+err.Error())
}

// cpuKerneNebenDemSpiel laesst dem Spiel mindestens die Haelfte der Kerne.
// Ohne Begrenzung nimmt Ollama alle physischen Kerne, und das Spiel ruckelt.
func cpuKerneNebenDemSpiel(logisch int) int {
	n := logisch/2 - 2
	if n < 3 {
		n = 3
	}
	if n > logisch {
		n = logisch
	}
	return n
}

var reAufrufText = regexp.MustCompile("(?s)<tool_call>\\s*(\\{.*?\\})\\s*(?:</tool_call>|$)|```(?:json)?\\s*(\\{.*?\\})\\s*```")

// aufrufeAusText rettet Werkzeugaufrufe der Form {"name":..,"arguments":{..}},
// die im Antworttext statt im Aufruf-Feld stehen. Nur bekannte Werkzeuge zaehlen.
func aufrufeAusText(text string, tools []ToolDef) ([]ToolCall, string) {
	var out []ToolCall
	nimm := func(roh string) bool {
		var a struct {
			Name       string          `json:"name"`
			Arguments  json.RawMessage `json:"arguments"`
			Parameters json.RawMessage `json:"parameters"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(roh)), &a) != nil || !hatTool(tools, a.Name) {
			return false
		}
		args := a.Arguments
		if len(args) == 0 {
			args = a.Parameters
		}
		if len(args) == 0 || string(args) == "null" {
			args = json.RawMessage("{}")
		}
		out = append(out, ToolCall{ID: fmt.Sprintf("ollama-text-%d", len(out)), Name: a.Name, Arguments: string(args)})
		return true
	}
	if nimm(text) {
		return out, ""
	}
	rest := reAufrufText.ReplaceAllStringFunc(text, func(s string) string {
		m := reAufrufText.FindStringSubmatch(s)
		if nimm(m[1] + m[2]) {
			return ""
		}
		return s
	})
	return out, strings.TrimSpace(rest)
}

func hatTool(tools []ToolDef, name string) bool {
	for _, t := range tools {
		if strings.EqualFold(strings.TrimSpace(t.Name), name) {
			return true
		}
	}
	return false
}

// extrahiereAbgeschnittenesSay rettet eine Antwort, bei der Ollama wegen
// Token-Grenze nach {"arguments":{"text":"..."}} vor dem Feld "tool":"say"
// abgeschnitten hat. Nur vollstaendig geschlossene Strings werden uebernommen.
func extrahiereAbgeschnittenesSay(raw string) (string, bool) {
	idx := strings.Index(raw, `"arguments"`)
	if idx < 0 {
		return "", false
	}
	rest := raw[idx+len(`"arguments"`):]
	objStart := strings.IndexByte(rest, '{')
	if objStart < 0 {
		return "", false
	}
	rest = rest[objStart:]
	// Versuche zuerst das arguments-Objekt sauber zu dekodieren (falls nur der
	// aeussere Wrapper abgeschnitten wurde).
	var argsMap map[string]any
	if err := json.NewDecoder(strings.NewReader(rest)).Decode(&argsMap); err == nil {
		if txt, ok := argsMap["text"].(string); ok && strings.TrimSpace(txt) != "" {
			b, _ := json.Marshal(map[string]string{"text": strings.TrimSpace(txt)})
			return string(b), true
		}
	}
	return "", false
}

// Vorwaermen laesst das Modell den festen Anfang der Anfrage einlesen. Ollama
// behaelt ihn im Speicher; spaetere Anfragen muessen nur noch Neues lesen.
func (c *OllamaClient) Vorwaermen(ctx context.Context, req Request) error {
	req.MaxTokens = 1
	_, err := c.chat(ctx, req, 5*time.Minute) // enthaelt das Laden von der Festplatte
	return err
}

// Entlade ladt das Modell aktiv aus dem Speicher (keep_alive 0, Sitzungsende).
func (c *OllamaClient) Entlade(ctx context.Context) error {
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
	}
	payload, _ := json.Marshal(map[string]any{"model": c.model, "keep_alive": 0})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/generate", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Ollama Entladen meldete HTTP %d", resp.StatusCode)
	}
	return nil
}

var _ ChatModel = (*OllamaClient)(nil)

// gemmaArt erkennt Gemma und die daraus entstandenen Nemotron-Bolt-Modelle.
func gemmaArt(modell string) bool {
	m := strings.ToLower(modell)
	return strings.Contains(m, "gemma") || strings.Contains(m, "bolt")
}

// OllamaLadewerte ergaenzt, wie Ollama das Modell laedt. Jede Anfrage muss
// dieselben Werte tragen, sonst laedt Ollama das Modell neu.
func OllamaLadewerte(modell string, options map[string]any) {
	options["num_batch"] = OllamaNumBatch
	if gemmaArt(modell) {
		// Die Worttabellen dieser Modelle (rund 3,6 GB) liegen nie auf der Karte. Aus
		// der Datei gelesen, darf Windows sie bei knappem Arbeitsspeicher auslagern.
		options["use_mmap"] = true
	}
}
