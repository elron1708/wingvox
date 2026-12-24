package provider

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Settings sind die Eingaben fuer die Anbieter-Fabrik (aus config.Config).
type Settings struct {
	Preset       string
	APIKey       string
	Model        string
	BaseURL      string // nur fuer das Preset "custom" (freier OpenAI-kompatibler Endpunkt)
	Logf         func(string)
	HTTPClient   *http.Client
	SessionID    string // nur fuer Tests; sonst zufaellig erzeugt (OpenCode)
	GrakaSchonen string // "ausgewogen" (GPU, Standard) oder "leise" (nur CPU, num_gpu=0)
}

func neueSitzungsID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("sess-%d", time.Now().UnixNano())
	}
	return "ses_" + hex.EncodeToString(b)
}

func basisPruefen(basis, presetID string) (string, error) {
	basis = strings.TrimRight(strings.TrimSpace(basis), "/")
	if basis == "" {
		return "", fmt.Errorf("Bitte eine Basis-URL eintragen (z. B. https://api.openai.com/v1).")
	}
	u, err := url.Parse(basis)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("Die Basis-URL ist ungueltig. Sie muss mit http:// oder https:// beginnen.")
	}
	if u.User != nil || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" || u.Scheme == "http" && !strings.EqualFold(u.Hostname(), "localhost") && !net.ParseIP(u.Hostname()).IsLoopback() {
		return "", fmt.Errorf("Externe Anbieter benötigen HTTPS ohne Zugangsdaten in der URL.")
	}
	return basis, nil
}

// New baut den passenden Anbieter-Client aus den Einstellungen. Der
// API-Schluessel wird nur an den gewaehlten Anbieter geschickt und nicht
// protokolliert.
func New(s Settings) (ChatModel, error) {
	p, ok := Preset(strings.TrimSpace(s.Preset))
	if !ok {
		return nil, fmt.Errorf("Unbekannter Anbieter. Bitte in der Liste einen Anbieter waehlen.")
	}
	logf := s.Logf
	if logf == nil {
		logf = func(string) {}
	}
	key := strings.TrimSpace(s.APIKey)
	if p.SchluesselNoetig && key == "" {
		return nil, fmt.Errorf("Kein API-Schluessel eingetragen. Bitte den Schluessel fuer %s eintragen.", p.Name)
	}
	modell := strings.TrimSpace(s.Model)
	if modell == "" {
		modell = p.StandardModell
	}

	switch p.ID {
	case "ollama":
		// Lokal-Profil spricht intern IMMER die eigene Instanz auf 11435 an;
		// eine in der Config eingetragene alte Adresse (z. B. 11434) wird ignoriert.
		basis := OllamaBasisURL
		if modell == "" {
			return nil, fmt.Errorf("Bitte einen Modellnamen eintragen.")
		}
		leise := strings.EqualFold(strings.TrimSpace(s.GrakaSchonen), "leise")
		return NewOllamaClient(basis, modell, leise, s.HTTPClient), nil

	case "openrouter":
		// Fester, offizieller Endpunkt; Modell wird automatisch aus den
		// kostenlosen Modellen gewaehlt.
		c := newOpenRouterClient(openRouterStandardBasis, key, s.HTTPClient, logf)
		return c, nil

	case "gemini":
		basis, err := basisPruefen(p.BasisURL, p.ID)
		if err != nil {
			return nil, err
		}
		if modell == "" {
			return nil, fmt.Errorf("Bitte einen Modellnamen eintragen.")
		}
		hc := s.HTTPClient
		if hc == nil {
			hc = defaultHTTPClient()
		}
		return &geminiClient{
			baseURL:      basis,
			apiKey:       key,
			model:        modell,
			alternativen: append([]string(nil), p.Alternativen...),
			hc:           hc,
			anbieterName: p.Name,
		}, nil

	case "anthropic":
		basis, err := basisPruefen(p.BasisURL, p.ID)
		if err != nil {
			return nil, err
		}
		if modell == "" {
			return nil, fmt.Errorf("Bitte einen Modellnamen eintragen.")
		}
		hc := s.HTTPClient
		if hc == nil {
			hc = defaultHTTPClient()
		}
		return &anthropicClient{
			baseURL:      basis,
			apiKey:       key,
			model:        modell,
			alternativen: append([]string(nil), p.Alternativen...),
			hc:           hc,
			anbieterName: p.Name,
		}, nil

	default:
		// OpenAI-kompatible Anbieter (OpenAI, OpenCode Zen/Go, DeepSeek, Groq,
		// Mistral, Cerebras, Hugging Face, xAI, Ollama lokal, frei).
		basis := p.BasisURL
		if p.ID == "custom" {
			basis = s.BaseURL
		} else if p.ID == "cloudflare" {
			teile := strings.SplitN(key, ":", 2)
			if len(teile) != 2 || strings.TrimSpace(teile[0]) == "" || strings.TrimSpace(teile[1]) == "" {
				return nil, fmt.Errorf("Für Cloudflare Workers AI bitte im Schlüssel-Feld „Account-ID:API-Token“ (mit Doppelpunkt getrennt) eintragen.")
			}
			accountID := strings.TrimSpace(teile[0])
			key = strings.TrimSpace(teile[1])
			basis = fmt.Sprintf("https://api.cloudflare.com/client/v4/accounts/%s/ai/v1", accountID)
		}
		basis, err := basisPruefen(basis, p.ID)
		if err != nil {
			if p.ID == "custom" {
				return nil, fmt.Errorf("Bitte eine Basis-URL eintragen (z. B. https://api.openai.com/v1).")
			}
			return nil, err
		}
		if (p.ID == "ollama" || p.ID == "custom") && modell == "" {
			return nil, fmt.Errorf("Bitte einen Modellnamen eintragen.")
		}
		if modell == "" {
			return nil, fmt.Errorf("Bitte einen Modellnamen eintragen.")
		}
		hc := s.HTTPClient
		if hc == nil {
			hc = defaultHTTPClient()
		}
		maxFeld := "max_tokens"
		switch p.ID {
		case "openai":
			if strings.HasPrefix(strings.ToLower(modell), "gpt-") || strings.HasPrefix(strings.ToLower(modell), "o") {
				maxFeld = "max_completion_tokens"
			}
		case "opencode", "opencode-go":
			if strings.HasPrefix(strings.ToLower(modell), "gpt-") || strings.HasPrefix(strings.ToLower(modell), "o1") ||
				strings.HasPrefix(strings.ToLower(modell), "o3") || strings.HasPrefix(strings.ToLower(modell), "o4") {
				maxFeld = "max_completion_tokens"
			}
		}
		var extra map[string]string
		if p.ID == "opencode" || p.ID == "opencode-go" {
			sid := strings.TrimSpace(s.SessionID)
			if sid == "" {
				sid = neueSitzungsID()
			}
			extra = map[string]string{"x-opencode-session": sid}
		}
		return &openAIClient{
			presetID:       p.ID,
			anbieterName:   p.Name,
			baseURL:        basis,
			apiKey:         key,
			model:          modell,
			maxTokensFeld:  maxFeld,
			extraHeaders:   extra,
			hc:             hc,
			logf:           logf,
			alternativen:   append([]string(nil), p.Alternativen...),
			kostenlosFlag:  p.Kostenlos,
			keinSchluessel: !p.SchluesselNoetig,
		}, nil
	}
}
