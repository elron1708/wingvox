// Package protokoll schreibt die Protokolleintraege zusaetzlich in eine Datei
// neben dem Programm (wingvox-protokoll.txt) und rotiert sie bei 1 MB.
// Zugangsdaten (API-Schluessel, Tokens) werden vor dem Schreiben entfernt.
package protokoll

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	// DateiName ist der Name der Protokolldatei im Programmordner.
	DateiName = "wingvox-protokoll.txt"
	// MaxGroesse ist die Groesse, ab der die Datei rotiert wird (1 MB).
	MaxGroesse int64 = 1024 * 1024
	// MaxEintrag begrenzt einen einzelnen Eintrag, damit kein Riesenblock
	// (z. B. ein kompletter Modelltext) die Datei unlesbar macht.
	MaxEintrag = 16 * 1024
)

var (
	mu             sync.Mutex
	geheimMuster   = regexp.MustCompile(`(?i)(sk-[a-z0-9_-]{8,}|AIza[0-9A-Za-z_-]{12,}|gsk_[a-z0-9_-]{8,}|xai-[a-z0-9_-]{8,}|hf_[a-z0-9_-]{8,}|gh[pousr]_[a-z0-9]{8,}|(?:Bearer|Basic)\s+[A-Za-z0-9._~+/=-]{8,})`)
	zuweisMuster   = regexp.MustCompile(`(?i)\b(api[_-]?key|authorization|schluessel|schlüssel|token|secret)\b(["']?\s*[:=]\s*)("[^"]*"|'[^']*'|\S+)`)
	geheimErsatz   = "[bewusst nicht protokolliert]"
	rotationSuffix = ".alt"
)

// Pfad liefert den Standardpfad der Protokolldatei neben der Programmdatei.
func Pfad(programmOrdner string) string {
	return filepath.Join(programmOrdner, DateiName)
}

// Bereinige entfernt Zugangsdaten aus einer Protokollzeile.
func Bereinige(text string) string {
	text = geheimMuster.ReplaceAllString(text, geheimErsatz)
	return zuweisMuster.ReplaceAllStringFunc(text, func(treffer string) string {
		if strings.Contains(treffer, geheimErsatz) {
			return treffer
		}
		return zuweisMuster.ReplaceAllString(treffer, "${1}${2}"+geheimErsatz)
	})
}

// Logger schreibt Protokollzeilen in eine Datei. Der Nullwert ist nicht
// benutzbar; nutze Neu.
type Logger struct {
	pfad string
}

// Neu legt einen Logger fuer die angegebene Datei an.
func Neu(pfad string) *Logger {
	return &Logger{pfad: pfad}
}

// Pfad liefert den Dateipfad des Loggers.
func (l *Logger) Pfad() string {
	if l == nil {
		return ""
	}
	return l.pfad
}

// Schreibe haengt eine Zeile mit Zeitstempel an die Protokolldatei an.
// Vor dem Schreiben wird geprueft, ob die Datei sonst groesser als 1 MB
// wuerde; dann wird sie nach wingvox-protokoll.alt rotiert.
func (l *Logger) Schreibe(zeile string) error {
	if l == nil || strings.TrimSpace(l.pfad) == "" {
		return nil
	}
	zeile = strings.TrimRight(zeile, "\r\n")
	if len(zeile) > MaxEintrag {
		gekappt := zeile[:MaxEintrag]
		for len(gekappt) > 0 && !utf8.ValidString(gekappt) {
			gekappt = gekappt[:len(gekappt)-1]
		}
		zeile = gekappt + " …"
	}
	zeile = Bereinige(zeile)
	eintrag := fmt.Sprintf("%s %s\n", time.Now().Format("2006-01-02 15:04:05"), zeile)

	mu.Lock()
	defer mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(l.pfad), 0o755); err != nil {
		return err
	}
	if groesse, err := dateiGroesse(l.pfad); err == nil && groesse > 0 && groesse+int64(len(eintrag)) > MaxGroesse {
		if err := rotiere(l.pfad); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(l.pfad, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, werr := f.WriteString(eintrag)
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}

func dateiGroesse(pfad string) (int64, error) {
	st, err := os.Stat(pfad)
	if err != nil {
		return 0, err
	}
	return st.Size(), nil
}

func rotiere(pfad string) error {
	rot := strings.TrimSuffix(pfad, ".txt") + rotationSuffix
	_ = os.Remove(rot)
	return os.Rename(pfad, rot)
}

// Lies liest den Inhalt der Protokolldatei (fuer Tests und Erste Hilfe).
func Lies(pfad string) (string, error) {
	mu.Lock()
	defer mu.Unlock()
	b, err := os.ReadFile(pfad)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	return string(b), nil
}

// LetzteZeilen liefert die letzten n Zeilen der Protokolldatei.
func LetzteZeilen(pfad string, n int) (string, error) {
	inhalt, err := Lies(pfad)
	if err != nil || n <= 0 {
		return inhalt, err
	}
	zeilen := strings.Split(strings.TrimRight(inhalt, "\n"), "\n")
	if len(zeilen) > n {
		zeilen = zeilen[len(zeilen)-n:]
	}
	return strings.Join(zeilen, "\n"), nil
}
