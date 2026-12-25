package lokal

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ModelleAufPlatte liest die geladenen Modelle aus der Ablage von Ollama, auch
// wenn Ollama gerade nicht laeuft. Jedes fertig geladene Modell hat dort eine
// Datei manifests/registry.ollama.ai/library/<name>/<variante>.
func ModelleAufPlatte() []string {
	ordner := strings.TrimSpace(os.Getenv("OLLAMA_MODELS"))
	if ordner == "" {
		zuhause, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		ordner = filepath.Join(zuhause, ".ollama", "models")
	}
	wurzel := filepath.Join(ordner, "manifests", "registry.ollama.ai", "library")
	var namen []string
	_ = filepath.WalkDir(wurzel, func(pfad string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(wurzel, pfad)
		if teile := strings.Split(filepath.ToSlash(rel), "/"); err == nil && len(teile) == 2 {
			namen = append(namen, teile[0]+":"+teile[1])
		}
		return nil
	})
	return namen
}
