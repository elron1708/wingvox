package companion

import (
	"testing"
	"time"

	"galaxyspar/internal/config"
)

func sparCrew(t *testing.T, anbieter string) *Controller {
	t.Helper()
	c, err := New(config.Config{Anbieter: anbieter, Modell: "x", BegleiterName: "Mira", SparModus: true}, &customCallHost{}, &drehbuchModell{})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSparenDrosseltNurUngefragtes(t *testing.T) {
	c, start := sparCrew(t, "openrouter"), time.Now()
	c.letzteAnfrage = start
	lage := `{"events":[{"event":"situation","player":{"hull":100}}]}`
	for _, f := range []struct {
		k      ereignisKlasse
		oft    bool
		nach   time.Duration
		wartet bool
	}{
		{klasseLage, false, time.Minute, true},
		{klasseLage, false, 5 * time.Minute, false},
		{klasseLage, true, time.Minute, false},
		{klasseGefahr, false, 20 * time.Second, true},
		{klasseGefahr, false, 31 * time.Second, false},
		{klasseSpieler, false, 0, false},
		{klasseRolle, false, 0, false},
		{klasseUnbekannt, false, 0, false},
	} {
		c.spielerWill, c.letzteSignatur = f.oft, ""
		if ist := c.sparWartet(f.k, lage, start.Add(f.nach)); ist != f.wartet {
			t.Errorf("Klasse %v oft=%v nach %v: wartet=%v", f.k, f.oft, f.nach, ist)
		}
	}
}

func TestSparschalterWirktSofortUndNurInDerCloud(t *testing.T) {
	c := sparCrew(t, "openrouter")
	if !c.spart() {
		t.Fatal("Sparen ist an")
	}
	if c.SetzeSparen(false); c.spart() {
		t.Fatal("Umschalten im Betrieb wirkt nicht")
	}
	if sparCrew(t, "ollama").spart() {
		t.Fatal("lokale KI kostet nichts und wird nicht gedrosselt")
	}
}

// 50 kostenlose Anfragen sollen beim Sparen einen langen Abend reichen.
func TestSparenTeiltTageskontingentEin(t *testing.T) {
	start := time.Now()
	h := NeuerHaushalt(50, start)
	ungefragt, letzte := 0, 0
	for s := 0; s < spielStunden*3600; s += 20 {
		if h.darfUngefragt(true, s%600 == 0, start.Add(time.Duration(s)*time.Second)) {
			h.zaehle(true)
			ungefragt++
			letzte = s
		}
		if s == 1800 && ungefragt > 12 {
			t.Errorf("nach einer halben Stunde schon %d ungefragte Anfragen", ungefragt)
		}
	}
	if ungefragt > 20 || letzte < 9000 {
		t.Fatalf("schlecht verteilt: %d Anfragen, letzte bei %d s", ungefragt, letzte)
	}
}
