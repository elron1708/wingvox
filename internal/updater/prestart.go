package updater

import (
	"context"
	"os"
	"time"

	"galaxyspar/internal/updatecheck"
)

// VorStartErgebnis beschreibt das Ergebnis der Update-Pruefung vor dem Onboarding.
type VorStartErgebnis struct {
	Aktualisiert bool
	Version      string
}

// VorStartPruefen prueft vor dem Onboarding kurz (max. 3 Sekunden), ob auf GitHub
// eine neuere Version liegt, und installiert sie bei aktivem AutoUpdate sofort.
// Bei Erfolg wurde die neue EXE bereits gestartet und Aktualisiert ist true.
func VorStartPruefen(
	ctx context.Context,
	aktuell string,
	autoUpdate bool,
	args []string,
	logf Logger,
) VorStartErgebnis {
	return vorStartPruefenMit(
		ctx,
		aktuell,
		autoUpdate,
		args,
		logf,
		func(c context.Context, v string) (updatecheck.Release, error) {
			return updatecheck.Pruefe(c, v, nil)
		},
		os.Executable,
		func(c context.Context, exe string, rel updatecheck.Release) error {
			return Installiere(c, exe, rel, nil, logf, Starte, args)
		},
	)
}

func vorStartPruefenMit(
	ctx context.Context,
	aktuell string,
	autoUpdate bool,
	args []string,
	logf Logger,
	pruefeFn func(context.Context, string) (updatecheck.Release, error),
	exeFn func() (string, error),
	installFn func(context.Context, string, updatecheck.Release) error,
) VorStartErgebnis {
	if !autoUpdate {
		return VorStartErgebnis{}
	}
	checkCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rel, err := pruefeFn(checkCtx, aktuell)
	if err != nil || !rel.NeuerAls {
		return VorStartErgebnis{}
	}
	exe, err := exeFn()
	if err != nil {
		if logf != nil {
			logf("[Updater] Vor-Start-Update uebersprungen (Programmpfad fehlt): %v", err)
		}
		return VorStartErgebnis{}
	}
	if logf != nil {
		logf("[Updater] Vor-Start-Update: Neue Version %s gefunden (aktuell %s), installiere vor Onboarding...", rel.Version, aktuell)
	}
	installCtx, installCancel := context.WithTimeout(ctx, 15*time.Minute)
	defer installCancel()
	if err := installFn(installCtx, exe, rel); err != nil {
		if logf != nil {
			logf("[Updater] Vor-Start-Update fehlgeschlagen, fahre mit Onboarding fort: %v", err)
		}
		return VorStartErgebnis{}
	}
	return VorStartErgebnis{Aktualisiert: true, Version: rel.Version}
}
