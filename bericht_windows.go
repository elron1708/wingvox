package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"galaxyspar/internal/companion"
	"galaxyspar/internal/provider"
)

// speichereBericht legt die Datei neben Wingvox ab und zeigt sie im Explorer.
func (w *webFenster) speichereBericht(ohneNamen bool) (any, error) {
	a := w.a
	var text, ordner string
	err := w.imFenster(func() {
		c := a.cfg
		p, _ := provider.Preset(c.Anbieter)
		kopf := []string{"Wingvox " + a.version + ", Windows " + runtime.GOARCH + ", " + time.Now().Format("02.01.2006 15:04"),
			a.t("KI der Crew: %s, Modell %s", a.t(p.Name), c.Modell)}
		if c.Anbieter == "ollama" {
			kopf = append(kopf, a.t("Kontext: %d Token", provider.LokalerKontext(c.GrakaSchonen == "leise")))
		}
		if c.StorytellerAktiv {
			kopf = append(kopf, a.t("Storyteller an, eigener Dienst: %s, Modell %s", c.ErzaehlerAnbieter, c.ErzaehlerModell))
		} else {
			kopf = append(kopf, a.t("Storyteller aus"))
		}
		if gb, bekannt := a.grakaDaten(); bekannt {
			kopf = append(kopf, a.t("Grafikkarte mit %d GB", gb))
		}
		logs := append([]companion.LogEntry(nil), a.letzteLogs...)
		if a.hatSnap {
			logs = append(logs, a.aktSnap.Protokoll...)
		}
		for _, g := range a.guiLogs {
			logs = append(logs, companion.LogEntry{Zeit: g.Am, Art: "wingvox", Text: g.Text})
		}
		text = berichtText(a.t, kopf, logs, append([]string{c.BegleiterName}, c.Weitere[:]...), ohneNamen)
		ordner = filepath.Dir(a.cfgPath)
	})
	if err != nil {
		return nil, err
	}
	pfad := filepath.Join(ordner, berichtName(time.Now()))
	if err := os.WriteFile(pfad, []byte("\ufeff"+text), 0o600); err != nil {
		return nil, errors.New(a.t("Der Bericht ließ sich nicht speichern: %v", err))
	}
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + pfad + `"`}
	weich(cmd.Start())
	return a.t("Gespeichert: %s. Lies die Datei durch, bevor du sie weitergibst.", filepath.Base(pfad)), nil
}
