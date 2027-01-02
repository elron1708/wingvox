package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// Dan (01.01.2027): „Wingvox muss auch auf unbekannte Fragen oder Sätze die
// richtige Antwort finden“. Fuer jede Frage eine Regel zu schreiben geht nicht.
// Was keine eigene Auskunft hat, beantwortet das Modell darum aus allem, was das
// Spiel gerade hergibt, und aus dem Gespraech. Zaehlen und Vergleichen kann ein
// kleines Modell schlecht, das steht schon fertig im Lagebild.

type gegend struct {
	sektor, herr string
	stationen    []string
	feinde       []string
}

func (b *bordbuch) gegendMerken(liste []any) {
	var neu []gegend
	for _, v := range liste {
		m, _ := v.(map[string]any)
		s, _ := m["sector"].(map[string]any)
		if s == nil {
			continue
		}
		g := gegend{sektor: textFeld(s, "name"), herr: textFeld(s, "owner")}
		for _, x := range alsListe(m["stations"]) {
			if st, ok := x.(map[string]any); ok {
				g.stationen = append(g.stationen, textFeld(st, "name"))
			}
		}
		for _, x := range alsListe(m["ships"]) {
			if sch, ok := x.(map[string]any); ok && textFeld(sch, "stance") == "hostile" {
				g.feinde = append(g.feinde, textFeld(sch, "name"))
			}
		}
		neu = append(neu, g)
	}
	if neu != nil {
		b.gegend = neu
	}
}

// fuerLagebild: Ueberblick und fremde Schiffe haben ihre eigenen Wege.
func (c *Controller) fuerLagebild(thema string) bool {
	if zweiFragen(c.frage) != nil || reUeberblick.MatchString(c.frage) || reMarktfrage.MatchString(c.frage) && c.genannteWare(c.frage) != "" ||
		reFassung.MatchString(c.frage) || reNeuerung.MatchString(c.frage) || c.fremderBericht() != "" || c.derAndere() != nil {
		return false
	}
	if reUeberGespraech.MatchString(c.frage) || reWerVonEuch.MatchString(c.frage) {
		return true
	}
	switch c.themaZu(thema) {
	case "ships", "own", "money", "enemies", "other":
		return true
	}
	return false
}

// reWerVonEuch vergleicht alle Schiffe, auch wenn das Modell das eigene meint.
var reWerVonEuch = regexp.MustCompile(`(?i)^\W*(?:(?:bei|von|an|mit|in) )?(?:wer|wem|wen|welche[rsmn]?)\b.*\b(?:euch|uns|schiff\w*|passt|hat)\b|^\W*(?:who|which (?:of|ship))\b`)

var reUeberGespraech = regexp.MustCompile(`(?i)\b(?:habe?|hast|haben|hatten?)\b.*\b(?:ich|du|wir)\b.*\b(?:gefragt|gebeten|geredet|gesprochen|besprochen|geantwortet|gesagt|gemeint)\b|\b(?:did|have) (?:i|you|we)\b.*\b(?:ask|say|said|talk|discuss|answer)`)

func (c *Controller) ohneAuskunft(text string) bool {
	return reStehtNicht.MatchString(text) || reWeissNicht.MatchString(text)
}

var reWeissNicht = regexp.MustCompile(`(?i)nichts (?:sicheres|passendes)|\bweiß (?:ich )?(?:\p{L}+ ){0,2}nicht\b|\b(?:finde|sehe|see)\b[^.!?]{0,50}\b(?:nicht|nichts|kein\w*|no|nothing)\b|\b(?:can\'t|cannot|couldn\'t) find\b|\bdon't know\b|\bnothing (?:certain|suitable|reliable)\b`)

// gesamtlage zaehlt auf, was das Spiel gerade meldet, in ganzen Saetzen.
func (c *Controller) gesamtlage(ctx context.Context, tools []mcp.Tool) string {
	c.frischeLage(ctx, tools)
	var z, frei, arbeit, kampf, kaputt, ohneRaketen []string
	sage := func(muster string, args ...any) { z = append(z, c.t(muster, args...)) }
	platz, meister, gleich := 0.0, "", false
	schlimm, schlimmster := 100.0, ""
	schiffe := c.gefuehrteListe()
	for i, s := range schiffe {
		name := textFeld(s, "name")
		klasse := c.t("Kampfschiff")
		if c.arbeitsschiff(s) {
			klasse, arbeit = c.t("Arbeitsschiff"), append(arbeit, name)
		} else {
			kampf = append(kampf, name)
		}
		if c.wartetNur(s) {
			frei = append(frei, name)
		}
		zeile := c.t("%s (%s, Klasse %s): %s", name, klasse, textFeld(s, "class"), c.taetigkeit(s))
		if ort := textFeld(s, "sector_name"); ort != "" {
			zeile += c.t(", Sektor %s", ort)
		}
		if h, ok := s["hull"].(float64); ok {
			zeile += ", " + c.t("Hülle %.0f Prozent", h)
			if h < 100 {
				kaputt = append(kaputt, name)
			}
			if h < schlimm {
				schlimm, schlimmster = h, name
			}
		}
		if n, ok := s["missiles"].(float64); ok {
			zeile += ", " + c.t("%.0f Raketen", n)
			if n == 0 {
				ohneRaketen = append(ohneRaketen, name)
			}
		}
		if ladung := c.ladungsText(s["cargo"]); ladung != "" {
			zeile += c.t(", geladen: %s", ladung)
		}
		if f, ok := s["cargo_free_m3"].(float64); ok {
			zeile += c.t(", noch %.0f Kubikmeter frei", f)
			if f > platz {
				platz, meister, gleich = f, name, false
			} else if f == platz {
				gleich = true
			}
		}
		if i < 12 {
			z = append(z, zeile+".")
		}
	}
	if s := c.eigenesSchiff(); s != "" {
		z = append(z, s)
	}
	if n := len(schiffe); n > 0 {
		sage("Anzahl: Du führst %d Schiffe, mit dem Schiff des Spielers sind es %d.", n, n+1)
		for _, g := range []struct {
			satz, leer string
			wer        []string
		}{{"Ohne Aufgabe, warten nur (%d): %s.", "Ohne Aufgabe ist keines.", frei}, {"Arbeitsschiffe, nicht zum Kämpfen (%d): %s.", "", arbeit},
			{"Kampfschiffe (%d): %s.", "", kampf}, {"Beschädigt (%d): %s.", "Beschädigt ist keines.", kaputt}, {"Keine Raketen mehr (%d): %s.", "", ohneRaketen}} {
			if len(g.wer) > 0 {
				sage(g.satz, len(g.wer), strings.Join(g.wer, ", "))
			} else if g.leer != "" {
				sage(g.leer)
			}
		}
		for _, art := range schiffsgruppen {
			var namen []string
			for _, s := range schiffe {
				if n := textFeld(s, "name"); art.schiff.MatchString(n) {
					namen = append(namen, n)
				}
			}
			if len(namen) > 0 {
				wort := c.t("Händler")
				if art.befehl == "auto_mine" {
					wort = c.t("Bergbauschiffe")
				}
				sage("Davon %s (%d): %s.", wort, len(namen), strings.Join(namen, ", "))
			}
		}
		if schlimmster != "" {
			sage("Am stärksten beschädigt: %s mit %.0f Prozent Hülle.", schlimmster, schlimm)
		}
		if meister != "" && !gleich {
			sage("Am meisten freien Laderaum: %s mit %.0f Kubikmetern.", meister, platz)
		}
	}
	if c.buch.geld > 0 {
		sage("Auf dem Konto des Spielers sind %s Credits.", c.tausender(c.buch.geld))
	}
	hier := textFeld(c.buch.spieler, "sector_name")
	for _, g := range c.buch.gegend {
		if g.sektor == "" {
			continue
		}
		text := c.t("Sektor %s", g.sektor)
		if g.sektor == hier {
			text += " " + c.t("(hier ist der Spieler)")
		}
		if g.herr != "" {
			text += ", " + c.t("gehört: %s", g.herr)
		}
		if len(g.stationen) > 0 {
			text += ", " + c.t("Stationen zum Andocken: %s", strings.Join(g.stationen[:min(8, len(g.stationen))], ", "))
		}
		if len(g.feinde) > 0 {
			text += ", " + c.t("Feinde in Sicht (%d): %s", len(g.feinde), strings.Join(g.feinde[:min(5, len(g.feinde))], ", "))
		} else {
			text += ", " + c.t("keine Feinde in Sicht")
		}
		z = append(z, text+".")
	}
	if f := c.fraktionsText(1500); f != "" {
		z = append(z, c.t("Die Fraktion des Spielers, die du als CEO führst: %s", f))
	}
	return "- " + strings.Join(z, "\n- ")
}

var reHaeltNur = regexp.MustCompile(`(?i)hält position|position halten|keine befehle|sucht arbeit|\bwartet\b|hold(?:ing)? position|no orders|looking for work|\bidle\b`)

func (c *Controller) wartetNur(s map[string]any) bool {
	return arbeitAus(textFeld(s, "order")) == "" && reHaeltNur.MatchString(textFeld(s, "order")+" "+textFeld(s, "doing"))
}

// verlauf ist das Kurzzeitgedaechtnis (Meldung 17 auf GitHub): der erste und die
// letzten Wortwechsel dieser Sitzung in ihrer Reihenfolge, immer gleich kurz.
func (c *Controller) verlauf(jetzt time.Time) string {
	var liste []erinnerung
	for _, e := range c.erinnerungen().liste(c.cfg.BegleiterName) {
		if jetzt.Sub(e.Wann) < 6*time.Hour {
			liste = append(liste, e)
		}
	}
	letzte := 5 * provider.LokalerKontext(false) / provider.OllamaNumCtx // mehr Kontext, mehr Gedaechtnis
	text := ""
	for i, e := range liste {
		if i > 0 && i < len(liste)-letzte {
			continue
		}
		wann := ""
		switch {
		case i == len(liste)-1:
			wann = c.t("gerade eben")
		case i == 0:
			wann = c.t("als Erstes")
		default:
			wann = c.t("vor %d Sätzen", len(liste)-i)
		}
		text += "- " + c.t("%s. Spieler: „%s“ Du: „%s“", wann, KuerzeText(e.Satz, 140), KuerzeText(e.Antwort, 120)) + "\n"
	}
	return text
}

var lagebildForm = json.RawMessage(`{"type":"object","properties":{"worum":{"type":"string","enum":["lage","gespraech","spielregel","sonstiges"]},"beleg":{"type":"string"},"rede":{"type":"string"}},"required":["worum","beleg","rede"]}`)

// ausDemLagebild ist leer, wenn die Antwort dort nicht steht.
func (c *Controller) ausDemLagebild(ctx context.Context, tools []mcp.Tool, nurMitBeleg bool) (text, belegt string) {
	lage, gespraech := c.gesamtlage(ctx, tools), c.verlauf(time.Now())
	frage := c.t("Das ist gerade die Lage:") + "\n" + lage + "\n"
	if gespraech != "" {
		frage += c.t("Euer Gespräch bisher:") + "\n" + gespraech
	}
	frage += "\n" + c.t("Der Spieler sagt: „%s“", KuerzeText(c.frage, 400))
	if c.deut != nil && c.deut.sinn != "" {
		frage += "\n" + c.t("Gemeint ist wohl: %s", KuerzeText(c.deut.sinn, 160))
	}
	system := c.rollenAnweisung() + "\n" + c.t(lagebildRegeln)
	zusatz := ""
	for range 2 {
		var roh struct{ Worum, Beleg, Rede string }
		antwort := c.kurzeAnfrage(ctx, "sprechen", system, frage+zusatz, lagebildForm, 300)
		if json.Unmarshal([]byte(antwort), &roh) != nil {
			return "", ""
		}
		keiner := reKeinBeleg.MatchString(roh.Beleg)
		if roh.Worum == "spielregel" || keiner && (nurMitBeleg || roh.Worum != "sonstiges") {
			return "", "" // dann weiss es vielleicht das Handbuch
		}
		rede := saubererFunkspruch(reZeilenende.ReplaceAllString(roh.Rede, " "), c.cfg.BegleiterName, 600)
		if reNurAngebot.MatchString(rede) {
			zusatz = "\n" + c.t("Das war keine Antwort. Antworte mit etwas Bestimmtem.")
			continue
		}
		bekannt := lage + "\n" + gespraech
		if grund := c.untreu(rede, bekannt+" "+rechnungen(c.frage, lage)); grund != "" {
			c.protokoll("info", c.t("Der Satz des Modells passte nicht (%s), er antwortet noch einmal.", grund))
			zusatz = "\n" + c.t("Nenne nur Zahlen und Namen, die oben stehen.")
			continue
		}
		return rede, roh.Beleg
	}
	return "", ""
}

const lagebildRegeln = `Fülle die Felder so aus:
worum: lage, wenn er etwas über Schiffe, Geld, Orte oder Feinde in seinem Spiel wissen will. gespraech, wenn er fragt, was ihr gesagt habt. spielregel, wenn er wissen will, wie etwas im Spiel geht oder was es bedeutet. sonstiges bei allem, was nichts mit dem Spiel zu tun hat.
beleg: Schreib die Zeile ab, in der die Antwort steht, höchstens zwei Zeilen. Umgangssprache meint oft etwas, das dort anders heißt. Steht die Antwort nirgends: keine.
rede: Beantworte genau seine Frage aus dem beleg, mit Namen und Zahlen von dort. Nennt die Zeile mehrere Schiffe, nenne sie alle. Fragt er, was er gesagt oder gefragt hat, wiederhole seine eigenen Wörter von dort. Nichts dazuerfinden, keine Taten ankündigen. Will er deinen Rat, entscheide dich und nenne den Grund. Bei sonstiges antworte aus deinem eigenen Wissen mit etwas Bestimmtem, nie nur mit dem Angebot zu helfen.`

// reNurAngebot: „Ich bin hier, um dir zu helfen, frag einfach“ beantwortet nichts.
var reNurAngebot = regexp.MustCompile(`(?i)hier,? um (?:dir|euch) zu helfen|womit kann ich|wie kann ich (?:dir|euch)|frag (?:mich )?(?:einfach|ruhig)|here to help|how can i help`)

var reKeinBeleg = regexp.MustCompile(`(?i)^\W*(?:keine?r?|none|nichts|nirgends)?\W*$`)

// rechnungen: „Wie viel habe ich übrig, wenn ich 8.000 ausgebe?“ Solche Zahlen
// stehen nirgends und sind trotzdem richtig.
func rechnungen(frage, lage string) string {
	zahlen := func(t string) (out []int) {
		for _, z := range reZahl.FindAllString(t, -1) {
			if n, err := strconv.Atoi(reKeineZiff.ReplaceAllString(z, "")); err == nil && n > 0 && n < 1e10 {
				out = append(out, n)
			}
		}
		return
	}
	text := ""
	for _, a := range zahlen(frage) {
		for _, b := range append(zahlen(lage), zahlen(frage)...) {
			text += fmt.Sprintf(" %d", a+b)
			if b > a {
				text += fmt.Sprintf(" %d", b-a)
			} else if a > b {
				text += fmt.Sprintf(" %d", a-b)
			}
		}
	}
	return text
}
