package main

import (
	"context"
	"errors"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/kitest"
	"galaxyspar/internal/lokal"
	"galaxyspar/internal/provider"
	"galaxyspar/internal/startuplog"
	"galaxyspar/internal/webui"
)

// So gross ist das Spiel spaeter, wenn es beim Verbinden noch nicht laeuft.
const (
	spielKarteGB = 9.0
	spielRAMGB   = 14.0
)

// starteQwen4 misst, was das Spiel uebrig laesst, und stellt Qwen4 danach ein.
func (a *app) starteQwen4(ctx context.Context) error {
	if !lokal.Qwen4Da() {
		return errors.New(a.t("Qwen4 ist noch nicht ganz heruntergeladen."))
	}
	a.qwen4.Stop()
	a.lokalInst.Stop()
	a.erzInst.Stop()
	karte, ram, vulkan, ok := lokal.FreierSpeicher()
	if !ok {
		return errors.New(a.t("Neben dem Spiel ist zu wenig Arbeitsspeicher für Qwen4 frei."))
	}
	if !lokal.SpielLaeuft() {
		karte, ram = karte-spielKarteGB, ram-spielRAMGB
	}
	p := lokal.PlaneQwen4(karte, ram, vulkan)
	startuplog.Log("Qwen4: Karte %.1f GB, Arbeitsspeicher %.1f GB frei, Plan %+v", karte, ram, p)
	if !p.Geht {
		return errors.New(a.t("Neben dem Spiel ist zu wenig Arbeitsspeicher für Qwen4 frei."))
	}
	if p.Langsam() {
		a.ui(func() {
			a.protokolliere("%s", a.t("Auf diesem PC ist gerade wenig Speicher frei. Qwen4 antwortet darum langsamer: Die erste Antwort kann Minuten dauern, weitere meist 10 bis 30 Sekunden."))
		})
	}
	a.ui(func() { a.protokolliere("%s", a.t("Qwen4 wird geladen. Das dauert bis zu zwei Minuten …")) })
	ctx, ende := context.WithTimeout(ctx, 4*time.Minute)
	defer ende()
	return a.qwen4.Start(ctx, p)
}

// mitQwen4 liefert die Einstellungen fuer diese Runde: Qwen4, oder das kleine
// Modell, wenn Qwen4 auf diesem PC gerade nicht passt.
func (a *app) mitQwen4(ctx context.Context, cfg config.Config) config.Config {
	if !istQwen4(cfg) {
		return cfg
	}
	err := a.starteQwen4(ctx)
	if err == nil {
		return qwen4Runde(cfg)
	}
	if ctx.Err() == nil {
		startuplog.Error("Qwen4: %v", err)
		a.ui(func() { a.protokolliere("%s", a.t("%s Diese Runde übernimmt Nemotron.", err.Error())) })
	}
	gb, bekannt := a.grakaDaten()
	cfg.Modell = lokal.EmpfehlungFuer(gb, bekannt).Modell.ID
	return cfg
}

// fragQwen4 prueft das Modell ausserhalb einer Runde und raeumt es wieder weg.
func (a *app) fragQwen4(ctx context.Context) (kitest.Probe, error) {
	if err := a.starteQwen4(ctx); err != nil {
		return kitest.Probe{}, err
	}
	defer a.qwen4.Stop()
	return kitest.Kurz(ctx, provider.NewQwen4Client(lokal.Qwen4Basis, lokal.Qwen4ID))
}

func (w *webFenster) pruefeQwen4(ctx context.Context, cfg config.Config) webui.KiPruefung {
	probe, err := w.a.fragQwen4(ctx)
	return berichtQwen4(cfg, probe, err)
}
