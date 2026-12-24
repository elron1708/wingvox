package updatecheck

import "testing"

func TestVersionGroesser(t *testing.T) {
	faelle := []struct {
		k, a string
		neu  bool
	}{
		{"v1.2.0", "1.1.0", true},
		{"1.1.0", "1.1.0", false},
		{"v1.0.9", "1.1.0", false},
		{"v1.1.1", "1.1.0", true},
		{"v2.0.0", "1.9.9", true},
		{"v1.2.0-beta", "1.1.0", true},
		{"v1.1.0", "1.1.0-beta", true},
	}
	for _, f := range faelle {
		got, err := VersionGroesser(f.k, f.a)
		if err != nil {
			t.Fatalf("VersionGroesser(%q,%q): %v", f.k, f.a, err)
		}
		if got != f.neu {
			t.Errorf("VersionGroesser(%q,%q)=%v, erwartet %v", f.k, f.a, got, f.neu)
		}
	}
	for _, s := range []string{"", "abc", "1.2"} {
		if _, err := VersionGroesser(s, "1.1.0"); err == nil {
			t.Errorf("ungueltige Version %q muss einen Fehler liefern", s)
		}
	}
}
