package lokal

import (
	"os"
	"path/filepath"
	"testing"
)

func TestModelleAufPlatte(t *testing.T) {
	ordner := t.TempDir()
	t.Setenv("OLLAMA_MODELS", ordner)
	if m := ModelleAufPlatte(); len(m) != 0 {
		t.Fatalf("leere Ablage: %v", m)
	}
	da := filepath.Join(ordner, "manifests", "registry.ollama.ai", "library", "qwen3.5")
	if err := os.MkdirAll(da, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(da, "4b-q4_K_M"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := ModelleAufPlatte()
	if !ModellVorhanden(m, "qwen3.5:4b-q4_K_M") || ModellVorhanden(m, StandardModell().ID) {
		t.Fatalf("gefunden: %v", m)
	}
}
