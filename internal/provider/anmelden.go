package provider

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// Anmeldung ist die Ein-Klick-Anmeldung bei OpenRouter (OAuth mit PKCE):
// Der Nutzer bestaetigt im Browser, Wingvox bekommt den Schluessel direkt.
// Quelle: https://openrouter.ai/docs/guides/overview/auth/oauth
type Anmeldung struct {
	geheim, state string
}

func zufall() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// NeueAnmeldung bereitet eine Anmeldung vor.
func NeueAnmeldung() (*Anmeldung, error) {
	g, err := zufall()
	if err != nil {
		return nil, err
	}
	s, err := zufall()
	if err != nil {
		return nil, err
	}
	return &Anmeldung{geheim: g, state: s}, nil
}

// URL ist die Seite, die im Browser geoeffnet wird.
func (a *Anmeldung) URL(rueckruf string) string {
	h := sha256.Sum256([]byte(a.geheim))
	q := url.Values{
		"callback_url":          {rueckruf},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(h[:])},
		"code_challenge_method": {"S256"},
		"key_label":             {"Wingvox"},
		"state":                 {a.state},
	}
	return "https://openrouter.ai/auth?" + q.Encode()
}

// Passt prueft, ob die Rueckmeldung zu dieser Anmeldung gehoert.
func (a *Anmeldung) Passt(state string) bool {
	return subtle.ConstantTimeCompare([]byte(a.state), []byte(state)) == 1
}

// Einloesen tauscht den Einmal-Code gegen den Schluessel des Nutzers.
func (a *Anmeldung) Einloesen(ctx context.Context, code string) (string, error) {
	return a.einloesen(ctx, openRouterStandardBasis+"/auth/keys", code)
}

func (a *Anmeldung) einloesen(ctx context.Context, ziel, code string) (string, error) {
	status, header, body, err := doJSON(ctx, defaultHTTPClient(), http.MethodPost, ziel, map[string]string{"Accept": "application/json"},
		map[string]string{"code": code, "code_verifier": a.geheim, "code_challenge_method": "S256"}, "OpenRouter")
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", fehlerAusAntwort("OpenRouter", status, header, body)
	}
	var antwort struct {
		Key string `json:"key"`
	}
	if json.Unmarshal(body, &antwort) != nil || strings.TrimSpace(antwort.Key) == "" {
		return "", &APIError{Anbieter: "OpenRouter", Art: "parse", Nachricht: "Es kam kein Schluessel zurueck."}
	}
	return strings.TrimSpace(antwort.Key), nil
}

var schluesselMuster = []struct {
	dienst string
	muster *regexp.Regexp
}{
	{"openrouter", regexp.MustCompile(`^sk-or-[A-Za-z0-9_-]{20,}$`)},
	{"anthropic", regexp.MustCompile(`^sk-ant-[A-Za-z0-9_-]{20,}$`)},
	{"openai", regexp.MustCompile(`^sk-(?:proj|svcacct)-[A-Za-z0-9_-]{20,}$`)},
	{"nvidia", regexp.MustCompile(`^nvapi-[A-Za-z0-9_-]{20,}$`)},
	{"groq", regexp.MustCompile(`^gsk_[A-Za-z0-9]{20,}$`)},
	{"cerebras", regexp.MustCompile(`^csk-[A-Za-z0-9]{20,}$`)},
	{"xai", regexp.MustCompile(`^xai-[A-Za-z0-9]{20,}$`)},
	{"huggingface", regexp.MustCompile(`^hf_[A-Za-z0-9]{20,}$`)},
	{"gemini", regexp.MustCompile(`^AIza[A-Za-z0-9_-]{30,}$`)},
}

// HatErkennbarenSchluessel sagt, ob Wingvox einen kopierten Schluessel dieses
// Dienstes am Aufbau sicher erkennt. Bei allen anderen drueckt der Nutzer selbst
// auf Einfuegen, damit nie ein kopiertes Passwort bei einem KI-Dienst landet.
func HatErkennbarenSchluessel(dienst string) bool {
	dienst = schluesselDienst(dienst)
	for _, m := range schluesselMuster {
		if m.dienst == dienst {
			return true
		}
	}
	return false
}

// schluesselDienst: Beide Wege zu OpenRouter nutzen dieselben Schluessel.
func schluesselDienst(dienst string) string {
	if dienst == OpenRouterBezahlt {
		return "openrouter"
	}
	return dienst
}

// GleicherSchluessel nennt den Dienst, bei dem derselbe Schluessel gilt, oder "".
func GleicherSchluessel(dienst string) string {
	switch dienst {
	case "openrouter":
		return OpenRouterBezahlt
	case OpenRouterBezahlt:
		return "openrouter"
	}
	return ""
}

// DienstFuer sagt, bei welchem Dienst ein eingefuegter Schluessel landet. Hat der
// Nutzer einen Dienst gewaehlt, bleibt es dabei. Gehoert der Schluessel erkennbar
// zu einem anderen, steht dieser in fremd, und nichts darf gespeichert werden.
func DienstFuer(schluessel, gewaehlt string) (dienst, fremd string) {
	erkannt := ErkenneDienst(schluessel)
	switch {
	case gewaehlt == "":
		return erkannt, ""
	case erkannt == "", gewaehlt == "custom", erkannt == schluesselDienst(gewaehlt):
		return gewaehlt, ""
	}
	return gewaehlt, erkannt
}

// ErkenneDienst liest am Aufbau eines Schluessels ab, zu welchem Dienst er
// gehoert. Leer, wenn das nicht eindeutig ist.
func ErkenneDienst(schluessel string) string {
	schluessel = strings.TrimSpace(schluessel)
	for _, m := range schluesselMuster {
		if m.muster.MatchString(schluessel) {
			return m.dienst
		}
	}
	return ""
}
