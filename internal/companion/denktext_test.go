package companion

import (
	"strings"
	"testing"

	"galaxyspar/internal/config"
)

func TestErsteAntwortWirdAngekuendigt(t *testing.T) {
	c := &Controller{cfg: config.Config{Anbieter: "ollama"}}
	if s := c.denkText(); !strings.Contains(s, "erste Antwort") {
		t.Fatalf("Hinweis fehlt: %q", s)
	}
	c.geantwortet = true
	if s := c.denkText(); strings.Contains(s, "erste Antwort") {
		t.Fatalf("Hinweis bleibt stehen: %q", s)
	}
	c = &Controller{cfg: config.Config{Anbieter: "openrouter"}}
	if s := c.denkText(); strings.Contains(s, "erste Antwort") {
		t.Fatalf("Hinweis auch beim Internetdienst: %q", s)
	}
}
