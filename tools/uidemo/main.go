// uidemo zeigt die neue Oberflaeche mit erfundenen Daten im Browser, ohne
// Spiel, Konto und Windows: go run ./tools/uidemo [-leer] [-en] [-getrennt] [-voll] [-schrift 1]
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"sync"
	"time"

	"galaxyspar/internal/lokal"
	"galaxyspar/internal/provider"
	"galaxyspar/internal/webui"
)

type demo struct {
	mu sync.Mutex
	s  webui.Stand
}

func (d *demo) Stand() webui.Stand { d.mu.Lock(); defer d.mu.Unlock(); return d.s }

func (d *demo) Aktion(name string, daten json.RawMessage) (any, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch name {
	case "speichern":
		return true, json.Unmarshal(daten, &d.s.Einstellungen)
	case "anmelden":
		d.s.Warte = "openrouter"
	case "abbrechen":
		d.s.Warte = ""
	case "spiel": // nur Vorschau: naechster Schritt des gefuehrten Starts
		switch d.s.Spiel {
		case "aus":
			d.s.Spiel = "offen"
		case "offen":
			d.s.Spiel = "bereit"
		default:
			d.s.Einstellungen.Crew[0], d.s.Gleich = "Nova", 40
			d.s.Piloten = []webui.Pilot{{Name: "Nova", Status: "getrennt"}}
		}
	case "schluessel", "einfuegen":
		d.s.Warte, d.s.Einstellungen.SchluesselGesetzt = "", true
	case "kitest":
		return "Qwen3 4B: 29 von 31 richtig (erfundenes Beispiel)", nil
	case "hilfe":
		return "✅ Spiel gefunden?\n✅ KI antwortet\nAlles bereit.", nil
	case "start", "losfliegen":
		d.s.Laeuft, d.s.Status = true, "wartet"
		for i := range d.s.Piloten {
			d.s.Piloten[i].Status = "wartet"
		}
	case "stopp":
		d.s.Laeuft, d.s.Status = false, "getrennt"
		for i := range d.s.Piloten {
			d.s.Piloten[i].Status = "getrennt"
		}
	case "probefunk":
		d.s.Protokoll = append(d.s.Protokoll, webui.Zeile{Zeit: "20:20:00", Art: "probe", Pilot: "Nova", Text: "Nova hier. Ich fliege die Magpie und halte dir den Rücken frei."})
	case "lokal":
		d.s.LokalLaeuft, d.s.LokalProzent, d.s.LokalText = true, 42, "Qwen3 4B wird geladen: 1,0 von 2,5 GB"
	default:
		return nil, fmt.Errorf("In der Vorschau passiert bei %q nichts.", name)
	}
	return true, nil
}

func main() {
	leer := flag.Bool("leer", false, "erster Start ohne Einrichtung")
	en := flag.Bool("en", false, "englisch")
	getrennt := flag.Bool("getrennt", false, "eingerichtet, aber nicht verbunden")
	voll := flag.Bool("voll", false, "acht Begleiter")
	mitschnitt := flag.Bool("mitschnitt", false, "Testversion mit Mitschnitt")
	schrift := flag.Int("schrift", 0, "Schriftstufe 0 bis 2")
	flag.Parse()
	d := &demo{s: webui.Stand{Version: "Vorschau", Status: "getrennt", StatusText: "Drücke „Crew verbinden“, wenn dein Spielstand geladen ist.", Empfehlung: lokal.EmpfehlungFuer(16, true).Text(func(s string) string { return s })}}
	for _, p := range provider.Presets() {
		a := webui.Anbieter{ID: p.ID, Name: p.Name, Kostenlos: p.Kostenlos, Kosten: p.KostenSatz, Anleitung: p.KontoHinweis, HatLink: p.KontoLink != ""}
		if p.ID == "ollama" {
			for i, m := range lokal.Auswahl(func(string) bool { return false }) {
				a.Modelle = append(a.Modelle, webui.ModellWahl{ID: m.ID, Name: m.Anzeige + ", " + m.GroesseText, Hinweis: m.Beschreibung, Empfohlen: i == 0, Installiert: i == 0 && !*leer})
			}
		}
		for _, m := range append([]string{p.StandardModell}, p.Alternativen...) {
			if m != "" && p.ID != "ollama" {
				a.Modelle = append(a.Modelle, webui.ModellWahl{ID: m, Name: m})
			}
		}
		d.s.Anbieter = append(d.s.Anbieter, a)
	}
	e := &d.s.Einstellungen
	e.Crew, e.Anbieter, e.Leise, e.AutoUpdate, e.Sprache = make([]string, 8), "openrouter", true, true, "de"
	e.Verbunden = []string{}
	if *en {
		e.Sprache = "en"
	}
	d.s.Spiel, e.Schriftstufe, d.s.Mitschnitt = "aus", *schrift, *mitschnitt
	if *mitschnitt {
		d.s.Testname = "test"
	}
	namen := []string{"Nova", "Sam", "Anna", "Kestrel"}
	if *voll {
		namen = append(namen, "Bartholomäus", "Mira", "Tolga", "Juniper")
	}
	if !*leer {
		copy(e.Crew, namen)
		e.SchluesselGesetzt = true
		e.Verbunden = []string{"openrouter"}
		d.s.Laeuft, d.s.Status, d.s.Heute, d.s.Grenze, d.s.Geschwiegen, d.s.Token = true, "wartet", 14, 50, 143, 18240
		for i, n := range namen {
			p := webui.Pilot{Name: n, Status: "wartet"}
			if i == 0 {
				p.SpruchAm, p.Spruch = time.Now().Add(time.Hour).UnixMilli(), "Laderaum ist voll."
			}
			if i == 2 {
				p.Status = "arbeitet"
			}
			d.s.Piloten = append(d.s.Piloten, p)
		}
		d.s.Protokoll = []webui.Zeile{
			{Zeit: "20:02:11", Art: "info", Pilot: "Nova", Text: "Begleiter übernommen."},
			{Zeit: "20:04:40", Art: "antwort", Pilot: "Sam", Text: "Zwei Piraten am Sprungtor. Ich halte Abstand und bleibe bei dir."},
			{Zeit: "20:05:02", Art: "aktion", Pilot: "Sam", Text: "Werkzeug order benutzt."},
			{Zeit: "20:09:27", Art: "antwort", Pilot: "Nova", Text: "Hülle bei 82 Prozent, Schild steht wieder. Die Reparatur in Quelinos kostet rund 400 Credits."},
			{Zeit: "20:15:58", Art: "antwort", Pilot: "Nova", Text: "Laderaum ist voll. Ich bringe das Eis zur Station."},
		}
	}
	if *getrennt {
		_, _ = d.Aktion("stopp", nil)
		d.s.Spiel = "bereit"
	}
	s, err := webui.Neu(d)
	if err != nil {
		panic(err)
	}
	fmt.Println(s.Adresse())
	select {}
}
