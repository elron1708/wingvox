// lizenzen schreibt die vollstaendigen Lizenztexte von allem, was in der
// Wingvox.exe steckt, in eine Datei. Die Lizenzen verlangen, dass ihre Texte dem
// fertigen Programm beiliegen. Nach jeder Aenderung an go.mod ausfuehren:
//
//	go run ./tools/lizenzen
package main

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const ziel = "internal/webui/seite/LIZENZEN.txt"

const kopf = `Wingvox / Lizenzen und Copyright-Hinweise / licences and copyright notices

Wingvox steht unter der GNU GPL Version 3 (Text ganz unten).
Wingvox is licensed under the GNU GPL version 3 (full text at the bottom).
Quelltext / source code: https://github.com/elron1708/wingvox

Wingvox ist ein inoffizielles Hobby-Projekt. Alle fremden Produktnamen gehören ihren Inhabern.
Wingvox is an unofficial hobby project. All product names belong to their owners.

Nicht in Wingvox enthalten, nur auf Knopfdruck geladen /
not part of Wingvox, downloaded only when you ask for it:
- Ollama, MIT, https://github.com/ollama/ollama
- Qwen3 4B und Qwen3.5 4B, Apache-2.0, https://huggingface.co/Qwen
- NVIDIA Nemotron 3.5 Bolt E4B und E2B, OpenMDW-1.1, https://openmdw.ai/license/1-1/
  auf Basis von / based on Google Gemma 4, Apache-2.0
- NVIDIA Nemotron 3.5 Lightning 30B, OpenMDW-1.1, https://openmdw.ai/license/1-1/
- Google Gemma 4 12B, Apache-2.0, https://huggingface.co/google
- Qwen4 35B-A3B, Apache-2.0, https://huggingface.co/unsloth

Die folgenden Teile stecken in der Wingvox.exe /
the following components are part of Wingvox.exe:
`

func main() {
	log.SetFlags(0)
	var aus bytes.Buffer
	aus.WriteString(kopf)
	teil := func(name, datei string) {
		b, err := os.ReadFile(datei)
		if err != nil {
			log.Fatal(err)
		}
		text := strings.TrimSpace(strings.ReplaceAll(string(b), "\r\n", "\n"))
		fmt.Fprintf(&aus, "\n%s\n%s\n\n%s\n", strings.Repeat("=", 72), name, text)
	}
	goroot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		log.Fatal(err)
	}
	teil("Go (Programmiersprache und Standardbibliothek)", filepath.Join(strings.TrimSpace(string(goroot)), "LICENSE"))

	for _, m := range module() {
		// Unterordner koennen eigene Lizenzen haben.
		_ = filepath.WalkDir(m.ordner, func(pfad string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasPrefix(strings.ToUpper(d.Name()), "LICENSE") {
				unter, _ := filepath.Rel(m.ordner, filepath.Dir(pfad))
				teil(strings.TrimSuffix(m.name+"/"+filepath.ToSlash(unter), "/."), pfad)
			}
			return nil
		})
	}
	teil("Wingvox Funk (Schrift), verkleinerte und umbenannte Fassung von / reduced and renamed version of Saira Semi Condensed", "internal/webui/seite/SCHRIFT-OFL.txt")
	teil("Squadron (Abläufe für Aufträge, Rückkehr nach dem Kampf und Gesprächspartner sind daraus abgeleitet) / derived in part from https://github.com/iladin/galaxy-unwritten-squadron", "tools/lizenzen/SQUADRON-LICENSE.txt")
	teil("Wingvox", "LICENSE")
	if err := os.WriteFile(ziel, aus.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
}

type modul struct{ name, ordner string }

// module liefert die fremden Module, die im Windows-Programm landen.
func module() (liste []modul) {
	cmd := exec.Command("go", "list", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Dir}}{{end}}{{end}}", ".")
	cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0")
	b, err := cmd.Output()
	if err != nil {
		log.Fatal(err)
	}
	da := map[string]bool{}
	for _, z := range strings.Split(string(b), "\n") {
		if name, ordner, ok := strings.Cut(strings.TrimSpace(z), "\t"); ok && !da[name] {
			da[name] = true
			liste = append(liste, modul{name, ordner})
		}
	}
	sort.Slice(liste, func(i, j int) bool { return liste[i].name < liste[j].name })
	return liste
}
