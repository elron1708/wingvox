// spieltest laesst eine echte lokale KI im nachgestellten Spiel (internal/spielsim)
// Befehle ausfuehren und prueft, was dort wirklich geschieht:
//
//	go run ./tools/spieltest -modell wingvox-nemotron-bolt:e4b [-nur Gefahr]
//
// Mit -storyteller spielt die KI den Storyteller, so wie ein Cloud-Modell ihn
// spielt. -anweisung ist die Antwort des echten Spiels auf take_pilot als JSON.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"regexp"

	"galaxyspar/internal/companion"
	"galaxyspar/internal/provider"
	"galaxyspar/internal/spielsim"
)

func main() {
	url := flag.String("url", "http://127.0.0.1:11434", "Adresse von Ollama")
	modell := flag.String("modell", "", "Name des Modells in Ollama")
	nur := flag.String("nur", "", "nur Runden, deren Name darauf passt")
	regie := flag.Bool("storyteller", false, "den Storyteller testen statt der Crew")
	lokal := flag.Bool("lokal", false, "Storyteller so führen wie mit lokaler KI")
	anweisung := flag.String("anweisung", "", "Datei mit der Anleitung des Spiels für den Storyteller")
	lagen := flag.String("lagen", "", "Datei mit Lagen aus einem Mitschnitt für -storyteller -lokal")
	frei := flag.String("frei", "", "Datei mit der Einladung des Spiels: Crew frei spielen lassen wie eine grosse KI, -url zeigt dann auf einen OpenAI-Dienst")
	laut := flag.Bool("v", false, "jede Antwort der KI zeigen")
	flag.Parse()
	companion.OhneTempo = true // hier rechnet meist nur der Prozessor
	if *modell == "" {
		flag.Usage()
		os.Exit(2)
	}
	passt := regexp.MustCompile(*nur)
	gut, alle, sek := 0, 0, 0.0
	zaehle := func(e spielsim.Ergebnis) {
		alle++
		sek += e.Sekunden
		if e.Fehler == "" {
			gut++
		}
		fmt.Println(e)
	}
	if *regie {
		b := spielsim.Regiebesetzung{Name: *modell, Lokal: *lokal}
		var err error
		if *lokal {
			b.Modell = provider.NewOllamaClient(*url, *modell, false, nil)
		} else if b.Modell, err = provider.New(provider.Settings{Preset: "custom", BaseURL: *url + "/v1", Model: *modell}); err != nil {
			ende(err)
		}
		if *laut {
			b.Modell = mitleser{b.Modell}
		}
		if *anweisung != "" {
			roh, err := os.ReadFile(*anweisung)
			if err == nil {
				err = json.Unmarshal(roh, &b.Anweisung)
			}
			if err != nil {
				ende(err)
			}
		}
		runden := spielsim.Regierunden
		if *lokal {
			runden = spielsim.GefuehrteRunden
			if *lagen != "" {
				var l []spielsim.Echtlage
				roh, err := os.ReadFile(*lagen)
				if err == nil {
					err = json.Unmarshal(roh, &l)
				}
				if err != nil {
					ende(err)
				}
				runden = nil
				for _, x := range l {
					runden = append(runden, x.Runde())
				}
			}
		}
		for _, r := range runden {
			if !passt.MatchString(r.Name) {
				continue
			}
			if b.Ordner, err = os.MkdirTemp("", "spieltest"); err == nil {
				err = spielsim.SpieleRegie(context.Background(), r, b, zaehle)
				_ = os.RemoveAll(b.Ordner)
			}
			if err != nil {
				ende(err)
			}
		}
		schluss(*modell, gut, alle, sek)
		return
	}
	for _, r := range spielsim.Runden {
		if !passt.MatchString(r.Name) {
			continue
		}
		ordner, err := os.MkdirTemp("", "spieltest")
		if err == nil && *frei != "" {
			err = freieRunde(r, *frei, *url, *modell, ordner, *laut, zaehle)
			_ = os.RemoveAll(ordner)
		} else if err == nil {
			err = spielsim.Spiele(context.Background(), r, provider.NewOllamaClient(*url, *modell, false, nil), *modell, ordner, zaehle)
			_ = os.RemoveAll(ordner)
		}
		if err != nil {
			ende(err)
		}
	}
	schluss(*modell, gut, alle, sek)
}

func freieRunde(r spielsim.Runde, datei, url, modell, ordner string, laut bool, zaehle func(spielsim.Ergebnis)) error {
	roh, err := os.ReadFile(datei)
	if err != nil {
		return err
	}
	e := &spielsim.Einladung{}
	if err = json.Unmarshal(roh, e); err != nil {
		return err
	}
	m, err := provider.New(provider.Settings{Preset: "custom", BaseURL: url + "/v1", Model: modell})
	if err != nil {
		return err
	}
	m = ruhig{m}
	if laut {
		m = mitleser{m}
	}
	return spielsim.SpieleFrei(context.Background(), r, m, modell, ordner, e, zaehle)
}

func ende(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

func schluss(modell string, gut, alle int, sek float64) {
	fmt.Printf("%s: %d von %d richtig, %.1f s je Schritt\n", modell, gut, alle, sek/float64(max(alle, 1)))
	if gut < alle {
		os.Exit(3)
	}
}

// ruhig laesst die KI kaum wuerfeln: Ein Befehl soll jedes Mal gleich ausfallen.
type ruhig struct{ provider.ChatModel }

func (m ruhig) Chat(ctx context.Context, r provider.Request) (*provider.Response, error) {
	r.Temperature = 0.1
	return m.ChatModel.Chat(ctx, r)
}

// mitleser schreibt mit, was die KI antwortet.
type mitleser struct{ provider.ChatModel }

func (m mitleser) Chat(ctx context.Context, r provider.Request) (*provider.Response, error) {
	if n := len(r.Messages); n > 0 {
		fmt.Printf("   > %.1500s\n", r.Messages[n-1].Content)
	}
	a, err := m.ChatModel.Chat(ctx, r)
	if err != nil {
		fmt.Println("   ! ", err)
		return a, err
	}
	fmt.Printf("   < %s\n", a.Text)
	for _, t := range a.ToolCalls {
		fmt.Printf("   < %s %s\n", t.Name, t.Arguments)
	}
	return a, nil
}
