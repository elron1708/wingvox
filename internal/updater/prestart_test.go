package updater

import (
	"context"
	"errors"
	"testing"

	"galaxyspar/internal/updatecheck"
)

func TestVorStartPruefen(t *testing.T) {
	// 1. AutoUpdate aus -> keine Pruefung.
	geprueft := false
	res := vorStartPruefenMit(context.Background(), "1.3.0", false, nil, nil,
		func(context.Context, string) (updatecheck.Release, error) {
			geprueft = true
			return updatecheck.Release{NeuerAls: true, Version: "v1.3.1"}, nil
		},
		func() (string, error) { return "/tmp/Wingvox.exe", nil },
		func(context.Context, string, updatecheck.Release) error { return nil },
	)
	if geprueft || res.Aktualisiert {
		t.Fatalf("AutoUpdate=false darf nicht pruefen/aktualisieren")
	}

	// 2. Neuere Version verfuegbar -> wird vor Onboarding installiert.
	installiert := false
	res = vorStartPruefenMit(context.Background(), "1.3.0", true, []string{"--test"}, nil,
		func(context.Context, string) (updatecheck.Release, error) {
			return updatecheck.Release{NeuerAls: true, Version: "v1.3.1"}, nil
		},
		func() (string, error) { return "/tmp/Wingvox.exe", nil },
		func(_ context.Context, exe string, rel updatecheck.Release) error {
			installiert = true
			if exe != "/tmp/Wingvox.exe" || rel.Version != "v1.3.1" {
				t.Fatalf("unerwartete Parameter: %q %+v", exe, rel)
			}
			return nil
		},
	)
	if !installiert || !res.Aktualisiert || res.Version != "v1.3.1" {
		t.Fatalf("erwartet Aktualisiert=true fuer v1.3.1, bekam %+v", res)
	}

	// 3. Install-Fehler -> bricht nicht ab, faehrt mit Onboarding fort.
	res = vorStartPruefenMit(context.Background(), "1.3.0", true, nil, nil,
		func(context.Context, string) (updatecheck.Release, error) {
			return updatecheck.Release{NeuerAls: true, Version: "v1.3.1"}, nil
		},
		func() (string, error) { return "/tmp/Wingvox.exe", nil },
		func(context.Context, string, updatecheck.Release) error {
			return errors.New("netzwerkfehler")
		},
	)
	if res.Aktualisiert {
		t.Fatalf("bei Fehler darf Aktualisiert nicht true sein")
	}
}
