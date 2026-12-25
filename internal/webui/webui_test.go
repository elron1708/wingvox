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

func TestStromUndFensterSchliessen(t *testing.T) {
	s, err := Neu(&attrappe{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	if s.Geschlossen(true) {
		t.Fatal("vor der ersten Verbindung ist nichts geschlossen")
	}
	resp, err := http.Get("http://" + s.adresse + "/strom?t=" + s.token)
	if err != nil {
		t.Fatal(err)
	}
	zeile, _ := bufio.NewReader(resp.Body).ReadString('\n')
	if !strings.Contains(zeile, `"version":"test"`) || !s.Offen() {
		t.Fatalf("Strom liefert keinen Stand: %q", zeile)
	}
	resp.Body.Close()
	for i := 0; i < 50 && s.Offen(); i++ {
		time.Sleep(50 * time.Millisecond)
	}
	if s.Geschlossen(true) {
		t.Fatal("kurze Luecke (Neuladen) darf nicht als Schliessen zaehlen")
	}
	s.mu.Lock()
	s.seitLeer = time.Now().Add(-3 * time.Second)
	s.mu.Unlock()
	if s.Geschlossen(false) {
		t.Fatal("ohne Abschied und bei lebendem Prozess nicht geschlossen")
	}
	if !s.Geschlossen(true) {
		t.Fatal("Prozess weg: geschlossen erwartet")
	}
	s.Erwarte()
	if s.Geschlossen(true) {
		t.Fatal("neu geoeffnetes Fenster darf nicht sofort als geschlossen gelten")
	}
}
