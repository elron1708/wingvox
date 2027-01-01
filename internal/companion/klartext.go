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
	"galaxyspar/internal/provider"
)

// Klare Befehle fuer lokale Modelle: „Mir folgen“, „Halte die Stellung“ und die
// uebrigen Knoepfe im Funkfenster haben genau eine Bedeutung. Wingvox gibt sie
// selbst weiter. So geht keiner verloren, und die Antwort kommt sofort.

// klareBefehle passen auf den Satz ohne Schiffsnamen und Hoeflichkeiten. Die
// ersten sechs enthalten die Knoepfe des Spiels, deutsch und englisch.
var klareBefehle = []struct {
	satz    *regexp.Regexp
	befehle []string
}{
	{regexp.MustCompile(`^(?:mir folgen|folg(?:e|en|t)? mir|follow me)$`), []string{"follow"}},
	{regexp.MustCompile(`^(?:beschütz(?:e|en|t)? mich|mich beschützen|gib(?:t)? mir deckung|protect me|cover me)$`), []string{"protect"}},
	{regexp.MustCompile(`^(?:mein ziel angreifen|greif(?:e|t)? mein ziel an|attack my target)$`), []string{"attack"}},
	{regexp.MustCompile(`^(?:(?:geh |kehr |kehrt |flieg )?zurück zur basis|kehr(?:t|e)? zur basis zurück|go back to the base|back to base|return to base)$`), []string{"retreat"}},
	{regexp.MustCompile(`^(?:repariere? und lade? munition nach|reparieren und (?:munition )?nachladen|repair and rearm)$`), []string{"repair", "rearm"}},
	{regexp.MustCompile(`^(?:halt(?:e|et)? die stellung|(?:halt(?:e|et)? )?position(?: halten)?|hold (?:your )?position|stopp?|halt(?:e|et)? an|anhalten|stop)$`), []string{"hold"}},
	{regexp.MustCompile(`^(?:reparier(?:e|t|en)?|lass(?:t)? (?:dich|euch) reparieren|repair)$`), []string{"repair"}},
	{regexp.MustCompile(`^(?:lade? munition nach|munition nachladen|rearm)$`), []string{"rearm"}},
	{regexp.MustCompile(`^(?:mach(?:e|t)? weiter|weitermachen|continue|carry on)$`), []string{"continue"}},
}

var (
	reHoeflich = regexp.MustCompile(`^(?:bitte|mal|jetzt|sofort|alle|meine|unsere|schiffe|sollen|soll|ok|okay|hey|please|now|all|my|ships|everyone)$`)
	reSchiffe  = regexp.MustCompile(`(?i)\b(?:raum)?schiffe?n?\b|\bships\b`)
	// „Du sollst Geld verdienen“, auch mit dem Hoerfehler „Besort“.
	reArbeitAuftrag = regexp.MustCompile(`(?i)\b(?:du sollst|ihr sollt|besorg\w*|besort|geht?|verdien(?:e|t)?|mach\w*|earn|make|go)\b`)
	reUnd           = regexp.MustCompile(`(?i)\b(?:und|dann|danach|anschließend|and|then)\b`)
	reInKlammern    = regexp.MustCompile(`\(([^)]*)\)`)
)

// knopfBefehl erkennt die Knoepfe des Spiels und ebenso kurze Zurufe, dazu die
// genannten Schiffe. Bleibt ein Wort uebrig, versteht das Modell den Satz.
func (c *Controller) knopfBefehl() (befehle []string, schiffe []map[string]any) {
	if c.frage == "" || reAusnahme.MatchString(c.frage) || istFrage(c.frage) {
		return nil, nil
	}
	schiffe = c.ziele()
	weg := map[string]bool{}
	for _, w := range inWorte(c.cfg.BegleiterName) {
		weg[w] = true
	}
	for _, s := range schiffe {
		for _, w := range inWorte(fmt.Sprint(s["name"])) {
			weg[w] = true
		}
	}
	var rest []string
	for _, w := range inWorte(reInKlammern.ReplaceAllString(c.frage, " ")) {
		zahl := zahlworte[w]
		if weg[w] || zahl != "" && weg[zahl] || reHoeflich.MatchString(w) {
			continue
		}
		rest = append(rest, w)
	}
	satz := strings.Join(rest, " ")
	for _, k := range klareBefehle {
		if !k.satz.MatchString(satz) {
			continue
		}
		if len(schiffe) == 0 {
			schiffe = c.buch.mitKennung()
		}
		return k.befehle, nachKennung(schiffe)
	}
	return nil, nil
}

// netzBefehl ist das Sicherheitsnetz, wenn das Modell keine brauchbare Deutung
// liefert: Schiff genannt, genau ein Vorhaben. Bei „Magpie soll das und Kestrel
// jenes“ teilt lieber das Modell auf.
func (c *Controller) netzBefehl() (befehl string, schiffe []map[string]any) {
	if c.frage == "" || reAusnahme.MatchString(c.frage) || istFrage(c.frage) && !c.istBitte() {
		return "", nil
	}
	schiffe = c.ziele()
	alle := reAlleSchiffe.MatchString(c.frage)
	if len(schiffe) == 0 && (reSchiffe.MatchString(c.frage) || reArbeitAuftrag.MatchString(c.frage)) && c.vorhaben() == anDieArbeit {
		// „Also Schiffe, Arbeit wieder aufnehmen“ meint die ganze Flotte.
		alle, schiffe = true, nachKennung(c.buch.mitKennung())
	}
	if len(schiffe) > 0 && (alle || c.istBefehl() && !reUnd.MatchString(c.frage)) {
		if b := c.vorhaben(); b != "" {
			return b, schiffe
		}
	}
	return "", nil
}

func (b *bordbuch) mitKennung() (out []map[string]any) {
	for _, s := range b.schiffe {
		if s["id"] != nil {
			out = append(out, s)
		}
	}
	return out
}

// vorhaben nennt den Befehl, wenn der Satz genau einen enthaelt.
func (c *Controller) vorhaben() string {
	if c.deut != nil {
		if c.deut.einBefehl() && c.deut.auftraege[0].befehl != "other" {
			return c.deut.auftraege[0].befehl
		}
		return ""
	}
	if reModul.MatchString(c.frage) || reBedingung.MatchString(c.frage) || nurVerbot(c.frage) {
		return ""
	}
	soll := ""
	for _, w := range befehlswoerter {
		if !w.re.MatchString(c.frage) {
			continue
		}
		if soll != "" || w.befehl == "" {
			return ""
		}
		soll = w.befehl
	}
	return soll
}

// fuehreKlartextAus gibt einen klaren Befehl ohne Modell weiter und meldet
// ehrlich, was daraus wurde. false heisst: Das Modell soll antworten.
func (c *Controller) fuehreKlartextAus(ctx context.Context, tools []mcp.Tool, ereignis string, netz bool) (antwort string, erledigt bool) {
	if c.mehrereFunksprueche(ereignis) {
		return "", false
	}
	befehle, schiffe := c.knopfBefehl()
	if netz {
		befehle = nil
		if b, s := c.netzBefehl(); b != "" {
			befehle, schiffe = []string{b}, s
		}
	}
	if _, hatSay := FindeTool(tools, "say"); len(befehle) == 0 || !hatSay {
		return "", false
	}
	var texte []string
	for i, b := range befehle {
		laeuft, rest := c.schonDabei(gruppe{b, "", schiffe})
		if len(rest) == 0 && len(laeuft) > 0 {
			texte = append(texte, c.t("Läuft schon.")+" "+strings.Join(laeuft, " "))
			continue
		}
		voll, rest := c.leertVolle(ctx, tools, gruppe{b, "", rest})
		if texte = append(texte, voll...); len(rest) == 0 && len(voll) > 0 {
			texte = append(texte, laeuft...)
			continue
		}
		schiffe = rest
		gut, absagen, ok := c.gibBefehle(ctx, tools, ereignis, b, "", schiffe, i > 0)
		if !ok {
			if i == 0 {
				return "", false
			}
			continue
		}
		texte = append(texte, strings.TrimSpace(c.ergebnisText(b, gut, absagen)+" "+strings.Join(laeuft, " ")))
		if len(gut) == 0 {
			break
		}
	}
	if ctx.Err() != nil {
		return "", true
	}
	return c.sprich(ctx, tools, strings.Join(texte, " ")), true
}

// gibBefehle schickt einen Befehl an mehrere Schiffe. ok ist false, wenn noch
// etwas fehlt, das erst nachgesehen werden muss; dann ging nichts hinaus.
func (c *Controller) gibBefehle(ctx context.Context, tools []mcp.Tool, ereignis, wort, was string, schiffe []map[string]any, danach ...bool) (gut, absagen []string, ok bool) {
	tool, hatOrder := FindeTool(tools, "order")
	if !hatOrder || len(schiffe) == 0 {
		return nil, nil, false
	}
	schema, _ := leseSchema(tool)
	zusatz := map[string]any{}
	befehl := wort
	arbeit := wort == anDieArbeit
	if arbeit {
		befehl = "continue"
	}
	if wort == kommHer {
		befehl = "follow"
		if station, angedockt := fuehrendeZahl(c.buch.spieler["docked_at"]); angedockt {
			befehl, zusatz["station"] = "dock", station
		}
	}
	var feld feldSchema
	_ = json.Unmarshal(schema.Properties["order"], &feld)
	if erlaubt := feld.Enum; len(erlaubt) > 0 && !slices.ContainsFunc(erlaubt, func(e any) bool { return e == befehl }) {
		return nil, nil, false
	}
	switch {
	case wort == kommHer && befehl == "dock":
	case befehl == "follow", befehl == "protect", c.neueBefehle[befehl] == neuFreund:
		zusatz["target"] = c.buch.spieler["id"]
		if ziel := c.buch.beimNamen(was); was != "" && len(ziel) == 1 && !enthaelt(schiffe, ziel[0]) {
			zusatz["target"] = ziel[0]["id"]
		} else if _, fremde := c.genannteSchiffe(was); was != "" && len(fremde) == 1 && len(fremde[0].schiffe) == 1 {
			if _, name := fremde[0].schiffe[0]["id"].(string); !name { // eine echte Kennung
				zusatz["target"] = fremde[0].schiffe[0]["id"]
			}
		}
		if zusatz["target"] == nil {
			return nil, nil, false
		}
	case befehl == "protect_station":
		if zusatz["station"] = c.sucheOrt(ctx, tools, "station", was); zusatz["station"] == nil {
			return nil, []string{c.t("Den Ort „%s“ finde ich nicht. Nenn mir bitte den genauen Namen.", was)}, true
		}
	case befehl == "attack", c.neueBefehle[befehl] == neuFeind:
		ziel := c.zielDesSpielers(ctx, tools, ereignis, was)
		if ziel == nil {
			return nil, []string{c.t("Ich sehe hier kein feindliches Ziel. Nenn mir den Namen, dann greifen wir an.")}, true
		}
		zusatz["target"] = ziel
	case befehl == "fly_to", befehl == "dock":
		if strings.TrimSpace(was) == "" {
			return nil, []string{c.t("Wohin soll %v fliegen?", schiffe[0]["name"])}, true
		}
		feldname := map[string]string{"fly_to": "sector", "dock": "station"}[befehl]
		ort := c.sucheOrt(ctx, tools, feldname, was)
		if ort == nil {
			// Ob der Spieler eine Station oder einen Sektor meint, sagt er selten.
			anders := map[string]string{"fly_to": "dock", "dock": "fly_to"}[befehl]
			feldname = map[string]string{"fly_to": "sector", "dock": "station"}[anders]
			if ort = c.sucheOrt(ctx, tools, feldname, was); ort == nil {
				return nil, []string{c.t("Den Ort „%s“ finde ich nicht. Nenn mir bitte den genauen Namen.", was)}, true
			}
			befehl = anders
		}
		zusatz[feldname] = ort
	}
	for _, s := range schiffe {
		if ctx.Err() != nil {
			return gut, absagen, true
		}
		if wort != kommHer {
			delete(c.rueckrufe, fmt.Sprint(s["id"]))
		} else if _, spieler := orteAus(ereignis); befehl == "follow" && c.merkeRueckruf(s, ereignis, time.Now()) && c.holeZurueck(ctx, tools, s, spieler) {
			gut = append(gut, fmt.Sprint(s["name"])) // der erste Rueckruf hat nicht gereicht
			continue
		}
		if len(schiffe) > 1 && c.buch.spieler != nil && fmt.Sprint(s["id"]) == fmt.Sprint(c.buch.spieler["id"]) {
			continue // darin sitzt der Spieler selbst
		}
		b := befehl
		if arbeit || befehl == "auto_trade" && len(schiffe) > 1 {
			// Bei „alle sollen handeln“ bleibt das Bergbauschiff beim Bergbau.
			if gewohnt := c.buch.gewohnteArbeit(s); arbeit || gewohnt != "continue" {
				b = gewohnt
			}
		}
		args := map[string]any{"order": b, "ship": s["id"]}
		for k, v := range zusatz {
			args[k] = v
		}
		if _, hat := schema.Properties["after"]; hat && len(danach) > 0 && danach[0] {
			args["after"] = true // erst reparieren, dann nachladen
		}
		_, kannDanach := schema.Properties["after"]
		zuerst := ""
		if kannDanach && arbeitAus(strings.ReplaceAll(b, "_", "-")) != "" {
			switch {
			case reVerkaufLaeuft.MatchString(textFeld(s, "order")):
				args["after"] = true // in Dans Runde ging der Verkauf dabei verloren
				zuerst = c.t("wird der Verkauf fertig")
			case reFrachtVoll.MatchString(textFeld(s, "doing")):
				if zuerst, _ = c.verkaufeLadung(ctx, tools, s, ""); zuerst != "" {
					args["after"] = true
				}
			}
		}
		roh, _ := json.Marshal(args)
		c.spielFehler = ""
		delete(c.eingetragen, fmt.Sprint(s["id"]))
		if c.befehlGescheitert(c.fuehreToolAus(ctx, provider.ToolCall{ID: "auto-order", Name: "order", Arguments: string(roh)}, tools, nil)) {
			if s["stopped"] == true && b == "auto_trade" && reKeinPlatz.MatchString(c.spielFehler) {
				// Angehalten mit voller Ladung: Es war mitten im Geschaeft und soll es zu Ende bringen.
				if c.gibSpielBefehl(ctx, tools, map[string]any{"order": "continue", "ship": s["id"]}) == "" {
					gut = append(gut, fmt.Sprint(s["name"]))
					continue
				}
			}
			if _, hat := schema.Properties["after"]; hat && b == "auto_trade" && reKeinPlatz.MatchString(c.spielFehler) {
				// Voll beladen: erst verkaufen, danach handelt es von allein weiter.
				if verkauft, _ := c.verkaufeLadung(ctx, tools, s, ""); verkauft != "" {
					args["after"] = true
					if c.gibSpielBefehl(ctx, tools, args) == "" {
						gut = append(gut, fmt.Sprintf("%v (%s)", s["name"], c.t("zuerst %s, danach Handel", verkauft)))
						continue
					}
					gut = append(gut, fmt.Sprintf("%v (%s)", s["name"], verkauft))
					continue
				}
			}
			absage := c.t("%v kann das gerade nicht.", s["name"])
			if grund := c.lesbarerGrund(strings.TrimSpace(c.spielFehler)); grund != "" {
				absage = c.t("%v kann das gerade nicht: %s", s["name"], KuerzeText(grund, 160))
			}
			absagen = append(absagen, absage)
			continue
		}
		if stand := c.falschesZiel(s, was, zusatz); stand != "" {
			c.notiere("befehl", map[string]any{"verlangt": was, "im_spiel": stand})
			absagen = append(absagen, c.t("Moment, bei %v steht im Spiel jetzt „%s“. Das war nicht dein Befehl, schau bitte selbst nach.", s["name"], stand))
			continue
		}
		if zuerst != "" {
			gut = append(gut, fmt.Sprintf("%v (%s)", s["name"], c.t("zuerst %s", zuerst)))
			continue
		}
		gut = append(gut, fmt.Sprint(s["name"]))
	}
	return gut, absagen, true
}

// merkeEingetragen liest aus der Antwort auf einen Befehl, welcher Auftrag nun gilt.
func (c *Controller) merkeEingetragen(text string) {
	var doc struct {
		Ship map[string]any `json:"ship"`
	}
	if json.Unmarshal([]byte(text), &doc) != nil || doc.Ship["id"] == nil {
		return
	}
	if c.eingetragen == nil {
		c.eingetragen = map[string]string{}
	}
	c.eingetragen[fmt.Sprint(doc.Ship["id"])] = textFeld(doc.Ship, "order")
}

// falschesZiel vergleicht nach einem angenommenen Befehl, was das Spiel wirklich
// eingetragen hat. Nur wenn dort klar ein anderes eigenes Schiff als Ziel steht,
// kommt der Eintrag zurueck. Meldung 15 auf GitHub: Station verlangt, Spieler geschuetzt.
func (c *Controller) falschesZiel(s map[string]any, was string, zusatz map[string]any) string {
	stand := c.eingetragen[fmt.Sprint(s["id"])]
	_, ziel, da := strings.Cut(stand, "·")
	if ziel = ortsworte(ziel); !da || ziel == "" || zusatz["station"] == nil && zusatz["sector"] == nil && zusatz["target"] == nil {
		return ""
	}
	eigene := []map[string]any{c.buch.spieler}
	for _, x := range c.buch.schiffe {
		eigene = append(eigene, x)
	}
	for _, x := range eigene {
		if x != nil && ortsworte(textFeld(x, "name")) == ziel && fmt.Sprint(x["id"]) != fmt.Sprint(zusatz["target"]) && ortsworte(was) != ziel {
			return stand
		}
	}
	return ""
}

// schonDabei trennt die Schiffe ab, die genau diese Arbeit gerade tun. Wer nur
// Arbeit sucht, bekommt den Befehl trotzdem, damit das Spiel den Grund nennt.
func (c *Controller) schonDabei(g gruppe) (laeuft []string, rest []map[string]any) {
	if g.was != "" || g.befehl != anDieArbeit && arbeitAus(strings.ReplaceAll(g.befehl, "_", "-")) == "" {
		return nil, g.schiffe
	}
	for _, s := range g.schiffe {
		arbeit, tut := arbeitAus(textFeld(s, "order")), textFeld(s, "doing")
		if arbeit == "" || tut == "" || reArbeitslos.MatchString(tut) || reFrachtVoll.MatchString(tut) || g.befehl != anDieArbeit && g.befehl != arbeit {
			rest = append(rest, s)
			continue
		}
		laeuft = append(laeuft, fmt.Sprintf("%v %s.", s["name"], c.taetigkeit(s)))
	}
	return laeuft, rest
}

func enthaelt(schiffe []map[string]any, s map[string]any) bool {
	return slices.ContainsFunc(schiffe, func(x map[string]any) bool { return fmt.Sprint(x["id"]) == fmt.Sprint(s["id"]) })
}

func (c *Controller) ergebnisText(wort string, gut, absagen []string) string {
	text := strings.Join(absagen[:min(3, len(absagen))], " ")
	if len(gut) == 0 {
		return text
	}
	wer := strings.Join(gut, c.t(" und "))
	if len(gut) > 2 {
		wer = c.t("Alle %d Schiffe", len(gut))
	}
	if wort == "sell" { // „Autohändler 1 (verkauft 163 Eis an Skyhook)“
		return strings.TrimSpace(c.t("Verstanden.") + " " + strings.NewReplacer(" (", " ", ")", "").Replace(strings.Join(gut, ". ")) + ". " + text)
	}
	satz := klartextAntwort[wort]
	if satz == "" {
		satz = "Verstanden. %s: wird gemacht."
	}
	return strings.TrimSpace(c.t(satz, wer) + " " + text)
}

var klartextAntwort = map[string]string{
	"follow":          "Verstanden. %s: Kurs auf dich, wir folgen dir.",
	"protect":         "Verstanden. %s: Wir halten dir den Rücken frei.",
	"protect_station": "Verstanden. %s: Wir bewachen die Station.",
	"attack":          "Verstanden. %s: Angriff auf dein Ziel.",
	"retreat":         "Verstanden. %s: zurück zur nächsten sicheren Station.",
	"repair":          "Verstanden. %s: ab in die Werft.",
	"rearm":           "Verstanden. %s: Wir laden Munition nach.",
	"hold":            "Verstanden. %s: Wir halten die Stellung.",
	"continue":        "Verstanden. %s: Wir machen weiter.",
	"patrol":          "Verstanden. %s: auf Patrouille.",
	"auto_trade":      "Verstanden. %s: zurück auf die Handelsroute.",
	"auto_mine":       "Verstanden. %s: ab zum Bergbau.",
	anDieArbeit:       "Verstanden. %s: zurück an die Arbeit.",
	kommHer:           "Verstanden. %s: Kurs auf dich, bin unterwegs.",
}

// eigenerSpruch kennzeichnet Saetze von Wingvox selbst, sie bleiben ungekuerzt.
const eigenerSpruch = "auto-klar"

func (c *Controller) sprich(ctx context.Context, tools []mcp.Tool, text string) string {
	b, _ := json.Marshal(map[string]string{"text": text})
	c.fuehreToolAus(ctx, provider.ToolCall{ID: eigenerSpruch, Name: "say", Arguments: string(b)}, tools, nil)
	return text
}

func (c *Controller) befehlGescheitert(ergebnis string) bool {
	return strings.HasPrefix(ergebnis, "Fehler") || strings.HasPrefix(ergebnis, "Error") || strings.HasPrefix(ergebnis, c.t("Nicht ausgeführt.")) || istAbsage(ergebnis)
}

// mehrereFunksprueche: Kamen zwei Saetze auf einmal, darf keiner untergehen.
func (c *Controller) mehrereFunksprueche(ereignis string) bool {
	var doc struct {
		Events []map[string]any `json:"events"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(ereignis)), &doc) != nil {
		return true
	}
	n := 0
	for _, ev := range doc.Events {
		if textFeld(ev, "event") == "chat" {
			n++
		}
	}
	return n != 1
}

// angesprochen: Ein anderer Begleiter nennt ihn beim Namen. Nur dann antwortet er,
// so will es das Spiel.
func (c *Controller) angesprochen(ereignis string) bool {
	var doc struct {
		Events []map[string]any `json:"events"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(ereignis)), &doc) != nil {
		return true
	}
	name := strings.ToLower(strings.TrimSpace(c.cfg.BegleiterName))
	return slices.ContainsFunc(doc.Events, func(ev map[string]any) bool {
		return !strings.EqualFold(textFeld(ev, "from"), name) && strings.Contains(strings.ToLower(textFeld(ev, "text")), name)
	})
}

// fuerJemandAnderen: Der Satz nennt niemanden, und zuletzt sprach der Spieler
// mit einem anderen Begleiter. Folgen, Schuetzen und Angreifen gilt trotzdem
// fuer die ganze Crew, so will es das Spiel.
func (c *Controller) fuerJemandAnderen(ereignis string) bool {
	if reGanzeCrew.MatchString(c.frage) {
		return false
	}
	var doc map[string]any
	_ = json.Unmarshal([]byte(strings.TrimSpace(ereignis)), &doc)
	wer := textFeld(doc, "if_unclear")
	for _, e := range alsListe(doc["events"]) {
		if ev, ok := e.(map[string]any); ok && textFeld(ev, "if_unclear") != "" {
			wer = textFeld(ev, "if_unclear")
		}
	}
	return wer != "" && !strings.EqualFold(wer, "you") && !strings.EqualFold(wer, c.cfg.BegleiterName)
}

var reGanzeCrew = regexp.MustCompile(`(?i)folg|follow|schütz|protect|cover|deckung|ziel|target|\balle\b|everyone`)

func alsListe(v any) []any {
	l, _ := v.([]any)
	return l
}

// zielDesSpielers: das Ziel, das das Spiel nennt, sonst der naechste Feind im
// Sektor des Spielers.
func (c *Controller) zielDesSpielers(ctx context.Context, tools []mcp.Tool, ereignis, was string) any {
	ziel, _ := c.feind(ctx, tools, ereignis, was)
	return ziel
}

// feind liefert das gemeinte feindliche Schiff, sonst das naechste. genannt
// heisst: Sein Name kam vor, auch nur zum Teil („den Reaver“).
func (c *Controller) feind(ctx context.Context, tools []mcp.Tool, ereignis, was string) (gemeint any, genannt bool) {
	raw := ""
	if tool, ok := FindeTool(tools, "state"); ok {
		if res, err := c.host.CallTool(ctx, tool.Name, map[string]any{}); err == nil && res != nil && !res.IsError {
			raw = res.Text()
		}
	}
	var name string
	if m := reInKlammern.FindStringSubmatch(c.frage); m != nil {
		name = strings.ToLower(strings.TrimSpace(m[1]))
	}
	worte := " " + strings.Join(inWorte(was+" "+c.frage), " ") + " "
	var ziel, naechster, teils any
	abstandKm := 0.0
	var suche func(v any)
	suche = func(v any) {
		switch x := v.(type) {
		case []any:
			for _, e := range x {
				suche(e)
			}
		case map[string]any:
			for _, k := range []string{"player", "player_ship"} {
				if p, ok := x[k].(map[string]any); ok && ziel == nil {
					ziel = kennung(p["target"])
				}
			}
			if textFeld(x, "stance") == "hostile" && x["id"] != nil {
				feind := strings.ToLower(textFeld(x, "name"))
				if name != "" && feind == name || feind != "" && strings.Contains(worte, " "+feind+" ") || strings.Contains(worte, fmt.Sprintf(" %v ", x["id"])) {
					ziel = x["id"]
				}
				for _, w := range inWorte(feind) {
					if teils == nil && len([]rune(w)) > 3 && strings.Contains(worte, " "+w+" ") {
						teils = x["id"]
					}
				}
				if km, ok := x["distance"].(float64); ok && (naechster == nil || km < abstandKm) {
					naechster, abstandKm = x["id"], km
				}
			}
			for _, e := range x {
				suche(e)
			}
		}
	}
	for _, s := range []string{ereignis, raw} {
		var doc any
		if json.Unmarshal([]byte(strings.TrimSpace(s)), &doc) == nil {
			suche(doc)
		}
	}
	if ziel != nil {
		return ziel, true
	}
	if teils != nil {
		return teils, true
	}
	return naechster, false
}

func kennung(v any) any {
	switch x := v.(type) {
	case float64:
		if x > 0 {
			return x
		}
	case map[string]any:
		return kennung(x["id"])
	}
	return nil
}

// ---------- Das richtige Befehlswort ----------

// befehlswoerter: Wovon der Satz handelt. Trifft genau eines zu, muss auch der
// Befehl des Modells dazu passen.
// kommHer steht fuer dock an der Station des Spielers oder follow.
const (
	kommHer = "herkommen"
	// anDieArbeit steht fuer die Arbeit, die ein Schiff zuletzt von allein tat.
	anDieArbeit = "arbeit"
)

var befehlswoerter = []struct {
	re     *regexp.Regexp
	befehl string
}{
	{regexp.MustCompile(`(?i)\bfolg(?:e|t|en|st)? (?:mir|uns)\b|\b(?:mir|uns) (?:beide |alle |bitte |mal )*folgen\b|\bfollow (?:me|us)\b`), "follow"},
	{regexp.MustCompile(`(?i)beschütz\w* (?:mich|uns)|(?:mich|uns) (?:be)?schützen|begleite?t? mich|\b(?:protect|escort) me\b`), "protect"},
	{regexp.MustCompile(`(?i)halt\w* die stellung|position halten|\banhalten\b|\bhalt\w* an\b|\bbleib\w* (?:stehen|dort|da|wo)\b|\bhold (?:your )?position\b`), "hold"},
	{regexp.MustCompile(`(?i)reparier|zur reparatur|\brepair\b`), "repair"},
	{regexp.MustCompile(`(?i)munition|raketen (?:nach|auf)|\brearm\b`), "rearm"},
	{regexp.MustCompile(`(?i)handelsroute|auto-?handel|(?:wieder|weiter|selbst) handeln|trade route|auto-?trade`), "auto_trade"},
	{regexp.MustCompile(`(?i)\b(?:zum|im|in den|wieder|weiter|auf) (?:auto-?)?bergbau\b|\bbergbau (?:mach|betreib)|schürf|auto-?mine\b`), "auto_mine"},
	{regexp.MustCompile(`(?i)patrouill|\bpatrol\b`), "patrol"},
	{regexp.MustCompile(`(?i)zur(?:ück)? (?:zur )?basis|rückzug|\bretreat\b|back to (?:the )?base`), "retreat"},
	{regexp.MustCompile(`(?i)\ban die arbeit\b|wieder arbeiten|arbeit (?:wieder )?aufnehmen|geld (?:machen|verdienen|ranschaffen)|verdien(?:e|t)? (?:mir |uns |mal |bitte |etwas |ein bisschen )*geld|back to work|(?:make|earn) (?:me )?money`), anDieArbeit},
	{reHerkommen, kommHer},
	{regexp.MustCompile(`(?i)abbau|angreif|greif|\battack\b|\bkauf|verkauf|\bbuy\b|\bsell\b|sammel|collect|mission|andock|\bdock\b`), ""},
}

// richtigesWort berichtigt den Befehl, wenn das Modell zum Beispiel auf „wieder
// auf die Handelsroute“ mit fly_to antwortet.
func (c *Controller) richtigesWort(args map[string]any) bool {
	gewaehlt := strings.ToLower(textFeld(args, "order"))
	if gewaehlt == "repair" && reModul.MatchString(c.frage) {
		args["order"] = "repair_modules" // „Reparier dein Triebwerk“ meint nicht die Huelle
		return true
	}
	if !flottenBefehle[gewaehlt] && c.deut == nil {
		return false
	}
	soll := c.vorhaben()
	if soll == "" || soll == kommHer || soll == anDieArbeit || soll == gewaehlt || strings.HasPrefix(gewaehlt, soll+"_") {
		return false
	}
	for _, k := range []string{"sector", "station", "target", "x", "y", "z"} {
		delete(args, k)
	}
	args["order"] = soll
	return true
}

// ---------- Nachplappern ----------

// nachgeplappert: Kleine Modelle antworten auf eine neue Frage gern Wort fuer
// Wort mit einem alten Spruch. Einmal pro Ereignis wird dann neu gefragt.
func (c *Controller) nachgeplappert(antwort *provider.Response) bool {
	if c.neuGedacht {
		return false
	}
	texte := []string{antwort.Text}
	for _, tc := range antwort.ToolCalls {
		if strings.EqualFold(tc.Name, "say") {
			texte = append(texte, sayRohtext(tc.Arguments))
		}
	}
	for _, t := range texte {
		norm := NormalisiereText(t)
		if len([]rune(norm)) <= 30 {
			continue
		}
		for _, spruch := range c.letzteSprueche {
			alt := NormalisiereText(spruch.text)
			if len([]rune(alt)) <= 30 {
				continue // „Verstanden.“ darf immer wieder kommen
			}
			if strings.HasPrefix(norm, alt) || strings.HasPrefix(alt, norm) {
				c.neuGedacht = true
				return true
			}
		}
	}
	return false
}

// gewohnteArbeit: womit ein Schiff zuletzt von allein Geld verdient hat. Das
// Bordbuch merkt es sich, solange es zu sehen war, sonst verraet es der Name.
func (b *bordbuch) gewohnteArbeit(s map[string]any) string {
	if a := b.arbeit[fmt.Sprint(s["id"])]; a != "" {
		return a
	}
	if a := arbeitAus(fmt.Sprint(s["name"])); a != "" {
		return a
	}
	for _, art := range schiffsgruppen {
		if art.schiff.MatchString(textFeld(s, "name")) {
			return art.befehl // „Miner 1“
		}
	}
	return "continue"
}

func arbeitAus(text string) string {
	for _, a := range arbeiten {
		if a.re.MatchString(text) {
			return a.befehl
		}
	}
	return ""
}

var arbeiten = []struct {
	re     *regexp.Regexp
	befehl string
}{
	{regexp.MustCompile(`(?i)auto-?h(?:a|ä)nd|auto-?trad`), "auto_trade"},
	{regexp.MustCompile(`(?i)auto-?(?:bergbau|min(?:e|ing|er))`), "auto_mine"},
	{regexp.MustCompile(`(?i)auto-?(?:bergung|salvag)`), "auto_salvage"},
}
