package config

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestDPAPI(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	c := Default()
	c.Schluessel = "example-secret-key"
	if err := Save(path, c); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || bytes.Contains(raw, []byte(c.Schluessel)) {
		t.Fatal("key not protected")
	}
	got, err := Load(path)
	if err != nil || got.Schluessel != c.Schluessel {
		t.Fatal("round trip failed", err)
	}
}
