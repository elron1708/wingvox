package lokal

import (
	"io/fs"
	"path/filepath"
	"strings"
)

// ModelleAufPlatte liest die geladenen Modelle aus dem Wingvox-Ordner und aus
// der alten Ablage, auch wenn Ollama gerade nicht laeuft. Jedes fertig geladene
// Modell hat dort eine Datei <manifestOrdner>/<name>/<variante>.
func ModelleAufPlatte() []string {
	namen := modelleIn(eigeneModelle())
	for _, m := range modelleIn(alteModelle()) {
		if !ModellVorhanden(namen, m) {
			namen = append(namen, m)
		}
	}
	if Qwen4Fertig() {
		namen = append(namen, Qwen4ID)
	}
	return namen
}

func modelleIn(ordner string) (namen []string) {
	if ordner == "" {
		return nil
	}
	for _, o := range manifestOrdner {
		wurzel := filepath.Join(ordner, o)
		_ = filepath.WalkDir(wurzel, func(pfad string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.HasSuffix(pfad, ".teil") {
				return nil
			}
			rel, err := filepath.Rel(wurzel, pfad)
			if teile := strings.Split(filepath.ToSlash(rel), "/"); err == nil && len(teile) == 2 {
				if m := teile[0] + ":" + teile[1]; !ModellVorhanden(namen, m) {
					namen = append(namen, m)
				}
			}
			return nil
		})
	}
	return namen
}
