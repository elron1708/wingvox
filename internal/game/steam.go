package game

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"galaxyspar/internal/winproc"
)

const (
	// GameFolderName ist der Ordnername in steamapps/common.
	GameFolderName = "Galaxy Unwritten"
	// SteamStart oeffnet das Spiel ueber Steam (App-Nummer laut Steam-Shop).
	SteamStart = "steam://rungameid/5489350"
	// EnvGameDir ueberschreibt die automatische Spielsuche (fuer Tests und Hand-Eingabe).
	EnvGameDir = "GALAXY_PFAD"
	// EnvSteamDir ist ein optionaler Override fuer den Steam-Stammordner (Tests).
	EnvSteamDir = "GALAXY_STEAM_PFAD"
)

// GameDirError liefert die freundliche Meldung, wenn kein Spielordner gefunden wurde.
func GameDirError() *UserError {
	return &UserError{
		Titel: "Spielordner nicht gefunden.",
		Was:   "Ich konnte den Ordner von Galaxy Unwritten nicht automatisch finden. Vielleicht ist das Spiel nicht installiert oder Steam liegt an einem anderen Ort.",
		Jetzt: "Gib den Spielordner von Hand ein. Öffne in Steam das Spiel, klicke auf das Zahnrad und dann auf \"Installationsdateien\" -> \"Durchsuchen\". Kopiere den angezeigten Ordner (endet auf \"Galaxy Unwritten\").",
	}
}

// DefaultSteamRoots liefert die ueblichen Steam-Ordner des jeweiligen Betriebssystems.
func DefaultSteamRoots() []string {
	var roots []string
	add := func(p string) {
		if strings.TrimSpace(p) == "" {
			return
		}
		roots = append(roots, filepath.Clean(p))
	}
	if override := strings.TrimSpace(os.Getenv(EnvSteamDir)); override != "" {
		add(override)
	}
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		if p := os.Getenv("ProgramFiles(x86)"); p != "" {
			add(filepath.Join(p, "Steam"))
		}
		if p := os.Getenv("ProgramFiles"); p != "" {
			add(filepath.Join(p, "Steam"))
		}
		if p := os.Getenv("SystemDrive"); p != "" {
			add(filepath.Join(p+`\`, "Steam"))
		}
		if p := registrySteamPath(); p != "" {
			add(p)
		}
	case "darwin":
		if home != "" {
			add(filepath.Join(home, "Library", "Application Support", "Steam"))
		}
	default: // Linux und aehnliche Systeme
		if home != "" {
			add(filepath.Join(home, ".steam", "steam"))
			add(filepath.Join(home, ".steam", "root"))
			add(filepath.Join(home, ".local", "share", "Steam"))
			add(filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", ".local", "share", "Steam"))
			add(filepath.Join(home, "snap", "steam", "common", ".local", "share", "Steam"))
		}
		if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
			add(filepath.Join(xdg, "Steam"))
		}
	}
	return roots
}

// registrySteamPath liest den Steam-Pfad aus der Windows-Registry (nur Windows).
func registrySteamPath() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	cmd := exec.Command("reg", "query", `HKCU\Software\Valve\Steam`, "/v", "SteamPath")
	winproc.Hide(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	// Zeile: "    SteamPath    REG_SZ    C:/Program Files (x86)/Steam"
	for _, zeile := range strings.Split(string(out), "\n") {
		if !strings.Contains(zeile, "SteamPath") || !strings.Contains(zeile, "REG_SZ") {
			continue
		}
		teile := strings.SplitN(zeile, "REG_SZ", 2)
		if len(teile) != 2 {
			continue
		}
		p := strings.TrimSpace(teile[1])
		if p != "" {
			return filepath.FromSlash(p)
		}
	}
	return ""
}

var (
	reVdfPath     = regexp.MustCompile(`(?i)"path"\s+"([^"]+)"`)
	reVdfAltEntry = regexp.MustCompile(`(?m)^\s*"[0-9]+"\s+"([^"]+)"`)
)

// ParseLibraryFolders liest die Bibliotheks-Pfade aus einer libraryfolders.vdf.
// Unterstuetzt das neue Format ("path" "..." ) und das alte Format ("1" "...").
func ParseLibraryFolders(inhalt string) []string {
	var pfade []string
	gesehen := map[string]bool{}
	add := func(roh string) {
		p := vdfUnescape(roh)
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		p = filepath.Clean(filepath.FromSlash(p))
		schluessel := strings.ToLower(p)
		if !gesehen[schluessel] {
			gesehen[schluessel] = true
			pfade = append(pfade, p)
		}
	}
	treffer := reVdfPath.FindAllStringSubmatch(inhalt, -1)
	for _, t := range treffer {
		add(t[1])
	}
	if len(treffer) == 0 {
		for _, t := range reVdfAltEntry.FindAllStringSubmatch(inhalt, -1) {
			add(t[1])
		}
	}
	return pfade
}

func vdfUnescape(s string) string {
	s = strings.ReplaceAll(s, `\\`, `\`)
	s = strings.ReplaceAll(s, `\/`, `/`)
	return s
}

// SteamLibraries liefert alle Bibliotheksordner einer Steam-Installation
// (die Installation selbst plus die Pfade aus libraryfolders.vdf).
func SteamLibraries(steamRoot string) []string {
	root := filepath.Clean(steamRoot)
	var libs []string
	gesehen := map[string]bool{}
	add := func(p string) {
		if p == "" {
			return
		}
		p = filepath.Clean(p)
		info, err := os.Stat(p)
		if err != nil || !info.IsDir() {
			return
		}
		k := strings.ToLower(p)
		if !gesehen[k] {
			gesehen[k] = true
			libs = append(libs, p)
		}
	}
	add(root)
	for _, name := range []string{"libraryfolders.vdf"} {
		vdf := filepath.Join(root, "steamapps", name)
		daten, err := os.ReadFile(vdf)
		if err != nil {
			continue
		}
		for _, p := range ParseLibraryFolders(string(daten)) {
			add(p)
		}
	}
	return libs
}

// FindGameDirIn sucht das Spiel in den angegebenen Steam-Stammordnern.
func FindGameDirIn(steamRoots []string) (string, error) {
	for _, root := range steamRoots {
		if info, err := os.Stat(root); err != nil || !info.IsDir() {
			continue
		}
		for _, lib := range SteamLibraries(root) {
			common := filepath.Join(lib, "steamapps", "common")
			if dir := findDirCaseInsensitive(common, GameFolderName); dir != "" {
				return dir, nil
			}
		}
	}
	return "", GameDirError()
}

// FindGameDir sucht den Spielordner: zuerst per GALAXY_PFAD, danach ueber Steam.
func FindGameDir() (string, error) {
	if override := strings.TrimSpace(os.Getenv(EnvGameDir)); override != "" {
		p := filepath.Clean(override)
		info, err := os.Stat(p)
		if err != nil || !info.IsDir() {
			return "", &UserError{
				Titel: "Der eingestellte Spielordner existiert nicht.",
				Was:   "Der Pfad aus der Umgebungsvariable GALAXY_PFAD wurde nicht gefunden: " + p,
				Jetzt: "Prüfe den Pfad oder entferne GALAXY_PFAD. Alternativ gib den Spielordner in der Oberfläche von Hand ein.",
				Grund: err,
			}
		}
		return p, nil
	}
	return FindGameDirIn(DefaultSteamRoots())
}

// findDirCaseInsensitive sucht einen Unterordner ohne Ruecksicht auf Gross-/Kleinschreibung.
func findDirCaseInsensitive(parent, name string) string {
	direkt := filepath.Join(parent, name)
	if info, err := os.Stat(direkt); err == nil && info.IsDir() {
		return direkt
	}
	eintraege, err := os.ReadDir(parent)
	if err != nil {
		return ""
	}
	for _, e := range eintraege {
		if e.IsDir() && strings.EqualFold(e.Name(), name) {
			return filepath.Join(parent, e.Name())
		}
	}
	return ""
}
