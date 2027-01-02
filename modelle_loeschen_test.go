package main

import (
	"testing"

	"galaxyspar/internal/config"
	"galaxyspar/internal/lokal"
)

func TestWebModelle(t *testing.T) {
	c := config.Default()
	c.Anbieter, c.Modell, c.Sprache = "ollama", lokal.StandardModell().ID, "de"
	m := webModelle(c, []lokal.Geladen{{ID: c.Modell, Bytes: 6180447839}, {ID: "eigenes:12b", Bytes: 1}})
	if !m[0].Benutzt || m[0].Groesse != "6,2 GB" || m[0].Name == c.Modell || m[1].Benutzt || m[1].Name != "eigenes:12b" {
		t.Fatalf("%+v", m)
	}
}
