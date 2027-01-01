package game

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"galaxyspar/internal/anschluss"
)

// Manifest-Bausteine einer .mcpb-Datei (ZIP mit manifest.json).
// Wir lesen tolerant: server.mcp_config oder mcp_config auf oberster Ebene,
// und wenn dort kein Befehl steht, entry_point.
type manifestDoc struct {
	Name      string             `json:"name"`
	Version   string             `json:"version"`
	Server    manifestServer     `json:"server"`
	MCPConfig *manifestMCPConfig `json:"mcp_config"`
}

type manifestServer struct {
	Type       string             `json:"type"`
	EntryPoint string             `json:"entry_point"`
	MCPConfig  *manifestMCPConfig `json:"mcp_config"`
}

type manifestMCPConfig struct {
	Command json.RawMessage            `json:"command"`
	Args    []json.RawMessage          `json:"args"`
	Env     map[string]json.RawMessage `json:"env"`
}

// EntpackeMcpb entpackt eine .mcpb-Datei (ZIP) sicher in zielOrdner.
// Schreibgeschuetzte oder boesartige Pfade (mit "..") werden abgelehnt.
func EntpackeMcpb(mcpbPfad, zielOrdner string) error {
	zr, err := zip.OpenReader(mcpbPfad)
	if err != nil {
		return fmt.Errorf("Datei ist kein lesbares ZIP-Archiv: %w", err)
	}
	defer zr.Close()

	if err := os.RemoveAll(zielOrdner); err != nil {
		return fmt.Errorf("alter Entpack-Ordner laesst sich nicht leeren: %w", err)
	}
	if err := os.MkdirAll(zielOrdner, 0o755); err != nil {
		return fmt.Errorf("Entpack-Ordner laesst sich nicht anlegen: %w", err)
	}
	zielAbs, err := filepath.Abs(zielOrdner)
	if err != nil {
		return err
	}
	const maxEintragGroesse = 512 << 20
	const maxGesamtGroesse = 1 << 30
	var gesamt uint64
	for _, f := range zr.File {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if name == "" || strings.HasSuffix(name, "/") {
			continue
		}
		if strings.HasPrefix(name, "__MACOSX/") {
			continue
		}
		clean := filepath.Clean(filepath.FromSlash(name))
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return fmt.Errorf("Archiv enthaelt unsicheren Pfad: %s", f.Name)
		}
		ziel := filepath.Join(zielAbs, clean)
		if !strings.HasPrefix(ziel, zielAbs+string(filepath.Separator)) {
			return fmt.Errorf("Archiv enthaelt unsicheren Pfad: %s", f.Name)
		}
		if err := os.MkdirAll(filepath.Dir(ziel), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("Archiv-Eintrag %s laesst sich nicht lesen: %w", f.Name, err)
		}
		mode := f.Mode()
		if mode == 0 {
			mode = 0o644
		}
		// Ausfuehrbare Dateien (auch unter Linux) ausfuehrbar machen.
		ext := strings.ToLower(filepath.Ext(clean))
		if ext == ".exe" || ext == ".com" || ext == ".sh" || ext == ".bat" || ext == ".cmd" || ext == ".py" {
			mode |= 0o111
		}
		mode &= 0o777
		if mode&0o600 == 0 {
			mode |= 0o600
		}
		out, err := os.OpenFile(ziel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
		if err != nil {
			rc.Close()
			return err
		}
		if f.UncompressedSize64 > maxEintragGroesse || gesamt+f.UncompressedSize64 > maxGesamtGroesse {
			_ = out.Close()
			_ = rc.Close()
			return fmt.Errorf("Archiv-Eintrag %s ist zu gross", f.Name)
		}
		geschrieben, copyErr := io.Copy(out, io.LimitReader(rc, maxEintragGroesse+1))
		gesamt += uint64(geschrieben)
		if copyErr == nil && (geschrieben > maxEintragGroesse || gesamt > maxGesamtGroesse) {
			copyErr = fmt.Errorf("Archiv-Eintrag %s ist zu gross", f.Name)
		}
		closeErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			_ = os.Remove(ziel)
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		// Rechte setzen (OpenFile-Modus wird durch umask beeinflusst).
		if mode&0o111 != 0 {
			_ = os.Chmod(ziel, mode|0o111)
		}
	}
	return nil
}

// StandardEntpackBasis liefert den Ordner, in den .mcpb-Erweiterungen entpackt werden.
func StandardEntpackBasis() string {
	if cache, err := os.UserCacheDir(); err == nil && cache != "" {
		return filepath.Join(cache, "Wingvox", "mcpb")
	}
	return filepath.Join(os.TempDir(), "Wingvox", "mcpb")
}

// Platzhalter ersetzen: ${__dirname} und $__dirname werden zum Entpack-Ordner.
func ersetzePlatzhalter(s, entpackOrdner string) string {
	r := strings.NewReplacer(
		"${__dirname}", entpackOrdner,
		"$__dirname", entpackOrdner,
		"${__DIRNAME}", entpackOrdner,
	)
	out := r.Replace(s)
	// Unter Windows native Trennzeichen auch hinter dem Platzhalter verwenden,
	// damit z. B. ${__dirname}/data zu einem gueltigen Windows-Pfad wird.
	if filepath.Separator != '/' {
		out = strings.ReplaceAll(out, entpackOrdner+"/", entpackOrdner+string(filepath.Separator))
	}
	return out
}

// ZerlegeBefehl teilt eine Befehlszeile in Argumente, wobei doppelte
// Anfuehrungszeichen beruecksichtigt werden.
func ZerlegeBefehl(s string) []string {
	var teile []string
	var cur strings.Builder
	inQuote := false
	hatInhalt := false
	for _, r := range s {
		switch {
		case r == '"':
			inQuote = !inQuote
			hatInhalt = true
		case (r == ' ' || r == '\t') && !inQuote:
			if hatInhalt {
				teile = append(teile, cur.String())
				cur.Reset()
				hatInhalt = false
			}
		default:
			cur.WriteRune(r)
			hatInhalt = true
		}
	}
	if hatInhalt {
		teile = append(teile, cur.String())
	}
	return teile
}

func rawToString(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var v any
	if json.Unmarshal(raw, &v) == nil {
		switch t := v.(type) {
		case float64:
			if t == float64(int64(t)) {
				return fmt.Sprintf("%d", int64(t))
			}
			return fmt.Sprintf("%v", t)
		case bool:
			if t {
				return "true"
			}
			return "false"
		default:
			b, _ := json.Marshal(v)
			return string(b)
		}
	}
	return trimmed
}

func befehlAusRaw(raw json.RawMessage, entpackOrdner string) ([]string, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	var teile []string
	var s string
	if json.Unmarshal(raw, &s) == nil {
		ersetzt := ersetzePlatzhalter(s, entpackOrdner)
		// Wenn der ganze Text ein existierender Pfad ist, nicht zerlegen.
		// filepath.Clean vereinheitlicht Schraegstriche unter Windows.
		if info, err := os.Stat(ersetzt); err == nil && !info.IsDir() {
			teile = []string{filepath.Clean(ersetzt)}
		} else {
			teile = ZerlegeBefehl(ersetzt)
		}
		if len(teile) == 0 {
			return nil, errors.New("mcp_config.command ist leer")
		}
		teile[0] = loeseProgrammPfad(teile[0], entpackOrdner)
		return teile, nil
	}
	var liste []json.RawMessage
	if json.Unmarshal(raw, &liste) == nil && len(liste) > 0 {
		for _, item := range liste {
			t := ersetzePlatzhalter(rawToString(item), entpackOrdner)
			teile = append(teile, t)
		}
		teile[0] = loeseProgrammPfad(teile[0], entpackOrdner)
		return teile, nil
	}
	return nil, fmt.Errorf("mcp_config.command hat unbekanntes Format: %s", trimmed)
}

// loeseProgrammPfad macht relative Pfade (mit Schraegstrich oder Punkt) absolut
// auf den Entpack-Ordner. Reine Befehlsnamen wie "node" bleiben unveraendert.
func loeseProgrammPfad(cmd, entpackOrdner string) string {
	if cmd == "" || filepath.IsAbs(cmd) {
		return cmd
	}
	if strings.ContainsAny(cmd, `/\`) || strings.HasPrefix(cmd, ".") {
		return filepath.Join(entpackOrdner, filepath.FromSlash(cmd))
	}
	// Liegt eine Datei dieses Namens direkt im Entpack-Ordner, nehmen wir sie.
	kandidat := filepath.Join(entpackOrdner, cmd)
	if info, err := os.Stat(kandidat); err == nil && !info.IsDir() {
		return kandidat
	}
	return cmd
}

// PruefeBefehlExistiert liefert einen verstaendlichen Fehler, wenn der Befehl
// nicht gestartet werden kann.
func PruefeBefehlExistiert(cmd string) error {
	if cmd == "" {
		return errors.New("Befehl ist leer")
	}
	if strings.ContainsAny(cmd, `/\`) || filepath.IsAbs(cmd) {
		info, err := os.Stat(cmd)
		if err != nil {
			return fmt.Errorf("Datei nicht gefunden: %s", cmd)
		}
		if info.IsDir() {
			return fmt.Errorf("Pfad ist ein Ordner, keine Programmdatei: %s", cmd)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
			return fmt.Errorf("Datei ist nicht ausfuehrbar: %s", cmd)
		}
		return nil
	}
	if _, err := exec.LookPath(cmd); err != nil {
		return fmt.Errorf("Programm nicht gefunden im Suchpfad: %s", cmd)
	}
	return nil
}

func pythonBefehl() string {
	for _, k := range []string{"python3", "python"} {
		if _, err := exec.LookPath(k); err == nil {
			return k
		}
	}
	return ""
}

// ErkenneMcpb entpackt eine .mcpb-Datei und baut daraus einen Start-Befehl.
func ErkenneMcpb(mcpbPfad, entpackBasis string) (Launch, error) {
	basisName := strings.TrimSuffix(filepath.Base(mcpbPfad), filepath.Ext(mcpbPfad))
	basisName = sichererOrdnername(basisName)
	entpackOrdner := filepath.Join(entpackBasis, basisName)
	if err := EntpackeMcpb(mcpbPfad, entpackOrdner); err != nil {
		return Launch{}, fmt.Errorf(".mcpb-Datei %s liess sich nicht entpacken: %w", filepath.Base(mcpbPfad), err)
	}
	manifestPfad := filepath.Join(entpackOrdner, "manifest.json")
	daten, err := os.ReadFile(manifestPfad)
	if err != nil {
		return Launch{}, fmt.Errorf("manifest.json fehlt in %s", filepath.Base(mcpbPfad))
	}
	var doc manifestDoc
	if err := json.Unmarshal(daten, &doc); err != nil {
		return Launch{}, fmt.Errorf("manifest.json in %s ist nicht lesbar: %w", filepath.Base(mcpbPfad), err)
	}
	cfg := doc.Server.MCPConfig
	if cfg == nil && doc.MCPConfig != nil {
		cfg = doc.MCPConfig
	}

	launch := Launch{
		Kind:   KindMCPB,
		Dir:    entpackOrdner,
		Source: mcpbPfad,
		Name:   doc.Name,
	}
	if cfg != nil {
		teile, err := befehlAusRaw(cfg.Command, entpackOrdner)
		if err != nil {
			return Launch{}, err
		}
		if len(teile) > 0 {
			launch.Command = teile[0]
			launch.Args = append(launch.Args, teile[1:]...)
			for _, a := range cfg.Args {
				launch.Args = append(launch.Args, ersetzePlatzhalter(rawToString(a), entpackOrdner))
			}
			if len(cfg.Env) > 0 {
				launch.Env = map[string]string{}
				for k, v := range cfg.Env {
					launch.Env[k] = ersetzePlatzhalter(rawToString(v), entpackOrdner)
				}
			}
		}
	}
	if eigen, ok := ohneNode(launch, doc.Server.EntryPoint); ok {
		return eigen, nil
	}
	if launch.Command == "" && strings.TrimSpace(doc.Server.EntryPoint) != "" {
		ep := ersetzePlatzhalter(strings.TrimSpace(doc.Server.EntryPoint), entpackOrdner)
		ep = filepath.FromSlash(ep)
		if !filepath.IsAbs(ep) {
			ep = filepath.Join(entpackOrdner, ep)
		}
		if info, err := os.Stat(ep); err != nil || info.IsDir() {
			return Launch{}, fmt.Errorf("entry_point %q wurde in %s nicht gefunden", doc.Server.EntryPoint, filepath.Base(mcpbPfad))
		}
		ext := strings.ToLower(filepath.Ext(ep))
		switch ext {
		case ".js", ".mjs", ".cjs":
			if _, err := exec.LookPath("node"); err != nil {
				return Launch{}, fmt.Errorf("entry_point %q ist ein Node.js-Skript, aber Node.js wurde nicht gefunden", doc.Server.EntryPoint)
			}
			launch.Command = "node"
			launch.Args = []string{ep}
		case ".py":
			py := pythonBefehl()
			if py == "" {
				return Launch{}, fmt.Errorf("entry_point %q ist ein Python-Skript, aber Python wurde nicht gefunden", doc.Server.EntryPoint)
			}
			launch.Command = py
			launch.Args = []string{ep}
		default:
			if runtime.GOOS != "windows" {
				if err := os.Chmod(ep, 0o755); err != nil {
					return Launch{}, fmt.Errorf("entry_point %q ist nicht ausfuehrbar: %w", doc.Server.EntryPoint, err)
				}
			}
			launch.Command = ep
		}
	}
	if launch.Command == "" {
		return Launch{}, fmt.Errorf("weder mcp_config.command noch server.entry_point in %s verwendet werden", filepath.Base(mcpbPfad))
	}
	if runtime.GOOS != "windows" && strings.ContainsAny(launch.Command, `/\`) {
		// Mitgelieferte Server-Skripte aus dem Archiv sollen startbar sein, auch
		// wenn das ZIP keinen Unix-Ausfuehrbarkeitsbit mitbringt.
		if info, err := os.Stat(launch.Command); err == nil && !info.IsDir() && info.Mode().Perm()&0o111 == 0 {
			_ = os.Chmod(launch.Command, info.Mode().Perm()|0o111)
		}
	}
	if err := PruefeBefehlExistiert(launch.Command); err != nil {
		return Launch{}, fmt.Errorf("Server-Befehl aus %s nicht nutzbar: %w", filepath.Base(mcpbPfad), err)
	}
	return launch, nil
}

// ohneNode: Die Erweiterung des Spiels ist seit 1.1.3 ein Node-Skript. Die
// wenigsten Spieler haben Node.js, dann uebernimmt Wingvox die Verbindung selbst.
func ohneNode(l Launch, einstieg string) (Launch, bool) {
	skript := strings.TrimSpace(ersetzePlatzhalter(einstieg, l.Dir))
	if skript == "" || l.Command != "" && l.Command != "node" && l.Command != "node.exe" {
		return l, false
	}
	switch strings.ToLower(filepath.Ext(skript)) {
	case ".js", ".mjs", ".cjs":
	default:
		return l, false
	}
	if _, err := exec.LookPath("node"); err == nil {
		return l, false
	}
	if skript = filepath.FromSlash(skript); !filepath.IsAbs(skript) {
		skript = filepath.Join(l.Dir, skript)
	}
	ordner := filepath.Dir(skript)
	if info, err := os.Stat(filepath.Join(ordner, anschluss.WerkzeugDatei)); err != nil || info.IsDir() {
		return l, false
	}
	selbst, err := os.Executable()
	if err != nil {
		return l, false
	}
	l.Command, l.Args = selbst, []string{anschluss.Schalter, ordner}
	return l, true
}

func sichererOrdnername(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "mcpb"
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := b.String()
	if len(out) > 60 {
		out = out[:60]
	}
	return out
}
