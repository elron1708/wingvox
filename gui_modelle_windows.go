package main

import (
	"errors"
	"strings"

	"galaxyspar/internal/config"
	"galaxyspar/internal/lokal"
	"galaxyspar/internal/startuplog"
	"galaxyspar/internal/webui"
)

// geladeneModelle nennt die Modelle im Wingvox-Ordner mit Groesse und Aufgabe.
func (w *webFenster) geladeneModelle() (any, error) {
	var cfg config.Config
	if err := w.imFenster(func() { cfg = w.a.cfg }); err != nil {
		return nil, err
	}
	liste, err := lokal.GeladeneModelle()
	if err != nil {
		return nil, errors.New(w.a.t("Die geladenen Modelle ließen sich nicht lesen: %v", err))
	}
	return webModelle(cfg, liste), nil
}

// loescheModell entfernt ein Modell, solange es niemand benutzt.
func (w *webFenster) loescheModell(id string) (any, error) {
	a := w.a
	belegt, sprache := false, ""
	id = strings.TrimSpace(id)
	if err := w.imFenster(func() {
		belegt = a.istAktiv() || a.starting || a.stopping || a.busyLokal || a.testLaeuft
		sprache = a.aktuSprache()
		if !belegt {
			// Haelt auch alles andere auf, was die Dateien brauchen koennte.
			a.busyLokal, a.lokalProzent, a.lokalText = true, 0, a.t("Das Modell wird gelöscht …")
		}
	}); err != nil {
		return nil, err
	}
	if belegt {
		return nil, errors.New(a.t("Trenne zuerst die Crew und warte, bis kein Modell mehr geladen oder getestet wird."))
	}
	// Ein laufendes Ollama haelt die Dateien fest.
	a.lokalInst.Stop()
	frei, err := lokal.LoescheModell(id)
	_ = w.imFenster(func() {
		a.busyLokal, a.lokalText = false, ""
		a.lokalModelleGeprueft, a.installierteLokalModelle = false, nil
	})
	if err != nil {
		startuplog.Error("Modell löschen: %v", err)
		return nil, errors.New(a.t("Das Modell ließ sich nicht löschen. Vielleicht benutzt es noch ein anderes Programm. Starte Wingvox neu und versuche es noch einmal."))
	}
	text := a.t("Modell gelöscht, %s GB sind frei.", gigabyte(frei, sprache))
	if lokal.LiegtAuchBeiOllama(id) {
		text = a.t("Modell aus dem Wingvox-Ordner gelöscht. Eine Kopie liegt noch im gemeinsamen Ordner von Ollama. Die lässt Wingvox liegen, weil auch andere Programme sie benutzen können.")
	}
	return text, nil
}

// ladefrage nennt, was fuer dieses Modell aus dem Internet kaeme.
func (w *webFenster) ladefrage(m lokal.Modell) (any, error) {
	_, err := lokal.FindeOllamaProgramm()
	ollamaDa, da := err == nil, lokal.ModelleAufPlatte()
	f := webui.Ladefrage{Laden: []webui.Ladeteil{}}
	return &f, w.imFenster(func() {
		for _, d := range lokal.Downloads(m, lokal.EmpfehlungFuer(w.a.grakaDaten()).Modell, da, ollamaDa) {
			f.Laden = append(f.Laden, webui.Ladeteil{Was: w.a.t(d.Was), Quelle: d.Quelle, Groesse: gigabyte(int64(d.GB*1e9), w.a.aktuSprache()) + " GB"})
		}
	})
}
