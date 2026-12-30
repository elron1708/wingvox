package mitschnitt

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"galaxyspar/internal/protokoll"
)

// Was die KI bekommt und antwortet, steht im Wortlaut und in der urspruenglichen
// Reihenfolge da. Jede Anfrage wiederholt den ganzen Verlauf, deshalb steht jede
// Nachricht und jedes Werkzeug nur einmal als „ki-teil“ in der Datei. In der
// Anfrage steht an der Stelle nur noch „#“ und die Kennung des Teils.

type herkunft struct {
	begleiter, zweck string
	runde            int
}

type herkunftSchluessel struct{}

// MitHerkunft merkt sich, welcher Begleiter wofuer fragt.
func MitHerkunft(ctx context.Context, begleiter, zweck string, runde int) context.Context {
	return context.WithValue(ctx, herkunftSchluessel{}, herkunft{begleiter, zweck, runde})
}

var (
	reText = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)
	reBild = regexp.MustCompile(`^(?:data:image/[^,]*,)?[A-Za-z0-9+/=_-]{1000,}$`)
	// Diese Felder einer Anfrage sind lang und aendern sich kaum.
	inTeilen = map[string]bool{"messages": true, "input": true, "instructions": true, "tools": true, "contents": true, "system": true, "systemInstruction": true, "system_instruction": true, "format": true, "response_format": true}
)

// KIAnfrage haelt den Koerper einer Anfrage fest. geheim sind Zugangsdaten, die nie
// in der Datei stehen duerfen. Mit der Rueckgabe wird die Antwort eingetragen.
func KIAnfrage(ctx context.Context, ziel string, koerper []byte, geheim ...string) func(status int, antwort []byte, fehler error) {
	mu.Lock()
	defer mu.Unlock()
	if offen == nil {
		return func(int, []byte, error) {}
	}
	offen.nr++
	nr, beginn := offen.nr, time.Now()
	wer, _ := ctx.Value(herkunftSchluessel{}).(herkunft)
	kopf := func(art string) *bytes.Buffer {
		var b bytes.Buffer
		fmt.Fprintf(&b, `{"art":%s,"zeit":%s,"nr":%d`, alsText(art), alsText(jetzt()), nr)
		if wer.begleiter != "" {
			fmt.Fprintf(&b, `,"begleiter":%s,"zweck":%s,"runde":%d`, alsText(wer.begleiter), alsText(wer.zweck), wer.runde)
		}
		return &b
	}
	s := offen
	s.anhaengen(func() []byte {
		var out bytes.Buffer
		anfrage := s.zerlege(koerper, geheim, &out)
		b := kopf("ki-anfrage")
		fmt.Fprintf(b, `,"ziel":%s,"anfrage":%s}`+"\n", alsText(ohneZusatz(ziel)), anfrage)
		out.Write(b.Bytes())
		return out.Bytes()
	})
	return func(status int, antwort []byte, fehler error) {
		mu.Lock()
		defer mu.Unlock()
		if offen != s {
			return
		}
		s.anhaengen(func() []byte {
			b := kopf("ki-antwort")
			fmt.Fprintf(b, `,"ms":%d,"status":%d`, time.Since(beginn).Milliseconds(), status)
			if fehler != nil {
				fmt.Fprintf(b, `,"fehler":%s`, s.reinige(alsText(fehler.Error()), geheim))
			}
			if len(antwort) > 0 {
				fmt.Fprintf(b, `,"antwort":%s`, s.reinige(alsJSON(antwort), geheim))
			}
			b.WriteString("}\n")
			return b.Bytes()
		})
	}
}

// zerlege schreibt neue Teile nach teile und gibt die Anfrage mit Verweisen zurueck.
func (s *schreiber) zerlege(koerper []byte, geheim []string, teile *bytes.Buffer) string {
	lies := json.NewDecoder(bytes.NewReader(koerper))
	if t, err := lies.Token(); err != nil || t != json.Delim('{') {
		return s.reinige(alsJSON(koerper), geheim)
	}
	verweis := func(roh json.RawMessage) string {
		summe := sha256.Sum256(roh)
		id := hex.EncodeToString(summe[:8])
		if !s.teile[id] {
			s.teile[id] = true
			fmt.Fprintf(teile, `{"art":"ki-teil","id":"%s","inhalt":%s}`+"\n", id, s.reinige(alsJSON(roh), geheim))
		}
		return `"#` + id + `"`
	}
	var b strings.Builder
	b.WriteString("{")
	for lies.More() {
		t, err := lies.Token()
		name, ok := t.(string)
		var wert json.RawMessage
		if err != nil || !ok || lies.Decode(&wert) != nil {
			return s.reinige(alsJSON(koerper), geheim)
		}
		if b.Len() > 1 {
			b.WriteString(",")
		}
		b.WriteString(alsText(name) + ":")
		var liste []json.RawMessage
		switch {
		case !inTeilen[name]:
			b.WriteString(s.reinige(alsJSON(wert), geheim))
		case json.Unmarshal(wert, &liste) == nil && liste != nil:
			ids := make([]string, len(liste))
			for i, e := range liste {
				ids[i] = verweis(e)
			}
			b.WriteString("[" + strings.Join(ids, ",") + "]")
		default:
			b.WriteString(verweis(wert))
		}
	}
	b.WriteString("}")
	return b.String()
}

// reinige nimmt Zugangsdaten, Bilder und den Windows-Namen heraus und laesst sonst
// jedes Zeichen stehen.
func (s *schreiber) reinige(roh string, geheim []string) string {
	return reText.ReplaceAllStringFunc(roh, func(t string) string {
		var x string
		if json.Unmarshal([]byte(t), &x) != nil {
			return t
		}
		neu := x
		if reBild.MatchString(neu) {
			neu = fmt.Sprintf("(Bild oder Binärdaten, %d Zeichen)", len(neu))
		}
		for _, g := range geheim {
			if len(g) > 3 {
				neu = strings.ReplaceAll(neu, g, "[bewusst nicht protokolliert]")
			}
		}
		for _, p := range s.privat {
			neu = strings.ReplaceAll(neu, p, "~")
		}
		if neu = protokoll.Bereinige(neu); neu == x {
			return t
		}
		return alsText(neu)
	})
}

// alsJSON macht aus einer Antwort eine Zeile. Kein JSON wird zu einem Text.
func alsJSON(roh []byte) string {
	var b bytes.Buffer
	if json.Compact(&b, roh) != nil {
		return alsText(string(roh))
	}
	return b.String()
}

func alsText(t string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(t)
	return strings.TrimSpace(b.String())
}

// ohneZusatz laesst Anmeldung und Parameter weg, dort kann ein Schluessel stehen.
func ohneZusatz(ziel string) string {
	u, err := url.Parse(ziel)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host + u.Path
}
