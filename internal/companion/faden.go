package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"galaxyspar/internal/mcp"
)

// Eine kleine Geschichte aus mehreren Auftraegen. Wingvox stellt zusammen, was im
// Spiel gerade moeglich ist, das Modell entscheidet, wie es weitergeht und wann
// Schluss ist (Dan, 1.1.2027: nichts fest vorgeben). Gegner, Gegend und Figur
// bleiben dieselben, sonst waere es keine Geschichte.

const fadenHoechstens = 5

type faden struct {
	geschafft int
	art       string // jagd, bote, erkundung: wie es zuletzt weiterging
	schluss   bool   // der laufende Auftrag ist der letzte
	geber     string
	ort       sektor
	feind     fraktion // leer: eine friedliche Geschichte
	station   string   // wohin zuletzt eine Nachricht ging
	geheim    string   // was wirklich dahintersteckt, vom Modell erfunden, erfaehrt der Spieler erst nach und nach
	anlaesse  []string // was die Figur zu den letzten Auftraegen erzaehlt hat
	bisher    []string // was der Spieler geschafft hat, als Nebensatz mit „zu“
}

// umschau ist die Gegend, wie das Spiel sie gerade meldet.
type umschau struct {
	gegend []sektor // alles bis drei Spruenge, auch wo der Spieler ist
	feinde []fraktion
	neues  []string
	alle   []fraktion
}

func (u umschau) sektor(id float64) (sektor, bool) {
	i := slices.IndexFunc(u.gegend, func(s sektor) bool { return s.id == id })
	if i < 0 {
		return sektor{}, false
	}
	return u.gegend[i], true
}

// piraten sind der Gegner, wenn die Nachrichten keinen nennen.
func (u umschau) piraten() []fraktion {
	var out []fraktion
	for _, f := range u.feinde {
		if strings.Contains(strings.ToLower(f.art), "pirat") {
			out = append(out, f)
		}
	}
	return out
}

// fortsetzungen nennt, wie die Geschichte weitergehen kann. Keine: Sie ist hier zu
// Ende, zum Beispiel weil der Spieler weit weggeflogen ist.
func (c *Controller) fortsetzungen(ctx context.Context, tools []mcp.Tool, f *figur, u umschau) []*auftragsplan {
	g := c.erz.regie.faden
	ort, da := u.sektor(g.ort.id)
	if !da {
		return nil
	}
	var andere []sektor
	for _, s := range u.gegend {
		if s.id != ort.id && s.spruen > 0 {
			andere = append(andere, s)
		}
	}
	if g.feind.id == "" { // aus einer friedlichen Geschichte kann noch eine andere werden
		if p := u.piraten(); len(p) > 0 {
			g.feind = p[c.erz.regie.runde%len(p)]
		}
	}
	feind := g.feind
	var out []*auftragsplan
	dazu := func(p *auftragsplan) bool {
		if p == nil || slices.Contains(g.bisher, p.tun) {
			return false
		}
		out = append(out, p)
		return true
	}
	var bote *auftragsplan // zur naechsten Station, die es gibt
	for _, s := range andere {
		if bote = c.botengang(ctx, tools, s); bote != nil {
			break
		}
	}
	if g.geschafft >= 2 {
		if feind.id != "" {
			if p := c.jagd(ctx, tools, f, ort, feind, c.t("Von %s sind noch Jäger übrig. Sie sammeln sich ein letztes Mal im Sektor %s.", feind.name, ort.name), 2); p != nil {
				p.zweiteWelle()
				p.titel, p.tun, p.lohn, p.schluss = c.t("Entscheidung in %s", ort.name), c.t("im Sektor %s die letzten Jäger von %s zu vertreiben", ort.name, feind.name), p.lohn+10000, true
				dazu(p)
			}
		}
		if bote != nil {
			p := *bote
			p.anlass = c.t("Im Sektor %s ist wieder alles ruhig, und die Station %s im Sektor %s soll es als Erste erfahren.", ort.name, p.station, p.ziel.name)
			p.titel, p.schluss = c.t("Gute Nachricht für %s", p.station), true
			dazu(&p)
		}
		if g.geschafft >= fadenHoechstens-1 {
			return out
		}
	}
	if feind.id != "" && len(andere) > 0 {
		entkommen := c.t("Die Jäger von %s sind aus %s vertrieben, aber einer ist in den Sektor %s entkommen.", feind.name, ort.name, andere[0].name)
		switch {
		case g.art != "jagd":
			dazu(c.jagd(ctx, tools, f, ort, feind, c.t("Im Sektor %s sind Spuren von %s aufgetaucht. Zwei ihrer Jäger sind noch dort.", ort.name, feind.name), 2))
		case bote != nil:
			p := *bote
			p.titel = c.t("Warnung an %s", p.station)
			p.anlass = c.t("Die Jäger von %s sind aus %s vertrieben, aber einer ist in den Sektor %s entkommen. Die Station %s dort weiß noch nichts davon.", feind.name, ort.name, p.ziel.name, p.station)
			if j := c.jagd(ctx, tools, f, p.ziel, feind, p.anlass, 1); j != nil { // erst der Jaeger, dann andocken
				p.schritte = slices.Insert(slices.Clone(p.schritte), 1, j.schritte[1])
				p.tun, p.lohn = c.t("im Sektor %s den Jäger von %s zu vertreiben und dann die Station %s zu warnen", p.ziel.name, feind.name, p.station), p.lohn+8000
				dazu(&p)
			}
		default: // keine Station in der Naehe: nur hinterher
			dazu(c.jagd(ctx, tools, f, andere[0], feind, entkommen, 1))
		}
	}
	if len(andere) > 1 && g.art != "erkundung" {
		a, b := andere[0], andere[1]
		anlass := c.t("Ob in den Sektoren %s und %s auch etwas geschehen ist, weiß noch niemand.", a.name, b.name)
		if g.art == "bote" && g.station != "" {
			anlass = c.t("Die Station %s hat geantwortet: Jemand soll in den Sektoren %s und %s nach dem Rechten sehen.", g.station, a.name, b.name)
		}
		dazu(c.patrouille(f, a, b, anlass))
	}
	if bote != nil && g.art != "bote" {
		p := *bote
		p.anlass = c.t("Der Bericht über den Sektor %s ist fertig, und die Station %s im Sektor %s wartet darauf.", ort.name, p.station, p.ziel.name)
		p.titel = c.t("Bericht für %s", p.station)
		dazu(&p)
	}
	return out
}

// waehle laesst das Modell entscheiden. Faellt ihm nichts ein, gilt der erste Plan.
func (c *Controller) waehle(ctx context.Context, f *figur, plaene []*auftragsplan, weiter bool) *auftragsplan {
	if len(plaene) == 0 {
		return nil
	}
	if len(plaene) == 1 {
		return plaene[0]
	}
	r, n := &c.erz.regie, len(plaene)
	text := c.t("Figur: %s.", f.kurz(130)) + "\n"
	if weiter {
		for _, t := range r.faden.bisher {
			text += c.t("Bisher: %s hat geholfen, %s.", c.erz.nameDesSpielers(), t) + "\n"
		}
	}
	for i := range plaene { // gedreht, sonst nimmt ein kleines Modell immer die erste Zeile
		p := plaene[(i+r.runde)%n]
		ende := ""
		if p.schluss {
			ende = " " + c.t("Damit endet die Geschichte.")
		}
		text += fmt.Sprintf("%d. %s %s%s\n", i+1, p.anlass, c.t("Auftrag: %s.", p.tun), ende)
	}
	system := c.t("Du führst Regie in einem Weltraumabenteuer. Wähle, was als Nächstes geschieht: Es soll zur Figur und zum Bisherigen passen, spannend sein und nicht dasselbe wiederholen.")
	form := json.RawMessage(fmt.Sprintf(`{"type":"object","properties":{"warum":{"type":"string"},"nummer":{"type":"integer","minimum":1,"maximum":%d}},"required":["warum","nummer"]}`, n))
	var wahl struct{ Nummer int }
	if json.Unmarshal([]byte(c.kurzeAnfrage(ctx, "auftragswahl", system, text+c.t("warum: höchstens zehn Wörter."), form, 90)), &wahl) != nil || wahl.Nummer < 1 || wahl.Nummer > n {
		return plaene[0]
	}
	return plaene[(wahl.Nummer-1+r.runde)%n]
}

// patrouille fuehrt durch zwei Sektoren.
func (c *Controller) patrouille(f *figur, a, b sektor, anlass string) *auftragsplan {
	p := c.erkundung(f, a, anlass)
	p.titel, p.art = c.t("Patrouille durch %s und %s", a.name, b.name), "erkundung"
	p.tun, p.lohn = c.t("die Sektoren %s und %s abzufliegen und sich dort kurz umzusehen", a.name, b.name), p.lohn+3000
	p.schritte = slices.Insert(p.schritte, 2, c.umsehen(b)...)
	return p
}

// zweiteWelle: Kaum sind die ersten weg, kommt noch einer.
func (p *auftragsplan) zweiteWelle() {
	for i, el := range p.schritte {
		s, _ := el.(map[string]any)
		if d, _ := s["destroy"].(map[string]any); d != nil {
			noch := kopie(s)
			neu := kopie(d)
			neu["count"] = 1.0
			noch["destroy"] = neu
			p.schritte = slices.Insert(p.schritte, i+1, any(noch))
			return
		}
	}
}

// knuepfe merkt sich beim Anbieten, zu welcher Geschichte der Auftrag gehoert.
func (c *Controller) knuepfe(f *figur, p *auftragsplan, weiter bool) {
	r := &c.erz.regie
	r.imFaden = weiter || r.faden == nil
	if r.faden == nil {
		r.faden = &faden{geber: f.schluessel, ort: p.ziel, feind: p.feind, geheim: p.geheim}
	}
	if !r.imFaden {
		return // ein einzelner Auftrag von jemand anderem, die Geschichte wartet
	}
	r.faden.art, r.faden.schluss = p.art, p.schluss
	r.faden.anlaesse = append(r.faden.anlaesse, p.anlass)
	if p.station != "" {
		r.faden.station = p.station
	}
	if r.faden.geschafft == 0 || p.art == "erkundung" {
		r.faden.ort = p.ziel
	}
}

// ---------- Nicht immer dieselben Worte ----------

const merkeReden = 4

func (r *gefuehrteRegie) merkeRede(rede string) {
	r.reden = append(r.reden, rede)
	r.reden = r.reden[max(0, len(r.reden)-merkeReden):]
}

var reRedeWort = regexp.MustCompile(`[\p{L}\d]+`)

// abgenutzt nennt drei Woerter hintereinander, die schon in einem der letzten
// Funksprueche standen. Was zum Auftrag gehoert, darf sich wiederholen.
func (r *gefuehrteRegie) abgenutzt(rede, tatsachen string) string {
	dreier := func(s string) []string {
		w := reRedeWort.FindAllString(strings.ToLower(s), -1)
		var out []string
		for i := 0; i+2 < len(w); i++ {
			out = append(out, strings.Join(w[i:i+3], " "))
		}
		return out
	}
	erlaubt := dreier(tatsachen)
	for _, alt := range r.reden {
		da := dreier(alt)
		for _, d := range dreier(rede) {
			if slices.Contains(da, d) && !slices.Contains(erlaubt, d) {
				return d
			}
		}
	}
	return ""
}

// wiederholt: Die Fortsetzung erzaehlt fast nur, was die Figur schon gesagt hat.
func (r *gefuehrteRegie) wiederholt(anlass, tatsachen string) bool {
	worte := func(s string) (out []string) {
		for _, w := range reRedeWort.FindAllString(strings.ToLower(s), -1) {
			if len([]rune(w)) >= 5 && !strings.Contains(strings.ToLower(tatsachen), w) && !slices.Contains(out, w) {
				out = append(out, w)
			}
		}
		return out
	}
	neu := worte(anlass)
	for _, alt := range r.faden.anlaesse {
		gleich, da := 0, worte(alt)
		for _, w := range neu {
			if slices.Contains(da, w) {
				gleich++
			}
		}
		if gleich >= 3 && 3*gleich >= 2*len(neu) {
			return true
		}
	}
	return false
}

// schonErzaehlt: Derselbe Anlass, nur an einem anderen Ort, ist keine neue Geschichte.
func (r *gefuehrteRegie) schonErzaehlt(anlass, tatsachen string) bool {
	bekannt := strings.ToLower(tatsachen)
	kern := func(s string) (out []string) {
		for _, w := range reRedeWort.FindAllString(strings.ToLower(s), -1) {
			if len([]rune(w)) >= 6 && !strings.Contains(bekannt, w) && !slices.Contains(out, w) {
				out = append(out, w)
			}
		}
		return out
	}
	neu := kern(anlass)
	for _, alt := range r.benutzt[max(0, len(r.benutzt)-6):] {
		gleich := 0
		for _, w := range kern(alt) {
			if slices.Contains(neu, w) {
				gleich++
			}
		}
		if gleich >= 3 && 2*gleich >= len(neu) {
			return true
		}
	}
	return false
}
