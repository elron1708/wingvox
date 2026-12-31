package webui

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

type attrappe struct{ letzte string }

func (a *attrappe) Stand() Stand {
	return Stand{Version: "test", Einstellungen: Einstellungen{SchluesselGesetzt: true}}
}
func (a *attrappe) Aktion(name string, d json.RawMessage) (any, error) {
	a.letzte = name + string(d)
	if name == "kaputt" {
		return nil, errors.New("geht nicht")
	}
	return "gut", nil
}

func TestZugriffsschutz(t *testing.T) {
	b := &attrappe{}
	s, err := Neu(b)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	basis := "http://" + s.adresse
	anfrage := func(methode, url, token, origin, host string) (int, string) {
		r, _ := http.NewRequest(methode, url, strings.NewReader(`{}`))
		r.Header.Set("X-Wingvox", token)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if host != "" {
			r.Host = host
		}
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		text, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(text)
	}
	if c, _ := anfrage("GET", basis+"/", "", "", ""); c != 403 {
		t.Errorf("Seite ohne Schluessel: %d", c)
	}
	if c, text := anfrage("GET", s.Adresse(), "", "", ""); c != 200 || !strings.Contains(text, "Wingvox") {
		t.Errorf("Seite mit Schluessel: %d", c)
	}
	if c, _ := anfrage("POST", basis+"/aktion/start", "falsch", "", ""); c != 403 {
		t.Errorf("Aktion mit falschem Schluessel: %d", c)
	}
	if c, _ := anfrage("POST", basis+"/aktion/start", s.token, "https://boese.example", ""); c != 403 {
		t.Errorf("fremde Herkunft: %d", c)
	}
	if c, _ := anfrage("POST", basis+"/aktion/start", s.token, "", "boese.example"); c != 403 {
		t.Errorf("fremder Host: %d", c)
	}
	var code string
	s.Rueckruf = func(q url.Values) error {
		if q.Get("state") != "richtig" {
			return errors.New("gehört nicht hierher")
		}
		code = q.Get("code")
		return nil
	}
	if c, _ := anfrage("GET", basis+"/anmeldung?state=falsch&code=x", "", "", "localhost:"+s.port); c != 400 || code != "" {
		t.Errorf("fremde Anmeldung: %d %q", c, code)
	}
	if c, text := anfrage("GET", basis+"/anmeldung?state=richtig&code=abc", "", "", "localhost:"+s.port); c != 200 || code != "abc" || !strings.Contains(text, "Geschafft") {
		t.Errorf("Anmeldung: %d %q", c, code)
	}
	if c, _ := anfrage("GET", basis+"/", s.token, "", "localhost:"+s.port); c != 403 {
		t.Errorf("localhost darf sonst nichts: %d", c)
	}
	if c, _ := anfrage("GET", basis+"/aktion/start", s.token, "", ""); c != 403 || b.letzte != "" {
		t.Errorf("GET darf nichts ausloesen: %d %q", c, b.letzte)
	}
	if c, text := anfrage("POST", basis+"/aktion/start", s.token, basis, ""); c != 200 || !strings.Contains(text, `"ok":true`) || b.letzte != "start{}" {
		t.Errorf("gueltige Aktion: %d %s %q", c, text, b.letzte)
	}
	if _, text := anfrage("POST", basis+"/aktion/kaputt", s.token, "", ""); !strings.Contains(text, "geht nicht") {
		t.Errorf("Fehlertext fehlt: %s", text)
	}
}

func TestStrom(t *testing.T) {
	s, err := Neu(&attrappe{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	if s.JeOffen() {
		t.Fatal("noch hat sich kein Fenster gemeldet")
	}
	resp, err := http.Get("http://" + s.adresse + "/strom?t=" + s.token)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	zeile, _ := bufio.NewReader(resp.Body).ReadString('\n')
	if !strings.Contains(zeile, `"version":"test"`) || !s.JeOffen() {
		t.Fatalf("Strom liefert keinen Stand: %q", zeile)
	}
}

func TestUnterschied(t *testing.T) {
	a, err := felder(Stand{Version: "1", Status: "wartet", Fehler: "weg"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := felder(Stand{Version: "1", Status: "arbeitet"})
	d := unterschied(a, b)
	if len(d) != 2 || string(d["status"]) != `"arbeitet"` || string(d["fehler"]) != "null" {
		t.Fatalf("nur Status und Fehler haben sich geaendert: %v", d)
	}
	if len(unterschied(b, b)) != 0 || len(unterschied(nil, b)) != len(b) {
		t.Fatal("gleich heisst nichts senden, am Anfang alles")
	}
}

// Solange ein Ergebnis aussteht oder ungesehen ist, darf die Anzeige nicht weg.
func TestAktionSeit(t *testing.T) {
	s, err := Neu(&attrappe{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	druecke := func(name string) {
		r, _ := http.NewRequest("POST", "http://"+s.adresse+"/aktion/"+name, strings.NewReader(`{}`))
		r.Header.Set("X-Wingvox", s.token)
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	vorher := time.Now().Add(-time.Millisecond)
	if druecke("ansicht"); s.AktionSeit(vorher) {
		t.Error("die Meldung der Seite zaehlt nicht als Knopfdruck")
	}
	if druecke("hilfe"); !s.AktionSeit(vorher) {
		t.Error("ungesehenes Ergebnis nicht erkannt")
	}
	if s.AktionSeit(time.Now().Add(time.Second)) {
		t.Error("gesehenes Ergebnis haelt die Anzeige fest")
	}
	s.laufend.Add(1)
	if !s.AktionSeit(time.Now().Add(time.Second)) {
		t.Error("laufender Knopfdruck nicht erkannt")
	}
}
