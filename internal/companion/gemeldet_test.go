package companion

import (
	"fmt"
	"testing"
	"time"
)

func TestFuerwortMeintDieGemeldetenSchiffe(t *testing.T) {
	c := &Controller{}
	c.buch.schiffe = map[string]map[string]any{}
	for id, name := range map[int]string{1: "Krähe (ex-ABC)", 2: "Lerche (ex-ABC)", 3: "Lerche (ex-ABC)", 4: "Amsel", 5: "Dohle"} {
		c.buch.schiffe[fmt.Sprint(id)] = map[string]any{"id": id, "name": name}
	}
	jetzt := time.Now()
	c.merkeVorfall(`{"events":[{"event":"under_fire","ship":1},{"event":"under_fire","ship":3}]}`, jetzt)
	c.sprueche = 1
	c.letzteSprueche = []spruch{{"Krähe und Lerche werden beschossen.", jetzt}}
	c.merkeMeldung(jetzt)
	alle := func() *deutung {
		d := &deutung{art: artBefehl}
		for _, s := range nachKennung(c.buch.mitKennung()) {
			d.auftraege = append(d.auftraege, auftrag{s, "retreat", ""})
		}
		return d
	}
	for satz, soll := range map[string]string{
		"Sie sollen fliehen.":      "[1 3]",
		"Alle Schiffe zurück":      "[1 2 3 4 5]",
		"Fliegt zurück zur Basis.": "[1 2 3 4 5]",
	} {
		c.frage = satz
		d := alle()
		c.nurGemeldete(d, jetzt)
		var ids []any
		for _, a := range d.auftraege {
			ids = append(ids, a.schiff["id"])
		}
		if fmt.Sprint(ids) != soll {
			t.Errorf("%s: %v statt %s", satz, ids, soll)
		}
	}
	c.frage = "Wie geht es ihnen?"
	if z := c.ziele(); len(z) != 2 {
		t.Errorf("gefragt war nach zwei Schiffen: %v", z)
	}
	if z := c.eben(jetzt.Add(3 * time.Minute)); z != nil {
		t.Error("die Meldung ist längst vorbei")
	}
}
