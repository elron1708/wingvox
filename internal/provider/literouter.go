package provider

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"
)

// LiteRouter ist gratis grosszuegig, hat aber eigene Regeln (docs.literouter.com,
// Stand Dezember 2026): eine Anfrage zugleich, danach 7 Sekunden Pause, und
// hoechstens 15.000 Token Eingabe, davon 3.750 Anweisung. Laengeres kuerzt der
// Dienst selbst, aus der Mitte unserer Anleitung. Darum bringt Wingvox eine
// Anfrage vorher in eine Form, die hineinpasst.
const literouter = "literouter"

// Rund 3 Zeichen sind ein Token, mit etwas Luft.
const (
	lrAnweisung = 10500 // Zeichen im System-Teil
	lrEingabe   = 42000 // Zeichen insgesamt
	lrReserve   = 6000  // davon fuer gekuerzte aeltere Zeilen
	lrKurz      = 240
	lrMeldung   = 2500
)

var (
	lrPause       = 7500 * time.Millisecond
	lrModellPause = time.Hour
)

const (
	lrFortsetzung = "ANLEITUNG, FORTSETZUNG:\n"
	lrBisher      = "\n\nBISHER (aelteste Zeile zuerst; „DU“ bist du selbst):\n"
	lrJetzt       = "\n\nReagiere jetzt auf das Letzte. Benutze dafuer echte Werkzeugaufrufe, schreibe sie nie als Text."
)

// lrTor laesst je Schluessel nur eine Anfrage zugleich durch, auch wenn Crew und
// Storyteller denselben Schluessel benutzen.
type lrTor struct {
	platz    chan struct{}
	frei     time.Time
	gesperrt map[string]time.Time // Modelle, deren Tagesmenge verbraucht ist
}

var (
	lrMu   sync.Mutex
	lrTore = map[string]*lrTor{}
)

func lrTorFuer(key string) *lrTor {
	lrMu.Lock()
	defer lrMu.Unlock()
	t := lrTore[key]
	if t == nil {
		t = &lrTor{platz: make(chan struct{}, 1), gesperrt: map[string]time.Time{}}
		lrTore[key] = t
	}
	return t
}

func warteBis(ctx context.Context, wann time.Time) error {
	d := time.Until(wann)
	if d <= 0 {
		return ctx.Err()
	}
	uhr := time.NewTimer(d)
	defer uhr.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-uhr.C:
		return nil
	}
}

// chatLiteRouter fragt der Reihe nach und nimmt das naechste kostenlose Modell,
// wenn eines fuer heute verbraucht oder gestoert ist.
func (c *openAIClient) chatLiteRouter(ctx context.Context, url string, headers map[string]string, req Request) (*Response, error) {
	tor := lrTorFuer(c.apiKey)
	select {
	case tor.platz <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-tor.platz }()

	req = fuerLiteRouter(req)
	namen := []string{c.ActiveModel()}
	for _, m := range c.alternativen {
		if m != namen[0] {
			namen = append(namen, m)
		}
	}
	var letzter error
	versuche := 0
	for _, modell := range namen {
		if time.Now().Before(tor.gesperrt[modell]) {
			continue
		}
		if versuche++; versuche > 4 {
			break // jeder Versuch kostet Wartezeit
		}
		if err := warteBis(ctx, tor.frei); err != nil {
			return nil, err
		}
		antwort, err := openAIChat(ctx, c.hc, url, headers, modell, c.maxTokensFeld, c.anbieterName, c.presetID, req)
		tor.frei = time.Now().Add(lrPause)
		if err == nil {
			return antwort, nil
		}
		if ctx.Err() != nil {
			return nil, err
		}
		letzter = err
		if !lrAnderesModell(err) {
			return nil, c.ohneSchluessel(err)
		}
		tor.gesperrt[modell] = time.Now().Add(lrModellPause)
	}
	if letzter == nil {
		letzter = &APIError{Anbieter: c.anbieterName, Status: http.StatusTooManyRequests, Art: "rate_limit", Nachricht: "Tageslimit der kostenlosen Modelle erreicht."}
	}
	return nil, c.ohneSchluessel(letzter)
}

// lrAnderesModell: 403 heisst bei LiteRouter „Menge verbraucht“, ausser das Konto
// ist noch nicht bestaetigt. Ein 429 ohne Tagesmenge gilt fuer das ganze Konto.
func lrAnderesModell(err error) bool {
	ae, ok := AsAPIError(err)
	if !ok {
		return false
	}
	text := strings.ToLower(ae.Nachricht)
	switch ae.Status {
	case http.StatusForbidden:
		return !strings.Contains(text, "verif")
	case http.StatusTooManyRequests:
		return strings.Contains(text, "daily") || strings.Contains(text, "per day")
	}
	return ae.Art == "model" || ae.Art == "server" || ae.Art == "bad_request"
}

// fuerLiteRouter: Was der Dienst kuerzen wuerde, kommt als eine einzige Nachricht.
// Einzelne Nachrichten kuerzt er laut Doku nie. Die Anleitung bleibt ganz, der
// Verlauf verliert seine aeltesten Zeilen.
func fuerLiteRouter(req Request) Request {
	laenge, einfach := len(req.System), len(req.Messages) <= 15
	for _, m := range req.Messages {
		laenge += len(m.Content)
		einfach = einfach && len(m.ToolCalls) == 0 && m.Role != "tool" && m.Image == ""
	}
	if einfach && len(req.System) <= lrAnweisung && laenge <= lrEingabe {
		return req
	}
	system, rest := teileAnweisung(req.System, lrAnweisung)
	platz := lrEingabe - len(system) - len(rest) - len(lrFortsetzung) - len(lrBisher) - len(lrJetzt)
	// Was nicht ganz hineinpasst, bleibt gekuerzt stehen. Fiel es weg, vergass der
	// Storyteller, dass er schon nachgesehen hatte, und sah 16 Runden lang immer
	// wieder dasselbe nach (Meldung 26 auf GitHub).
	var zeilen []string
	gemeldet := false
	for i := len(req.Messages) - 1; i >= 0; i-- {
		z, kurz := alsZeile(req.Messages[i]), lrKurz
		if m := req.Messages[i]; m.Role == "user" && !gemeldet {
			gemeldet, kurz = true, lrMeldung // darum geht es gerade
		}
		if len(zeilen) > 0 && platz-len(z) < lrReserve && len(z) > kurz {
			z = strings.ToValidUTF8(z[:kurz], "") + " … (gekürzt, schon gelesen)"
		}
		if platz -= len(z) + 1; platz < 0 && len(zeilen) > 0 {
			break
		}
		zeilen = append([]string{z}, zeilen...)
	}
	var b strings.Builder
	if rest != "" {
		b.WriteString(lrFortsetzung + rest)
	}
	b.WriteString(lrBisher + strings.Join(zeilen, "\n") + lrJetzt)
	req.System, req.Messages, req.Fertig = system, []Message{{Role: "user", Content: strings.TrimSpace(b.String())}}, 0
	return req
}

// teileAnweisung trennt an einem Zeilenende, nie mitten im Satz.
func teileAnweisung(s string, grenze int) (vorn, rest string) {
	if len(s) <= grenze {
		return s, ""
	}
	i := strings.LastIndex(s[:grenze], "\n")
	if i <= 0 {
		if i = strings.LastIndex(s[:grenze], " "); i <= 0 {
			return "", s
		}
	}
	return s[:i], strings.TrimLeft(s[i:], "\n ")
}

func alsZeile(m Message) string {
	switch m.Role {
	case "tool":
		return "ERGEBNIS " + m.Name + ": " + m.Content
	case "assistant":
		var teile []string
		if t := strings.TrimSpace(m.Content); t != "" {
			teile = append(teile, "DU: "+t)
		}
		for _, r := range m.ToolCalls {
			teile = append(teile, "DU hast "+r.Name+" aufgerufen: "+r.Arguments)
		}
		return strings.Join(teile, "\n")
	}
	return "SPIEL: " + m.Content
}
