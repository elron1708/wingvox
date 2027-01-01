package companion

import (
	"context"
	"encoding/json"
	"fmt"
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
	benutzt  []string // Nachrichten, aus denen schon ein Auftrag wurde
	ziele    []string // die letzten Ziele, damit es nicht zweimal dorthin geht
	runde    int
	dank     int
	geber    string // wer den laufenden Auftrag gab
	worum    string // was zu tun ist, in einem Satz
	tat      string // was der Spieler zuletzt geschafft hat
	hilfeAb  time.Time
	hilfeNr  int
	hilfeDa  bool // die zugesagten Schiffe sind im Spiel
	maschine map[string]string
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
	tun      string // was der Spieler tun soll, als Nebensatz mit „zu“
	schritte []any
	lohn     float64
}

var (
	reKartensektor = regexp.MustCompile(`^(\d+)\s+(.+?)\s+\((.+), (\d+) jumps?\)`)
	reRumpfzeile   = regexp.MustCompile(`^(\w+):.*\bcrew (\d+), (\d+) Cr`)
	// Zu gross fuer einen einzelnen Piloten, oder schon vorbei.
	reNichtJagen = regexp.MustCompile(`(?i)zerstört|destroyed|erobert|conquer|captured|verloren|\blost\b|GROSSE|great rift|nest\b|hive\b|großkampf|capital ship|kriegshalle|war hall|schmiede|forge\b|erwartet|expected|eröffnet|opened in`)
	reZahlwort   = regexp.MustCompile(`\d+`)
	reEinzeln    = regexp.MustCompile(`(?i)einzeln|\bein \S*Späher|\b1 schiff|\(1\)|\bsingle\b|\ba \S* ?scout|\b1 ship`)
	reHonorar    = regexp.MustCompile(`(?i)credits?\b|belohnung|reward|lohn\b`)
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
	if c.zuViel("", jetzt) != "" || bitte == nil && kiIstLangsam(jetzt) {
		return false
	}
	var f *figur
	if bitte != nil {
		if f = c.sprecher(bitte); f == nil || f.haltung == magNicht || f.angebot != nil {
			return false
		}
	} else {
		f = c.auftraggeber(ctx, tools)
	}
	if f == nil || f.stumm {
		return false
	}
	c.siehNach(ctx, tools)
	plan := c.planeAuftrag(ctx, tools, f)
	if plan == nil {
		return false
	}
	c.setzeStatus(StatusArbeitet, c.t("Denkt über das Ereignis nach."))
	c.lerneKlang(ctx, f)
	return c.bietePlanAn(ctx, tools, f, plan, c.auftragsWorte(ctx, f, plan), jetzt)
}

func (c *Controller) bietePlanAn(ctx context.Context, tools []mcp.Tool, f *figur, plan *auftragsplan, rede string, jetzt time.Time) bool {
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
	r.ziele = append(r.ziele, plan.ziel.name)
	r.ziele = r.ziele[max(0, len(r.ziele)-3):]
	r.benutzt = append(r.benutzt, plan.anlass)
	r.runde++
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

func (c *Controller) planeAuftrag(ctx context.Context, tools []mcp.Tool, f *figur) *auftragsplan {
	r := &c.erz.regie
	var nah []sektor
	karte := c.sieh(ctx, tools, map[string]any{"what": "map", "jumps": 3})
	for _, z := range alsListe(karte["sectors"]) {
		if m := reKartensektor.FindStringSubmatch(fmt.Sprint(z)); m != nil {
			id, _ := strconv.ParseFloat(m[1], 64)
			n, _ := strconv.Atoi(m[4])
			if n <= 3 {
				nah = append(nah, sektor{id, m[2], m[3], n})
			}
		}
	}
	lage := c.sieh(ctx, tools, map[string]any{"what": "overview"})
	var maechte []fraktion
	for _, el := range alsListe(lage["factions"]) {
		m, _ := el.(map[string]any)
		n, _ := m["standing_with_player"].(float64)
		maechte = append(maechte, fraktion{textFeld(m, "id"), textFeld(m, "name"), textFeld(m, "kind"), n})
	}
	feindlich := func(s sektor) bool {
		return slices.ContainsFunc(maechte, func(f fraktion) bool { return f.feind() && (f.id == s.herr || f.name == s.herr) })
	}
	nah = slices.DeleteFunc(nah, func(s sektor) bool { return feindlich(s) || slices.Contains(r.ziele, s.name) })
	sort.Slice(nah, func(i, j int) bool {
		return nah[i].spruen < nah[j].spruen || nah[i].spruen == nah[j].spruen && nah[i].id < nah[j].id
	})

	// Zuerst das, was im Spiel wirklich geschieht.
	var neues []string
	for _, z := range alsListe(lage["logbook_latest_first"]) {
		if n, ok := strings.CutPrefix(fmt.Sprint(z), "Nachrichten: "); ok {
			neues = append(neues, strings.TrimSpace(n))
		} else if n, ok := strings.CutPrefix(fmt.Sprint(z), "News: "); ok {
			neues = append(neues, strings.TrimSpace(n))
		}
	}
	for _, n := range c.erz.neuigkeiten {
		if !slices.Contains(neues, n) {
			neues = append(neues, n)
		}
	}
	for _, n := range neues {
		if slices.Contains(r.benutzt, n) || reNichtJagen.MatchString(n) {
			continue
		}
		s, da := c.ortDerNachricht(n, nah)
		if !da {
			continue
		}
		for _, m := range maechte {
			if m.feind() && nenntMacht(n, m) && !zuViele(n) {
				if p := c.jagd(ctx, tools, f, s, m, n); p != nil {
					return p
				}
			}
		}
	}
	nah = slices.DeleteFunc(nah, func(s sektor) bool { return s.spruen == 0 })
	if len(nah) == 0 {
		return nil
	}
	ziel := nah[r.runde%min(len(nah), 4)]
	piraten := slices.DeleteFunc(maechte, func(f fraktion) bool { return !f.feind() || !strings.Contains(strings.ToLower(f.art), "pirat") })
	switch r.runde % 3 {
	case 0:
		if len(piraten) > 0 {
			m := piraten[r.runde/3%len(piraten)]
			if p := c.jagd(ctx, tools, f, ziel, m, c.t("Im Sektor %s wurden Schiffe von %s gesichtet.", ziel.name, m.name)); p != nil {
				return p
			}
		}
	case 1:
		if p := c.botengang(ctx, tools, ziel); p != nil {
			return p
		}
	}
	for _, n := range neues { // eine friedliche Nachricht ist auch ein Grund hinzufliegen
		if s, da := c.ortDerNachricht(n, nah); da && !slices.Contains(r.benutzt, n) && !reNichtJagen.MatchString(n) &&
			!slices.ContainsFunc(maechte, func(m fraktion) bool { return m.feind() && nenntMacht(n, m) }) {
			return c.erkundung(f, s, n)
		}
	}
	return c.erkundung(f, ziel, c.t("Aus dem Sektor %s kam länger keine Meldung.", ziel.name))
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

func (c *Controller) jagd(ctx context.Context, tools []mcp.Tool, f *figur, s sektor, m fraktion, anlass string) *auftragsplan {
	klasse := c.jaeger(ctx, tools, m.id)
	if klasse == "" {
		return nil
	}
	zahl, was := 2.0, c.t("im Sektor %s zwei Jäger von %s zu vertreiben", s.name, m.name)
	if reEinzeln.MatchString(anlass) {
		zahl, was = 1, c.t("im Sektor %s einen Jäger von %s zu vertreiben", s.name, m.name)
	}
	p := &auftragsplan{titel: c.t(gefahrTitel[c.erz.regie.runde%len(gefahrTitel)], s.name), ziel: s, anlass: anlass, tun: was, lohn: 5000 + 8000*zahl + 3000*float64(s.spruen)}
	if s.spruen > 0 {
		p.schritte = append(p.schritte, map[string]any{"goto": map[string]any{"sector": s.id}, "text": c.t("Flieg nach %s", s.name)})
	}
	p.schritte = append(p.schritte, map[string]any{"destroy": map[string]any{"faction": m.id, "class": klasse, "count": zahl, "sector": s.id}, "text": c.t("Gegner: Jäger von %s", m.name)})
	p.schritte = append(p.schritte, c.zurueck(f)...)
	return p
}

func (c *Controller) erkundung(f *figur, s sektor, anlass string) *auftragsplan {
	return &auftragsplan{titel: c.t("Erkundung von %s", s.name), ziel: s, anlass: anlass, tun: c.t("in den Sektor %s zu fliegen und sich dort kurz umzusehen", s.name), lohn: 4000 + 3000*float64(s.spruen),
		schritte: append([]any{
			map[string]any{"goto": map[string]any{"sector": s.id}, "text": c.t("Flieg nach %s", s.name)},
			map[string]any{"wait": float64(erkundungsDauer), "text": c.t("Sieh dich in %s um", s.name)},
		}, c.zurueck(f)...)}
}

// botengang fuehrt zu einer echten Station im Nachbarsektor.
func (c *Controller) botengang(ctx context.Context, tools []mcp.Tool, s sektor) *auftragsplan {
	doc := c.sieh(ctx, tools, map[string]any{"what": "sector", "id": fmt.Sprint(s.id)})
	innen, _ := doc["sector"].(map[string]any)
	for _, el := range alsListe(innen["stations"]) {
		m, _ := el.(map[string]any)
		id, ok := zahl(m["id"])
		name := textFeld(m, "name")
		if !ok || name == "" || textFeld(m, "stance") == "hostile" {
			continue
		}
		c.erz.missionen.merkeOrt("station", name, id)
		return &auftragsplan{titel: c.t("Nachricht für %s", name), ziel: s, anlass: c.t("Eine eilige Nachricht muss zur Station %s im Sektor %s, aber niemand fliegt dorthin.", name, s.name),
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
		if leute, _ := strconv.Atoi(m[2]); leute < 1 || leute > 2 {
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

// Mit Temperatur 0 und derselben Figur klaenge sonst jeder Auftrag gleich.
var (
	bittLaunen = []string{
		"Sie macht sich Sorgen und bittet freundlich.",
		"Sie hat selbst niemanden, den sie losschicken kann.",
		"Sie fragt, ob gerade Zeit dafür ist.",
		"Sie bleibt ruhig, aber es ist ihr wichtig.",
	}
	dankLaunen = []string{
		"Die Figur ist erleichtert und bedankt sich bei %s.",
		"Die Figur hatte kaum noch daran geglaubt und lobt %s.",
		"Die Figur sagt %s, dass jetzt wieder Ruhe einkehrt, und bedankt sich.",
		"Die Figur sagt %s, dass sie sich das merken wird.",
	}
)

var reInSektor = regexp.MustCompile(`\bin Sektor\b`)

// auftragsWorte laesst das Modell erzaehlen. Nennt es einen anderen Ort oder
// erfindet es Zahlen, gilt nach dem zweiten Versuch der schlichte Satz mit den Tatsachen.
func (c *Controller) auftragsWorte(ctx context.Context, f *figur, p *auftragsplan) string {
	name := c.erz.nameDesSpielers()
	system := c.systemPromptFigur()
	frage := c.t("Figur: %s.", f.kurz(130)) + "\n" + c.t("Was gerade geschieht: %s", p.anlass) + "\n"
	if t := c.erz.regie.tat; t != "" {
		frage += c.t("Zuletzt hat %s geholfen, %s.", name, t) + "\n"
	}
	frage += c.t("Aufgabe: Schreib zwei ganze Sätze. Im ersten erzählt die Figur %s, was gerade geschieht, in ihren eigenen Worten. Im zweiten bittet sie %s, %s. Nenne den Sektor %s beim Namen. %s Keine anderen Orte, keine Zahlen, keine Bezahlung.", name, name, p.tun, p.ziel.name, c.t(bittLaunen[c.erz.regie.runde%len(bittLaunen)]))
	hinweis := ""
	for range 2 {
		m := argumentAlsMap(c.kurzeAnfrage(ctx, "auftrag", system, frage+hinweis, redeForm, 180))
		rede := reInSektor.ReplaceAllString(figurenSatz(textFeld(m, "rede")), "im Sektor")
		problem := c.pruefeRede(f, p, rede)
		if problem == "" {
			return rede
		}
		hinweis = "\n" + c.t("Verbessere: %s", problem)
	}
	return p.anlass + " " + c.t("Ich bitte dich, %s.", p.tun)
}

func (c *Controller) pruefeRede(f *figur, p *auftragsplan, rede string) string {
	n := len([]rune(rede))
	switch {
	case n < 25:
		return c.t("Die Rede ist zu kurz.")
	case n > 300:
		return c.t("Höchstens zwei kurze Sätze.")
	case !strings.Contains(strings.ToLower(rede), strings.ToLower(p.ziel.name)):
		return c.t("Der Sektor %s fehlt.", p.ziel.name)
	case reHonorar.MatchString(rede):
		return c.t("Sprich nicht über Bezahlung.")
	case reHilfeVersprochen.MatchString(rede):
		return c.t("Die Figur kann keine Schiffe schicken.")
	case anredeAnSichSelbst(rede, f):
		return c.t("Die Figur spricht zum Spieler, nicht zu sich selbst.")
	case f.hatGesagt(rede):
		return c.t("Das hat sie schon gesagt.")
	}
	for _, z := range reZahlwort.FindAllString(rede, -1) {
		if !slices.Contains(reZahlwort.FindAllString(p.anlass+" "+p.tun+" "+p.ziel.name, -1), z) {
			return c.t("Erfinde keine Zahlen.")
		}
	}
	if o := c.fremderOrt(rede, p); o != "" {
		return c.t("%s hat damit nichts zu tun.", o)
	}
	return ""
}

// fremderOrt nennt einen Ort aus dem Spiel, der nicht zu diesem Auftrag gehoert.
func (c *Controller) fremderOrt(text string, p *auftragsplan) string {
	low, erlaubt := strings.ToLower(text), strings.ToLower(p.anlass+" "+p.tun+" "+p.ziel.name)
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

// nachAuftrag: Wer den Auftrag gab, meldet sich, wenn er vorbei ist.
func (c *Controller) nachAuftrag(ctx context.Context, tools []mcp.Tool, ev map[string]any) bool {
	r := &c.erz.regie
	f, worum := c.erz.figuren[r.geber], r.worum
	r.geber, r.worum = "", ""
	if f == nil || f.stumm || worum == "" || strings.Contains(textFeld(ev, "reason", "why"), "given up") {
		return false
	}
	name := c.erz.nameDesSpielers()
	aufgabe := c.t("Die Figur ist enttäuscht, dass die Zeit abgelaufen ist, und nimmt es %s nicht übel.", name)
	stand := c.t("%s hatte versprochen, %s. Daraus wurde nichts.", name, worum)
	if textFeld(ev, "event") == "mission_completed" {
		r.tat = worum
		stand = c.t("%s hatte versprochen, %s. Das ist jetzt geschafft.", name, worum)
		aufgabe = c.t(dankLaunen[r.dank%len(dankLaunen)], name)
		r.dank++
	}
	m := argumentAlsMap(c.kurzeAnfrage(ctx, "auftragsende", c.systemPromptFigur(), c.t("Figur: %s.", f.kurz(130))+"\n"+stand+"\n"+
		c.t("Aufgabe: %s Kein neuer Auftrag, keine Bezahlung. Höchstens zwei kurze Sätze.", aufgabe), redeForm, 120))
	rede := figurenSatz(textFeld(m, "rede"))
	if rede == "" || reHonorar.MatchString(rede) || reHilfeVersprochen.MatchString(rede) || f.hatGesagt(rede) {
		return false
	}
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
