package provider

// Profil beschreibt einen fertigen Anbieter (Preset) fuer Oberflaeche,
// Anleitung und Anbieter-Fabrik.
type Profil struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Art              string   `json:"art"` // "openai", "anthropic", "gemini", "openrouter"
	BasisURL         string   `json:"basisUrl"`
	StandardModell   string   `json:"standardModell"`
	Alternativen     []string `json:"alternativen,omitempty"`
	KostenSatz       string   `json:"kostenSatz"`
	KontoHinweis     string   `json:"kontoHinweis"`
	KontoLink        string   `json:"kontoLink,omitempty"`
	Quelle           string   `json:"quelle,omitempty"`
	SchluesselNoetig bool     `json:"schluesselNoetig"`
	ModellEingabe    bool     `json:"modellEingabe"`   // Modellname frei eintippen
	FreieModelleNur  bool     `json:"freieModelleNur"` // OpenRouter: nur Preis 0
	TagesHinweis     string   `json:"tagesHinweis,omitempty"`
	TagesGrenze      int      `json:"tagesGrenze,omitempty"` // Anfragen pro Tag (0 = unbekannt)
	Kostenlos        bool     `json:"kostenlos"`
	Hinweis          string   `json:"hinweis,omitempty"` // z. B. fuer lokale Modelle
}

// presets ist die feste, geordnete Liste der Anbieter-Presets.
// Quellen (geprueft am 24.12.2026) stehen in Quelle; siehe auch Bericht.
var presets = []Profil{
	{
		ID:             "gemini",
		Name:           "Google Gemini (AI Studio)",
		Art:            "gemini",
		BasisURL:       "https://generativelanguage.googleapis.com/v1beta",
		StandardModell: "gemini-3.8-flash",
		Alternativen:   []string{"gemini-3.6-flash", "gemini-3.5-flash-lite", "gemini-3.1-pro-preview"},
		KostenSatz:     "Nutzung nach den Bedingungen und Preisen von Google AI Studio. Ein kostenloses Kontingent ist nicht zugesichert; in der EU (EWR) ist die Gemini-Schnittstelle für solche Programme oft nur mit Abrechnung nutzbar.",
		KontoHinweis:   "Konto bei Google, dann auf aistudio.google.com unter „Get API key“ einen Schlüssel erstellen. In der EU (EWR) laesst Google die Gemini-Schnittstelle fuer solche Programme nur mit einem Projekt mit aktivierter Abrechnung zu - die Gratis-Stufe kann hier eingeschraenkt sein. Bei der kostenlosen Stufe darf Google Eingaben zur Produktverbesserung verwenden.",
		KontoLink:      "https://aistudio.google.com/app/apikey",
		Quelle:         "https://ai.google.dev/gemini-api/docs/pricing",
		ModellEingabe:  false,
		Kostenlos:      false,
	},
	{
		ID:             "deepseek",
		Name:           "DeepSeek",
		Art:            "openai",
		BasisURL:       "https://api.deepseek.com",
		StandardModell: "deepseek-flash",
		Alternativen:   []string{"deepseek-v4-pro"},
		KostenSatz:     "Sehr günstig; wiederholter Text wird automatisch billiger abgerechnet (Prefix-Caching).",
		KontoHinweis:   "Konto auf platform.deepseek.com anlegen, Guthaben aufladen, unter „API keys“ einen Schlüssel erstellen (wird nur einmal angezeigt – sicher ablegen).",
		KontoLink:      "https://platform.deepseek.com/api_keys",
		Quelle:         "https://api-docs.deepseek.com/quick_start/pricing",
		ModellEingabe:  true,
		Kostenlos:      false,
	},
	{
		ID:             "opencode",
		Name:           "OpenCode Zen (Guthaben)",
		Art:            "openai",
		BasisURL:       "https://opencode.ai/inference/openai/v1",
		StandardModell: "gpt-6-luna",
		Alternativen:   []string{"deepseek-v4.1-flash", "glm-5.3-flash", "qwen3.8-omni-flash"},
		KostenSatz:     "Nutzt dein OpenCode-Konto (Zen-Guthaben). Die kostenlosen Modelle (z. B. Big Pickle) gehen nur in der OpenCode-App, nicht hier.",
		KontoHinweis:   "Konto auf opencode.ai anlegen, in der Console unter Billing Guthaben aufladen und unter API Keys einen Schlüssel erstellen.",
		KontoLink:      "https://opencode.ai/console",
		Quelle:         "https://opencode.ai/docs/zen/",
		ModellEingabe:  true,
		Kostenlos:      false,
	},
	{
		ID:             "opencode-go",
		Name:           "OpenCode Go (Abo)",
		Art:            "openai",
		BasisURL:       "https://opencode.ai/inference/go/openai/v1",
		StandardModell: "gpt-6-luna",
		Alternativen:   []string{"deepseek-v4.1-flash", "glm-5.3-flash", "qwen3.8-omni-flash"},
		KostenSatz:     "Im OpenCode-Go-Abo enthalten (Nutzung nach den Limits des Abos).",
		KontoHinweis:   "OpenCode-Go-Abo auf opencode.ai abschließen und in der Console einen API-Schlüssel erstellen. Der Go-Endpunkt braucht die zusätzliche Kopfzeile x-opencode-session (setzt das Programm automatisch).",
		KontoLink:      "https://opencode.ai/docs/go/",
		Quelle:         "https://opencode.ai/docs/console/harnesses/",
		ModellEingabe:  true,
		Kostenlos:      false,
	},
	{
		ID:             "openai",
		Name:           "OpenAI",
		Art:            "openai",
		BasisURL:       "https://api.openai.com/v1",
		StandardModell: "gpt-6-luna",
		Alternativen:   []string{"gpt-6.1-terra", "gpt-6.2-sol", "gpt-6.3-astra"},
		KostenSatz:     "Kostenpflichtig nach Tokens (GPT-6 Luna ca. 0,10 $ / 0,50 $ pro Million Token); kein kostenloses Kontingent.",
		KontoHinweis:   "Konto auf platform.openai.com anlegen, unter Billing Guthaben aufladen, unter API keys einen Schlüssel erstellen.",
		KontoLink:      "https://platform.openai.com/api-keys",
		Quelle:         "https://developers.openai.com/api/docs/models",
		ModellEingabe:  true,
		Kostenlos:      false,
	},
	{
		ID:             "anthropic",
		Name:           "Anthropic Claude",
		Art:            "anthropic",
		BasisURL:       "https://api.anthropic.com",
		StandardModell: "claude-haiku-5-5",
		Alternativen:   []string{"claude-haiku-4-5", "claude-sonnet-5-6", "claude-opus-5-6"},
		KostenSatz:     "Kostenpflichtig nach Tokens (Claude Haiku 5.5 ca. 0,10 $ / 0,50 $ pro Million Token); kein kostenloses Kontingent.",
		KontoHinweis:   "Konto auf platform.claude.com (Claude Console) anlegen, unter Billing Guthaben aufladen, unter API keys einen Schlüssel erstellen.",
		KontoLink:      "https://platform.claude.com/",
		Quelle:         "https://platform.claude.com/docs/en/about-claude/pricing",
		ModellEingabe:  true,
		Kostenlos:      false,
	},
	{
		ID:             "groq",
		Name:           "Groq",
		Art:            "openai",
		BasisURL:       "https://api.groq.com/openai/v1",
		StandardModell: "openai/gpt-oss-120b",
		Alternativen:   []string{"openai/gpt-oss-20b", "qwen/qwen3.8-27b"},
		KostenSatz:     "Kostenloser Tarif: ca. 10 Anfragen/Minute und 100 Anfragen/Tag (gpt-oss-120b); höhere Limits sind kostenpflichtig.",
		KontoHinweis:   "Konto auf console.groq.com anlegen, unter API Keys einen Schlüssel erstellen (der kostenlose Tarif startet ohne Zahlungsdaten).",
		KontoLink:      "https://console.groq.com/keys",
		Quelle:         "https://console.groq.com/docs/rate-limits",
		ModellEingabe:  true,
		Kostenlos:      true,
		TagesHinweis:   "Kostenloser Tarif: ca. 10 Anfragen pro Minute und 100 Anfragen pro Tag (gpt-oss-120b).",
		TagesGrenze:    100,
	},
	{
		ID:             "mistral",
		Name:           "Mistral AI",
		Art:            "openai",
		BasisURL:       "https://api.mistral.ai/v1",
		StandardModell: "mistral-small-latest",
		Alternativen:   []string{"mistral-large-latest", "mistral-medium-latest"},
		KostenSatz:     "Sehr günstig (Mistral Small 4 ca. 0,15 $ / 0,60 $ pro Million Token); ein kostenloses Kontingent ist nicht zugesichert.",
		KontoHinweis:   "Konto auf console.mistral.ai anlegen, unter Billing Prepaid-Guthaben aufladen und unter API Keys einen Schlüssel erstellen.",
		KontoLink:      "https://console.mistral.ai/api-keys",
		Quelle:         "https://docs.mistral.ai/inference/pricing",
		ModellEingabe:  true,
		Kostenlos:      false,
	},
	{
		ID:             "cerebras",
		Name:           "Cerebras",
		Art:            "openai",
		BasisURL:       "https://api.cerebras.ai/v1",
		StandardModell: "qwen-3.8-27b",
		Alternativen:   []string{"gpt-oss-120b", "inkling-2-small"},
		KostenSatz:     "Free-Tier mit Rate-Limits; nach Hinterlegen einer Zahlungsmethode einmalig 5 $ Testguthaben (30 Tage gültig).",
		KontoHinweis:   "Konto auf cloud.cerebras.ai anlegen, unter API Keys einen Schlüssel erstellen.",
		KontoLink:      "https://cloud.cerebras.ai/",
		Quelle:         "https://inference-docs.cerebras.ai/support/pricing",
		ModellEingabe:  true,
		Kostenlos:      true,
		TagesHinweis:   "Free-Tier mit Rate-Limits; einmalig 5 $ Testguthaben nach Zahlungsmittel-Hinterlegung.",
	},
	{
		ID:             "huggingface",
		Name:           "Hugging Face (Inference Providers)",
		Art:            "openai",
		BasisURL:       "https://router.huggingface.co/v1",
		StandardModell: "openai/gpt-oss-120b",
		Alternativen:   []string{"deepseek-ai/DeepSeek-V4.1-Flash", "Qwen/Qwen3.8-27B"},
		KostenSatz:     "Kein kostenloses Guthaben für freie Konten; eine PRO-Mitgliedschaft enthält 2 $ Guthaben pro Monat, sonst Guthaben kaufen (gleiche Preise wie die Anbieter, kein Aufschlag).",
		KontoHinweis:   "Konto auf huggingface.co anlegen, unter Settings → Access Tokens einen Token mit „Make calls to Inference Providers“ erstellen und unter Billing Guthaben aufladen (oder PRO).",
		KontoLink:      "https://huggingface.co/settings/tokens",
		Quelle:         "https://huggingface.co/docs/inference-providers/pricing",
		ModellEingabe:  true,
		Kostenlos:      false,
	},
	{
		ID:             "xai",
		Name:           "xAI Grok",
		Art:            "openai",
		BasisURL:       "https://api.x.ai/v1",
		StandardModell: "grok-4.3",
		Alternativen:   []string{"grok-4.5", "grok-4.7"},
		KostenSatz:     "Kostenpflichtig nach Tokens (Grok 4.3 ca. 1,25 $ / 2,50 $ pro Million Token); kein kostenloses Kontingent.",
		KontoHinweis:   "Konto auf console.x.ai anlegen, Guthaben aufladen, unter API Keys einen Schlüssel erstellen.",
		KontoLink:      "https://console.x.ai/",
		Quelle:         "https://docs.x.ai/docs/models",
		ModellEingabe:  true,
		Kostenlos:      false,
	},
	{
		ID:               "openrouter",
		Name:             "OpenRouter (nur kostenlose Modelle)",
		Art:              "openrouter",
		BasisURL:         "https://openrouter.ai/api/v1",
		StandardModell:   "", // wird automatisch aus den freien Modellen gewählt
		KostenSatz:       "Nur kostenlose Modelle (Preis 0). Kostenpflichtige Modelle werden nie benutzt – das prüft das Programm vor jedem Aufruf.",
		KontoHinweis:     "Konto auf openrouter.ai anlegen, unter Settings → Keys einen Schlüssel erstellen (beginnt mit sk-or-). Es wird nur der Schlüssel gebraucht; die Modell-Liste holt das Programm selbst.",
		KontoLink:        "https://openrouter.ai/settings/keys",
		Quelle:           "https://openrouter.ai/docs/api-reference/limits",
		SchluesselNoetig: true,
		FreieModelleNur:  true,
		Kostenlos:        true,
		TagesHinweis:     "Kostenlos ca. 50 Anfragen pro Tag. Mit einmalig 10 US-Dollar Guthaben auf dem OpenRouter-Konto ca. 1.000 Anfragen pro Tag.",
		TagesGrenze:      50,
		Hinweis:          "Das Programm wählt automatisch ein freies Chat-Modell, bevorzugt mit Werkzeug-Unterstützung. Bei Ratenlimit (HTTP 429) oder Modellfehler wechselt es zum nächsten freien Modell.",
	},
	{
		ID:               "nvidia",
		Name:             "NVIDIA NIM (kostenlos, ohne Tageslimit)",
		Art:              "openai",
		BasisURL:         "https://integrate.api.nvidia.com/v1",
		StandardModell:   "meta/llama-3.3-70b-instruct",
		Alternativen:     []string{"qwen/qwen3.5-397b-a17b", "deepseek-ai/deepseek-v3.2", "qwen/qwen4-35b-a3b"},
		KostenSatz:       "Kostenlos zum Ausprobieren ohne festes Tageslimit (ca. 40 Anfragen pro Minute, keine Kreditkarte nötig).",
		KontoHinweis:     "Schritt für Schritt: 1. Auf build.nvidia.com kostenloses NVIDIA-Konto anlegen (keine Kreditkarte nötig). 2. Oben rechts auf dein Profil → „API Keys“ (oder auf einer Modellseite „Get API Key“) klicken und Schlüssel erstellen (beginnt mit nvapi-). 3. Schlüssel kopieren und hier einfügen.",
		KontoLink:        "https://build.nvidia.com/",
		Quelle:           "https://docs.nvidia.com/nim/large-language-models/latest/getting-started.html",
		SchluesselNoetig: true,
		ModellEingabe:    true,
		Kostenlos:        true,
		TagesHinweis:     "Kostenlos ohne festes Tageslimit (ca. 40 Anfragen pro Minute).",
		Hinweis:          "Tool-Empfehlung für lange Gratis-Sessions ohne Tageslimit. Falls ein Modell einmal „404“ meldet, einfach in den Einstellungen ein anderes Modell aus der Liste wählen.",
	},
	{
		ID:               "cloudflare",
		Name:             "Cloudflare Workers AI (10.000 Neurons/Tag gratis)",
		Art:              "openai",
		BasisURL:         "https://api.cloudflare.com/client/v4/accounts/<ACCOUNT_ID>/ai/v1",
		StandardModell:   "@cf/zai-org/glm-4.7-flash",
		Alternativen:     []string{"@cf/deepseek-ai/deepseek-v4.1-flash", "@cf/openai/gpt-oss-120b"},
		KostenSatz:       "10.000 Neurons pro Tag dauerhaft kostenlos (Reset täglich 00:00 UTC), keine Kreditkarte nötig; läuft auf Servern weltweit inkl. Deutschland.",
		KontoHinweis:     "Schritt für Schritt: 1. Kostenloses Konto auf dash.cloudflare.com anlegen (keine Kreditkarte nötig). 2. Links auf „AI → Workers AI“ klicken, dort rechts deine „Account ID“ kopieren. 3. Unter „Use REST API → Create a Workers AI API Token“ einen Token erstellen. 4. Im Schlüssel-Feld hier beides mit Doppelpunkt getrennt eintragen: ACCOUNT_ID:API_TOKEN",
		KontoLink:        "https://dash.cloudflare.com/",
		Quelle:           "https://developers.cloudflare.com/workers-ai/configuration/open-ai-compatibility/",
		SchluesselNoetig: true,
		ModellEingabe:    true,
		Kostenlos:        true,
		TagesHinweis:     "10.000 Neurons pro Tag dauerhaft kostenlos (Reset 00:00 UTC).",
		Hinweis:          "Tool-Empfehlung: GLM-4.7-Flash und DeepSeek V4.1 Flash unterstützen Werkzeugaufrufe (Tools) im Spiel zuverlässig. Im Schlüssel-Feld bitte ACCOUNT_ID:API_TOKEN mit Doppelpunkt eingeben.",
	},
	{
		ID:               "ollama",
		Name:             "Ollama (eigener PC, Lokal-Modus)",
		Art:              "ollama",
		BasisURL:         "http://127.0.0.1:11435",
		StandardModell:   "qwen3.5:4b-q4_K_M",
		KostenSatz:       "Kostenlos – läuft auf deinem eigenen PC, kein Schlüssel und kein Konto nötig.",
		KontoHinweis:     "Für den Lokal-Modus Ollama von https://ollama.com/download installieren und im Programm „Einrichten“ drücken. Das Programm startet eine eigene Ollama-Instanz auf 127.0.0.1:11435 (die Nutzer-Instanz auf 11434 bleibt unangetastet), lädt das Modell und prüft die Verbindung.",
		KontoLink:        "https://ollama.com/download",
		Quelle:           "https://docs.ollama.com/api",
		SchluesselNoetig: false,
		ModellEingabe:    true,
		Kostenlos:        true,
		Hinweis:          "Eigene Ollama-Instanz auf 127.0.0.1:11435 – automatisch für das Spiel feinabgestimmt (kurze Antworten, wenig Speicherbedarf, Entladen nach 30 Minuten Pause).",
	},
	{
		ID:               "custom",
		Name:             "Frei (OpenAI-kompatibel)",
		Art:              "openai",
		BasisURL:         "",
		StandardModell:   "",
		KostenSatz:       "Hängt vom Anbieter ab – der Schlüssel wird nur an die eingegebene Adresse geschickt.",
		KontoHinweis:     "Für weitere OpenAI-kompatible Dienste: Basis-URL, Schlüssel (falls nötig) und Modellnamen beim Anbieter nachsehen und hier eintragen.",
		SchluesselNoetig: false,
		ModellEingabe:    true,
		Kostenlos:        false,
		Hinweis:          "Rest-Kategorie: beliebige OpenAI-kompatible Basis-URL (endet meist auf /v1), Schlüssel optional, Modellname Pflicht.",
	},
}

// Presets liefert alle Anbieter-Presets als tiefe Kopie (stabil sortiert nach
// der festen Reihenfolge oben, nicht alphabetisch).
func Presets() []Profil {
	out := make([]Profil, len(presets))
	for i, p := range presets {
		out[i] = kopiereProfil(p)
	}
	return out
}

// Preset sucht ein Preset nach Kennung (ohne Gross-/Kleinschreibung).
func Preset(id string) (Profil, bool) {
	for _, p := range presets {
		if equalFold(p.ID, id) {
			return kopiereProfil(p), true
		}
	}
	return Profil{}, false
}

// PresetIDs liefert die Kennungen in fester Reihenfolge.
func PresetIDs() []string {
	ids := make([]string, len(presets))
	for i, p := range presets {
		ids[i] = p.ID
	}
	return ids
}

func kopiereProfil(p Profil) Profil {
	if p.Alternativen != nil {
		p.Alternativen = append([]string(nil), p.Alternativen...)
	}
	// Alle Presets ausser Ollama (lokal) und dem freien Endpunkt brauchen einen Schluessel.
	p.SchluesselNoetig = p.ID != "ollama" && p.ID != "custom"
	return p
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}
