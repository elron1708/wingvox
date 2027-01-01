// Package anschluss verbindet Wingvox mit dem Spiel, wenn auf dem PC kein
// Node.js liegt. Die Erweiterung des Spiels (seit 1.1.3) ist ein kleines
// Node-Skript; hier steht derselbe Weg in Go. Gesprochen wird nur ueber
// Dateien: in/<id>.json ist eine Frage an das Spiel, out/<id>.json die Antwort.
// Die Werkzeuge und ihre Texte kommen aus der tools.json des Spiels.
package anschluss

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Schalter startet die eigene Programmdatei als Anschluss, dahinter steht der
// Ordner mit der tools.json.
const Schalter = "--spiel-anschluss"

// WerkzeugDatei liegt in der Erweiterung des Spiels neben dem Skript.
const WerkzeugDatei = "tools.json"

const protokollVersion = 1

type felder = map[string]json.RawMessage

type sitz struct{ name, token string }

type server struct {
	dir       string
	werkzeuge json.RawMessage
	anleitung string
	bekannt   map[string]bool

	schreiben sync.Mutex
	out       io.Writer

	mu       sync.Mutex
	client   string
	sitze    map[string]sitz   // Name klein geschrieben
	beendet  map[string]felder // warum jemand gehen musste
	laufende map[string]context.CancelFunc
}

// Ordner ist der Briefkasten des Spiels.
func Ordner() (string, error) {
	if d := strings.TrimSpace(os.Getenv("GU_PILOT_DIR")); d != "" {
		return filepath.Abs(d)
	}
	heim, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(heim, "Saved Games", "Galaxy Unwritten", "AiPilot"), nil
}

// Laufe bedient eine MCP-Verbindung, bis die Eingabe endet, und gibt dann alle
// Sitze zurueck.
func Laufe(werkzeugOrdner string, in io.Reader, out io.Writer) error {
	roh, err := os.ReadFile(filepath.Join(werkzeugOrdner, WerkzeugDatei))
	if err != nil {
		return err
	}
	var doc struct {
		Instructions string          `json:"instructions"`
		Tools        json.RawMessage `json:"tools"`
	}
	if err := json.Unmarshal(ohneBOM(roh), &doc); err != nil {
		return fmt.Errorf("%s: %w", WerkzeugDatei, err)
	}
	var namen []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(doc.Tools, &namen); err != nil {
		return fmt.Errorf("%s: %w", WerkzeugDatei, err)
	}
	dir, err := Ordner()
	if err != nil {
		return err
	}
	s := &server{dir: dir, werkzeuge: doc.Tools, anleitung: doc.Instructions, bekannt: map[string]bool{}, out: out,
		client: "AI", sitze: map[string]sitz{}, beendet: map[string]felder{}, laufende: map[string]context.CancelFunc{}}
	for _, n := range namen {
		s.bekannt[n.Name] = true
	}
	ctx, ende := context.WithCancel(context.Background())
	defer ende()
	go s.lebenszeichen(ctx)

	var alle sync.WaitGroup
	br := bufio.NewReader(in)
	for {
		zeile, lerr := br.ReadBytes('\n')
		if zeile = bytes.TrimSpace(zeile); len(zeile) > 0 {
			alle.Add(1)
			s.nachricht(ctx, zeile, alle.Done)
		}
		if lerr != nil {
			break
		}
	}
	ende()
	alle.Wait()
	for _, p := range s.alleSitze() {
		s.frage(context.Background(), "release", felder{}, time.Second, p.token)
	}
	return nil
}

// lebenszeichen sagt dem Spiel alle 30 Sekunden, dass noch jemand da ist.
func (s *server) lebenszeichen(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			for _, p := range s.alleSitze() {
				r := s.frage(ctx, "heartbeat", felder{}, 10*time.Second, p.token)
				s.merkeEntlassung(p, r)
			}
		}
	}
}

func (s *server) alleSitze() []sitz {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []sitz
	for _, p := range s.sitze {
		out = append(out, p)
	}
	return out
}

func (s *server) nachricht(ctx context.Context, zeile []byte, fertig func()) {
	var m struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if json.Unmarshal(zeile, &m) != nil {
		s.sende(map[string]any{"id": nil, "error": map[string]any{"code": -32700, "message": "Parse error"}})
		fertig()
		return
	}
	if m.Method == "tools/call" {
		ctx, stopp := context.WithCancel(ctx)
		kennung := string(m.ID)
		s.mu.Lock()
		s.laufende[kennung] = stopp
		s.mu.Unlock()
		go func() {
			defer fertig()
			defer func() {
				stopp()
				s.mu.Lock()
				delete(s.laufende, kennung)
				s.mu.Unlock()
			}()
			var p struct {
				Name      string `json:"name"`
				Arguments felder `json:"arguments"`
			}
			_ = json.Unmarshal(m.Params, &p)
			if p.Arguments == nil {
				p.Arguments = felder{}
			}
			r := absage("Unknown tool: " + p.Name)
			if s.bekannt[p.Name] {
				r = s.werkzeug(ctx, p.Name, p.Arguments)
			}
			s.sende(map[string]any{"id": m.ID, "result": map[string]any{
				"content": []any{map[string]any{"type": "text", "text": alsText(r)}}, "isError": !wahr(r["ok"])}})
		}()
		return
	}
	defer fertig()
	switch m.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
			ClientInfo      struct {
				Name string `json:"name"`
			} `json:"clientInfo"`
		}
		_ = json.Unmarshal(m.Params, &p)
		if p.ClientInfo.Name != "" {
			s.mu.Lock()
			s.client = p.ClientInfo.Name
			s.mu.Unlock()
		}
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = "2025-06-18"
		}
		s.sende(map[string]any{"id": m.ID, "result": map[string]any{
			"protocolVersion": p.ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": "wingvox-anschluss", "version": "1"},
			"instructions":    s.anleitung,
		}})
	case "ping":
		s.sende(map[string]any{"id": m.ID, "result": map[string]any{}})
	case "tools/list":
		s.sende(map[string]any{"id": m.ID, "result": map[string]any{"tools": s.werkzeuge}})
	case "notifications/cancelled":
		var p struct {
			RequestID json.RawMessage `json:"requestId"`
		}
		_ = json.Unmarshal(m.Params, &p)
		s.mu.Lock()
		stopp := s.laufende[string(p.RequestID)]
		s.mu.Unlock()
		if stopp != nil {
			stopp()
		}
	default:
		if len(m.ID) > 0 {
			s.sende(map[string]any{"id": m.ID, "error": map[string]any{"code": -32601, "message": "Method not found: " + m.Method}})
		}
	}
}

func (s *server) sende(m map[string]any) {
	m["jsonrpc"] = "2.0"
	s.schreiben.Lock()
	defer s.schreiben.Unlock()
	_, _ = io.WriteString(s.out, alsText(m)+"\n")
}

// werkzeug uebersetzt einen Werkzeugaufruf in Fragen an das Spiel.
func (s *server) werkzeug(ctx context.Context, name string, a felder) felder {
	const normal = 20 * time.Second
	delete(a, "token")
	wer := strings.TrimSpace(text(a["pilot"]))
	switch name {
	case "pilots":
		return s.frage(ctx, "pilots", felder{}, normal, "")
	case "take_pilot":
		return s.nimmPlatz(ctx, wer, a)
	}
	delete(a, "pilot")

	p, warum := s.sitzVon(wer)
	sekunden := min(max(zahl(a["seconds"], 30), 0), 55)
	if warum != nil {
		if name != "wait" || wer != "" || len(s.alleSitze()) > 0 || !wahr(warum["ohne_sitz"]) {
			delete(warum, "ohne_sitz")
			return warum
		}
		return s.warteAufPlatz(ctx, sekunden)
	}

	var r felder
	switch name {
	case "release_pilot":
		if r = s.frage(ctx, "release", felder{}, normal, p.token); wahr(r["ok"]) {
			s.vergiss(p.token)
		}
		return r
	case "handbook":
		r = s.frage(ctx, "help", a, normal, p.token)
	case "act":
		r = s.handle(ctx, a, p.token)
	case "wait":
		if wahr(a["continuous"]) {
			r = s.warteLange(ctx, p.token)
		} else {
			r = s.warte(ctx, sekunden, p.token)
		}
	default:
		r = s.frage(ctx, name, a, normal, p.token)
	}
	if wahr(r["released"]) {
		s.vergiss(p.token)
	}
	s.merkeUmbenennung(p, r)
	return r
}

func (s *server) nimmPlatz(ctx context.Context, wer string, a felder) felder {
	s.mu.Lock()
	schon, da := s.sitze[strings.ToLower(wer)]
	client := s.client
	s.mu.Unlock()
	if da && wer != "" {
		r := s.frage(ctx, "heartbeat", felder{}, 20*time.Second, schon.token)
		if wahr(r["ok"]) {
			return absage("You are " + wer + " already: go on with wait")
		}
		if !wahr(r["released"]) {
			return r
		}
		s.vergiss(schon.token)
	}
	a["client"], a["pid"] = alsRoh(client), alsRoh(os.Getpid())
	r := s.frage(ctx, "take", a, 20*time.Second, "")
	token := text(r["token"])
	delete(r, "token")
	if wahr(r["ok"]) && token != "" {
		als := text(r["pilot"])
		if als == "" {
			als = wer
		}
		s.mu.Lock()
		delete(s.beendet, strings.ToLower(als))
		s.sitze[strings.ToLower(als)] = sitz{als, token}
		s.mu.Unlock()
	}
	return r
}

// sitzVon findet den Platz zum Namen. Ohne Namen gilt der einzige.
func (s *server) sitzVon(wer string) (sitz, felder) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := strings.ToLower(wer)
	if wer != "" {
		if p, ok := s.sitze[k]; ok {
			return p, nil
		}
	} else if len(s.sitze) == 1 {
		for _, p := range s.sitze {
			return p, nil
		}
	} else if len(s.sitze) > 1 {
		return sitz{}, absage("Say who you are with pilot")
	} else {
		for k = range s.beendet {
			break
		}
	}
	if grund, ok := s.beendet[k]; ok {
		delete(s.beendet, k)
		return sitz{}, grund
	}
	r := absage("Take a pilot first: pilots, then take_pilot")
	r["ohne_sitz"] = alsRoh(true)
	return sitz{}, r
}

// warteAufPlatz haelt, bis ein Sitz frei wird oder die Zeit um ist.
func (s *server) warteAufPlatz(ctx context.Context, sekunden float64) felder {
	bis := time.Now().Add(dauer(sekunden))
	for {
		r := s.frage(ctx, "pilots", felder{}, 20*time.Second, "")
		if !wahr(r["ok"]) {
			return r
		}
		var piloten []struct {
			Frei bool `json:"free_to_take"`
		}
		_ = json.Unmarshal(r["pilots"], &piloten)
		frei := false
		for _, p := range piloten {
			frei = frei || p.Frei
		}
		if frei || !time.Now().Before(bis) || !schlafe(ctx, time.Second) {
			r["free_seat"] = alsRoh(frei)
			r["next"] = alsRoh("No seat is free: wait again")
			if frei {
				r["next"] = alsRoh("Take the seat that is free_to_take")
			}
			return r
		}
	}
}

func (s *server) warte(ctx context.Context, sekunden float64, token string) felder {
	return s.frage(ctx, "wait", felder{"seconds": alsRoh(sekunden)}, dauer(sekunden+15), token)
}

// warteLange horcht, bis etwas passiert. Erst wenn das Spiel etwas hat, werden
// die Neuigkeiten abgeholt, damit bei einem Abbruch keine verloren geht.
func (s *server) warteLange(ctx context.Context, token string) felder {
	for ctx.Err() == nil {
		r := s.frage(ctx, "wait", felder{"seconds": alsRoh(50), "signal_only": alsRoh(true)}, 65*time.Second, token)
		if !wahr(r["ok"]) || r["pending"] == nil {
			return r
		}
		if wahr(r["pending"]) {
			if ctx.Err() != nil {
				break
			}
			return s.frage(context.WithoutCancel(ctx), "wait", felder{"seconds": alsRoh(0)}, 15*time.Second, token)
		}
	}
	return absage("Wait cancelled")
}

// handle fuehrt Aktionen des Storytellers aus und wartet auf Wunsch danach.
func (s *server) handle(ctx context.Context, a felder, token string) felder {
	if len(alsText(a)) > 60000 {
		return absage("Too much at once: at most 24 actions and 60,000 letters. Send it in parts")
	}
	danach := min(max(zahl(a["then_wait"], 0), 0), 55)
	delete(a, "then_wait")
	r := s.frage(ctx, "act", a, 20*time.Second, token)
	if danach > 0 && wahr(r["ok"]) {
		r["then"] = alsRoh(s.warte(ctx, danach, token))
	}
	return r
}

func (s *server) vergiss(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	maps.DeleteFunc(s.sitze, func(_ string, p sitz) bool { return p.token == token })
}

func (s *server) merkeEntlassung(p sitz, r felder) {
	if !wahr(r["released"]) {
		return
	}
	s.vergiss(p.token)
	s.mu.Lock()
	s.beendet[strings.ToLower(p.name)] = r
	s.mu.Unlock()
}

func (s *server) merkeUmbenennung(p sitz, r felder) {
	var ereignisse []struct {
		Event string `json:"event"`
		Name  string `json:"your_name"`
	}
	if json.Unmarshal(r["events"], &ereignisse) != nil {
		return
	}
	for _, e := range ereignisse {
		if e.Event == "renamed" && e.Name != "" {
			s.vergiss(p.token)
			s.mu.Lock()
			s.sitze[strings.ToLower(e.Name)] = sitz{e.Name, p.token}
			s.mu.Unlock()
		}
	}
}

// keinSpiel sagt, warum gerade kein Spiel zuhoert. Leer heisst: eines ist da.
func (s *server) keinSpiel() string {
	const so = " The player loads a game in Galaxy Unwritten and clicks Invite an AI on the menu's AI page."
	roh, err := os.ReadFile(filepath.Join(s.dir, "ready.json"))
	var da struct {
		Protocol int `json:"protocol"`
		PID      int `json:"pid"`
	}
	if err != nil || json.Unmarshal(ohneBOM(roh), &da) != nil {
		return "No game on this computer wants an AI now." + so
	}
	if da.Protocol != protokollVersion {
		return "The game and Wingvox are of different versions: update both."
	}
	if !laeuft(da.PID) {
		return "No game is open now: it has closed, or is still starting." + so
	}
	return ""
}

// frage legt dem Spiel eine Frage hin und wartet auf die Antwort.
func (s *server) frage(ctx context.Context, befehl string, a felder, frist time.Duration, token string) felder {
	if warum := s.keinSpiel(); warum != "" {
		return absage(warum)
	}
	a = maps.Clone(a)
	if token != "" {
		a["token"] = alsRoh(token)
	}
	var zufall [4]byte
	_, _ = rand.Read(zufall[:])
	id := fmt.Sprintf("%x-%s", time.Now().UnixMilli(), hex.EncodeToString(zufall[:]))
	frage := filepath.Join(s.dir, "in", id+".json")
	antwort := filepath.Join(s.dir, "out", id+".json")
	// Erst daneben schreiben, dann umbenennen: Das Spiel liest nie eine halbe Datei.
	err := os.WriteFile(frage+".tmp", []byte(alsText(map[string]any{"id": id, "command": befehl, "args": a})), 0o600)
	if err == nil {
		err = os.Rename(frage+".tmp", frage)
	}
	if err != nil {
		_ = os.Remove(frage + ".tmp")
		return absage(err.Error())
	}
	start, nachgesehen, genommen := time.Now(), time.Now(), false
	for {
		if !genommen {
			_, err := os.Stat(frage)
			genommen = errors.Is(err, os.ErrNotExist)
		}
		if roh, err := os.ReadFile(antwort); err == nil {
			_ = os.Remove(antwort)
			var r felder
			if json.Unmarshal(ohneBOM(roh), &r) != nil || r == nil {
				return absage("The game's answer cannot be read")
			}
			return r
		}
		// Was das Spiel schon genommen hat, darf laenger dauern.
		um := time.Since(start)
		if um >= frist && (!genommen || um >= frist+40*time.Second) {
			break
		}
		if time.Since(nachgesehen) >= 10*time.Second {
			nachgesehen = time.Now()
			if s.keinSpiel() != "" {
				break
			}
		}
		if !schlafe(ctx, 50*time.Millisecond) {
			break
		}
	}
	zurueck := os.Remove(frage) == nil // ungelesen zurueckgenommen, wird also nie ausgefuehrt
	if warum := s.keinSpiel(); warum != "" {
		return absage(warum)
	}
	if ctx.Err() != nil {
		return absage("Cancelled")
	}
	if (befehl == "order" || befehl == "act") && !zurueck {
		return absage("The game took it but did not answer in time: it may have been carried out. Look first (state, options), and give it again only if it was not")
	}
	return absage("The game did not answer in time (is it loading or standing still?). Try again.")
}

func schlafe(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func absage(warum string) felder {
	return felder{"ok": alsRoh(false), "error": alsRoh(warum)}
}

func dauer(sekunden float64) time.Duration { return time.Duration(sekunden * float64(time.Second)) }

func ohneBOM(b []byte) []byte { return bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")) }

func alsText(v any) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(v)
	return strings.TrimSpace(b.String())
}

func alsRoh(v any) json.RawMessage { return json.RawMessage(alsText(v)) }

func wahr(r json.RawMessage) bool {
	var b bool
	return json.Unmarshal(r, &b) == nil && b
}

func text(r json.RawMessage) string {
	var t string
	_ = json.Unmarshal(r, &t)
	return t
}

func zahl(r json.RawMessage, sonst float64) float64 {
	var z float64
	if json.Unmarshal(r, &z) != nil {
		return sonst
	}
	return z
}
