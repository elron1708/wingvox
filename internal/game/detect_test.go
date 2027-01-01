package game

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestParseLibraryFolders(t *testing.T) {
	neu := `"libraryfolders"
{
	"0"
	{
		"path"		"/home/test/.local/share/Steam"
		"label"		""
	}
	"1"
	{
		"path"		"D:\\SteamLibrary"
		"apps" { "5489350" "12345" }
	}
}`
	got := ParseLibraryFolders(neu)
	if len(got) != 2 {
		t.Fatalf("erwartet 2 Pfade, got %v", got)
	}
	if got[0] != filepath.Clean("/home/test/.local/share/Steam") {
		t.Errorf("Pfad 0 falsch: %q", got[0])
	}
	if !strings.HasSuffix(got[1], "SteamLibrary") {
		t.Errorf("Pfad 1 falsch: %q", got[1])
	}

	alt := `"LibraryFolders"
{
	"TimeNextStatsReport"		"123"
	"1"		"/mnt/spiele/SteamLibrary"
}`
	gotAlt := ParseLibraryFolders(alt)
	if len(gotAlt) != 1 || gotAlt[0] != filepath.Clean("/mnt/spiele/SteamLibrary") {
		t.Errorf("altes Format falsch: %v", gotAlt)
	}
}

func TestZerlegeBefehl(t *testing.T) {
	got := ZerlegeBefehl(`"C:\Program Files\Tool\tool.exe" pilot guide "Mein Helfer"`)
	want := []string{`C:\Program Files\Tool\tool.exe`, "pilot", "guide", "Mein Helfer"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q want %q", got, want)
	}
}

func TestErkenneMcpbPlaceholderUndEntryPoint(t *testing.T) {
	tmp := t.TempDir()
	gameDir := filepath.Join(tmp, "spiel")
	if err := os.MkdirAll(gameDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mcpb := filepath.Join(gameDir, "Helfer.mcpb")
	zf, err := os.Create(mcpb)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	manifest := `{
	  "manifest_version": "0.3",
	  "name": "Test",
	  "server": {
	    "type": "binary",
	    "entry_point": "bin/server",
	    "mcp_config": {
	      "command": "${__dirname}/bin/server",
	      "args": ["--x", "${__dirname}/data"],
	      "env": {"PFAD": "${__dirname}/env"}
	    }
	  }
	}`
	w, _ := zw.Create("manifest.json")
	_, _ = w.Write([]byte(manifest))
	w, _ = zw.Create("bin/server")
	_, _ = w.Write([]byte("#!/bin/sh\nexit 0\n"))
	_ = zw.Close()
	_ = zf.Close()

	basis := filepath.Join(tmp, "entpackt")
	l, err := ErkenneMcpb(mcpb, basis)
	if err != nil {
		t.Fatalf("ErkenneMcpb: %v", err)
	}
	entpackt := filepath.Join(basis, "Helfer")
	if l.Kind != KindMCPB {
		t.Errorf("Kind = %q", l.Kind)
	}
	if l.Command != filepath.Join(entpackt, "bin", "server") {
		t.Errorf("Command = %q", l.Command)
	}
	if len(l.Args) != 2 || l.Args[1] != filepath.Join(entpackt, "data") {
		t.Errorf("Args = %q", l.Args)
	}
	if l.Env["PFAD"] != filepath.Join(entpackt, "env") {
		t.Errorf("Env = %q", l.Env)
	}
}

func TestErkenneMcpbEntryPointOhneConfig(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Shell-Skript nur auf Linux/Unix")
	}
	tmp := t.TempDir()
	mcpb := filepath.Join(tmp, "NurEntry.mcpb")
	zf, _ := os.Create(mcpb)
	zw := zip.NewWriter(zf)
	w, _ := zw.Create("manifest.json")
	_, _ = w.Write([]byte(`{"server":{"entry_point":"start.sh"}}`))
	w, _ = zw.Create("start.sh")
	_, _ = w.Write([]byte("#!/bin/sh\nexit 0\n"))
	_ = zw.Close()
	_ = zf.Close()

	basis := filepath.Join(tmp, "aus")
	l, err := ErkenneMcpb(mcpb, basis)
	if err != nil {
		t.Fatalf("ErkenneMcpb: %v", err)
	}
	if l.Command != filepath.Join(basis, "NurEntry", "start.sh") {
		t.Errorf("Command = %q", l.Command)
	}
}

func TestDetectOhneAnschluss(t *testing.T) {
	dir := t.TempDir()
	_, err := Detect(dir, filepath.Join(dir, "aus"))
	var ue *UserError
	if !errors.As(err, &ue) {
		t.Fatalf("erwartet UserError, got %v", err)
	}
	if !strings.Contains(ue.Error(), "Was du jetzt tust") || ue.Jetzt == "" {
		t.Errorf("Meldung ohne Was-du-jetzt-tust: %v", ue)
	}
}

func TestDetectCLIFallback(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"liesmich.txt", "GalaxyModder.exe"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	l, err := Detect(dir, filepath.Join(dir, "aus"))
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if l.Kind != KindCLI || filepath.Base(l.Command) != "GalaxyModder.exe" {
		t.Fatalf("unerwartet: %+v", l)
	}
	r := l.Resolve("Stern")
	want := []string{"pilot", "guide", "Stern"}
	if !reflect.DeepEqual(r.Args, want) {
		t.Errorf("Args = %q want %q", r.Args, want)
	}
}

// So liegt die Erweiterung seit Spiel 1.1.3 auf der Platte.
func TestErweiterungVonSpiel113(t *testing.T) {
	spiel := t.TempDir()
	tief := filepath.Join(spiel, "GalaxyUnwritten", "Content", "Data", "AiPilot")
	if err := os.MkdirAll(tief, 0o755); err != nil {
		t.Fatal(err)
	}
	zf, err := os.Create(filepath.Join(tief, "Galaxy Unwritten AI pilot.mcpb"))
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	for name, inhalt := range map[string]string{
		"manifest.json":     `{"name":"galaxy-unwritten-pilot","server":{"type":"node","entry_point":"server/index.js","mcp_config":{"command":"node","args":["${__dirname}/server/index.js"]}}}`,
		"server/index.js":   "",
		"server/tools.json": `{"tools":[]}`,
	} {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(inhalt))
	}
	_ = zw.Close()
	_ = zf.Close()
	_ = os.WriteFile(filepath.Join(spiel, "gu_modder.exe"), []byte("x"), 0o755)

	t.Setenv("PATH", t.TempDir()) // kein Node.js auf dem PC
	aus := t.TempDir()
	l, err := Detect(spiel, aus)
	if err != nil {
		t.Fatal(err)
	}
	selbst, _ := os.Executable()
	ordner := filepath.Join(aus, "Galaxy_Unwritten_AI_pilot", "server")
	if l.Kind != KindMCPB || l.Command != selbst || !reflect.DeepEqual(l.Args, []string{"--spiel-anschluss", ordner}) {
		t.Fatalf("unerwartet: %+v", l)
	}

	_ = os.RemoveAll(filepath.Join(spiel, "GalaxyUnwritten"))
	l, err = Detect(spiel, aus)
	if err != nil || l.Kind != KindCLI || !reflect.DeepEqual(l.Args, []string{"mcp", "pilot"}) {
		t.Fatalf("gu_modder.exe: %+v, %v", l, err)
	}
}
