package wissen

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAenderungen(t *testing.T) {
	ordner := t.TempDir()
	daten := filepath.Join(ordner, "GalaxyUnwritten", "Content", "Data")
	if err := os.MkdirAll(daten, 0o755); err != nil {
		t.Fatal(err)
	}
	text := "# Changelog\r\n- A line starts with a bold title\r\n## [Unreleased]\r\n- **Secret:** Not yet.\r\n## [2.1.0] – 2027-01-02\r\n### Gameplay\r\n- **New ship:** It flies. Fast.\r\n## [2.0.0] – 2027-01-01\r\n- **Old:** Thing.\r\n"
	if err := os.WriteFile(filepath.Join(daten, "Changelog.md"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	got := Aenderungen(ordner)
	if len(got) != 2 || got[0] != (Aenderung{"2.1.0", "2027-01-02", "New ship", "It flies. Fast."}) || got[1].Version != "2.0.0" {
		t.Fatalf("%+v", got)
	}
	if Aenderungen(t.TempDir()) != nil {
		t.Error("ohne Datei gibt es nichts zu lesen")
	}
}
