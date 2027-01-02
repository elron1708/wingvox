package lokal

import (
	"archive/zip"
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// Das llama-server aus Ollama haelt alle Experten im Arbeitsspeicher. Das von
// llama.cpp teilt sie auf: haeufige auf die Karte, weitere in den Arbeitsspeicher,
// den Rest liest es direkt von der SSD. Mit 8 GB freiem Arbeitsspeicher dauerten
// Folgefragen so 7 statt 17 Sekunden, mit 12 GB aber 4 statt 1,3. Darum gibt es
// beide, und dieses nur fuer PCs mit wenig Arbeitsspeicher.
const sparName = "Sparprogramm-b13842"

var sparZip = GrosseDatei{
	"https://github.com/ggml-org/llama.cpp/releases/download/b13842/llama-b13842-bin-win-cuda-12.4-x64.zip",
	sparName + ".zip", "b26f7a4383291dfbd1d7f08eff934b8b944732a64780d8267ab6460c9fd435ee", 393168509,
}

// Ab so viel Arbeitsspeicher im PC bleibt neben dem Spiel meist genug fuer das
// Programm aus Ollama.
const sparAbGB = 30.0

func sparDaIn(ordner string) bool {
	return ordner != "" && istDatei(filepath.Join(ordner, sparName, "llama-server.exe"))
}

// SparDa sagt, ob das Programm fuer wenig Arbeitsspeicher fertig geladen ist.
func SparDa() bool { return sparDaIn(Qwen4Ordner()) }

func sparMerker(ordner string) string { return filepath.Join(ordner, "wenig-arbeitsspeicher.txt") }

// MerkeWenigRAM sorgt dafuer, dass Wingvox das Programm beim naechsten
// Herunterladen mit anbietet.
func MerkeWenigRAM() {
	if ordner := Qwen4Ordner(); ordner != "" {
		_ = os.WriteFile(sparMerker(ordner), []byte("Neben dem Spiel war zu wenig Arbeitsspeicher frei.\n"), 0o644)
	}
}

var pcPasstZumSparen = sync.OnceValue(func() bool {
	return runtime.GOOS == "windows" && strings.TrimSpace(NvidiaSmi("memory.total")) != ""
})

// sparFehlt sagt, ob dieser PC das Programm braucht und es noch nicht hat.
func sparFehlt(ordner string) bool {
	if ordner == "" || sparDaIn(ordner) || !pcPasstZumSparen() {
		return false
	}
	gesamt, ok := GesamterRAM()
	return ok && gesamt < sparAbGB || istDatei(sparMerker(ordner))
}

// Qwen4Fertig: Modell und alles, was dieser PC dafuer braucht, ist da.
func Qwen4Fertig() bool { return Qwen4Da() && !sparFehlt(Qwen4Ordner()) }

func holeSpar(ctx context.Context, ordner string, melde func(geladen, gesamt int64)) error {
	if err := HoleGross(ctx, ordner, sparZip, melde); err != nil {
		return err
	}
	archiv := filepath.Join(ordner, sparZip.Name)
	if err := packeFlachAus(archiv, filepath.Join(ordner, sparName)); err != nil {
		return err
	}
	return os.Remove(archiv)
}

// packeFlachAus legt alle Dateien ohne Unterordner ab. Der Ordner bekommt seinen
// Namen erst, wenn alles darin liegt.
func packeFlachAus(archiv, ziel string) error {
	z, err := zip.OpenReader(archiv)
	if err != nil {
		return err
	}
	defer z.Close()
	halb := ziel + ".teil"
	if err := os.RemoveAll(halb); err != nil {
		return err
	}
	if err := os.MkdirAll(halb, 0o755); err != nil {
		return err
	}
	for _, f := range z.File {
		name := filepath.Base(filepath.FromSlash(strings.ReplaceAll(f.Name, "\\", "/")))
		if !f.Mode().IsRegular() || name == "." || name == ".." || strings.HasSuffix(f.Name, "/") {
			continue
		}
		if err := packeAus(f, filepath.Join(halb, name)); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(ziel); err != nil {
		return err
	}
	return os.Rename(halb, ziel)
}

func packeAus(f *zip.File, ziel string) error {
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.OpenFile(ziel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, r); err != nil {
		_ = w.Close()
		return err
	}
	return w.Close()
}

// sparProgramm nennt das Programm und legt die Rechenbausteine von NVIDIA daneben.
// Die bringt Ollama schon mit.
func sparProgramm(ordner string) (string, error) {
	ollama, err := FindeOllamaProgramm()
	if err != nil {
		return "", err
	}
	ziel := filepath.Join(ordner, sparName)
	for _, name := range []string{"cudart64_12.dll", "cublas64_12.dll", "cublasLt64_12.dll"} {
		nach := filepath.Join(ziel, name)
		if istDatei(nach) {
			continue
		}
		von := filepath.Join(filepath.Dir(ollama), "lib", "ollama", "cuda_v12", name)
		if os.Link(von, nach) != nil {
			if err := kopiere(von, nach); err != nil {
				_ = os.Remove(nach)
				return "", err
			}
		}
	}
	return filepath.Join(ziel, "llama-server.exe"), nil
}
