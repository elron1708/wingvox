// Package webui ist die neue Wingvox-Oberflaeche: eine eingebettete Seite, die
// ein kleiner Server nur auf 127.0.0.1 ausliefert. Gezeigt wird sie im eigenen
// Programmfenster ueber WebView2, die Anzeige-Komponente von Windows.
//
// Schutz: Jede Anfrage braucht den beim Start gewuerfelten Schluessel, und Host
// sowie Herkunft muessen die eigene Adresse sein. So kann keine fremde Webseite
// im Browser des Nutzers Wingvox bedienen. Der API-Schluessel des Anbieters
// wird nie an die Seite geschickt.
package webui

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed seite
var dateien embed.FS

// Pilot ist ein Begleiter in der Anzeige.
type Pilot struct {
	Name     string `json:"name"`
	Status   string `json:"status"` // getrennt, verbinde, wartet, arbeitet
	Fehler   string `json:"fehler,omitempty"`
	Spruch   string `json:"spruch,omitempty"`
	SpruchAm int64  `json:"spruchAm,omitempty"` // Unix-Millisekunden
}

// Zeile ist ein Eintrag im Funkprotokoll.
type Zeile struct {
	Zeit  string `json:"zeit"`
	Art   string `json:"art"` // antwort, ereignis, aktion, info, fehler, gedanke
	Pilot string `json:"pilot,omitempty"`
	Text  string `json:"text"`
}

// Einstellungen sind die aenderbaren Werte. Der API-Schluessel fehlt bewusst.
type Einstellungen struct {
	Anbieter           string   `json:"anbieter"`
	SchluesselGesetzt  bool     `json:"schluesselGesetzt"`
	Modell             string   `json:"modell"`
	BasisURL           string   `json:"basisUrl"`
	Crew               []string `json:"crew"` // immer 8 Plaetze
	Storyteller        bool     `json:"storyteller"`
	Bildschirm         bool     `json:"bildschirm"`
	SparModus          bool     `json:"sparModus"`
	FallbackLokal      bool     `json:"fallbackLokal"`
	Autostart          bool     `json:"autostart"`
	AutoUpdate         bool     `json:"autoUpdate"`
	Leise              bool     `json:"leise"`
	Kontext            int      `json:"kontext"` // Token der lokalen KI, 0 = automatisch
	SpielOrdner        string   `json:"spielOrdner"`
	Sprache            string   `json:"sprache"`
	Schriftstufe       int      `json:"schriftstufe"`
	StimmeTippZu       bool     `json:"stimmeTippZu"`
	Verbunden          []string `json:"verbunden"` // Dienste mit hinterlegtem Schluessel
	ErzaehlerAnbieter  string   `json:"erzaehlerAnbieter"`
	ErzaehlerModell    string   `json:"erzaehlerModell"`
	ErzaehlerBereit    bool     `json:"erzaehlerBereit"`   // hat neben der lokalen Crew einen eigenen Dienst
	ErzaehlerPC        bool     `json:"erzaehlerPC"`       // das grosse Modell liegt auf dem PC
	ErzaehlerPCModell  string   `json:"erzaehlerPCModell"` // das Modell, das zur Grafikkarte passt
	ErzaehlerPCGB      int      `json:"erzaehlerPCGB"`
	ErzaehlerPCPassend bool     `json:"erzaehlerPCPassend"` // und es ist auch eingestellt
	ErzaehlerPCRat     string   `json:"erzaehlerPCRat"`     // wie gut die Grafikkarte reicht
	ErzaehlerPCPasst   bool     `json:"erzaehlerPCPasst"`
	Entfernt           []string `json:"entfernt"`        // Namen herausgenommener Dienste, auf die der Nutzer noch hingewiesen wird
	ChatGPTNeu         bool     `json:"chatgptNeu"`      // erster Hinweis zur Nutzung des Abos steht aus
	ChatGPTLimit       bool     `json:"chatgptLimit"`    // das Limit des Abos ist erreicht
	OpenRouterEcht     int      `json:"openrouterEcht"`  // von OpenRouter gemeldet, 0 = noch unbekannt
	OpenRouterLimit    int      `json:"openrouterLimit"` // 0 = Standard, -1 = Wingvox bremst nicht
}

// ModellWahl ist ein Eintrag der Modellliste.
type ModellWahl struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Hinweis     string `json:"hinweis,omitempty"`
	Installiert bool   `json:"installiert"`
	Groesse     string `json:"groesse,omitempty"` // Download, zum Beispiel „ca. 2,5 GB“
	Empfohlen   bool   `json:"empfohlen"`
	Eigen       bool   `json:"eigen,omitempty"` // selbst in das Ollama von Wingvox geladen
}

// Anbieter ist ein waehlbarer KI-Dienst.
type Anbieter struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	Kostenlos bool         `json:"kostenlos"`
	Kosten    string       `json:"kosten"`
	Anleitung string       `json:"anleitung"`
	HatLink   bool         `json:"hatLink"`
	Modelle   []ModellWahl `json:"modelle"`
}

// GrakaWarnung sagt, dass Spiel und lokale KI nicht zusammen auf die Karte passen.
type GrakaWarnung struct {
	Belegt int     `json:"belegt"`
	Gesamt int     `json:"gesamt"`
	Bedarf float64 `json:"bedarf"`
	Laeuft bool    `json:"laeuft"` // die KI ist schon geladen
}

// Befund ist eine Zeile der KI-Pruefung.
type Befund struct {
	Gut  bool   `json:"gut"`
	Text string `json:"text"`
}

// KiPruefung ist das Ergebnis von „Jetzt prüfen“.
type KiPruefung struct {
	Gut    bool     `json:"gut"`
	Titel  string   `json:"titel"`
	Zeilen []Befund `json:"zeilen"`
}

// GeladenesModell ist ein Modell im Wingvox-Ordner, das sich loeschen laesst.
type GeladenesModell struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Groesse string `json:"groesse"`
	Benutzt bool   `json:"benutzt"`
}

// Ladefrage zaehlt auf, was geladen wuerde. Ohne Bestaetigung geschieht nichts.
type Ladefrage struct {
	Laden []Ladeteil `json:"laden"`
}

type Ladeteil struct {
	Was     string `json:"was"`
	Quelle  string `json:"quelle"`
	Groesse string `json:"groesse"`
}

// Neuerung ist eine Version mit dem, was sie besser macht.
type Neuerung struct {
	Version string          `json:"version"`
	Punkte  []NeuerungPunkt `json:"punkte"`
}

// NeuerungPunkt ist eine Verbesserung in einem Titel und einem Satz.
type NeuerungPunkt struct {
	Titel string `json:"titel"`
	Text  string `json:"text"`
}

// Stand ist der komplette Zustand fuer die Seite.
type Stand struct {
	Version        string        `json:"version"`
	Status         string        `json:"status"`
	StatusText     string        `json:"statusText"`
	Fehler         string        `json:"fehler,omitempty"`
	Laeuft         bool          `json:"laeuft"`
	Startet        bool          `json:"startet"`
	Stoppt         bool          `json:"stoppt"`
	WartetSpiel    bool          `json:"wartetSpiel"`
	Piloten        []Pilot       `json:"piloten"`
	Protokoll      []Zeile       `json:"protokoll"`
	AktivesModell  string        `json:"aktivesModell"`
	ErzHeute       int           `json:"erzHeute"`  // Anfragen des Storytellers heute
	ErzGrenze      int           `json:"erzGrenze"` // sein Tageslimit, 0 = keines
	WarteErz       bool          `json:"warteErz"`  // die laufende Anmeldung gilt dem Storyteller
	Token          int           `json:"token"`
	Gespart        int           `json:"gespart"`
	Geschwiegen    int           `json:"geschwiegen"`
	Heute          int           `json:"heute"`
	Grenze         int           `json:"grenze"`
	Einstellungen  Einstellungen `json:"einstellungen"`
	Anbieter       []Anbieter    `json:"anbieter"`
	Empfehlung     string        `json:"empfehlung"`
	PCGeprueft     bool          `json:"pcGeprueft"`
	PasstLokal     bool          `json:"passtLokal"` // die lokale KI passt auf die Grafikkarte
	GrakaUnbekannt bool          `json:"grakaUnbekannt"`
	LokalLaeuft    bool          `json:"lokalLaeuft"`
	LokalProzent   int           `json:"lokalProzent"`
	LokalText      string        `json:"lokalText,omitempty"`
	TestLaeuft     bool          `json:"testLaeuft"`
	TestText       string        `json:"testText,omitempty"`
	Graka          *GrakaWarnung `json:"graka,omitempty"`  // Grafikspeicher zu voll fuer die lokale KI
	Spiel          string        `json:"spiel"`            // aus, offen (laeuft), bereit (Spielstand antwortet)
	Gleich         int           `json:"gleich,omitempty"` // Sekunden bis zum Verbinden von selbst
	KiTest         string        `json:"kiTest,omitempty"` // Fortschritt des Modellvergleichs
	Update         string        `json:"update,omitempty"`
	Mitschnitt     bool          `json:"mitschnitt,omitempty"` // Testversion schreibt mit
	Testname       string        `json:"testname,omitempty"`   // zum Beispiel test7
	Warte          string        `json:"warte,omitempty"`      // Dienst, auf dessen Anmeldung gewartet wird
	Erfolg         string        `json:"erfolg,omitempty"`     // gute Nachricht nach der Einrichtung
	Beendet        bool          `json:"beendet,omitempty"`
	Neu            bool          `json:"neu,omitempty"` // nach einem Update, bis die Neuerungen gelesen sind
}

// Backend verbindet die Seite mit dem Programm.
type Backend interface {
	Stand() Stand
	// Aktion fuehrt einen Knopfdruck aus. Das Ergebnis geht als JSON zurueck.
	Aktion(name string, daten json.RawMessage) (any, error)
}

// Server liefert die Oberflaeche aus.
type Server struct {
	backend Backend
	token   string
	adresse string
	port    string

	// Rueckruf nimmt die Antwort der Browser-Anmeldung entgegen (vor Neu-Nutzung setzen).
	Rueckruf func(url.Values) error
	srv      *http.Server
	takt     time.Duration

	jeVerbunden atomic.Bool
	laufend     atomic.Int32 // Knopfdruecke, auf deren Ergebnis die Seite wartet
	letzte      atomic.Int64 // wann das letzte Ergebnis kam, Unix-Nanosekunden
	ende        chan struct{}
	endeOnce    sync.Once
}

// Neu startet den Server auf einem freien Port von 127.0.0.1.
func Neu(b Backend) (*Server, error) {
	roh := make([]byte, 24)
	if _, err := rand.Read(roh); err != nil {
		return nil, err
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := &Server{
		backend: b, token: hex.EncodeToString(roh), adresse: l.Addr().String(),
		port: strconv.Itoa(l.Addr().(*net.TCPAddr).Port),
		takt: 400 * time.Millisecond, ende: make(chan struct{}),
	}
	seite, err := fs.Sub(dateien, "seite")
	if err != nil {
		_ = l.Close()
		return nil, err
	}
	mux := http.NewServeMux()
	statisch := http.FileServer(http.FS(seite))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" && !s.erlaubt(r.URL.Query().Get("t")) {
			http.Error(w, "Kein Zugriff", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		statisch.ServeHTTP(w, r)
	})
	mux.HandleFunc("/strom", s.strom)
	mux.HandleFunc("/anmeldung", s.anmeldung)
	mux.HandleFunc("/aktion/", s.aktion)
	s.srv = &http.Server{Handler: s.nurEigene(mux), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = s.srv.Serve(l) }()
	return s, nil
}

// Adresse ist die vollstaendige Startadresse samt Zugangsschluessel.
func (s *Server) Adresse() string { return "http://" + s.adresse + "/?t=" + s.token }

func (s *Server) erlaubt(t string) bool {
	return subtle.ConstantTimeCompare([]byte(t), []byte(s.token)) == 1
}

func (s *Server) nurEigene(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o := r.Header.Get("Origin")
		// Nur die Rueckkehr von der Anmeldeseite kommt unter "localhost" an; sie
		// ist durch ihren Einmal-Wert (state) geschuetzt.
		if r.URL.Path == "/anmeldung" && r.Method == http.MethodGet && r.Host == "localhost:"+s.port {
			h.ServeHTTP(w, r)
			return
		}
		if r.Host != s.adresse || (o != "" && o != "http://"+s.adresse) {
			http.Error(w, "Kein Zugriff", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// RueckrufChatGPT ist die Adresse fuer die Anmeldung mit ChatGPT. OpenAI verlangt
// 127.0.0.1 und immer denselben Pfad, nur der Port darf wechseln.
func (s *Server) RueckrufChatGPT() string { return "http://" + s.adresse + "/anmeldung" }

// RueckrufAdresse ist die Adresse, zu der die Anmeldeseite zurueckkehrt.
func (s *Server) RueckrufAdresse() string { return "http://localhost:" + s.port + "/anmeldung" }

func (s *Server) anmeldung(w http.ResponseWriter, r *http.Request) {
	titel, text := "Geschafft!", "Wingvox ist angemeldet. Du kannst dieses Fenster schließen und zu Wingvox zurückkehren.<br><br>Wingvox is signed in. You can close this window and return to Wingvox."
	if s.Rueckruf == nil {
		http.NotFound(w, r)
		return
	}
	if err := s.Rueckruf(r.URL.Query()); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		titel, text = "Das hat nicht geklappt", html.EscapeString(err.Error())
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Referrer-Policy", "no-referrer")
	_, _ = io.WriteString(w, `<!doctype html><meta charset="utf-8"><title>Wingvox</title><body style="background:#0B1A40;color:#EDF1FC;font:24px/1.5 'Segoe UI',sans-serif;display:grid;place-items:center;min-height:90vh;text-align:center"><main style="max-width:36rem"><h1 style="color:#FF9330">`+titel+`</h1><p>`+text+`</p></main>`)
}

// felder zerlegt den Zustand in seine obersten Felder.
func felder(s Stand) (map[string]json.RawMessage, error) {
	b, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	var f map[string]json.RawMessage
	return f, json.Unmarshal(b, &f)
}

// unterschied liefert nur, was sich geaendert hat. Weggefallene Felder werden null.
func unterschied(alt, neu map[string]json.RawMessage) map[string]json.RawMessage {
	d := map[string]json.RawMessage{}
	for k, v := range neu {
		if !bytes.Equal(alt[k], v) {
			d[k] = v
		}
	}
	for k := range alt {
		if _, da := neu[k]; !da {
			d[k] = json.RawMessage("null")
		}
	}
	return d
}

// strom schickt erst den ganzen Zustand und danach nur noch, was sich aendert.
func (s *Server) strom(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok || !s.erlaubt(r.URL.Query().Get("t")) {
		http.Error(w, "Kein Zugriff", http.StatusForbidden)
		return
	}
	s.jeVerbunden.Store(true)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	t := time.NewTicker(s.takt)
	defer t.Stop()
	var alt map[string]json.RawMessage
	zuletzt := time.Now()
	for {
		zeile := ""
		// Ohne Version ist das Programm noch nicht so weit.
		if stand := s.backend.Stand(); stand.Version != "" {
			neu, err := felder(stand)
			if err != nil {
				return
			}
			if d := unterschied(alt, neu); len(d) > 0 {
				b, err := json.Marshal(d)
				if err != nil {
					return
				}
				alt, zeile = neu, "data: "+string(b)+"\n\n"
			}
		}
		if zeile == "" && time.Since(zuletzt) > 15*time.Second {
			zeile = ": noch da\n\n" // haelt die Verbindung offen
		}
		if zeile != "" {
			if _, err := io.WriteString(w, zeile); err != nil {
				return
			}
			fl.Flush()
			zuletzt = time.Now()
		}
		select {
		case <-r.Context().Done():
			return
		case <-s.ende:
			return
		case <-t.C:
		}
	}
}

func (s *Server) aktion(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Path[len("/aktion/"):]
	if r.Method != http.MethodPost || !s.erlaubt(r.Header.Get("X-Wingvox")) {
		http.Error(w, "Kein Zugriff", http.StatusForbidden)
		return
	}
	knopf := name != "ansicht" // die meldet sich von selbst
	if knopf {
		s.laufend.Add(1)
	}
	daten, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	var ergebnis any
	if err == nil {
		ergebnis, err = s.backend.Aktion(name, daten)
	}
	if knopf {
		s.letzte.Store(time.Now().UnixNano())
		s.laufend.Add(-1)
	}
	w.Header().Set("Content-Type", "application/json")
	antwort := map[string]any{"ok": err == nil, "ergebnis": ergebnis}
	if err != nil {
		antwort["fehler"] = err.Error()
	}
	_ = json.NewEncoder(w).Encode(antwort)
}

// JeOffen meldet, ob sich die Seite seit dem Laden gemeldet hat.
func (s *Server) JeOffen() bool { return s.jeVerbunden.Load() }

// Geschlossen merkt sich, dass die Anzeige entladen ist.
func (s *Server) Geschlossen() { s.jeVerbunden.Store(false) }

// AktionSeit meldet, ob die Seite noch auf ein Ergebnis wartet oder seit dem
// Zeitpunkt eines bekommen hat.
func (s *Server) AktionSeit(t time.Time) bool {
	return s.laufend.Load() > 0 || s.letzte.Load() > t.UnixNano()
}

// Stop beendet den Server und offene Verbindungen.
func (s *Server) Stop() {
	s.endeOnce.Do(func() { close(s.ende) })
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := s.srv.Shutdown(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		_ = s.srv.Close()
	}
}
