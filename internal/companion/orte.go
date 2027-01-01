package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"galaxyspar/internal/mcp"
)

// Meldung 14 auf GitHub: „In welchem System liegt …?“ wurde im Handbuch gesucht
// und eine Station der eigenen Karte nicht gefunden. Orte stehen nur auf der Karte.

type platz struct {
	id           any
	name, sektor string // sektor ist leer, wenn es selbst einer ist
	spruenge     int    // vom Spieler aus, -1 heisst unbekannt
}

func (p platz) istStation() bool { return p.sektor != "" }

// ortsworte macht „Drift-Werk 1“ und „Drift Werk eins“ gleich.
func ortsworte(text string) string {
	text = reZuFuss.ReplaceAllStringFunc(text, func(w string) string { return zahlworte[strings.ToLower(w)] })
	return strings.Join(inWorte(strings.NewReplacer("-", " ", "–", " ").Replace(text)), " ")
}

const (
	kartenGrenze  = 60 // mehr Sektoren nennt die Karte nie auf einmal
	hoechstKarten = 4
)

// plaetze geht Lage und Karte durch, bis genug gefunden ist. Kennt der Spieler mehr
// Sektoren, als auf eine Karte passen, wird vom aeussersten aus weitergesucht.
func (c *Controller) plaetze(ctx context.Context, tools []mcp.Tool, genug func([]platz) bool) []platz {
	var alle []platz
	gesehen := map[string]bool{}
	hole := func(werkzeug string, args map[string]any) (neueSektoren []platz, sektoren int) {
		tool, ok := FindeTool(tools, werkzeug)
		if !ok || ctx.Err() != nil {
			return nil, 0
		}
		res, err := c.host.CallTool(ctx, tool.Name, args)
		if err != nil || res == nil || res.IsError {
			return nil, 0
		}
		var doc any
		if json.Unmarshal([]byte(strings.TrimSpace(res.Text())), &doc) != nil {
			return nil, 0
		}
		von := ""
		var lies func(v any, hier, sektor string)
		lies = func(v any, hier, sektor string) {
			switch x := v.(type) {
			case []any:
				for _, e := range x {
					lies(e, hier, sektor)
				}
			case map[string]any:
				if x["from"] != nil {
					von = fmt.Sprint(x["from"])
				}
				name, id := textFeld(x, "name"), kennung(x["id"])
				istSektor, istStation := strings.HasPrefix(hier, "sector"), strings.HasPrefix(hier, "station")
				if s, _ := x["sector"].(map[string]any); s != nil { // so steht es in der Lage
					sektor = textFeld(s, "name")
				}
				if name != "" && id != nil && (istSektor || istStation) {
					p := platz{id: id, name: name, spruenge: -1}
					if istSektor {
						sektoren++
						sektor = name
						if n, ok := zahl(x["jumps"]); ok && c.buch.spieler != nil && von == fmt.Sprint(c.buch.spieler["sector"]) {
							p.spruenge = int(n)
						}
					} else if p.sektor = sektor; sektor == "" {
						p.sektor = "?"
					}
					schluessel := fmt.Sprint(istSektor, id)
					if !gesehen[schluessel] {
						gesehen[schluessel] = true
						alle = append(alle, p)
						if istSektor {
							neueSektoren = append(neueSektoren, p)
						}
					} else if p.spruenge >= 0 || p.sektor != "" && p.sektor != "?" {
						// Die Lage nennt den Ort zuerst, die Karte weiss mehr darueber.
						for i := range alle {
							if alle[i].istStation() == p.istStation() && fmt.Sprint(alle[i].id) == fmt.Sprint(id) {
								alle[i] = p
							}
						}
					}
				}
				if m, _ := x["map"].(map[string]any); m != nil && m["from"] != nil {
					von = fmt.Sprint(m["from"])
				}
				for k, e := range x {
					lies(e, k, sektor)
				}
			}
		}
		lies(doc, "", "")
		return neueSektoren, sektoren
	}
	hole("state", map[string]any{})
	if genug(alle) {
		return alle
	}
	neu, anzahl := hole("map", map[string]any{})
	for i := 1; i < hoechstKarten && anzahl >= kartenGrenze && len(neu) > 0 && !genug(alle); i++ {
		neu, anzahl = hole("map", map[string]any{"from": neu[len(neu)-1].id})
	}
	return alle
}

// passendeOrte sind die Orte dieses Namens: die genau so heissen, sonst die aehnlichen.
func passendeOrte(alle []platz, art, name string) []platz {
	gesucht := ortsworte(name)
	var genau, fast []platz
	for _, p := range alle {
		if art != "" && p.istStation() != (art == "station") {
			continue
		}
		switch n := ortsworte(p.name); {
		case n == gesucht:
			genau = append(genau, p)
		case strings.Contains(" "+n+" ", " "+gesucht+" "), !andereZahl(n, gesucht) && (strings.Contains(" "+gesucht+" ", " "+n+" ") || abstand(n, gesucht) <= len([]rune(n))/6):
			fast = append(fast, p)
		}
	}
	if len(genau) > 0 {
		return genau
	}
	return fast
}

var reOrtsziffern = regexp.MustCompile(`\d+`)

// andereZahl: „Werk 1“ ist nicht „Werk 2“, auch wenn nur ein Zeichen anders ist.
func andereZahl(a, b string) bool {
	return !slices.Equal(reOrtsziffern.FindAllString(a, -1), reOrtsziffern.FindAllString(b, -1))
}

// sucheOrt loest den Namen eines Sektors oder einer Station zur Nummer auf.
func (c *Controller) sucheOrt(ctx context.Context, tools []mcp.Tool, art, name string) any {
	gesucht := ortsworte(name)
	if n, err := strconv.ParseFloat(gesucht, 64); err == nil && n > 0 {
		return n
	}
	if len([]rune(gesucht)) < 3 {
		return nil
	}
	gefunden := passendeOrte(c.plaetze(ctx, tools, func(p []platz) bool { return len(passendeOrte(p, art, name)) == 1 }), art, name)
	if len(gefunden) != 1 {
		return nil // unbekannt oder mehrdeutig
	}
	return gefunden[0].id
}

var (
	reOrtsfrage = regexp.MustCompile(`(?i)\bin welche[mr] (?:stern)?(?:system|sektor)\b|\bwo (?:ist|liegt|befindet sich|finde ich|genau)\b|\bgibt es (?:hier |da |auch )?(?:ein\w* |die |das |den )?(?:system|sektor|station)\b|\bkennst du\b.*\b(?:system|sektor|station)\b|\b(?:in|which) (?:what |which )?(?:system|sector)\b|\bwhere(?:'s| is)\b|\bis there an? (?:system|sector|station)\b`)
	reWelcheSt  = regexp.MustCompile(`(?i)\bwelche stationen\b|\bwhich stations\b|\bwhat stations\b`)
	reOrtswort  = regexp.MustCompile(`(?i)\b(?:system|sektor|sector|station)\b`)
	reOrtsname  = regexp.MustCompile(`(?i)(?:\bnamens\b|\bmit (?:dem )?namen?\b|\b(?:called|named)\b|\bliegt\b|\bbefindet sich\b)\s+(?:die |der |das |station |sektor |system )*["„“]?([^?"“”.,!]{3,60})`)
)

// ortsAuskunft beantwortet, wo eine Station liegt und ob es einen Sektor gibt.
// Leer heisst: nach keinem Ort gefragt.
func (c *Controller) ortsAuskunft(ctx context.Context, tools []mcp.Tool) string {
	stationen := reWelcheSt.MatchString(c.frage)
	if !stationen && !reOrtsfrage.MatchString(c.frage) || len(c.buch.beimNamen(c.frage)) > 0 || reBildschirm.MatchString(c.frage) {
		return ""
	}
	if _, fremde := c.genannteSchiffe(c.frage); len(fremde) > 0 {
		return ""
	}
	satz := " " + ortsworte(c.frage) + " "
	// Der laengste Name gewinnt: „Omrel Drift-Werk 1“ ist nicht der Sektor „Omrel Drift“.
	treffer := func(alle []platz) (bester *platz) {
		for i, p := range alle {
			if n := ortsworte(p.name); len([]rune(n)) > 2 && strings.Contains(satz, " "+n+" ") && (bester == nil || len(n) > len(ortsworte(bester.name))) {
				bester = &alle[i]
			}
		}
		return
	}
	gefragt := ""
	if m := reOrtsname.FindStringSubmatch(c.frage); m != nil {
		gefragt = strings.TrimSpace(m[1])
	}
	alle := c.plaetze(ctx, tools, func(p []platz) bool {
		t := treffer(p)
		return t != nil && !stationen && t.sektor != "?" && (gefragt == "" || ortsworte(gefragt) == ortsworte(t.name))
	})
	p := treffer(alle)
	if gefragt != "" && (p == nil || ortsworte(p.name) != ortsworte(gefragt)) {
		if aehnlich := passendeOrte(alle, "", gefragt); len(aehnlich) == 1 {
			p = &aehnlich[0]
		} else if reOrtswort.MatchString(c.frage) && (p == nil || andereZahl(ortsworte(p.name), ortsworte(gefragt))) && len(alle) > 0 {
			return c.t("„%s“ finde ich auf der Karte nicht, die mir das Spiel zeigt.", gefragt)
		}
	}
	if p == nil {
		return ""
	}
	if p.istStation() {
		if p.sektor == "?" {
			return ""
		}
		text := c.t("%s liegt im Sektor %s.", p.name, p.sektor)
		for _, s := range alle {
			if !s.istStation() && s.name == p.sektor {
				text += c.sprungText(s.spruenge)
			}
		}
		return text
	}
	var namen []string
	for _, s := range alle {
		if s.sektor == p.name {
			namen = append(namen, s.name)
		}
	}
	text := c.t("Den Sektor %s gibt es auf deiner Karte.", p.name) + c.sprungText(p.spruenge)
	if len(namen) > 0 {
		mehr := len(namen) - 6
		text += " " + c.t("Stationen dort: %s.", strings.Join(namen[:min(6, len(namen))], ", "))
		if mehr > 0 {
			text += " " + c.t("Dazu kommen %d weitere.", mehr)
		}
	}
	return text
}

func (c *Controller) sprungText(n int) string {
	switch {
	case n == 0:
		return " " + c.t("Da bist du gerade.")
	case n == 1:
		return " " + c.t("Das ist einen Sprung von dir entfernt.")
	case n > 1:
		return " " + c.t("Das sind %d Sprünge von dir.", n)
	}
	return ""
}

// ---------- Schiff oder Station beschuetzen? ----------

// Meldung 15: Das Modell verstand „soll das Drift-Werk 1 schützen“ als Schutz fuer
// ein Schiff. Geschuetzt wurde der Spieler, bestaetigt die Station.
var reStationsname = regexp.MustCompile(`(?i)\bstation\b|werk\b|posten\b|werft\b|fabrik\b|plattform\b|raffinerie\b|schmelze\b|dock\b|\d\s*$|\b(?:factory|yard|outpost|platform|refinery|plant|works)\b`)

// klaereSchutz legt fest, wer geschuetzt wird. Der Text ist eine Absage, falls es
// den genannten Ort nicht gibt: Lieber nachfragen als jemand anderen schuetzen.
func (c *Controller) klaereSchutz(ctx context.Context, tools []mcp.Tool, d *deutung) string {
	gekannt := map[string]any{}
	for i, a := range d.auftraege {
		if a.befehl != "protect" && a.befehl != "protect_station" {
			continue
		}
		was := strings.TrimSpace(a.was)
		if a.befehl == "protect_station" && (was == "" || reDieseStation.MatchString(was)) {
			if station, angedockt := fuehrendeZahl(c.buch.spieler["docked_at"]); angedockt {
				d.auftraege[i].was = fmt.Sprint(station)
				continue
			}
			return c.t("Welche Station soll %v schützen?", a.schiff["name"])
		}
		if was == "" { // kleine Modelle lassen das Ziel gern weg, gesagt hat der Spieler es trotzdem
			if !reStationswort.MatchString(ohneNamen(c.frage, a.schiff)) {
				continue
			}
			alle := c.plaetze(ctx, tools, func(p []platz) bool { return stationIm(p, c.frage) != nil })
			if p := stationIm(alle, c.frage); p != nil {
				d.auftraege[i].befehl, d.auftraege[i].was = "protect_station", p.name
				continue
			}
			return c.t("Diese Station finde ich nicht auf der Karte, die mir das Spiel zeigt. Darum ändere ich nichts. Nenn mir bitte den genauen Namen.")
		}
		schiff := slices.DeleteFunc(c.buch.beimNamen(was), func(s map[string]any) bool { return fmt.Sprint(s["id"]) == fmt.Sprint(a.schiff["id"]) })
		if _, fremde := c.genannteSchiffe(was); len(schiff) > 0 || len(fremde) > 0 {
			d.auftraege[i].befehl = "protect"
			continue
		}
		if reHierher.MatchString(was) || !c.ortGenannt(was) {
			d.auftraege[i].befehl, d.auftraege[i].was = "protect", ""
			continue
		}
		id, bekannt := gekannt[was]
		if !bekannt {
			id = c.sucheOrt(ctx, tools, "station", was)
			gekannt[was] = id
		}
		switch {
		case id != nil:
			d.auftraege[i].befehl = "protect_station"
		case a.befehl == "protect_station" || reStationsname.MatchString(was):
			return c.t("Die Station „%s“ finde ich nicht auf der Karte, die mir das Spiel zeigt. Darum ändere ich nichts. Nenn mir bitte den genauen Namen.", was)
		default:
			d.auftraege[i].was = "" // dann schuetzt es den Spieler, und nur das wird auch gesagt
		}
	}
	return ""
}

// reStationswort: Im Satz steht eine Station, nicht „mich“ oder ein Schiff.
var reStationswort = regexp.MustCompile(`(?i)\bstation\b|\p{L}-?(?:werk|posten|werft|fabrik|plattform|raffinerie|schmelze)\b|\b(?:werk|werft|fabrik|außenposten|factory|outpost|refinery)\b`)

func ohneNamen(satz string, schiff map[string]any) string {
	return strings.ReplaceAll(satz, textFeld(schiff, "name"), "")
}

// stationIm findet die Station, deren voller Name im Satz steht.
func stationIm(alle []platz, satz string) (beste *platz) {
	satz = " " + ortsworte(satz) + " "
	for i, p := range alle {
		if n := ortsworte(p.name); p.istStation() && len([]rune(n)) > 2 && strings.Contains(satz, " "+n+" ") && (beste == nil || len(n) > len(ortsworte(beste.name))) {
			beste = &alle[i]
		}
	}
	return
}
