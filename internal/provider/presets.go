package provider

// Profil beschreibt einen fertigen Anbieter (Preset) fuer Oberflaeche,
// Anleitung und Anbieter-Fabrik.
type Profil struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Art              string   `json:"art"` // "openai" oder "openrouter"
	BasisURL         string   `json:"basisUrl"`
	StandardModell   string   `json:"standardModell"`
	Alternativen     []string `json:"alternativen,omitempty"`
	KostenSatz       string   `json:"kostenSatz"`
	KontoHinweis     string   `json:"kontoHinweis"`
	KontoLink        string   `json:"kontoLink,omitempty"`
	Quelle           string   `json:"quelle,omitempty"`
	SchluesselNoetig bool     `json:"schluesselNoetig"`
	TagesGrenze      int      `json:"tagesGrenze,omitempty"` // Anfragen pro Tag (0 = unbekannt)
	Kostenlos        bool     `json:"kostenlos"`
	// NurEigen: steht nicht zur Wahl, weil seine Bedingungen private Nutzung im
	// Spiel nicht oder nicht klar erlauben. Das Profil bleibt, damit Wingvox die
	// Eigenheiten kennt, wenn jemand die Adresse als eigene KI eintraegt.
	NurEigen bool `json:"nurEigen,omitempty"`
}

// OpenRouterBezahlt ist OpenRouter mit frei waehlbarem Modell auf Guthaben. Der
// Dienst "openrouter" bleibt streng bei kostenlosen Modellen.
const OpenRouterBezahlt = "openrouter-guthaben"

// presets ist die feste, geordnete Liste der Anbieter-Presets.
// Quellen (geprueft am 24.12.2026) stehen in Quelle.
var presets = []Profil{
	{
		ID:             "deepseek",
		Name:           "DeepSeek",
		Art:            "openai",
		BasisURL:       "https://api.deepseek.com",
		StandardModell: "deepseek-flash",
		Alternativen:   []string{"deepseek-v4-pro"},
		KostenSatz:     "Kostenpflichtig nach Verbrauch. Spartipp (Stand Dezember 2026, ohne Gewähr): Laut DeepSeek ist es abends, nachts, am Wochenende und an chinesischen Feiertagen günstiger. Teurer ist es montags bis freitags etwa von 2 bis 5 und von 7 bis 11 Uhr (deutsche Winterzeit, im Sommer eine Stunde später).",
		KontoHinweis:   "Konto auf platform.deepseek.com anlegen, Guthaben aufladen, unter „API keys“ einen Schlüssel erstellen (wird nur einmal angezeigt – sicher ablegen).",
		KontoLink:      "https://platform.deepseek.com/api_keys",
		Quelle:         "https://api-docs.deepseek.com/quick_start/pricing",
	},
	{
		ID:             "cerebras",
		Name:           "Cerebras",
		Art:            "openai",
		BasisURL:       "https://api.cerebras.ai/v1",
		StandardModell: "qwen-3.8-27b",
		Alternativen:   []string{"gpt-oss-120b", "inkling-2-small"},
		KostenSatz:     "Nicht dauerhaft kostenlos: Nach Hinterlegen einer Zahlungsmethode gibt es einmalig ein Testguthaben, das 30 Tage gilt (Stand Dezember 2026, ohne Gewähr). Danach kostenpflichtig nach Verbrauch.",
		KontoHinweis:   "Konto auf cloud.cerebras.ai anlegen, unter API Keys einen Schlüssel erstellen.",
		KontoLink:      "https://cloud.cerebras.ai/",
		Quelle:         "https://inference-docs.cerebras.ai/support/pricing",
	},
	{
		ID:             "huggingface",
		Name:           "Hugging Face (Inference Providers)",
		Art:            "openai",
		BasisURL:       "https://router.huggingface.co/v1",
		StandardModell: "openai/gpt-oss-120b",
		Alternativen:   []string{"deepseek-ai/DeepSeek-V4.1-Flash", "Qwen/Qwen3.8-27B"},
		KostenSatz:     "Kein kostenloses Guthaben für freie Konten; eine PRO-Mitgliedschaft enthält monatlich etwas Guthaben, sonst Guthaben kaufen.",
		KontoHinweis:   "Konto auf huggingface.co anlegen, unter Settings → Access Tokens einen Token mit „Make calls to Inference Providers“ erstellen und unter Billing Guthaben aufladen (oder PRO).",
		KontoLink:      "https://huggingface.co/settings/tokens",
		Quelle:         "https://huggingface.co/docs/inference-providers/pricing",
	},
	{
		ID:             "openrouter",
		Name:           "OpenRouter (nur kostenlose Modelle)",
		Art:            "openrouter",
		BasisURL:       "https://openrouter.ai/api/v1",
		StandardModell: "", // wird automatisch aus den freien Modellen gewählt
		KostenSatz:     "Nur kostenlose Modelle (Preis 0). Wingvox wählt nur Modelle, die OpenRouter mit Preis 0 meldet. Was abgerechnet wird, bestimmt OpenRouter. OpenRouter ist erst ab 18 Jahren erlaubt.",
		KontoHinweis:   "Konto auf openrouter.ai anlegen, unter Settings → Keys einen Schlüssel erstellen (beginnt mit sk-or-). Es wird nur der Schlüssel gebraucht; die Modell-Liste holt das Programm selbst.",
		KontoLink:      "https://openrouter.ai/settings/keys",
		Quelle:         "https://openrouter.ai/docs/api-reference/limits",
		Kostenlos:      true,
		TagesGrenze:    50,
	},
	{
		ID:             OpenRouterBezahlt,
		Name:           "OpenRouter (bezahlte Modelle)",
		Art:            "openai",
		BasisURL:       openRouterStandardBasis,
		StandardModell: "deepseek/deepseek-v4.1-flash",
		Alternativen:   []string{"google/gemini-3.8-flash", "openai/gpt-6-luna", "anthropic/claude-haiku-5.5", "z-ai/glm-5.3-flash", "qwen/qwen3.8-flash"},
		KostenSatz:     "Kostenpflichtig nach Verbrauch, kein Abo. Bezahlt wird mit dem Guthaben auf deinem OpenRouter-Konto. Du kannst jedes Modell von OpenRouter wählen, das Befehle geben kann. OpenRouter ist erst ab 18 Jahren erlaubt.",
		KontoHinweis:   "Auf openrouter.ai anmelden, unter Credits Guthaben aufladen und unter Keys einen Schlüssel erstellen (beginnt mit sk-or-). Hast du dich schon kostenlos über Wingvox angemeldet, gilt derselbe Schlüssel weiter.",
		KontoLink:      "https://openrouter.ai/settings/keys",
		Quelle:         "https://openrouter.ai/docs/faq",
	},
	{
		ID:             literouter,
		Name:           "LiteRouter (nur kostenlose Modelle)",
		Art:            "openai",
		BasisURL:       "https://api.literouter.com/v1",
		StandardModell: "deepseek-v4.1-flash:free",
		Alternativen:   []string{"glm-5.4:free", "deepseek-v4.1-flash-1214:free", "qwen3.8-27b:free", "gpt-oss-120b:free", "minimax-m3.1-flash:free", "glm-5.3-flash:free", "mistral-large-3:free"},
		KostenSatz:     "Kostenlos: laut Anbieter bis zu 200 Anfragen pro Stunde und 600 in 4 Stunden (Stand Dezember 2026, ohne Gewähr). Dazu hat jedes Modell ein eigenes Tageslimit, dann wechselt Wingvox selbst zum nächsten. Zwischen zwei Anfragen liegen 7 Sekunden Pause, mehrere Begleiter antworten also langsamer. Achtung: Was die Anbieter der Modelle mit deinen Texten machen, ist nicht klar geregelt. Rechne damit, dass sie zum Trainieren genutzt werden, und gib nichts Persönliches ein.",
		KontoHinweis:   "Schritt für Schritt: 1. Auf literouter.com ein kostenloses Konto anlegen und, falls verlangt, die E-Mail bestätigen. 2. Dort „API Keys“ öffnen, einen Schlüssel erstellen und kopieren. 3. Schlüssel hier einfügen. Fertig.",
		KontoLink:      "https://literouter.com/",
		Quelle:         "https://docs.literouter.com/credits",
		Kostenlos:      true,
	},
	{
		ID:             "cloudflare",
		Name:           "Cloudflare Workers AI (10.000 Neurons/Tag gratis)",
		Art:            "openai",
		BasisURL:       "https://api.cloudflare.com/client/v4/accounts/<ACCOUNT_ID>/ai/v1",
		StandardModell: "@cf/zai-org/glm-4.7-flash",
		Alternativen:   []string{"@cf/deepseek-ai/deepseek-v4.1-flash", "@cf/openai/gpt-oss-120b"},
		KostenSatz:     "10.000 Neurons pro Tag kostenlos (Reset täglich 00:00 UTC, Stand Dezember 2026, ohne Gewähr), keine Kreditkarte nötig. Auf welchem Server gerechnet wird, bestimmt Cloudflare.",
		KontoHinweis:   "Schritt für Schritt: 1. Kostenloses Konto auf dash.cloudflare.com anlegen (keine Kreditkarte nötig). 2. Links auf „AI → Workers AI“ klicken, dort rechts deine „Account ID“ kopieren. 3. Unter „Use REST API → Create a Workers AI API Token“ einen Token erstellen. 4. Beides hier einfügen, mit einem Doppelpunkt dazwischen: Account ID:Token.",
		KontoLink:      "https://dash.cloudflare.com/",
		Quelle:         "https://developers.cloudflare.com/workers-ai/configuration/open-ai-compatibility/",
		Kostenlos:      true,
	},
	{
		ID:             "ollama",
		Name:           "Ollama (eigener PC, Lokal-Modus)",
		Art:            "ollama",
		BasisURL:       "http://127.0.0.1:11435",
		StandardModell: "qwen3:4b-instruct-2507-q4_K_M",
		KostenSatz:     "Läuft auf deinem eigenen PC, kein Schlüssel und kein Konto nötig. Es fallen nur deine Stromkosten an.",
		KontoHinweis:   "Alles läuft automatisch: Klicke einfach auf „Herunterladen“. Wingvox lädt Ollama (falls noch nicht vorhanden) und das passende Modell selbstständig herunter.",
		KontoLink:      "https://ollama.com/download",
		Quelle:         "https://docs.ollama.com/api",
		Kostenlos:      true,
	},
	{
		ID:             "custom",
		Name:           "Eigene KI",
		Art:            "openai",
		BasisURL:       "",
		StandardModell: "",
		KostenSatz:     "Hängt vom Anbieter ab – der Schlüssel wird nur an die eingegebene Adresse geschickt.",
		KontoHinweis:   "Für weitere OpenAI-kompatible Dienste: Basis-URL, Schlüssel (falls nötig) und Modellnamen beim Anbieter nachsehen und hier eintragen.",
	},
	{
		ID:           ChatGPT,
		Name:         "ChatGPT (eigenes Abo)",
		Art:          ChatGPT,
		BasisURL:     chatGPTBasis,
		KostenSatz:   "Braucht ein bezahltes ChatGPT-Abo (Plus oder Pro). Jede Anfrage der Crew zählt auf dein Abo-Limit, das du dir mit ChatGPT und anderen Programmen teilst.",
		KontoHinweis: "Klicke auf „Weiter mit ChatGPT“ und melde dich im Browser an. Einen Schlüssel brauchst du nicht.",
		Quelle:       "https://developers.openai.com/siwc/token-sharing-open-source",
	},
	// Nur noch als eigene KI, siehe NurEigen.
	{ID: "openai", Name: "OpenAI", Art: "openai", BasisURL: "https://api.openai.com/v1", NurEigen: true},
	{ID: "opencode", Name: "OpenCode Zen", Art: "openai", BasisURL: "https://opencode.ai/inference/openai/v1", NurEigen: true},
	{ID: "opencode-go", Name: "OpenCode Go", Art: "openai", BasisURL: "https://opencode.ai/inference/go/openai/v1", NurEigen: true},
	{ID: "groq", Name: "Groq", Art: "openai", BasisURL: "https://api.groq.com/openai/v1", NurEigen: true},
	{ID: "mistral", Name: "Mistral AI", Art: "openai", BasisURL: "https://api.mistral.ai/v1", NurEigen: true},
	{ID: "xai", Name: "xAI Grok", Art: "openai", BasisURL: "https://api.x.ai/v1", NurEigen: true},
	{ID: "nvidia", Name: "NVIDIA", Art: "openai", BasisURL: "https://integrate.api.nvidia.com/v1", NurEigen: true},
	{ID: "gemini", Name: "Google Gemini", NurEigen: true},
	{ID: "anthropic", Name: "Anthropic Claude", NurEigen: true},
}

// Presets liefert alle waehlbaren Dienste als tiefe Kopie in der Reihenfolge oben.
func Presets() []Profil {
	var out []Profil
	for _, p := range presets {
		if !p.NurEigen {
			out = append(out, kopiereProfil(p).nurAktuelle(modelleVon(p.ID)))
		}
	}
	return out
}

// Waehlbar sagt, ob es den Dienst gibt und er zur Wahl steht.
func Waehlbar(id string) bool {
	p, ok := presetRoh(id)
	return ok && !p.NurEigen
}

// Preset sucht ein Preset nach Kennung (ohne Gross-/Kleinschreibung).
func Preset(id string) (Profil, bool) {
	p, ok := presetRoh(id)
	return p.nurAktuelle(modelleVon(p.ID)), ok
}

// presetRoh ist das Preset, wie es im Programm steht.
func presetRoh(id string) (Profil, bool) {
	for _, p := range presets {
		if equalFold(p.ID, id) {
			return kopiereProfil(p), true
		}
	}
	return Profil{}, false
}

// PresetIDs liefert die Kennungen der waehlbaren Dienste in fester Reihenfolge.
func PresetIDs() []string {
	var ids []string
	for _, p := range Presets() {
		ids = append(ids, p.ID)
	}
	return ids
}

func kopiereProfil(p Profil) Profil {
	if p.Alternativen != nil {
		p.Alternativen = append([]string(nil), p.Alternativen...)
	}
	// Alle Presets ausser Ollama (lokal), ChatGPT (Anmeldung) und dem freien Endpunkt brauchen einen Schluessel.
	p.SchluesselNoetig = p.ID != "ollama" && p.ID != "custom" && p.ID != ChatGPT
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

// PreisHinweis steht bei jedem Dienst, der Geld kosten kann.
const PreisHinweis = "Was es kostet, steht auf der Webseite des Anbieters."
