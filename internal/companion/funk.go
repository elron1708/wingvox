package companion

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Funkdisziplin: Das Programm (nicht das Modell) entscheidet, wann ein
// Ereignis ueberhaupt eine Modellanfrage wert ist und was davon gesprochen
// wird. Kleine lokale Modelle halten sich nicht zuverlaessig an Schweige-
// Regeln im Prompt; ausserdem kostet jede vermiedene Anfrage null Token.

type ereignisKlasse int

const (
	klasseLeer      ereignisKlasse = iota // nichts passiert
	klasseLage                            // regelmaessiger Lagebericht (situation)
	klasseKollege                         // Funkspruch eines anderen Begleiters
	klasseWichtig                         // einzelnes Ereignis (Mission, Ankunft ...)
	klasseGefahr                          // Angriff, Feind, schwerer Schaden
	klasseUnbekannt                       // Format unbekannt: immer durchlassen
	klasseRolle                           // neue Rolle/Persoenlichkeit: immer durchlassen
	klasseSpieler                         // der Spieler spricht: immer durchlassen
)

var (
	reGefahrTyp = regexp.MustCompile(`attack|under_fire|destroy|hostile|enem|danger|alarm|threat|damage`)
	reZiffern   = regexp.MustCompile(`-?\d+(?:\.\d+)?`)
)

var gefahrFelder = []string{"attackers", "attacked_by", "under_attack", "enemies", "hostiles", "threats", "enemies_near"}

func feldGesetzt(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x > 0
	case string:
		s := strings.ToLower(strings.TrimSpace(x))
		return s != "" && s != "none" && s != "no" && s != "0"
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	}
	return true
}

func istRollenEreignis(ev map[string]any) bool {
	for _, k := range []string{"how_to_talk", "how_to_think", "how_to_help", "how_to_tell", "personality"} {
		if v, ok := ev[k]; ok && v != nil {
			return true
		}
	}
	return false
}

func istGefaehrlich(ev map[string]any) bool {
	for _, k := range gefahrFelder {
		if feldGesetzt(ev[k]) {
			return true
		}
	}
	if p, ok := ev["player"].(map[string]any); ok && feldGesetzt(p["hostile_ships_near"]) {
		return true
	}
	ships, _ := ev["led_ships"].([]any)
	if eigene, ok := ev["your_ships"].([]any); ok {
		ships = eigene
	}
	for _, s := range ships {
		m, ok := s.(map[string]any)
		if !ok {
			continue
		}
		if h, ok := m["hull"].(float64); ok && h < 50 {
			return true
		}
		for _, k := range gefahrFelder {
			if feldGesetzt(m[k]) {
				return true
			}
		}
	}
	return false
}

// istKollege prueft, ob ein Absender ein anderer Begleiter der Crew ist.
func (c *Controller) istKollege(von string) bool {
	von = strings.TrimSpace(von)
	if von == "" {
		return false
	}
	for _, n := range c.kollegenNamen() {
		if strings.EqualFold(strings.TrimSpace(n), von) {
			return true
		}
	}
	return strings.EqualFold(von, strings.TrimSpace(c.cfg.BegleiterName))
}

// SetzeKollegen teilt dem Begleiter die Namen der uebrigen Crew mit, damit
// deren Funksprueche nicht mit dem Spieler verwechselt werden. Kommt im Spiel
// jemand dazu oder geht, gilt die neue Liste sofort.
func (c *Controller) SetzeKollegen(namen []string) {
	c.mu.Lock()
	c.kollegen = append([]string(nil), namen...)
	c.mu.Unlock()
}

func (c *Controller) kollegenNamen() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.kollegen
}

// klassifiziere ordnet ein wait-Ergebnis ein; die wichtigste Klasse gewinnt.
func (c *Controller) klassifiziere(raw string) ereignisKlasse {
	t := strings.TrimSpace(raw)
	var doc map[string]any
	if !strings.HasPrefix(t, "{") || json.Unmarshal([]byte(t), &doc) != nil || doc == nil {
		return klasseUnbekannt
	}
	var events []any
	if liste, ok := doc["events"].([]any); ok {
		events = liste
	} else if _, ok := doc["event"]; ok {
		events = []any{doc}
	} else {
		if istRollenEreignis(doc) {
			return klasseRolle
		}
		for k := range doc {
			switch k {
			case "ok", "then", "time", "events", "waited", "seconds":
			default:
				return klasseUnbekannt
			}
		}
		return klasseLeer
	}
	beste := klasseLeer
	for _, e := range events {
		k := klasseUnbekannt
		if ev, ok := e.(map[string]any); ok {
			typ, _ := ev["event"].(string)
			typ = strings.ToLower(strings.TrimSpace(typ))
			switch {
			case typ == "chat":
				k = klasseSpieler
				if von, _ := ev["from"].(string); c.istKollege(von) {
					k = klasseKollege
				}
			case istRollenEreignis(ev):
				k = klasseRolle
			case typ == "":
				k = klasseUnbekannt
			case reGefahrTyp.MatchString(typ) || istGefaehrlich(ev):
				k = klasseGefahr
			case typ == "situation":
				k = klasseLage
			default:
				k = klasseWichtig
			}
		}
		if k > beste {
			beste = k
		}
	}
	return beste
}

// darfAnfragen: Wann etwas geschieht, bestimmt das Spiel; jede seiner Meldungen
// geht an das Modell. Nur wer „Nur auf Anfrage“ gewaehlt hat, wird von einem
// lokalen Modell nicht ungefragt behelligt. Das ungefragte Sprechen selbst
// begrenzt das Spiel, passend zur Einstellung „Meldet sich“.
func (c *Controller) darfAnfragen(k ereignisKlasse) bool {
	if k == klasseLeer {
		return false
	}
	return !c.istLokal() || !c.nurAufAnfrage || k >= klasseRolle || k == klasseUnbekannt || IstStorytellerName(c.cfg.BegleiterName)
}

// merkeAusgelassen haelt fest, was das Modell nicht gesehen hat: die letzte
// Lage und hoechstens drei einzelne Ereignisse.
func (c *Controller) merkeAusgelassen(k ereignisKlasse, raw string) {
	switch k {
	case klasseLeer:
		return
	case klasseLage:
		if !c.istLokal() {
			// Die neue Lage nennt nur, was sich seit der vorigen geaendert hat.
			for _, s := range geaendertes(c.verpassteLage) {
				if !slices.Contains(c.verpassteNeuigkeiten, s) {
					c.verpassteNeuigkeiten = append(c.verpassteNeuigkeiten, s)
				}
			}
			c.verpassteNeuigkeiten = c.verpassteNeuigkeiten[max(len(c.verpassteNeuigkeiten)-20, 0):]
		}
		c.verpassteLage = raw
	default:
		c.verpasst = append(c.verpasst, raw)
		behalten := 20
		if c.istLokal() {
			behalten = 3
		}
		c.verpasst = c.verpasst[max(len(c.verpasst)-behalten, 0):]
	}
}

// nachtrag liefert die ausgelassenen Ereignisse kompakt und leert den Speicher.
// geaendertes liest, was eine Lagemeldung an Neuem nennt.
func geaendertes(raw string) (out []string) {
	var doc struct {
		Events []struct{ Changed []string }
	}
	_ = json.Unmarshal([]byte(raw), &doc)
	for _, e := range doc.Events {
		out = append(out, e.Changed...)
	}
	return out
}

// rueckblick gilt nur fuer Cloud-Modelle.
func (c *Controller) nachtrag(maxZeichen int) (jetzt, rueckblick string) {
	teile := append([]string(nil), c.verpasst...)
	if len(c.verpassteNeuigkeiten) > 0 {
		teile = append(teile, kurzJSON(map[string]any{"events": []any{map[string]any{"event": "situation", "changed": c.verpassteNeuigkeiten}}}))
	}
	if c.verpassteLage != "" {
		teile = append(teile, c.verpassteLage)
	}
	c.verpasst, c.verpassteNeuigkeiten = nil, nil
	c.verpassteLage = ""
	if len(teile) == 0 {
		return "", ""
	}
	var spaeter []string // Fassung fuer den Verlauf eines Cloud-Modells
	for i := range teile {
		if !c.istLokal() {
			if c.ungekuerzt() {
				teile[i] = ohneLage(teile[i])
				spaeter = append(spaeter, teile[i])
				continue
			}
			// Nur, was geschehen ist. Wo die Schiffe jetzt sind, sagt die neue Meldung daneben.
			_, kurz := c.wolkenEreignis(teile[i])
			teile[i] = c.wolkeEben
			spaeter = append(spaeter, kurz)
			continue
		}
		teile[i] = KuerzeText(c.komprimiereEreignisDelta(teile[i]), maxZeichen/len(teile))
	}
	titel := "\nInzwischen passiert (nur zur Kenntnis):\n"
	if c.spracheJetzt() == "en" {
		titel = "\nMeanwhile (for your information only):\n"
	}
	return titel + strings.Join(teile, "\n"), titel + strings.Join(spaeter, "\n")
}

// ---------- Was gesprochen wird ----------

// reAngebot erkennt Saetze, die nur Hilfe anbieten oder auf Befehle warten.
var reAngebot = regexp.MustCompile(`(?i)` + strings.Join([]string{
	// Deutsch
	`(?:wie|womit|wobei) (?:kann|darf|könnte) ich (?:\S+ ){0,4}(?:helfen|behilflich|dienen|unterstützen)`,
	`was (?:kann|darf|soll) ich (?:\S+ ){0,2}für (?:dich|euch|sie) tun`,
	`(?:kann|darf|soll) ich (?:\S+ ){0,6}(?:helfen|behilflich sein|für (?:dich|euch|sie) tun)\s*\?`,
	`brauchst du (?:\S+ ){0,3}(?:hilfe|unterstützung)[^?]*\?`,
	`(?:brauchst|willst|möchtest) du (?:sonst )?noch (?:etwas|was)(?: von mir| wissen)?\s*\?`,
	`gibt es (?:sonst )?noch (?:etwas|was)[^?]*\?`,
	`(?:sonst )?noch (?:etwas|was|fragen)\s*\?`,
	`hast du (?:noch )?(?:weitere |andere |irgendwelche )?fragen[^?]*\?`,
	`was (?:möchtest|willst) du (?:als nächstes |jetzt |heute )*(?:tun|machen|wissen)\s*\?`,
	`(?:sag|gib)(?: mir)? (?:einfach |kurz |ruhig |gern |gerne |nur )*bescheid`,
	`lass(?:t)? (?:es )?mich (?:es |einfach )?wissen`,
	`melde? dich (?:einfach|jederzeit|gern|ruhig|bei mir|wenn|falls)`,
	`ich (?:stehe|bin) (?:\S+ ){0,3}(?:zur verfügung|für dich da|bereit,? (?:dir )?zu helfen)`,
	`ich (?:warte auf|erwarte) (?:\S+ )?(?:befehle?|anweisung(?:en)?)`,
	`(?:wenn|falls) du (?:\S+ ){0,2}(?:etwas|was|hilfe|mich|fragen)(?: \S+){0,2} (?:brauchst|hast)`,
	`ich habe nichts,? was ich jetzt sagen muss`,
	`als (?:ki|künstliche intelligenz|sprachmodell)\b`,
	// Englisch
	`(?:how|what) (?:can|may|could) i (?:help|assist|do for you)`,
	`(?:can|may|shall) i (?:help|assist)\b[^?]*\?`,
	`anything else (?:i can|you need|you want|you'd like)?[^?]*\?`,
	`let me know (?:if|when|how|what)`,
	`(?:feel free to|don't hesitate to|just) ask`,
	`i(?:'m| am) (?:\S+ )?(?:here to help|here for you|here if you need|ready to (?:help|assist))`,
	`do you (?:need|want) (?:any |some |my )?(?:help|assistance)`,
	`(?:awaiting|waiting for) (?:your |further )?(?:orders|instructions|commands)`,
	`as an ai\b`,
}, "|"))

var (
	reDenken = regexp.MustCompile(`(?is)<think>.*?(?:</think>|$)`)
	reGesten = regexp.MustCompile(`\*[^*\n]{1,80}\*`)
	// Kleine Modelle schreiben den Aufruf manchmal als Text: say "Verstanden."
	reSayText    = regexp.MustCompile(`(?i)^\s*say\s*(?:\(\s*(?:text\s*[=:]\s*)?|:\s*)?["„“]([^"“”]+)["“”]?\)?`)
	reSayDanach  = regexp.MustCompile(`(?i)([.!?…])\s+say\s*[(:]?\s*["„“].*$`)
	reSayVorsatz = regexp.MustCompile(`(?i)^\s*say\s*:\s*`)
	reSayAlsText = regexp.MustCompile(`(?i)^\s*say\b\s*[:(]?\s*["„“]`)
	reSmiley     = regexp.MustCompile(`[\x{1F000}-\x{1FAFF}\x{2600}-\x{27BF}\x{FE0F}\x{200D}]+`)
	reNurRest    = regexp.MustCompile(`^[\s\p{P}]*$`)
)

func inSaetze(text string) []string {
	var out []string
	runen := []rune(text)
	start := 0
	for i, r := range runen {
		ende := r == '\n' || ((r == '.' || r == '!' || r == '?' || r == '…') && (i+1 == len(runen) || unicode.IsSpace(runen[i+1])))
		if !ende {
			continue
		}
		if s := strings.TrimSpace(string(runen[start : i+1])); s != "" {
			out = append(out, s)
		}
		start = i + 1
	}
	if s := strings.TrimSpace(string(runen[start:])); s != "" {
		out = append(out, s)
	}
	return out
}

// saubererFunkspruch macht aus Modelltext einen sprechbaren Funkspruch: ohne
// Denkprotokoll, Regieanweisungen, Namensvorsatz, Hilfsangebote und direkte
// Satzwiederholungen. Leer heisst: Es bleibt nichts Sagenswertes uebrig.
func saubererFunkspruch(text, name string, maxZeichen int) string {
	text = reDenken.ReplaceAllString(text, " ")
	text = strings.ReplaceAll(text, "**", "")
	text = reSmiley.ReplaceAllString(text, "") // die Stimme des Spiels kann sie nicht sprechen
	text = reGesten.ReplaceAllString(text, " ")
	text = reSayText.ReplaceAllString(text, "$1 ")
	text = reSayVorsatz.ReplaceAllString(text, "")
	text = reSayDanach.ReplaceAllString(text, "$1")
	text = ohneRandzeichen(text)
	if name = strings.TrimSpace(name); name != "" && len(text) > len(name) && strings.EqualFold(text[:len(name)], name) {
		if rest := strings.TrimSpace(text[len(name):]); strings.HasPrefix(rest, ":") {
			text = strings.TrimSpace(rest[1:])
		}
	}
	gesehen := map[string]bool{}
	laenge := 0
	var gut []string
	for _, satz := range inSaetze(text) {
		norm := NormalisiereText(satz)
		if istStillWort(satz) || reAngebot.MatchString(satz) || reNurRest.MatchString(satz) || gesehen[norm] {
			continue
		}
		n := len([]rune(satz))
		if maxZeichen > 0 && laenge+n > maxZeichen {
			if len(gut) == 0 {
				gut = append(gut, KuerzeText(satz, maxZeichen))
			}
			break
		}
		gesehen[norm] = true
		laenge += n + 1
		gut = append(gut, satz)
	}
	return strings.Join(gut, " ")
}

// Funkspruch wendet den Sprachfilter ausserhalb der Schleife an (Probefunk).
func Funkspruch(text, name string) string {
	if istStillWort(text) {
		return ""
	}
	return saubererFunkspruch(text, name, 600)
}

func wortMenge(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len([]rune(w)) > 2 {
			m[w] = true
		}
	}
	return m
}

// aehnlich meldet, ob zwei Sprueche im Wesentlichen dasselbe sagen.
func aehnlich(a, b string) bool {
	x, y := wortMenge(a), wortMenge(b)
	if len(x) < 3 || len(y) < 3 {
		return NormalisiereText(a) == NormalisiereText(b)
	}
	schnitt := 0
	for w := range x {
		if y[w] {
			schnitt++
		}
	}
	return float64(schnitt)/float64(len(x)+len(y)-schnitt) >= 0.6
}

type spruch struct {
	text string
	zeit time.Time
}

// pruefeFunkspruch entscheidet, ob und was gesprochen wird. grund ist leer,
// wenn der Spruch raus darf; sonst steht dort die Erklaerung fuers Protokoll.
func (c *Controller) pruefeFunkspruch(roh string, jetzt time.Time) (text, grund string) {
	if istStillWort(roh) {
		roh = ""
	}
	if !c.istLokal() {
		// Wie oft und was ein Cloud-Modell spricht, regelt allein das Spiel.
		if text = KuerzeText(strings.TrimSpace(roh), 600); text == "" {
			return "", "nur Floskeln"
		}
		return text, ""
	}
	text = ohneSatzUeberIhn(saubererFunkspruch(roh, c.cfg.BegleiterName, 600))
	antwortAufSpieler := c.aktuelleAnfrageChat
	if text == "" {
		if !antwortAufSpieler {
			return "", "nur Floskeln"
		}
		if c.sprueche > 0 {
			return "", "nur Floskeln"
		}
		if c.spracheJetzt() == "en" {
			return "Go ahead.", ""
		}
		return "Ich höre.", ""
	}
	if c.dringend {
		return text, ""
	}
	grenze := 1
	if antwortAufSpieler {
		grenze = 2
	}
	if c.sprueche >= grenze {
		return "", "in dieser Runde wurde schon gesprochen"
	}
	if antwortAufSpieler {
		return text, ""
	}
	for _, alt := range c.letzteSprueche {
		if jetzt.Sub(alt.zeit) < 10*time.Minute && aehnlich(alt.text, text) {
			return "", "sagt dasselbe wie vorhin"
		}
	}
	return text, ""
}

// ohneSatzUeberIhn laesst Saetze weg, die ueber statt mit dem Spieler reden.
func ohneSatzUeberIhn(text string) string {
	if !reUeberIhn.MatchString(text) {
		return text
	}
	var gut []string
	for _, satz := range inSaetze(text) {
		if !reUeberIhn.MatchString(satz) {
			gut = append(gut, satz)
		}
	}
	return strings.Join(gut, " ")
}

func (c *Controller) merkeSpruch(text string, jetzt time.Time) {
	c.sprueche++
	c.letztesSayNorm = NormalisiereText(text)
	c.letztesSayZeit = jetzt
	c.merkeFloskeln(text)
	c.letzteSprueche = append(c.letzteSprueche, spruch{text, jetzt})
	if len(c.letzteSprueche) > 6 {
		c.letzteSprueche = c.letzteSprueche[len(c.letzteSprueche)-6:]
	}
}

// istFrage erkennt Fragen, fuer die sich ein Blick ins Handbuch lohnt.
// reKlar: „Keiner schießt, klar?“ fragt nach nichts.
var reKlar = regexp.MustCompile(`(?i)[,.!]\s*(?:klar|verstanden|kapiert|is(?:t)? das klar|got it|understood|clear)\s*\?+\s*$`)

func istFrage(text string) bool {
	text = reKlar.ReplaceAllString(text, "")
	if strings.Contains(text, "?") {
		return true
	}
	low := strings.ToLower(strings.TrimSpace(text))
	for _, w := range []string{"wie ", "was ", "wo ", "warum ", "wann ", "welche", "wofür ", "how ", "what ", "where ", "why ", "when ", "which "} {
		if strings.HasPrefix(low, w) || strings.Contains(low, ", "+w) {
			return true
		}
	}
	return false
}

// spielerText liest den Text der Spieler-Nachricht aus einem Ereignis.
func (c *Controller) spielerText(raw string) string {
	var doc struct {
		Events []map[string]any `json:"events"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return ""
	}
	for i := len(doc.Events) - 1; i >= 0; i-- {
		ev := doc.Events[i]
		if typ, _ := ev["event"].(string); !strings.EqualFold(typ, "chat") {
			continue
		}
		if von, _ := ev["from"].(string); c.istKollege(von) {
			continue
		}
		for _, k := range []string{"text", "message", "says", "content"} {
			if s, ok := ev[k].(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

// kompakt meldet, ob mit kurzem Prompt und kleiner Werkzeugliste gearbeitet
// wird: beim Sparen und wenn die lokale KI nur den Prozessor hat, denn der
// liest langen Text minutenlang ein. Auf der Grafikkarte bleiben alle Werkzeuge.
func (c *Controller) kompakt() bool {
	return c.spart() || strings.EqualFold(c.cfg.Anbieter, "ollama") && c.cfg.GrakaSchonen == "leise"
}

// istStillWort erkennt das vereinbarte Schweige-Wort des kompakten Prompts.
func istStillWort(text string) bool {
	t := strings.Trim(strings.ToUpper(strings.TrimSpace(text)), ".!\"' ")
	return t == "STILL" || t == "SILENT"
}

// Wie oft sich Begleiter ungefragt melden.
const (
	redenAnfrage = "anfrage" // nur antworten, wenn der Spieler spricht
	redenSelten  = "selten"  // Gefahr und Wichtiges, sonst still
	redenOft     = "oft"     // gespraechig, braucht mehr Anfragen
)

// stufe: Wie oft sich ein Begleiter meldet, stellt der Spieler im Spiel ein.
func (c *Controller) stufe() string {
	switch {
	case c.nurAufAnfrage:
		return redenAnfrage
	case c.spielerWill:
		return redenOft
	}
	return redenSelten
}

// merkeRedewunsch uebernimmt „Meldet sich“ aus dem Spiel.
func (c *Controller) merkeRedewunsch(raw string) {
	low := strings.ToLower(raw)
	if strings.Contains(low, "only when spoken to") {
		c.nurAufAnfrage = true
	} else if strings.Contains(low, `"how_to_talk"`) {
		c.nurAufAnfrage = false
	}
	if m := reRedewunsch.FindStringSubmatch(raw); m != nil {
		c.spielerWill = strings.EqualFold(m[1], "talkative")
	} else if strings.Contains(low, "set you to speak often") {
		c.spielerWill = true // steht so in jeder ruhigen Meldung, auch ohne Umschalten
	}
}

var reRedewunsch = regexp.MustCompile(`"talk"\s*:\s*"([a-z_ ]+)"`)

// merkeRolle uebernimmt eine im Spiel geaenderte Persoenlichkeit dauerhaft in
// den System-Prompt. Im Verlauf allein wuerde sie nach wenigen Nachrichten
// herausfallen, und der Begleiter fiele in den alten Ton zurueck.
func (c *Controller) merkeRolle(raw string) {
	var doc map[string]any
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return
	}
	liste, _ := doc["events"].([]any)
	if len(liste) == 0 {
		liste = []any{doc}
	}
	for _, e := range liste {
		ev, ok := e.(map[string]any)
		if !ok || !istRollenEreignis(ev) {
			continue
		}
		nur := map[string]any{}
		for _, k := range []string{"personality", "how_to_talk", "how_to_think", "how_to_help"} {
			if v, ok := ev[k]; ok {
				nur[k] = v
				c.hatBrain = c.hatBrain || k == "how_to_think" && v != nil
			}
		}
		if w := textFeld(nur, "personality"); w != "" {
			c.wesen = w
		}
		if !c.istLokal() {
			// Beim Verbinden schickt das Spiel oft noch einmal, was schon in der Anleitung steht.
			if text := volleAnleitung(kurzJSON(nur)); text != "" && !strings.Contains(c.takePilotInfo, text) {
				c.rollenNachtrag = neueZeilen(text, c.takePilotInfo)
			}
			continue
		}
		if b, err := json.Marshal(nur); err == nil {
			if info := extrahiereTakePilotBriefing(string(b), 1200); info != "" {
				c.rollenNachtrag = info
			}
		}
	}
}

// ohneRandzeichen nimmt Anfuehrungszeichen um den ganzen Spruch weg. Gehoeren
// sie zu einem Wort darin („Quarz“ finde ich nicht), bleiben sie stehen.
func ohneRandzeichen(text string) string {
	text = strings.Trim(strings.TrimSpace(text), "`")
	kern := strings.Trim(text, "\"„“”")
	if strings.ContainsAny(kern, "\"„“”") {
		return text
	}
	return kern
}
