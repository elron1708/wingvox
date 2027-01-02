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
)

// Ein Auftrag ohne Auftragsbrett beginnt im Spiel sofort („let a person offer it
// first“). Der Storyteller fragt selten vorher, und der Spieler hatte ploetzlich
// Auftraege, die er nie wollte. Darum bietet ihn die Figur, von der er kommt, erst
// an, mit „Annehmen“ und „Ablehnen“. Angelegt wird er nach dem Ja.

const (
	angebotSekunden = 180 // so lange wartet das Spiel auf die Antwort
	angebotGilt     = 6 * time.Minute
)

type auftragsangebot struct {
	auftrag   map[string]any // die Aktion mission, fertig geprueft
	frage     map[string]any // call oder message an den Spieler
	nachricht string         // Nummer im Spiel, leer: noch nicht zugestellt
	seit      time.Time
}

var (
	reAngebotNein = regexp.MustCompile(`(?i)\b(?:nein|nicht|keine?n?|ablehn\w*|lehne|sp[aä]ter|no|not|don't|decline|later)\b|in time`)
	reAngebotJa   = regexp.MustCompile(`(?i)\b(?:ja|jo|jawohl|klar|gerne?|okay|ok|mach\w*|nehme?|annehm\w*|angenommen|einverstanden|yes|yeah|sure|accept\w*|deal)\b`)
	reStationsamt = regexp.MustCompile(`^st\d+_\w+$`) // „st222_dock“: Leute einer Station
)

func (b *missionsbuch) angebotOffen(jetzt time.Time) bool {
	return b.angebot != nil && b.angebot.nachricht != "" && jetzt.Sub(b.angebot.seit) < angebotGilt
}

// anbieter sucht die Figur, von der ein Auftrag kommt.
func (c *Controller) anbieter(a map[string]any, sprecher string) string {
	for _, wer := range []string{textFeld(a, "person"), textFeld(a, "giver"), sprecher, c.erz.missionen.sprecher} {
		f := c.erz.findeFigur(wer)
		if wer == "" || c.istKollege(wer) || f != nil && f.stumm {
			continue
		}
		if f != nil && f.schluessel != "" {
			return f.schluessel
		}
		if reStationsamt.MatchString(wer) || wer == textFeld(a, "person") || wer == sprecher {
			return wer
		}
	}
	return c.erz.missionen.ortskraft() // Auftraege kommen von Menschen, nicht von „Auftragsangebot“
}

// figurDerSzene: Eine Figur entsteht oft erst in derselben Szene. Der Auftrag
// nennt dann ihren Namen, das Spiel kennt aber nur ihren Schluessel.
func figurDerSzene(szene []any, wer string) string {
	for _, el := range szene {
		if a, _ := el.(map[string]any); a != nil && strings.EqualFold(textFeld(a, "do"), "person") && wer != "" &&
			(strings.EqualFold(textFeld(a, "name"), wer) || strings.EqualFold(textFeld(a, "key"), strings.TrimPrefix(wer, "@"))) {
			return textFeld(a, "key")
		}
	}
	return ""
}

// alsAngebot: Statt eines neuen Auftrags funkt die Figur, von der er kommt, den
// Spieler an, erzaehlt worum es geht und fragt ihn.
func (c *Controller) alsAngebot(gut []any, jetzt time.Time) []any {
	b := &c.erz.missionen
	nr, rede := -1, -1
	for i, el := range gut {
		a, _ := el.(map[string]any)
		switch do := strings.ToLower(textFeld(a, "do")); {
		case neueMission(a) && a["board"] == nil: // am Brett waehlt der Spieler selbst
			nr = i
		case (do == "call" || do == "message") && textFeld(a, "text") != "":
			rede = i
			if p := textFeld(a, "person"); p != "" {
				b.sprecher = p
			}
		}
	}
	if nr < 0 {
		return gut
	}
	a := gut[nr].(map[string]any)
	titel := textFeld(a, "title")
	if b.gilt(titel, jetzt) { // der Spieler hat schon Ja gesagt, nur das Spiel lehnte ab
		b.zugesagt = ""
		return gut
	}
	frage, worte := map[string]any{"do": "call"}, textFeld(a, "text", "brief", "briefing", "description")
	sprecher := ""
	if rede >= 0 {
		sprecher = textFeld(gut[rede].(map[string]any), "person")
	}
	wer := figurDerSzene(gut, textFeld(a, "person"))
	if wer == "" {
		wer = c.anbieter(a, sprecher)
	}
	if strings.Contains(wer, " ") && c.erz.findeFigur(wer) == nil {
		wer = sprecher // ein Name, den das Spiel nicht kennt
	}
	if rede >= 0 && wer != "" && wer == sprecher {
		// Sie spricht in dieser Szene ohnehin: ein Funkspruch statt zweier.
		frage = kopie(gut[rede].(map[string]any))
		worte = textFeld(frage, "text")
	} else {
		rede = -1
	}
	if wer != "" {
		frage["person"] = wer
	} else {
		frage["do"], frage["from"] = "message", c.t("Auftragsangebot")
	}
	text := ganzeSaetze(worte, 320)
	credits := 0.0
	if r, _ := a["reward"].(map[string]any); r != nil {
		credits, _ = zahl(r["credits"])
	}
	if credits > 0 {
		text += " " + c.t(angebotMitLohn[c.erz.regie.laune(c.erz.regie.runde, len(angebotMitLohn))], int(credits))
	} else {
		text += " " + c.t(angebotOhneLohn[c.erz.regie.laune(c.erz.regie.runde, len(angebotOhneLohn))])
	}
	if strings.HasSuffix(strings.TrimSpace(worte), "?") { // gefragt hat sie schon selbst
		if i := strings.LastIndex(strings.TrimSpace(text), ". "); credits > 0 && i > 0 {
			text = text[:i+1]
		} else if credits <= 0 {
			text = worte
		}
	}
	frage["text"], frage["open"] = strings.TrimSpace(text), true
	frage["choices"], frage["seconds"] = []any{c.t("Annehmen"), c.t("Ablehnen")}, float64(angebotSekunden)
	if jetzt.Before(b.anrufAb) {
		frage = c.alsNachricht(frage)
	}
	b.angebot = &auftragsangebot{auftrag: a, frage: frage, seit: jetzt}
	b.bemerkt = append(b.bemerkt, c.t("„%s“ ist noch nicht angelegt. Wingvox fragt den Spieler erst, ob er ihn annimmt. Sprich bis dahin nicht davon, als liefe er schon.", titel))
	neu := make([]any, 0, len(gut))
	for i, el := range gut {
		switch i {
		case nr:
			neu = append(neu, frage)
		case rede:
		default:
			neu = append(neu, el)
		}
	}
	return neu
}

// zugestellt liest die Nummer des Angebots aus der Antwort des Spiels.
func (b *missionsbuch) zugestellt(args map[string]any, ergebnis string) bool {
	var doc struct {
		Results []map[string]any `json:"results"`
	}
	_ = json.Unmarshal([]byte(strings.TrimSpace(ergebnis)), &doc)
	for i, el := range alsListe(args["actions"]) {
		a, _ := el.(map[string]any)
		if a != nil && textFeld(a, "text") == textFeld(b.angebot.frage, "text") && i < len(doc.Results) && doc.Results[i]["ok"] == true {
			b.angebot.nachricht = nummer(doc.Results[i]["message"])
			return true
		}
	}
	return false
}

// stattAnruf: Nimmt das Spiel gerade keinen Anruf an, geht derselbe Text gleich als
// Nachricht hinaus. Der gefuehrte Storyteller schrieb sonst dreimal denselben Satz.
func (c *Controller) stattAnruf(ctx context.Context, tool mcp.Tool, args map[string]any, ergebnis string) (string, bool) {
	liste, _ := args["actions"].([]any)
	if !c.istLokal() || len(liste) != 1 || !reAnrufpause.MatchString(ergebnis) {
		return "", false
	}
	ruf, _ := liste[0].(map[string]any)
	if textFeld(ruf, "do") != "call" {
		return "", false
	}
	c.missionsHinweis(ergebnis) // merkt sich, ab wann wieder ein Anruf geht
	neu := map[string]any{"actions": []any{c.alsNachricht(kopie(ruf))}}
	res, err := c.host.CallTool(ctx, tool.Name, neu)
	if err != nil || res == nil || res.IsError || istAbsage(res.Text()) {
		return "", false
	}
	c.merkeSzene(neu, res.Text())
	return res.Text(), true
}

const anrufGeduld = 30 // Sekunden

// bringeAngebot sorgt dafuer, dass die Frage ankommt: Nimmt das Spiel keinen
// Anruf an, kommt sie als Nachricht. true: Sie kam erst im zweiten Anlauf an.
func (c *Controller) bringeAngebot(ctx context.Context, tool mcp.Tool, args map[string]any, ergebnis string) bool {
	b := &c.erz.missionen
	if b.angebot == nil || b.angebot.nachricht != "" || b.zugestellt(args, ergebnis) {
		return false
	}
	// Ein Anruf faellt auf, eine Nachricht uebersieht man leicht: Darf er gleich
	// durchkommen, wartet er so lange.
	if m := reAnrufpause.FindStringSubmatch(ergebnis); m != nil {
		if sek, _ := strconv.Atoi(m[1]); sek <= anrufGeduld {
			select {
			case <-ctx.Done():
				return false
			case <-time.After(time.Duration(sek+1) * nachholTakt):
			}
			if res, err := c.host.CallTool(ctx, tool.Name, args); err == nil && res != nil && b.zugestellt(args, res.Text()) {
				return true
			}
		}
	}
	brief := c.alsNachricht(kopie(b.angebot.frage))
	ohne := kopie(brief)
	delete(ohne, "person")
	if textFeld(ohne, "from") == "" {
		ohne["from"] = c.t("Auftragsangebot")
	}
	for _, versuch := range []map[string]any{brief, ohne} {
		b.angebot.frage = versuch
		neu := map[string]any{"actions": []any{versuch}}
		if res, err := c.host.CallTool(ctx, tool.Name, neu); err == nil && res != nil && b.zugestellt(neu, res.Text()) {
			c.protokoll("info", c.t("Das Auftragsangebot kam als Nachricht: „%s“.", textFeld(b.angebot.auftrag, "title")))
			return true
		}
	}
	b.angebot = nil // kam nicht an, der naechste Versuch darf neu fragen
	return false
}

// beantworteAngebot legt den Auftrag nach dem Ja des Spielers an. erledigt ist
// wahr, wenn das Modell dazu nichts mehr sagen muss.
func (c *Controller) beantworteAngebot(ctx context.Context, tools []mcp.Tool, raw string, jetzt time.Time) (erledigt bool) {
	b := &c.erz.missionen
	if b.angebot == nil || b.angebot.nachricht == "" {
		return false
	}
	var doc struct {
		Events []map[string]any `json:"events"`
	}
	_ = json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc)
	for _, ev := range doc.Events {
		wahl, gewaehlt := zahl(ev["choice"])
		person := textFeld(ev, "person")
		meint := nummer(ev["message"]) == b.angebot.nachricht || !gewaehlt && person != "" && person == textFeld(b.angebot.frage, "person")
		if textFeld(ev, "event") != "answered" || !meint {
			continue
		}
		auftrag, antwort := b.angebot.auftrag, textFeld(ev, "answer")
		nein := reAngebotNein.MatchString(antwort)
		ja := gewaehlt && wahl == 1 || !gewaehlt && !nein && reAngebotJa.MatchString(antwort)
		if !gewaehlt && !ja && !nein {
			b.angebot.seit = jetzt // „Erzähl mir mehr“: Die Figur antwortet, das Angebot bleibt
			return false
		}
		titel := textFeld(auftrag, "title")
		b.angebot = nil
		act, da := FindeTool(tools, "act")
		if !ja || !da {
			b.takt.zuletzt = jetzt // nicht gleich den naechsten hinterher
			c.protokoll("info", c.t("Auftrag des Storytellers nicht angenommen: „%s“.", titel))
			return false
		}
		args := map[string]any{"actions": []any{auftrag}}
		res, err := c.host.CallTool(ctx, act.Name, args)
		if err != nil || res == nil || res.IsError || istAbsage(res.Text()) {
			grund := fmt.Sprint(err)
			if res != nil {
				grund = res.Text()
			}
			c.protokoll("info", c.t("Das Spiel hat den Auftrag „%s“ abgelehnt: %s", titel, kurzText(grund, 200)))
			b.zugesagt, b.zugesagtSeit = titel, jetzt
			b.nachtrag = c.t("Der Spieler hat „%s“ angenommen, aber das Spiel lehnte den Auftrag so ab: %s Schick ihn jetzt verbessert mit mission, ohne noch einmal zu fragen.", titel, KuerzeText(grund, 400)) + c.regieHinweis(args, grund)
			return false
		}
		b.takt.merkeAngelegt(args, res.Text())
		b.merkeZiel(args, res.Text())
		b.nachtrag = strings.TrimSpace(c.regieHinweis(args, res.Text()))
		if c.crew != nil {
			c.crew.merke(crewAngenommen+titel, c.cfg.BegleiterName, jetzt)
		}
		c.erz.regie.gekaempft = c.erz.regie.letzte == "jagd"
		c.protokoll("info", c.t("Du hast den Auftrag „%s“ angenommen.", titel))
		return len(doc.Events) == 1 // den Beginn meldet das Spiel gleich selbst
	}
	return false
}

// ohneAuftraege nimmt neue Auftraege aus einer vorbereiteten Szene: Sie begaennen
// beim Abspielen, ohne dass der Spieler gefragt wird.
func (c *Controller) ohneAuftraege(szene map[string]any) {
	for _, k := range []string{"do_these", "otherwise"} {
		liste, ok := szene[k].([]any)
		if !ok {
			continue
		}
		gut := make([]any, 0, len(liste))
		for _, el := range liste {
			if a, _ := el.(map[string]any); a != nil && neueMission(a) && a["board"] == nil {
				c.erz.missionen.bemerkt = append(c.erz.missionen.bemerkt, c.t("„%s“ gehört nicht in eine Szene: Der Spieler soll jeden Auftrag erst annehmen. Gib ihn direkt mit mission.", textFeld(a, "title")))
				continue
			}
			gut = append(gut, el)
		}
		szene[k] = gut
	}
}

// Immer „Auftrag „…“, Belohnung … Interesse?“ klang nach Automat. Den Titel
// zeigt das Spiel nach dem Annehmen.
var (
	angebotMitLohn = []string{
		"Dafür gibt es %d Credits. Machst du das?",
		"%d Credits sind für dich drin. Bist du dabei?",
		"Das ist uns %d Credits wert. Kann ich auf dich zählen?",
		"Ich kann dir %d Credits zahlen. Übernimmst du das?",
	}
	angebotOhneLohn = []string{"Machst du das?", "Bist du dabei?", "Kann ich auf dich zählen?", "Übernimmst du das?"}
)
