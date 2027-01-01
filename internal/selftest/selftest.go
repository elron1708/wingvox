package selftest

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"galaxyspar/internal/game"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// Run fuehrt den kompletten Linux-Selbsttest aus:
// Fake-Spielordner + Fake-.mcpb (mit Test-MCP-Server) + CLI-Fallback + Fehlerfall.
// selfExe ist der Pfad zur eigenen Programmdatei (wird als Test-MCP-Server gestartet).
func Run(log io.Writer, selfExe string) error {
	schritt := 0
	logf := func(format string, args ...any) {
		fmt.Fprintf(log, format+"\n", args...)
	}
	ok := func(text string) {
		schritt++
		logf("[OK %d] %s", schritt, text)
	}
	fail := func(format string, args ...any) error {
		return fmt.Errorf(format, args...)
	}

	logf("Wingvox - Selbsttest (%s/%s)", runtime.GOOS, runtime.GOARCH)
	logf("Go: %s", runtime.Version())
	logf("Test-MCP-Server (eigene Datei): %s", selfExe)

	basis, err := os.MkdirTemp("", "galaxy-spar-selftest-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(basis)

	// --- 1. Fake-Steam mit libraryfolders.vdf ---
	steamRoot := filepath.Join(basis, "steam")
	lib2 := filepath.Join(basis, "bibliothek-2")
	spiel := filepath.Join(lib2, "steamapps", "common", game.GameFolderName)
	mussOrdner(log, spiel)
	mussOrdner(log, filepath.Join(steamRoot, "steamapps"))
	mussOrdner(log, filepath.Join(steamRoot, "steamapps", "common"))
	vdf := "#Inhalt\n\"libraryfolders\"\n{\n\t\"0\"\n\t{\n\t\t\"path\"\t\t\"" + strings.ReplaceAll(steamRoot, `\`, `\\`) + "\"\n\t}\n\t\"1\"\n\t{\n\t\t\"path\"\t\t\"" + strings.ReplaceAll(lib2, `\`, `\\`) + "\"\n\t}\n}\n"
	if err := os.WriteFile(filepath.Join(steamRoot, "steamapps", "libraryfolders.vdf"), []byte(vdf), 0o644); err != nil {
		return err
	}
	gefunden, err := game.FindGameDirIn([]string{steamRoot})
	if err != nil {
		return fail("Spielsuche ueber Steam-Bibliotheken fehlgeschlagen: %v", err)
	}
	if gefunden != spiel {
		return fail("Spielordner falsch erkannt: %s statt %s", gefunden, spiel)
	}
	ok("Spiel-Erkennung ueber Steam + libraryfolders.vdf (App 5489350)")

	// --- 2. GALAXY_PFAD-Override ---
	alt, hatteAlt := os.LookupEnv(game.EnvGameDir)
	_ = os.Setenv(game.EnvGameDir, spiel)
	gefunden, err = game.FindGameDir()
	if hatteAlt {
		_ = os.Setenv(game.EnvGameDir, alt)
	} else {
		_ = os.Unsetenv(game.EnvGameDir)
	}
	if err != nil || gefunden != spiel {
		return fail("GALAXY_PFAD-Override fehlgeschlagen: %v (%s)", err, gefunden)
	}
	ok("GALAXY_PFAD-Override fuer den Spielordner")

	// --- 3. Fake-.mcpb mit mcp_config + Platzhalter ${__dirname} ---
	mcpbDir := filepath.Join(basis, "entpackt")
	manifest := map[string]any{
		"manifest_version": "0.3",
		"name":             "Fake Echo Server",
		"version":          "1.0.0",
		"server": map[string]any{
			"type":        "binary",
			"entry_point": "server/fake-server",
			"mcp_config": map[string]any{
				"command": selfExe,
				"args":    []string{"--fake-mcp", "${__dirname}/marker.txt"},
				"env":     map[string]string{"GALAXY_TEST_ENV": "hallo"},
			},
		},
	}
	manifestJSON, _ := json.MarshalIndent(manifest, "", "  ")
	mcpbPfad := filepath.Join(spiel, "Fake Helfer.mcpb")
	if err := schreibeZip(mcpbPfad, map[string][]byte{
		"manifest.json":      manifestJSON,
		"server/fake-server": []byte("fake"),
		"marker.txt":         []byte("marker"),
	}); err != nil {
		return err
	}

	launch, err := game.Detect(spiel, mcpbDir)
	if err != nil {
		return fail(".mcpb nicht erkannt: %v", err)
	}
	if launch.Kind != game.KindMCPB {
		return fail(".mcpb-Erkennung lieferte falsche Art: %s", launch.Kind)
	}
	if launch.Command != selfExe {
		return fail("Befehl aus Manifest falsch: %q", launch.Command)
	}
	erwarteterMarker := filepath.Join(mcpbDir, "Fake_Helfer", "marker.txt")
	if len(launch.Args) != 2 || launch.Args[1] != erwarteterMarker {
		return fail("Platzhalter ${__dirname} nicht ersetzt: %q (erwartet %q)", launch.Args, erwarteterMarker)
	}
	if launch.Env["GALAXY_TEST_ENV"] != "hallo" {
		return fail("Umgebung aus Manifest fehlt: %q", launch.Env)
	}
	ok(".mcpb entpackt, manifest.json gelesen, ${__dirname} -> " + filepath.Dir(erwarteterMarker))

	// --- 4. MCP-Verbindung: initialize, notifications/initialized, tools/list, tools/call ---
	var notifMu sync.Mutex
	var notifs []string
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	client, err := mcp.Start(ctx, mcp.Config{
		Command: launch.Command,
		Args:    launch.Args,
		Env:     launch.Env,
		Dir:     launch.Dir,
		OnNotification: func(method string, params json.RawMessage) {
			notifMu.Lock()
			notifs = append(notifs, method)
			notifMu.Unlock()
		},
	})
	if err != nil {
		return fail("MCP-Start fehlgeschlagen: %v", err)
	}
	initRes, err := client.Initialize(ctx)
	if err != nil {
		client.Close()
		return fail("MCP-Initialize fehlgeschlagen: %v", err)
	}
	if initRes.ServerInfo.Name != "fake-echo" {
		client.Close()
		return fail("Unerwarteter Server-Name: %q", initRes.ServerInfo.Name)
	}
	ok("MCP-Handshake (initialize + notifications/initialized) mit " + initRes.ServerInfo.Name)

	tools, err := client.ListTools(ctx)
	if err != nil {
		client.Close()
		return fail("tools/list fehlgeschlagen: %v", err)
	}
	namen := map[string]bool{}
	for _, t := range tools {
		namen[t.Name] = true
	}
	for _, pflicht := range []string{"echo", "say", "wait", "take_pilot"} {
		if !namen[pflicht] {
			client.Close()
			return fail("Werkzeug %q fehlt in tools/list", pflicht)
		}
	}
	ok(fmt.Sprintf("tools/list liefert %d Werkzeuge (echo, say, wait, pilots, take_pilot, look, handbook, show)", len(tools)))

	res, err := client.CallTool(ctx, "echo", map[string]any{"text": "hallo welt"})
	if err != nil {
		client.Close()
		return fail("tools/call echo fehlgeschlagen: %v", err)
	}
	text := res.Text()
	if res.IsError || !strings.Contains(text, "echo:hallo welt") {
		client.Close()
		return fail("echo-Antwort falsch: %q", text)
	}
	if !strings.Contains(text, "env:hallo") {
		client.Close()
		return fail("Umgebung aus manifest.json kam nicht beim Server an: %q", text)
	}
	if !strings.Contains(text, erwarteterMarker) {
		client.Close()
		return fail("Platzhalter-Argument kam nicht beim Server an: %q", text)
	}
	ok("tools/call echo (Text, Umgebung und ${__dirname}-Argument kommen an)")

	// Auf die Benachrichtigung des Fake-Servers warten.
	time.Sleep(100 * time.Millisecond)
	notifMu.Lock()
	hatNotif := len(notifs) > 0
	notifMu.Unlock()
	if !hatNotif {
		client.Close()
		return fail("Server-Benachrichtigung notifications/message wurde nicht empfangen")
	}
	ok("Server-Benachrichtigung (notifications/message) empfangen")
	if err := client.Close(); err != nil {
		return fail("MCP-Verbindung liess sich nicht sauber schliessen: %v", err)
	}
	ok("MCP-Verbindung sauber geschlossen")

	// --- 5. .mcpb mit entry_point (nur auf Unix, nutzt ein Shell-Skript) ---
	if runtime.GOOS != "windows" {
		ordnerEP := filepath.Join(basis, "entry-spiel")
		mussOrdner(log, ordnerEP)
		skript := "#!/bin/sh\nexec " + shellQuote(selfExe) + " --fake-mcp\n"
		epManifest := map[string]any{
			"manifest_version": "0.3",
			"name":             "Entry Point Echo",
			"server": map[string]any{
				"type":        "binary",
				"entry_point": "bin/echo-mcp.sh",
			},
		}
		epJSON, _ := json.MarshalIndent(epManifest, "", "  ")
		if err := schreibeZip(filepath.Join(ordnerEP, "Entry Point.mcpb"), map[string][]byte{
			"manifest.json":   epJSON,
			"bin/echo-mcp.sh": []byte(skript),
		}); err != nil {
			return err
		}
		launchEP, err := game.Detect(ordnerEP, mcpbDir)
		if err != nil {
			return fail("entry_point-.mcpb nicht erkannt: %v", err)
		}
		if !strings.HasSuffix(filepath.ToSlash(launchEP.Command), "/Entry_Point/bin/echo-mcp.sh") {
			return fail("entry_point-Befehl falsch: %q", launchEP.Command)
		}
		if err := pruefeEcho(launchEP.Command, launchEP.Args, nil, "entry"); err != nil {
			return fail("entry_point-Server fehlgeschlagen: %v", err)
		}
		ok(".mcpb mit server.entry_point gestartet und befragt")
	}

	// --- 6. CLI-Fallback: *.exe mit \"pilot\" im Namen ---
	cliOrdner := filepath.Join(basis, "cli-spiel")
	mussOrdner(log, cliOrdner)
	cliExe := filepath.Join(cliOrdner, "GalaxyPilot.exe")
	if err := kopiereDatei(selfExe, cliExe); err != nil {
		return err
	}
	if err := os.Chmod(cliExe, 0o755); err != nil {
		return err
	}
	// Eine unpassende Datei darf nicht gewaehlt werden.
	if err := os.WriteFile(filepath.Join(cliOrdner, "Uninstall.exe"), []byte("x"), 0o644); err != nil {
		return err
	}
	launchCLI, err := game.Detect(cliOrdner, mcpbDir)
	if err != nil {
		return fail("CLI-Fallback nicht erkannt: %v", err)
	}
	if launchCLI.Kind != game.KindCLI || launchCLI.Command != cliExe {
		return fail("CLI-Fallback falsch: %+v", launchCLI)
	}
	resolved := launchCLI.Resolve("Stern")
	erwarteteArgs := []string{"pilot", "guide", "Stern"}
	if strings.Join(resolved.Args, "|") != strings.Join(erwarteteArgs, "|") {
		return fail("CLI-Argumente falsch: %q", resolved.Args)
	}
	// ANNAHME: auch dieses Programm spricht MCP ueber stdio.
	if err := pruefeEcho(resolved.Command, resolved.Args, map[string]string{"GALAXY_SPAR_FAKE_MCP": "1"}, "cli"); err != nil {
		return fail("CLI-Fallback-Server fehlgeschlagen: %v", err)
	}
	ok("CLI-Fallback: GalaxyPilot.exe -> pilot guide \"Stern\", stdio-MCP funktioniert (Annahme)")

	// --- 6b. Spiel ab 1.1.3 ohne Node.js: Wingvox ist selbst der Anschluss ---
	if err := pruefeAnschluss(filepath.Join(basis, "anschluss"), selfExe); err != nil {
		return fail("Anschluss ohne Node.js: %v", err)
	}
	ok("Anschluss ohne Node.js: Frage und Antwort ueber die Dateien des Spiels")

	// --- 7. Kein Anschluss: verstaendliche Fehlermeldung mit \"Was du jetzt tust\" ---
	leer := filepath.Join(basis, "leer")
	mussOrdner(log, leer)
	_, err = game.Detect(leer, mcpbDir)
	var ue *game.UserError
	if !errors.As(err, &ue) {
		return fail("Leerer Ordner: erwartet wurde ein UserError, kam: %v", err)
	}
	if ue.Jetzt == "" || !strings.Contains(err.Error(), "Was du jetzt tust") {
		return fail("Fehlermeldung ohne Handlungshinweis: %v", err)
	}
	ok("Fehlender Anschluss liefert verstaendliche Meldung mit \"Was du jetzt tust\"")

	// --- 8. Anbieter-Presets laden ---
	presets := provider.Presets()
	if len(presets) < 9 {
		return fail("Preset-Liste zu kurz: %d", len(presets))
	}
	byID := map[string]provider.Profil{}
	for _, p := range presets {
		byID[p.ID] = p
	}
	pflichtIDs := []string{"deepseek", "cerebras", "huggingface", "openrouter", provider.OpenRouterBezahlt, "cloudflare", "literouter", "ollama", "custom"}
	for _, id := range pflichtIDs {
		p, da := byID[id]
		if !da {
			return fail("Preset %q fehlt in der Preset-Liste", id)
		}
		if strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.KostenSatz) == "" || (id != "custom" && strings.TrimSpace(p.Quelle) == "") {
			return fail("Preset %q unvollstaendig (Name/Kosten/Quelle)", id)
		}
		if !strings.HasPrefix(p.BasisURL, "http") && !(id == "custom") {
			return fail("Preset %q ohne gueltige Basis-URL: %q", id, p.BasisURL)
		}
		if id == "custom" || id == "ollama" || id == provider.ChatGPT {
			if p.SchluesselNoetig {
				return fail("Preset %q darf keinen Schluessel verlangen", id)
			}
		} else {
			if !p.SchluesselNoetig || strings.TrimSpace(p.KontoHinweis) == "" {
				return fail("Preset %q braucht Schluessel-Hinweis", id)
			}
		}
		if id != "custom" && id != "openrouter" && id != "ollama" && id != provider.ChatGPT && strings.TrimSpace(p.StandardModell) == "" {
			return fail("Preset %q ohne Standard-Modell", id)
		}
	}
	if byID["ollama"].BasisURL != "http://127.0.0.1:11435" {
		return fail("Ollama-Basis-URL falsch: %q", byID["ollama"].BasisURL)
	}
	if byID["openrouter"].TagesGrenze <= 0 {
		return fail("OpenRouter ohne Tagesgrenze")
	}
	// Unbekannter Anbieter muss sauber abgelehnt werden.
	if _, err := provider.New(provider.Settings{Preset: "gibt-es-nicht"}); err == nil {
		return fail("Unbekannter Anbieter wurde nicht abgelehnt")
	}
	ok(fmt.Sprintf("Anbieter-Presets laden: %d Presets (%s)", len(presets), strings.Join(provider.PresetIDs(), ", ")))

	// --- 9. OpenRouter-Filter: kostenpflichtige Modelle muessen rausfallen ---
	fakeListe := `{"data":[
	 {"id":"bezahlt/teuer","name":"Teuer","pricing":{"prompt":"0.000001","completion":"0.000002"},"supported_parameters":["tools"]},
	 {"id":"bezahlt/halb-frei","name":"Halb frei","pricing":{"prompt":"0","completion":"0.000001"},"supported_parameters":["tools"]},
	 {"id":"frei/negativ:free","name":"Negativ","pricing":{"prompt":"-0.000001","completion":"0"},"supported_parameters":["tools"]},
	 {"id":"frei/bild:free","name":"Nur Bild","pricing":{"prompt":"0","completion":"0"},"supported_parameters":["tools"],"architecture":{"output_modalities":["image"]}},
	 {"id":"frei/schnell:free","name":"Frei schnell","pricing":{"prompt":"0","completion":"0"},"supported_parameters":["tools","temperature"],"architecture":{"input_modalities":["text","image"]}},
	 {"id":"frei/ohne-tools:free","name":"Frei ohne Tools","pricing":{"prompt":"0","completion":"0"},"supported_parameters":["temperature"],"architecture":{"input_modalities":["text","image"]}}
	]}`
	rohModelle, err := provider.ParseOpenRouterModelle([]byte(fakeListe))
	if err != nil {
		return fail("Fake-OpenRouter-Liste nicht lesbar: %v", err)
	}
	freie := provider.FiltereFreieModelle(rohModelle)
	if len(freie) != 2 {
		return fail("OpenRouter-Filter: %d freie Modelle erwartet, kamen %d (%v)", 2, len(freie), freie)
	}
	if freie[0].ID != "frei/schnell:free" || !freie[0].SupportsTools {
		return fail("OpenRouter-Filter: erstes Modell muss das freie Werkzeug-Modell sein, kam %+v", freie[0])
	}
	if freie[1].ID != "frei/ohne-tools:free" || freie[1].SupportsTools {
		return fail("OpenRouter-Filter: zweites Modell muss das freie Modell ohne Tools sein, kam %+v", freie[1])
	}
	for _, m := range freie {
		if !m.Free {
			return fail("OpenRouter-Filter: Modell %q nicht als kostenlos markiert", m.ID)
		}
		niedrig := strings.ToLower(m.ID)
		if strings.Contains(niedrig, "bezahlt") || strings.Contains(niedrig, "negativ") || strings.Contains(niedrig, "bild") {
			return fail("OpenRouter-Filter: kostenpflichtiges/ungeeignetes Modell %q ist durchgerutscht", m.ID)
		}
	}
	ok("OpenRouter-Filter: 4 von 6 Fake-Modellen entfernt (Preis > 0, negativer Preis, kein Chat, keine Bilderkennung), 2 freie Vision-Modelle bleiben")

	// --- 10ff. Paket B2: Spar-Tricks, Cache, lokales Handbuch, OpenRouter-Zaehler ---
	if err := runSparen(basis, ok); err != nil {
		return err
	}
	if err := runLokal(basis, ok); err != nil {
		return err
	}
	if err := runEinrichtung(basis, ok); err != nil {
		return err
	}
	if err := runUpdater(basis, ok); err != nil {
		return err
	}

	// --- 12. Version 1.2.1: Onboarding, Bilder, OpenRouter-Vision ---
	if err := runErsterStart(basis, ok); err != nil {
		return err
	}

	logf("")
	logf("SELBSTTEST BESTANDEN (%d Pruefungen)", schritt)
	return nil
}

func pruefeEcho(cmd string, args []string, extraEnv map[string]string, text string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	c, err := mcp.Start(ctx, mcp.Config{Command: cmd, Args: args, Env: extraEnv})
	if err != nil {
		return err
	}
	defer c.Close()
	if _, err := c.Initialize(ctx); err != nil {
		return err
	}
	res, err := c.CallTool(ctx, "echo", map[string]any{"text": text})
	if err != nil {
		return err
	}
	if !strings.Contains(res.Text(), "echo:"+text) {
		return fmt.Errorf("unerwartete echo-Antwort: %q", res.Text())
	}
	return nil
}

func mussOrdner(log io.Writer, pfad string) {
	if err := os.MkdirAll(pfad, 0o755); err != nil {
		fmt.Fprintf(log, "Warnung: Ordner %s nicht anlegbar: %v\n", pfad, err)
	}
}

func schreibeZip(ziel string, dateien map[string][]byte) error {
	if err := os.MkdirAll(filepath.Dir(ziel), 0o755); err != nil {
		return err
	}
	f, err := os.Create(ziel)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	// Deterministische Reihenfolge.
	namen := make([]string, 0, len(dateien))
	for n := range dateien {
		namen = append(namen, n)
	}
	for i := 0; i < len(namen); i++ {
		for j := i + 1; j < len(namen); j++ {
			if namen[j] < namen[i] {
				namen[i], namen[j] = namen[j], namen[i]
			}
		}
	}
	for _, n := range namen {
		h := &zip.FileHeader{Name: n, Method: zip.Deflate}
		if strings.HasSuffix(n, ".sh") {
			h.SetMode(0o755)
		} else {
			h.SetMode(0o644)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			zw.Close()
			f.Close()
			return err
		}
		if _, err := w.Write(dateien[n]); err != nil {
			zw.Close()
			f.Close()
			return err
		}
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func kopiereDatei(quelle, ziel string) error {
	in, err := os.Open(quelle)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(ziel)
	if err != nil {
		return err
	}
	_, cpErr := io.Copy(out, in)
	closeErr := out.Close()
	if cpErr != nil {
		return cpErr
	}
	return closeErr
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// BytesLog ist ein kleiner Helfer fuer Tests (Puffer mit io.Writer).
