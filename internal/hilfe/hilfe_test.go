package hilfe

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type dummyErr string

func (e dummyErr) Error() string { return string(e) }

func TestAllesBereit(t *testing.T) {
	p := Pruefung{
		SpielFinden:    func() (string, error) { return `C:\Spiel`, nil },
		SchluesselTest: func(context.Context) error { return nil },
		ModellTest:     func(context.Context) error { return nil },
		LokalModus:     false,
		VerbindungTest: func(context.Context) error { return nil },
	}
	e := FuehreAus(context.Background(), p, nil)
	if !e.AllesBereit || e.FehlenderSchritt != "" {
		t.Fatalf("erwartet alles bereit, bekam %+v", e)
	}
	if len(e.Schritte) != 5 {
		t.Fatalf("erwartet 5 Schritte, bekam %d", len(e.Schritte))
	}
	for _, s := range e.Schritte {
		if s.Status != StatusOK {
			t.Fatalf("Schritt nicht OK: %+v", s)
		}
		if !strings.HasPrefix(s.Zeile(), "✓ ") {
			t.Fatalf("Haekchen fehlt: %q", s.Zeile())
		}
	}
}

func TestLokalNeustartUndFehlenderSchritt(t *testing.T) {
	laeuft := false
	modellOk := false
	verbindungVersuche := 0
	p := Pruefung{
		SpielFinden:    func() (string, error) { return "C:/Spiel", nil },
		SchluesselTest: func(context.Context) error { t.Fatal("Schluessel darf lokal nicht geprueft werden"); return nil },
		ModellTest: func(context.Context) error {
			if !modellOk {
				return dummyErr("Ollama aus")
			}
			return nil
		},
		LokalModus: true,
		LokalPruefen: func(context.Context) error {
			if !laeuft {
				return dummyErr("aus")
			}
			return nil
		},
		LokalNeuStarten: func(context.Context) error {
			laeuft = true
			modellOk = true
			return nil
		},
		VerbindungTest: func(context.Context) error {
			verbindungVersuche++
			if verbindungVersuche == 1 {
				return errors.New("weg")
			}
			return nil
		},
	}
	e := FuehreAus(context.Background(), p, nil)
	if !e.AllesBereit {
		t.Fatalf("erwartet alles bereit nach Reparatur, bekam %+v", e)
	}
	if e.Schritte[2].Status != StatusOK {
		t.Fatalf("Modell nach Neustart nicht OK: %+v", e.Schritte[2])
	}
	if !strings.Contains(e.Schritte[3].Text, "neu gestartet") {
		t.Fatalf("Neustart nicht sichtbar: %+v", e.Schritte[3])
	}
	if !strings.Contains(e.Schritte[4].Text, "neu aufgebaut") {
		t.Fatalf("Neuaufbau nicht sichtbar: %+v", e.Schritte[4])
	}

	// Ein fehlender Schritt muss klar benannt werden.
	e2 := FuehreAus(context.Background(), Pruefung{
		SpielFinden:    func() (string, error) { return "", dummyErr("nicht da") },
		LokalModus:     false,
		SchluesselTest: func(context.Context) error { return nil },
		ModellTest:     func(context.Context) error { return nil },
		VerbindungTest: func(context.Context) error { return nil },
	}, nil)
	if e2.AllesBereit || !strings.Contains(e2.FehlenderSchritt, "Spiel gefunden") {
		t.Fatalf("fehlender Schritt nicht benannt: %+v", e2)
	}
	if e2.Schritte[0].Status != StatusFehler || !strings.HasPrefix(e2.Schritte[0].Zeile(), "✗ ") {
		t.Fatalf("Spiel-Schritt falsch: %+v", e2.Schritte[0])
	}
}
