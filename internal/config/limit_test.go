package config

import (
	"path/filepath"
	"testing"
)

func TestOpenRouterEchtesLimit(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), "config.json")
	if err := Save(pfad, Default()); err != nil {
		t.Fatal(err)
	}
	if err := MerkeOpenRouter(pfad, "2026-12-30", 1000, 60); err != nil {
		t.Fatal(err)
	}
	if n, err := Reserve(pfad, "2026-12-30", 50); err != nil || n != 61 {
		t.Fatalf("%d %v", n, err)
	}
	if err := MerkeOpenRouter(pfad, "2026-12-30", 50, 50); err != nil {
		t.Fatal(err)
	}
	if _, err := Reserve(pfad, "2026-12-30", 1000); err == nil {
		t.Fatal("echtes Limit nicht beachtet")
	}
	c := Config{OpenRouterEcht: 50, OpenRouterLimit: 1000}
	if c.Tagesgrenze("openrouter", 50) != 1000 || c.Tagesgrenze("cerebras", 7) != 7 {
		t.Fatal("eigene Einstellung geht vor")
	}
}
