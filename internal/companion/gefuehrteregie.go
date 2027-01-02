package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"galaxyspar/internal/mcp"
)

// Auftraege mit dem kleinen Modell der Crew. Frei erzaehlen kann es nicht: Mit der
// ganzen Anleitung des Spiels bot es keinen einzigen Auftrag an. Darum sucht
// Wingvox den Anlass im Spiel (Nachrichten, Karte, Feinde), baut die Schritte
// selbst, und das Modell schreibt nur, wie die Figur davon erzaehlt.

type gefuehrteRegie struct {
	anfang  string   // die Lage beim Verbinden, siehe momentAus
	benutzt []string // Nachrichten, aus denen schon ein Auftrag wurde
	ziele   []string // die letzten Ziele, damit es nicht zweimal dorthin geht
	runde   int
	letzte  string // erkundung, bote oder jagd: die Art des letzten Auftrags
	// der letzte angenommene Auftrag war ein Kampf. Ein abgelaufenes Angebot zaehlt nicht.
	gekaempft bool
	dank      int
	wuerfel   *int   // damit nicht jede Sitzung mit denselben Worten beginnt
	geber     string // wer den laufenden Auftrag gab
	worum     string // was zu tun ist, in einem Satz
	hilfeAb   time.Time
	hilfeNr   int
	hilfeDa   bool // die zugesagten Schiffe sind im Spiel
	maschine  map[string]string
	faden     *faden
	imFaden   bool     // der laufende Auftrag gehoert zur Geschichte
	reden     []string // die letzten Funksprueche zu Auftraegen
}

// laune waehlt reihum aus n, der Anfang ist jede Sitzung ein anderer.
func (r *gefuehrteRegie) laune(i, n int) int {
	if r.wuerfel == nil {
		w := rand.IntN(60)
		r.wuerfel = &w
	}
	return (i + *r.wuerfel) % n
}

// momentAus macht aus der Antwort auf take_pilot ein Ereignis ohne Anlass. Am Dock
// schickt das Spiel sonst minutenlang nichts: In Dans Runde vom 2.1.2027 kam der
// erste Auftrag erst nach viereinhalb Minuten, obwohl das Spiel ihn gleich verlangte.
func momentAus(antwort string) string {
	var doc struct {
		Moment map[string]any `json:"moment"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(antwort)), &doc) != nil || doc.Moment == nil {
		return ""
	}
	return alsJSON(map[string]any{"ok": true, "events": []any{}, "moment": doc.Moment})
}

const hilfePause = 15 * time.Minute

type sektor struct {
	id     float64
	name   string
	herr   string
	spruen int
}

type fraktion struct {
	id, name, art string
	ansehen       float64
}

func (f fraktion) feind() bool { return f.ansehen <= -20 }

// auftragsplan ist alles, was feststeht, bevor das Modell ein Wort schreibt.
type auftragsplan struct {
	ziel     sektor
	titel    string // kleine Modelle reihen hier nur Stichwoerter auf
	anlass   string // wahr, aus dem Spiel
	wozu     string // was sich dadurch aendert
	tun      string // was der Spieler tun soll, als Nebensatz mit „zu“
	bitte    string // davon nur der Anfang, den Rest zeigt der Auftrag
	schritte []any
	lohn     float64
	art      string // jagd, bote, erkundung
	feind    fraktion
	station  string
	quelle   []string // Nachrichten, die das Modell dazu kannte
	geheim   string   // siehe faden
	schluss  bool     // damit endet die Geschichte
}

var (
	reKartensektor = regexp.MustCompile(`^(\d+)\s+(.+?)\s+\((.+), (\d+) jumps?\)`)
	reJaegerbau    = regexp.MustCompile(`(?i)jäger|fighter`)
	reRumpfzeile   = regexp.MustCompile(`^(\w+):.*\bcrew (\d+), (\d+) Cr`)
	// Zu gross fuer einen einzelnen Piloten, oder schon vorbei.
	reNichtJagen = regexp.MustCompile(`(?i)zerstört|destroyed|erobert|conquer|captured|verloren|\blost\b|GROSSE|great rift|nest\b|hive\b|großkampf|capital ship|kriegshalle|war hall|schmiede|forge\b|erwartet|expected|eröffnet|opened in`)
	reZahlwort   = regexp.MustCompile(`\d+`)
	reEinzeln    = regexp.MustCompile(`(?i)einzeln|\bein \S*Späher|\b1 schiff|\(1\)|\bsingle\b|\ba \S* ?scout|\b1 ship`)
	reHonorar    = regexp.MustCompile(`(?i)credits?\b|belohnung|bezahl\w*|reward|payment|lohn\b`)
)

// fuehreRegie bietet einen Auftrag an oder reagiert auf sein Ende. true: Damit ist
// das Ereignis beantwortet.
func (c *Controller) fuehreRegie(ctx context.Context, tools []mcp.Tool, raw string, jetzt time.Time) bool {
	var doc struct {
		Events []map[string]any `json:"events"`
		Moment map[string]any   `json:"moment"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return false
	}
	b, r := &c.erz.missionen, &c.erz.regie
	if b.zugesagt != "" { // angenommen, aber das Spiel wollte ihn nicht
		b.zugesagt, b.nachtrag = "", ""
		c.sendeFunk(ctx, tools, r.geber, c.t("Tut mir leid, der Auftrag hat sich gerade erledigt. Ich melde mich, wenn es etwas Neues gibt."))
		return true
	}
	var bitte map[string]any
	braucht, redet := strings.HasPrefix(textFeld(doc.Moment, "their_mission"), "none"), false
	for _, ev := range doc.Events {
		typ := textFeld(ev, "event")
		switch {
		case eigeneMission(ev) && (typ == "mission_completed" || typ == "mission_failed"):
			if c.nachAuftrag(ctx, tools, ev) {
				return true
			}
		case typ == "mission_needed":
			braucht = true
		case typ == "under_fire" || typ == "threat":
			return false
		case reWartetAufAntwort.MatchString(typ):
			redet = true
			if willArbeit(ev) && ev["offers_a_job"] == nil {
				bitte = ev
			}
		}
	}
	if feinde, _ := zahl(doc.Moment["enemies_within_40_km"]); feinde > 0 && bitte == nil || redet && bitte == nil || !redet && !braucht {
		return false
	}
	nichts := func(grund string) bool {
		c.notiere("storyteller", map[string]any{"was": "kein Auftrag", "grund": grund, "ms": time.Since(jetzt).Milliseconds()})
		return false
	}
	if g := c.zuViel("", jetzt); g != "" {
		return nichts(g)
	}
	if bitte == nil && kiIstLangsam(jetzt) {
		return nichts("KI ist gerade langsam")
	}
	var f *figur
	if bitte != nil {
		if f = c.sprecher(bitte); f == nil || f.haltung == magNicht || f.angebot != nil {
			return false
		}
	} else if g := c.erz.regie.faden; g != nil && g.geschafft > 0 { // die Geschichte erzaehlt weiter, wer sie begann
		f = c.erz.figuren[g.geber]
	}
	if f == nil {
		f = c.auftraggeber(ctx, tools)
	}
	if f == nil || f.stumm {
		return nichts("niemand da, der ihn geben kann")
	}
	c.siehNach(ctx, tools)
	plan, weiter := c.planeAuftrag(ctx, tools, f)
	if plan == nil {
		return nichts("kein fliegbarer Auftrag gefunden")
	}
	c.setzeStatus(StatusArbeitet, c.t("Denkt über das Ereignis nach."))
	c.lerneKlang(ctx, f)
	rede := c.auftragsWorte(ctx, f, plan, weiter)
	angeboten := c.bietePlanAn(ctx, tools, f, plan, rede, weiter, jetzt)
	c.notiere("storyteller", map[string]any{"was": "angebot", "angeboten": angeboten, "figur": f.name, "titel": plan.titel, "art": plan.art, "anlass": plan.anlass,
		"geheim": plan.geheim, "schritte": plan.schritte, "fortsetzung": weiter, "ms": time.Since(jetzt).Milliseconds()})
	return angeboten
}

func (c *Controller) bietePlanAn(ctx context.Context, tools []mcp.Tool, f *figur, plan *auftragsplan, rede string, weiter bool, jetzt time.Time) bool {
	act, da := FindeTool(tools, "act")
	if !da {
		return false
	}
	b, r := &c.erz.missionen, &c.erz.regie
	auftrag := map[string]any{"do": "mission", "title": plan.titel, "text": rede, "person": f.schluessel, "steps": plan.schritte,
		"reward": map[string]any{"credits": plan.lohn, "standing": 2.0}, "time": 3600.0, "difficulty": "normal"}
	b.bemerkt = nil
	if behalten, fehlt := c.richteMission(ctx, tools, auftrag); !behalten || fehlt != "" {
		return false
	}
	if p := c.pruefeSchritte(ctx, tools, auftrag); p != "" {
		c.protokoll("info", kurzText(p, 200))
		return false
	}
	args := map[string]any{"actions": c.alsAngebot([]any{auftrag}, jetzt)}
	b.bemerkt = nil
	res, err := c.host.CallTool(ctx, act.Name, args)
	if err != nil || res == nil {
		b.angebot = nil
		return false
	}
	antwort := res.Text()
	zweiter := c.bringeAngebot(ctx, act, args, antwort)
	if b.angebot == nil {
		c.protokoll("info", c.t("Das Spiel hat eine Szene abgelehnt: %s", kurzText(antwort, 240)))
		return false
	}
	if !zweiter {
		c.merkeSzene(args, antwort)
	} else {
		f.merke(f.name + ": " + KuerzeText(rede, 160))
	}
	r.geber, r.worum = f.schluessel, plan.tun
	r.merkeRede(rede)
	c.knuepfe(f, plan, weiter)
	r.ziele = append(r.ziele, plan.ziel.name)
	r.ziele = r.ziele[max(0, len(r.ziele)-3):]
	r.benutzt = append(append(r.benutzt, plan.quelle...), plan.anlass)
	r.runde++
	r.letzte, r.gekaempft = plan.art, false
	return true
}

// auftraggeber ist jemand, der dort arbeitet, wo der Spieler gerade ist.
func (c *Controller) auftraggeber(ctx context.Context, tools []mcp.Tool) *figur {
	b := &c.erz.missionen
	wer := b.ortskraft()
	if wer == "" && b.hier != nil { // die Stationen dieses Sektors kennt noch niemand
		if doc := c.sieh(ctx, tools, map[string]any{"what": "sector", "id": fmt.Sprint(*b.hier)}); doc != nil {
			b.lerneOrte(doc, "")
			s, _ := doc["sector"].(map[string]any)
			for _, el := range alsListe(s["stations"]) {
				if m, _ := el.(map[string]any); m != nil && textFeld(m, "stance") != "hostile" {
					b.merkeAmt(m["id"], *b.hier)
				}
			}
			wer = b.ortskraft()
		}
	}
	if wer == "" {
		return nil
	}
	if f := c.erz.figuren[wer]; f != nil {
		return f
	}
	station, _, _ := strings.Cut(strings.TrimPrefix(wer, "st"), "_")
	if doc := c.sieh(ctx, tools, map[string]any{"what": "station", "id": station}); doc != nil {
		if s, _ := doc["station"].(map[string]any); textFeld(s, "stance") == "hostile" {
			return nil
		}
		c.erz.suche(doc, false)
	}
	if f := c.erz.figuren[wer]; f != nil {
		return f
	}
	for _, f := range c.erz.bekannteFiguren() { // die Werft hat vielleicht keinen Hafenmeister
		if strings.HasPrefix(f.schluessel, "st"+station+"_") {
			return f
		}
	}
	return nil
}

func (c *Controller) sieh(ctx context.Context, tools []mcp.Tool, args map[string]any) map[string]any {
	see, da := FindeTool(tools, "see")
	if !da {
		return nil
	}
	res, err := c.host.CallTool(ctx, see.Name, args)
	if err != nil || res == nil || res.IsError {
		return nil
	}
	var doc map[string]any
	if json.Unmarshal([]byte(strings.TrimSpace(res.Text())), &doc) != nil || doc["ok"] == false {
		return nil
	}
	return doc
}

// ---------- Was zu tun ist ----------

func (c *Controller) schauUm(ctx context.Context, tools []mcp.Tool) umschau {
	var u umschau
	karte := c.sieh(ctx, tools, map[string]any{"what": "map", "jumps": 3})
	for _, z := range alsListe(karte["sectors"]) {
		if m := reKartensektor.FindStringSubmatch(fmt.Sprint(z)); m != nil {
			id, _ := strconv.ParseFloat(m[1], 64)
			n, _ := strconv.Atoi(m[4])
			if n <= 3 {
				u.gegend = append(u.gegend, sektor{id, m[2], m[3], n})
			}
		}
	}
	lage := c.sieh(ctx, tools, map[string]any{"what": "overview"})
	for _, el := range alsListe(lage["factions"]) {
		m, _ := el.(map[string]any)
		n, _ := m["standing_with_player"].(float64)
		f := fraktion{textFeld(m, "id"), textFeld(m, "name"), textFeld(m, "kind"), n}
		u.alle = append(u.alle, f)
		if f.feind() {
			u.feinde = append(u.feinde, f)
		}
	}
	u.gegend = slices.DeleteFunc(u.gegend, func(s sektor) bool {
		return slices.ContainsFunc(u.feinde, func(f fraktion) bool { return f.id == s.herr || f.name == s.herr })
	})
	sort.Slice(u.gegend, func(i, j int) bool {
		a, b := u.gegend[i], u.gegend[j]
		return a.spruen < b.spruen || a.spruen == b.spruen && a.id < b.id
	})
	for _, z := range alsListe(lage["logbook_latest_first"]) {
		if n, ok := strings.CutPrefix(fmt.Sprint(z), "Nachrichten: "); ok {
			u.neues = append(u.neues, strings.TrimSpace(n))
		} else if n, ok := strings.CutPrefix(fmt.Sprint(z), "News: "); ok {
			u.neues = append(u.neues, strings.TrimSpace(n))
		}
	}
	for _, n := range c.erz.neuigkeiten {
		if !slices.Contains(u.neues, n) {
			u.neues = append(u.neues, n)
		}
	}
	return u
}

// planeAuftrag fuehrt eine begonnene Geschichte weiter (true) oder beginnt neu.
func (c *Controller) planeAuftrag(ctx context.Context, tools []mcp.Tool, f *figur) (*auftragsplan, bool) {
	r, u := &c.erz.regie, c.schauUm(ctx, tools)
	if g := r.faden; g != nil {
		switch {
		case g.geschafft == 0: // nie angenommen
			r.faden = nil
		case g.geber == f.schluessel:
			p := c.entwerfe(ctx, tools, f, u, true)
			if p == nil { // zur Reserve aus dem, was sicher geht
				p = c.waehle(ctx, f, c.fortsetzungen(ctx, tools, f, u), true)
			}
			if p != nil {
				p.titel = c.t("%s Teil %d", p.titel, g.geschafft+1)
				return p, true
			}
			r.faden = nil
		}
	}
	if p := c.entwerfe(ctx, tools, f, u, false); p != nil {
		return p, false
	}
	return c.waehle(ctx, f, c.anfaenge(ctx, tools, f, u), false), false
}

// anfaenge nennt, womit eine Geschichte beginnen kann. Zuerst das, was im Spiel
// wirklich geschieht.
func (c *Controller) anfaenge(ctx context.Context, tools []mcp.Tool, f *figur, u umschau) []*auftragsplan {
	r := &c.erz.regie
	var out []*auftragsplan
	nah := slices.DeleteFunc(slices.Clone(u.gegend), func(s sektor) bool { return slices.Contains(r.ziele, s.name) })
	for _, n := range u.neues {
		if len(out) >= 2 || slices.Contains(r.benutzt, n) || slices.Contains(r.benutzt, reAnzahl.ReplaceAllString(n, "")) || reNichtJagen.MatchString(n) {
			continue
		}
		s, da := c.ortDerNachricht(n, nah)
		if !da || slices.ContainsFunc(out, func(p *auftragsplan) bool { return p.ziel.id == s.id }) {
			continue
		}
		i := slices.IndexFunc(u.feinde, func(m fraktion) bool { return nenntMacht(n, m) })
		if i < 0 { // eine friedliche Nachricht ist auch ein Grund hinzufliegen
			if s.spruen > 0 {
				out = append(out, c.erkundung(f, s, n))
			}
			continue
		}
		zahl := 2.0
		if reEinzeln.MatchString(n) {
			zahl = 1
		}
		if !zuViele(n) {
			if p := c.jagd(ctx, tools, f, s, u.feinde[i], n, zahl); p != nil {
				out = append(out, p)
			}
		}
	}
	nah = slices.DeleteFunc(nah, func(s sektor) bool {
		return s.spruen == 0 || slices.ContainsFunc(out, func(p *auftragsplan) bool { return p.ziel.id == s.id })
	})
	if len(nah) == 0 {
		return out
	}
	stelle := func(i int) sektor { return nah[(r.runde+i)%len(nah)] }
	if p := u.piraten(); len(p) > 0 {
		m, s := p[r.runde%len(p)], stelle(0)
		if j := c.jagd(ctx, tools, f, s, m, c.t("Im Sektor %s wurden Schiffe von %s gesichtet.", s.name, m.name), 2); j != nil {
			out = append(out, j)
		}
	}
	if p := c.botengang(ctx, tools, stelle(1)); p != nil {
		out = append(out, p)
	}
	if a, b := stelle(2), stelle(3); a.id != b.id {
		out = append(out, c.patrouille(f, a, b, c.t("Aus den Sektoren %s und %s kam länger keine Meldung.", a.name, b.name)))
	} else {
		out = append(out, c.erkundung(f, a, c.t("Aus dem Sektor %s kam länger keine Meldung.", a.name)))
	}
	return out
}

// ortDerNachricht: „hat A geräumt und zieht weiter nach B“ spielt in B.
func (c *Controller) ortDerNachricht(n string, nah []sektor) (sektor, bool) {
	stelle := func(name string) int {
		treffer := regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}])`+regexp.QuoteMeta(name)+`(?:$|[^\p{L}\p{N}])`).FindAllStringIndex(n, -1)
		if len(treffer) == 0 {
			return -1
		}
		return treffer[len(treffer)-1][0]
	}
	best, wo := sektor{}, -1
	for _, s := range nah {
		if i := stelle(s.name); i > wo {
			best, wo = s, i
		}
	}
	if wo < 0 {
		return best, false
	}
	for name, o := range c.erz.missionen.orte {
		if o["sector"] != nil && stelle(name) > wo {
			return best, false
		}
	}
	return best, true
}

func nenntMacht(n string, f fraktion) bool {
	for _, w := range append(strings.Fields(f.name), f.id) {
		switch strings.ToLower(w) {
		case "clan", "guild", "free", "great", "black", "iron":
			continue
		}
		if len(w) > 3 && regexp.MustCompile(`\b`+regexp.QuoteMeta(w)+`\b`).MatchString(n) {
			return true
		}
	}
	return false
}

func zuViele(n string) bool {
	return slices.ContainsFunc(reZahlwort.FindAllString(n, -1), func(z string) bool { k, _ := strconv.Atoi(z); return k > 4 })
}

// heimweg fuehrt zurueck zur Station der Figur. Ein Kapitaen im All hat keine.
func heimweg(f *figur) []any {
	m := reStationsamtNr.FindStringSubmatch(f.schluessel)
	if m == nil {
		return nil
	}
	n, _ := strconv.ParseFloat(m[1], 64)
	return []any{map[string]any{"goto": map[string]any{"station": n}, "text": "Zurück zu " + f.name}}
}

var reStationsamtNr = regexp.MustCompile(`^st(\d+)_\w+$`)

var gefahrTitel = []string{"Gefahr in %s", "Einsatz in %s", "Ruhe für %s"}

func (c *Controller) jagd(ctx context.Context, tools []mcp.Tool, f *figur, s sektor, m fraktion, anlass string, zahl float64) *auftragsplan {
	klasse := c.jaeger(ctx, tools, m.id)
	if klasse == "" {
		return nil
	}
	was := c.t("im Sektor %s zwei Jäger von %s zu vertreiben", s.name, m.name)
	if zahl == 1 {
		was = c.t("im Sektor %s einen Jäger von %s zu vertreiben", s.name, m.name)
	}
	p := &auftragsplan{art: "jagd", feind: m, titel: c.t(gefahrTitel[c.erz.regie.runde%len(gefahrTitel)], s.name), ziel: s, anlass: anlass, tun: was, lohn: 5000 + 8000*zahl + 3000*float64(s.spruen)}
	if s.spruen > 0 {
		p.schritte = append(p.schritte, map[string]any{"goto": map[string]any{"sector": s.id}, "text": c.t("Flieg nach %s", s.name)})
	}
	p.schritte = append(p.schritte, map[string]any{"destroy": map[string]any{"faction": m.id, "class": klasse, "count": zahl, "sector": s.id}, "text": c.t("Gegner: Jäger von %s", m.name)})
	p.schritte = append(p.schritte, c.zurueck(f)...)
	return p
}

func (c *Controller) erkundung(f *figur, s sektor, anlass string) *auftragsplan {
	return &auftragsplan{art: "erkundung", titel: c.t("Erkundung von %s", s.name), ziel: s, anlass: anlass, tun: c.t("in den Sektor %s zu fliegen und sich dort kurz umzusehen", s.name), lohn: 4000 + 3000*float64(s.spruen),
		schritte: append(c.umsehen(s), c.zurueck(f)...)}
}

func (c *Controller) umsehen(s sektor) []any {
	return []any{
		map[string]any{"goto": map[string]any{"sector": s.id}, "text": c.t("Flieg nach %s", s.name)},
		map[string]any{"wait": float64(erkundungsDauer), "text": c.t("Sieh dich in %s um", s.name)},
	}
}

// botengang fuehrt zu einer echten Station im Nachbarsektor.
func (c *Controller) botengang(ctx context.Context, tools []mcp.Tool, s sektor) *auftragsplan {
	for _, h := range c.haefen(ctx, tools, s) {
		id, name := h.id, h.name
		return &auftragsplan{art: "bote", station: name, titel: c.t("Nachricht für %s", name), ziel: s, anlass: c.t("Eine eilige Nachricht muss zur Station %s im Sektor %s, aber niemand fliegt dorthin.", name, s.name),
			tun: c.t("die Nachricht zur Station %s im Sektor %s zu bringen und dort anzudocken", name, s.name), lohn: 4000 + 3000*float64(s.spruen),
			schritte: []any{map[string]any{"goto": map[string]any{"sector": s.id}, "text": c.t("Flieg nach %s", s.name)},
				map[string]any{"dock": id, "text": c.t("Dock an der Station %s an", name)}}}
	}
	return nil
}

func (c *Controller) zurueck(f *figur) []any {
	weg := heimweg(f)
	for _, el := range weg {
		el.(map[string]any)["text"] = c.t("Kehr zu %s zurück", f.name)
	}
	return weg
}

// jaeger waehlt einen leichten Jaeger der Fraktion: ein, zwei Mann Besatzung und
// nicht das teuerste Schiff.
func (c *Controller) jaeger(ctx context.Context, tools []mcp.Tool, seite string) string {
	r := &c.erz.regie
	if k, da := r.maschine[seite]; da {
		return k
	}
	type rumpf struct {
		name  string
		preis int
	}
	var liste []rumpf
	doc := c.sieh(ctx, tools, map[string]any{"what": "hulls", "id": seite})
	for _, z := range alsListe(doc["hulls"]) {
		m := reRumpfzeile.FindStringSubmatch(fmt.Sprint(z))
		if m == nil {
			continue
		}
		// Axiom und Rift Brood fliegen ohne Besatzung, darum zaehlt zuerst die Bauart.
		if leute, _ := strconv.Atoi(m[2]); leute > 2 || leute < 1 && !reJaegerbau.MatchString(fmt.Sprint(z)) {
			continue // Drohnen und grosse Schiffe
		}
		preis, _ := strconv.Atoi(m[3])
		liste = append(liste, rumpf{m[1], preis})
	}
	wahl := ""
	if len(liste) > 0 {
		sort.Slice(liste, func(i, j int) bool { return liste[i].preis < liste[j].preis })
		wahl = liste[len(liste)/3].name
	}
	if doc != nil {
		if r.maschine == nil {
			r.maschine = map[string]string{}
		}
		r.maschine[seite] = wahl
	}
	return wahl
}

// ---------- Was die Figur dazu sagt ----------

// Ein kleines Modell greift sonst jedes Mal zu denselben Wendungen.
var (
	bittLaunen = []string{
		"Sie erzählt es wie eine Neuigkeit, die sie eben erst gehört hat.",
		"Sie beginnt mit der Bitte und nennt erst danach den Grund.",
		"Sie sagt es knapp, wie eine Meldung im Einsatz.",
		"Sie gibt zu, dass ihr das keine Ruhe lässt.",
		"Sie fragt offen, ob gerade Zeit dafür ist.",
		"Sie sagt, dass sie auf seine Hilfe zählt.",
	}
	ahnungen = []string{
		"Sie glaubt, dass mehr dahintersteckt.",
		"Sie sagt, auf wen sie jetzt ein Auge hat.",
		"Sie will weiter die Ohren offen halten.",
		"Sie traut der Ruhe noch nicht.",
	}
	dankLaunen = []string{
		"Die Figur ist erleichtert und bedankt sich bei %s.",
		"Die Figur hatte kaum noch daran geglaubt und lobt %s.",
		"Die Figur sagt %s, was sich dort jetzt ändert, und bedankt sich.",
		"Die Figur sagt %s, dass sie sich das merken wird.",
		"Die Figur ist beeindruckt, wie schnell %s war.",
		"Die Figur lobt %s auf ihre trockene Art, ohne das Wort Danke.",
		"Die Figur erzählt %s, wer sich darüber besonders freut.",
		"Die Figur gibt %s gegenüber zu, dass sie sich Sorgen gemacht hat.",
	}
)

var reInSektor = regexp.MustCompile(`\bin Sektor\b`)

// auftragsWorte laesst das Modell erzaehlen. Nennt es einen anderen Ort oder
// erfindet es Zahlen, gilt nach dem zweiten Versuch der schlichte Satz mit den Tatsachen.
func (c *Controller) auftragsWorte(ctx context.Context, f *figur, p *auftragsplan, weiter bool) string {
	name, r := c.erz.nameDesSpielers(), &c.erz.regie
	frage := c.t("Figur: %s.", f.kurz(130)) + "\n"
	if weiter {
		for _, t := range r.faden.bisher {
			frage += c.t("Bisher: %s hat geholfen, %s.", name, t) + "\n"
		}
	}
	frage += c.t("Was gerade geschieht: %s", p.anlass) + "\n"
	if p.wozu != "" {
		frage += c.t("Darum hilft es: %s", p.wozu) + "\n"
	}
	if p.schluss {
		frage += c.t("Es ist der letzte Auftrag dieser Geschichte, das weiß die Figur.") + "\n"
	}
	bitte := p.tun
	if p.bitte != "" {
		bitte = p.bitte
	}
	frage += c.t("Aufgabe: Schreib zwei kurze Sätze, zusammen höchstens 30 Wörter. Im ersten erzählt die Figur %s, was gerade geschieht, im zweiten bittet sie darum, %s. Nenne den Sektor %s beim Namen. %s Keine anderen Orte, keine Zahlen, keine Bezahlung.", name, bitte, p.ziel.name, c.t(bittLaunen[r.laune(r.runde, len(bittLaunen))]))
	tatsachen := p.anlass + " " + p.wozu + " " + p.tun + " " + strings.Join(append([]string{p.ziel.name}, r.bisher()...), " ")
	rede := c.frischeRede(ctx, "auftragsworte", frage, tatsachen, func(rede string) string { return c.pruefeRede(f, p, tatsachen, rede) })
	if rede != "" {
		return rede
	}
	return p.anlass + " " + c.t("Ich bitte dich, %s.", p.tun)
}

func (r *gefuehrteRegie) bisher() []string {
	if r.faden == nil {
		return nil
	}
	return r.faden.bisher
}

// frischeRede fragt bis zu dreimal. Falsches gilt nie. Eine abgenutzte Wendung kostet
// hoechstens einen neuen Versuch: In Dans Runde vom 2.1.2027 wurden zwei von drei
// Entwuerfen verworfen, das waren 20 Sekunden, in denen die Crew warten musste.
func (c *Controller) frischeRede(ctx context.Context, zweck, frage, tatsachen string, pruefe func(string) string) string {
	hinweis, notfalls := "", ""
	for versuch := range 3 {
		beginn := time.Now()
		m := argumentAlsMap(c.kurzeAnfrage(ctx, zweck, c.systemPromptFigur(), frage+hinweis, redeForm, 180))
		rede := reInSektor.ReplaceAllString(figurenSatz(textFeld(m, "rede")), "im Sektor")
		problem := pruefe(rede)
		if problem == "" {
			alt := c.erz.regie.abgenutzt(rede, tatsachen)
			if alt == "" || notfalls != "" {
				return rede
			}
			notfalls = rede
			problem = c.t("Die Worte „%s“ hat sie zuletzt schon benutzt. Sag es anders.", alt)
		} else if notfalls != "" {
			return notfalls
		}
		c.notiere("storyteller", map[string]any{"was": zweck, "versuch": versuch + 1, "entwurf": rede, "verworfen": problem, "ms": time.Since(beginn).Milliseconds()})
		hinweis = "\n" + c.t("Verbessere: %s", problem)
	}
	return notfalls
}

// reSiezt: Mitten im Satz gross geschrieben, also nicht „sie“ oder ein Satzanfang.
var reSiezt = regexp.MustCompile(`[\p{Ll},] (?:Sie|Ihnen|Ihr(?:e[nmrs]?)?)\b`)

func (c *Controller) pruefeRede(f *figur, p *auftragsplan, tatsachen, rede string) string {
	for _, o := range []string{p.ziel.name, p.station} {
		if o != "" && regexp.MustCompile(`(?i)\b(?:hier|here) (?:auf|in|an|bei|im|at|on) (?:der |dem |the )?(?:station |sektor |sector )?`+regexp.QuoteMeta(o)).MatchString(rede) {
			return c.t("Die Figur ist selbst nicht in %s.", o)
		}
	}
	n := len([]rune(rede))
	switch {
	case n < 25:
		return c.t("Die Rede ist zu kurz.")
	case n > 300:
		return c.t("Höchstens zwei kurze Sätze.")
	case !strings.Contains(strings.ToLower(rede), strings.ToLower(p.ziel.name)):
		return c.t("Der Sektor %s fehlt.", p.ziel.name)
	case p.station != "" && (p.bitte == "" || strings.Contains(p.bitte, p.station)) && !strings.Contains(strings.ToLower(rede), strings.ToLower(p.station)):
		return c.t("Die Station %s fehlt, dort soll der Spieler andocken.", p.station)
	case reHonorar.MatchString(rede):
		return c.t("Sprich nicht über Bezahlung.")
	case reHilfeVersprochen.MatchString(rede):
		return c.t("Die Figur kann keine Schiffe schicken.")
	case strings.HasPrefix(strings.ToLower(c.spielerSprache()), "german") && reSiezt.MatchString(rede):
		return "Die Figur sagt du, nicht Sie."
	case anredeAnSichSelbst(rede, f):
		return c.t("Die Figur spricht zum Spieler, nicht zu sich selbst.")
	case f.hatGesagt(rede):
		return c.t("Das hat sie schon gesagt.")
	}
	for _, z := range reZahlwort.FindAllString(rede, -1) {
		if !slices.Contains(reZahlwort.FindAllString(tatsachen, -1), z) {
			return c.t("Erfinde keine Zahlen.")
		}
	}
	if o := c.fremderOrt(rede, tatsachen); o != "" {
		return c.t("%s hat damit nichts zu tun.", o)
	}
	return ""
}

// fremderOrt nennt einen Ort aus dem Spiel, der nicht zu diesem Auftrag gehoert.
func (c *Controller) fremderOrt(text, tatsachen string) string {
	low, erlaubt := strings.ToLower(text), strings.ToLower(tatsachen)
	b := &c.erz.missionen
	for name, o := range b.orte {
		if len([]rune(name)) < 5 || strings.Contains(erlaubt, name) || !strings.Contains(low, name) {
			continue
		}
		if n, ok := zahl(o["sector"]); ok && b.hier != nil && n == *b.hier {
			continue // dort ist der Spieler gerade
		}
		if n, ok := zahl(o["station"]); ok && b.dock > 0 && n == b.dock {
			continue
		}
		return name
	}
	return ""
}

var reAuftragsrede = regexp.MustCompile(`(?i)\baufträge?n?\b|\bauftrags?\b|\b(?:missions?|jobs?)\b`)

var reFragesatz = regexp.MustCompile(`[^.!?]*\?+["“]?\s*`)

// ohneFragen laesst beim Dank Saetze wie „Aber was war das eigentlich?“ weg.
func ohneFragen(rede string) string { return strings.TrimSpace(reFragesatz.ReplaceAllString(rede, "")) }

// nachAuftrag: Wer den Auftrag gab, meldet sich, wenn er vorbei ist.
func (c *Controller) nachAuftrag(ctx context.Context, tools []mcp.Tool, ev map[string]any) bool {
	r := &c.erz.regie
	f, worum, fertig := c.erz.figuren[r.geber], r.worum, textFeld(ev, "event") == "mission_completed"
	r.geber, r.worum = "", ""
	if worum == "" {
		return false
	}
	name := c.erz.nameDesSpielers()
	stand := c.t("%s hatte versprochen, %s. Daraus wurde nichts.", name, worum)
	aufgabe := c.t("Die Figur ist enttäuscht, dass die Zeit abgelaufen ist, und nimmt es %s nicht übel.", name)
	if fertig {
		stand = c.t("%s hatte versprochen, %s. Das ist jetzt geschafft.", name, worum)
		aufgabe = c.t(dankLaunen[r.laune(r.dank, len(dankLaunen))], name)
		r.dank++
	}
	tatsachen := worum
	if g := r.faden; g != nil && r.imFaden {
		if !fertig {
			r.faden = nil // die Geschichte endet hier
		} else {
			tatsachen += " " + strings.Join(g.bisher, " ")
			g.geschafft++
			if !g.schluss {
				// Ein Verdacht, der zur Geschichte gehoert, sagt mehr als „irgendwas stimmt nicht“.
				if g.geheim != "" && g.geschafft%2 == 1 {
					stand += "\n" + c.t("Ihr Verdacht, noch ohne Beweis: %s", g.geheim)
					aufgabe += " " + c.t("Dann deutet sie ihren Verdacht an.")
					tatsachen += " " + g.geheim
				} else {
					aufgabe += " " + c.t(ahnungen[r.laune(r.dank, len(ahnungen))])
				}
			} else {
				for _, t := range g.bisher {
					stand = c.t("Bisher: %s hat geholfen, %s.", name, t) + "\n" + stand
				}
				aufgabe = c.t("Damit ist die ganze Geschichte gut ausgegangen. Die Figur blickt kurz zurück und dankt %s für alles.", name)
			}
			g.bisher = append(g.bisher, worum)
			if g.schluss {
				r.faden = nil
			}
		}
	}
	if f == nil || f.stumm || strings.Contains(textFeld(ev, "reason", "why"), "given up") {
		return false
	}
	rede := c.frischeRede(ctx, "auftragsende", c.t("Figur: %s.", f.kurz(130))+"\n"+stand+"\n"+
		c.t("Aufgabe: %s Sie erwähnt weder Aufträge noch Bezahlung und fragt nichts. Höchstens zwei kurze Sätze.", aufgabe), tatsachen, func(rede string) string {
		switch {
		case len([]rune(rede)) < 8:
			return c.t("Die Rede ist zu kurz.")
		case reHonorar.MatchString(rede):
			return c.t("Sprich nicht über Bezahlung.")
		case len([]rune(ohneFragen(rede))) < 8:
			return c.t("Die Figur fragt jetzt nichts.")
		case reHilfeVersprochen.MatchString(rede):
			return c.t("Die Figur kann keine Schiffe schicken.")
		case reAuftragsrede.MatchString(ohneFragen(rede)):
			return c.t("Sprich nicht von Aufträgen.")
		case f.hatGesagt(rede):
			return c.t("Das hat sie schon gesagt.")
		}
		if o := c.fremderOrt(rede, tatsachen); o != "" {
			return c.t("%s hat damit nichts zu tun.", o)
		}
		return ""
	})
	rede = ohneFragen(rede)
	if rede == "" {
		return false
	}
	r.merkeRede(rede)
	return c.sendeFunk(ctx, tools, f.schluessel, rede)
}

// sendeFunk: Erst als Anruf. Nimmt das Spiel gerade keinen an, als Nachricht.
func (c *Controller) sendeFunk(ctx context.Context, tools []mcp.Tool, wer, text string) bool {
	act, da := FindeTool(tools, "act")
	if !da || wer == "" {
		return false
	}
	ruf := map[string]any{"do": "call", "person": wer, "text": text, "open": false}
	for _, a := range []map[string]any{ruf, c.alsNachricht(kopie(ruf))} {
		if textFeld(a, "do") == "call" && time.Now().Before(c.erz.missionen.anrufAb) {
			continue
		}
		args := map[string]any{"actions": []any{a}}
		res, err := c.host.CallTool(ctx, act.Name, args)
		if err != nil || res == nil {
			return false
		}
		if !res.IsError && !istAbsage(res.Text()) {
			c.merkeSzene(args, res.Text())
			return true
		}
	}
	return false
}

// arbeitsAuskunft: Der Spieler fragt nach dem Auftrag, lehnt ihn ab oder will
// Arbeit, wenn es gerade keine gibt.
func (c *Controller) arbeitsAuskunft(ev map[string]any, f *figur, worte string) string {
	b, r, name := &c.erz.missionen, &c.erz.regie, c.erz.nameDesSpielers()
	switch {
	case worte == c.t("Ablehnen"):
		if r.imFaden {
			r.faden = nil
		}
		return c.t("%[1]s kann gerade nicht helfen. Die Figur sagt zu %[1]s, dass das nicht schlimm ist, und wünscht guten Flug.", name)
	case b.angebotOffen(time.Now()) && r.geber == f.schluessel:
		return c.t("Sie hat %s gebeten, %s. Sie erklärt das noch einmal genau so und fragt, ob %s das macht.", name, r.worum, name)
	case !willArbeit(ev):
		return ""
	case len(b.takt.offen) > 0:
		return c.t("%s will Arbeit, hat aber noch den Auftrag „%s“ offen. Sie sagt, dass der zuerst fertig werden soll.", name, b.takt.offen[0])
	}
	return c.t("%s will Arbeit. Sie sagt ehrlich, dass sie gerade keine hat.", name)
}

// schickeGeleit holt zwei echte Jaeger, bevor die Figur sie zusagt. Sonst
// verspricht sie nur etwas.
func (c *Controller) schickeGeleit(ctx context.Context, tools []mcp.Tool, f *figur, jetzt time.Time) bool {
	r := &c.erz.regie
	act, da := FindeTool(tools, "act")
	if !da || f.seite == "" || f.haltung == magNicht || jetzt.Before(r.hilfeAb) {
		return false
	}
	klasse := c.jaeger(ctx, tools, f.seite)
	if klasse == "" {
		return false
	}
	r.hilfeNr++
	marke := fmt.Sprintf("geleit%d", r.hilfeNr)
	res, err := c.host.CallTool(ctx, act.Name, map[string]any{"actions": []any{map[string]any{"do": "spawn", "faction": f.seite, "class": klasse, "count": 2.0,
		"near": "player", "order": "guard", "to": "player", "as": marke}}})
	if err != nil || res == nil || res.IsError || istAbsage(res.Text()) {
		if res != nil {
			c.protokoll("info", c.t("Das Spiel hat eine Szene abgelehnt: %s", kurzText(res.Text(), 240)))
		}
		return false
	}
	r.hilfeAb, r.hilfeDa = jetzt.Add(hilfePause), true
	c.protokoll("aktion", c.t("Storyteller: %s schickt dir zwei Jäger zur Hilfe.", f.name))
	return true
}

// entlasseHilfe laesst die Helfer nach einer Weile wieder ihrer Wege fliegen.
func (c *Controller) entlasseHilfe(ctx context.Context, tools []mcp.Tool, jetzt time.Time) {
	r := &c.erz.regie
	if !r.hilfeDa || jetzt.Before(r.hilfeAb) {
		return
	}
	r.hilfeDa = false
	if act, da := FindeTool(tools, "act"); da {
		_, _ = c.host.CallTool(ctx, act.Name, map[string]any{"actions": []any{map[string]any{"do": "order", "ship": fmt.Sprintf("@geleit%d*", r.hilfeNr), "order": "free"}}})
	}
}
