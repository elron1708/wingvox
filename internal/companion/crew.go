package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"galaxyspar/internal/mcp"
)

// Crew kennen alle Begleiter eines Spielers gemeinsam: wer Helfer ist, wer welche
// Schiffe fuehrt und wer einen offenen Funkspruch beantwortet. Das Spiel schickt
// einen Satz ohne Namen an alle; ohne Absprache antworteten auch alle.
type Crew struct {
	haengt   map[string]haenger // siehe haengend.go
	mu       sync.Mutex
	leute    map[string]kollege
	urteile  map[string]urteil
	erzaehlt map[string]erzaehlung
	partner  gespraech
	spieler  [2]string // Name und Klasse des Schiffs, in dem der Spieler sitzt
	wo       string    // Sektor des Spielers, mit Nummer
}

type kollege struct {
	name          string
	lokal, helfer bool
	schiffe       []map[string]any
}

// urteil: wer einen Funkspruch beantwortet und wie er verstanden wurde.
type urteil struct {
	wer    string
	deut   *deutung
	wann   time.Time
	fertig chan struct{}
}

// gespraech: mit wem der Spieler zuletzt gesprochen hat.
type gespraech struct {
	wer  string
	wann time.Time
	fuer map[string]string // je Funkspruch, damit alle dasselbe Ergebnis bekommen
}

type erzaehlung struct {
	wer  string
	wann time.Time
}

func NeueCrew() *Crew {
	return &Crew{leute: map[string]kollege{}, urteile: map[string]urteil{}, erzaehlt: map[string]erzaehlung{}}
}

func (c *Controller) SetzeCrew(crew *Crew) { c.crew = crew }

// Geht nimmt einen Entlassenen aus dem gemeinsamen Gedaechtnis der Crew.
func (c *Crew) Geht(name string) {
	c.mu.Lock()
	delete(c.leute, name)
	c.mu.Unlock()
}

const (
	urteilGilt    = 5 * time.Minute
	urteilGeduld  = 10 * time.Second // so lange wartet der Helfer, bis die Frage verstanden ist
	nochErzaehlen = tatsachePause
	gespraechGilt = 45 * time.Second // so lange meint ein Satz ohne Namen denselben Begleiter
)

// meldeCrew teilt den anderen mit, was dieser Begleiter ist und fuehrt.
func (c *Controller) meldeCrew() {
	if c.crew == nil || IstStorytellerName(c.cfg.BegleiterName) {
		return
	}
	c.crew.schiffDesSpielers(c.buch.spieler)
	var schiffe []map[string]any
	for _, s := range nachKennung(c.buch.mitKennung()) {
		schiffe = append(schiffe, maps.Clone(s))
	}
	c.crew.mu.Lock()
	defer c.crew.mu.Unlock()
	c.crew.leute[c.cfg.BegleiterName] = kollege{c.cfg.BegleiterName, c.istLokal(), c.istAssistent, schiffe}
}

func (c *Controller) verlasseCrew() {
	if c.crew != nil {
		c.crew.mu.Lock()
		delete(c.crew.leute, c.cfg.BegleiterName)
		c.crew.mu.Unlock()
	}
}

// andere sind die uebrigen Begleiter des Spielers. Wen Wingvox nicht selbst
// verbindet, den kennt es nur aus der Lage des Spiels.
func (c *Controller) andere() (out []kollege) {
	da := map[string]bool{strings.ToLower(c.cfg.BegleiterName): true}
	for _, n := range c.kollegenNamen() {
		da[strings.ToLower(n)] = true
	}
	if c.crew != nil {
		c.crew.mu.Lock()
		for n, k := range c.crew.leute {
			if n != c.cfg.BegleiterName {
				out = append(out, k)
			}
		}
		c.crew.mu.Unlock()
	}
	for _, k := range c.buch.kollegen {
		if !da[strings.ToLower(k.name)] {
			out = append(out, k)
		}
	}
	slices.SortFunc(out, func(a, b kollege) int { return strings.Compare(a.name, b.name) })
	return out
}

// kollegenMerken liest other_companions aus der Lage.
func (b *bordbuch) kollegenMerken(liste []any) {
	b.kollegen = nil
	for _, e := range liste {
		m, _ := e.(map[string]any)
		k := kollege{name: textFeld(m, "name"), helfer: strings.Contains(textFeld(m, "role"), "helper")}
		if k.name == "" || IstStorytellerName(k.name) {
			continue
		}
		for _, s := range alsListe(m["leads"]) {
			k.schiffe = append(k.schiffe, map[string]any{"id": "von " + k.name + " " + fmt.Sprint(s), "name": fmt.Sprint(s)})
		}
		b.kollegen = append(b.kollegen, k)
	}
}

// ---------- Wer antwortet? ----------

var (
	reAnAlle   = regexp.MustCompile(`(?i)\bfolg(?:t|e|en)?\b|\bfollow\b|schütz|protect|\bcover\b|deckung|(?:greif|angreif|attack).*(?:ziel|target)|(?:ziel|target).*(?:angreif|attack)|\balle\b|\bihr (?:beide|zwei|drei)\b|\beveryone\b|\ball of you\b`)
	reMitZiel  = regexp.MustCompile(`(?i)folg|follow|schütz|protect|begleit|eskort|escort|deckung|cover`)
	reCrewWort = regexp.MustCompile(`(?i)\bwer (?:von euch )?(?:führt|leitet|steuert|befehligt|hat welche|ist (?:hier )?(?:der |mein |ein )?(?:helfer|begleiter))\b|\bwer seid ihr\b|\bwer macht was\b|\bwelche schiffe (?:hast|führst|leitest|steuerst|gehören zu) (?:du|ihr|euch|dir)\b|\bwem (?:habe ich|gehört|gehören|untersteh\w*)\b.*(?:schiff|zugeteilt|zugewiesen)|\bwas ist deine (?:rolle|aufgabe)\b|\bbist du (?:der |mein |ein )?(?:helfer|begleiter)\b|\bwho (?:leads|commands|flies which|is (?:the |my )?(?:helper|companion))\b|\bwhich ships do you (?:lead|have)\b|\bwhat is your (?:role|job)\b|\bare you (?:the |my )?(?:helper|companion)\b`)
)

func nenntName(satz, name string) bool {
	return strings.Contains(" "+strings.Join(inWorte(satz), " ")+" ", " "+strings.Join(inWorte(name), " ")+" ")
}

// chatEreignis ist der letzte Funkspruch des Spielers in einer Meldung.
func (c *Controller) chatEreignis(raw string) map[string]any {
	var doc struct {
		Events []map[string]any `json:"events"`
	}
	_ = json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc)
	for i := len(doc.Events) - 1; i >= 0; i-- {
		ev := doc.Events[i]
		if strings.EqualFold(textFeld(ev, "event"), "chat") && !c.istKollege(textFeld(ev, "from")) {
			return ev
		}
	}
	return nil
}

// genannteSchiffe teilt die im Satz genannten Schiffe auf: eigene und die der anderen.
func (c *Controller) genannteSchiffe(satz string) (meine []map[string]any, fremde []kollege) {
	alle := bordbuch{schiffe: map[string]map[string]any{}}
	von := map[string]string{}
	dazu := func(name string, schiffe []map[string]any) {
		for _, s := range schiffe {
			if id := fmt.Sprint(s["id"]); s["id"] != nil && !c.istEigenes(s) && von[id] == "" {
				von[id] = name
				alle.schiffe[id] = s
			}
		}
	}
	dazu(c.cfg.BegleiterName, c.buch.mitKennung())
	leute := c.andere()
	for _, k := range leute {
		dazu(k.name, k.schiffe)
	}
	je := map[string][]map[string]any{}
	for _, s := range alle.beimNamen(satz) {
		wer := von[fmt.Sprint(s["id"])]
		je[wer] = append(je[wer], s)
	}
	for _, k := range leute {
		if len(je[k.name]) > 0 {
			k.schiffe = je[k.name]
			fremde = append(fremde, k)
		}
	}
	return je[c.cfg.BegleiterName], fremde
}

// fuerMich entscheidet, ob dieser Begleiter den Funkspruch beantwortet.
func (c *Controller) fuerMich(ctx context.Context, ereignis string) bool {
	c.vorgabe, c.nurHilfe, c.spruchNr = nil, false, ""
	ich := c.cfg.BegleiterName
	ev := c.chatEreignis(ereignis)
	wer := textFeld(ev, "if_unclear")
	if wer == "" {
		c.crew.sprichtMit(ich, time.Now())
		return true // das Spiel hat den Satz ihm allein zugestellt
	}
	if strings.EqualFold(wer, "you") {
		wer = ich
	}
	binDran := strings.EqualFold(wer, ich)
	leute := c.andere()
	if len(leute) == 0 {
		return binDran || !c.fuerJemandAnderen(ereignis)
	}
	mich, einen := nenntName(c.frage, ich), false
	if mich {
		c.crew.sprichtMit(ich, time.Now())
	}
	for _, k := range leute {
		if nenntName(c.frage, k.name) {
			einen = true
			if !mich {
				c.crew.sprichtMit(k.name, time.Now())
			}
		}
	}
	if mich || einen {
		return mich
	}
	if meine, fremde := c.genannteSchiffe(c.frage); len(meine)+len(fremde) > 0 {
		switch {
		case len(fremde) == 0:
			c.crew.sprichtMit(ich, time.Now())
			return true
		case len(meine) == 0:
			return false
		case istFrage(c.frage):
			return binDran
		case reMitZiel.MatchString(c.frage):
			return c.zuerstGenannt(meine, fremde) // „Kestrel soll Magpie beschützen“: Kestrel fliegt
		}
		return true
	}
	if reAnAlle.MatchString(c.frage) && !istFrage(c.frage) {
		return true
	}
	if wer = c.gespraechspartner(ev, wer, leute); strings.EqualFold(wer, ich) != binDran {
		binDran = !binDran
	}
	// Fragen zum Spiel gehoeren dem Helfer. Ob es eine ist, zeigt erst das
	// Verstehen; das erledigt einer fuer beide.
	helfer := ""
	if c.istAssistent {
		helfer = ich
	}
	dranLokal := binDran
	for _, k := range leute {
		if k.helfer && helfer == "" {
			helfer = k.name
		}
		if strings.EqualFold(k.name, wer) {
			dranLokal = k.lokal
		}
	}
	if helfer == "" || strings.EqualFold(helfer, wer) || c.crew == nil {
		return binDran
	}
	c.spruchNr = fmt.Sprint(ev["line"], "|", c.frage)
	switch {
	case binDran:
		u, da := c.crew.urteil(c.spruchNr)
		return !da || u.wer == ich
	case helfer != ich:
		return false
	case dranLokal:
		if u, da := c.crew.warteAufUrteil(ctx, c.spruchNr); da {
			c.vorgabe = u.deut
			return u.wer == ich
		}
	}
	c.nurHilfe = true // selbst nachsehen, ob es eine Frage zum Spiel ist
	return true
}

func (cr *Crew) sprichtMit(name string, jetzt time.Time) {
	if cr == nil {
		return
	}
	cr.mu.Lock()
	defer cr.mu.Unlock()
	cr.partner.wer, cr.partner.wann = name, jetzt
}

// gespraechspartner: Wer mit einem Begleiter redet, nennt nicht in jedem Satz
// seinen Namen. Das gilt nur unter lokalen Begleitern, denn einem Cloud-Modell
// stellt das Spiel den Satz selbst zu; sonst antworteten zwei oder keiner.
func (c *Controller) gespraechspartner(ev map[string]any, vorschlag string, leute []kollege) string {
	if c.crew == nil {
		return vorschlag
	}
	// ein Helfer ohne Schiffe kann nur Fragen beantworten, dafuer kommt er ohnehin dran
	taugt := func(name string, alsPartner bool) bool {
		if strings.EqualFold(name, c.cfg.BegleiterName) {
			return !alsPartner || !c.istAssistent || len(c.buch.mitKennung()) > 0
		}
		return slices.ContainsFunc(leute, func(k kollege) bool {
			return strings.EqualFold(k.name, name) && k.lokal && (!alsPartner || !k.helfer || len(k.schiffe) > 0)
		})
	}
	if !taugt(vorschlag, false) {
		return vorschlag
	}
	nr, jetzt := nummer(ev["line"])+"|"+textFeld(ev, "text"), time.Now()
	c.crew.mu.Lock()
	defer c.crew.mu.Unlock()
	p := &c.crew.partner
	if wer, schon := p.fuer[nr]; schon {
		return wer
	}
	wer := vorschlag
	if p.wer != "" && jetzt.Sub(p.wann) < gespraechGilt && taugt(p.wer, true) {
		wer, p.wann = p.wer, jetzt
	}
	if len(p.fuer) > 50 || p.fuer == nil {
		p.fuer = map[string]string{}
	}
	p.fuer[nr] = wer
	return wer
}

func (c *Controller) zuerstGenannt(meine []map[string]any, fremde []kollege) bool {
	satz := strings.Join(inWorte(c.frage), " ")
	stelle := func(schiffe []map[string]any) int {
		erste := len(satz)
		for _, s := range schiffe {
			if i := strings.Index(satz, strings.ToLower(textFeld(s, "name"))); i >= 0 {
				erste = min(erste, i)
			}
		}
		return erste
	}
	ich := stelle(meine)
	for _, k := range fremde {
		if stelle(k.schiffe) < ich {
			return false
		}
	}
	return true
}

// gibAb: Der Satz ist verstanden. Fragen zum Spiel und zum Bildschirm uebernimmt
// der Helfer, alles andere bleibt bei dem, den das Spiel bestimmt hat.
func (c *Controller) gibAb(d *deutung) bool {
	if c.spruchNr == "" || c.crew == nil || c.vorgabe != nil {
		return false
	}
	ich, wer := c.cfg.BegleiterName, c.cfg.BegleiterName
	hilfe := false
	if d != nil && d.art == artFrage {
		thema := c.themaZu(d.thema)
		hilfe = thema == "game" || thema == "screen"
	}
	if c.nurHilfe && !hilfe {
		return true // darauf antwortet der andere, sobald er frei ist
	}
	if hilfe && !c.istAssistent {
		for _, k := range c.andere() {
			if k.helfer {
				wer = k.name
			}
		}
	}
	return c.crew.setze(c.spruchNr, wer, d) != ich
}

func (cr *Crew) eintrag(nr string) urteil {
	jetzt := time.Now()
	for k, u := range cr.urteile {
		if jetzt.Sub(u.wann) > urteilGilt {
			delete(cr.urteile, k)
		}
	}
	u, da := cr.urteile[nr]
	if !da {
		u = urteil{wann: jetzt, fertig: make(chan struct{})}
		cr.urteile[nr] = u
	}
	return u
}

func (cr *Crew) urteil(nr string) (urteil, bool) {
	cr.mu.Lock()
	defer cr.mu.Unlock()
	u := cr.eintrag(nr)
	return u, u.wer != ""
}

// setze traegt ein, wer antwortet. Der erste Eintrag gilt.
func (cr *Crew) setze(nr, wer string, d *deutung) string {
	cr.mu.Lock()
	defer cr.mu.Unlock()
	u := cr.eintrag(nr)
	if u.wer != "" {
		return u.wer
	}
	u.wer = wer
	if d != nil {
		u.deut = &deutung{sinn: d.sinn, art: d.art, thema: d.thema}
	}
	cr.urteile[nr] = u
	close(u.fertig)
	return wer
}

func (cr *Crew) warteAufUrteil(ctx context.Context, nr string) (urteil, bool) {
	cr.mu.Lock()
	fertig := cr.eintrag(nr).fertig
	cr.mu.Unlock()
	select {
	case <-fertig:
	case <-ctx.Done():
	case <-time.After(urteilGeduld):
	}
	return cr.urteil(nr)
}

// erzaehlIchs: Was alle sehen (Auftraege, Gefahr), sagt nur einer.
func (c *Controller) erzaehlIchs(text string, jetzt time.Time) bool {
	if c.crew == nil || text == "" {
		return true
	}
	c.crew.mu.Lock()
	defer c.crew.mu.Unlock()
	text = reNochMinuten.ReplaceAllString(text, "") // elf Sekunden spaeter ist es eine Minute weniger
	if e, da := c.crew.erzaehlt[text]; da && e.wer != c.cfg.BegleiterName && jetzt.Sub(e.wann) < nochErzaehlen {
		return false
	}
	c.crew.erzaehlt[text] = erzaehlung{c.cfg.BegleiterName, jetzt}
	return true
}

// ---------- Wer ist was? ----------

func schiffsnamen(schiffe []map[string]any) string {
	var namen []string
	for _, s := range schiffe {
		if n := textFeld(s, "name"); n != "" {
			namen = append(namen, n)
		}
	}
	return strings.Join(namen, ", ")
}

func (c *Controller) rollenwort(helfer bool) string {
	if helfer {
		return c.t("Helfer")
	}
	return c.t("Begleiter")
}

// crewText sagt, wer welche Rolle hat und welche Schiffe fuehrt.
func (c *Controller) crewText() string {
	text := c.t("Ich bin %s, dein %s", c.cfg.BegleiterName, c.rollenwort(c.istAssistent))
	if namen := c.gefuehrteNamen(); namen != "" {
		text += c.t(", und führe %s", namen)
	}
	text += "."
	for _, k := range c.andere() {
		text += " " + c.t("%s ist dein %s", k.name, c.rollenwort(k.helfer))
		if namen := schiffsnamen(slices.DeleteFunc(slices.Clone(k.schiffe), c.istEigenes)); namen != "" {
			text += c.t(" und führt %s", namen)
		}
		text += "."
	}
	return text
}

// crewZeile steht in der Rollenanweisung, damit er sich nicht mit den anderen verwechselt.
func (c *Controller) crewZeile() string {
	var teile []string
	if c.istAssistent {
		teile = append(teile, c.t("Deine Aufgabe: Helfer. Du erklärst dem Spieler das Spiel."))
	}
	for _, k := range c.andere() {
		z := c.t("%s ist ein anderer Begleiter, nicht du (%s)", k.name, c.rollenwort(k.helfer))
		if namen := schiffsnamen(k.schiffe); namen != "" {
			z += c.t(", führt %s", namen)
		}
		teile = append(teile, z+".")
	}
	if len(teile) == 0 {
		return ""
	}
	return strings.Join(teile, " ") + "\n"
}

// fremderBefehl: Das Schiff fuehrt ein anderer, das Spiel wuerde den Befehl ablehnen.
func (c *Controller) fremderBefehl() string {
	meine, fremde := c.genannteSchiffe(c.frage)
	if len(meine) > 0 || istFrage(c.frage) {
		return ""
	}
	if len(fremde) == 0 {
		if name := c.unbekannteNummer(c.frage); name != "" {
			return c.t("%s führt keiner von uns. Vertrau das Schiff im Spiel erst einem von uns an.", name)
		}
		return ""
	}
	return c.t("%s führt %s, nicht ich. Gib den Befehl bitte an %s.", schiffsnamen(fremde[0].schiffe), fremde[0].name, fremde[0].name)
}

// fremderBericht beantwortet Fragen nach Schiffen, die ein anderer fuehrt.
func (c *Controller) fremderBericht() string {
	_, fremde := c.genannteSchiffe(c.frage)
	var zeilen []string
	for _, k := range fremde {
		zeilen = append(zeilen, c.berichtUeber(k.schiffe)+" "+c.t("Dieses Schiff führt %s.", k.name))
	}
	return strings.Join(zeilen, "\n")
}

// meldeUebergabe: Bekommt oder verliert er ein Schiff, sagt Wingvox das selbst.
// Ein kleines Modell verdrehte dabei, wer es jetzt fuehrt.
func (c *Controller) meldeUebergabe(ctx context.Context, tools []mcp.Tool, raw string) bool {
	var doc struct {
		Events []map[string]any `json:"events"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return false
	}
	gemeint, neu := false, []map[string]any{}
	for _, ev := range doc.Events {
		if textFeld(ev, "event") != "trust" {
			continue
		}
		if _, da := ev["whole_company"]; da {
			c.istAssistent = ev["players_helper"] == true
			c.meldeCrew()
		}
		if ev["entrusted"] == nil && ev["taken_back"] == nil {
			continue
		}
		gemeint = true
		for _, s := range alsListe(ev["entrusted"]) {
			if m, ok := s.(map[string]any); ok {
				neu = append(neu, map[string]any{"id": m["ship"], "name": m["name"]})
			}
		}
	}
	if !gemeint {
		return false
	}
	for _, ev := range doc.Events {
		// Dieselbe Meldung nennt oft gleich die neue Lage mit. Aus der machte ein
		// kleines Modell „Du führst jetzt Miner 1“.
		if t := textFeld(ev, "event"); t != "trust" && t != "situation" {
			return false
		}
	}
	if namen := schiffsnamen(slices.DeleteFunc(neu, c.istEigenes)); namen != "" && !c.nurAufAnfrage {
		c.sprich(ctx, tools, c.t("Ich führe jetzt %s.", namen))
	}
	return true
}
