package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	openRouterStandardBasis = "https://openrouter.ai/api/v1"
	openRouterCacheDauer    = 10 * time.Minute
)

// OpenRouterModell bildet einen Eintrag aus GET /api/v1/models ab.
type OpenRouterModell struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	ContextLength int    `json:"context_length"`
	Pricing       struct {
		Prompt     json.RawMessage `json:"prompt"`
		Completion json.RawMessage `json:"completion"`
		Request    json.RawMessage `json:"request"`
	} `json:"pricing"`
	SupportedParameters []string `json:"supported_parameters"`
	Architecture        struct {
		Modality         string   `json:"modality"`
		InputModalities  []string `json:"input_modalities"`
		OutputModalities []string `json:"output_modalities"`
	} `json:"architecture"`
	Endpoints []string `json:"endpoints"`
}

type openRouterAntwort struct {
	Data []OpenRouterModell `json:"data"`
}

// ParseOpenRouterModelle liest die Modell-Liste (Antwort von /models).
// Akzeptiert sowohl {"data":[...]} als auch eine direkte Liste [...].
func ParseOpenRouterModelle(body []byte) ([]OpenRouterModell, error) {
	text := strings.TrimSpace(string(body))
	if text == "" {
		return nil, fmt.Errorf("leere Modell-Liste")
	}
	if strings.HasPrefix(text, "[") {
		var liste []OpenRouterModell
		if err := json.Unmarshal(body, &liste); err != nil {
			return nil, fmt.Errorf("Modell-Liste nicht lesbar: %w", err)
		}
		return liste, nil
	}
	var antwort openRouterAntwort
	if err := json.Unmarshal(body, &antwort); err != nil {
		return nil, fmt.Errorf("Modell-Liste nicht lesbar: %w", err)
	}
	return antwort.Data, nil
}

func preisText(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return ""
	}
	var str string
	if json.Unmarshal(raw, &str) == nil {
		return strings.TrimSpace(str)
	}
	return s
}

func preisIstNull(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return false
	}
	return f == 0
}

// IstFreiesChatModell ist die HARTE Regel: nur Modelle mit Preis 0 fuer
// Eingabe UND Ausgabe (bzw. Kennung mit Endung ":free", wenn keine Preise
// gemeldet sind) und die Chat-Antworten erzeugen koennen.
func IstFreiesChatModell(m OpenRouterModell) bool {
	prompt := preisText(m.Pricing.Prompt)
	completion := preisText(m.Pricing.Completion)
	request := preisText(m.Pricing.Request)
	istFreeID := strings.HasSuffix(strings.ToLower(strings.TrimSpace(m.ID)), ":free")

	if prompt == "" || completion == "" {
		// Ohne gemeldete Preise nur die ausdrueckliche :free-Kennung zulassen
		// und auch dann keine zusaetzliche Anfrage-Gebuehr akzeptieren.
		if !istFreeID || prompt != "" || completion != "" {
			return false
		}
		if request != "" && !preisIstNull(request) {
			return false
		}
	} else {
		if !preisIstNull(prompt) || !preisIstNull(completion) {
			return false
		}
		// Manche Modelle verlangen zusaetzlich Geld pro Anfrage.
		if request != "" && !preisIstNull(request) {
			return false
		}
	}

	return schreibtText(m)
}

// schreibtText schliesst reine Bild- und Audiomodelle aus.
func schreibtText(m OpenRouterModell) bool {
	if len(m.Architecture.OutputModalities) > 0 {
		hatText := false
		for _, mod := range m.Architecture.OutputModalities {
			if strings.EqualFold(strings.TrimSpace(mod), "text") {
				hatText = true
				break
			}
		}
		if !hatText {
			return false
		}
	}
	if len(m.Endpoints) > 0 {
		hatChat := false
		for _, ep := range m.Endpoints {
			ep = strings.TrimRight(strings.ToLower(strings.TrimSpace(ep)), "/")
			if ep == "chat/completions" || strings.HasSuffix(ep, "/chat/completions") {
				hatChat = true
				break
			}
		}
		if !hatChat {
			return false
		}
	}
	return strings.TrimSpace(m.ID) != ""
}

func modellHatTools(m OpenRouterModell) bool {
	for _, p := range m.SupportedParameters {
		if strings.EqualFold(strings.TrimSpace(p), "tools") {
			return true
		}
	}
	return false
}

// ModellHatBildEingabe prueft die Eingabe-Modalitaeten aus den
// OpenRouter-Modelldaten (input_modalities bzw. modality vor "->").
func ModellHatBildEingabe(m OpenRouterModell) bool {
	if len(m.Architecture.InputModalities) > 0 {
		for _, mod := range m.Architecture.InputModalities {
			if strings.EqualFold(strings.TrimSpace(mod), "image") {
				return true
			}
		}
		return false
	}
	eingabe := m.Architecture.Modality
	if i := strings.Index(eingabe, "->"); i >= 0 {
		eingabe = eingabe[:i]
	}
	for _, teil := range strings.FieldsFunc(eingabe, func(r rune) bool {
		return r == '+' || r == ',' || r == '/' || r == ' '
	}) {
		if strings.EqualFold(strings.TrimSpace(teil), "image") {
			return true
		}
	}
	return false
}

// IstFreiesVisionModell: kostenlos, chat-tauglich und mit Bilderkennung.
func IstFreiesVisionModell(m OpenRouterModell) bool {
	return IstFreiesChatModell(m) && ModellHatBildEingabe(m)
}

// FiltereFreieModelle wendet die harte Preis-Regel an und sortiert stabil:
// zuerst Modelle mit Werkzeug-/Function-Calling, danach alphabetisch nach ID.
func FiltereFreieModelle(roh []OpenRouterModell) []ModelInfo {
	gesehen := make(map[string]bool, len(roh))
	var frei []ModelInfo
	for _, m := range roh {
		if !IstFreiesVisionModell(m) {
			continue
		}
		id := strings.TrimSpace(m.ID)
		if gesehen[id] {
			continue
		}
		gesehen[id] = true
		name := strings.TrimSpace(m.Name)
		if name == "" {
			name = id
		}
		frei = append(frei, ModelInfo{
			ID:             id,
			Name:           name,
			Free:           true,
			SupportsTools:  modellHatTools(m),
			SupportsVision: true,
			ContextLength:  m.ContextLength,
		})
	}
	sort.SliceStable(frei, func(i, j int) bool {
		if frei[i].SupportsTools != frei[j].SupportsTools {
			return frei[i].SupportsTools
		}
		li := strings.ToLower(frei[i].ID)
		lj := strings.ToLower(frei[j].ID)
		if li != lj {
			return li < lj
		}
		return frei[i].ID < frei[j].ID
	})
	return frei
}

// OpenRouterClient ist ein vollwertiger Anbieter: Modell-Liste laden, hart auf
// kostenlose Modelle filtern, bei 429/Modellfehler automatisch weiterschalten.
type OpenRouterClient struct {
	BeforeAttempt func() error
	basisURL      string
	apiKey        string
	hc            *http.Client
	logf          func(string)
	jetzt         func() time.Time
	cacheDauer    time.Duration

	mu            sync.Mutex
	holMu         sync.Mutex
	roh           []OpenRouterModell
	frei          []ModelInfo
	filterFinger  uint64
	filterGueltig bool
	aktivID       string
	geholt        time.Time
	modelleOK     bool
}

// openRouterFinger berechnet einen schnellen Fingerabdruck aller Felder, die
// die Freistellung und Sortierung der Modell-Liste beeinflussen. Solange die
// Rohliste gleich bleibt, muss nicht erneut sortiert und gefiltert werden.
func openRouterFinger(liste []OpenRouterModell) uint64 {
	h := fnv.New64a()
	add := func(s string) {
		_, _ = h.Write([]byte(s))
		_, _ = h.Write([]byte{0})
	}
	addInt := func(n int) {
		if n < 0 {
			n = 0
		}
		var buf [20]byte
		i := len(buf)
		if n == 0 {
			i--
			buf[i] = '0'
		}
		for n > 0 {
			i--
			buf[i] = byte('0' + n%10)
			n /= 10
		}
		_, _ = h.Write(buf[i:])
		_, _ = h.Write([]byte{0})
	}
	for _, m := range liste {
		add(m.ID)
		add(m.Name)
		add(string(m.Pricing.Prompt))
		add(string(m.Pricing.Completion))
		add(string(m.Pricing.Request))
		addInt(m.ContextLength)
		addInt(len(m.Architecture.OutputModalities))
		for _, x := range m.Architecture.OutputModalities {
			add(x)
		}
		addInt(len(m.SupportedParameters))
		for _, x := range m.SupportedParameters {
			add(x)
		}
		addInt(len(m.Endpoints))
		for _, x := range m.Endpoints {
			add(x)
		}
		_, _ = h.Write([]byte{1})
	}
	return h.Sum64()
}

// filtereLocked aktualisiert c.frei aus c.roh, aber nur wenn sich die Rohdaten
// seit dem letzten Filtern geaendert haben. Aufrufer halten c.mu.
func (c *OpenRouterClient) filtereLocked() {
	f := openRouterFinger(c.roh)
	if c.filterGueltig && c.filterFinger == f {
		return
	}
	c.frei = FiltereFreieModelle(c.roh)
	c.filterFinger = f
	c.filterGueltig = true
}

func newOpenRouterClient(basisURL, apiKey string, hc *http.Client, logf func(string)) *OpenRouterClient {
	if strings.TrimSpace(basisURL) == "" {
		basisURL = openRouterStandardBasis
	}
	if hc == nil {
		hc = defaultHTTPClient()
	}
	if logf == nil {
		logf = func(string) {}
	}
	return &OpenRouterClient{
		basisURL:   strings.TrimRight(strings.TrimSpace(basisURL), "/"),
		apiKey:     strings.TrimSpace(apiKey),
		hc:         hc,
		logf:       logf,
		jetzt:      time.Now,
		cacheDauer: openRouterCacheDauer,
	}
}

// ManagedQuota kennzeichnet, dass der OpenRouter-Router die Tagesanfragen
// selbst ueber BeforeAttempt zaehlt.
func (c *OpenRouterClient) ManagedQuota() {}

func (c *OpenRouterClient) modelsURL() string { return c.basisURL + "/models" }
func (c *OpenRouterClient) chatURL() string   { return c.basisURL + "/chat/completions" }

func (c *OpenRouterClient) ensureModelle(ctx context.Context, immerNeu bool) error {
	c.mu.Lock()
	habe := c.modelleOK
	frisch := c.cacheDauer > 0 && c.jetzt().Sub(c.geholt) < c.cacheDauer
	if habe && frisch && !immerNeu {
		c.filtereLocked() // vor jeder Verwendung erneut pruefen
		c.aktivPruefenLocked()
		c.mu.Unlock()
		return nil
	}
	c.mu.Unlock()

	// Nur ein Aufruf holt die Liste; parallele Begleiter warten und nutzen
	// anschliessend den frischen Cache statt dieselbe Anfrage zu wiederholen.
	c.holMu.Lock()
	defer c.holMu.Unlock()
	if !immerNeu {
		c.mu.Lock()
		habe = c.modelleOK
		frisch = c.cacheDauer > 0 && c.jetzt().Sub(c.geholt) < c.cacheDauer
		if habe && frisch {
			c.filtereLocked()
			c.aktivPruefenLocked()
			c.mu.Unlock()
			return nil
		}
		c.mu.Unlock()
	}
	return c.modelleHolen(ctx)
}

func (c *OpenRouterClient) modelleHolen(ctx context.Context) error {
	headers := map[string]string{
		"Accept": "application/json",
	}
	if c.apiKey != "" {
		headers["Authorization"] = "Bearer " + c.apiKey
	}
	status, hdr, body, err := doJSON(ctx, c.hc, http.MethodGet, c.modelsURL(), headers, nil, "OpenRouter")
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		ae := fehlerAusAntwort("OpenRouter", status, hdr, body)
		ae.Nachricht = Redact(ae.Nachricht, c.apiKey)
		return ae
	}
	roh, err := ParseOpenRouterModelle(body)
	if err != nil {
		return &APIError{Anbieter: "OpenRouter", Status: status, Art: "parse", Nachricht: "Modell-Liste war nicht lesbar."}
	}
	c.mu.Lock()
	c.roh = roh
	c.geholt = c.jetzt()
	c.modelleOK = true
	c.filtereLocked()
	c.aktivPruefenLocked()
	c.mu.Unlock()
	return nil
}

func (c *OpenRouterClient) aktivPruefenLocked() {
	if len(c.frei) == 0 {
		c.aktivID = ""
		return
	}
	if !hatModellID(c.frei, c.aktivID) {
		c.aktivID = c.frei[0].ID
	}
}

func hatModellID(liste []ModelInfo, id string) bool {
	for _, m := range liste {
		if m.ID == id {
			return true
		}
	}
	return false
}

// ActiveModel liefert das aktive (kostenlose) Modell, leer vor dem ersten Laden.
func (c *OpenRouterClient) ActiveModel() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.aktivID
}

// Models liefert eine Kopie der zuletzt gefilterten kostenlosen Modelle.
func (c *OpenRouterClient) Models() []ModelInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.frei = FiltereFreieModelle(c.roh) // vor jeder Verwendung erneut filtern
	c.aktivPruefenLocked()
	return append([]ModelInfo(nil), c.frei...)
}

// kandidaten liefert die erlaubten kostenlosen Modelle, beginnend beim aktiven.
// Bei Werkzeug-Anfragen werden Modelle mit Tool-Unterstuetzung bevorzugt
// (gibt es keine, werden alle freien Chat-Modelle genommen).
func (c *OpenRouterClient) kandidaten(mitWerkzeugen bool) []ModelInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.filtereLocked() // harte Regel, bei jedem Aufruf geprueft
	c.aktivPruefenLocked()
	if len(c.frei) == 0 {
		return nil
	}
	liste := c.frei
	if mitWerkzeugen {
		var mitTools []ModelInfo
		for _, m := range c.frei {
			if m.SupportsTools {
				mitTools = append(mitTools, m)
			}
		}
		if len(mitTools) == 0 {
			return nil
		}
		liste = mitTools
	}
	start := 0
	for i, m := range liste {
		if m.ID == c.aktivID {
			start = i
			break
		}
	}
	// Rotierte Kopie: aktives Modell zuerst, dann der Rest in stabiler Reihenfolge.
	rot := make([]ModelInfo, 0, len(liste))
	rot = append(rot, liste[start:]...)
	rot = append(rot, liste[:start]...)
	return rot
}

// vorAufrufNochmalFiltern prueft unmittelbar vor dem HTTP-Aufruf erneut, ob
// das Modell noch auf der frisch gefilterten Liste steht. Kostenpflichtige
// Modelle werden so nie benutzt.
func (c *OpenRouterClient) vorAufrufNochmalFiltern(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.filtereLocked()
	for _, m := range c.frei {
		if m.ID == id {
			return true
		}
	}
	return false
}

func (c *OpenRouterClient) setzeAktiv(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if hatModellID(c.frei, id) {
		c.aktivID = id
	}
}

func openRouterWechselSinnvoll(err error) bool {
	ae, ok := AsAPIError(err)
	if !ok {
		// Zeitueberschreitung/Netzfehler: anderes Modell kann helfen, muss aber nicht.
		return false
	}
	switch ae.Art {
	case "rate_limit", "model", "server":
		return true
	}
	// 400/404/429 werden von fehlerAusAntwort schon eingeordnet; 429 zaehlt
	// auch dann als Wechselgrund, wenn die Art anders benannt waere.
	return ae.Status == http.StatusTooManyRequests ||
		ae.Status == http.StatusNotFound ||
		ae.Status == http.StatusBadRequest ||
		ae.Status >= 500
}

func kurzGrund(err error) string {
	if ae, ok := AsAPIError(err); ok {
		if ae.Status == http.StatusTooManyRequests {
			if ae.RetryAfter > 0 {
				return fmt.Sprintf("HTTP 429 (Ratenlimit, bitte %d Sekunden warten).", int(ae.RetryAfter.Seconds()+0.999))
			}
			return "HTTP 429 (Ratenlimit oder Tagesgrenze)."
		}
		if ae.Nachricht != "" {
			return fmt.Sprintf("HTTP %d (%s).", ae.Status, kurz(ae.Nachricht, 160))
		}
		return fmt.Sprintf("HTTP %d.", ae.Status)
	}
	return "einen Fehler."
}

// Chat fragt das aktive kostenlose Modell; bei 429 oder Modellfehler wird
// automatisch das naechste kostenlose Modell versucht und der Wechsel ins
// Protokoll geschrieben (einfache Sprache).
func (c *OpenRouterClient) Chat(ctx context.Context, req Request) (*Response, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if c.apiKey == "" {
		return nil, &APIError{Anbieter: "OpenRouter", Art: "auth", Nachricht: "Kein OpenRouter-Schluessel eingetragen."}
	}
	if err := c.ensureModelle(ctx, false); err != nil {
		return nil, err
	}
	c.mu.Lock()
	hatRoh := len(c.roh) > 0
	c.mu.Unlock()
	if !hatRoh {
		return nil, &APIError{Anbieter: "OpenRouter", Art: "parse", Nachricht: "Modell-Liste ist leer."}
	}

	mitTools := len(req.Tools) > 0
	kandidaten := c.kandidaten(mitTools)
	if len(kandidaten) == 0 {
		if mitTools {
			return nil, &APIError{Anbieter: "OpenRouter", Art: "model", Nachricht: "OpenRouter hat gerade kein kostenloses Chat-Modell mit Bilderkennung. Versuche es spaeter noch einmal."}
		}
		return nil, &APIError{Anbieter: "OpenRouter", Art: "model", Nachricht: "OpenRouter hat gerade kein kostenloses Chat-Modell mit Bilderkennung gemeldet."}
	}

	var letzterFehler error
	for i, k := range kandidaten {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if !c.vorAufrufNochmalFiltern(k.ID) {
			// Modell ist nicht mehr kostenlos/gelistet: ueberspringen.
			continue
		}
		c.setzeAktiv(k.ID)

		headers := map[string]string{
			"Accept":        "application/json",
			"Authorization": "Bearer " + c.apiKey,
			"X-Title":       "Wingvox",
		}
		if c.BeforeAttempt != nil {
			if err := c.BeforeAttempt(); err != nil {
				return nil, err
			}
		}
		antwort, err := openAIChat(ctx, c.hc, c.chatURL(), headers, k.ID, "max_tokens", "OpenRouter", "openrouter", req)
		if err == nil {
			if antwort.Model == "" {
				antwort.Model = k.ID
			}
			return antwort, nil
		}
		if ae, ok := AsAPIError(err); ok {
			ae.Nachricht = Redact(ae.Nachricht, c.apiKey)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		letzterFehler = err
		if !openRouterWechselSinnvoll(err) {
			return nil, err
		}
		// Das Tageslimit gilt fuer alle Gratis-Modelle zusammen, und jeder weitere
		// Versuch wuerde nur Anfragen verbrennen. Deshalb auch hoechstens drei.
		if ae, ok := AsAPIError(err); ok && strings.Contains(strings.ToLower(ae.Nachricht), "per-day") || i >= 2 {
			return nil, err
		}
		naechstes := ""
		for j := i + 1; j < len(kandidaten); j++ {
			if c.vorAufrufNochmalFiltern(kandidaten[j].ID) {
				naechstes = kandidaten[j].ID
				break
			}
		}
		if naechstes != "" {
			c.logf(fmt.Sprintf("OpenRouter: Modell %s meldet %s Ich wechsle zum naechsten kostenlosen Modell: %s.",
				k.ID, kurzGrund(err), naechstes))
		} else {
			c.logf(fmt.Sprintf("OpenRouter: Modell %s meldet %s Kein weiteres kostenloses Modell mehr uebrig.",
				k.ID, kurzGrund(err)))
		}
	}
	if letzterFehler == nil {
		letzterFehler = &APIError{Anbieter: "OpenRouter", Art: "model", Nachricht: "Kein kostenloses Modell konnte benutzt werden."}
	}
	if ae, ok := AsAPIError(letzterFehler); ok {
		ae.Nachricht = fmt.Sprintf("Alle %d versuchten kostenlosen Modelle sind gescheitert. Letzter Fehler: %s", len(kandidaten), ae.Nachricht)
		return nil, ae
	}
	return nil, letzterFehler
}

// OpenRouterBezahlteModelle holt die Modelle, die Befehle geben koennen und nicht
// kostenlos sind. Die Liste ist oeffentlich und braucht keinen Schluessel.
func OpenRouterBezahlteModelle(ctx context.Context, hc *http.Client) ([]ModelInfo, error) {
	c := newOpenRouterClient("", "", hc, nil)
	if err := c.modelleHolen(ctx); err != nil {
		return nil, err
	}
	return FiltereBezahlteModelle(c.roh), nil
}

// FiltereBezahlteModelle sortiert nach Kennung. Die Fassungen ":batch" antworten
// erst nach Minuten bis Stunden und taugen nicht fuer Funk.
func FiltereBezahlteModelle(roh []OpenRouterModell) []ModelInfo {
	var out []ModelInfo
	for _, m := range roh {
		if !modellHatTools(m) || !schreibtText(m) || IstFreiesChatModell(m) || strings.HasSuffix(m.ID, ":batch") {
			continue
		}
		out = append(out, ModelInfo{ID: m.ID, Name: m.Name, SupportsTools: true, SupportsVision: ModellHatBildEingabe(m), ContextLength: m.ContextLength})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
