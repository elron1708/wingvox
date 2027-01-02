// Wingvox: lokales Werkzeug, das sich als MCP-Host mit dem
// eingebauten MCP-Server von Galaxy Unwritten verbindet und einen KI-Begleiter
// steuert. Die Oberflaeche beginnt in gui_windows.go.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"galaxyspar/internal/anschluss"
	"galaxyspar/internal/game"
	"galaxyspar/internal/protokoll"
	"galaxyspar/internal/selftest"
	"galaxyspar/internal/startuplog"
)

// Zentrale Anzeige-Namen des Programms.
const (
	// AppName ist der zentrale Programmname.
	AppName = "Wingvox"
	// AppUntertitel ist die Info-Zeile unter dem Namen.
	AppUntertitel = "KI-Begleiter für Galaxy Unwritten (inoffiziell)"
)

// version wird beim Windows-Build gesetzt (kann leer bleiben).
var version = "1.5.32"

// mitschneiden ist nur in Testversionen gesetzt, am besten auf deren Namen:
// -ldflags "-X main.mitschneiden=test7". Er steht dann auch im Fenster.
// Dann schreibt Wingvox mit, was es vom Spiel bekommt (internal/mitschnitt).
var mitschneiden = ""

func testName() string {
	if strings.HasPrefix(mitschneiden, "test") {
		return mitschneiden
	}
	return ""
}

func fensterTitel() string {
	if t := testName(); t != "" {
		return AppName + " " + version + " (" + t + ")"
	}
	return AppName
}

func main() {
	selftestFlag := flag.Bool("selftest", false, "Linux-Selbsttest mit Fake-Spielordner und Test-MCP-Server ausfuehren")
	leerlaufFlag := flag.Bool("leerlauf", false, "Messmodus: begleiter wartet blockierend am Fake-MCP-Server (fuer Leerlauf-Messung)")
	gameFlag := flag.String("game", "", "Spielordner von Hand angeben (ueberschreibt die automatische Suche)")
	logDatei := flag.String("selftest-log", "selbsttest.log", "Logdatei fuer den Selbsttest")
	diagnose := flag.Bool("diagnose", false, "Ausfuehrliche Startdiagnose, nur in Testversionen")

	// Test-MCP-Server fuer den Selbsttest (wird von der eigenen .exe gestartet).
	// Muss VOR flag.Parse stehen, weil --fake-mcp kein regulaeres Flag ist.
	if len(os.Args) == 3 && os.Args[1] == anschluss.Schalter {
		// Wingvox startet sich selbst als Anschluss ans Spiel, wenn Node.js fehlt.
		if err := anschluss.Laufe(os.Args[2], os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	for _, a := range os.Args[1:] {
		if a == "--fake-mcp" || a == "-fake-mcp" {
			if err := selftest.FakeServer(os.Stdin, os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		}
	}
	if os.Getenv("GALAXY_SPAR_FAKE_MCP") == "1" {
		if err := selftest.FakeServer(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	flag.Parse()

	if *selftestFlag {
		selfExe, err := os.Executable()
		if err != nil {
			fmt.Fprintln(os.Stderr, "Eigene Programmdatei nicht gefunden:", err)
			os.Exit(1)
		}
		datei, err := os.Create(*logDatei)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Logdatei nicht anlegbar:", err)
			os.Exit(1)
		}
		schreib := io.MultiWriter(os.Stdout, datei)
		runErr := selftest.Run(schreib, selfExe)
		if runErr != nil {
			fmt.Fprintf(schreib, "\nSELBSTTEST FEHLGESCHLAGEN: %v\n", runErr)
		}
		datei.Close()
		if runErr != nil {
			os.Exit(1)
		}
		return
	}

	startzeit := time.Now()
	// Bei Nutzern schreibt Wingvox keine Protokolldateien. Nur Testversionen und
	// der Starttest auf GitHub schalten sie ein.
	if mitschneiden != "" || os.Getenv("WINGVOX_STARTTEST") == "1" {
		protokoll.Einschalten()
		startuplog.Init()
	}
	startuplog.SetDiagnose(*diagnose)
	startuplog.LogSystem(version, startzeit)
	if *diagnose {
		startuplog.Log("Diagnosemodus aktiv; Args=%d", len(os.Args))
	}

	if *leerlaufFlag {
		selfExe, err := os.Executable()
		if err != nil {
			fmt.Fprintln(os.Stderr, "Eigene Programmdatei nicht gefunden:", err)
			os.Exit(1)
		}
		if err := selftest.RunLeerlauf(selfExe, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	if *gameFlag != "" {
		if err := os.Setenv(game.EnvGameDir, *gameFlag); err != nil {
			startuplog.Errorf("Spielordner-Umgebungsvariable konnte nicht gesetzt werden: %v", err)
		}
		startuplog.Log("Spielordner per Flag gesetzt: %s", *gameFlag)
	}

	code := runGUI(version)
	startuplog.Log("Prozess beendet mit Exit-Code %d", code)
	os.Exit(code)
}
