package provider

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

// ChatGPT ist die Nutzung ueber das eigene ChatGPT-Abo ("Sign in with ChatGPT").
// OpenAI oeffnet das fuer quelloffene Programme auf dem PC des Nutzers.
// Quelle: https://developers.openai.com/siwc/token-sharing-open-source
const ChatGPT = "chatgpt"

const (
	chatGPTAussteller   = "https://auth.openai.com"
	chatGPTBasis        = "https://api.openai.com/v1"
	chatGPTErstanmelder = "dynamic_agent_client"
	chatGPTRecht        = "chatgpt.tokens.use.direct"
	// ChatGPTNutzung ist die Seite, auf der man sein Limit sieht.
	ChatGPTNutzung = "https://chatgpt.com/#settings"
)

// Gruende, zu denen die Oberflaeche einen eigenen Text hat (APIError.Grund).
const (
	GrundChatGPTAnmelden = "chatgpt-anmelden"
	GrundChatGPTLimit    = "chatgpt-limit"
	GrundChatGPTAbo      = "chatgpt-abo"
	GrundChatGPTPause    = "chatgpt-pause"
)

// chatGPTZugang liegt verschluesselt in einer eigenen Datei: Die Schluessel
// wechseln laufend, ein Speichern der Einstellungen darf sie nie zuruecksetzen.
// Name und E-Mail, die OpenAI mitschickt, werden nicht aufgehoben.
type chatGPTZugang struct {
	Geraet    string    `json:"geraet"`           // bleibt fuer diese Installation gleich
	Kennung   string    `json:"kennung,omitzero"` // von OpenAI fuer dieses Konto vergeben
	Konto     string    `json:"konto,omitzero"`
	Zugriff   string    `json:"zugriff,omitzero"`
	Erneuern  string    `json:"erneuern,omitzero"`
	Bis       time.Time `json:"bis,omitzero"`
	Begruesst bool      `json:"begruesst,omitzero"`
}

type chatGPTKonto struct {
	erneuert sync.Mutex // nur eine Erneuerung zugleich, der alte Schluessel gilt danach nicht mehr
	mu       sync.Mutex
	z        chatGPTZugang
	pfad     string
	schutz   func(string, bool) (string, error)
	offen    bool // die letzte Anmeldung kam nie zurueck
	limit    bool

	aussteller, basis string
	hc                *http.Client
}

var chatGPT = &chatGPTKonto{aussteller: chatGPTAussteller, basis: chatGPTBasis}

// LadeChatGPT liest den gespeicherten Zugang. schutz ver- und entschluesselt.
func LadeChatGPT(pfad string, schutz func(string, bool) (string, error)) error {
	return chatGPT.lade(pfad, schutz)
}

// ChatGPTAngemeldet sagt, ob ein ChatGPT-Konto verbunden ist.
func ChatGPTAngemeldet() bool { return chatGPT.angemeldet() }

// ChatGPTNeu: Nach der ersten Anmeldung steht der Hinweis auf das Abo noch aus.
func ChatGPTNeu() bool {
	chatGPT.mu.Lock()
	defer chatGPT.mu.Unlock()
	return chatGPT.z.Erneuern != "" && !chatGPT.z.Begruesst
}

// ChatGPTGelesen merkt sich, dass der Hinweis gelesen ist.
func ChatGPTGelesen() error {
	chatGPT.mu.Lock()
	defer chatGPT.mu.Unlock()
	chatGPT.z.Begruesst = true
	return chatGPT.sichere()
}

// ChatGPTLimit: Die letzte Anfrage scheiterte am Limit des Abos.
func ChatGPTLimit() bool {
	chatGPT.mu.Lock()
	defer chatGPT.mu.Unlock()
	return chatGPT.limit
}

// ChatGPTAbmelden loescht den Zugang auf dem PC und zieht ihn bei OpenAI zurueck.
// Der Fehler sagt nur, dass OpenAI das Zurueckziehen nicht bestaetigt hat.
func ChatGPTAbmelden(ctx context.Context) error { return chatGPT.abmelden(ctx) }

func (k *chatGPTKonto) lade(pfad string, schutz func(string, bool) (string, error)) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.pfad, k.schutz, k.z = pfad, schutz, chatGPTZugang{}
	b, err := os.ReadFile(pfad)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	klar, err := schutz(strings.TrimSpace(string(b)), false)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(klar), &k.z)
}

// sichere schreibt den Zugang. k.mu ist gehalten.
func (k *chatGPTKonto) sichere() error {
	if k.pfad == "" {
		return nil
	}
	b, err := json.Marshal(k.z)
	if err != nil {
		return err
	}
	geheim, err := k.schutz(string(b), true)
	if err != nil {
		return err
	}
	neu := k.pfad + ".neu"
	if err := os.WriteFile(neu, []byte(geheim), 0o600); err != nil {
		return err
	}
	return os.Rename(neu, k.pfad)
}

func (k *chatGPTKonto) angemeldet() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.z.Erneuern != ""
}

func (k *chatGPTKonto) setzeLimit(an bool) {
	k.mu.Lock()
	k.limit = an
	k.mu.Unlock()
}

// ChatGPTAnmeldung ist eine laufende Anmeldung im Browser.
type ChatGPTAnmeldung struct {
	k                      *chatGPTKonto
	geheim, state, nonce   string
	kennung, konto, geraet string
	rueckruf               string
}

// NeueChatGPTAnmeldung bereitet eine Anmeldung vor. rueckruf muss mit
// http://127.0.0.1 beginnen, nur der Port darf sich spaeter aendern.
func NeueChatGPTAnmeldung(rueckruf string) (*ChatGPTAnmeldung, error) {
	return chatGPT.neueAnmeldung(rueckruf)
}

func (k *chatGPTKonto) neueAnmeldung(rueckruf string) (*ChatGPTAnmeldung, error) {
	a := &ChatGPTAnmeldung{k: k, rueckruf: rueckruf}
	for _, ziel := range []*string{&a.geheim, &a.state, &a.nonce} {
		var err error
		if *ziel, err = zufall(); err != nil {
			return nil, err
		}
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.z.Geraet == "" {
		id, err := neueUUID()
		if err != nil {
			return nil, err
		}
		k.z.Geraet = "urn:uuid:" + id
		if err := k.sichere(); err != nil {
			return nil, err
		}
	}
	a.geraet, a.kennung, a.konto = k.z.Geraet, k.z.Kennung, k.z.Konto
	if k.offen { // mit der alten Kennung ging es nicht weiter, also neu anlegen
		a.kennung, a.konto = "", ""
	}
	k.offen = true
	return a, nil
}

func neueUUID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

// URL ist die Seite, die im Browser geoeffnet wird.
func (a *ChatGPTAnmeldung) URL() string {
	h := sha256.Sum256([]byte(a.geheim))
	q := url.Values{
		"client_id":             {a.kennung},
		"ext_agent_host_id":     {a.geraet},
		"response_type":         {"code"},
		"redirect_uri":          {a.rueckruf},
		"scope":                 {"openid profile email offline_access resource.invoke " + chatGPTRecht},
		"resource":              {chatGPTBasis},
		"state":                 {a.state},
		"nonce":                 {a.nonce},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(h[:])},
		"code_challenge_method": {"S256"},
	}
	if a.kennung == "" {
		q.Set("client_id", chatGPTErstanmelder)
		q.Set("agent_name_hint", "Wingvox")
	}
	return a.k.aussteller + "/api/accounts/authorize?" + q.Encode()
}

// Passt prueft, ob die Rueckmeldung zu dieser Anmeldung gehoert.
func (a *ChatGPTAnmeldung) Passt(state string) bool {
	return subtle.ConstantTimeCompare([]byte(a.state), []byte(state)) == 1
}

// Einloesen nimmt die Rueckmeldung des Browsers und speichert den Zugang.
func (a *ChatGPTAnmeldung) Einloesen(ctx context.Context, q url.Values) error {
	k := a.k
	k.mu.Lock()
	k.offen = false
	k.mu.Unlock()
	fehler := func(art, grund, text string) error {
		return &APIError{Anbieter: "ChatGPT", Art: art, Grund: grund, Nachricht: text}
	}
	if q.Get("code") == "" {
		return fehler("auth", GrundChatGPTAnmelden, "Die Anmeldung wurde nicht bestaetigt ("+kurz(textSaeubern(q.Get("error")), 60)+").")
	}
	neu := q.Get("client_id")
	if a.kennung == "" && (neu == "" || neu == chatGPTErstanmelder) {
		return fehler("parse", GrundChatGPTAnmelden, "OpenAI hat keine Kennung mitgeschickt.")
	}
	anderes := func() error {
		k.mu.Lock()
		k.z.Kennung, k.z.Konto = "", ""
		err := k.sichere()
		k.mu.Unlock()
		return errors.Join(fehler("auth", GrundChatGPTAnmelden, "Das ist ein anderes ChatGPT-Konto als beim letzten Mal."), err)
	}
	if a.kennung != "" && neu != "" && neu != a.kennung {
		return anderes()
	}
	if neu == "" {
		neu = a.kennung
	}
	t, err := k.hole(ctx, url.Values{"grant_type": {"authorization_code"}, "client_id": {neu}, "code": {q.Get("code")},
		"code_verifier": {a.geheim}, "redirect_uri": {a.rueckruf}, "resource": {chatGPTBasis}})
	if err != nil {
		return err
	}
	konto, err := k.pruefeAusweis(ctx, t.Ausweis, neu, a.nonce)
	if err != nil {
		return fehler("auth", GrundChatGPTAnmelden, err.Error())
	}
	if a.konto != "" && a.konto != konto {
		return anderes()
	}
	if t.Erneuern == "" || !slices.Contains(strings.Fields(t.Rechte), chatGPTRecht) {
		return fehler("auth", GrundChatGPTAbo, "Das Abo ist fuer Wingvox nicht freigegeben.")
	}
	k.erneuert.Lock()
	defer k.erneuert.Unlock()
	k.mu.Lock()
	defer k.mu.Unlock()
	k.z.Kennung, k.z.Konto, k.limit = neu, konto, false
	listenMu.Lock() // ein anderes Konto hat andere Modelle
	delete(listen, ChatGPT)
	listenMu.Unlock()
	return k.uebernimm(t)
}

type chatGPTSchluessel struct {
	Zugriff  string `json:"access_token"`
	Erneuern string `json:"refresh_token"`
	Ausweis  string `json:"id_token"`
	Sekunden int    `json:"expires_in"`
	Rechte   string `json:"scope"`
}

// uebernimm speichert neue Schluessel. k.mu ist gehalten.
func (k *chatGPTKonto) uebernimm(t chatGPTSchluessel) error {
	k.z.Zugriff, k.z.Bis = t.Zugriff, time.Now().Add(time.Duration(t.Sekunden)*time.Second)
	if t.Erneuern != "" {
		k.z.Erneuern = t.Erneuern
	}
	return k.sichere()
}

func (k *chatGPTKonto) sende(ctx context.Context, methode, adresse string, form url.Values) (int, http.Header, []byte, error) {
	ctx, ab := context.WithTimeout(ctx, 25*time.Second)
	defer ab()
	req, err := http.NewRequestWithContext(ctx, methode, adresse, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, nil, nil, err
	}
	req.Header.Set("Accept", "application/json")
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	hc := k.hc
	if hc == nil {
		hc = defaultHTTPClient()
	}
	resp, err := hc.Do(req)
	if err != nil { // der Fehler nennt nie den Inhalt der Anfrage
		return 0, nil, nil, &APIError{Anbieter: "ChatGPT", Art: "network", Nachricht: "Verbindung zu OpenAI fehlgeschlagen."}
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, nil, nil, &APIError{Anbieter: "ChatGPT", Art: "network", Nachricht: "Antwort konnte nicht gelesen werden."}
	}
	return resp.StatusCode, resp.Header, b, nil
}

// hole tauscht einen Code oder den Erneuerungsschluessel gegen neue Schluessel.
func (k *chatGPTKonto) hole(ctx context.Context, form url.Values) (t chatGPTSchluessel, err error) {
	status, kopf, b, err := k.sende(ctx, http.MethodPost, k.aussteller+"/api/accounts/oauth/token", form)
	if err != nil {
		return t, err
	}
	if status != http.StatusOK {
		ae := fehlerAusAntwort("ChatGPT", status, kopf, b)
		var f struct {
			Error json.RawMessage `json:"error"`
		}
		_ = json.Unmarshal(b, &f)
		if art := string(f.Error); strings.Contains(art, "invalid_grant") || strings.Contains(art, "refresh_token_") || status == http.StatusUnauthorized {
			ae.Art, ae.Grund = "auth", GrundChatGPTAnmelden
		}
		return t, ae
	}
	if json.Unmarshal(b, &t) != nil || t.Zugriff == "" {
		return t, &APIError{Anbieter: "ChatGPT", Art: "parse", Nachricht: "Es kam kein Zugang zurueck."}
	}
	if t.Sekunden <= 0 {
		t.Sekunden = 3600
	}
	return t, nil
}

func nichtAngemeldet() error {
	return &APIError{Anbieter: "ChatGPT", Art: "auth", Grund: GrundChatGPTAnmelden, Nachricht: "Nicht mit ChatGPT angemeldet."}
}

// schluessel liefert einen gueltigen Zugriffsschluessel. abgelehnt ist einer, den
// OpenAI gerade zurueckgewiesen hat, sonst leer.
func (k *chatGPTKonto) schluessel(ctx context.Context, abgelehnt string) (string, error) {
	gueltig := func(rest time.Duration) string {
		k.mu.Lock()
		defer k.mu.Unlock()
		if k.z.Zugriff != "" && k.z.Zugriff != abgelehnt && time.Until(k.z.Bis) > rest {
			return k.z.Zugriff
		}
		return ""
	}
	if s := gueltig(5 * time.Minute); s != "" {
		return s, nil
	}
	k.erneuert.Lock()
	defer k.erneuert.Unlock()
	if s := gueltig(5 * time.Minute); s != "" { // ein anderer war schneller
		return s, nil
	}
	k.mu.Lock()
	z := k.z
	k.mu.Unlock()
	if z.Erneuern == "" {
		return "", nichtAngemeldet()
	}
	// Ein Abbruch mittendrin wuerde den neuen Schluessel verlieren.
	t, err := k.hole(context.WithoutCancel(ctx), url.Values{"grant_type": {"refresh_token"}, "client_id": {z.Kennung},
		"refresh_token": {z.Erneuern}, "resource": {chatGPTBasis}})
	if err != nil {
		if ae, ok := AsAPIError(err); ok && ae.Grund == GrundChatGPTAnmelden {
			k.mu.Lock()
			k.vergiss()
			err = errors.Join(err, k.sichere())
			k.mu.Unlock()
			return "", err
		}
		if s := gueltig(20 * time.Second); s != "" {
			return s, nil
		}
		return "", err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	// Laesst sich die Datei nicht schreiben, gilt der Zugang bis zum Beenden.
	_ = k.uebernimm(t)
	return t.Zugriff, nil
}

// vergiss loescht die Schluessel, nicht die Kennung. k.mu ist gehalten.
func (k *chatGPTKonto) vergiss() {
	k.z.Zugriff, k.z.Erneuern, k.z.Bis, k.limit = "", "", time.Time{}, false
}

func (k *chatGPTKonto) abmelden(ctx context.Context) error {
	k.erneuert.Lock()
	defer k.erneuert.Unlock()
	k.mu.Lock()
	z := k.z
	k.vergiss()
	err := k.sichere()
	k.mu.Unlock()
	if err != nil || z.Erneuern == "" {
		return err
	}
	var status int
	for versuch := 0; versuch < 2 && status != http.StatusOK && ctx.Err() == nil; versuch++ {
		status, _, _, err = k.sende(ctx, http.MethodPost, k.aussteller+"/api/accounts/oauth/revoke",
			url.Values{"token": {z.Erneuern}, "token_type_hint": {"refresh_token"}, "client_id": {z.Kennung}})
	}
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return &APIError{Anbieter: "ChatGPT", Status: status, Art: "server", Nachricht: "OpenAI hat die Abmeldung nicht bestaetigt."}
	}
	return nil
}

// pruefeAusweis prueft Unterschrift, Aussteller, Empfaenger, Ablauf und den
// Einmal-Wert des Ausweises und liefert die Kennung des Kontos.
func (k *chatGPTKonto) pruefeAusweis(ctx context.Context, ausweis, kennung, nonce string) (string, error) {
	ungueltig := errors.New("Der Ausweis von OpenAI ist ungueltig.")
	teile := strings.Split(ausweis, ".")
	if len(teile) != 3 {
		return "", ungueltig
	}
	lies := func(s string, ziel any) bool {
		b, err := base64.RawURLEncoding.DecodeString(s)
		return err == nil && json.Unmarshal(b, ziel) == nil
	}
	var kopf struct{ Alg, Kid string }
	var wer struct {
		Iss, Sub, Nonce string
		Aud             any
		Exp             float64
	}
	unterschrift, err := base64.RawURLEncoding.DecodeString(teile[2])
	if err != nil || !lies(teile[0], &kopf) || kopf.Alg != "RS256" || !lies(teile[1], &wer) {
		return "", ungueltig
	}
	status, _, b, err := k.sende(ctx, http.MethodGet, k.aussteller+"/.well-known/jwks.json", nil)
	if err != nil {
		return "", err
	}
	var satz struct {
		Keys []struct{ Kid, Kty, N, E string }
	}
	if status != http.StatusOK || json.Unmarshal(b, &satz) != nil {
		return "", errors.New("Die Pruefschluessel von OpenAI fehlen.")
	}
	summe := sha256.Sum256([]byte(teile[0] + "." + teile[1]))
	echt := false
	for _, s := range satz.Keys {
		n, e1 := base64.RawURLEncoding.DecodeString(s.N)
		e, e2 := base64.RawURLEncoding.DecodeString(s.E)
		if s.Kid != kopf.Kid || s.Kty != "RSA" || e1 != nil || e2 != nil || len(e) == 0 || len(e) > 4 {
			continue
		}
		pub := &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
		echt = echt || rsa.VerifyPKCS1v15(pub, crypto.SHA256, summe[:], unterschrift) == nil
	}
	fuerUns := wer.Aud == kennung
	if liste, ok := wer.Aud.([]any); ok {
		fuerUns = slices.Contains(liste, any(kennung))
	}
	// Zehn Minuten Spielraum, falls die Uhr des PCs falsch geht.
	if !echt || wer.Iss != k.aussteller || !fuerUns || wer.Sub == "" || wer.Nonce != nonce || time.Since(time.Unix(int64(wer.Exp), 0)) > 10*time.Minute {
		return "", ungueltig
	}
	return wer.Sub, nil
}
