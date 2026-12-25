// Package mitschnitt schreibt in Testversionen alles mit, was zwischen Spiel und
// Wingvox hin und her geht, damit sich die Begleiter am echten Spiel verbessern
// lassen. Die Datei bleibt auf dem PC, verschickt wird nichts. In
// veroeffentlichten Versionen ist der Mitschnitt aus (siehe BUILD.md).
package mitschnitt

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"galaxyspar/internal/protokoll"
)

const (
	// DateiName liegt neben config.json.
	DateiName = "spielmitschnitt.txt"
	// maxGroesse haelt die Datei klein genug zum Verschicken. Voll wird sie zu
	// spielmitschnitt.alt.txt, die vorige faellt weg.
	maxGroesse = 20 << 20
)

type schreiber struct {
	pfad    string
	datei   *os.File
	groesse int64
	letzte  map[string]string // Aufruf -> letzte Antwort
	privat  []string          // Pfade, in denen der Windows-Name steht
}

var (
	mu    sync.Mutex
	offen *schreiber

	reGeheim = regexp.MustCompile(`(?i)(?:api[_-]?key|authorization|schl(?:ue|ü)ssel|token|secret|passwor[dt])$`)
)

// Beginne oeffnet die Datei. Vorher und nach Ende tut das Paket nichts.
func Beginne(pfad, version string) error {
	mu.Lock()
	defer mu.Unlock()
	s := &schreiber{pfad: pfad, letzte: map[string]string{}}
	if heim, err := os.UserHomeDir(); err == nil && len(heim) > 3 {
		s.privat = []string{heim, strings.ReplaceAll(heim, `\`, `/`)}
	}
	if err := s.oeffne(); err != nil {
		return err
	}
	offen = s
	s.schreibe(map[string]any{"art": "start", "version": version, "hinweis": "Mitschnitt zwischen Spiel und Wingvox. Bleibt auf diesem PC, Zugangsdaten sind entfernt."})
	return nil
}

// Ende schliesst die Datei.
func Ende() {
	mu.Lock()
	defer mu.Unlock()
	if offen != nil {
		_ = offen.datei.Close()
		offen = nil
	}
}

// Pfad ist die laufende Datei oder "", wenn nicht mitgeschrieben wird.
func Pfad() string {
	mu.Lock()
	defer mu.Unlock()
	if offen == nil {
		return ""
	}
	return offen.pfad
}

// Spiel haelt eine Anfrage an das Spiel und dessen Antwort unveraendert fest.
func Spiel(leitung int64, methode string, gesendet any, antwort json.RawMessage, fehler error, dauer time.Duration) {
	mu.Lock()
	defer mu.Unlock()
	if offen == nil {
		return
	}
	g, _ := json.Marshal(gesendet)
	z := map[string]any{"art": "spiel", "leitung": leitung, "was": methode, "ms": dauer.Milliseconds(), "gesendet": json.RawMessage(g)}
	if fehler != nil {
		z["fehler"] = fehler.Error()
	} else {
		// Dieselbe Antwort noch einmal waere nur Ballast. Vor dem Verbinden fragt
		// Wingvox alle paar Sekunden nach, das faellt ganz weg.
		k := methode + string(g)
		if offen.letzte[k] == string(antwort) {
			if methode != "tools/call" || strings.Contains(string(g), `"name":"pilots"`) {
				return
			}
			z["antwort"] = "(wie beim letzten Mal)"
		} else {
			if len(offen.letzte) > 200 {
				offen.letzte = map[string]string{}
			}
			offen.letzte[k] = string(antwort)
			z["antwort"] = antwort
		}
	}
	offen.schreibe(z)
}

// Nachricht haelt fest, was das Spiel von sich aus meldet.
func Nachricht(leitung int64, methode string, inhalt json.RawMessage) {
	Notiz("spiel-meldung", map[string]any{"leitung": leitung, "was": methode, "inhalt": inhalt})
}

// Notiz schreibt eine eigene Zeile, zum Beispiel die Antwort der KI.
func Notiz(art string, felder map[string]any) {
	mu.Lock()
	defer mu.Unlock()
	if offen == nil {
		return
	}
	z := map[string]any{}
	for k, v := range felder {
		z[k] = v
	}
	z["art"] = art
	offen.schreibe(z)
}

func (s *schreiber) oeffne() error {
	f, err := os.OpenFile(s.pfad, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	s.datei, s.groesse = f, 0
	if st, err := f.Stat(); err == nil {
		s.groesse = st.Size()
	}
	return nil
}

func (s *schreiber) schreibe(z map[string]any) {
	z["zeit"] = time.Now().Format("2006-01-02 15:04:05.000")
	roh, err := json.Marshal(z)
	if err != nil {
		return
	}
	var frei any
	lies := json.NewDecoder(bytes.NewReader(roh))
	lies.UseNumber() // lange Kennungen nicht runden
	if lies.Decode(&frei) != nil {
		return
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if enc.Encode(s.saeubere(frei)) != nil {
		return
	}
	if s.groesse > 0 && s.groesse+int64(b.Len()) > maxGroesse {
		alt := strings.TrimSuffix(s.pfad, ".txt") + ".alt.txt"
		_ = s.datei.Close()
		_ = os.Remove(alt)
		_ = os.Rename(s.pfad, alt)
		if s.oeffne() != nil {
			offen = nil
			return
		}
		s.letzte = map[string]string{} // die neue Datei soll fuer sich lesbar sein
	}
	n, _ := s.datei.Write(b.Bytes())
	s.groesse += int64(n)
}

// saeubere entfernt Zugangsdaten, Bilder und den Windows-Namen. JSON, das als
// Text verpackt ist, wird dabei ausgepackt.
func (s *schreiber) saeubere(v any) any {
	switch x := v.(type) {
	case map[string]any:
		if d, ok := x["data"].(string); ok && x["type"] == "image" {
			x["data"] = fmt.Sprintf("(Bild, %d Zeichen)", len(d))
		}
		for k, e := range x {
			if t, ok := e.(string); ok && t != "" && reGeheim.MatchString(k) {
				x[k] = "[bewusst nicht protokolliert]"
				continue
			}
			x[k] = s.saeubere(e)
		}
		return x
	case []any:
		for i := range x {
			x[i] = s.saeubere(x[i])
		}
		return x
	case string:
		if t := strings.TrimSpace(x); strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[") {
			var innen any
			lies := json.NewDecoder(strings.NewReader(t))
			lies.UseNumber()
			if lies.Decode(&innen) == nil && !lies.More() {
				return s.saeubere(innen)
			}
		}
		for _, p := range s.privat {
			x = strings.ReplaceAll(x, p, "~")
		}
		return protokoll.Bereinige(x)
	}
	return v
}
