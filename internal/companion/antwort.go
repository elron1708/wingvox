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

// Auf manche Fragen gibt es genau eine richtige Antwort. Die schreibt Wingvox
// selbst, das kleine Modell gibt ihr hoechstens noch seinen Klang.

var (
	reRestzeit      = regexp.MustCompile(`(?i)\bzeit\b|zeitlimit|\bminuten\b|\bwie lange\b|time (?:left|limit)|\bhow long\b|\bminutes\b`)
	reHandbuchwort  = regexp.MustCompile(`(?i)handbuch|hilfetext|handbook|manual`)
	reUeberblick    = regexp.MustCompile(`(?i)\bmach(?:en|t|st)?\b|\btreib\w*|\btun\b|\bläuft\b|\blaufen\b|bericht|status|\bstand\b|\bwo (?:sind|stecken)\b|\bdoing\b|report|\bwhere are\b`)
	reHatGehandelt  = regexp.MustCompile(`(?i)\b(?:hat|hast|habt|haben) (?:er|sie|es|du|ihr|\S*händler\S*)\b|\bdid (?:he|she|it|you|they)\b`)
	reDerAndere     = regexp.MustCompile(`(?i)\b(?:(?:der|die|das) andere|de[nm] anderen)\b|\bthe other (?:one|trader|miner|ship)\b`)
	reSelbstFliegen = regexp.MustCompile(`(?i)steuer|flieg|lenk|\bfly\b|\bsteer\b|\bpilot\b`)
	rePause         = regexp.MustCompile(`(?i)\bmacht? (?:\p{L}+ ){0,2}(?:pause|halt|stopp?|schluss)\b|\btake a break\b`)
	reNurBildschirm = regexp.MustCompile(`(?i)bildschirm|screen|grau|gr[ae]y|knopf|button|taste`)
	reIchHabe       = regexp.MustCompile(`(?i)^\W*(?:aber |nein,? |doch,? )?(?:ich (?:hab|habe|hatte)|i (?:have|had)|i've)\b`)
	reNichtsGesagt  = regexp.MustCompile(`(?i)\bich hab\w* (?:\w+ ){0,3}nichts? gesagt\b|\bi (?:didn't say anything|said nothing)\b`)

	rePlauschEinladung = regexp.MustCompile(`(?i)\b(?:gehen|trinken|feiern|essen) wir\b|\b(?:lass|lasst) uns (?:\w+ ){0,4}(?:trinken|feiern|essen)\b|\b(?:bier|kaffee|drink|beer|coffee)\b.*\?`)
)

// fertigeAntwort ist leer, wenn das Modell die Antwort aus den Tatsachen suchen muss.
func (c *Controller) fertigeAntwort(ctx context.Context, tools []mcp.Tool, thema string) string {
	if zweiFragen(c.frage) != nil {
		return ""
	}
	selbst := ""
	if thema == "missions" && !reNeuerJob.MatchString(c.frage) {
		selbst = c.auftragsAntwort(ctx, tools)
	}
	if selbst == "" {
		selbst = c.warumStehtEs(ctx, tools)
	}
	if selbst == "" {
		selbst = c.stationsort(ctx, tools)
	}
	switch {
	case selbst != "":
		return selbst
	case thema == "why":
		return c.geschehen.text
	case thema == "shipyard" && !reKannMan.MatchString(c.frage):
		if text := c.bauAuskunft(ctx, tools); text != "" {
			return text
		}
		return c.t("Dazu bekomme ich gerade nichts vom Spiel, darum rate ich lieber nicht.")
	case thema == "missions" && reRestzeit.MatchString(c.frage) && !reNeuerJob.MatchString(c.frage):
		return c.restzeiten(ctx, tools)
	case thema == "profit" && !reKannMan.MatchString(c.frage), (thema != "game" || reHatGehandelt.MatchString(c.frage)) && reGeschaeft.MatchString(c.frage) && !reKannMan.MatchString(c.frage):
		text := c.gewinnAuskunft(ctx, tools)
		if text == "" {
			text = c.t("Dazu bekomme ich gerade keine Zahlen vom Spiel. Du findest sie auf der Seite Imperium im Reiter Finanzen.")
		}
		c.frischeLage(ctx, tools)
		if c.fremderBericht() == "" && len(c.ziele()) == 1 {
			text += " " + c.t("Ich sehe nur, was gerade läuft: %s", c.berichtUeber(c.ziele()))
		}
		return text
	case reKannstDu.MatchString(c.frage) && c.meintEigenes() && reSelbstFliegen.MatchString(c.frage) && c.gefuehrteNamen() != "":
		return c.t("Dein eigenes Schiff fliegst nur du. Befehle gebe ich an: %s.", c.gefuehrteNamen())
	case thema == "own" && !reWerVonEuch.MatchString(c.frage) && reLaderaum.MatchString(c.frage) && !reFassung.MatchString(c.frage) && !reKannMan.MatchString(c.frage):
		c.frischeLage(ctx, tools)
		ladung, da := c.buch.spieler["cargo"].(map[string]any)
		if !da {
			return ""
		}
		text := c.t("Dein Laderaum ist leer.")
		if waren := c.ladungsText(ladung); waren != "" {
			text = c.t("Du hast geladen: %s.", waren)
		}
		return text + " " + c.t("Wie viel noch hineinpasst, zeigt mir das Spiel nicht, das steht in der Schiffsinfo.")
	case thema == "me" && reAufruesten.MatchString(c.frage) && !reWoWie.MatchString(c.frage) && !reWarumNicht.MatchString(c.frage) && !rePreisfrage.MatchString(c.frage):
		if namen := c.gefuehrteNamen(); namen != "" && slices.ContainsFunc(c.befehlsarten(tools), func(a befehlsart) bool { return a.wort == "fit_module" }) {
			return c.t("Ja, ich kann deine Schiffe aufrüsten: %s. Das Schiff muss dafür an einer Station mit Modulhändler angedockt sein. Sag mir nur, welches Schiff welches Modul bekommen soll.", namen)
		}
	}
	return ""
}

// fragtNachJobs: „Was steht hier an Jobs an?“ meint das Missionsbrett.
func (c *Controller) fragtNachJobs() bool {
	return istFrage(c.frage) && reAuftragswort.MatchString(c.frage) && !reNurBildschirm.MatchString(c.frage)
}

// sollenPausieren: „Ihr zwei Händler, macht mal Pause“ haelt ein kleines Modell
// leicht fuer Plauderei. Nur wenn er damit Schiffe anspricht.
func (c *Controller) sollenPausieren() []map[string]any {
	if !rePause.MatchString(c.frage) || istFrage(c.frage) || reVerneint.MatchString(c.frage) {
		return nil
	}
	if s := c.buch.beimNamen(c.frage); len(s) > 0 {
		return s
	}
	for i := range schiffsgruppen {
		if art := &schiffsgruppen[i]; art.schiff.MatchString(c.frage) {
			return c.schiffeDerArt(art)
		}
	}
	return nil
}

// derAndere: „Und was macht der andere Händler?“ meint das Schiff gleicher Art,
// ueber das gerade nicht gesprochen wurde. nil, wenn es nicht genau eines ist.
func (c *Controller) derAndere() map[string]any {
	if c.besprochen == "" || !reDerAndere.MatchString(c.frage) || len(c.buch.beimNamen(c.frage)) > 0 {
		return nil
	}
	schiffe := c.gefuehrteListe()
	i := slices.IndexFunc(schiffe, func(s map[string]any) bool { return fmt.Sprint(s["id"]) == c.besprochen })
	if i < 0 {
		return nil
	}
	eines := schiffe[i]
	schiffe = slices.Delete(slices.Clone(schiffe), i, i+1)
	if len(schiffe) > 1 {
		schiffe = slices.DeleteFunc(schiffe, func(s map[string]any) bool {
			return grundname(textFeld(s, "name")) != grundname(textFeld(eines, "name"))
		})
	}
	if len(schiffe) != 1 {
		return nil
	}
	return schiffe[0]
}

// restzeiten nennt nur die Zeit. Zwischen Ziel, Lohn und Ware findet ein kleines
// Modell sie oft nicht.
func (c *Controller) restzeiten(ctx context.Context, tools []mcp.Tool) string {
	tool, ok := FindeTool(tools, "missions")
	if !ok {
		return ""
	}
	res, err := c.host.CallTool(ctx, tool.Name, map[string]any{})
	if err != nil || res == nil || res.IsError {
		return ""
	}
	var doc struct {
		Missions *struct {
			Active []map[string]any `json:"active"`
		} `json:"missions"`
	}
	if json.Unmarshal([]byte(res.Text()), &doc) != nil || doc.Missions == nil {
		return ""
	}
	if len(doc.Missions.Active) == 0 {
		return c.t("Du hast gerade keinen Auftrag angenommen.")
	}
	var saetze []string
	for _, a := range doc.Missions.Active[:min(4, len(doc.Missions.Active))] {
		titel := KuerzeText(textFeld(a, "title"), titelLang)
		switch rest, _ := a["seconds_left"].(float64); {
		case rest <= 0:
			saetze = append(saetze, c.t("Der Auftrag „%s“ hat kein Zeitlimit.", titel))
		case rest < 120:
			saetze = append(saetze, c.t("Für den Auftrag „%s“ hast du noch %.0f Sekunden!", titel, rest))
		default:
			saetze = append(saetze, c.t("Für den Auftrag „%s“ hast du noch etwa %.0f Minuten.", titel, rest/60))
		}
	}
	return strings.Join(saetze, " ")
}

// inSeinerArt: Nur wenn der Spieler einen Charakter festgelegt hat, formuliert
// das Modell um. Sonst kommt die Antwort sofort.
func (c *Controller) inSeinerArt(ctx context.Context, text string) string {
	if c.wesen == "" {
		return text
	}
	return c.redeInRolle(ctx, text, c.t("Das ist deine Antwort an ihn: „%s“\nSag ihm genau das in deiner Art. Lass nichts weg und erfinde nichts dazu.", text))
}

// ueberblick nennt die Schiffe, wenn der Spieler nach mehreren zugleich fragt.
// Bei vielen Schiffen waehlt das Modell weiter selbst aus.
func (c *Controller) ueberblick(fakten string) string {
	if !reUeberblick.MatchString(c.frage) || c.meintEigenes() {
		return ""
	}
	var namen []string
	for _, s := range c.gefuehrteListe() {
		if name := textFeld(s, "name"); strings.Contains(fakten, name+" ") {
			namen = append(namen, name)
		}
	}
	if len(namen) < 2 || len(namen) > 4 || strings.Count(fakten, "\n")+1 > len(namen)+1 {
		return ""
	}
	return strings.Join(namen, ", ")
}

func (c *Controller) redeUeberAlle(ctx context.Context, sicher, namen string) string {
	alle := c.buch.beimNamen(namen)
	text := c.redeInRolle(ctx, sicher, c.t("Das tun seine Schiffe gerade:\n%s\nSag ihm zu jedem Schiff in einem kurzen Satz, was es tut: %s. Lass keines weg. Danach nichts mehr.", sicher, namen))
	da := c.buch.beimNamen(text)
	for _, s := range alle {
		if !slices.ContainsFunc(da, func(d map[string]any) bool { return fmt.Sprint(d["id"]) == fmt.Sprint(s["id"]) }) {
			c.protokoll("info", c.t("Der Satz des Modells passte nicht (%s), Wingvox sagt die Tatsachen selbst.", c.t("lässt ein Schiff weg")))
			return ganzeSaetze(reZeilenende.ReplaceAllString(sicher, " "), 600)
		}
	}
	return text
}
