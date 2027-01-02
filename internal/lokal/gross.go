package lokal

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// Qwen4 35B laeuft ohne Ollama-Ablage: Ollamas Programm llama-server laedt es
// direkt, die Experten bleiben im Arbeitsspeicher oder auf der SSD. njae (MIT,
// github.com/IbrahimSiddiqui007/moe-cache) ist eine einzelne Datei, die
// llama-server beim Start dazulaedt.

// GrosseDatei ist ein Download mit fester Groesse und Pruefsumme.
type GrosseDatei struct {
	URL, Name, SHA256 string
	Bytes             int64
}

const qwen4Quelle = "https://huggingface.co/unsloth/Qwen4-35B-A3B-GGUF/resolve/e1bd2361e113c6445bcacb4f1f9c8b99e46a2dda/UD-IQ2_XXS/"

// Qwen4Dateien: das Modell und seine Worttabelle, die auf der SSD bleibt.
var Qwen4Dateien = []GrosseDatei{
	{qwen4Quelle + "Qwen4-35B-A3B-UD-IQ2_XXS-00001-of-00002.gguf", "Qwen4-35B-A3B-UD-IQ2_XXS-00001-of-00002.gguf", "ec9685f94d5e0340e5a13c1064d6aaaf0b595fc7720ac4c2bc808fc5a5d5fa80", 12396617824},
	{qwen4Quelle + "Qwen4-35B-A3B-UD-IQ2_XXS-00002-of-00002.gguf", "Qwen4-35B-A3B-UD-IQ2_XXS-00002-of-00002.gguf", "419b93856e79a6f2338160d98d3b6b75042c57786af92c3010405b7b808dc4b4", 11520258240},
}

var njaeWindows = GrosseDatei{
	URL:    "https://github.com/IbrahimSiddiqui007/moe-cache/releases/download/v0.4.0/moe-cache-v0.4.0-windows-x64.zip",
	Name:   "njae-v0.4.0-windows-x64.zip",
	SHA256: "a993260615e4d7f993b06ebcf9b825298964aa51707734b9223954330c8628e1",
}

// NjaeDatei passt zur ggml-Fassung im beiliegenden llama-server. Mit dem aus
// Ollama laeuft njae zwar, antwortet aber rund 15-mal langsamer.
const NjaeDatei = "ggml-moe-cache-api4.dll"

// Qwen4Ordner liegt neben Ollama und den anderen Modellen.
func Qwen4Ordner() string { return eigenerOrdner("Qwen4") }

// HoleGross laedt eine Datei oder setzt den Download fort. Fertig heisst sie
// erst mit richtiger Pruefsumme.
func HoleGross(ctx context.Context, ordner string, d GrosseDatei, melde func(geladen, gesamt int64)) error {
	ziel := filepath.Join(ordner, d.Name)
	if istDatei(ziel) {
		return nil
	}
	if err := os.MkdirAll(ordner, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(ziel+".teil", os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if d.Bytes == 0 || st.Size() < d.Bytes {
		if _, err := ladeAb(ctx, d.URL, f, st.Size(), ungeprueft, melde); err != nil {
			return err
		}
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	_ = f.Close()
	if hex.EncodeToString(h.Sum(nil)) != d.SHA256 {
		_ = os.Remove(ziel + ".teil")
		return errors.New("die Prüfsumme von " + d.Name + " stimmt nicht, bitte noch einmal laden")
	}
	return os.Rename(ziel+".teil", ziel)
}

// HoleNjae legt njae samt passendem llama-server (Vulkan, fuer jede Grafikkarte)
// und Lizenzen in den Ordner. Das mitgelieferte Python bleibt weg.
func HoleNjae(ctx context.Context, ordner string, melde func(geladen, gesamt int64)) error {
	ziel := NjaeOrdner(ordner)
	if istDatei(filepath.Join(ziel, NjaeDatei)) {
		return nil
	}
	if err := HoleGross(ctx, ordner, njaeWindows, melde); err != nil {
		return err
	}
	archiv := filepath.Join(ordner, njaeWindows.Name)
	teil := ziel + ".teil"
	if err := os.RemoveAll(teil); err != nil {
		return err
	}
	if err := njaeAusZip(archiv, teil); err != nil {
		return err
	}
	if err := fertigStellen(teil, ziel); err != nil {
		return err
	}
	return os.Remove(archiv)
}

// NjaeOrdner enthaelt njae, daneben im Unterordner llama das Programm dazu.
func NjaeOrdner(ordner string) string { return filepath.Join(ordner, "njae") }

func njaeAusZip(archiv, ziel string) error {
	r, err := zip.OpenReader(archiv)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := os.MkdirAll(filepath.Join(ziel, "llama"), 0o755); err != nil {
		return err
	}
	gefunden := 0
	for _, f := range r.File {
		_, name, _ := strings.Cut(f.Name, "/") // ohne den Ordner der Version
		nurName := path.Base(name)
		lizenz := strings.Contains(strings.ToUpper(nurName), "LICENSE") || nurName == "THIRD_PARTY.txt"
		switch {
		case f.FileInfo().IsDir():
			continue
		case name == NjaeDatei || name == "llama/llama-server.exe":
			gefunden++
		case path.Dir(name) == "llama":
		case lizenz:
			name = strings.ReplaceAll(name, "/", "-")
		default:
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		inhalt, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(ziel, filepath.FromSlash(name)), inhalt, 0o644); err != nil {
			return err
		}
	}
	if gefunden != 2 {
		return errors.New("im Archiv von njae fehlen Dateien")
	}
	return nil
}

// GrossesProgramm stellt llama-server mit allen Bausteinen in einen Ordner. Dort
// sucht das Programm auch den Baustein fuer die Grafikkarte, den Ollama sonst in
// einem Unterordner hat. Verknuepfte Dateien brauchen keinen eigenen Platz.
func GrossesProgramm(ordner, karte string) (string, error) {
	ollama, err := FindeOllamaProgramm()
	if err != nil {
		return "", err
	}
	bib := filepath.Join(filepath.Dir(ollama), "lib", "ollama")
	if runtime.GOOS != "windows" {
		bib = filepath.Join(filepath.Dir(ollama), "..", "lib", "ollama")
	}
	programm := "llama-server"
	if runtime.GOOS == "windows" {
		programm += ".exe"
	}
	if !istDatei(filepath.Join(bib, programm)) {
		return "", fehlerf("In Ollama fehlt das Programm "+programm+".", "Lade Ollama in Wingvox neu, es ist zu alt.")
	}
	ziel := filepath.Join(ordner, "Programm-"+karte)
	quellen := []string{bib}
	if karte != "" {
		quellen = append(quellen, filepath.Join(bib, karte))
	}
	if err := os.RemoveAll(ziel); err != nil {
		return "", err
	}
	if err := os.MkdirAll(ziel, 0o755); err != nil {
		return "", err
	}
	for _, q := range quellen {
		liste, err := os.ReadDir(q)
		if err != nil {
			return "", err
		}
		for _, e := range liste {
			von, nach := filepath.Join(q, e.Name()), filepath.Join(ziel, e.Name())
			if e.IsDir() || istDatei(nach) {
				continue
			}
			if os.Link(von, nach) != nil {
				if err := kopiere(von, nach); err != nil {
					return "", err
				}
			}
		}
	}
	return filepath.Join(ziel, programm), nil
}

func kopiere(von, nach string) error {
	q, err := os.Open(von)
	if err != nil {
		return err
	}
	defer q.Close()
	z, err := os.OpenFile(nach, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(z, q); err != nil {
		_ = z.Close()
		return err
	}
	return z.Close()
}
