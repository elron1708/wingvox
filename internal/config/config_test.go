package config

import (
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
