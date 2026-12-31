// kitest vergleicht Modelle an einem OpenAI-kompatiblen Server (z. B.
// llama-server) mit den Funkaufgaben aus internal/kitest:
//
//	go run ./tools/kitest -url http://127.0.0.1:8080/v1 -modell qwen3.5-4b [-befehle spielbefehle.json]
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"galaxyspar/internal/config"
	"galaxyspar/internal/kitest"
	"galaxyspar/internal/provider"
)

func main() {
	url := flag.String("url", "http://127.0.0.1:8080/v1", "Adresse des Servers")
	modell := flag.String("modell", "lokal", "Name des Modells")
	befehle := flag.String("befehle", "", "Ordner mit spielbefehle.json aus Wingvox")
	ollama := flag.Bool("ollama", false, "Server ist Ollama; fragt genau so wie Wingvox")
	flag.Parse()
	if err := lauf(*url, *modell, *befehle, *ollama); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func lauf(url, modell, befehle string, ollama bool) error {
	m, err := provider.New(provider.Settings{Preset: "custom", BaseURL: url, Model: modell})
	if ollama {
		m, err = provider.NewOllamaClient(url, modell, false, nil), nil
	}
	if err != nil {
		return err
	}
	ordner, err := os.MkdirTemp("", "kitest")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(ordner) }()
	tools, echt := kitest.Befehle(filepath.Join(befehle, "config.json"))
	fmt.Println("echte Spielbefehle:", echt)
	b, err := kitest.Pruefe(context.Background(), modell, m, config.Default(), tools, ordner, nil)
	if err != nil {
		return err
	}
	fmt.Print(b.Zeilen())
	return nil
}
