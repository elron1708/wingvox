package anschluss

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// spiel spielt die Gegenseite: Es liest in/ und antwortet in out/.
type spiel struct {
	dir string
	mu  sync.Mutex
	log []string
	neu bool // es gibt Neuigkeiten
}

func (s *spiel) laufe(stopp <-chan struct{}) {
	for {
		select {
		case <-stopp:
			return
		case <-time.After(5 * time.Millisecond):
		}
		dateien, _ := filepath.Glob(filepath.Join(s.dir, "in", "*.json"))
		for _, d := range dateien {
			roh, err := os.ReadFile(d)
			if err != nil {
				continue
			}
			_ = os.Remove(d)
			var q struct {
				ID, Command string
				Args        map[string]any
			}
			_ = json.Unmarshal(roh, &q)
			s.mu.Lock()
			neu := s.neu
			token, _ := q.Args["token"].(string)
			s.log = append(s.log, strings.TrimSpace(q.Command+" "+token))
			s.mu.Unlock()
			r := `{"ok":true}`
			switch q.Command {
			case "take":
				r = `{"ok":true,"pilot":"Nova","token":"t1","orders":[]}`
			case "say":
				r = "\xef\xbb\xbf" + `{"ok":true,"gesagt":"<` + q.Args["text"].(string) + `>"}`
			case "wait":
				if q.Args["signal_only"] == true {
					r = `{"ok":true,"pending":false}`
					if neu {
						r = `{"ok":true,"pending":true}`
					}
				} else {
					r = `{"ok":true,"events":[{"event":"renamed","your_name":"Lyra"}]}`
				}
			case "order":
				r = `{"ok":false,"error":"Nein"}`
			case "state":
				r = `{"ok":true,"released":true}`
			}
			ziel := filepath.Join(s.dir, "out", q.ID+".json")
			_ = os.WriteFile(ziel+".tmp", []byte(r), 0o600)
			_ = os.Rename(ziel+".tmp", ziel)
		}
	}
}

func (s *spiel) gefragt() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.log, ",")
}

type leitung struct {
	t    *testing.T
	in   io.WriteCloser
	out  *bufio.Reader
	nr   int
	ende chan error
}

func starte(t *testing.T, mitSpiel bool) (*spiel, *leitung) {
	t.Helper()
	dir, werkzeuge := t.TempDir(), t.TempDir()
	for _, d := range []string{"in", "out"} {
		_ = os.MkdirAll(filepath.Join(dir, d), 0o755)
	}
	t.Setenv("GU_PILOT_DIR", dir)
	_ = os.WriteFile(filepath.Join(werkzeuge, WerkzeugDatei), []byte(`{"instructions":"Hallo","tools":[{"name":"pilots"},{"name":"take_pilot"},{"name":"say"},{"name":"wait"},{"name":"order"},{"name":"state"},{"name":"release_pilot"}]}`), 0o600)
	s := &spiel{dir: dir}
	if mitSpiel {
		roh, _ := json.Marshal(map[string]any{"protocol": 1, "pid": os.Getpid()})
		_ = os.WriteFile(filepath.Join(dir, "ready.json"), roh, 0o600)
		stopp := make(chan struct{})
		t.Cleanup(func() { close(stopp) })
		go s.laufe(stopp)
	}
	r1, w1 := io.Pipe()
	r2, w2 := io.Pipe()
	l := &leitung{t: t, in: w1, out: bufio.NewReader(r2), ende: make(chan error, 1)}
	go func() { l.ende <- Laufe(werkzeuge, r1, w2) }()
	return s, l
}

func (l *leitung) frage(methode, params string) string {
	l.t.Helper()
	l.nr++
	_, _ = io.WriteString(l.in, `{"jsonrpc":"2.0","id":`+string(alsRoh(l.nr))+`,"method":"`+methode+`","params":`+params+"}\n")
	zeile, err := l.out.ReadString('\n')
	if err != nil {
		l.t.Fatal(err)
	}
	return zeile
}

func (l *leitung) ruf(name, args string) string {
	l.t.Helper()
	var m struct {
		Result struct {
			Content []struct{ Text string }
		}
	}
	z := l.frage("tools/call", `{"name":"`+name+`","arguments":`+args+`}`)
	if json.Unmarshal([]byte(z), &m) != nil || len(m.Result.Content) != 1 {
		l.t.Fatalf("Antwort: %s", z)
	}
	return m.Result.Content[0].Text
}

func TestAnschlussSprichtMitDemSpiel(t *testing.T) {
	s, l := starte(t, true)
	if z := l.frage("initialize", `{"protocolVersion":"2025-06-18","clientInfo":{"name":"Wingvox"}}`); !strings.Contains(z, `"instructions":"Hallo"`) {
		t.Fatal(z)
	}
	if z := l.frage("tools/list", `{}`); !strings.Contains(z, `"take_pilot"`) {
		t.Fatal(z)
	}
	if r := l.ruf("say", `{"text":"zu früh"}`); !strings.Contains(r, "Take a pilot first") || strings.Contains(r, "ohne_sitz") {
		t.Fatal(r)
	}
	if r := l.ruf("take_pilot", `{"pilot":"Nova"}`); !strings.Contains(r, `"ok":true`) || strings.Contains(r, "t1") {
		t.Fatalf("Der Schlüssel zum Sitz gehört nicht nach außen: %s", r)
	}
	if r := l.ruf("say", `{"text":"Grüße","pilot":"nova"}`); r != `{"gesagt":"<Grüße>","ok":true}` {
		t.Fatal(r)
	}
	if r := l.ruf("order", `{"order":"dock"}`); !strings.Contains(r, "Nein") {
		t.Fatal(r)
	}
	s.mu.Lock()
	s.neu = true
	s.mu.Unlock()
	if r := l.ruf("wait", `{"continuous":true}`); !strings.Contains(r, "renamed") {
		t.Fatal(r)
	}
	if r := l.ruf("say", `{"text":"x","pilot":"Lyra"}`); !strings.Contains(r, `"ok":true`) {
		t.Fatalf("Nach dem Umbenennen gilt der neue Name: %s", r)
	}
	_ = l.in.Close()
	if err := <-l.ende; err != nil {
		t.Fatal(err)
	}
	if g := s.gefragt(); g != "take,say t1,order t1,wait t1,wait t1,say t1,release t1" {
		t.Fatalf("Fragen ans Spiel: %s", g)
	}
}

func TestAnschlussEndetSofortTrotzLangemWarten(t *testing.T) {
	_, l := starte(t, true)
	l.ruf("take_pilot", `{"pilot":"Nova"}`)
	_, _ = io.WriteString(l.in, `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"wait","arguments":{"continuous":true}}}`+"\n")
	time.Sleep(50 * time.Millisecond)
	_ = l.in.Close()
	go func() { _, _ = io.Copy(io.Discard, l.out) }()
	select {
	case <-l.ende:
	case <-time.After(1500 * time.Millisecond):
		t.Fatal("Der Sitz muss frei sein, bevor Wingvox den Prozess nach 2 Sekunden beendet.")
	}
}

func TestAnschlussNachEntlassungUndOhneSpiel(t *testing.T) {
	_, l := starte(t, true)
	l.ruf("take_pilot", `{"pilot":"Nova"}`)
	l.ruf("state", `{}`)
	if r := l.ruf("say", `{"text":"x"}`); !strings.Contains(r, "Take a pilot first") {
		t.Fatal(r)
	}
	_, l = starte(t, false)
	if r := l.ruf("pilots", `{}`); !strings.Contains(r, "No game on this computer wants an AI now.") {
		t.Fatal(r)
	}
}
