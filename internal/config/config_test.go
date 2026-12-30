package config

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestSaveParallelUndLesbar(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), "config.json")
	var wg sync.WaitGroup
	fehler := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			c := Default()
			c.BegleiterName = "Spar"
			c.AnfragenHeute = n
			if err := Save(pfad, c); err != nil {
				fehler <- err
				return
			}
			if _, err := Load(pfad); err != nil {
				fehler <- err
			}
		}(i)
	}
	wg.Wait()
	close(fehler)
	for err := range fehler {
		t.Fatalf("gleichzeitiges Speichern/Lesen: %v", err)
	}
	if _, err := Load(pfad); err != nil {
		t.Fatalf("Datei nach parallelem Speichern nicht lesbar: %v", err)
	}
}

func TestAutoUpdateDefaultUndSpeichern(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(pfad, []byte(`{"begleiterName":"Spar"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(pfad)
	if err != nil {
		t.Fatal(err)
	}
	if !c.AutoUpdate {
		t.Fatal("AutoUpdate muss bei alter config.json ohne Feld standardmaessig AN sein")
	}
	c.AutoUpdate = false
	if err := Save(pfad, c); err != nil {
		t.Fatal(err)
	}
	c, err = Load(pfad)
	if err != nil {
		t.Fatal(err)
	}
	if c.AutoUpdate {
		t.Fatal("AutoUpdate AUS ging beim Speichern verloren")
	}
}

func TestCrewLimit(t *testing.T) {
	c := Default()
	c.BegleiterName = "Nova"
	c.Weitere = [7]string{"B", "C", "D", "E", "F", "G", "H"}
	if n, e := c.Crew(); e != nil || len(n) != 8 {
		t.Fatal(n, e)
	}
	c.Weitere[6] = " nova "
	if _, e := c.Crew(); e == nil {
		t.Fatal("duplicate")
	}
	c.Weitere[6] = ""
	if n, _ := c.Crew(); len(n) != 7 {
		t.Fatal(n)
	}
}
func TestSharedQuota(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	day := "2026-12-24"
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() { defer wg.Done(); _, _ = Reserve(path, day, 5) }()
	}
	wg.Wait()
	if err := Save(path, Default()); err != nil {
		t.Fatal(err)
	}
	if c, e := Load(path); e != nil || c.AnfragenHeute != 5 {
		t.Fatal(c, e)
	}
	if _, e := Reserve(path, day, 5); e == nil {
		t.Fatal("limit")
	}
	if n, e := Reserve(path, "2026-12-25", 5); e != nil || n != 1 {
		t.Fatal(n, e)
	}
}

func TestReserveEigenesLimit(t *testing.T) {
	path, day := filepath.Join(t.TempDir(), "config.json"), "2026-12-29"
	for _, f := range []struct {
		eigen, heute int
		frei         bool
	}{{0, 49, true}, {0, 50, false}, {1000, 50, true}, {1000, 1000, false}, {OhneLimit, 5000, true}} {
		c := Default()
		c.OpenRouterLimit, c.AnfragenDatum, c.AnfragenHeute = f.eigen, day, f.heute
		if err := writeConfig(path, c); err != nil {
			t.Fatal(err)
		}
		n, err := Reserve(path, day, 50)
		if (err == nil) != f.frei || f.frei && n != f.heute+1 {
			t.Errorf("%+v: %d %v", f, n, err)
		}
	}
}
