package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"galaxyspar/internal/mcp"
)

// Das kleine Modell erfindet seine Auftraege selbst, wie ein grosses. An der
// langen Anleitung des Spiels scheiterte es nicht aus Mangel an Ideen: Es
// verschachtelte die Befehle falsch und verwechselte Figur und Spieler. Hier
// bekommt es vier Bausteine und eine Liste der Orte und Gegner, die es im
// Spielstand gerade gibt. Andere kann es gar nicht nennen, Wingvox uebersetzt.

const (
	entwurfSchritte = 2 // mit 4 schickte ein Auftrag Dan in vier Sektoren
	entwurfOrte     = 5 // so viele Sektoren zur Wahl, mit ihren Stationen
)

type baustein struct {
	Tun    string `json:"tun"`
	Wo     string `json:"wo"`
	Gegner string `json:"gegner"`
	Anzahl int    `json:"anzahl"`
}

type entwurf struct {
	Geheim   string     `json:"geheim"`
	Anlass   string     `json:"anlass"`
	Titel    string     `json:"titel"`
	Schritte []baustein `json:"schritte"`
	Wozu     string     `json:"wozu"`
	Ende     bool       `json:"ende"`
}

type hafen struct {
	id   float64
	name string
	in   sektor
}

// reVage: Damit ist nichts erzaehlt. Beim ersten Versuch soll es genauer werden.
var reVage = regexp.MustCompile(`(?i)aktivität|\bdaten\b|stabilität|\blage\b|activity|\bdata\b|stability`)

// reAnzahl: „Brut-Schwarm (2)“ steht so in den Nachrichten, spricht aber niemand.
var reAnzahl = regexp.MustCompile(`\s*\(\d+\)`)

// So etwas kann der Spieler dort nicht finden, Wingvox stellt es nicht hin.
var reNichtDa = regexp.MustCompile(`(?i)\b(?:wracks?|frachter\w*|konvois?|schätze?|container|sendung\w*|lieferung\w*|pakete?|kisten?|artefakt\w*|geiseln?|gefangene\w*|überlebende\w*|signal\w*|anomalie\w*|notruf\w*|bergen|sammel\w*|abhol\w*|wreck\w*|freighters?|convoy|treasure|hostages?|survivors?|distress)\b`)

// entwerfe laesst das Modell den naechsten Auftrag erfinden. nil: Zweimal kam
// nichts, das man fliegen kann.
func (c *Controller) entwerfe(ctx context.Context, tools []mcp.Tool, f *figur, u umschau, weiter bool) *auftragsplan {
	r := &c.erz.regie
	// Wo der Spieler gerade ist, steht nicht zur Wahl: Der Auftrag haette kein Ziel.
	hier := func(s sektor) bool { h := c.erz.missionen.hier; return h != nil && *h == s.id }
	var orte []sektor
	if weiter {
		s, da := u.sektor(r.faden.ort.id)
		if !da {
			return nil // der Spieler ist weit weggeflogen
		}
		if !hier(s) {
			orte = append(orte, s)
		}
	}
	// Nach jedem Neustart stuende sonst wieder derselbe naechste Sektor vorn.
	gegend := slices.Clone(u.gegend)
	if n := min(len(gegend), entwurfOrte); n > 1 {
		d := r.laune(r.runde, n)
		gegend = append(append(slices.Clone(gegend[d:n]), gegend[:d]...), gegend[n:]...)
	}
	for _, s := range gegend {
		if len(orte) < entwurfOrte && !hier(s) && !slices.Contains(orte, s) && (weiter || !slices.Contains(r.ziele, s.name)) {
			orte = append(orte, s)
		}
	}
	var halte []hafen
	for _, s := range orte {
		for _, h := range c.haefen(ctx, tools, s) {
			halte = append(halte, h)
			if n := len(halte); n > 1 && halte[n-2].in.id == s.id {
				break // zwei je Sektor genuegen
			}
		}
	}
	if len(orte) == 0 {
		return nil
	}
	ortsnamen, liste := []string{}, ""
	for _, s := range orte {
		ortsnamen = append(ortsnamen, s.name)
		liste += s.name
		for _, h := range halte {
			if h.in.id == s.id {
				ortsnamen = append(ortsnamen, h.name)
				liste += ", " + c.t("Station %s", h.name)
			}
		}
		liste += "\n"
	}
	// Ein Teil der Feinde genuegt, der aus der laufenden Geschichte zuerst.
	feinde := slices.Clone(u.feinde)
	slices.SortStableFunc(feinde, func(a, b fraktion) int { return c.naehe(u, b) - c.naehe(u, a) })
	gegner, namen := []fraktion{}, []string{"keiner"}
	for _, m := range feinde {
		if len(gegner) < 4 && !slices.Contains(namen, m.name) && c.jaeger(ctx, tools, m.id) != "" {
			gegner, namen = append(gegner, m), append(namen, m.name)
		}
	}
	tun := []string{"erkunden"}
	if len(halte) > 0 {
		tun = append(tun, "andocken")
	}
	if len(gegner) > 0 {
		tun = append(tun, "vertreiben")
	}
	// Ein kleines Modell nimmt sonst jedes Mal „sieh dich dort um“: Was zuletzt dran
	// war, steht nicht noch einmal zur Wahl, und zum Auftakt geht es meist gleich los.
	zuletzt := map[string]string{"erkundung": "erkunden", "bote": "andocken", "jagd": "vertreiben"}[r.letzte]
	if zuletzt == "" && r.laune(1, 3) > 0 {
		zuletzt = "erkunden"
	}
	wahl := slices.DeleteFunc(slices.Clone(tun), func(t string) bool { return t == zuletzt })
	// Dan am 2.1.2027: „der Storyteller schickt mich einfach hin und her“. Gibt es
	// Gegner, gehoert ein Kampf dazu. Ruhig darf es nur gleich nach einem Kampf sein,
	// und dann mit einer Station statt zwanzig Sekunden Warten.
	kampf := len(gegner) > 0 && !r.gekaempft
	switch {
	case kampf:
		wahl = tun
	case len(halte) > 0:
		wahl = slices.DeleteFunc(wahl, func(t string) bool { return t == "erkunden" && len(wahl) > 1 })
	}
	if len(wahl) == 0 {
		wahl = tun
	}
	vorn, vornPflicht := "", ""
	if !weiter { // erst wissen, worauf es hinauslaeuft, dann erzaehlen
		vorn, vornPflicht = `"geheim":{"type":"string"},`, `"geheim",`
	}
	// Die Reihenfolge zaehlt: Das Modell schreibt die Felder, wie sie hier stehen.
	form := func(wahl []string) json.RawMessage {
		return json.RawMessage(fmt.Sprintf(`{"type":"object","properties":{%s"anlass":{"type":"string"},"schritte":{"type":"array","minItems":1,"maxItems":%d,"items":{"type":"object","properties":{"tun":{"type":"string","enum":%s},"wo":{"type":"string","enum":%s},"gegner":{"type":"string","enum":%s},"anzahl":{"type":"integer","minimum":0,"maximum":3}},"required":["tun","wo","gegner","anzahl"]}},"wozu":{"type":"string"},"titel":{"type":"string"},"ende":{"type":"boolean"}},"required":[%s"anlass","schritte","wozu","titel","ende"]}`,
			vorn, entwurfSchritte, alsJSON(wahl), alsJSON(ortsnamen), alsJSON(namen), vornPflicht))
	}

	spieler := c.erz.nameDesSpielers()
	frage := c.t("Figur: %s.", f.kurz(130)) + "\n" + c.t("Sektoren und Stationen:") + "\n" + liste
	if len(gegner) > 0 {
		frage += c.t("Gegner: %s.", strings.Join(namen[1:], ", ")) + "\n"
	}
	var neues []string
	for _, n := range u.neues {
		if _, da := c.ortDerNachricht(n, orte); da && len(neues) < 3 && !slices.Contains(r.benutzt, n) && !slices.Contains(r.benutzt, reAnzahl.ReplaceAllString(n, "")) && !reNichtJagen.MatchString(n) {
			neues = append(neues, reAnzahl.ReplaceAllString(n, ""))
		}
	}
	if len(neues) > 0 {
		frage += c.t("Nachrichten aus der Gegend: %s", strings.Join(neues, " ")) + "\n"
	}
	if weiter {
		if r.faden.geheim != "" {
			frage += c.t("geheim, das weiß nur der Erzähler: %s", r.faden.geheim) + "\n"
		}
		for i, t := range r.faden.bisher {
			if i < len(r.faden.anlaesse) {
				frage += c.t("Die Figur erzählte: %s", r.faden.anlaesse[i]) + "\n"
			}
			frage += c.t("Bisher: %s hat geholfen, %s.", spieler, t) + "\n"
		}
		frage += c.t("Erfinde, wie diese Geschichte weitergeht. Der neue Anlass bringt ein Stück vom Geheimnis ans Licht. ende ist true, wenn sie mit diesem Auftrag zu Ende geht.")
		if r.faden.geschafft >= fadenHoechstens-1 {
			frage += " " + c.t("Jetzt muss sie enden.")
		}
	} else {
		frage += c.t("Erfinde den Anfang einer neuen Geschichte. ende ist false.")
		if len(r.benutzt) > 0 {
			frage += " " + c.t("Nicht schon wieder: %s", r.benutzt[len(r.benutzt)-1])
		}
	}
	if kampf {
		frage += " " + c.t("Mindestens ein Schritt ist vertreiben, sonst erlebt der Spieler nichts. Davor oder danach kann er eine Station besuchen.")
	} else if r.letzte == "" && len(tun) > 1 { // sonst beginnt ein kleines Modell immer mit „sieh dich um“
		auftakt := tun[1:][r.laune(0, len(tun)-1)]
		for _, n := range neues {
			if slices.ContainsFunc(gegner, func(m fraktion) bool { return nenntMacht(n, m) }) {
				auftakt = "vertreiben"
			}
		}
		frage += " " + c.t("Wenn es zum Anlass passt, geht es gleich mit %s los.", auftakt)
	}
	if art := map[string]string{"erkundung": "erkunden", "bote": "andocken", "jagd": "vertreiben"}[r.letzte]; art != "" && len(tun) > 1 && !kampf {
		frage += " " + c.t("Der letzte Auftrag war %s, jetzt ist etwas anderes dran, zum Beispiel %s.", art, strings.Join(wahl, c.t(" oder ")))
	}
	tatsachen := liste + " " + strings.Join(namen, " ") + " " + strings.Join(neues, " ") + " " + strings.Join(r.bisher(), " ")
	hinweis := ""
	for versuch := range 2 {
		var e entwurf
		beginn := time.Now()
		problem := c.t("Das war unvollständig.")
		if versuch > 0 && kampf {
			wahl = []string{"vertreiben"}
		}
		if json.Unmarshal([]byte(c.kurzeAnfrage(ctx, "auftragsidee", c.regieAnweisung(spieler), frage+hinweis, form(wahl), 400)), &e) == nil {
			var p *auftragsplan
			if p, problem = c.baue(ctx, tools, f, e, orte, halte, gegner, tatsachen); problem == "" && versuch == 0 && reVage.MatchString(e.Anlass) {
				problem = c.t("Der Anlass ist zu vage. Sag, wer was getan hat.")
			}
			if problem == "" && versuch == 0 && f.name != "" && strings.Contains(p.anlass, f.name) {
				problem = c.t("%s spricht selbst. Schreib den Anlass in der Ich-Form, ohne diesen Namen.", f.name)
			}
			if problem == "" && versuch == 0 && weiter && r.wiederholt(p.anlass, tatsachen) {
				problem = c.t("Das hat die Figur schon erzählt. Schreib, was seitdem Neues geschehen ist.")
			}
			if problem == "" && versuch == 0 && !weiter && r.schonErzaehlt(p.anlass, tatsachen) {
				problem = c.t("Dasselbe ist schon beim letzten Auftrag geschehen. Denk dir einen ganz anderen Anlass aus.")
			}
			if problem == "" && kampf && p.feind.id == "" {
				problem = c.t("Da gibt es nichts zu tun außer fliegen. Ein Schritt muss vertreiben sein.")
			}
			c.notiere("storyteller", map[string]any{"was": "entwurf", "versuch": versuch + 1, "entwurf": e, "verworfen": problem, "ms": time.Since(beginn).Milliseconds()})
			if problem == "" {
				p.geheim = c.pruefeGeheim(e.Geheim, tatsachen)
				for _, n := range neues {
					if strings.Contains(n, p.ziel.name) {
						p.quelle = append(p.quelle, n)
					}
				}
				p.schluss = weiter && (e.Ende && r.faden.geschafft >= 2 || r.faden.geschafft >= fadenHoechstens-1)
				return p
			}
		}
		c.protokoll("info", kurzText(problem, 200))
		hinweis = "\n" + c.t("Verbessere: %s", problem)
	}
	return nil
}

// pruefeGeheim nimmt das Geheimnis der Geschichte nur, wenn sie es einloesen kann.
func (c *Controller) pruefeGeheim(g, tatsachen string) string {
	g = strings.TrimSpace(g)
	if n := len([]rune(g)); n < 15 || n > 260 || reHonorar.MatchString(g) || reNichtDa.MatchString(g) || c.fremderOrt(g, tatsachen) != "" {
		return ""
	}
	return g
}

func alsJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// naehe: je hoeher, desto eher passt ein Gegner in die Geschichte.
func (c *Controller) naehe(u umschau, m fraktion) int {
	n := 0
	if g := c.erz.regie.faden; g != nil && g.feind.id == m.id {
		n += 4
	}
	if slices.ContainsFunc(u.neues, func(z string) bool { return nenntMacht(z, m) }) {
		n += 2
	}
	if strings.Contains(strings.ToLower(m.art), "pirat") {
		n++
	}
	return n
}

func (c *Controller) regieAnweisung(spieler string) string {
	arten := []string{
		"- erkunden: in einen Sektor fliegen und sich umsehen\n",
		"- andocken: eine Station besuchen, zum Beispiel um eine Nachricht, eine Warnung oder einen Bericht zu bringen\n",
		"- vertreiben: ein bis drei feindliche Jäger in einem Sektor bekämpfen, mit gegner und anzahl. Bei den anderen Schritten ist gegner „keiner“ und anzahl 0.\n",
	}
	// Kleine Modelle arbeiten eine Liste gern von oben ab. Darum wandert der Anfang.
	d := c.erz.regie.laune(c.erz.regie.runde, len(arten))
	arten = append(arten[d:], arten[:d]...)
	sprache := c.spielerSprache()
	if strings.HasPrefix(strings.ToLower(sprache), "german") {
		sprache = "Deutsch"
	}
	return "Du bist der Erzähler eines Weltraumspiels und erfindest Aufträge für den Piloten " + spieler + ". Die Figur gibt " + spieler + " den Auftrag.\n" +
		"geheim: nur am Anfang, ein Satz, was wirklich dahintersteckt: welcher der genannten Gegner oder welche Person welchen Plan verfolgt. Die Figur weiß das noch nicht.\n" +
		"anlass: ein bis zwei kurze Sätze, was gerade geschehen ist und warum es wichtig ist, aus dem Mund der Figur: „ich“ oder „wir“, nie ihr eigener Name. Sag genau, wer was getan hat, statt von Aktivität, Daten oder Lage zu reden. Es soll neugierig machen und zu den Schritten passen.\n" +
		"schritte, in der Reihenfolge, in der " + spieler + " sie fliegt. Oft genügt einer, selten sind es mehr als zwei, und jeder muss zum Anlass passen. Nicht jeder Auftrag ist ein Kampf.\n" +
		strings.Join(arten, "") +
		"wozu: ein kurzer Satz, der mit „Damit“ beginnt und sagt, was sich ändert, sobald " + spieler + " genau diese Schritte geflogen ist, zum Beispiel wer dann gewarnt oder wieder sicher ist. Es ist noch nicht geschehen.\n" +
		"titel: zwei bis vier Wörter, die sagen, worum es geht. Nur Ortsnamen sind kein Titel.\n" +
		"Der Anlass nennt den Ort, an den es geht, und was dort los ist. Er baut auf dem auf, was unter Nachrichten oder Bisher steht.\n" +
		"Anlass und wozu handeln nur von den genannten Gegnern, Sektoren, Stationen und Nachrichten, auch wenn die Figur beruflich mit anderem zu tun hat. Mehr gibt es nicht: keine Wracks, Frachter, Kisten, Ladungen, Notrufe oder verschwundenen Leute, denn die findet der Spieler dort nicht. Keine Bezahlung.\n" +
		"Nichts Sexuelles, keine echten Personen, keine Hetze. Sprache: " + sprache + ".\n"
}

// zusammen macht aus zwei gleichen Kaempfen hintereinander einen groesseren.
func zusammen(schritte []baustein) []baustein {
	var out []baustein
	for _, s := range schritte {
		if n := len(out); n > 0 && s.Tun == "vertreiben" && out[n-1].Tun == s.Tun && out[n-1].Wo == s.Wo && out[n-1].Gegner == s.Gegner {
			out[n-1].Anzahl = min(max(out[n-1].Anzahl, 1)+max(s.Anzahl, 1), 3)
			continue
		}
		out = append(out, s)
	}
	return out
}

// baue uebersetzt den Entwurf in Schritte des Spiels, oder sagt, was nicht geht.
func (c *Controller) baue(ctx context.Context, tools []mcp.Tool, f *figur, e entwurf, orte []sektor, haefen []hafen, gegner []fraktion, tatsachen string) (*auftragsplan, string) {
	for _, s := range e.Schritte { // „Kaleralan“ statt „Karialan“
		for _, feld := range []*string{&e.Anlass, &e.Wozu, &e.Titel, &e.Geheim} {
			*feld = c.ortRichtig(*feld, s.Wo, tatsachen)
		}
	}
	anlass := strings.Trim(reAnzahl.ReplaceAllString(e.Anlass, ""), " \t\n„“”\"")
	e.Schritte = zusammen(e.Schritte)
	// Ein Satz zu viel faellt weg, das erspart eine zweite Anfrage.
	if k := ganzeSaetze(anlass, 260); reSatzende.MatchString(k) && len([]rune(k)) >= 60 {
		anlass = k
	}
	switch n := len([]rune(anlass)); {
	case n < 20:
		return nil, c.t("Der Anlass fehlt.")
	case n > 260:
		return nil, c.t("Der Anlass ist zu lang, höchstens zwei kurze Sätze.")
	case reHonorar.MatchString(anlass):
		return nil, c.t("Sprich nicht über Bezahlung.")
	}
	if w := reNichtDa.FindString(anlass); w != "" && !strings.Contains(strings.ToLower(tatsachen), strings.ToLower(w)) {
		return nil, c.t("„%s“ kommt im Spiel dort nicht vor.", w)
	}
	if o := c.fremderOrt(anlass, tatsachen); o != "" {
		return nil, c.t("%s hat damit nichts zu tun.", o)
	}
	for _, z := range reZahlwort.FindAllString(anlass, -1) {
		if !slices.Contains(reZahlwort.FindAllString(tatsachen, -1), z) {
			return nil, c.t("Erfinde keine Zahlen.")
		}
	}
	p := &auftragsplan{anlass: anlass, lohn: 3000}
	var taten []string
	zuletzt, hier := -1.0, -1.0 // wohin der letzte Schritt fuehrte, wo der Spieler jetzt ist
	if h := c.erz.missionen.hier; h != nil {
		hier = *h
		zuletzt = hier
	}
	vorher := baustein{}
	etwas := false // ein Schritt, fuer den man wirklich etwas tun muss
	for i, s := range e.Schritte {
		if i >= entwurfSchritte || s.Tun == vorher.Tun && s.Wo == vorher.Wo && s.Gegner == vorher.Gegner && s.Tun != "vertreiben" {
			continue
		}
		vorher = s
		var ort sektor
		var h *hafen
		if j := slices.IndexFunc(haefen, func(h hafen) bool { return h.name == s.Wo }); j >= 0 {
			h, ort = &haefen[j], haefen[j].in
		} else if j := slices.IndexFunc(orte, func(o sektor) bool { return o.name == s.Wo }); j >= 0 {
			ort = orte[j]
		} else {
			return nil, c.t("Den Ort „%s“ gibt es nicht.", s.Wo)
		}
		hin := map[string]any{"goto": map[string]any{"sector": ort.id}, "text": c.t("Flieg nach %s", ort.name)}
		if ort.id != zuletzt {
			p.schritte = append(p.schritte, hin)
			p.lohn += 2000 + 1000*float64(ort.spruen)
		}
		if p.ziel.name == "" || p.ziel.id == hier {
			p.ziel = ort
		}
		switch s.Tun {
		case "andocken":
			if h == nil { // das Modell nannte nur den Sektor
				if j := slices.IndexFunc(haefen, func(h hafen) bool { return h.in.id == ort.id }); j >= 0 {
					h = &haefen[j]
				} else {
					return nil, c.t("Im Sektor %s gibt es keine Station zum Andocken.", ort.name)
				}
			}
			if h.id == c.erz.missionen.dock && len(taten) == 0 {
				continue // dort ist der Spieler schon
			}
			p.schritte = append(p.schritte, map[string]any{"dock": h.id, "text": c.t("Dock an der Station %s an", h.name)})
			p.station, p.art, etwas = h.name, "bote", true
			taten = append(taten, c.t("an der Station %s anzudocken", h.name))
		case "vertreiben":
			j := slices.IndexFunc(gegner, func(m fraktion) bool { return m.name == s.Gegner })
			if j < 0 {
				return nil, c.t("Bei vertreiben fehlt der Gegner.")
			}
			zahl := min(max(s.Anzahl, 1), 3)
			p.schritte = append(p.schritte, map[string]any{"destroy": map[string]any{"faction": gegner[j].id, "class": c.jaeger(ctx, tools, gegner[j].id), "count": float64(zahl), "sector": ort.id}, "text": c.t("Gegner: Jäger von %s", gegner[j].name)})
			p.feind, p.art, etwas = gegner[j], "jagd", true
			p.lohn += 7000 * float64(zahl)
			taten = append(taten, c.t([]string{"im Sektor %s einen Jäger von %s zu vertreiben", "im Sektor %s zwei Jäger von %s zu vertreiben", "im Sektor %s drei Jäger von %s zu vertreiben"}[zahl-1], ort.name, gegner[j].name))
		default:
			if len(p.schritte) == 0 {
				continue // dort ist der Spieler schon, das waere kein Ziel
			}
			p.schritte = append(p.schritte, map[string]any{"wait": float64(erkundungsDauer), "text": c.t("Sieh dich in %s um", ort.name)})
			p.art = "erkundung"
			etwas = etwas || ort.id != hier
			if !slices.ContainsFunc(e.Schritte, func(b baustein) bool { // der Kampf oder die Station dort sagt schon genug
				return b.Tun != s.Tun && (b.Wo == ort.name || slices.ContainsFunc(haefen, func(h hafen) bool { return h.name == b.Wo && h.in.id == ort.id }))
			}) {
				taten = append(taten, c.t("sich im Sektor %s umzusehen", ort.name))
			}
		}
		zuletzt = ort.id
	}
	if !etwas {
		return nil, c.t("Der Auftrag führt nirgends hin. Nimm einen anderen Sektor.")
	}
	// Anlass hier, Aufgabe dort: Das versteht kein Spieler.
	if nennt := func(o sektor) bool { return strings.Contains(strings.ToLower(anlass), strings.ToLower(o.name)) }; !nennt(p.ziel) && (p.station == "" || !strings.Contains(strings.ToLower(anlass), strings.ToLower(p.station))) && slices.ContainsFunc(orte, nennt) {
		return nil, c.t("Der Anlass spielt woanders, der Auftrag führt nach %s. Erzähle, was in %s geschehen ist.", p.ziel.name, p.ziel.name)
	}
	// „Rhakhar stoert den Funk“, und dann schiesst man auf die Rift Brood.
	if p.feind.id != "" && !nenntMacht(anlass, p.feind) {
		for _, m := range gegner {
			if m.id != p.feind.id && nenntMacht(anlass, m) {
				return nil, c.t("Im Anlass geht es um %s, gekämpft wird aber gegen %s. Nimm denselben Gegner.", m.name, p.feind.name)
			}
		}
	}
	if w := strings.TrimSpace(e.Wozu); len([]rune(w)) >= 10 && len([]rune(w)) <= 200 && !reHonorar.MatchString(w) && !reNichtDa.MatchString(w) && !reZahlwort.MatchString(w) && c.fremderOrt(w, tatsachen) == "" {
		p.wozu = w
	}
	p.tun = strings.Join(taten, c.t(" und dann "))
	if len(taten) > 0 {
		p.bitte = taten[0]
	}
	if p.station == "" {
		p.schritte = append(p.schritte, c.zurueck(f)...)
	}
	p.titel = c.pruefeTitel(e.Titel, p, tatsachen)
	if nurOrte(p.titel, orte, haefen) {
		p.titel = c.t("Einsatz in %s", p.ziel.name)
	}
	return p, ""
}

var reNamenswort = regexp.MustCompile(`\p{Lu}\p{Ll}{6,}`)

// ortRichtig berichtigt einen verschriebenen Ortsnamen. Kleine Modelle schreiben
// erfundene Woerter manchmal nicht sauber ab.
func (c *Controller) ortRichtig(text, ort, tatsachen string) string {
	if strings.ContainsAny(ort, " -") || len([]rune(ort)) < 7 {
		return text
	}
	return reNamenswort.ReplaceAllStringFunc(text, func(w string) string {
		if strings.HasPrefix(w, ort) || w[0] != ort[0] || strings.Contains(tatsachen, w) || c.erz.missionen.orte[strings.ToLower(w)] != nil || abstand(w, ort) > 3 {
			return w
		}
		return ort
	})
}

// nurOrte: „Pyrenos Ostukar“ sagt nicht, worum es geht.
func nurOrte(titel string, orte []sektor, haefen []hafen) bool {
	rest := strings.ToLower(titel)
	for _, h := range haefen {
		rest = strings.ReplaceAll(rest, strings.ToLower(h.name), "")
	}
	for _, o := range orte {
		rest = strings.ReplaceAll(rest, strings.ToLower(o.name), "")
	}
	return strings.Trim(rest, " -,–&") == ""
}

var reTeil = regexp.MustCompile(`(?i)[\s,:–-]*\b(?:teil|part)\s*\d+$`)

// pruefeTitel nimmt den Titel des Modells, wenn er einer ist.
func (c *Controller) pruefeTitel(t string, p *auftragsplan, tatsachen string) string {
	t = strings.Trim(reTeil.ReplaceAllString(strings.TrimSpace(t), ""), " .„“\"")
	if n := len(strings.Fields(t)); n >= 2 && n <= 6 && len([]rune(t)) <= 48 && !strings.ContainsAny(t, "{}[]:") && !reHonorar.MatchString(t) && !reNichtDa.MatchString(t) && !reZahlwort.MatchString(t) && c.fremderOrt(t, tatsachen) == "" {
		return t
	}
	return c.t("Einsatz in %s", p.ziel.name)
}

// haefen nennt, wo man in einem Sektor andocken darf.
func (c *Controller) haefen(ctx context.Context, tools []mcp.Tool, s sektor) []hafen {
	doc := c.sieh(ctx, tools, map[string]any{"what": "sector", "id": fmt.Sprint(s.id)})
	innen, _ := doc["sector"].(map[string]any)
	var out []hafen
	for _, el := range alsListe(innen["stations"]) {
		m, _ := el.(map[string]any)
		id, ok := zahl(m["id"])
		name := textFeld(m, "name")
		if ok && name != "" && textFeld(m, "stance") != "hostile" {
			c.erz.missionen.merkeOrt("station", name, id)
			out = append(out, hafen{id, name, s})
		}
	}
	return out
}
