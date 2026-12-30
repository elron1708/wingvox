package spielwache

import "testing"

func TestStartUndStoppBeiSpielwechsel(t *testing.T) {
	laeuft := false
	w := Neu(func() bool { return laeuft })
	if w.Pruefe() != Nichts {
		t.Fatal("inaktiv darf nichts tun")
	}
	w.SetzeAktiv(true)
	if w.Pruefe() != Nichts {
		t.Fatal("Spiel aus: darf nicht starten")
	}
	laeuft = true
	if w.Pruefe() != BegleiterStarten {
		t.Fatal("Spielstart muss Begleiter starten")
	}
	if w.Pruefe() != Nichts {
		t.Fatal("kein doppelter Start")
	}
	laeuft = false
	if w.Pruefe() != BegleiterStoppen {
		t.Fatal("Spielende muss Begleiter trennen")
	}
	if w.Pruefe() != Nichts {
		t.Fatal("kein doppelter Stopp")
	}
}

func TestAusschaltenUndWiederEinschalten(t *testing.T) {
	laeuft := false
	w := Neu(func() bool { return laeuft })
	w.SetzeAktiv(true)
	laeuft = true
	if w.Pruefe() != BegleiterStarten {
		t.Fatal("Start erwartet")
	}
	w.SetzeAktiv(false)
	if w.Pruefe() != Nichts {
		t.Fatal("ausgeschaltet keine Aktion")
	}
	w.SetzeAktiv(true)
	if w.Pruefe() != BegleiterStarten {
		t.Fatal("nach Wiedereinschalten bei laufendem Spiel wird gestartet")
	}
	laeuft = false
	if w.Pruefe() != BegleiterStoppen {
		t.Fatal("Spielende muss trennen")
	}
	laeuft = true
	if w.Pruefe() != BegleiterStarten {
		t.Fatal("neuer Spielstart erwartet")
	}
}
