package lokal

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Geladen ist ein Modell im Wingvox-Ordner mit dem Platz, den es belegt.
type Geladen struct {
	ID    string
	Bytes int64
}

// Qwen4ID steht fuer den Ordner KI/Qwen4, den Ollama nicht kennt.
const Qwen4ID = "qwen4-35b"

// verzeichnet ist ein Modell mit den Dateien, aus denen es besteht.
type verzeichnet struct {
	id, pfad string
	quelle   bool // von Hugging Face geladen, daraus entsteht erst das Modell von Wingvox
	gewichte string
	teile    map[string]int64
}

// verzeichnisse liest alle Modelle der Ablage. Ist auch nur eines nicht lesbar,
// gibt es einen Fehler: Sonst koennten beim Loeschen dessen Dateien mitgehen.
func verzeichnisse(ablage string) (alle []verzeichnet, err error) {
	for _, o := range manifestOrdner {
		bibliothek := filepath.ToSlash(filepath.Join(filepath.Base(filepath.Dir(o)), "library")) + "/"
		wurzel := filepath.Join(ablage, strings.SplitN(filepath.ToSlash(o), "/", 2)[0])
		err := filepath.WalkDir(wurzel, func(pfad string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			if d.IsDir() || strings.HasSuffix(pfad, ".teil") {
				return nil
			}
			roh, err := os.ReadFile(pfad)
			if err != nil {
				return err
			}
			type teil struct {
				Digest string `json:"digest"`
				Size   int64  `json:"size"`
			}
			var m struct {
				Config teil   `json:"config"`
				Layers []teil `json:"layers"`
			}
			if err := json.Unmarshal(roh, &m); err != nil {
				return err
			}
			rel, err := filepath.Rel(wurzel, pfad)
			if err != nil {
				return err
			}
			name := filepath.ToSlash(rel)
			i := strings.LastIndex(name, "/")
			if i < 0 {
				return nil
			}
			v := verzeichnet{pfad: pfad, id: strings.TrimPrefix(name[:i], bibliothek) + ":" + name[i+1:], quelle: !strings.HasPrefix(name, bibliothek), teile: map[string]int64{}}
			groesste := int64(-1)
			for _, t := range append(m.Layers, m.Config) {
				datei := strings.Replace(t.Digest, ":", "-", 1)
				if datei == "" || datei != filepath.Base(datei) {
					continue
				}
				v.teile[datei] = t.Size
				if t.Size > groesste {
					groesste, v.gewichte = t.Size, datei
				}
			}
			alle = append(alle, v)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return alle, nil
}

// zugehoerig sind die Verzeichnisse, die mit dem Modell verschwinden: seine
// eigenen und die Quelle, aus der es entstand, wenn kein anderes sie braucht.
func zugehoerig(alle []verzeichnet, id string) (weg, bleibt []verzeichnet) {
	gewichte, gebraucht := map[string]bool{}, map[string]bool{}
	for _, v := range alle {
		if v.id == id {
			gewichte[v.gewichte] = true
		} else if !v.quelle {
			gebraucht[v.gewichte] = true
		}
	}
	for _, v := range alle {
		if v.id == id || v.quelle && gewichte[v.gewichte] && !gebraucht[v.gewichte] {
			weg = append(weg, v)
		} else {
			bleibt = append(bleibt, v)
		}
	}
	return weg, bleibt
}

// GeladeneModelle nennt die Modelle im Wingvox-Ordner. Was nur in der
// gemeinsamen Ablage von Ollama liegt, gehoert nicht Wingvox und fehlt hier.
func GeladeneModelle() (out []Geladen, err error) {
	if ordner := eigeneModelle(); ordner != "" {
		alle, err := verzeichnisse(ordner)
		if err != nil {
			return nil, err
		}
		benannt := map[string]bool{}
		for _, v := range alle {
			if !v.quelle {
				benannt[v.gewichte] = true
			}
		}
		for _, v := range alle {
			if v.quelle && benannt[v.gewichte] || slices.ContainsFunc(out, func(g Geladen) bool { return g.ID == v.id }) {
				continue
			}
			g := Geladen{ID: v.id}
			for datei := range v.teile {
				if st, err := os.Stat(filepath.Join(ordner, "blobs", datei)); err == nil {
					g.Bytes += st.Size()
				}
			}
			out = append(out, g)
		}
	}
	if n := groesseVon(qwen4Teile()); n > 0 {
		out = append(out, Geladen{ID: Qwen4ID, Bytes: n})
	}
	slices.SortFunc(out, func(a, b Geladen) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

// LoescheModell entfernt ein Modell aus dem Wingvox-Ordner und sagt, wie viel
// Platz dort frei wurde. Dateien, die ein anderes Modell braucht, bleiben.
func LoescheModell(id string) (frei int64, err error) {
	if id == Qwen4ID {
		teile := qwen4Teile()
		frei = groesseVon(teile)
		for _, t := range teile {
			err = errors.Join(err, os.RemoveAll(t))
		}
		return frei - groesseVon(teile), err
	}
	ordner := eigeneModelle()
	if ordner == "" {
		return 0, fs.ErrNotExist
	}
	alle, err := verzeichnisse(ordner)
	if err != nil {
		return 0, err
	}
	weg, bleibt := zugehoerig(alle, id)
	if len(weg) == 0 {
		return 0, fs.ErrNotExist
	}
	dateien := map[string]bool{}
	for _, v := range weg {
		for d := range v.teile {
			dateien[d] = true
		}
	}
	for _, v := range bleibt {
		for d := range v.teile {
			delete(dateien, d)
		}
	}
	// Zuerst die grossen Dateien: Ist eine noch in Benutzung, bleibt das
	// Verzeichnis stehen und das Loeschen laesst sich wiederholen.
	for d := range dateien {
		pfad := filepath.Join(ordner, "blobs", d)
		st, serr := os.Stat(pfad)
		if serr != nil {
			continue
		}
		if rerr := os.Remove(pfad); rerr != nil {
			err = errors.Join(err, rerr)
			continue
		}
		frei += st.Size()
	}
	if err != nil {
		return frei, err
	}
	for _, v := range weg {
		err = errors.Join(err, os.Remove(v.pfad))
		_ = os.Remove(filepath.Dir(v.pfad)) // nur wenn leer
	}
	return frei, err
}

// LiegtAuchBeiOllama: In der gemeinsamen Ablage von Ollama gibt es dasselbe
// Modell. Wingvox loescht dort nichts.
func LiegtAuchBeiOllama(id string) bool {
	return eigeneModelle() != "" && ModellVorhanden(modelleIn(alteModelle()), id)
}

// qwen4Teile sind Modell, Programme und der frueher erprobte Beschleuniger njae. Das mitgelieferte Profil
// und das Protokoll der Messung bleiben liegen.
func qwen4Teile() (teile []string) {
	ordner := Qwen4Ordner()
	if ordner == "" {
		return nil
	}
	for _, muster := range []string{"*.gguf", "*.teil", "njae", "njae-*.zip", "Programm-*", "Sparprogramm-*", "wenig-arbeitsspeicher.txt"} {
		treffer, _ := filepath.Glob(filepath.Join(ordner, muster))
		teile = append(teile, treffer...)
	}
	return teile
}

func groesseVon(pfade []string) (n int64) {
	for _, p := range pfade {
		_ = filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				if i, err := d.Info(); err == nil {
					n += i.Size()
				}
			}
			return nil
		})
	}
	return n
}
