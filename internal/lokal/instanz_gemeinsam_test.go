package lokal

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

type keinNetz struct{}

func (keinNetz) RoundTrip(*http.Request) (*http.Response, error) { return nil, errors.New("aus") }

// Teilen sich Crew und Storyteller ein Modell, braucht Ollama zwei Plaetze.
func TestEinModellFuerAlleHatZweiPlaetze(t *testing.T) {
	programm := filepath.Join(t.TempDir(), "ollama.exe")
	if err := os.WriteFile(programm, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvOllamaProgramm, programm)
	for _, alle := range []bool{false, true} {
		i := NeueErzaehlerInstanz()
		i.HTTP = &http.Client{Transport: keinNetz{}} // ein laufendes Ollama stört sonst
		i.FuerAlle(alle)
		var env []string
		i.Starter = func(_ string, _, e []string) (Prozess, error) { env = e; return nil, errors.New("nur nachsehen") }
		_, _, _ = i.StartetOderPrueft(context.Background())
		if slices.Contains(env, "OLLAMA_NUM_PARALLEL=2") != alle || slices.Contains(env, "OLLAMA_NUM_PARALLEL=1") == alle {
			t.Errorf("für alle %v: %v", alle, env)
		}
	}
}
