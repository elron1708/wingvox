package updatecheck

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPruefeLiestReleaseAssets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v1.2.0","html_url":"https://example.test/rel","assets":[
			{"name":"Wingvox.exe","browser_download_url":"https://example.test/Wingvox.exe"},
			{"name":"pruefsumme.txt","browser_download_url":"https://example.test/pruefsumme.txt"}]}`))
	}))
	defer srv.Close()

	rel, err := pruefeMitURL(context.Background(), "1.1.1", srv.Client(), srv.URL)
	if err != nil {
		t.Fatalf("Pruefe: %v", err)
	}
	if !rel.NeuerAls || rel.Version != "v1.2.0" {
		t.Fatalf("unerwartetes Release: %+v", rel)
	}
	if rel.ExeURL != "https://example.test/Wingvox.exe" || rel.PruefsummeURL != "https://example.test/pruefsumme.txt" {
		t.Fatalf("Assets nicht uebernommen: %+v", rel)
	}
}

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

func TestUngueltigeVersionen(t *testing.T) {
	for _, s := range []string{"1.-2.3", "1.+2.3", "1.2.3--1"} {
		if _, err := VersionGroesser(s, "1.0.0"); err == nil {
			t.Errorf("ungueltige Version %q wurde akzeptiert", s)
		}
	}
	if neu, err := VersionGroesser("v1.2.1+build", "1.2.0"); err != nil || !neu {
		t.Errorf("Build-Metadaten falsch verglichen: neu=%v err=%v", neu, err)
	}
}

func TestWebAdressen(t *testing.T) {
	for _, s := range []string{"javascript:alert(1)", "file:///C:/Windows/calc.exe", "ftp://x", "", " ://"} {
		if istWebAdresse(s) {
			t.Errorf("gefaehrliche URL akzeptiert: %q", s)
		}
	}
	for _, s := range []string{"https://github.com/a", "http://example.test/x", "  https://ok.test/a b"} {
		if !istWebAdresse(s) {
			t.Errorf("gueltige URL abgelehnt: %q", s)
		}
	}
}
