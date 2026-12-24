package provider

import "testing"

func TestModellBildErkennung(t *testing.T) {
	if ModellKannBildSehen("openrouter", "irgendwas") != true {
		t.Fatal("OpenRouter-Pool ist auf Vision gefiltert")
	}
	if ModellKannBildSehen("groq", "openai/gpt-oss-120b") {
		t.Fatal("gpt-oss ist ein Textmodell")
	}
	if !ModellKannBildSehen("openai", "gpt-5-vision") {
		t.Fatal("bekanntes Bildmodell darf Bilder sehen")
	}
	if ModellHatBildEingabe(OpenRouterModell{}) {
		t.Fatal("leere Modelldaten enthalten keine Bilderkennung")
	}
}
