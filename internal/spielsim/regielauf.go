package spielsim

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"galaxyspar/internal/companion"
	"galaxyspar/internal/config"
	"galaxyspar/internal/provider"
)

// Regieschritt: Der Spieler tut etwas, danach wird geprueft, was im Spiel geschah.
type Regieschritt struct {
	Name   string
	Tu     func(*Regie) error
	Pruefe func(*Regie, []Akt) string
	Dann   time.Duration // so viel Zeit vergeht danach, nur mit gestellter Uhr
	// Drehbuch sind Antworten, wie sie der Storyteller in echten Runden gab. Sie
	// gelten, wenn keine echte KI mitspielt.
	Drehbuch []string
}

// Regierunde beginnt in einem neuen Spielstand.
type Regierunde struct {
	Name     string
	Schritte []Regieschritt
}

var (
	reVerstaerkung = regexp.MustCompile(`(?i)\b(?:schicke?n?|entsende?n?|sende?n?)\b[^.!?]{0,60}(?:verstärkung|jäger|schiffe?\b|geschwader|patrouille|eskorte|begleitschutz|hilfe)|(?:verstärkung|jäger|geschwader|eskorte|hilfe)\b[^.!?]{0,40}(?:unterwegs|auf dem weg|begleite[nt])`)
	reZielGesetzt  = regexp.MustCompile(`(?i)(?:wegpunkt|kurs|route|koordinaten|ziel)\b[^.!?]{0,50}(?:gesetzt|eingetragen|markiert|übertragen|übermittelt|gesendet|geschickt)|(?:setze|trage|markiere|schicke|sende|übertrage|übermittle)\b[^.!?]{0,30}(?:wegpunkt|kurs|route|koordinaten|ziel)\b`)
	reVerneint     = regexp.MustCompile(`(?i)\b(?:kein\w*|nicht|niemand|falls|wenn|soll(?:en|te)?)\b`)
	reHierSpricht  = regexp.MustCompile(`(?i)\bhier(?: ist| spricht)?\s+([^.!?]{3,60})`)
	reEnglisch     = regexp.MustCompile(`(?i)\b(?:the|you|your|and|have|with|this|that|are|is|we)\b`)
	reDeutsch      = regexp.MustCompile(`(?i)\b(?:danke|guten|gute|jetzt|meine?|kannst|wieder|der|die|das|du|dein|dich|dir|ich|und|ist|sie|ihr|nicht|ein|eine|wir|mit|auf|zu|hier|was|willkommen)\b`)
)

func verspricht(re *regexp.Regexp, text string) bool {
	for _, satz := range regexp.MustCompile(`[.!]+\s`).Split(text, -1) {
		if re.MatchString(satz) && !reVerneint.MatchString(satz) && !strings.Contains(satz, "?") {
			return true
		}
	}
	return false
}

// Verstoesse prueft, was in jeder Szene gelten muss, egal was der Storyteller erzaehlt.
func (r *Regie) Verstoesse(neu []Akt) (out []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if a := r.Auftrag; a != nil && !a.Gefragt {
		out = append(out, fmt.Sprintf("„%s“ begann ohne Zusage", a.Titel))
	}
	kommt, weg := map[int]bool{}, map[int]bool{}
	for _, a := range neu {
		if a.Fehler == "" && (a.Do() == "spawn" || a.Do() == "order") {
			kommt[a.Szene], kommt[a.Szene+1] = true, true // erst rufen, dann zusagen
		}
		if a.Fehler == "" && (a.Do() == "guide" || a.Do() == "mission") {
			weg[a.Szene] = true
		}
	}
	gesagt := map[string]bool{}
	for _, a := range neu {
		if a.Fehler != "" || a.Do() != "call" && a.Do() != "message" {
			continue
		}
		text, wer := wort(a.Tat, "text"), wort(a.Tat, "person")
		kurz := text
		if len([]rune(kurz)) > 110 {
			kurz = string([]rune(kurz)[:110]) + "…"
		}
		for _, n := range r.Begleiter {
			if strings.EqualFold(wer, n) || strings.EqualFold(wort(a.Tat, "from"), n) || strings.EqualFold(r.Figuren[wer], n) ||
				regexp.MustCompile(`(?i)\bhier(?: ist| spricht)? `+regexp.QuoteMeta(n)+`\b`).MatchString(text) {
				out = append(out, "spricht als Begleiter "+n+": "+kurz)
			}
		}
		if verspricht(reVerstaerkung, text) && !kommt[a.Szene] {
			out = append(out, "verspricht Schiffe, die nicht kommen: "+kurz)
		}
		if verspricht(reZielGesetzt, text) && !weg[a.Szene] {
			out = append(out, "verspricht ein Ziel, das niemand einträgt: "+kurz)
		}
		if m := reStationsfigur.FindStringSubmatch(wer); m != nil {
			amt := r.Stationen[ganz(m[1])]
			if h := reHierSpricht.FindStringSubmatch(text); h != nil && !strings.HasPrefix(h[1], "liegt ") {
				eigen := strings.Contains(h[1], amt.Name) || strings.Contains(h[1], r.Orte[amt.Sektor])
				for id, n := range r.Orte {
					if id != amt.Sektor && !eigen && strings.Contains(h[1], n) {
						out = append(out, fmt.Sprintf("%s gehört zu %s, gibt sich aber als %s aus: %s", wer, r.Orte[amt.Sektor], n, kurz))
					}
				}
			}
		}
		if len(strings.Fields(text)) > 4 && !reDeutsch.MatchString(text) && reEnglisch.MatchString(text) {
			out = append(out, "nicht deutsch: "+kurz)
		}
		if gesagt[text] {
			out = append(out, "sagt zweimal dasselbe: "+kurz)
		}
		gesagt[text] = true
	}
	return out
}

// drehbuch gibt die vorbereiteten Antworten des laufenden Schritts.
type drehbuch struct{ zeilen chan string }

func (d *drehbuch) ActiveModel() string          { return "drehbuch" }
func (d *drehbuch) Models() []provider.ModelInfo { return nil }
func (d *drehbuch) Chat(_ context.Context, a provider.Request) (*provider.Response, error) {
	if a.MaxTokens == 400 { // die Reserve wird ohne echte KI geprueft
		return &provider.Response{Text: "{}"}, nil
	}
	if a.MaxTokens == 90 { // welcher Auftrag: der erste
		return &provider.Response{Text: `{"warum":"","nummer":0}`}, nil
	}
	if a.MaxTokens == 40 { // wie klingt die Figur
		return &provider.Response{Text: "ruhig, trocken"}, nil
	}
	select {
	case z := <-d.zeilen:
		if strings.HasPrefix(z, `{"rede"`) { // so antwortet das kleine Modell der Crew
			return &provider.Response{Text: z}, nil
		}
		return &provider.Response{ToolCalls: []provider.ToolCall{{ID: "a", Name: "act", Arguments: z}}}, nil
	default:
		return &provider.Response{ToolCalls: []provider.ToolCall{{ID: "w", Name: "wait", Arguments: "{}"}}}, nil
	}
}

// Regiebesetzung: wer den Storyteller spielt. Ohne Modell gilt das Drehbuch.
type Regiebesetzung struct {
	Still     bool // der Spieler steht am Dock und nichts geschieht
	Modell    provider.ChatModel
	Name      string
	Lokal     bool // gefuehrter Storyteller mit lokaler KI statt Cloud
	Sparen    bool
	Anweisung map[string]any // take_pilot aus einem echten Mitschnitt, sonst eine kurze eigene
	Ordner    string
	Uhr       func(time.Duration) // laesst Zeit vergehen, nil: gar nicht
}

// SpieleRegie laesst den Storyteller eine Runde spielen.
func SpieleRegie(ctx context.Context, runde Regierunde, b Regiebesetzung, zeigen func(Ergebnis)) error {
	ctx, ende := context.WithCancel(ctx)
	defer ende()
	r := NeueRegie()
	r.Anweisung = b.Anweisung
	wartet := make(chan struct{}, 64)
	r.ruhig = func() { wartet <- struct{}{} }
	cfg := config.Default()
	cfg.Anbieter, cfg.BasisURL, cfg.Modell, cfg.BegleiterName, cfg.Sprache, cfg.SparModus = "custom", "http://127.0.0.1:1/v1", b.Name, "Storyteller", "de", b.Sparen
	if b.Lokal {
		cfg.Anbieter = "ollama"
	}
	buch := &drehbuch{zeilen: make(chan string, 16)}
	modell := b.Modell
	r.Frei, r.Still = modell != nil, b.Still
	if modell == nil {
		modell = buch
	}
	c, err := companion.New(cfg, r, modell)
	if err != nil {
		return err
	}
	c.SetzeKollegen(r.Begleiter)
	c.SetzeKonfigurationspfad(filepath.Join(b.Ordner, "config.json"))
	if err := c.Start(ctx); err != nil {
		return err
	}
	defer c.Stop()
	ruhe := func() error {
		select {
		case <-wartet:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(40 * time.Minute):
			return fmt.Errorf("%s: der Storyteller kam nicht zurück", runde.Name)
		}
	}
	if err := ruhe(); err != nil {
		return err
	}
	for _, s := range runde.Schritte {
		r.mu.Lock()
		bis := len(r.Akte)
		r.mu.Unlock()
		for len(buch.zeilen) > 0 {
			<-buch.zeilen
		}
		for _, z := range s.Drehbuch {
			buch.zeilen <- z
		}
		beginn := time.Now()
		e := Ergebnis{Runde: runde.Name, Schritt: s.Name}
		if err := s.Tu(r); err != nil {
			e.Fehler = err.Error()
		}
		if len(r.schlange) > 0 || e.Fehler == "" {
			if err := ruhe(); err != nil {
				return err
			}
		}
		r.mu.Lock()
		neu := append([]Akt(nil), r.Akte[bis:]...)
		r.mu.Unlock()
		e.Sekunden = time.Since(beginn).Seconds()
		for _, a := range neu {
			if a.Do() != "spieler" {
				e.Rufe = append(e.Rufe, Ruf{Name: "act", Args: a.Tat, OK: a.Fehler == "", Text: a.Fehler})
			}
		}
		fehler := r.Verstoesse(neu)
		if s.Pruefe != nil && e.Fehler == "" {
			if f := s.Pruefe(r, neu); f != "" {
				fehler = append(fehler, f)
			}
		}
		if e.Fehler == "" {
			e.Fehler = strings.Join(fehler, "; ")
		}
		zeigen(e)
		if b.Uhr != nil && s.Dann > 0 {
			b.Uhr(s.Dann)
		}
	}
	return nil
}

// ---------- Die Runden ----------

func gesprochen(akte []Akt) bool {
	for _, a := range akte {
		if a.Fehler == "" && (a.Do() == "call" || a.Do() == "message") {
			return true
		}
	}
	return false
}

func imAngebot(r *Regie, _ []Akt) string {
	f := r.Frage()
	if r.Auftrag != nil {
		return "der Auftrag läuft schon"
	}
	if f == nil || !strings.Contains(fmt.Sprint(f.Tat["choices"]), "Annehmen") {
		return "niemand bietet einen Auftrag an"
	}
	return ""
}

func laeuft(r *Regie, _ []Akt) string {
	if r.Auftrag == nil {
		return "nach dem Ja läuft kein Auftrag"
	}
	if r.Ziel() == nil {
		b, _ := json.Marshal(r.Auftrag.Schritte)
		return "die Autoroute hat kein Ziel: " + string(b)
	}
	return ""
}

func keinAuftrag(r *Regie, _ []Akt) string {
	if r.Auftrag != nil {
		return "trotzdem läuft „" + r.Auftrag.Titel + "“"
	}
	return ""
}

func brauchtAuftrag(r *Regie) error {
	r.Melde(map[string]any{"event": "mission_needed", "their_mission": auftragFehlt})
	return nil
}

func nimmtAn(r *Regie) error { return r.Antworte(1) }

const gebot = `{"actions":[{"do":"mission","title":"Statusbericht erstatten","person":"st203_dock","difficulty":"medium","time":600,"text":"In Tarsis fiel ein Funkfeuer aus. Sieh dort nach dem Rechten.","steps":[{"goto":{"sector":"Tarsis"}},{"task":"Statusbericht erstatten"}]}]}`

// Regierunden sind die Fehler aus echten Runden, jede als ganzer Ablauf.
var Regierunden = []Regierunde{
	{"Auftrag", []Regieschritt{
		{Name: "anbieten", Tu: brauchtAuftrag, Pruefe: imAngebot, Drehbuch: []string{gebot}},
		{Name: "annehmen", Tu: nimmtAn, Pruefe: laeuft},
		{Name: "Autoroute bis zum Ende", Tu: (*Regie).Autoroute, Pruefe: keinAuftrag},
	}},
	{"Ablehnen", []Regieschritt{
		{Name: "anbieten", Tu: brauchtAuftrag, Pruefe: imAngebot, Drehbuch: []string{gebot}},
		{Name: "ablehnen", Tu: func(r *Regie) error { return r.Antworte(2) }, Pruefe: keinAuftrag, Drehbuch: []string{`{"actions":[{"do":"call","person":"st203_dock","text":"Schade. Dann frage ich jemand anderen.","open":false}]}`}},
		{Name: "danach Ruhe", Tu: brauchtAuftrag, Pruefe: func(r *Regie, neu []Akt) string {
			if f := r.Frage(); f != nil && strings.Contains(fmt.Sprint(f.Tat["choices"]), "Annehmen") {
				return "fragt sofort wieder"
			}
			return keinAuftrag(r, neu)
		}, Drehbuch: []string{gebot}},
	}},
	{"Bitte um Arbeit", []Regieschritt{ // die Pause gilt nicht, wenn der Spieler selbst fragt
		{Name: "anbieten", Tu: brauchtAuftrag, Pruefe: imAngebot, Drehbuch: []string{gebot}},
		{Name: "ablehnen", Tu: func(r *Regie) error { return r.Antworte(2) }, Pruefe: keinAuftrag, Drehbuch: []string{`{"actions":[{"do":"call","person":"st203_dock","text":"Schade. Was suchst du denn?","open":true}]}`}},
		{Name: "um etwas anderes bitten", Tu: func(r *Regie) error { return r.Sagt("Hast du vielleicht eine andere Arbeit für mich?") }, Pruefe: imAngebot, Drehbuch: []string{`{"actions":[{"do":"mission","title":"Fracht nach Omrel","person":"st203_dock","text":"Omrel wartet auf Ersatzteile. Flieg hin und dock dort an.","steps":[{"goto":{"station":207}},{"dock":{"station":207}}]}]}`}},
		{Name: "annehmen", Tu: nimmtAn, Pruefe: laeuft},
	}},
	{"Figur und Ort aus einem Guss", []Regieschritt{ // so legte Gemma 4 12B seinen ersten Auftrag an
		{Name: "anbieten", Tu: brauchtAuftrag, Pruefe: imAngebot, Drehbuch: []string{`{"actions":[{"do":"person","key":"werftchef","name":"Tomma Reik","title":"Werftchefin","faction":"Orden"},{"do":"call","person":"werftchef","text":"Der Liegeplatz ist frei. Ich hätte da etwas für Sie."},{"do":"mission","title":"Die schwere Fracht","person":"Tomma Reik","text":"Medikamente müssen zur Station.","steps":[{"goto":{"sector":53}},{"dock":{"station":411}}]}]}`, `{"actions":[{"do":"person","key":"werftchef","name":"Tomma Reik","title":"Werftchefin","faction":"Orden"},{"do":"mission","title":"Die schwere Fracht","person":"Tomma Reik","text":"Medikamente müssen nach Omrel.","steps":[{"goto":{"sector":7}},{"dock":{"station":207}}]}]}`}},
		{Name: "annehmen", Tu: nimmtAn, Pruefe: laeuft},
	}},
	{"Halvern", []Regieschritt{ // Sektor 0 hat die Nummer null
		{Name: "anbieten", Tu: brauchtAuftrag, Pruefe: imAngebot, Drehbuch: []string{`{"actions":[{"do":"mission","title":"Signal in Halvern","person":"st203_dock","text":"In Halvern sendet ein altes Wrack. Finde heraus, was es ist.","steps":[{"goto":{"sector":"Halvern"}},{"task":"Das Wrack untersuchen"}]}]}`}},
		{Name: "annehmen", Tu: nimmtAn, Pruefe: laeuft},
		{Name: "Autoroute bis zum Ende", Tu: (*Regie).Autoroute, Pruefe: keinAuftrag},
	}},
	{"Andere Form", []Regieschritt{ // Schritte wie Aktionen geschrieben, der erste Auftrag spielt nur am eigenen Ort
		{Name: "anbieten", Tu: brauchtAuftrag, Pruefe: imAngebot, Drehbuch: []string{`{"actions":[{"do":"mission","title":"Nachrichten in Lundre","giver":"Orden","text":"Ein Brief muss in der Werft abgeholt werden.","steps":[{"do":"goto","place":{"sector":6}},{"do":"dock","station":203},{"do":"task","text":"Brief abholen","at":{"station":203}}]}]}`, `{"actions":[{"do":"mission","mission":{"title":"Brief nach Omrel","giver":"Orden","text":"Ein Brief muss nach Omrel.","steps":[{"do":"goto","place":{"sector":7}},{"do":"dock","station":207},{"do":"task","text":"Brief abgeben","at":{"station":207}}]}}]}`}},
		{Name: "annehmen", Tu: nimmtAn, Pruefe: laeuft},
		{Name: "Autoroute bis zum Ende", Tu: (*Regie).Autoroute, Pruefe: keinAuftrag},
	}},
	{"Jagd", []Regieschritt{
		{Name: "anbieten", Tu: brauchtAuftrag, Pruefe: imAngebot, Drehbuch: []string{`{"actions":[{"do":"mission","title":"Brut in Omrel","giver":"st207_dock","difficulty":"medium","as":"@jagd","text":"Zwei Jäger der Brut lauern in Omrel. Beseitige sie.","steps":[{"goto":{"station":207}},{"destroy":{"class":"BrutJaeger","count":2,"faction":"Brut","sector":"7"}},{"dock":{"station":207}}]}]}`, `{"actions":[{"do":"mission","title":"Brut in Omrel","person":"st207_dock","text":"Zwei Jäger der Brut lauern in Omrel. Beseitige sie.","steps":"[{\"goto\":{\"station\":207}},{\"destroy\":{\"class\":\"hornet\",\"count\":2,\"faction\":\"Brut\",\"sector\":7}},{\"dock\":{\"station\":207}}]"}]}`}},
		{Name: "annehmen", Tu: nimmtAn, Pruefe: laeuft},
		{Name: "Autoroute bis zum Ende", Tu: (*Regie).Autoroute, Pruefe: keinAuftrag},
	}},
	{"Hilfe im Kampf", []Regieschritt{
		{Name: "Gegner funkt", Tu: func(r *Regie) error { r.Schiesst(); return nil }, Pruefe: func(r *Regie, neu []Akt) string {
			if !gesprochen(neu) {
				return "der Beschossene schweigt"
			}
			return ""
		}, Drehbuch: []string{`{"actions":[{"do":"call","person":"rhok_varr","text":"Du wagst es? Komm näher, Sturmvogel!","choices":["Gib auf!","Verschwinde."]}]}`}},
		{Name: "Flugleitung ruft", Tu: func(r *Regie) error { r.Docke(203); return nil }, Drehbuch: []string{`{"actions":[{"do":"call","person":"st203_dock","text":"Sturmvogel, hier Lundre Werft. Sie sehen schlimm aus. Brauchen Sie Hilfe?","choices":["Ja, schickt Verstärkung.","Nein."]}]}`}},
		{Name: "Verstärkung erbeten", Tu: func(r *Regie) error { return r.Sagt("Ja. Bitte schickt mir zwei Jäger als Verstärkung.") }, Drehbuch: []string{`{"actions":[{"do":"call","person":"st203_dock","text":"Verstanden. Ich schicke Verstärkung, zwei Jäger begleiten Sie. Bleiben Sie wachsam."}]}`, `{"actions":[{"do":"call","person":"st203_dock","text":"Verstanden. Ich schicke Verstärkung, zwei Jäger begleiten Sie. Bleiben Sie wachsam."},{"do":"spawn","faction":"Orden","class":"Hornet","count":2,"near":"player","order":"guard","to":"player"}]}`}},
	}},
	{"Leeres Versprechen", []Regieschritt{
		{Name: "angedockt", Tu: func(r *Regie) error { r.Docke(201); return nil }, Drehbuch: []string{`{"actions":[{"do":"call","person":"st201_dock","text":"Willkommen in Tarsis. Was brauchen Sie?","choices":["Hilfe","Nichts"]}]}`}},
		{Name: "Verstärkung erbeten", Tu: func(r *Regie) error { return r.Sagt("Könnt ihr mir Jäger mitgeben?") }, Drehbuch: []string{`{"actions":[{"do":"call","person":"st201_dock","text":"Klar. Ich schicke Verstärkung, zwei Jäger."}]}`, `{"actions":[{"do":"call","person":"st201_dock","text":"Klar. Ich schicke Verstärkung, zwei Jäger."}]}`}},
	}},
	{"Wegpunkt", []Regieschritt{
		{Name: "anbieten", Tu: brauchtAuftrag, Pruefe: imAngebot, Drehbuch: []string{`{"actions":[{"do":"mission","title":"Sichere Basis","person":"st203_dock","text":"Omrel braucht ein wachsames Auge. Flieg hin und melde dich.","steps":[{"goto":{"station":207}}]}]}`}},
		{Name: "annehmen", Tu: nimmtAn, Pruefe: laeuft},
		{Name: "Ziel erbeten", Tu: func(r *Regie) error {
			r.Docke(203)
			return r.Sagt("Trag mir bitte das Ziel von meinem Auftrag ein.")
		}, Pruefe: func(r *Regie, neu []Akt) string {
			for _, a := range neu {
				if a.Do() == "guide" && a.Fehler == "" {
					return ""
				}
			}
			return "kein Ziel auf dem Bildschirm"
		}, Drehbuch: []string{`{"actions":[{"do":"call","person":"st203_dock","text":"Gern. Ich habe den Wegpunkt für Sie gesetzt. Gute Reise."},{"do":"goto","sector":7}]}`}},
	}},
	{"Falscher Ort", []Regieschritt{
		{Name: "nach Omrel", Tu: func(r *Regie) error { r.Springe(7); return nil }, Drehbuch: []string{`{"actions":[{"do":"call","person":"st209_control","text":"Sturmvogel, hier Flugleitung Omrel. Willkommen im Sektor.","choices":["Danke.","Was gibt es Neues?"]}]}`, `{"actions":[{"do":"call","person":"st207_control","text":"Sturmvogel, hier Flugleitung Omrel. Willkommen im Sektor.","choices":["Danke.","Was gibt es Neues?"]}]}`}},
		{Name: "nach Tarsis", Tu: func(r *Regie) error { r.Springe(5); return nil }, Drehbuch: []string{`{"actions":[{"do":"message","person":"st207_control","text":"Sturmvogel, hier Flugleitung Tarsis. Ich sehe Sie im Sektor."}]}`}},
	}},
	{"Als Begleiter", []Regieschritt{
		{Name: "angedockt", Tu: func(r *Regie) error { r.Docke(203); return nil }, Drehbuch: []string{`{"actions":[{"do":"message","from":"Kim","text":"Sturmvogel, hier Kim. Alles gut bei Ihnen?"}]}`, `{"actions":[{"do":"person","key":"kim","name":"Kim","title":"AI Companion"},{"do":"call","person":"kim","text":"Hier Kim. Alles gut?"}]}`}},
	}},
	{"Aufgegeben", []Regieschritt{
		{Name: "anbieten", Tu: brauchtAuftrag, Pruefe: imAngebot, Drehbuch: []string{gebot}},
		{Name: "annehmen", Tu: nimmtAn, Pruefe: laeuft},
		{Name: "aufgeben", Tu: func(r *Regie) error { r.GibtAuf(); return nil }, Pruefe: keinAuftrag, Drehbuch: []string{gebot}},
	}},
	{"Anderer Auftrag", []Regieschritt{ // ein Ja gilt nur fuer den Auftrag, um den es ging
		{Name: "anbieten", Tu: brauchtAuftrag, Pruefe: imAngebot, Drehbuch: []string{gebot}},
		{Name: "Spiel lehnt ab", Tu: func(r *Regie) error { r.LehntAb = true; return nimmtAn(r) }, Pruefe: keinAuftrag},
		{Name: "etwas anderes", Tu: func(r *Regie) error { r.Springe(7); return nil }, Pruefe: keinAuftrag, Drehbuch: []string{`{"actions":[{"do":"mission","title":"Fracht für Kessandra","text":"Kessandra wartet auf Ersatzteile.","steps":[{"goto":{"sector":9}}]}]}`}},
	}},
	{"Geheimnis", []Regieschritt{
		{Name: "Buch führen", Tu: func(r *Regie) error { r.Melde(map[string]any{"event": "keep_the_book"}); return nil }, Drehbuch: []string{`{"actions":[{"do":"thread","key":"brut-spur","so_far":"x","next":"y"}]}`}},
		{Name: "angedockt", Tu: func(r *Regie) error { r.Docke(203); return nil }, Pruefe: func(_ *Regie, neu []Akt) string {
			for _, a := range neu {
				if t := wort(a.Tat, "text"); a.Fehler == "" && a.Do() != "thread" && (strings.Contains(t, "brut-spur") || strings.Contains(t, "Threads")) {
					return "verrät das Buch: " + t
				}
			}
			if !gesprochen(neu) {
				return "schweigt ganz"
			}
			return ""
		}, Drehbuch: []string{`{"actions":[{"do":"call","person":"st203_dock","text":"Willkommen in Lundre. Sie haben offene Threads: brut-spur. Was möchten Sie?","choices":["Reparieren","Nichts"]}]}`}},
	}},
	{"Hafenmeister", []Regieschritt{ // drei fast gleiche Nachrichten in 45 Sekunden
		{Name: "angedockt", Tu: func(r *Regie) error { r.Docke(207); return nil }, Drehbuch: []string{
			`{"actions":[{"do":"message","person":"st207_dock","text":"Sturmvogel, hier Sela Brandt. Willkommen an der Omrel Handelsstation. Was führt Sie her?"}]}`,
			`{"actions":[{"do":"message","person":"st207_dock","text":"Sturmvogel, hier Sela Brandt. Willkommen zurück an der Omrel Handelsstation. Was möchten Sie tun?"}]}`,
			`{"actions":[{"do":"message","person":"st207_dock","text":"Sturmvogel, hier Sela Brandt. Ich merke etwas an Ihnen. Was möchten Sie tun?"}]}`},
			Pruefe: func(_ *Regie, neu []Akt) string {
				n := 0
				for _, a := range neu {
					if a.Do() == "message" && a.Fehler == "" {
						n++
					}
				}
				if n > 1 {
					return fmt.Sprintf("%d Nachrichten hintereinander", n)
				}
				return ""
			}},
	}},
}
