package startuplog

import (
	"os"
	"path/filepath"
	"strings"
)

// alteProtokolle sind alle Protokolle, die Wingvox bis 1.5.21 und Testversionen
// angelegt haben.
var alteProtokolle = []string{
	"wingvox-protokoll.txt", "wingvox-protokoll.alt", "wingvox-protokoll.txt.alt",
	"wingvox-fehler.txt", "wingvox-fehler.txt.alt",
	"spielmitschnitt.txt", "spielmitschnitt-[0-9]*.txt",
}

// LoescheAlteProtokolle entfernt Protokolle frueherer Versionen aus den
// genannten Ordnern und aus dem Benutzerordner. Was gerade noch die alte
// Programminstanz haelt, verschwindet beim naechsten Start.
func LoescheAlteProtokolle(ordner ...string) {
	for _, o := range ordner {
		if strings.TrimSpace(o) == "" {
			continue
		}
		for _, name := range alteProtokolle {
			loesche(o, name)
		}
	}
	basen := []string{os.Getenv("LOCALAPPDATA"), os.TempDir()}
	if cache, err := os.UserCacheDir(); err == nil {
		basen = append(basen, cache)
	}
	for _, b := range basen {
		if strings.TrimSpace(b) != "" {
			loesche(filepath.Join(b, "WingVox"), "startup.log")
			loesche(filepath.Join(b, "WingVox"), "startup.log.alt")
		}
	}
}

// loesche entfernt passende Dateien. Der Ordner selbst wird nicht als Muster gelesen.
func loesche(ordner, muster string) {
	eintraege, err := os.ReadDir(ordner)
	if err != nil {
		return
	}
	for _, e := range eintraege {
		if ok, _ := filepath.Match(muster, strings.ToLower(e.Name())); ok && e.Type().IsRegular() {
			_ = os.Remove(filepath.Join(ordner, e.Name()))
		}
	}
}
