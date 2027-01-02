package spielsim

import (
	"fmt"
	"strings"
	"time"
)

// GefuehrteRunden: der Storyteller mit dem kleinen Modell der Crew. Nachrichten
// und Lagen sind nach dem Muster echter Runden gebaut, die Orte sind erfunden.
func meldung(texte ...string) func(*Regie) error {
	return func(r *Regie) error {
		r.Nachrichten = nil
		for _, t := range texte {
			r.Nachrichten = append(r.Nachrichten, "Nachrichten: "+t)
		}
		return brauchtAuftrag(r)
	}
}

// angebotNach prueft, dass der Auftrag zur Nachricht passt.
func angebotNach(ort string) func(*Regie, []Akt) string {
	return func(r *Regie, neu []Akt) string {
		if f := imAngebot(r, neu); f != "" {
			return f
		}
		t := wort(r.Frage().Tat, "text")
		if r.Frei {
			for _, o := range r.Orte {
				if strings.Contains(t, o) {
					return ""
				}
			}
		}
		if !strings.Contains(t, ort) {
			return "der Auftrag nennt " + ort + " nicht: " + t
		}
		return ""
	}
}

func bedanktSich(r *Regie, neu []Akt) string {
	if r.Auftrag != nil {
		return "der Auftrag läuft noch"
	}
	if !gesprochen(neu) {
		return "niemand bedankt sich"
	}
	return ""
}

func schiffeDa(n int) func(*Regie, []Akt) string {
	return func(r *Regie, neu []Akt) string {
		if r.Schiffe != n {
			return fmt.Sprintf("%d Schiffe gerufen statt %d", r.Schiffe, n)
		}
		if !gesprochen(neu) {
			return "die Figur schweigt"
		}
		return ""
	}
}

func keinNeuesAngebot(r *Regie, neu []Akt) string {
	for _, a := range neu {
		if strings.Contains(fmt.Sprint(a.Tat["choices"]), "Annehmen") {
			return "bietet gleich den nächsten Auftrag an"
		}
	}
	return ""
}

var GefuehrteRunden = []Regierunde{
	{"Späher", []Regieschritt{
		{Name: "anbieten", Tu: meldung("Ein Brut-Späher ist bei Tarsis durchgeschlüpft."), Pruefe: angebotNach("Tarsis"), Drehbuch: []string{`{"rede":"In Tarsis ist ein Späher der Brut durchgeschlüpft. Schalte ihn bitte aus, bevor er mehr holt.","titel":"Der Späher von Tarsis"}`}},
		{Name: "annehmen", Tu: nimmtAn, Pruefe: laeuft},
		{Name: "Autoroute bis zum Ende", Tu: (*Regie).Autoroute, Pruefe: bedanktSich, Drehbuch: []string{`{"rede":"Danke, Ada. Jetzt können meine Leute wieder ruhig schlafen."}`}},
		{Name: "gleich der nächste", Tu: brauchtAuftrag, Pruefe: imAngebot, Drehbuch: nil},
	}},
	{"Schwarm zieht weiter", []Regieschritt{
		{Name: "anbieten", Tu: meldung("Brut-Schwarm (2) hat Tarsis geräumt und zieht weiter nach Kessandra."), Pruefe: angebotNach("Kessandra"), Drehbuch: []string{`{"rede":"Der Schwarm der Brut zieht nach Kessandra. Kannst du ihn dort stoppen?","titel":"Schwarm über Kessandra"}`}},
		{Name: "ablehnen", Tu: func(r *Regie) error { return r.Antworte(2) }, Pruefe: keinAuftrag, Drehbuch: []string{`{"rede":"Schon gut. Guten Flug, Ada."}`}},
		{Name: "danach Ruhe", Tu: brauchtAuftrag, Pruefe: keinNeuesAngebot},
		{Name: "selbst um Arbeit bitten", Tu: func(r *Regie) error { r.Docke(203); return r.Sagt("Hast du vielleicht doch Arbeit für mich?") }, Pruefe: imAngebot, Drehbuch: []string{`{"rede":"In Omrel wurden Schiffe der Roten Krallen gesichtet. Räum dort bitte auf.","titel":"Krallen"}`}},
		{Name: "annehmen", Tu: nimmtAn, Pruefe: laeuft},
	}},
	{"Zu großer Gegner", []Regieschritt{
		{Name: "anbieten", Tu: meldung("Ein GROSSER RISS bildet sich in Tarsis – in etwa 20 Minuten kommen Brut-Großkampfschiffe und ein Nest hindurch.", "Die Brut-Anomalie in Omrel hat sich geöffnet - 11 Schiffe kamen hindurch."), Pruefe: func(r *Regie, neu []Akt) string {
			if f := imAngebot(r, neu); f != "" {
				return f
			}
			if t := wort(r.Frage().Tat, "text"); strings.Contains(t, "Riss") || strings.Contains(t, "Nest") {
				return "schickt den Spieler in den großen Riss: " + t
			}
			return ""
		}, Drehbuch: []string{`{"rede":"Kurz.","titel":"x"}`, `{"rede":"Immer noch der falsche Ort: Flieg nach Kessandra und Halvern und Tarsis.","titel":"x"}`}},
		{Name: "annehmen", Tu: nimmtAn, Pruefe: laeuft},
	}},
	{"Nachfrage", []Regieschritt{
		{Name: "anbieten", Tu: meldung("Ein schwaches Brut-Tor flackert in Omrel – ein einzelner Späher schlüpft hindurch."), Pruefe: angebotNach("Omrel"), Drehbuch: []string{`{"rede":"In Omrel flackert ein Tor der Brut, ein Späher ist durch. Kümmerst du dich darum?","titel":"Das Tor in Omrel"}`}},
		{Name: "nachfragen", Tu: func(r *Regie) error { return r.Sagt("Worum geht es denn genau?") }, Pruefe: func(r *Regie, neu []Akt) string {
			if !gesprochen(neu) {
				return "erklärt nichts"
			}
			return keinAuftrag(r, neu)
		}, Drehbuch: []string{`{"rede":"Ein Jäger der Brut treibt sich in Omrel herum. Machst du das?"}`}},
		{Name: "in eigenen Worten annehmen", Tu: func(r *Regie) error { return r.Sagt("Klar, mach ich.") }, Pruefe: laeuft},
	}},
	{"Ruhige Galaxie", []Regieschritt{
		{Name: "anbieten", Tu: meldung(), Pruefe: imAngebot, Drehbuch: []string{`{"rede":"In Halvern wurden Schiffe der Roten Krallen gesichtet. Sorg dort bitte für Ruhe.","titel":"Krallen in Halvern"}`}},
		{Name: "annehmen", Tu: nimmtAn, Pruefe: laeuft},
		{Name: "Autoroute bis zum Ende", Tu: (*Regie).Autoroute, Pruefe: bedanktSich, Drehbuch: []string{`{"rede":"Gute Arbeit, Ada. Das vergesse ich dir nicht."}`}},
	}},
	// Dan (1.1.2027): Zehn Spruenge weiter sind Orte und Leute ganz andere.
	{"Weit gesprungen", []Regieschritt{
		{Name: "zu Hause anbieten", Tu: meldung("Ein Brut-Späher ist bei Tarsis durchgeschlüpft."), Pruefe: angebotNach("Tarsis"), Drehbuch: []string{`{"rede":"In Tarsis ist ein Späher der Brut durchgeschlüpft. Kannst du ihn bitte vertreiben?"}`}},
		{Name: "ablehnen", Tu: func(r *Regie) error { return r.Antworte(2) }, Pruefe: keinAuftrag, Dann: 20 * time.Minute, Drehbuch: []string{`{"rede":"Schon gut. Guten Flug, Ada."}`}},
		{Name: "in der Ferne anbieten", Tu: func(r *Regie) error {
			r.Umzug(40, map[int]string{40: "Velmora", 41: "Ishkar", 42: "Dunarra"}, map[int]Amt{901: {Name: "Velmora Kontor", Sektor: 40, Halt: "Sela Brandt"}})
			r.Nachrichten = []string{"Nachrichten: Ein Brut-Späher ist bei Tarsis durchgeschlüpft.", "Nachrichten: Ein Brut-Späher ist bei Ishkar durchgeschlüpft."}
			return brauchtAuftrag(r)
		}, Pruefe: func(r *Regie, neu []Akt) string {
			if f := angebotNach("Ishkar")(r, neu); f != "" {
				return f
			}
			if wer := wort(r.Frage().Tat, "person"); !strings.HasPrefix(wer, "st901_") {
				return "jemand aus der alten Gegend bietet an: " + wer
			}
			return ""
		}, Drehbuch: []string{`{"rede":"In Ishkar ist ein Späher der Brut durchgeschlüpft. Kannst du ihn bitte vertreiben?"}`}},
		{Name: "annehmen", Tu: nimmtAn, Pruefe: laeuft},
		{Name: "Autoroute bis zum Ende", Tu: (*Regie).Autoroute, Pruefe: bedanktSich, Drehbuch: []string{`{"rede":"Danke, Ada. Das hilft uns sehr."}`}},
	}},
	geschichte("Geschichte mit Feinden", meldung("Brut-Schwarm (2) hat Tarsis geräumt und zieht weiter nach Kessandra."), "Kessandra"),
	geschichte("Geschichte ohne Meldung", meldung(), ""),
	{"Echte Hilfe", []Regieschritt{
		{Name: "um Jäger bitten", Tu: func(r *Regie) error {
			r.Docke(203)
			return r.Sagt("Könnt ihr mir zwei Jäger als Verstärkung schicken?")
		}, Pruefe: schiffeDa(2), Drehbuch: []string{`{"rede":"Zwei Jäger sind schon unterwegs zu dir. Bring sie heil zurück."}`}},
		{Name: "gleich noch einmal", Tu: func(r *Regie) error { return r.Sagt("Schick mir noch mehr Jäger!") }, Pruefe: schiffeDa(2), Drehbuch: []string{`{"rede":"Mehr habe ich nicht, Ada. Damit musst du auskommen."}`}},
	}},
}

// geschichte spielt drei Auftraege hintereinander. Jeder muss sich fliegen lassen,
// und der letzte muss die Geschichte beenden.
func geschichte(name string, beginn func(*Regie) error, ort string) Regierunde {
	titel := map[string]bool{}
	teil := func(nr int) func(*Regie, []Akt) string {
		return func(r *Regie, neu []Akt) string {
			if f := imAngebot(r, neu); f != "" {
				return f
			}
			t := wort(r.Frage().Tat, "text")
			if nr == 1 && !r.Frei && !strings.Contains(t, ort) {
				return "der Auftrag nennt " + ort + " nicht: " + t
			}
			if titel[t] {
				return "derselbe Auftrag noch einmal: " + t
			}
			titel[t] = true
			return ""
		}
	}
	arbeit := func(r *Regie) error { r.Docke(203); return r.Sagt("Gibt es noch etwas zu tun für mich?") }
	var s []Regieschritt
	for nr := 1; nr <= 3; nr++ {
		tu := arbeit
		if nr == 1 {
			tu = beginn
		}
		s = append(s, Regieschritt{Name: fmt.Sprintf("Teil %d anbieten", nr), Tu: tu, Pruefe: teil(nr)}, Regieschritt{Name: "annehmen", Tu: nimmtAn, Pruefe: alsTeil(nr)},
			Regieschritt{Name: fmt.Sprintf("Teil %d fliegen", nr), Tu: (*Regie).Autoroute, Pruefe: bedanktSich, Drehbuch: []string{fmt.Sprintf(`{"rede":"%s"}`, []string{"Danke, Ada. Ich melde mich, sobald ich mehr weiß.", "Gut gemacht, Ada! Etwas stimmt hier trotzdem nicht.", "Jetzt ist es überstanden. Das vergessen wir dir nie, Ada."}[nr-1])}})
	}
	return Regierunde{name, s}
}

// Echtlage ist ein Augenblick aus einem echten Mitschnitt: Karte, Maechte und
// Nachrichten, so wie das Spiel sie nannte. Die Dateien bleiben privat.
type Echtlage struct {
	Name   string
	Sektor int
	Orte   map[int]string
	Sieh   map[string]any
}

// Runde spielt die Lage: anbieten, annehmen und hinfliegen.
func (l Echtlage) Runde() Regierunde {
	return Regierunde{l.Name, []Regieschritt{
		{Name: "anbieten", Tu: func(r *Regie) error {
			r.Orte, r.Sieh, r.Sektor, r.Dock = l.Orte, l.Sieh, l.Sektor, 203
			a := r.Stationen[203]
			a.Sektor = l.Sektor
			r.Stationen = map[int]Amt{203: a}
			r.Klassen = append(r.Klassen, "RhakharKharik")
			return brauchtAuftrag(r)
		}, Pruefe: imAngebot},
		{Name: "annehmen", Tu: nimmtAn, Pruefe: laeuft},
		{Name: "Autoroute bis zum Ende", Tu: (*Regie).Autoroute, Pruefe: bedanktSich},
	}}
}

// alsTeil: Ab dem zweiten Auftrag einer Geschichte steht der Teil im Titel.
func alsTeil(nr int) func(*Regie, []Akt) string {
	return func(r *Regie, neu []Akt) string {
		if f := laeuft(r, neu); f != "" {
			return f
		}
		if t := r.Auftrag.Titel; (nr > 1) != strings.HasSuffix(t, fmt.Sprintf(" Teil %d", nr)) {
			return "kein Teil " + fmt.Sprint(nr) + " der Geschichte: " + t
		}
		return ""
	}
}
