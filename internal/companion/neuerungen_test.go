package companion

import (
	"context"
	"strings"
	"testing"

	"galaxyspar/internal/provider"
	"galaxyspar/internal/wissen"
)

func TestNeuerungen(t *testing.T) {
	c, _ := verkaufsCrew(t, "Was ist neu im Spiel?")
	m := c.model.(*drehbuchModell)
	if c.neuerungen(context.Background()) != "" {
		t.Error("ohne Aenderungsliste gibt es nichts zu sagen")
	}
	c.aenderungen = wissen.LiesAenderungen("## [2.1.0] – 2027-01-02\n- **New ship:** It flies.\n- **Mining laser:** It cools faster.\n## [2.0.0] – 2027-01-01\n- **Mining drones:** They dig.\n")
	m.antworten = []*provider.Response{{Text: `{"punkte":[2,2,99]}`}, {Text: `{"deutsch":"Der Bergbaulaser kühlt schneller ab."}`}}
	if got := c.neuerungen(context.Background()); !strings.Contains(got, "2.1.0 vom 2027-01-02") || strings.Count(got, "Neu in 2.1.0: Der Bergbaulaser kühlt schneller ab.") != 1 || strings.Contains(got, "New ship") {
		t.Error(got)
	}
	for stichwort, soll := range map[string]string{"changelog": "New ship", "changelog mining": "Mining drones", "2.0.0": "Mining drones", "Was gibt es im Update?": "New ship"} {
		if got := c.nachschlagen(context.Background(), stichwort, nil); !strings.Contains(got, soll) {
			t.Errorf("%s: %s", stichwort, got)
		}
	}
	if got := c.neuerungenZu("2.0.0"); strings.Contains(got, "cools") {
		t.Error("falsche Version:", got)
	}
}
