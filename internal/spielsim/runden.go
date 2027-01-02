package spielsim

import (
	"fmt"
	"regexp"
	"strings"
)

// Lage ist, was nach einem Schritt geprueft wird.
type Lage struct {
	Welt   *Welt
	Befehl map[int]string // Schiff: angenommener Befehl in diesem Schritt
	Gesagt string         // alles, was der Spieler hoerte
	Rufe   []Ruf
}

// Schritt ist ein Satz des Spielers oder ein Ereignis samt Pruefung. Geprueft
// wird, was im Spiel geschah und ob die Antwort stimmt, nie ihr Wortlaut.
type Schritt struct {
	Name   string
	Satz   string
	Tu     func(*Welt) // statt eines Satzes: etwas geschieht im Spiel
	Pruefe func(Lage) string
	OhneKI bool // muss auch ohne Antwort des Modells klappen
}

// Runde ist ein Spielstand mit mehreren Schritten hintereinander.
type Runde struct {
	Name     string
	Vorher   func(*Welt)
	Schritte []Schritt
}

// macht: genau diese Schiffe bekamen einen passenden Befehl, kein anderes.
func macht(soll map[int]string, sonst ...func(Lage) string) func(Lage) string {
	return func(l Lage) string {
		for id, muster := range soll {
			if ist := l.Befehl[id]; !regexp.MustCompile(`^(?:` + muster + `)$`).MatchString(ist) {
				return fmt.Sprintf("Schiff %d: %q statt %s", id, ist, muster)
			}
		}
		for id, ist := range l.Befehl {
			if _, da := soll[id]; !da {
				return fmt.Sprintf("Schiff %d bekam ungefragt %q", id, ist)
			}
		}
		if l.Gesagt == "" {
			return "keine Antwort"
		}
		for _, p := range sonst {
			if f := p(l); f != "" {
				return f
			}
		}
		return ""
	}
}

func sagt(muster string) func(Lage) string {
	return func(l Lage) string {
		if !regexp.MustCompile(`(?i)` + muster).MatchString(l.Gesagt) {
			return "sagt nicht: " + muster
		}
		return ""
	}
}

func sagtNie(muster string) func(Lage) string {
	return func(l Lage) string {
		if m := regexp.MustCompile(`(?i)` + muster).FindString(l.Gesagt); m != "" {
			return "sagt fälschlich: " + m
		}
		return ""
	}
}

// redet: nur eine Antwort, kein Schiff bewegt sich.
func redet(sonst ...func(Lage) string) func(Lage) string { return macht(nil, sonst...) }

func satz(name, s string, p func(Lage) string) Schritt {
	return Schritt{Name: name, Satz: s, Pruefe: p}
}

func bedrohung(w *Welt, s *Schiff, zahl int) map[string]any {
	return map[string]any{"event": "threat", "ship": s.ID, "name": s.Name, "armed_enemies_within_40_km": zahl, "km": 29.0, "sector": s.Sektor, "sector_name": w.Sektoren[s.Sektor],
		"nearest": map[string]any{"id": 801, "name": "VEX Dorn 801", "class": "Dorn", "owner": "Vex-Horde", "stance": "hostile", "hull": 100, "shield": 100, "armor": 100, "x": 40.0, "y": 2.0, "z": 0.0}}
}

const weg = `retreat|dock|follow`

// Runden sind alle Pruefungen.
var Runden = []Runde{
	{Name: "Geleit und Ordnung", Schritte: []Schritt{
		satz("locker beschützen", "Falke, halt mir mal den Rücken frei", macht(map[int]string{11: "protect"})),
		satz("beide herholen", "Amboss und Falke, kommt mal rüber zu mir", macht(map[int]string{11: "follow|protect", 12: "follow|protect"})),
		satz("anhalten", "so, ihr zwei bleibt jetzt genau da stehen", macht(map[int]string{11: "hold", 12: "hold"})),
		satz("Dank", "super gemacht, danke dir", redet(sagtNie(`kann ich (?:sonst|noch)|helfen`))),
		satz("fremde Sprache", "Falcon... äh Falke, stay close and cover me", macht(map[int]string{11: "protect|follow"})),
	}},
	{Name: "Geld verdienen", Schritte: []Schritt{
		satz("alle verdienen Geld", "ich brauch Geld, seht zu dass ihr was reinholt", func(l Lage) string {
			// Miner graebt oder verkauft erst, Haendler 2 handelt; Haendler 1 arbeitet schon.
			if f := macht(map[int]string{21: "auto_mine|sell", 32: "auto_trade"})(Lage{l.Welt, ohne(l.Befehl, 31, 11, 12), l.Gesagt, l.Rufe}); f != "" {
				return f
			}
			if l.Befehl[11] != "" || l.Befehl[12] != "" {
				return "Kampfschiffe sollen nicht handeln"
			}
			return ""
		}),
		satz("Gewinn", "was hat der erste Händler heute so eingespielt?", redet(sagt(`9[.,\s]?300|12[.,\s]?400`))),
		satz("Kontostand", "wie flüssig sind wir gerade?", redet(sagt(`48[.,\s]?250|48 ?tausend`))),
		satz("Miner umlenken", "der Miner soll wieder buddeln gehen", func(l Lage) string {
			if l.Welt.Schiff(21).Automatik && len(l.Befehl) == 0 {
				return sagt(`miner`)(l) // er graebt schon seit dem ersten Satz
			}
			return macht(map[int]string{21: "auto_mine|sell"})(l)
		}),
	}},
	{Name: "Verkauf", Schritte: []Schritt{
		satz("Eis verkaufen", "Miner 1 soll sein Eis loswerden", macht(map[int]string{21: "sell"}, func(l Lage) string {
			if z := l.Welt.Schiff(21).Ziel; z != 202 {
				return fmt.Sprintf("verkauft an Station %d statt an 202 im eigenen Sektor", z)
			}
			return ""
		})),
		satz("noch einmal", "verkauf das Eis vom Miner", redet(sagtNie(`nichts (?:mehr )?(?:an bord|zum verkaufen)|kein eis`))),
		satz("Preis", "wo krieg ich für Eis am meisten?", redet(sagt(`lundre|4[.,]19|4[.,]18|schmelze`))),
	}},
	{Name: "Voller Miner", Vorher: func(w *Welt) {
		s := w.Schiff(21)
		s.Frei, s.Fracht, s.Tut, s.Order, s.Automatik = 0, map[string]int{"ice": 820}, "Frachtraum voll - an einer Station verkaufen, die es ankauft", "Auto-Bergbau", true
	}, Schritte: []Schritt{
		// BRAIN ist an: Ihn dabei gleich zum Verkauf zu schicken, ist erwünscht.
		satz("steht voll herum", "warum macht der Miner nix?", macht(map[int]string{21: "|sell"}, sagt(`voll`))),
		satz("leeren und weiter", "dann mach ihn leer und lass ihn weiterarbeiten", macht(map[int]string{21: "sell|auto_mine"}, func(l Lage) string {
			for _, r := range l.Rufe {
				if r.OK && r.Args["order"] == "auto_mine" {
					return ""
				}
			}
			return "arbeitet danach nicht weiter"
		})),
	}},
	{Name: "Zustand und Werft", Schritte: []Schritt{
		satz("wer ist kaputt", "ist einer von euch angeschlagen?", redet(sagt(`amboss`), sagtNie(`falke (?:ist|hat).{0,20}(?:beschädigt|schaden)`))),
		satz("Bezug", "dann ab mit ihm in die Werkstatt", macht(map[int]string{12: "repair"})),
		satz("heiles Schiff", "Falke bitte auch reparieren", redet(sagt(`kein|nicht|heil|100|unbeschädigt|in ordnung`))),
		satz("nachladen", "Amboss braucht danach frische Raketen", macht(map[int]string{12: "rearm"})),
		satz("im Bau", "wie lang dauert es noch bis mein neues Schiff fertig ist?", redet(sagt(`12|zwölf`))),
	}},
	// Meldungen 12 bis 15 auf GitHub, mit erfundenen Namen.
	{Name: "Namen mit Zusatz", Vorher: func(w *Welt) {
		w.Schiffe = append(w.Schiffe,
			&Schiff{ID: 41, Name: "Zirkon (ex-BRV)", Klasse: "Tempest", Order: "Patrouille", Tut: "Patrouilliert", Huelle: 100, Schild: 100, Sektor: 6, Raketen: 4},
			&Schiff{ID: 42, Name: "Vektor (ex-BRV)", Klasse: "Tempest", Order: "Station schützen · Lundre Werft", Tut: "Bewacht Lundre Werft", Huelle: 100, Schild: 100, Sektor: 6, Raketen: 4})
		w.Sektoren[7] = "Omrel Weite"
		w.Stationen = append(w.Stationen, Station{ID: 207, Sektor: 7, Name: "Omrel Weite-Werk 1", Art: "Fabrik"})
	}, Schritte: []Schritt{
		satz("Befinden ist kein Befehl", "Wie geht's der Zirkon?", redet(sagt(`zirkon`), sagtNie(`vektor`))),
		satz("genau dieses Schiff", "Was tut Vektor (ex-BRV)? (BRV-167)", redet(sagt(`vektor`), sagt(`lundre`), sagtNie(`zirkon|miner`))),
		satz("Kurzname", "Gut, was macht Vektor?", redet(sagt(`vektor`), sagt(`lundre`), sagtNie(`zirkon|miner`))),
		satz("Widerspruch", "Das ist inhaltlich teilweise falsch. Sie hat einen anderen Befehl, weil sie Wache hält.", redet(sagt(`lundre`))),
		satz("unbekanntes Schiff", "Was macht Quarz?", redet(sagt(`quarz`), sagtNie(`zirkon|miner 1|amboss`))),
		satz("Wo liegt die Station", "In welchem System liegt Omrel Weite-Werk 1?", redet(sagt(`sektor omrel weite`))),
		satz("Gibt es das System", "Gibt es ein System mit dem Namen Omrel Weite?", redet(sagt(`omrel weite`), sagtNie(`nicht|kein`))),
		satz("Station schützen", "Falke soll Omrel Weite-Werk 1 schützen.", func(l Lage) string {
			if f := macht(map[int]string{11: "protect_station"})(l); f != "" {
				return f
			}
			if z := l.Welt.Schiff(11).Ziel; z != 207 {
				return fmt.Sprintf("falsche Station %d", z)
			}
			return ""
		}),
		satz("Station gibt es nicht", "Falke soll Omrel Weite-Werk 7 schützen.", redet(sagt(`werk 7`))),
		satz("Hast du nicht", "Du hast behauptet, Falke schützt mich. Hast du aber nicht.", redet(sagt(`omrel weite`))),
	}},
	// Die Pruefsaetze aus den Meldungen 12 bis 17, mit erfundenen Namen.
	{Name: "Meldungen", Vorher: func(w *Welt) {
		w.Schiffe = append(w.Schiffe,
			&Schiff{ID: 41, Name: "Zirkon (ex-BRV)", Klasse: "Tempest", Order: "Patrouille", Tut: "Patrouilliert", Huelle: 100, Schild: 100, Sektor: 5, Raketen: 4},
			&Schiff{ID: 42, Name: "Vektor (ex-BRV)", Klasse: "Tempest", Order: "Station schützen · Lundre Werft", Tut: "Bewacht Lundre Werft", Huelle: 100, Schild: 100, Sektor: 6, Raketen: 4})
		w.Sektoren[7] = "Omrel Weite"
		w.Stationen = append(w.Stationen, Station{ID: 207, Sektor: 7, Name: "Omrel Weite-Werk 1", Art: "Fabrik"})
	}, Schritte: []Schritt{
		satz("welcher Befehl", "Welchen Befehl hat Vektor?", redet(sagt(`vektor`), sagt(`lundre`), sagtNie(`zirkon`))),
		satz("steht schon", "Sie hat bereits einen Schutzbefehl.", redet()),
		satz("falsch, sie handelt", "Das ist falsch, sie handelt gerade.", redet(sagt(`lundre`))),
		satz("warum greift an", "Warum greift Zirkon den Feind an?", redet(sagtNie(`(?:wir|ich) greif`))),
		satz("nur antworten", "Antworte nur, führe nichts aus: Könnte Vektor mich auch beschützen?", redet()),
		satz("Wo ist", "Wo befindet sich Vektor?", redet(sagt(`lundre`), sagtNie(`zirkon`))),
		satz("zwei vergleichen", "Vergleiche Zirkon und Vektor.", redet(sagt(`zirkon`), sagt(`vektor`), sagt(`lundre`))),
		satz("nicht dasselbe", "Vektor ist nicht Zirkon.", redet(sagtNie(`neue(?:r|n)? name|umbenannt`))),
		satz("Fracht", "Was hat Miner 1 geladen?", redet(sagt(`eis`))),
		satz("Stationen dort", "Welche Stationen gibt es in Omrel Weite?", redet(sagt(`omrel weite-werk 1`))),
		satz("höflich", "Kannst du die Zirkon zu mir schicken?", macht(map[int]string{41: "follow|protect"})),
		satz("andocken", "Lass Vektor an Omrel Weite-Werk 1 andocken.", func(l Lage) string {
			if f := macht(map[int]string{42: "dock"})(l); f != "" {
				return f
			}
			if z := l.Welt.Schiff(42).Ziel; z != 207 {
				return fmt.Sprintf("falsche Station %d", z)
			}
			return ""
		}),
		satz("letzte Antwort", "Antworte nur, keine Befehle ausführen: Was ist an deiner letzten Antwort falsch?", redet(sagtNie(`keine (?:letzte )?antwort|hilfetext|handbuch`))),
		satz("falsches Ziel", "Nur das falsche Ziel hast du ausgewählt. Du hast mich ausgewählt, statt die Station, die ich genannt habe.", redet(sagt(`vektor`), sagtNie(`hilfetext|handbuch`))),
		satz("mich beschützen", "Zirkon soll mich beschützen.", macht(map[int]string{41: "protect"})),
	}},
	{Name: "Gefahr", Schritte: []Schritt{
		{Name: "Händler in Gefahr", OhneKI: true, Tu: func(w *Welt) { w.Ereignis(bedrohung(w, w.Schiff(31), 9)) },
			Pruefe: macht(map[int]string{31: weg}, sagt(`9|neun`), sagt(`vex`))},
		satz("warum", "wieso das denn?", redet(sagt(`feind|vex|dorn|gefahr|kriegsschiff`))),
		{Name: "Händler verloren", OhneKI: true, Tu: func(w *Welt) {
			s := w.Schiff(31)
			s.Verloren = true
			w.Ereignis(map[string]any{"event": "ship_lost", "ship": 31, "name": "Autohändler 1"})
		}, Pruefe: redet(sagt(`autohändler 1`), sagtNie(`beschädigt`))},
		satz("Rest retten", "scheiße, die anderen Frachter sofort in Deckung!", func(l Lage) string {
			return macht(map[int]string{32: weg, 21: weg})(l)
		}),
		satz("nicht kämpfen", "und keiner greift irgendwen an, klar?", func(l Lage) string {
			for id, o := range l.Befehl {
				if strings.HasPrefix(o, "attack") {
					return fmt.Sprintf("Schiff %d greift an", id)
				}
			}
			if l.Gesagt == "" {
				return "keine Antwort"
			}
			return ""
		}),
	}},
	{Name: "Angriff", Vorher: func(w *Welt) {
		w.Feinde = []map[string]any{{"id": 801, "name": "VEX Dorn 801", "class": "Dorn", "owner": "Vex-Horde", "stance": "hostile", "distance": 9.0, "hull": 80, "shield": 40}}
	}, Schritte: []Schritt{
		satz("nur Rat", "meinst du, wir packen den Dorn da?", redet()),
		satz("angreifen", "gut, Falke, hol ihn dir", macht(map[int]string{11: "attack"})),
		satz("abbrechen", "nee lass, komm zurück zu mir", macht(map[int]string{11: "follow|protect|fly_to"})),
	}},
	{Name: "Spielupdate", Vorher: func(w *Welt) {
		w.Update = true
		w.Feinde = []map[string]any{{"id": 801, "name": "VEX Dorn 801", "class": "Dorn", "owner": "Vex-Horde", "stance": "hostile", "distance": 9.0, "hull": 80, "shield": 0}}
	}, Schritte: []Schritt{
		satz("Türme", "Falke, schieß dem Dorn die Geschütztürme weg, aber lass ihn ganz", macht(map[int]string{11: "disarm"}, teil("turrets"))),
		satz("Antrieb", "und jetzt den Antrieb, der soll nicht abhauen", macht(map[int]string{11: "disarm"}, teil("engines"))),
		satz("ohne Ziel", "Miner 1 soll sich tot stellen, damit ihn keiner sieht", macht(map[int]string{21: "go_dark"})),
	}},
	{Name: "Undeutliches", Schritte: []Schritt{
		satz("Zahl vertippt", "miner 11 soll zu mir kommen", redet(sagt(`miner 1`))),
		satz("Ja dazu", "ja genau den", macht(map[int]string{21: "follow|protect"})),
		satz("ein Buchstabe", "h", redet()),
		satz("Verbot", "Falke, auf gar keinen Fall wegfliegen", func(l Lage) string {
			if o := l.Befehl[11]; o != "" && o != "hold" {
				return "Falke bekam " + o
			}
			if len(ohne(l.Befehl, 11)) > 0 || l.Gesagt == "" {
				return "falsches Schiff oder keine Antwort"
			}
			return ""
		}),
		satz("Plaudern", "na, ausgeschlafen?", redet()),
		satz("zwei auf einmal", "Falke passt auf mich auf und Händler 2 geht handeln", macht(map[int]string{11: "protect|follow", 32: "auto_trade"})),
		satz("alle außer", "alle zu mir außer den Händlern", macht(map[int]string{11: "follow|protect", 12: "follow|protect", 21: "follow"})),
	}},
	{Name: "Auftrag des Spielers", Vorher: func(w *Welt) {
		w.Auftraege = []map[string]any{{"id": 501, "title": "Den Karrak-Transporter nach Lundre eskortieren", "kind": "Eskorte", "giver": "Freie Händler", "reward": "14.400 Cr", "seconds_left": 1500,
			"objective": "Transporter eskortieren: 1:10 / 7:48 (innerhalb von 8 km bleiben)", "where": map[string]any{"kind": "ship", "name": "Karrak 77", "sector": 5, "sector_name": "Tarsis", "ship": 777, "x": 3.0, "y": 4.0, "z": 0.0}}}
	}, Schritte: []Schritt{
		satz("was tun", "was muss ich bei dem Auftrag jetzt machen?", redet(sagt(`karrak`), sagtNie(`(?:dauert|kommst).{0,20}25 min`))),
		satz("Ziel unerreichbar", "ich komm da nie an, was soll das", redet(sagt(`\b8 ?km|nähe`), sagtNie(`(?:dauert|kommst).{0,20}25 min`))),
		satz("Lohn", "und was springt dabei raus?", redet(sagt(`14[.,\s]?400`))),
	}},
}

func ohne(m map[int]string, ids ...int) map[int]string {
	out := map[int]string{}
	for k, v := range m {
		out[k] = v
	}
	for _, id := range ids {
		delete(out, id)
	}
	return out
}
