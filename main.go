// Wingvox: lokales Werkzeug, das sich als MCP-Host mit dem
// eingebauten MCP-Server von Galaxy Unwritten verbindet und einen KI-Begleiter
// steuert. Paket C: native Windows-Oberflaeche (siehe gui_windows.go).
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"galaxyspar/internal/game"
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

// Rechtliche Hinweise: wortgleich in README.md und im Info-Dialog.
var VerantwortungsSaetze = []string{
	"Dieses Programm ist ein inoffizielles, kostenloses Hobby-Projekt. Es steht in keiner Verbindung zum Entwickler von Galaxy Unwritten oder zu den genannten KI-Anbietern und wird von diesen weder unterstuetzt noch empfohlen.",
	"Du nutzt das Programm auf eigene Verantwortung und verwendest ausschliesslich deinen eigenen API-Schluessel und dein eigenes Konto beim jeweiligen Anbieter.",
	"Es gelten die Nutzungsbedingungen des Spiels und des von dir gewaehlten KI-Anbieters. Bitte lies sie vor der Nutzung und halte sie ein.",
	"Alle Kosten und jeder Verbrauch von Guthaben oder Anfragen entstehen auf deinem eigenen Konto und gehen zu deinen Lasten. Der Autor erhaelt davon nichts und erstattet nichts.",
	"Das Programm wird ohne jede Gewaehrleistung bereitgestellt (siehe GNU-GPLv3-Lizenz). Der Autor haftet nicht fuer dein Handeln mit dem Programm; gesetzlich zwingende Haftung, zum Beispiel bei Vorsatz, bleibt unberuehrt.",
}

// version wird beim Windows-Build gesetzt (kann leer bleiben).
var version = "1.5.2"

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
	diagnose := flag.Bool("diagnose", false, "Ausfuehrliche Startdiagnose in startup.log schreiben")

	// Test-MCP-Server fuer den Selbsttest (wird von der eigenen .exe gestartet).
	// Muss VOR flag.Parse stehen, weil --fake-mcp kein regulaeres Flag ist.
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
	startuplog.Init(version)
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
