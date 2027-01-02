package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// Auftraege des Storytellers aus der Cloud. In Dans Runde vom 30.12. standen
// sie ohne Ort im Missionsfenster (kein Wegpunkt, kein Autopilot), endeten nie
// oder wiederholten einen Auftrag, den er schon an einer Station angenommen hatte.
// Ein Schritt „task“ ist fuer das Spiel nur Text. Nur goto, dock, destroy und
// wait haben einen Ort und werden vom Spiel selbst geprueft.

type missionsbuch struct {
	orte    map[string]map[string]any // Name in Kleinbuchstaben: {"sector": 53} oder {"station": 411}
	laufend []spielauftrag            // von Stationen und Schiffen, nicht aus der Geschichte
	beendet []string                  // zuletzt aufgegeben, das Neueste hinten
	karte   bool                      // Karte und Auftraege sind einmal nachgesehen
	bemerkt []string                  // was Wingvox an der letzten Szene geaendert hat
	gefragt bool                      // schon einmal nach dem fehlenden Ort gefragt
	takt    missionstakt              // siehe missionstakt.go
	ziel    geschichtsziel            // siehe wegweiser.go

	anrufAb      time.Time // vorher nimmt das Spiel keinen ungefragten Anruf an
	brief        time.Time // letzte Nachricht einer Figur, siehe briefpause.go
	anlass       bool      // seitdem ist etwas geschehen, das eine neue verdient
	sprecher     string    // wer zuletzt fuer den Storyteller sprach
	zugesagt     string    // dazu hat der Spieler Ja gesagt, der Auftrag braucht nur eine Korrektur
	zugesagtSeit time.Time
	klassen      map[string][]string  // Schiffsklassen je Fraktion
	schluessel   []string             // Faeden und Notizen, die kein Spieler hoeren darf
	gesagt       map[string]time.Time // was Figuren zuletzt sagten
	geprueft     bool                 // das Modell hat den Auftrag schon einmal verbessern sollen
	nachtrag     string               // geht mit dem naechsten Ereignis ans Modell
	angebot      *auftragsangebot     // wartet auf das Ja des Spielers, siehe angebot.go
	hier         *float64             // Sektor des Spielers
	dock         float64              // Station, an der der Spieler liegt, 0: er fliegt
	antwortet    string               // wem der Spieler gerade geantwortet hat
	aemter       map[float64]float64  // Station -> Sektor, siehe amtssitz.go
	hilfeGefragt bool                 // die Figur hatte Schiffe versprochen, aber keine geschickt
}

type spielauftrag struct{ id, titel, schiff string }

const erkundungsDauer = 20 // Sekunden am Ziel, bis eine Untersuchung erledigt ist

var (
	reOrtNummer   = regexp.MustCompile(`(?i)^(sector|sektor|station)[\s:#]*(\d+)$`)
	reKartenzeile = regexp.MustCompile(`^(\d+)\s+(.+?)\s+\(`) // see map: „7 Omrel (Orden, 0 jumps) -> 14,16“
	reOrtKlammer  = regexp.MustCompile(`(?i)\((sector|sektor|station)[\s:#]*(\d+)\)\s*$`)
	reOrtName     = regexp.MustCompile(`(?i)^(sector|sektor|station)\s*:\s*(\D.*)$`)
	reErkunden    = regexp.MustCompile(`(?i)untersuch|erkund|scann|\bscan\b|überprüf|prüfe?\b|beobacht|auskundschaft|sieh dich|schau dich|investigat|explor|inspect|survey|observe|look around|check out`)
	reKampfwort   = regexp.MustCompile(`(?i)zerstör|vernicht|jag[et]?\b|bekämpf|besieg|abschieß|abwehr|verhinder|destroy|kill|hunt|defeat|fight|repel`)
	reGespraech   = regexp.MustCompile(`(?i)sprich|spreche|rede\b|reden\b|frag|verhand[el]|antwort|entscheid|überzeug|überrede|funk|talk|speak|ask\b|negotiat|answer|decid|choose|persuade|call`)
	reWortteil    = regexp.MustCompile(`[\p{L}]{4,}`)
	aktionsworte  = []string{"note", "thread", "person", "tag", "scene", "recap", "plan", "call", "message", "news", "mission", "mission_step", "spawn", "order", "rift"}
)

func zahl(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, x == math.Trunc(x)
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(x))
		return float64(n), err == nil
	}
	return 0, false
}

func ortsart(wort string) string {
	if strings.EqualFold(wort, "station") {
		return "station"
	}
	return "sector"
}

// ---------- Was der Storyteller vom Spiel erfaehrt ----------

func (b *missionsbuch) merkeOrt(art, name string, nummer any) {
	n, ok := zahl(nummer)
	name = strings.ToLower(strings.TrimSpace(name))
	if !ok || n < 0 || n == 0 && art != "sector" || len([]rune(name)) < 3 { // ein Sektor hat im Spiel die Nummer 0
		return
	}
	if b.orte == nil {
		b.orte = map[string]map[string]any{}
	}
	b.orte[name] = map[string]any{art: n}
}

// lerneOrte sammelt Namen und Nummern von Sektoren und Stationen.
func (b *missionsbuch) lerneOrte(v any, feld string) {
	switch x := v.(type) {
	case string:
		if m := reKartenzeile.FindStringSubmatch(x); m != nil && feld == "sectors" {
			b.merkeOrt("sector", m[2], m[1])
		}
	case []any:
		for _, el := range x {
			b.lerneOrte(el, feld)
		}
	case map[string]any:
		b.merkeOrt("sector", textFeld(x, "sector_name"), x["sector"])
		b.merkeOrt("station", textFeld(x, "station_name"), x["station"])
		b.merkeOrt("station", textFeld(x, "docked_at_name"), x["docked_at"])
		b.merkeAmt(x["station"], x["sector"])
		name := textFeld(x, "name")
		switch feld {
		case "sector", "sectors", "map":
			b.merkeOrt("sector", name, x["id"])
		case "station", "stations", "docked_at":
			b.merkeOrt("station", name, x["id"])
			b.merkeAmt(x["id"], x["sector"])
		case "gates":
			b.merkeOrt("sector", textFeld(x, "to_name", "name"), x["to"])
		case "events":
			if x["from"] != nil && x["ship"] == nil && x["station"] == nil && x["person"] == nil {
				b.merkeOrt("sector", name, x["sector"]) // der Spieler kam in einen neuen Sektor
			}
		}
		for k, el := range x {
			b.lerneOrte(el, k)
		}
	}
}

func eigeneMission(ev map[string]any) bool { return strings.HasPrefix(textFeld(ev, "mod"), "@story") }

// merkeMissionen fuehrt Buch, was der Spieler woanders angenommen hat.
func (b *missionsbuch) merkeMissionen(raw string) {
	var doc map[string]any
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return
	}
	b.lerneOrte(doc, "")
	b.merkeHier(doc)
	for _, el := range alsListe(doc["events"]) {
		ev, _ := el.(map[string]any)
		b.merkeZielstand(ev)
		b.merkeAnlass(ev)
		titel, typ := textFeld(ev, "title"), textFeld(ev, "event")
		if ev["mission"] == nil || titel == "" {
			continue
		}
		id := fmt.Sprint(ev["mission"])
		switch {
		case strings.Contains(typ, "accept"):
			if !eigeneMission(ev) {
				b.nimmAuf(ev, id, titel)
			}
		case strings.Contains(typ, "complet"), strings.Contains(typ, "fail"), strings.Contains(typ, "over"):
			b.laufend = slices.DeleteFunc(b.laufend, func(a spielauftrag) bool { return a.id == id })
			if strings.Contains(textFeld(ev, "reason", "why"), "given up") && !slices.Contains(b.beendet, titel) {
				b.beendet = append(b.beendet, titel)
				b.beendet = b.beendet[max(0, len(b.beendet)-3):]
			}
		}
	}
}

func (b *missionsbuch) nimmAuf(ev map[string]any, id, titel string) {
	if slices.ContainsFunc(b.laufend, func(a spielauftrag) bool { return a.id == id }) {
		return
	}
	wer, _ := ev["who"].(map[string]any)
	b.laufend = append(b.laufend, spielauftrag{id, titel, textFeld(wer, "title")})
}

var reVorbei = regexp.MustCompile(`(?i)complet|fail|given up|over|expired|cancel`)

// liesAuftraege liest die Antwort auf see missions: Auftraege, die schon vor
// dem Verbinden liefen.
func (b *missionsbuch) liesAuftraege(v any) {
	switch x := v.(type) {
	case []any:
		for _, el := range x {
			b.liesAuftraege(el)
		}
	case map[string]any:
		if ist := textFeld(x, "is"); x["board"] != nil || reVorbei.MatchString(ist) {
			return // haengt nur am Brett, oder ist laengst vorbei
		}
		id := x["mission"]
		if id == nil {
			id = x["id"]
		}
		if titel := textFeld(x, "title"); titel != "" && id != nil {
			if eigeneMission(x) && x["ended"] == nil {
				b.takt.beginnt(titel) // lief schon vor dem Verbinden
			}
			if !eigeneMission(x) && x["script_id"] == nil && x["ended"] == nil && x["tag"] == nil {
				b.nimmAuf(x, fmt.Sprint(id), titel)
			}
			return
		}
		for k, el := range x {
			switch k {
			case "over", "ended", "done", "failed", "offers", "offered_on_boards", "yours", "story":
			default:
				b.liesAuftraege(el)
			}
		}
	}
}

// siehNach holt einmal Karte und laufende Auftraege. Das kostet keine Anfrage an die KI.
func (c *Controller) siehNach(ctx context.Context, tools []mcp.Tool) {
	b := &c.erz.missionen
	see, da := FindeTool(tools, "see")
	if b.karte || !da {
		return
	}
	b.karte = true
	for _, args := range []map[string]any{{"what": "missions"}, {"what": "map", "jumps": 30}} {
		res, err := c.host.CallTool(ctx, see.Name, args)
		if err != nil || res == nil || res.IsError {
			continue
		}
		var doc map[string]any
		if json.Unmarshal([]byte(strings.TrimSpace(res.Text())), &doc) != nil || doc["ok"] == false {
			continue
		}
		if args["what"] == "missions" {
			b.liesAuftraege(doc)
		}
		b.lerneOrte(doc, "")
	}
}

// missionsLage steht bei jedem Ereignis: Das Spiel sagt dem Storyteller „none“,
// auch wenn der Spieler gerade einen Auftrag vom Missionsbrett fliegt.
// Seit dem Spielupdate vom 31.12. steht vor jeder Szene der Plan der ganzen
// Geschichte. Ohne ihn lehnte das Spiel alles ab, und Modelle ueber LiteRouter
// sahen sich endlos um, statt ihn zu schreiben (Meldung 26 auf GitHub).
func planFehlt(raw string) bool {
	return strings.Contains(raw, "the plan comes first") || strings.Contains(raw, "write the plan (plan)")
}

func (c *Controller) planHinweis() string {
	return c.t("Hinweis von Wingvox: Es fehlt der Plan der Geschichte. Schreib ihn jetzt als Erstes, mit act und einer einzigen Aktion: {\"do\":\"plan\", question, truth, cast [3 bis 5 Personen mit key, name, title, faction, female, age, nature, wants, hides, turns], chapters [3 bis 4 mit title, aim, turn, choice], endings}. Für Personen, die es schon gibt, nimm ihren key aus see faces. Alles andere kommt danach.")
}

func (c *Controller) missionsLage(ereignis string) string {
	b, text := &c.erz.missionen, ""
	if planFehlt(ereignis) {
		text = "\n" + c.planHinweis()
	}
	if b.nachtrag != "" {
		text, b.nachtrag = text+"\n"+c.t("Hinweis von Wingvox: %s", b.nachtrag), ""
	}
	if len(b.laufend) > 0 {
		var titel []string
		for _, a := range b.laufend {
			titel = append(titel, "„"+a.titel+"“")
		}
		text += "\n" + c.t("Von Wingvox: Diese Aufträge hat der Spieler schon woanders angenommen, sie gehören nicht dir: %s. Stelle keinen davon nach. Ein Auftrag von dir braucht einen anderen Inhalt.", strings.Join(titel, ", "))
	}
	if len(b.beendet) > 0 {
		text += "\n" + c.t("Von Wingvox: Diese Aufträge hat der Spieler abgebrochen: %s. Gib ihm keinen davon noch einmal, auch nicht unter anderem Namen.", "„"+strings.Join(b.beendet, "“, „")+"“")
	}
	var doc struct {
		Events []map[string]any `json:"events"`
	}
	_ = json.Unmarshal([]byte(strings.TrimSpace(ereignis)), &doc)
	for _, ev := range doc.Events {
		if ev["step"] != nil && ev["script_id"] != nil && eigeneMission(ev) {
			text += "\n" + c.t("Von Wingvox: Der Spieler hat einen Schritt deines Auftrags geschafft. Lass jetzt dort etwas geschehen, das er merkt (call, message oder spawn). Ist der nächste Schritt ein task, beende ihn danach mit mission_step.")
			break
		}
	}
	if len(b.takt.arten) > 0 && len(b.takt.offen) == 0 && b.angebot == nil && b.takt.wartet(time.Now()) == 0 {
		text += "\n" + c.t("Von Wingvox: Deine letzten Aufträge waren %s. Der nächste soll sich in Art und Ort davon unterscheiden und die Geschichte weiterbringen.", strings.Join(b.takt.arten, ", "))
	}
	return text
}

// ---------- Was der Storyteller ans Spiel schickt ----------

// alsAct: „note“ oder „mission“ als eigenes Werkzeug gerufen meint act mit dieser Aktion.
func (c *Controller) alsAct(tc provider.ToolCall) provider.ToolCall {
	do := strings.ToLower(strings.TrimSpace(tc.Name))
	args := argumentAlsMap(tc.Arguments)
	if !slices.Contains(aktionsworte, do) || args == nil || args["actions"] != nil {
		return tc
	}
	args["do"] = do
	if raw, err := json.Marshal(map[string]any{"actions": []any{args}}); err == nil {
		tc.Name, tc.Arguments = "act", string(raw)
	}
	return tc
}

// ort bringt eine Ortsangabe in die Form, die das Spiel versteht: „sector 49“
// und „sector:49“ sucht es sonst als Namen.
func (b *missionsbuch) ort(v any) any {
	switch x := v.(type) {
	case string:
		s := strings.TrimSpace(x)
		for _, re := range []*regexp.Regexp{reOrtNummer, reOrtKlammer} {
			if m := re.FindStringSubmatch(s); m != nil {
				n, _ := zahl(m[2])
				return map[string]any{ortsart(m[1]): n}
			}
		}
		if m := reOrtName.FindStringSubmatch(s); m != nil {
			return ortsart(m[1]) + ":" + strings.TrimSpace(m[2])
		}
		if o := b.orte[strings.ToLower(s)]; o != nil {
			return kopie(o)
		}
	case map[string]any:
		for _, k := range []string{"sector", "station"} {
			if x[k] == nil && x[k+"_id"] != nil {
				x[k] = x[k+"_id"]
				delete(x, k+"_id")
			}
			if innen, ok := x[k].(map[string]any); ok && innen["id"] != nil {
				x[k] = innen["id"]
			}
			if x[k] != nil {
				x[k] = b.nummer(k, x[k])
			}
		}
		if x["sector"] == nil && x["station"] == nil {
			if o := b.orte[strings.ToLower(textFeld(x, "name", "sector_name", "station_name"))]; o != nil {
				return kopie(o)
			}
			if art := textFeld(x, "type", "kind"); x["id"] != nil && (art == "sector" || art == "station") {
				return map[string]any{art: b.nummer(art, x["id"])}
			}
		}
	}
	return v
}

func kopie(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	return out
}

// nummer macht aus „sector:49“, „49“ oder einem bekannten Namen die Nummer.
func (b *missionsbuch) nummer(art string, v any) any {
	s, ok := v.(string)
	if !ok {
		return v
	}
	if n, ok := zahl(s); ok {
		return n
	}
	if m := reOrtName.FindStringSubmatch(strings.TrimSpace(s)); m != nil && ortsart(m[1]) == art {
		s = strings.TrimSpace(m[2])
	}
	if o, ok := b.ort(s).(map[string]any); ok && o[art] != nil {
		return o[art]
	}
	return s
}

// ortImText sucht den Ort, von dem ein Auftrag spricht. Der laengste Name gilt.
func (b *missionsbuch) ortImText(texte ...string) map[string]any {
	namen := make([]string, 0, len(b.orte))
	for n := range b.orte {
		namen = append(namen, n)
	}
	sort.Slice(namen, func(i, j int) bool {
		return len(namen[i]) > len(namen[j]) || len(namen[i]) == len(namen[j]) && namen[i] < namen[j]
	})
	for _, text := range texte {
		low := strings.ToLower(text)
		if m := regexp.MustCompile(`(?:sector|sektor|station)\s+(\d+)`).FindStringSubmatch(low); m != nil {
			n, _ := zahl(m[1])
			if strings.Contains(m[0], "station") {
				return map[string]any{"station": n}
			}
			return map[string]any{"sector": n}
		}
		for _, n := range namen {
			if regexp.MustCompile(`(?:^|[^\p{L}\p{N}])` + regexp.QuoteMeta(n) + `(?:$|[^\p{L}\p{N}])`).MatchString(low) {
				return kopie(b.orte[n])
			}
		}
	}
	return nil
}

func alsSchritte(v any) (out []map[string]any) {
	for _, s := range alsListe(v) {
		if m, ok := s.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return
}

// richteMission gibt jedem Auftrag einen Ort und ein Ende. behalten ist false,
// wenn es ihn beim Spieler schon gibt; fehlt nennt, was nur das Modell weiss.
func (c *Controller) richteMission(ctx context.Context, tools []mcp.Tool, a map[string]any) (behalten bool, fehlt string) {
	c.siehNach(ctx, tools)
	b := &c.erz.missionen
	titel, worum := textFeld(a, "title"), textFeld(a, "brief", "briefing", "text", "description")
	if f := b.schonAngenommen(titel, worum); f != "" {
		c.protokoll("info", c.t("Doppelter Auftrag verhindert: „%s“ fliegt der Spieler schon als „%s“.", titel, f))
		b.bemerkt = append(b.bemerkt, c.t("„%s“ wurde nicht angelegt: Der Spieler hat das schon als „%s“ angenommen. Gib ihm einen Auftrag mit anderem Inhalt oder warte, bis er fertig ist.", titel, f))
		return false, ""
	}
	schritte := alsSchritte(a["steps"])
	if len(schritte) == 0 {
		return true, ""
	}
	for _, s := range schritte {
		formeSchritt(s)
	}
	if warum := c.zuViel(titel, time.Now()); warum != "" && titel != "" {
		c.protokoll("info", c.t("Weiterer Auftrag des Storytellers zurückgehalten: „%s“.", titel))
		b.bemerkt = append(b.bemerkt, warum)
		return false, ""
	}
	neu := make([]any, 0, len(schritte)+1)
	amOrt := false
	var letzter any // dort spielt auch ein Schritt ohne eigenen Ort
	for _, s := range schritte {
		for _, k := range []string{"goto", "dock"} {
			if s[k] != nil {
				s[k], amOrt = b.ort(s[k]), true
				letzter = alsPlatz(k, s[k])
			}
		}
		if d, ok := s["destroy"].(map[string]any); ok {
			b.ort(d)
			amOrt = amOrt || d["sector"] != nil || d["station"] != nil
			if d["sector"] != nil {
				letzter = map[string]any{"sector": d["sector"]}
			}
		}
		aufgabe, istText := s["task"].(string)
		if !istText || s["goto"] != nil || s["dock"] != nil || s["destroy"] != nil {
			neu = append(neu, s)
			continue
		}
		eigener := map[string]any{}
		for _, k := range []string{"sector", "station", "x", "y"} {
			if s[k] != nil {
				eigener[k] = s[k]
				delete(s, k)
			}
		}
		var ziel any
		if len(eigener) > 0 {
			ziel = b.ort(eigener)
		}
		for _, k := range []string{"place", "at", "where"} {
			if s[k] != nil && ziel == nil {
				ziel = b.ort(s[k])
			}
			delete(s, k)
		}
		if !amOrt {
			if ziel == nil {
				if o := b.ortImText(aufgabe, textFeld(s, "text"), titel, worum); o != nil {
					ziel = o
				}
			}
			if ziel == nil && !b.gefragt {
				b.gefragt = true
				return true, c.t("Der Auftrag „%s“ hat keinen Ort: Ein task ist für das Spiel nur Text, ohne Wegpunkt und ohne Autopilot. Setze einen Schritt goto davor, zum Beispiel {\"goto\":{\"sector\":53}} oder {\"goto\":{\"station\":411}}. Die Nummern nennt see.", titel)
			}
		}
		if ziel != nil {
			neu = append(neu, map[string]any{"goto": ziel, "text": aufgabe})
			amOrt, letzter = true, ziel
			b.bemerkt = append(b.bemerkt, c.t("„%s“ hat jetzt einen Schritt goto vor dem task, damit der Spieler einen Wegpunkt sieht.", titel))
		}
		if letzter != nil {
			s["at"] = letzter // sonst hat die Autoroute hier kein Ziel
		}
		if amOrt && !reKampfwort.MatchString(aufgabe) && (reErkunden.MatchString(aufgabe) || !reGespraech.MatchString(aufgabe)) {
			// Eine Untersuchung endete nie: Der Spieler war da, und nichts geschah.
			delete(s, "task")
			delete(s, "at")
			s["wait"] = float64(erkundungsDauer)
			if textFeld(s, "text") == "" {
				s["text"] = aufgabe
			}
			b.bemerkt = append(b.bemerkt, c.t("Die Untersuchung in „%s“ endet jetzt von selbst, wenn der Spieler %d Sekunden dort war. Lass dort vorher etwas geschehen.", titel, erkundungsDauer))
		}
		neu = append(neu, s)
	}
	b.gefragt = false
	a["steps"] = neu
	return true, ""
}

// schonAngenommen nennt den Auftrag vom Missionsbrett, den die Geschichte nachstellt.
func (b *missionsbuch) schonAngenommen(titel, worum string) string {
	meine := b.inhalt(titel)
	for _, f := range b.laufend {
		if f.schiff != "" && strings.Contains(strings.ToLower(titel+" "+worum), strings.ToLower(f.schiff)) {
			return f.titel // dasselbe Schiff eskortieren
		}
		andere, gleich := b.inhalt(f.titel), 0
		for w := range meine {
			if andere[w] {
				gleich++
			}
		}
		if kurz := min(len(meine), len(andere)); gleich > 0 && gleich*2 > kurz {
			return f.titel
		}
	}
	return ""
}

func (b *missionsbuch) inhalt(titel string) map[string]bool {
	out := map[string]bool{}
	for _, w := range reWortteil.FindAllString(strings.ToLower(titel), -1) {
		switch w {
		case "nach", "eine", "einen", "einem", "einer", "beim", "from", "with", "into", "sprünge", "jumps", "fliegen", "auftrag", "mission":
		default:
			out[w] = true
		}
	}
	return out
}

// richteRegie prueft eine Szene des Cloud-Modells. Geaendert wird nur, was das
// Spiel sonst ablehnt oder was der Spieler nicht spielen koennte.
func (c *Controller) richteRegie(ctx context.Context, tools []mcp.Tool, args map[string]any) (problem string) {
	b := &c.erz.missionen
	b.bemerkt = nil
	packeAus(args)
	richteAuswahl(args["actions"])
	liste, _ := args["actions"].([]any)
	gut := make([]any, 0, len(liste))
	for _, el := range liste {
		a, ok := el.(map[string]any)
		if !ok {
			gut = append(gut, el)
			continue
		}
		if a["do"] == nil {
			for _, k := range []string{"action", "type"} {
				if w := strings.ToLower(textFeld(a, k)); slices.Contains(aktionsworte, w) {
					a["do"] = w
					delete(a, k)
					break
				}
			}
		}
		if a["do"] == nil && a["goto"] != nil {
			a["do"] = "goto" // {"goto":{"sector":8}} wie ein Schritt geschrieben
		}
		if wahl, ok := a["choices"].([]any); ok && len(wahl) > 4 {
			a["choices"] = wahl[:4] // mehr lehnt das Spiel ab
		}
		entschachtele(a)
		if time.Now().Before(b.anrufAb) {
			a = c.alsNachricht(a)
		}
		if slices.Contains(wegworte, strings.ToLower(textFeld(a, "do"))) {
			weg, ok := b.alsWegweiser(a)
			if !ok {
				b.bemerkt = append(b.bemerkt, c.t("goto gibt es nur als Schritt eines Auftrags. Den Weg zeigst du mit guide und einem Ort, zum Beispiel {\"do\":\"guide\",\"place\":{\"station\":411}}."))
				continue
			}
			c.protokoll("info", c.t("Der Storyteller zeigt dir den Weg: %s", ortsText(weg["place"].(map[string]any))))
			a = weg
		}
		for _, k := range []string{"sector", "station"} {
			if a[k] != nil {
				a[k] = b.nummer(k, a[k])
			}
		}
		for _, k := range []string{"place", "at", "where", "near", "to", "target"} {
			if s, ok := a[k].(string); ok && (reOrtNummer.MatchString(s) || reOrtKlammer.MatchString(s)) {
				a[k] = b.ort(s)
			} else if m, ok := a[k].(map[string]any); ok {
				a[k] = b.ort(m)
			}
		}
		if wer := c.spieltBegleiter(a); wer != "" {
			b.bemerkt = append(b.bemerkt, c.t("%s ist ein Begleiter des Spielers und spricht selbst. Nimm eine andere Figur.", wer))
			continue
		}
		switch strings.ToLower(textFeld(a, "do")) {
		case "call", "message":
			c.anredeRichten(a)
			if text := textFeld(a, "text"); b.verraet(text) {
				b.bemerkt = append(b.bemerkt, c.t("Fäden, Notizen und ihre Schlüssel stehen nur in deinem Buch, der Spieler darf nie davon hören. Wingvox hat den Satz gestrichen."))
				if a["text"] = b.ohneVerrat(text); a["text"] == "" {
					continue
				}
			}
			if b.wiederholt(textFeld(a, "text"), time.Now()) {
				b.bemerkt = append(b.bemerkt, c.t("Genau das hat der Spieler gerade schon bekommen, es ging nicht noch einmal hinaus."))
				continue
			}
			if p := c.falscherOrt(ctx, tools, a); p != "" {
				b.bemerkt = append(b.bemerkt, p)
				continue
			}
			c.richteBrief(a)
			if !b.briefErlaubt(a, time.Now()) {
				b.bemerkt = append(b.bemerkt, c.t("Diese Nachricht ging nicht hinaus: Der Spieler bekam gerade erst eine, und seitdem ist nichts Neues geschehen. Lass stattdessen etwas geschehen, zum Beispiel mit spawn, guide oder mission, oder warte mit wait."))
				continue
			}
		case "mission":
			richteWerte(a)
			if neueMission(a) && slices.ContainsFunc(gut, func(el any) bool { m, _ := el.(map[string]any); return m != nil && neueMission(m) }) {
				b.bemerkt = append(b.bemerkt, c.t("„%s“ wurde nicht angelegt: Es läuft immer nur ein Auftrag von dir.", textFeld(a, "title")))
				continue
			}
			behalten, fehlt := c.richteMission(ctx, tools, a)
			if fehlt != "" {
				return fehlt
			}
			if !behalten {
				continue
			}
			if p := c.pruefeSchritte(ctx, tools, a); p != "" && !b.geprueft {
				b.geprueft = true
				return p
			}
			b.geprueft = false
		case "scene":
			c.ohneAuftraege(a)
		}
		gut = append(gut, a)
	}
	gut = c.haelteWegwort(c.alsAngebot(gut, time.Now()))
	gut, problem = c.haelteHilfswort(gut)
	if problem != "" {
		return problem
	}
	if len(liste) > 0 {
		args["actions"] = gut
	}
	if len(gut) == 0 && len(b.bemerkt) > 0 {
		return strings.Join(b.bemerkt, " ")
	}
	return ""
}

// haelteHilfswort: Wer Schiffe verspricht, muss sie schicken. Beim zweiten Mal
// entfaellt das Versprechen. Gilt fuer jedes Modell, auch auf dem eigenen PC.
func (c *Controller) haelteHilfswort(aktionen []any) ([]any, string) {
	b := &c.erz.missionen
	if !c.erz.hilfeKommt && versprichtSchiffe(aktionen) {
		if !b.hilfeGefragt {
			b.hilfeGefragt = true
			return aktionen, c.t("Eine Figur verspricht Schiffe als Hilfe, aber es kommt keines. Schick dieselbe Szene noch einmal und hol die Schiffe im selben act mit spawn in den Sektor des Spielers oder schick vorhandene mit order. Oder lass das Versprechen weg.")
		}
		aktionen = ohneHilfsversprechen(aktionen)
	}
	b.hilfeGefragt = false
	return aktionen, ""
}

// anredeRichten: Im Beispiel des Spiels heisst der Spieler „Wayfarer“, und so
// sprachen ihn die Figuren an, obwohl er in einem anderen Schiff sass.
func (c *Controller) anredeRichten(a map[string]any) {
	if c.crew == nil {
		return
	}
	c.crew.mu.Lock()
	schiff := c.crew.spieler[0]
	c.crew.mu.Unlock()
	rest, ja := strings.CutPrefix(textFeld(a, "text"), "Wayfarer")
	if ja && schiff != "" && !strings.HasPrefix(schiff, "Wayfarer") && rest != "" && strings.ContainsAny(rest[:1], ",.!: ") {
		a["text"] = schiff + rest
	}
}

func (c *Controller) missionsHinweis(ergebnis string) (text string) {
	if planFehlt(ergebnis) {
		text += "\n" + c.planHinweis()
	}
	if m := reAnrufpause.FindStringSubmatch(ergebnis); m != nil {
		sek, _ := strconv.Atoi(m[1])
		c.erz.missionen.anrufAb = time.Now().Add(time.Duration(sek) * time.Second)
		text += "\n" + c.t("Hinweis von Wingvox: Der Anruf kam nicht an. Schick denselben Text jetzt als message statt call.")
	}
	for _, z := range c.erz.missionen.bemerkt {
		text += "\n" + c.t("Hinweis von Wingvox: %s", z)
	}
	if strings.Contains(ergebnis, "a place is ") || strings.Contains(ergebnis, "no sector called") || strings.Contains(ergebnis, "no station called") {
		text += "\n" + c.t("Hinweis von Wingvox: Nenne Orte mit ihrer Nummer, zum Beispiel {\"sector\":53} oder {\"station\":411}. Die Nummern stehen in den Ereignissen und in see.")
	}
	return text
}
