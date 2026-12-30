package provider

import "strings"

// ModellKannBildSehen sagt, ob ein Modell Spielbilder (Eingabe-Bild) sieht.
// OpenRouter nutzt nur noch kostenlose Vision-Modelle; bei den uebrigen
// Anbietern sind bekannte reine Textmodell-Familien ausgenommen, damit
// Bilder nicht an Modell ohne Bilderkennung geschickt werden.
func ModellKannBildSehen(presetID, modell string) bool {
	p := strings.ToLower(strings.TrimSpace(presetID))
	m := strings.ToLower(strings.TrimSpace(modell))
	if p == "openrouter" {
		return true
	}
	if m == "" {
		return true
	}
	// Diese Vorschlaege sehen bei OpenRouter Bilder, anderswo nicht (Modell-Liste
	// von OpenRouter, 27.12.2026).
	if p == OpenRouterBezahlt && (m == "deepseek/deepseek-v4.1-flash" || m == "z-ai/glm-5.3-flash") {
		return true
	}
	ohneBild := []string{
		"gpt-oss", "deepseek", "glm", "inkling",
		"qwen3.8-27b", "qwen-3.8-27b", "qwen3.8:27b",
		"llama-3", "llama3", "mixtral", "codestral",
		"phi-", "phi4-mini", "gemma", "nemotron", "qwen3:", "gemini-1",
	}
	for _, teil := range ohneBild {
		if strings.Contains(m, teil) {
			return false
		}
	}
	return true
}
