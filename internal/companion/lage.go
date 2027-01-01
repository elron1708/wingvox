package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// Die Lage fuer lokale Modelle: Das Spiel schickt zu jedem Ereignis die ganze
// Flotte und auf Nachfrage bis zu 18.000 Zeichen Umgebung. Roh gekuerzt fielen
// gerade die Befehle und die Stationen weg. Hier bleibt, was fuer Funk zaehlt.

// kurzesBrain ersetzt die lange BRAIN-Anleitung des Spiels.
const (
	kurzesBrainDe = "Du denkst mit: Ist der Spieler in Gefahr, hilf ihm mit protect oder attack. Ist ein Schiff schwer beschädigt, schick es zu repair. Steht eines ohne Arbeit da, gib ihm auto_mine oder auto_trade, je nachdem, was es kann. Ein Schiff, das schon das Richtige tut, bekommt keinen Befehl. Das Wort des Spielers geht immer vor."
	kurzesBrainEn = "You think for yourself: if the player is in danger, help with protect or attack. If a ship is badly damaged, send it to repair. If one is idle, give it auto_mine or auto_trade, whichever it can do. A ship that already does the right thing gets no order. The player's word always comes first."
)

// begleiterBriefing verdichtet die Antwort von take_pilot. Die Liste der
// erlaubten Befehle bleibt vollstaendig, auch nach einem Spiel-Update.
func begleiterBriefing(raw, sprache string) string {
	var doc map[string]any
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return ""
	}
	orders, _ := doc["orders"].([]any)
	if len(orders) == 0 {
		return ""
	}
	en := sprache == "en"
	wort := func(de, e string) string {
		if en {
			return e
		}
		return de
	}
	var b strings.Builder
	zeile := func(titel, text string) {
		if text != "" {
			b.WriteString(titel + ": " + text + "\n")
		}
	}
	zeile(wort("DEIN CHARAKTER (so sprichst und handelst du)", "YOUR CHARACTER (speak and act like this)"), textFeld(doc, "personality"))
	zeile(wort("SPRECHSTIL", "HOW YOU TALK"), KuerzeText(textFeld(doc, "how_to_talk"), 700))
	zeile(wort("VERGANGENHEIT DES SPIELERS (nie nacherzählen)", "THE PLAYER'S PAST (never retell it)"), KuerzeText(textFeld(doc, "players_own_past"), 300))
	if doc["how_to_think"] != nil {
		zeile("BRAIN", wort(kurzesBrainDe, kurzesBrainEn))
	}
	if hilfe := textFeld(doc, "how_to_help"); hilfe != "" {
		zeile(wort("HELFER-REGELN", "HOW TO HELP"), KuerzeText(hilfe, 900))
	}
	var befehle []string
	for _, o := range orders {
		m, ok := o.(map[string]any)
		if !ok {
			continue
		}
		z := textFeld(m, "order")
		if n := textFeld(m, "needs"); n != "" {
			z += " [" + KuerzeText(n, 70) + "]"
		}
		befehle = append(befehle, z+": "+KuerzeText(textFeld(m, "does"), 60))
	}
	b.WriteString(wort("BEFEHLE für order (ship = id deines Schiffs, in Klammern was noch nötig ist):\n", "ORDERS for order (ship = id of your ship, in brackets what else is needed):\n"))
	b.WriteString(strings.Join(befehle, "\n"))
	return b.String()
}

// klareFreigaben sagt einem kleinen Modell, was ein trust-Ereignis bedeutet.
// you_may_spend ist die Grenze fuer eigene Kaeufe, nicht das Geld des Spielers, und
// aus „entrusted“ wurde am Funk ein Auftrag.
func (c *Controller) klareFreigaben(doc map[string]any, raw string) string {
	geaendert := false
	for _, e := range alsListe(doc["events"]) {
		ev, ok := e.(map[string]any)
		if !ok {
			continue
		}
		if ev["you_may_spend"] != nil {
			delete(ev, "you_may_spend")
			geaendert = true
		}
		for feld, satz := range map[string]string{
			"entrusted":  "Der Spieler hat dir diese Schiffe anvertraut, du führst sie ab jetzt für ihn: %s.",
			"taken_back": "Der Spieler führt diese Schiffe wieder selbst, du führst sie nicht mehr: %s.",
		} {
			var namen []string
			for _, s := range alsListe(ev[feld]) {
				if m, ok := s.(map[string]any); ok && textFeld(m, "name") != "" {
					namen = append(namen, textFeld(m, "name"))
				}
			}
			if len(namen) > 0 {
				ev[feld] = c.t(satz, strings.Join(namen, ", "))
				geaendert = true
			}
		}
	}
	if b, err := json.Marshal(doc); geaendert && err == nil {
		return string(b)
	}
	return raw
}

// schlankesFunkereignis laesst weg, was ohnehin im Bordbuch steht.
func (c *Controller) schlankesFunkereignis(raw string) string {
	var doc map[string]any
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil || doc == nil {
		return raw
	}
	raw = c.klareFreigaben(doc, raw)
	_, hatSpieler := doc["player_ship"]
	events, ok := doc["events"].([]any)
	if !ok || len(events) == 0 {
		return raw
	}
	situation := false
	for _, e := range events {
		if ev, ok := e.(map[string]any); ok && (ev["your_ships"] != nil || ev["player"] != nil) {
			situation = true
		}
	}
	if !hatSpieler && !situation {
		return raw // anderes Format, lieber nichts weglassen
	}
	schlank := make([]any, 0, len(events))
	for _, e := range events {
		ev, ok := e.(map[string]any)
		if !ok {
			continue
		}
		kurz := map[string]any{}
		for k, v := range ev {
			switch k {
			case "your_ships", "ships_you_lead", "time", "line", "may_command", "mission_boards_in_reach", "mission_slots_free", "note":
				continue
			case "player":
				if p, ok := v.(map[string]any); ok && p["hostile_ships_near"] != nil && p["hostile_ships_near"] != 0.0 {
					kurz["hostile_ships_near"] = p["hostile_ships_near"]
				}
				continue
			case "missions":
				if liste := missionenKurz(v); liste != "" {
					kurz[k] = liste
				}
				continue
			}
			if feldGesetzt(v) {
				kurz[k] = v
			}
		}
		schlank = append(schlank, kurz)
	}
	out := map[string]any{"events": schlank}
	for _, k := range []string{"overheard", "containers", "if_unclear", "log"} {
		if v, ok := doc[k]; ok && feldGesetzt(v) {
			out[k] = v
		}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return raw
	}
	return string(b)
}

func missionenKurz(v any) string {
	liste, _ := v.([]any)
	var teile []string
	for _, e := range liste {
		m, ok := e.(map[string]any)
		if !ok {
			continue
		}
		z := textFeld(m, "title") + ": " + textFeld(m, "objective")
		if m["id"] != nil {
			z += fmt.Sprintf(" (id %v)", m["id"])
		}
		if r := textFeld(m, "reward"); r != "" {
			z += ", " + r
		}
		teile = append(teile, z)
	}
	return strings.Join(teile, "; ")
}

// lagebild fasst die Antwort von state zusammen: Auftraege, Stationen in der
// Naehe des Spielers und Feinde. Leer heisst: anderes Format, wie bisher kuerzen.
func (c *Controller) lagebild(raw, frage string) string {
	var doc struct {
		State map[string]any `json:"state"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil || doc.State == nil {
		return ""
	}
	var teile []string
	if m := missionenKurz(doc.State["missions"]); m != "" {
		teile = append(teile, c.t("Aufträge des Spielers: %s", KuerzeText(m, 400)))
	}
	orte, _ := doc.State["places"].([]any)
	var feinde, stationen []string
	klein := strings.ToLower(frage)
	for i, o := range orte {
		ort, ok := o.(map[string]any)
		if !ok {
			continue
		}
		schiffe, _ := ort["ships"].([]any)
		for _, s := range schiffe {
			m, ok := s.(map[string]any)
			if !ok {
				continue
			}
			feind := strings.EqualFold(textFeld(m, "stance"), "hostile")
			name := strings.ToLower(textFeld(m, "name"))
			if (feind && i == 0 || name != "" && textFeld(m, "stance") != "own" && strings.Contains(klein, name)) && len(feinde) < 6 {
				feinde = append(feinde, fmt.Sprintf("%v = id %v, %v km", m["name"], m["id"], m["distance"]))
			}
		}
		bahnhoefe, _ := ort["stations"].([]any)
		for _, s := range bahnhoefe {
			m, ok := s.(map[string]any)
			if !ok {
				continue
			}
			name := strings.ToLower(textFeld(m, "name"))
			if i == 0 && len(stationen) < 6 || name != "" && strings.Contains(klein, name) {
				stationen = append(stationen, fmt.Sprintf("%v = id %v, %v km", m["name"], m["id"], m["distance"]))
			}
		}
	}
	if len(stationen) > 0 {
		teile = append(teile, c.t("Stationen hier: %s", strings.Join(stationen, "; ")))
	}
	if len(feinde) > 0 {
		teile = append(teile, c.t("Feinde und genannte Schiffe: %s", strings.Join(feinde, "; ")))
	} else if reGefahrFrage.MatchString(frage) {
		teile = append(teile, c.t("Feindliche Schiffe beim Spieler: keine."))
	}
	if len(teile) == 0 {
		return " "
	}
	return strings.Join(teile, "\n")
}

// marktArgumente: Das Spiel nennt Preise nur zu einer Station oder Ware.
func (c *Controller) marktArgumente(tool mcp.Tool) (args map[string]any, sinnvoll bool) {
	schema, ok := leseSchema(tool)
	if !ok {
		return map[string]any{}, true
	}
	if _, hat := schema.Properties["station"]; !hat {
		return map[string]any{}, true
	}
	if id := c.buch.spieler["docked_at"]; id != nil {
		return map[string]any{"station": id}, true
	}
	return nil, false
}

var (
	// reHerkommen: Der Spieler ruft Schiffe zu sich.
	reHerkommen = regexp.MustCompile(`(?i)\b(?:zu mir|zu uns|hierher|hier ?her|nach hier|her zu|herkommen|komm(?:t|en)? her|zu meine[rm] (?:station|schiff|position|standort)|to me|come here|over here|to my (?:station|ship|position))\b`)
	reZuMir     = regexp.MustCompile(`(?i)\b(?:mir|mich|uns|me|us)\b`)
	reWitz      = regexp.MustCompile(`(?i)\bwitz|\bjoke`)
	reZuFuss    = regexp.MustCompile(`(?i)\b(eins|zwei|drei|vier|fünf|sechs|sieben|acht)\b`)
	zahlworte   = map[string]string{"eins": "1", "zwei": "2", "drei": "3", "vier": "4", "fünf": "5", "sechs": "6", "sieben": "7", "acht": "8"}
)

// folgeDemSpieler setzt bei „folge mir“ und „beschütz mich“ das Schiff des
// Spielers als Ziel ein und ergaenzt das eigene Schiff, wenn es klar ist.
func (c *Controller) folgeDemSpieler(tool mcp.Tool, args map[string]any) {
	schema, ok := leseSchema(tool)
	if !ok {
		return
	}
	if _, hat := schema.Properties["ship"]; hat && args["ship"] == nil {
		if z := c.ziele(); len(z) == 1 {
			args["ship"] = z[0]["id"]
		} else if len(z) == 0 && len(c.buch.schiffe) == 1 {
			for _, s := range c.buch.schiffe {
				args["ship"] = s["id"]
			}
		}
	}
	if _, hat := schema.Properties["target"]; !hat || c.buch.spieler["id"] == nil {
		return
	}
	befehl := strings.ToLower(textFeld(args, "order"))
	if _, hat := schema.Properties["station"]; hat && reHerkommen.MatchString(c.frage) && (befehl == "fly_to" || befehl == "dock" || befehl == "follow") {
		// „Komm zu mir“ endet nicht irgendwo im Sektor, sondern beim Spieler.
		for _, k := range []string{"sector", "x", "y", "z", "station", "target"} {
			delete(args, k)
		}
		if station, ok := fuehrendeZahl(c.buch.spieler["docked_at"]); ok {
			args["order"], args["station"] = "dock", station
		} else {
			args["order"], args["target"] = "follow", c.buch.spieler["id"]
		}
		return
	}
	if (befehl == "follow" || befehl == "protect") && (reZuMir.MatchString(c.frage) || args["target"] == nil || args["target"] == 0.0) {
		args["target"] = c.buch.spieler["id"]
	}
}

// fuehrendeZahl liest die Nummer aus 221 oder „221 Merialis-Handelsstation“.
func fuehrendeZahl(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, x > 0
	case string:
		erstes, _, _ := strings.Cut(strings.TrimSpace(x), " ")
		n, err := strconv.ParseFloat(erstes, 64)
		return n, err == nil && n > 0
	}
	return 0, false
}

// befehlsKennung ist fuer gleiche Befehle gleich, egal in welcher Reihenfolge
// die Felder kamen.
func befehlsKennung(args map[string]any) string {
	kern := map[string]any{}
	for k, v := range args {
		if k != "pilot" && v != nil {
			kern[k] = fmt.Sprint(v)
		}
	}
	b, _ := json.Marshal(kern) // sortiert die Schluessel
	return string(b)
}

// flottenBefehle gelten fuer jedes Schiff gleich. Kaufen, Missionen oder Umbauten
// gehoeren dagegen immer zu einem bestimmten Schiff.
var flottenBefehle = map[string]bool{"hold": true, "fly_to": true, "dock": true, "retreat": true, "follow": true, "protect": true,
	"protect_station": true, "repair": true, "rearm": true, "repair_modules": true, "continue": true, "patrol": true, "attack": true,
	"attack_station": true, "clear_area": true, "leave_fleet": true}

// reGemeinsam: „Magpie und Kestrel sollen beide …“ ist ein Befehl fuer beide.
var reGemeinsam = regexp.MustCompile(`(?i)\b(?:beide|beiden|sollen|both|ihr)\b`)

// ergaenzeFlotte gibt bei „alle meine Schiffe“ den Befehl auch denen, die das
// Modell vergessen hat.
func (c *Controller) ergaenzeFlotte(ctx context.Context, tools []mcp.Tool) {
	vorlage := c.zuletztBefohlen
	if vorlage == nil || !c.aktuelleAnfrageChat || !c.fuerAlleGenannten(vorlage) || nurVerbot(c.frage) || reBedingung.MatchString(c.frage) ||
		!flottenBefehle[strings.ToLower(textFeld(vorlage, "order"))] || vorlage["ship"] == nil {
		return
	}
	for _, s := range c.ziele() {
		if c.befohlen[fmt.Sprint(s["id"])] || fmt.Sprint(s["id"]) == fmt.Sprint(vorlage["target"]) || ctx.Err() != nil {
			continue
		}
		args := map[string]any{}
		for k, v := range vorlage {
			args[k] = v
		}
		args["ship"] = s["id"]
		b, err := json.Marshal(args)
		if err != nil {
			return
		}
		c.protokoll("info", c.t("%v hat noch gefehlt und bekommt denselben Befehl.", s["name"]))
		c.fuehreToolAus(ctx, provider.ToolCall{ID: "auto-order", Name: "order", Arguments: string(b)}, tools, nil)
		c.merkeBefohlen(map[string]any{"ship": s["id"]}) // auch nach einer Absage nicht endlos
	}
}

func (c *Controller) fuerAlleGenannten(vorlage map[string]any) bool {
	return reAlleSchiffe.MatchString(c.frage) ||
		reGemeinsam.MatchString(c.frage) && len(c.offeneSchiffe()) > 0 && c.vorhaben() == strings.ToLower(textFeld(vorlage, "order"))
}

// grundname macht aus „DU Magpie 1“ „magpie“ und aus „Autohändler 2“
// „autohändler“. So rufen Spieler ihre Schiffe.
func grundname(name string) string {
	bester := ""
	if kurz := ohneKlammer(name); kurz != "" {
		name = kurz // „Matrix (ex-AXM)“ ruft man „Matrix“
	}
	for _, w := range strings.Fields(strings.ToLower(name)) {
		if n := len([]rune(w)); n > 3 && n > len([]rune(bester)) && !regexp.MustCompile(`^\d+$`).MatchString(w) {
			bester = w
		}
	}
	return bester
}

var (
	reDieHaendler = regexp.MustCompile(`(?i)\b(?:die|beide|beiden|meine|unsere) (?:beiden |zwei )?händler\b`)
	reTheTraders  = regexp.MustCompile(`(?i)\b(?:the|my|our|both) (?:two )?traders\b`)
)

// beimRufnamen findet Schiffe ohne Kuerzel und Nummer. Passen mehrere, zaehlt
// nur die Mehrzahl („die Autohändler“, „beide Magpies“).
func (b *bordbuch) beimRufnamen(text string) []map[string]any {
	worte := map[string]bool{}
	for _, w := range inWorte(text) {
		worte[w] = true
	}
	var treffer []map[string]any
	mehrzahl := false
	for _, s := range b.schiffe {
		g := grundname(textFeld(s, "name"))
		if g == "" || s["id"] == nil {
			continue
		}
		// „die Händler“ meint die Autohändler.
		if reDieHaendler.MatchString(text) && strings.HasSuffix(g, "händler") || reTheTraders.MatchString(text) && strings.Contains(g, "trader") {
			mehrzahl = true
			treffer = append(treffer, s)
			continue
		}
		if andereNummer(text, textFeld(s, "name"), g) {
			continue // „Miner 2“ ist nicht Miner 1
		}
		if worte[g+"s"] || worte[g+"n"] {
			mehrzahl = true
		}
		if worte[g] || worte[g+"s"] || worte[g+"n"] {
			treffer = append(treffer, s)
			if regexp.MustCompile(`(?i)\b(?:die|beide|meine|unsere|both|the two) (?:beiden |zwei )?` + regexp.QuoteMeta(g) + `\b`).MatchString(text) {
				mehrzahl = true
			}
		}
	}
	if len(treffer) == 1 || mehrzahl {
		return nachKennung(treffer)
	}
	return nil
}

// missionsbrett fasst die Angebote zusammen. Roh ist die Liste zu lang fuer ein
// lokales Modell, und die Auftraege beim Spieler gingen darin unter.
func (c *Controller) missionsbrett(raw string) string {
	var doc struct {
		Missions struct {
			Active []map[string]any `json:"active"`
			Boards []map[string]any `json:"boards"`
			Offers []map[string]any `json:"offers"`
		} `json:"missions"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil || len(doc.Missions.Boards) == 0 {
		return ""
	}
	m := doc.Missions
	hier := func(b map[string]any) bool { return b["sector"] != nil && b["sector"] == c.buch.spieler["sector"] }
	sort.SliceStable(m.Boards, func(i, j int) bool { return hier(m.Boards[i]) && !hier(m.Boards[j]) })
	sort.SliceStable(m.Offers, func(i, j int) bool {
		a, _ := m.Offers[i]["reward_credits"].(float64)
		b, _ := m.Offers[j]["reward_credits"].(float64)
		return a > b
	})
	var zeilen []string
	for _, a := range m.Active {
		zeilen = append(zeilen, c.t("Schon angenommen: %s", c.laufenderAuftrag(a)))
	}
	for _, b := range m.Boards {
		ort := c.t("Aufträge am %s, Sektor %s", textFeld(b, "name"), textFeld(b, "sector_name"))
		if hier(b) {
			ort += c.t(" (hier beim Spieler)")
		}
		if b["docked_there"] != true {
			ort += c.t(", zum Annehmen dort andocken")
		}
		zeilen = append(zeilen, ort+":")
		n := 0
		for _, o := range m.Offers {
			if fmt.Sprint(o["board"]) != fmt.Sprint(b["station"]) || n == 4 {
				continue
			}
			n++
			z := fmt.Sprintf("- %s (id %v): %s, %s, %s", KuerzeText(textFeld(o, "title"), 110), o["id"], textFeld(o, "kind"), textFeld(o, "difficulty"), textFeld(o, "reward"))
			if o["can_take_now"] == false {
				z += c.t(", gerade nicht verfügbar")
			}
			zeilen = append(zeilen, z)
		}
	}
	text := KuerzeText(strings.Join(zeilen, "\n"), 1500)
	if reHierBeiMir.MatchString(c.frage) {
		text += "\n" + c.t("Der Spieler sucht einen Auftrag für sich, dort wo er gerade ist: Nenne nur einen von denen hier beim Spieler, mit Titel, Lohn und der Station, an der er ihn bekommt.")
	}
	return text
}

var reHierBeiMir = regexp.MustCompile(`(?i)\bhier\b|für mich|wo ich|in der nähe|\bhere\b|for me|near(?:by| me)|where i am`)
