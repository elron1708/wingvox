// uidemo zeigt die neue Oberflaeche mit erfundenen Daten im Browser, ohne
// Spiel, Konto und Windows: go run ./tools/uidemo [-leer] [-en] [-getrennt] [-voll] [-schrift 1]
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"strings"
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
		if strings.Contains(string(daten), "chatgpt") {
			e := &d.s.Einstellungen
			d.s.Warte, e.ChatGPTNeu, e.Verbunden, e.SchluesselGesetzt = "", true, append(e.Verbunden, "chatgpt"), true
			if strings.Contains(string(daten), "true") {
				e.ErzaehlerAnbieter, e.ErzaehlerBereit = "chatgpt", true
			} else {
				e.Anbieter = "chatgpt"
			}
		}
	case "chatgptGelesen":
		d.s.Einstellungen.ChatGPTNeu, d.s.Einstellungen.ChatGPTLimit = false, true
	case "chatgptNutzung", "chatgptRegeln":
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
	case "modelle":
		return []provider.ModelInfo{{ID: "anthropic/claude-haiku-5.5", Name: "Anthropic: Claude Haiku 5.5"}, {ID: "deepseek/deepseek-v4.1-flash", Name: "DeepSeek: DeepSeek V4.1 Flash"}}, nil
	case "kiPruefung":
		return webui.KiPruefung{Gut: true, Titel: "Alles in Ordnung, deine Crew kann reden und Befehle ausführen", Zeilen: []webui.Befund{
			{Gut: true, Text: "OpenRouter (nur kostenlose Modelle) antwortet. Benutztes Modell: google/gemma-4-31b-it:free"},
			{Gut: true, Text: "Befehle kommen richtig an. Getestet mit „Magpie, folge mir“."},
			{Gut: true, Text: "Antwort nach etwa 2 Sekunden."},
			{Gut: true, Text: "Kostenlos, du brauchst kein Abo. Heute benutzt: 15 von etwa 50 Gratis-Anfragen."}}}, nil
	case "kitest":
		return "Qwen3 4B: 29 von 31 richtig (erfundenes Beispiel)", nil
	case "modelleGeladen":
		return []webui.GeladenesModell{{ID: "a", Name: "Nemotron 3.5 Bolt E4B", Groesse: "6,2 GB", Benutzt: true}, {ID: "mein-modell:12b", Name: "mein-modell:12b", Groesse: "7,9 GB"}}, nil
	case "modellLoeschen":
		return "Modell gelöscht, 7,9 GB sind frei.", nil
	case "neuerungen":
		return []webui.Neuerung{{Version: "1.5.32", Punkte: []webui.NeuerungPunkt{
			{Titel: "Lokale KI erinnert sich", Text: "Erzählst du der Crew etwas, weiß sie es auch nach einem Neustart noch."},
			{Titel: "Token sparen vergisst weniger", Text: "Dein Gespräch bleibt länger im Gedächtnis."}}},
			{Version: "1.5.10", Punkte: []webui.NeuerungPunkt{{Titel: "Beispiel", Text: "Ein Punkt aus der Version davor."}}}}, nil
	case "neuGelesen":
		d.s.Neu = false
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
		if !strings.Contains(string(daten), `"bestaetigt":true`) {
			return webui.Ladefrage{Laden: []webui.Ladeteil{{Was: "Ollama", Quelle: "ollama.com", Groesse: "1,7 GB"}, {Was: "Qwen4 35B", Quelle: "huggingface.co", Groesse: "23,9 GB"}}}, nil
		}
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
	neu := flag.Bool("neu", false, "Neuerungen nach einem Update")
	lokale := flag.Bool("lokal", false, "Crew auf dem eigenen PC, Storyteller noch ohne Zugang")
	weg := flag.Bool("weg", false, "eingerichteter Dienst wurde herausgenommen")
	graka := flag.Bool("graka", false, "Grafikkarte zu voll")
	gb := flag.Int("gb", 16, "Grafikspeicher in GB, 0 heißt unbekannt")
	aus := flag.Bool("aus", false, "eingerichtet, das Spiel ist aus")
	flag.Parse()
	emp := lokal.EmpfehlungFuer(*gb, *gb > 0)
	d := &demo{s: webui.Stand{Version: "Vorschau", Status: "getrennt", StatusText: "Drücke „Crew verbinden“, wenn dein Spielstand geladen ist.", PCGeprueft: true, PasstLokal: lokal.GrakaReicht(*gb, *gb > 0), GrakaUnbekannt: *gb == 0, Empfehlung: emp.Text(func(s string) string { return s })}}
	d.s.Einstellungen.ErzaehlerPCPasst = *gb >= 22
	for _, p := range provider.Presets() {
		a := webui.Anbieter{ID: p.ID, Name: p.Name, Kostenlos: p.Kostenlos, Kosten: p.KostenSatz, Anleitung: p.KontoHinweis, HatLink: p.KontoLink != ""}
		if p.ID == "ollama" {
			for _, m := range lokal.Auswahl(func(string) bool { return false }) {
				a.Modelle = append(a.Modelle, webui.ModellWahl{ID: m.ID, Name: m.Anzeige + ", " + m.GroesseText, Groesse: strings.TrimSuffix(m.GroesseText, " (ungefähr)"), Hinweis: m.Beschreibung, Empfohlen: m.ID == emp.Modell.ID, Installiert: m.ID == emp.Modell.ID && !*leer})
			}
		}
		if p.ID == "ollama" && !*leer {
			a.Modelle = append(a.Modelle, webui.ModellWahl{ID: "mein-modell:12b", Name: "mein-modell:12b", Installiert: true, Eigen: true, Hinweis: "Dieses Modell hast du selbst geladen. Wingvox hat es nicht geprüft: Es kann Befehle falsch verstehen oder zu groß für deine Grafikkarte sein."})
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
	e.Verbunden, e.Entfernt = []string{}, []string{}
	if *weg {
		e.Entfernt = []string{"NVIDIA"}
	}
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
	d.s.Neu = *neu
	if *getrennt {
		_, _ = d.Aktion("stopp", nil)
		d.s.Spiel = "bereit"
	}
	if *aus {
		_, _ = d.Aktion("stopp", nil)
		d.s.Spiel = "aus"
	}
	if *lokale {
		e.Anbieter, e.Storyteller, e.Verbunden = "ollama", true, []string{}
		e.ErzaehlerPCGB = 19
		d.s.Grenze = 0
	}
	if *graka {
		_, _ = d.Aktion("stopp", nil)
		d.s.Graka = &webui.GrakaWarnung{Belegt: 18, Gesamt: 20, Bedarf: 3}
	}
	s, err := webui.Neu(d)
	if err != nil {
		panic(err)
	}
	fmt.Println(s.Adresse())
	select {}
}
