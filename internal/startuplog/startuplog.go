// Package startuplog schreibt ein fruehes, dauerhaftes Start- und
// Fehlerprotokoll. Hauptpfad unter Windows ist %LOCALAPPDATA%\WingVox\startup.log;
// Fehler landen zusaetzlich in wingvox-fehler.txt neben der Programmdatei.
package startuplog

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const maxLogBytes = 1 << 20 // 1 MiB, danach Rotation nach .alt

var (
	mu       sync.Mutex
	dateiMu  sync.Mutex
	logPfad  string
	errPfad  string
	version  string
	diagnose bool
)

// Init richtet das Protokoll ein. Es ist mehrfach aufrufbar; der erste
// erfolgreiche Aufruf bestimmt die Pfade. Fehler werden immer auf stderr
// gespiegelt und nie als Panik nach oben getragen.
func Init(ver string) {
	mu.Lock()
	defer mu.Unlock()
	version = ver
	if logPfad != "" {
		return
	}
	kandidaten := []string{}
	if local := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); local != "" {
		kandidaten = append(kandidaten, filepath.Join(local, "WingVox", "startup.log"))
	} else if cache, err := os.UserCacheDir(); err == nil && strings.TrimSpace(cache) != "" {
		kandidaten = append(kandidaten, filepath.Join(cache, "WingVox", "startup.log"))
	}
	kandidaten = append(kandidaten, filepath.Join(os.TempDir(), "WingVox", "startup.log"))
	for _, p := range kandidaten {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			continue
		}
		f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			continue
		}
		_ = f.Close()
		logPfad = p
		break
	}
	if exe, err := os.Executable(); err == nil {
		errPfad = filepath.Join(filepath.Dir(exe), "wingvox-fehler.txt")
	}
}

// SetDiagnose aktiviert ausfuehrliche Schrittprotokolle (-diagnose).
func SetDiagnose(an bool) {
	mu.Lock()
	diagnose = an
	mu.Unlock()
}

func DiagnoseAktiv() bool {
	mu.Lock()
	defer mu.Unlock()
	return diagnose
}

// Path liefert den tatsaechlich verwendeten Protokollpfad.
func Path() string {
	mu.Lock()
	defer mu.Unlock()
	return logPfad
}

// ErrorPath liefert den Pfad der Fehlerdatei neben der Programmdatei.
func ErrorPath() string {
	mu.Lock()
	defer mu.Unlock()
	return errPfad
}

var geheimMuster = []*regexp.Regexp{
	regexp.MustCompile(`(?i)((?:bearer|basic)\s+)[A-Za-z0-9._\-+/=]+`),
	regexp.MustCompile(`(?i)((?:api[_-]?key|schluessel|schlüssel|token|secret|authorization)\b["']?\s*[=:]\s*)("[^"]*"|'[^']*'|[^\s"',;]+)`),
	regexp.MustCompile(`AIza[0-9A-Za-z_\-]{12,}`),
	regexp.MustCompile(`sk-[A-Za-z0-9_\-]{8,}`),
	regexp.MustCompile(`gsk_[A-Za-z0-9_\-]{8,}`),
	regexp.MustCompile(`xai-[A-Za-z0-9_\-]{8,}`),
	regexp.MustCompile(`hf_[A-Za-z0-9_\-]{8,}`),
	regexp.MustCompile(`gh[pousr]_[A-Za-z0-9]{8,}`),
}

// Redact entfernt typische Schluesselwerte aus einer Logzeile.
func Redact(s string) string {
	for i, re := range geheimMuster {
		if i < 2 {
			s = re.ReplaceAllString(s, "${1}<redigiert>")
		} else {
			s = re.ReplaceAllString(s, "<redigiert>")
		}
	}
	return s
}

func schreibeZeile(datei, zeile string) error {
	if strings.TrimSpace(datei) == "" {
		return nil
	}
	if len(zeile) > 64<<10 {
		teil := zeile[:64<<10]
		for len(teil) > 0 && !utf8.ValidString(teil) {
			teil = teil[:len(teil)-1]
		}
		zeile = teil + " …\n"
	}
	dateiMu.Lock()
	defer dateiMu.Unlock()
	if st, err := os.Stat(datei); err == nil && st.Size() > maxLogBytes {
		_ = os.Remove(datei + ".alt")
		_ = os.Rename(datei, datei+".alt")
	}
	f, err := os.OpenFile(datei, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(zeile)
	return err
}

func schreibe(level, format string, args ...any) {
	mu.Lock()
	lp := logPfad
	ep := errPfad
	ver := version
	diag := diagnose
	mu.Unlock()

	text := Redact(fmt.Sprintf(format, args...))
	text = strings.ReplaceAll(text, "\r", " ")
	text = strings.ReplaceAll(text, "\n", " ")
	if level == "STEP" && !diag {
		return
	}
	zeile := fmt.Sprintf("%s [%s] %s\n", time.Now().Format("2006-01-02 15:04:05.000"), level, text)
	if lp == "" {
		if ver == "" {
			fmt.Fprint(os.Stderr, zeile)
		}
		return
	}
	if err := schreibeZeile(lp, zeile); err != nil {
		fmt.Fprint(os.Stderr, zeile)
	}
	if level == "ERROR" && ep != "" {
		_ = schreibeZeile(ep, zeile)
	}
}

// Log schreibt eine normale Startmeldung.
func Log(format string, args ...any) { schreibe("INFO", format, args...) }

// Warn schreibt eine Warnung.
func Warn(format string, args ...any) { schreibe("WARN", format, args...) }

// Error schreibt einen Fehler in startup.log und wingvox-fehler.txt.
func Error(format string, args ...any) { schreibe("ERROR", format, args...) }

// Step schreibt eine Diagnose-Zwischenmeldung (nur mit -diagnose).
func Step(format string, args ...any) { schreibe("STEP", format, args...) }

// LogSystem schreibt Version, Betriebssystem und Startzeit.
func LogSystem(ver string, start time.Time) {
	Init(ver)
	Log("=== Wingvox Start === Version=%s OS=%s/%s Go=%s Zeit=%s PID=%d",
		ver, runtime.GOOS, runtime.GOARCH, runtime.Version(), start.Format(time.RFC3339), os.Getpid())
	Log("Protokollpfad=%s Fehlerdatei=%s Diagnose=%v", Path(), ErrorPath(), DiagnoseAktiv())
}

// Version liefert die beim Init gesetzte Version.
func Version() string {
	mu.Lock()
	defer mu.Unlock()
	return version
}

// SafeGo startet eine Funktion als Goroutine und faengt Paniken ab.
func SafeGo(name string, fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				buf := make([]byte, 16*1024)
				n := runtime.Stack(buf, true)
				LogPanic(name, r, buf[:n])
				FehlerDialog("Wingvox hat einen internen Fehler festgestellt und ein Protokoll geschrieben.", fmt.Errorf("%v", r))
			}
		}()
		fn()
	}()
}

// Recover faengt eine Panik ab, protokolliert sie und zeigt optional einen Dialog.
func Recover(name string, dialog bool) {
	if r := recover(); r != nil {
		buf := make([]byte, 32*1024)
		n := runtime.Stack(buf, true)
		LogPanic(name, r, buf[:n])
		if dialog {
			FehlerDialog("Wingvox hat einen internen Fehler festgestellt und ein Protokoll geschrieben.", fmt.Errorf("%v", r))
		}
	}
}

// LogError schreibt einen Fehler und zeigt zusaetzlich einen sichtbaren Dialog,
// sofern showDialog true ist.
func LogError(err error, kontext string) {
	if err == nil {
		return
	}
	if kontext == "" {
		Error("%v", err)
	} else {
		Error("%s: %v", kontext, err)
	}
}

// LogPanic protokolliert eine Panik samt Stacktrace.
func LogPanic(kontext string, r any, stack []byte) {
	Error("PANIK %s: %v\n%s", kontext, r, strings.TrimSpace(string(stack)))
}

// Errorf ist die Formatier-Variante von Error.
func Errorf(format string, args ...any) { schreibe("ERROR", format, args...) }

// Diagnosef schreibt eine ausfuehrliche Schrittmeldung (nur mit -diagnose).
func Diagnosef(format string, args ...any) { schreibe("STEP", format, args...) }
