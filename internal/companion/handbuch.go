package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/wissen"
)

// Das Handbuch passt nicht in das Gedaechtnis eines kleinen Modells. Wingvox
// liest es beim Verbinden einmal ganz. Zu einer Frage sieht das Modell erst nur
// das Inhaltsverzeichnis, nennt die passende Seite und liest dann nur diese.

func (c *Controller) liesHandbuch(ctx context.Context, tool mcp.Tool) []wissen.Seite {
	hole := func(args map[string]any) string {
		res, err := c.host.CallTool(ctx, tool.Name, args)
		if err != nil || res == nil || res.IsError {
			return ""
		}
		if _, fehler := mcpFehlerAusText(res.Text()); fehler {
			return ""
		}
		return res.Text()
	}
	kapitel, menues := wissen.LiesUebersicht(hole(map[string]any{}))
	var seiten []wissen.Seite
	for _, k := range kapitel {
		if ctx.Err() != nil {
			return nil
		}
		seiten = append(seiten, wissen.LiesSeiten(hole(map[string]any{"topic": k}))...)
	}
	if len(seiten) > 0 && menues.Text != "" {
		seiten = append(seiten, menues)
	}
	if len(seiten) > 0 {
		seiten = append(seiten, wissen.Tipps(c.spracheJetzt())...)
	}
	return seiten
}

const maxSeitenText = 900

// ausDemHandbuch liefert die Tatsachen zu einer Frage nach dem Spiel.
func (c *Controller) ausDemHandbuch(ctx context.Context, tools []mcp.Tool) string {
	if text := c.handbuchText(ctx, tools); text != "" {
		return text
	}
	return c.t("Dazu steht im Handbuch des Spiels nichts Passendes.")
}

// handbuchText ist leer, wenn keine Seite passt.
func (c *Controller) handbuchText(ctx context.Context, tools []mcp.Tool) string {
	frage := c.frage
	if c.deut != nil {
		frage += " " + c.deut.sinn // dort sind Hoerfehler schon berichtigt
	}
	text := ""
	if len(c.seiten) > 0 {
		var teile []string
		offen := slices.DeleteFunc(slices.Clone(c.seiten), func(s wissen.Seite) bool { return slices.Contains(c.gelesen, s) })
		seiten := c.waehleSeiten(ctx, offen, frage)
		for _, s := range wissen.Stichwortseiten(offen, frage) {
			if len(seiten) < 3 && !slices.Contains(seiten, s) {
				seiten = append(seiten, s)
			}
		}
		// „Siehe nächste Seite“: Die gehoert dann dazu.
		for _, s := range slices.Clone(seiten) {
			i := slices.Index(c.seiten, s) + 1
			if reNaechsteSeite.MatchString(s.Text) && i < len(c.seiten) && !slices.Contains(seiten, c.seiten[i]) {
				seiten = append(seiten, c.seiten[i])
			}
		}
		c.gelesen = append(c.gelesen, seiten...)
		for _, s := range seiten {
			teile = append(teile, s.Titel+":\n"+reNaechsteSeite.ReplaceAllString(s.Zeilen(frage, maxSeitenText), ""))
		}
		if tasten := wissen.Tasten(c.seiten); len(tasten) > 0 && reTastenfrage.MatchString(c.frage) {
			teile = append(teile, c.t("Alle Tasten")+":\n"+strings.Join(tasten, "\n"))
		}
		rest := slices.DeleteFunc(slices.Clone(offen), func(s wissen.Seite) bool { return slices.Contains(seiten, s) })
		if stellen := wissen.Stellen(rest, frage, 2); len(stellen) > 0 {
			teile = append(teile, c.t("Weitere Stellen")+":\n"+strings.Join(stellen, "\n"))
		}
		text = strings.Join(teile, "\n")
	} else if tool, ok := FindeTool(tools, "handbook"); ok {
		if res, err := c.host.CallTool(ctx, tool.Name, wissen.HandbuchSuchArgumente(tool.InputSchema, wissen.Suchbegriffe(frage))); err == nil && res != nil && !res.IsError {
			text = wissen.PassendeStellen(res.Text(), frage, 4)
		}
	}
	if text == "" {
		return ""
	}
	if rePreisfrage.MatchString(c.frage) && !reEinstellen.MatchString(c.frage) {
		text += "\n" + c.t("Preise zeigt das Spiel den Begleitern hier nicht, sie stehen an der Station auf der jeweiligen Seite.")
	}
	return text
}

// waehleSeiten laesst das Modell im Inhaltsverzeichnis nachsehen.
func (c *Controller) waehleSeiten(ctx context.Context, seiten []wissen.Seite, frage string) (out []wissen.Seite) {
	var liste strings.Builder
	worte := wissen.Stichworte(seiten, 5)
	for i, s := range seiten {
		fmt.Fprintf(&liste, "%d. %s", i+1, s.Name())
		if worte[i] != "" {
			fmt.Fprintf(&liste, " (%s)", worte[i])
		}
		liste.WriteString("\n")
	}
	system := c.t("Das ist das Inhaltsverzeichnis des Handbuchs zum Weltraumspiel Galaxy Unwritten. Nenne die Nummer der Seite, auf der die Antwort auf die Frage des Spielers steht, die beste zuerst, höchstens zwei. Passt keine, nenne 0.") + "\n\n" + liste.String()
	schema := json.RawMessage(fmt.Sprintf(`{"type":"object","properties":{"seiten":{"type":"array","minItems":1,"maxItems":2,"items":{"type":"integer","minimum":0,"maximum":%d}}},"required":["seiten"]}`, len(seiten)))
	var wahl struct {
		Seiten []int `json:"seiten"`
	}
	if json.Unmarshal([]byte(c.kurzeAnfrage(ctx, "handbuchseite", system, c.t("Frage: %s", KuerzeText(frage, 400)), schema, 40)), &wahl) != nil {
		return nil
	}
	da := map[int]bool{0: true}
	for _, n := range wahl.Seiten {
		if n > len(seiten) || n < 0 || da[n] {
			continue
		}
		da[n] = true
		out = append(out, seiten[n-1])
	}
	return out
}

var reEinstellen = regexp.MustCompile(`(?i)(?:änder|anpass|festleg|leg\w* ich|\bchange\b|\bset\b)|einstell|\bstell\w*\b|festleg|\bset\b`)

// nenntSache: Wenigstens eines der Hauptwoerter aus der Frage muss im Text stehen.
func nenntSache(text, frage string) bool {
	text = strings.ToLower(text)
	sachen := 0
	for i, w := range strings.Fields(frage) {
		w = strings.Trim(w, ".,!?„“\"")
		r := []rune(w)
		if i == 0 || len(r) < 4 || !unicode.IsUpper(r[0]) {
			continue
		}
		sachen++
		if strings.Contains(text, strings.ToLower(string(r[:min(len(r), 7)]))) {
			return true
		}
	}
	return sachen == 0
}

// belegt fragt nach, ob ein „Nein“ wirklich im Text steht.
func (c *Controller) belegt(ctx context.Context, fakten, antwort string) bool {
	if !nenntSache(fakten, c.frage) {
		return false // „Kann ich auf Planeten landen?“, und im Text steht nichts von Planeten
	}
	schema := json.RawMessage(`{"type":"object","properties":{"stelle":{"type":"string"},"belegt":{"type":"boolean"}},"required":["stelle","belegt"]}`)
	var urteil struct {
		Belegt bool `json:"belegt"`
	}
	roh := c.kurzeAnfrage(ctx, "nachpruefen", c.t("Prüfe streng, ob die Antwort im Text steht. stelle: der Satz aus dem Text, der sie belegt, sonst leer. belegt: nur true, wenn dieser Satz genau das sagt."),
		c.t("Text:\n%s\n\nFrage: %s\nAntwort: %s", fakten, KuerzeText(c.frage, 200), antwort), schema, 120)
	return json.Unmarshal([]byte(roh), &urteil) == nil && urteil.Belegt
}

var (
	reJaNein   = regexp.MustCompile(`(?i)^(?:\S+ )?(?:kann|darf|könnte|gibt'?s?|can|is there)\b`)
	reGibtKein = regexp.MustCompile(`(?i)\bes gibt (?:hier |im Spiel )?kein|\bthere (?:is|are) no\b`)
)

var reTastenfrage = regexp.MustCompile(`(?i)\b(?:tasten?\w*|tastatur\w*|knopf|knöpfe\w*|kürzel|drück\w*|keys?|button|hotkey\w*|press)\b`)

var reNaechsteSeite = regexp.MustCompile(`(?i)[:,;]?\s*\(?(?:siehe|see)(?: die| the)? (?:nächste|next) (?:seite|page)\)?`)

var reStehtNicht = regexp.MustCompile(`(?i)\bsteh\w* (?:\w+ ){0,3}nicht|nicht (?:angegeben|beschrieben|genannt|erwähnt|drin)|weiß ich (?:leider )?nicht|\b(?:not|isn't) (?:listed|described|mentioned|there|in here)\b`)

// beantworteSpielfrage schlaegt noch einmal nach, wenn die Antwort nicht auf den
// ersten Seiten stand.
func (c *Controller) beantworteSpielfrage(ctx context.Context, tools []mcp.Tool, fakten string, antworte func(string) string) (string, string) {
	antwort := antworte(fakten)
	if len(c.gelesen) > 0 && !reStehtNicht.MatchString(antwort) && reVerneint.MatchString(antwort) && !reVerneint.MatchString(fakten) {
		// Ein „geht nicht“, das auf der Seite nirgends steht, ist meist erfunden.
		antwort = antworte(fakten + "\n" + c.t("Auf der Seite wird nichts verneint. Sag, was dort steht, und behaupte nicht, dass etwas nicht geht."))
	}
	if len(c.gelesen) == 0 {
		return antwort, fakten
	}
	if len(c.gelesen) > 1 && antwort == vorgelesen(gesprochen(fakten)) {
		// Mehrere Seiten am Stueck vorzulesen hilft niemandem.
		return c.t("Dazu finde ich in den Hilfetexten nichts Sicheres."), fakten
	}
	if !reStehtNicht.MatchString(antwort) {
		if !(reNein.MatchString(antwort) || reKannMan.MatchString(c.frage) && reJaNein.MatchString(c.frage) || reGibtKein.MatchString(antwort)) || c.belegt(ctx, fakten, antwort) {
			return antwort, fakten
		}
		antwort = c.t("Dazu finde ich in den Hilfetexten nichts Sicheres.") // lieber zugeben als „geht nicht“ erfinden
	}
	mehr := c.handbuchText(ctx, tools)
	if mehr == "" {
		return antwort, fakten
	}
	c.protokoll("info", c.t("Stand nicht auf der ersten Seite, Wingvox schlägt noch einmal nach."))
	if zweite := antworte(mehr); !reStehtNicht.MatchString(zweite) && zweite != vorgelesen(gesprochen(mehr)) {
		return zweite, mehr
	}
	return antwort, fakten
}
