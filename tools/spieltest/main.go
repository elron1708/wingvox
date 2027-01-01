// spieltest laesst eine echte lokale KI im nachgestellten Spiel (internal/spielsim)
// Befehle ausfuehren und prueft, was dort wirklich geschieht:
//
//	go run ./tools/spieltest -modell wingvox-nemotron-bolt:e4b [-nur Gefahr]
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"regexp"

	"galaxyspar/internal/provider"
	"galaxyspar/internal/spielsim"
)

func main() {
	url := flag.String("url", "http://127.0.0.1:11434", "Adresse von Ollama")
	modell := flag.String("modell", "", "Name des Modells in Ollama")
	nur := flag.String("nur", "", "nur Runden, deren Name darauf passt")
	flag.Parse()
	if *modell == "" {
		flag.Usage()
		os.Exit(2)
	}
	passt := regexp.MustCompile(*nur)
	gut, alle, sek := 0, 0, 0.0
	for _, r := range spielsim.Runden {
		if !passt.MatchString(r.Name) {
			continue
		}
		ordner, err := os.MkdirTemp("", "spieltest")
		if err == nil {
			err = spielsim.Spiele(context.Background(), r, provider.NewOllamaClient(*url, *modell, false, nil), *modell, ordner, func(e spielsim.Ergebnis) {
				alle++
				sek += e.Sekunden
				if e.Fehler == "" {
					gut++
				}
				fmt.Println(e)
			})
			_ = os.RemoveAll(ordner)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	fmt.Printf("%s: %d von %d richtig, %.1f s je Schritt\n", *modell, gut, alle, sek/float64(max(alle, 1)))
	if gut < alle {
		os.Exit(3)
	}
}
