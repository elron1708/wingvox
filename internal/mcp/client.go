package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"galaxyspar/internal/mitschnitt"
	"galaxyspar/internal/startuplog"
	"io"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"galaxyspar/internal/winproc"
)

// ClientName und ClientVersion werden beim initialize gemeldet.
const (
	ClientName    = "Wingvox"
	ClientVersion = "1.5.28"
	// DefaultProtocolVersion wird angeboten; der Server darf eine andere nennen.
	DefaultProtocolVersion = "2025-06-18"
)

// Config beschreibt, wie der MCP-Server gestartet wird.
type Config struct {
	Command string
	Args    []string
	Dir     string
	Env     map[string]string
	// OnNotification wird bei Server-Benachrichtigungen aufgerufen (im Lese-Thread).
	OnNotification func(method string, params json.RawMessage)
}

var leitungen atomic.Int64

// Client ist eine laufende stdio-Verbindung zu einem MCP-Server.
type Client struct {
	cfg    Config
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser

	writeMu sync.Mutex
	mu      sync.Mutex
	pending map[int64]chan rpcAntwort
	nextID  atomic.Int64
	leitung int64 // laufende Nummer fuer den Mitschnitt

	done      chan struct{}
	doneOnce  sync.Once
	doneErr   error
	waitDone  chan struct{}
	waitErr   error
	closeOnce sync.Once

	stderr *ringBuffer
}

type rpcAntwort struct {
	Result json.RawMessage
	Error  *RPCError
}

type rpcEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

type rpcAnfrage struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

// Start startet den Server-Prozess und die Lese-Schleife. initialize wird
// nicht automatisch aufgerufen; dafuer gibt es Initialize().
func Start(ctx context.Context, cfg Config) (*Client, error) {
	if strings.TrimSpace(cfg.Command) == "" {
		return nil, errors.New("Startbefehl für den Spiel-Server ist leer")
	}
	cmd := exec.Command(cfg.Command, cfg.Args...)
	winproc.Hide(cmd)
	if cfg.Dir != "" {
		cmd.Dir = cfg.Dir
	}
	// Bestehende Umgebung uebernehmen, aber eigene Schluessel sauber ersetzen
	// (keine doppelten Eintraege; unter Windows sind Namen case-unabhaengig).
	// Durch die sortierte Reihenfolge bleibt auch bei Schluesseln, die sich nur
	// in der Gross-/Kleinschreibung unterscheiden, das Ergebnis eindeutig.
	extra := make(map[string]string, len(cfg.Env))
	extraName := make(map[string]string, len(cfg.Env))
	for _, k := range sortiert(cfg.Env) {
		lk := strings.ToLower(k)
		extra[lk] = cfg.Env[k]
		extraName[lk] = k
	}
	for _, e := range os.Environ() {
		name := e
		if i := strings.IndexByte(e, '='); i >= 0 {
			name = e[:i]
		}
		if _, ersetzt := extra[strings.ToLower(name)]; ersetzt {
			continue
		}
		cmd.Env = append(cmd.Env, e)
	}
	for _, lk := range sortiert(extraName) {
		orig := extraName[lk]
		cmd.Env = append(cmd.Env, orig+"="+extra[lk])
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("Eingabe zum Spiel-Server: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("Ausgabe des Spiel-Servers: %w", err)
	}
	c := &Client{
		leitung:  leitungen.Add(1),
		cfg:      cfg,
		cmd:      cmd,
		stdin:    stdin,
		stdout:   stdout,
		pending:  make(map[int64]chan rpcAntwort),
		done:     make(chan struct{}),
		waitDone: make(chan struct{}),
		stderr:   newRingBuffer(8 * 1024),
	}
	cmd.Stderr = c.stderr
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, fmt.Errorf("Spiel-Server konnte nicht gestartet werden (%s): %w", cfg.Command, err)
	}
	go func() {
		defer startuplog.Recover("mcp-client-1", false)
		c.waitErr = cmd.Wait()
		close(c.waitDone)
	}()
	go c.readLoop()
	return c, nil
}

// Initialize fuehrt den MCP-Handshake aus: initialize + notifications/initialized.
func (c *Client) Initialize(ctx context.Context) (*InitializeResult, error) {
	params := map[string]any{
		"protocolVersion": DefaultProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo": map[string]any{
			"name":    ClientName,
			"version": ClientVersion,
		},
	}
	raw, err := c.request(ctx, "initialize", params)
	if err != nil {
		return nil, fmt.Errorf("MCP-Handshake (initialize) fehlgeschlagen: %w%s", err, c.stderrHinweis())
	}
	res := &InitializeResult{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, res); err != nil {
			return nil, fmt.Errorf("Antwort auf initialize nicht lesbar: %w", err)
		}
	}
	if err := c.notify(ctx, "notifications/initialized", map[string]any{}); err != nil {
		return nil, fmt.Errorf("MCP-Handshake (initialized) fehlgeschlagen: %w", err)
	}
	return res, nil
}

// ListTools holt alle Werkzeuge per tools/list. Unterstuetzt Pagination.
func (c *Client) ListTools(ctx context.Context) ([]Tool, error) {
	var alle []Tool
	cursor := ""
	for seite := 0; seite < 20; seite++ {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		raw, err := c.request(ctx, "tools/list", params)
		if err != nil {
			return nil, err
		}
		var antwort struct {
			Tools      []Tool `json:"tools"`
			NextCursor string `json:"nextCursor"`
		}
		if err := json.Unmarshal(raw, &antwort); err != nil {
			return nil, fmt.Errorf("Werkzeugliste nicht lesbar: %w", err)
		}
		alle = append(alle, antwort.Tools...)
		if antwort.NextCursor == "" || antwort.NextCursor == cursor {
			break
		}
		cursor = antwort.NextCursor
	}
	return alle, nil
}

// CallTool ruft ein Werkzeug per tools/call auf. arguments darf nil sein.
func (c *Client) CallTool(ctx context.Context, name string, arguments map[string]any) (*ToolResult, error) {
	if arguments == nil {
		arguments = map[string]any{}
	}
	raw, err := c.request(ctx, "tools/call", map[string]any{
		"name":      name,
		"arguments": arguments,
	})
	if err != nil {
		return nil, err
	}
	return ParseToolResult(raw)
}

// Notify sendet eine Benachrichtigung ohne Antwort (z. B. notifications/initialized).
func (c *Client) Notify(method string, params any) error {
	return c.notify(context.Background(), method, params)
}
func (c *Client) notify(ctx context.Context, method string, params any) error {
	n := rpcAnfrage{JSONRPC: "2.0", Method: method, Params: params}
	if params == nil {
		n = rpcAnfrage{JSONRPC: "2.0", Method: method}
	}
	data, err := json.Marshal(n)
	if err != nil {
		return err
	}
	return c.send(ctx, data)
}

// Done liefert einen Kanal, der sich schliesst, wenn die Verbindung endet.
func (c *Client) Done() <-chan struct{} { return c.done }

// Err liefert den Grund fuer das Ende der Verbindung (nil, solange sie laeuft).
func (c *Client) Err() error {
	select {
	case <-c.done:
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.doneErr != nil {
			return c.doneErr
		}
		return errors.New("Verbindung zum Spiel-Server beendet")
	default:
		return nil
	}
}

// Stderr liefert die zuletzt vom Server geschriebenen Fehlertexte (gekuerzt).
func (c *Client) Stderr() string { return c.stderr.String() }

func (c *Client) stderrHinweis() string {
	s := strings.TrimSpace(c.Stderr())
	if s == "" {
		return ""
	}
	if len(s) > 300 {
		s = s[len(s)-300:]
	}
	return " | Server-Ausgabe: " + s
}

func (c *Client) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	beginn := time.Now()
	antwort, err := c.frage(ctx, method, params)
	mitschnitt.Spiel(c.leitung, method, params, antwort, err, time.Since(beginn))
	return antwort, err
}

func (c *Client) frage(ctx context.Context, method string, params any) (json.RawMessage, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	id := c.nextID.Add(1)
	ch := make(chan rpcAntwort, 1)
	c.mu.Lock()
	select {
	case <-c.done:
		c.mu.Unlock()
		return nil, c.connectionError()
	default:
	}
	c.pending[id] = ch
	c.mu.Unlock()
	entfernen := func() {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
	}
	data, err := json.Marshal(rpcAnfrage{JSONRPC: "2.0", ID: id, Method: method, Params: params})
	if err != nil {
		entfernen()
		return nil, err
	}
	if err := c.send(ctx, data); err != nil {
		entfernen()
		return nil, fmt.Errorf("Senden an Spiel-Server fehlgeschlagen: %w%s", err, c.stderrHinweis())
	}
	select {
	case <-ctx.Done():
		entfernen()
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("Zeitüberschreitung bei %s: %w", method, ctx.Err())
		}
		return nil, fmt.Errorf("Abgebrochen bei %s: %w", method, ctx.Err())
	case antwort, ok := <-ch:
		if !ok {
			return nil, c.connectionError()
		}
		if antwort.Error != nil {
			return nil, antwort.Error
		}
		return antwort.Result, nil
	case <-c.done:
		entfernen()
		return nil, c.connectionError()
	}
}

func (c *Client) connectionError() error {
	err := c.Err()
	if err == nil {
		err = errors.New("Verbindung zum Spiel-Server beendet")
	}
	return fmt.Errorf("%w%s", err, c.stderrHinweis())
}

func (c *Client) send(ctx context.Context, data []byte) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- c.writeMessage(data) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		if c.cmd != nil && c.cmd.Process != nil {
			_ = c.cmd.Process.Kill()
		}
		return ctx.Err()
	}
}
func (c *Client) writeMessage(data []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	select {
	case <-c.done:
		return errors.New("Verbindung zum Spiel-Server ist beendet")
	default:
	}
	if _, err := c.stdin.Write(append(data, '\n')); err != nil {
		return err
	}
	return nil
}

// liesZeileBegrenzt liest eine Zeile bis '\n', ohne bei fehlendem
// Zeilenende unbegrenzt Speicher zu belegen.
func sortiert(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func liesZeileBegrenzt(br *bufio.Reader, max int) ([]byte, error) {
	var buf []byte
	for {
		teil, err := br.ReadSlice('\n')
		if len(buf)+len(teil) > max {
			return buf, errors.New("Zeile des Spiel-Servers ist zu lang")
		}
		buf = append(buf, teil...)
		if err == bufio.ErrBufferFull {
			continue
		}
		return bytes.TrimRight(buf, "\r\n"), err
	}
}

func (c *Client) readLoop() {
	defer func() {
		if r := recover(); r != nil {
			c.shutdown(fmt.Errorf("interner Fehler beim Lesen: %v", r))
		}
	}()
	br := bufio.NewReaderSize(c.stdout, 64*1024)
	for {
		zeile, err := liesZeileBegrenzt(br, 4*1024*1024)
		if len(zeile) > 0 {
			trimmed := bytes.TrimSpace(zeile)
			if len(trimmed) > 0 {
				if bytes.HasPrefix(bytes.ToLower(trimmed), []byte("content-length:")) {
					if berr := c.readContentLengthBody(br, trimmed); berr != nil {
						c.shutdown(berr)
						return
					}
				} else if trimmed[0] == '{' || trimmed[0] == '[' {
					c.handleMessage(trimmed)
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				c.shutdown(errors.New("Spiel-Server hat die Verbindung geschlossen"))
			} else {
				c.shutdown(err)
			}
			return
		}
	}
}

// readContentLengthBody ist ein toleranter Zusatz fuer Server, die statt
// zeilenweisem JSON das Content-Length-Format (wie LSP) verwenden.
func (c *Client) readContentLengthBody(br *bufio.Reader, ersteZeile []byte) error {
	length := -1
	zeile := string(ersteZeile)
	for {
		lower := strings.ToLower(strings.TrimSpace(zeile))
		if strings.HasPrefix(lower, "content-length:") {
			roh := strings.TrimSpace(strings.TrimPrefix(lower, "content-length:"))
			if roh != "" && strings.TrimLeft(roh, "0123456789") == "" {
				if n, err := strconv.Atoi(roh); err == nil {
					length = n
				}
			}
		}
		naechste, err := liesZeileBegrenzt(br, 64*1024)
		if err != nil {
			return err
		}
		if strings.TrimSpace(string(naechste)) == "" {
			break
		}
		zeile = string(naechste)
	}
	if length < 0 {
		return errors.New("Content-Length fehlt")
	}
	if length > 32*1024*1024 {
		return errors.New("Content-Length ist zu gross")
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(br, body); err != nil {
		return err
	}
	c.handleMessage(bytes.TrimSpace(body))
	return nil
}

func (c *Client) handleMessage(data []byte) {
	var env rpcEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return // unlesbare Zeile tolerant uebergehen
	}
	hatID := len(env.ID) > 0 && string(env.ID) != "null"
	// Antwort auf eine eigene Anfrage?
	if env.Method == "" && hatID {
		var id int64
		if err := json.Unmarshal(env.ID, &id); err != nil {
			return
		}
		c.mu.Lock()
		ch, ok := c.pending[id]
		if ok {
			delete(c.pending, id)
		}
		c.mu.Unlock()
		if ok {
			select {
			case ch <- rpcAntwort{Result: env.Result, Error: env.Error}:
			default:
			}
		}
		return
	}
	// Anfrage des Servers: nur ping wird beantwortet, alles andere abgelehnt.
	if env.Method != "" && hatID {
		var antwort []byte
		if env.Method == "ping" {
			antwort, _ = json.Marshal(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(env.ID), "result": map[string]any{}})
		} else {
			antwort, _ = json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      json.RawMessage(env.ID),
				"error":   map[string]any{"code": -32601, "message": "Methode nicht unterstützt: " + env.Method},
			})
		}
		_ = c.writeMessage(antwort)
		return
	}
	// Benachrichtigung des Servers.
	mitschnitt.Nachricht(c.leitung, env.Method, env.Params)
	if env.Method != "" && c.cfg.OnNotification != nil {
		func() {
			defer func() { _ = recover() }()
			c.cfg.OnNotification(env.Method, env.Params)
		}()
	}
}

func (c *Client) shutdown(err error) {
	c.doneOnce.Do(func() {
		c.mu.Lock()
		c.doneErr = err
		offen := c.pending
		c.pending = make(map[int64]chan rpcAntwort)
		c.mu.Unlock()
		for _, ch := range offen {
			close(ch)
		}
		close(c.done)
	})
}

// Close beendet die Verbindung und den Server-Prozess sauber. Mehrfaches
// oder gleichzeitiges Schliessen ist unschaedlich.
func (c *Client) Close() error {
	c.closeOnce.Do(func() {
		select {
		case <-c.done:
		default:
			_ = c.stdin.Close()
		}
		select {
		case <-c.done:
		case <-time.After(2 * time.Second):
			if c.cmd != nil && c.cmd.Process != nil {
				_ = c.cmd.Process.Kill()
			}
		}
		select {
		case <-c.waitDone:
		case <-time.After(2 * time.Second):
			if c.cmd != nil && c.cmd.Process != nil {
				_ = c.cmd.Process.Kill()
			}
		}
		_ = c.stdin.Close()
		_ = c.stdout.Close()
		c.shutdown(errors.New("Verbindung geschlossen"))
		// Falls der Prozess trotz Kill noch nicht beendet ist, nicht ewig auf
		// den Wait-Goroutine-Abschluss warten; die Pipes sind bereits zu.
		select {
		case <-c.waitDone:
		case <-time.After(500 * time.Millisecond):
		}
	})
	return nil
}

// waitErr wird vom Wait-Goroutine geschrieben, bevor waitDone schliesst.
// (Feld liegt hier, damit Client uebersichtlich bleibt.)

// ringBuffer merkt sich die letzten n Bytes (fuer Server-Fehlerausgaben).
type ringBuffer struct {
	mu   sync.Mutex
	max  int
	data []byte
}

func newRingBuffer(max int) *ringBuffer { return &ringBuffer{max: max} }

func (r *ringBuffer) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.data = append(r.data, p...)
	if len(r.data) > r.max {
		r.data = r.data[len(r.data)-r.max:]
	}
	return len(p), nil
}

func (r *ringBuffer) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return string(r.data)
}
