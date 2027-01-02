package companion

import (
	"cmp"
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
	"galaxyspar/internal/provider"
)

// Manche Befehle brauchen eine Angabe, die erst nachgesehen werden muss: welches
// Modul, welcher Auftrag. Wingvox holt die Liste aus dem Spiel, das Modell zeigt
// nur noch auf den passenden Eintrag.

var brauchtAuswahl = map[string]bool{"fit_module": true, "take_mission": true, "do_mission": true, "sell": true}

// mitAuswahl gibt so einen Befehl weiter. ok ist false, wenn dafuer etwas fehlt.
func kannDanach(tools []mcp.Tool) bool {
	tool, da := FindeTool(tools, "order")
	if !da {
		return false
	}
	schema, _ := leseSchema(tool)
	_, hat := schema.Properties["after"]
	return hat
}

func (c *Controller) mitAuswahl(ctx context.Context, tools []mcp.Tool, wort, was string, schiffe []map[string]any) (gut, absagen []string, ok bool) {
	if len(schiffe) == 0 {
		return nil, nil, false
	}
	switch wort {
	case "fit_module":
		for _, s := range schiffe {
			args, grund := c.waehleModul(ctx, tools, s, was)
			if grund == "" {
				grund = c.gibSpielBefehl(ctx, tools, args)
			}
			if grund != "" {
				absagen = append(absagen, fmt.Sprintf("%v: %s", s["name"], grund))
			} else {
				gut = append(gut, fmt.Sprintf("%v (%v)", s["name"], args["module"]))
			}
		}
		return gut, absagen, true
	case "sell":
		menge := strings.ToLower(c.frage) // was das Modell als Menge nennt, ist oft geraten
		for _, s := range c.buch.mitKennung() {
			menge = strings.ReplaceAll(menge, strings.ToLower(textFeld(s, "name")), "") // „Autohändler 1“ ist keine Menge
		}
		if reZahl.MatchString(menge) || reMengenwort.MatchString(c.frage) {
			return nil, nil, false // eine bestimmte Menge liest das Modell heraus
		}
		for _, s := range schiffe {
			verkauft, grund := c.verkaufeLadung(ctx, tools, s, c.frage+" "+was)
			switch {
			case verkauft != "":
				// Ein Bergbauschiff graebt danach weiter, sonst steht es leer herum.
				if arbeit := arbeitAus(textFeld(s, "order")); arbeit != "" && kannDanach(tools) && c.gibSpielBefehl(ctx, tools, map[string]any{"order": arbeit, "ship": s["id"], "after": true}) == "" {
					verkauft += ", " + c.t("danach geht die Arbeit weiter")
				}
				gut = append(gut, fmt.Sprintf("%v (%s)", s["name"], verkauft))
			case grund != "":
				absagen = append(absagen, fmt.Sprintf("%v: %s", s["name"], grund))
			default:
				return gut, absagen, len(gut) > 0
			}
		}
		return gut, absagen, true
	case "take_mission", "do_mission":
		args, titel, grund := c.waehleAuftrag(ctx, tools, wort, was, schiffe)
		if grund == "" {
			grund = c.gibSpielBefehl(ctx, tools, args)
		}
		if grund != "" {
			return nil, []string{grund}, true
		}
		name := c.t("Schiff %v", args["ship"])
		for _, s := range c.buch.mitKennung() {
			if fmt.Sprint(s["id"]) == fmt.Sprint(args["ship"]) {
				name = textFeld(s, "name")
			}
		}
		if _, grund = c.fliegeWeiter(ctx, tools, nummer(args["id"]), time.Now()); grund != "" {
			absagen = []string{c.t("%s hat den Auftrag, fliegt ihn aber noch nicht: %s", name, grund)}
			if f := c.fluege[nummer(args["id"])]; f != nil {
				f.gesagt = true
			}
		}
		return []string{name + " („" + titel + "“)"}, absagen, true
	}
	return nil, nil, false
}

// gibSpielBefehl schickt einen fertigen Befehl. Zurueck kommt der Grund, wenn
// das Spiel ihn ablehnt.
func (c *Controller) gibSpielBefehl(ctx context.Context, tools []mcp.Tool, args map[string]any) string {
	roh, _ := json.Marshal(args)
	if id := nummer(args["ship"]); !c.eigenerZug && c.geflohen[id] != (time.Time{}) && time.Since(c.geflohen[id]) < rueckzugPause {
		c.bleibt[id] = time.Now() // er schickt es trotz der Feinde los, dann gilt sein Wort
	}
	if !c.eigenerZug {
		if c.spielerWort == nil {
			c.spielerWort = map[string]time.Time{}
		}
		c.spielerWort[nummer(args["ship"])] = time.Now()
	}
	c.spielFehler, c.festerBefehl = "", true
	defer func() { c.festerBefehl = false }()
	if !c.befehlGescheitert(c.fuehreToolAus(ctx, provider.ToolCall{ID: "auto-order", Name: "order", Arguments: string(roh)}, tools, nil)) {
		return ""
	}
	if grund := c.lesbarerGrund(strings.TrimSpace(c.spielFehler)); grund != "" {
		return KuerzeText(grund, 200)
	}
	return c.t("Das Spiel hat das gerade abgelehnt.")
}

const maxAuswahlText = 6000

func (c *Controller) waehleModul(ctx context.Context, tools []mcp.Tool, schiff map[string]any, was string) (args map[string]any, grund string) {
	fehlt := c.t("Hier gibt es dafür kein passendes Modul. Das Schiff muss an einer Station mit Modulhändler angedockt sein.")
	tool, ok := FindeTool(tools, "options")
	if !ok {
		return nil, fehlt
	}
	res, err := c.host.CallTool(ctx, tool.Name, map[string]any{"about": "modules", "ship": schiff["id"]})
	if err != nil || res == nil || res.IsError {
		return nil, fehlt
	}
	liste := KuerzeText(schlankesJSON(res.Text()), maxAuswahlText)
	schema := json.RawMessage(`{"type":"object","properties":{"slot":{"type":"string"},"module":{"type":"string"}},"required":["slot","module"]}`)
	system := c.t("Das ist die Modulliste eines Raumschiffs: seine Plätze (slot), was darin steckt, und was der Händler dafür hat. Wähle, was der Spieler will. Schreib slot und module genau so ab, wie sie in der Liste stehen. Hat der Händler nichts Passendes, lass beide leer.")
	var wahl struct{ Slot, Module string }
	antwort := c.kurzeAnfrage(ctx, "modul", system, liste+"\n\n"+c.t("Der Spieler sagt: „%s“", KuerzeText(c.frage+" "+was, 400)), schema, 80)
	if json.Unmarshal([]byte(antwort), &wahl) != nil || wahl.Slot == "" || wahl.Module == "" ||
		!strings.Contains(liste, wahl.Slot) || !strings.Contains(liste, wahl.Module) {
		return nil, fehlt
	}
	return map[string]any{"order": "fit_module", "ship": schiff["id"], "slot": wahl.Slot, "module": wahl.Module}, ""
}

var reAuftragsnummer = regexp.MustCompile(`(?i)\b(?:nummer|nr\.?|number|no\.?|id) ?(\d+)\b`)

func (c *Controller) waehleAuftrag(ctx context.Context, tools []mcp.Tool, wort, was string, schiffe []map[string]any) (args map[string]any, titel, grund string) {
	tool, ok := FindeTool(tools, "missions")
	if !ok {
		return nil, "", c.t("Ich komme gerade nicht an die Auftragsliste.")
	}
	res, err := c.host.CallTool(ctx, tool.Name, map[string]any{})
	if err != nil || res == nil || res.IsError {
		return nil, "", c.t("Ich komme gerade nicht an die Auftragsliste.")
	}
	var doc struct {
		Missions struct {
			Active, Offers, Boards []map[string]any
		} `json:"missions"`
	}
	_ = json.Unmarshal([]byte(res.Text()), &doc)
	if n := reAuftragsnummer.FindStringSubmatch(c.frage); n != nil {
		nummer, _ := strconv.Atoi(n[1])
		args = map[string]any{"order": wort, "id": nummer, "ship": schiffe[0]["id"]}
		titel = c.t("Auftrag %d", nummer)
		for art, menge := range map[string][]map[string]any{"take_mission": doc.Missions.Offers, "do_mission": doc.Missions.Active} {
			for _, m := range menge {
				if fmt.Sprint(m["id"]) == n[1] {
					args["order"], titel = art, KuerzeText(textFeld(m, "title"), titelLang)
				}
			}
		}
		return args, titel, "" // ob es geht, sagt das Spiel
	}
	liste := doc.Missions.Offers
	if wort == "do_mission" {
		liste = doc.Missions.Active
	} else {
		// Was das genannte Schiff gerade annehmen kann, steht zuerst.
		slices.SortStableFunc(liste, func(a, b map[string]any) int {
			rang := func(m map[string]any) int {
				switch {
				case m["can_take_now"] == true && fmt.Sprint(m["take_with_ship"]) == fmt.Sprint(schiffe[0]["id"]):
					return 0
				case m["can_take_now"] == true:
					return 1
				}
				return 2
			}
			return rang(a) - rang(b)
		})
	}
	if len(liste) == 0 {
		return nil, "", c.t("Dafür gibt es gerade keinen Auftrag.")
	}
	liste = liste[:min(12, len(liste))]
	nr := 1
	if len(liste) > 1 {
		orte := map[string]string{}
		for _, b := range doc.Missions.Boards {
			orte[fmt.Sprint(b["station"])] = textFeld(b, "sector_name")
		}
		text := ""
		for i, m := range liste {
			text += fmt.Sprintf("%d. %s, %s, %s, %s, %s\n", i+1, textFeld(m, "title"), textFeld(m, "kind"), textFeld(m, "difficulty"), textFeld(m, "reward"), orte[fmt.Sprint(m["board"])])
		}
		schema := json.RawMessage(fmt.Sprintf(`{"type":"object","properties":{"nummer":{"type":"integer","minimum":0,"maximum":%d}},"required":["nummer"]}`, len(liste)))
		var wahl struct{ Nummer int }
		system := c.t("Wähle aus der Auftragsliste den Auftrag, den der Spieler meint. Nennt er keinen bestimmten, nimm den mit dem besten Lohn. Passt keiner, nenne 0.")
		antwort := c.kurzeAnfrage(ctx, "auftrag", system, text+"\n"+c.t("Der Spieler sagt: „%s“", KuerzeText(c.frage+" "+was, 400)), schema, 30)
		if json.Unmarshal([]byte(antwort), &wahl) != nil || wahl.Nummer < 1 || wahl.Nummer > len(liste) {
			return nil, "", c.t("Dafür gibt es gerade keinen Auftrag.")
		}
		nr = wahl.Nummer
	}
	m := liste[nr-1]
	titel = KuerzeText(textFeld(m, "title"), titelLang)
	if m["can_take_now"] == false {
		grund = textFeld(m, "why_not")
		if grund == "" {
			grund = c.t("Den Auftrag „%s“ kann gerade keines meiner Schiffe annehmen.", titel)
		}
		return nil, titel, grund
	}
	schiff := schiffe[0]["id"]
	if wort == "take_mission" && m["take_with_ship"] != nil && len(c.buch.beimNamen(c.frage)) == 0 {
		schiff = m["take_with_ship"]
	}
	return map[string]any{"order": wort, "id": m["id"], "ship": schiff}, titel, ""
}

// marktlage beantwortet, wo sich eine Ware am besten kaufen oder verkaufen laesst.
func (c *Controller) marktlage(ctx context.Context, tools []mcp.Tool) string {
	ware := c.genannteWare(c.frage)
	tool, ok := FindeTool(tools, "market")
	if ware == "" || !ok {
		return ""
	}
	res, err := c.host.CallTool(ctx, tool.Name, map[string]any{"ware": ware})
	if err != nil || res == nil || res.IsError {
		return ""
	}
	if _, fehler := mcpFehlerAusText(res.Text()); fehler {
		return ""
	}
	kauft := reWillKaufen.MatchString(c.frage) && !reVerkaufsfrage.MatchString(c.frage) && !reErloes.MatchString(c.frage)
	liste := c.preisliste(res.Text(), kauft)
	if liste == "" {
		return ""
	}
	if kauft {
		return c.t("Am billigsten kauft der Spieler %s hier:", c.wareName(ware)) + liste
	}
	return c.t("Am meisten Geld bekommt der Spieler für %s hier:", c.wareName(ware)) + liste
}

var (
	reErloes     = regexp.MustCompile(`(?i)\bfür\b.*\b(?:am meisten|mehr|geld|credits)\b|\bam meisten (?:für|geld)\b|\bmost for\b`)
	reWillKaufen = regexp.MustCompile(`(?i)kauf|günstig|billig|\bbuy\b|cheap|(?:be|her)komm|wo krieg`)
	reAnkauf     = regexp.MustCompile(`(?i)bought|buyer|buys|demand|sell_to`) // hier nimmt die Station die Ware ab
	reVerkauf    = regexp.MustCompile(`(?i)sold|seller|sells|offer|suppl|buy_from`)
)

// preisliste macht aus der Marktantwort drei Zeilen, nach dem Preis geordnet.
// Aus rohen Listen liest ein kleines Modell den falschen Preis ab.
func (c *Controller) preisliste(raw string, kauft bool) string {
	type angebot struct {
		ort   string
		preis float64
	}
	var passend, alle []angebot
	gesucht := reAnkauf
	if kauft {
		gesucht = reVerkauf
	}
	var suche func(v any, liste string)
	suche = func(v any, liste string) {
		switch x := v.(type) {
		case []any:
			for _, e := range x {
				suche(e, liste)
			}
		case map[string]any:
			ort := textFeld(x, "name", "station_name", "station")
			if s := textFeld(x, "sector_name"); s != "" && ort != "" {
				ort += c.t(", Sektor %s", s)
			}
			for _, k := range sortierteFelder(x) {
				if preis, ok := x[k].(float64); ok && ort != "" && strings.Contains(strings.ToLower(k), "price") {
					a := angebot{ort, preis}
					alle = append(alle, a)
					if gesucht.MatchString(liste) {
						passend = append(passend, a)
					}
					break
				}
			}
			for _, k := range sortierteFelder(x) {
				suche(x[k], k)
			}
		}
	}
	var doc any
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return ""
	}
	suche(doc, "")
	if len(passend) > 0 {
		alle = passend
	}
	slices.SortStableFunc(alle, func(a, b angebot) int {
		if kauft {
			return cmp.Compare(a.preis, b.preis)
		}
		return cmp.Compare(b.preis, a.preis)
	})
	if len(alle) == 0 {
		return ""
	}
	// Der Beste steht ausdruecklich da, sonst nennt das Modell manchmal den letzten.
	text := " " + alle[0].ort + ", " + c.t("%s Credits je Stück", c.tausender(alle[0].preis)) + "."
	if len(alle) > 1 {
		text += "\n" + c.t("Schlechter ist der Preis dort:")
	}
	for _, a := range alle[1:min(3, len(alle))] {
		text += "\n- " + a.ort + ": " + c.t("%s Credits je Stück", c.tausender(a.preis))
	}
	return text
}

// genannteWare findet die Ware, von der die Rede ist, auch in „Schildkomponente“.
func (c *Controller) genannteWare(text string) string {
	satz := " " + strings.Join(inWorte(text), " ")
	beste, laenge := "", 0
	pruefe := func(schluessel, name string) {
		n := strings.Join(inWorte(name), " ")
		if len(n) > 5 {
			n = strings.TrimRight(n, "en") // Mehrzahl und Fall
		} else {
			n += " "
		}
		if len(n) > laenge && strings.Contains(satz+" ", " "+n) {
			beste, laenge = schluessel, len(n)
		}
	}
	for k, n := range warenDeutsch {
		pruefe(k, n)
		pruefe(k, strings.ReplaceAll(k, "_", " "))
	}
	for k, n := range c.buch.waren {
		pruefe(k, n)
	}
	return beste
}

func sortierteFelder(m map[string]any) []string {
	felder := make([]string, 0, len(m))
	for k := range m {
		felder = append(felder, k)
	}
	sort.Strings(felder)
	return felder
}
