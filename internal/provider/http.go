package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"galaxyspar/internal/mitschnitt"
)

// Standardwerte fuer Temperatur und maximale Antwortlaenge.
const (
	maxFehlerText   = 400
	maxAntwortBytes = 8 << 20 // 8 MB Schutz gegen riesige Antworten
)

// StandardTemperatur ist die niedrige Voreinstellung fuer Modell-Antworten.
const StandardTemperatur = 0.2

// StandardMaxTokens ist die maximale Antwortlaenge, wo der Anbieter es erlaubt.
const StandardMaxTokens = 800

// Nachdenken zaehlt zur Antwortlaenge und braucht Zeit.
const (
	denkMaxTokens = 16000
	chatZeitlimit = 180 * time.Second
)

// denkPlatz: Bei Groq und Cerebras zaehlt schon die erlaubte Antwortlaenge gegen
// das knappe Kontingent pro Minute.
func denkPlatz(presetID string, tokens int) int {
	switch presetID {
	case "groq", "cerebras":
		return max(tokens, 3000)
	case qwen4Dienst:
		return 3000 // mehr liesse der Kontext nicht uebrig
	}
	return max(tokens, denkMaxTokens)
}

// APIError ist ein uebersetzter Fehler eines Anbieters. Er enthaelt nie den
// API-Schluessel oder die volle Anfrage.
type APIError struct {
	Anbieter   string
	Status     int
	Art        string // "rate_limit", "auth", "balance", "model", "bad_request", "server", "network", "parse"
	Grund      string // genauer Grund, wenn die Oberflaeche dafuer einen eigenen Text hat
	Nachricht  string
	RetryAfter time.Duration
}

// defaultHTTPClient ist der gemeinsame HTTP-Client mit Zeitlimit.
func defaultHTTPClient() *http.Client {
	return &http.Client{Timeout: chatZeitlimit}
}

// AsAPIError holt einen uebersetzten Anbieter-Fehler aus einer Fehlerkette.
func AsAPIError(err error) (*APIError, bool) {
	var ae *APIError
	if errors.As(err, &ae) {
		return ae, true
	}
	return nil, false
}

func (e *APIError) Error() string {
	if e.Anbieter == "" {
		e.Anbieter = "Anbieter"
	}
	var b strings.Builder
	b.WriteString(e.Anbieter)
	if e.Status > 0 {
		fmt.Fprintf(&b, " meldet einen Fehler (HTTP %d)", e.Status)
	} else {
		b.WriteString(" meldet einen Fehler")
	}
	if e.Nachricht != "" {
		b.WriteString(": ")
		b.WriteString(e.Nachricht)
	}
	return b.String()
}

// classifyStatus ordnet einen HTTP-Status grob zu.
func classifyStatus(status int) string {
	switch {
	case status == http.StatusTooManyRequests:
		return "rate_limit"
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return "auth"
	case status == http.StatusPaymentRequired:
		return "balance"
	case status == http.StatusNotFound:
		return "model"
	case status == http.StatusBadRequest || status == http.StatusUnprocessableEntity:
		return "bad_request"
	case status >= 500:
		return "server"
	default:
		return "bad_request"
	}
}

// parseRetryAfter liest Retry-After (Sekunden) oder retry-after-ms.
func parseRetryAfter(h http.Header) time.Duration {
	if h == nil {
		return 0
	}
	if ms := strings.TrimSpace(h.Get("retry-after-ms")); ms != "" {
		if v, err := strconv.ParseFloat(ms, 64); err == nil && v > 0 {
			return time.Duration(v * float64(time.Millisecond))
		}
	}
	ra := strings.TrimSpace(h.Get("Retry-After"))
	if ra == "" {
		return 0
	}
	if v, err := strconv.ParseFloat(ra, 64); err == nil && v > 0 {
		return time.Duration(v * float64(time.Second))
	}
	if t, err := http.ParseTime(ra); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

// extractErrorMessage holt eine lesbare Fehlermeldung aus typischen JSON-Formen.
func extractErrorMessage(body []byte) string {
	txt := strings.TrimSpace(string(body))
	if txt == "" {
		return ""
	}
	var roh map[string]json.RawMessage
	if json.Unmarshal(body, &roh) == nil {
		// {"error": {"message": "...", "type": "..."}} oder {"error": "text"}
		if e, ok := roh["error"]; ok {
			var obj struct {
				Message string `json:"message"`
				Type    string `json:"type"`
				Code    any    `json:"code"`
			}
			if json.Unmarshal(e, &obj) == nil && obj.Message != "" {
				return kurz(textSaeubern(obj.Message), maxFehlerText)
			}
			var s string
			if json.Unmarshal(e, &s) == nil && s != "" {
				return kurz(textSaeubern(s), maxFehlerText)
			}
		}
		if m, ok := roh["message"]; ok {
			var s string
			if json.Unmarshal(m, &s) == nil && s != "" {
				return kurz(textSaeubern(s), maxFehlerText)
			}
		}
		if d, ok := roh["detail"]; ok {
			var s string
			if json.Unmarshal(d, &s) == nil && s != "" {
				return kurz(textSaeubern(s), maxFehlerText)
			}
		}
	}
	return kurz(textSaeubern(txt), maxFehlerText)
}

// doJSON schickt eine JSON-Anfrage und liefert Status, Header und Body zurueck.
// Netzwerkfehler werden als APIError mit Art "network" geliefert.
func doJSON(ctx context.Context, hc *http.Client, methode, url string, headers map[string]string, payload any, anbieter string) (int, http.Header, []byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if hc == nil {
		hc = &http.Client{Timeout: 90 * time.Second}
	}
	var leser io.Reader
	notiere := func(int, []byte, error) {}
	if payload != nil {
		daten, err := json.Marshal(payload)
		if err != nil {
			return 0, nil, nil, &APIError{Anbieter: anbieter, Art: "bad_request", Nachricht: "Anfrage konnte nicht vorbereitet werden."}
		}
		leser = bytes.NewReader(daten)
		if istChat(url) { // nie die Anmeldung, dort kommt der Schluessel zurueck
			geheim := make([]string, 0, len(headers))
			for k, v := range headers {
				if reGeheimerKopf.MatchString(k) {
					geheim = append(geheim, strings.TrimSpace(strings.TrimPrefix(v, "Bearer ")))
				}
			}
			notiere = mitschnitt.KIAnfrage(ctx, url, daten, geheim...)
		}
	}
	req, err := http.NewRequestWithContext(ctx, methode, url, leser)
	if err != nil {
		return 0, nil, nil, &APIError{Anbieter: anbieter, Art: "bad_request", Nachricht: "Adresse des Anbieters ist ungueltig."}
	}
	req.Header.Set("User-Agent", "Wingvox (+https://github.com/elron1708/wingvox)")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	resp, err := hc.Do(req)
	if err != nil {
		notiere(0, nil, err)
		if ctx.Err() != nil {
			return 0, nil, nil, err
		}
		// Keine URL und keine Header ausgeben (dort koennte ein Schluessel stehen).
		grund := "Verbindung fehlgeschlagen"
		var ne interface{ Timeout() bool }
		if errors.As(err, &ne) && ne.Timeout() {
			return 0, nil, nil, stummerDienst(anbieter)
		}
		return 0, nil, nil, &APIError{Anbieter: anbieter, Art: "network", Nachricht: grund + " – bitte Internetverbindung und Basis-Adresse pruefen."}
	}
	defer resp.Body.Close()
	grenze := int64(maxAntwortBytes)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Fehlertexte werden ohnehin auf eine kurze Zeile gekuerzt; riesige
		// Fehlerkoerper muessen nicht erst komplett in den Speicher.
		grenze = 64 << 10
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, grenze))
	notiere(resp.StatusCode, body, err)
	if err != nil {
		if ctx.Err() != nil {
			return 0, nil, nil, ctx.Err()
		}
		return resp.StatusCode, resp.Header, nil, &APIError{Anbieter: anbieter, Art: "network", Nachricht: "Antwort konnte nicht gelesen werden."}
	}
	return resp.StatusCode, resp.Header, body, nil
}

var reGeheimerKopf = regexp.MustCompile(`(?i)auth|key|token`)

func istChat(ziel string) bool {
	return strings.HasSuffix(ziel, "/chat/completions")
}

// stummerDienst: Die Anfrage ging hinaus, aber es kam keine Antwort. Das zaehlt
// als Stoerung beim Dienst, damit die Reserve einspringt.
func stummerDienst(anbieter string) *APIError {
	return &APIError{Anbieter: anbieter, Art: "server", Nachricht: "Zeitueberschreitung, der Dienst antwortet nicht."}
}

// fehlerAusAntwort baut aus einer Nicht-2xx-Antwort einen APIError.
func fehlerAusAntwort(anbieter string, status int, header http.Header, body []byte) *APIError {
	art := classifyStatus(status)
	nachricht := extractErrorMessage(body)
	if nachricht == "" {
		nachricht = http.StatusText(status)
	}
	if status == http.StatusBadRequest || status == http.StatusUnprocessableEntity {
		// Viele Anbieter melden ein falsches Modell mit HTTP 400/404.
		niedrig := strings.ToLower(nachricht)
		if strings.Contains(niedrig, "model") &&
			(strings.Contains(niedrig, "not found") || strings.Contains(niedrig, "does not exist") ||
				strings.Contains(niedrig, "not exist") || strings.Contains(niedrig, "unknown") ||
				strings.Contains(niedrig, "invalid") || strings.Contains(niedrig, "unsupported") ||
				strings.Contains(niedrig, "no endpoints") || strings.Contains(niedrig, "not available")) {
			art = "model"
		}
	}
	return &APIError{
		Anbieter:   anbieter,
		Status:     status,
		Art:        art,
		Nachricht:  nachricht,
		RetryAfter: parseRetryAfter(header),
	}
}

// hatTemperatur entscheidet, ob fuer das Modell ein temperature-Feld sicher ist.
// Viele neuere Reasoning-/Claude-5-Modelle lehnen temperature ab oder ignorieren es.
func hatTemperatur(presetID, modell string) bool {
	m := strings.ToLower(strings.TrimSpace(modell))
	// Modellpraefix "openai/", "anthropic/" usw. abschneiden (OpenRouter, HF).
	if i := strings.LastIndex(m, "/"); i >= 0 {
		m = m[i+1:]
	}
	ohne := func(prefixe ...string) bool {
		for _, p := range prefixe {
			if strings.HasPrefix(m, p) {
				return true
			}
		}
		return false
	}
	// Modelle, die kein temperature erlauben (Stand der Anbieter-Dokumentation).
	if ohne("o1", "o3", "o4", "claude-haiku-5", "claude-sonnet-5", "claude-opus-5",
		"claude-mythos", "claude-fable", "kimi-k3", "amazon-ergo",
		"gpt-5", "gpt-6") {
		return false
	}
	return true
}

// schemaOderLeer liefert ein gueltiges JSON-Objekt als Parameterschema.
func schemaOderLeer(schema json.RawMessage) json.RawMessage {
	if len(bytes.TrimSpace(schema)) == 0 {
		return json.RawMessage(`{"type":"object","properties":{}}`)
	}
	var probe map[string]any
	if json.Unmarshal(schema, &probe) != nil {
		return json.RawMessage(`{"type":"object","properties":{}}`)
	}
	return schema
}

// Redact entfernt einen Schluessel aus einem Text (zusaetzliche Sicherung).
func Redact(text, secret string) string {
	if secret == "" {
		return text
	}
	return strings.ReplaceAll(text, secret, "***")
}

// textSaeubern macht Steuerzeichen unschaedlich und kuerzt Leerraum.
func textSaeubern(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\n' || r == '\t':
			b.WriteRune(' ')
		case r < 0x20:
			// ueberspringen
		default:
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// kurz kuerzt Text auf hoechstens n Zeichen (nach Zeichen, nicht Bytes).
func kurz(s string, n int) string {
	if n <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + " …"
}
