// Package wissen baut zur Laufzeit einen rein lokalen, durchsuchbaren Index
// aus dem Handbuch des Spiels. Es werden keine Spielinhalte im Programm oder
// Repository gespeichert; die Datei handbuch.json entsteht nur auf dem Rechner
// des Nutzers neben der config.json.
package wissen

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// Abschnitt ist ein einzelner Textteil des Nachschlagewerks.
type Abschnitt struct {
	Titel string `json:"titel,omitempty"`
	Text  string `json:"text"`
}

// Index ist das lokale, durchsuchbare Nachschlagewerk.
type Index struct {
	Abschnitte []Abschnitt `json:"abschnitte"`

	mu           sync.RWMutex
	gen          uint64
	suchCache    []suchEintrag
	suchCacheGen uint64
}

type suchEintrag struct {
	titel string
	text  string
}

// ErgebnisMaxZeichen begrenzt den zurueckgegebenen Ausschnitt.
const ErgebnisMaxZeichen = 600

// DateiName ist der Name der lokalen Indexdatei neben der config.json.
const DateiName = "handbuch.json"

// PfadNeben liefert den Pfad der Indexdatei neben einer Konfigurationsdatei.
func PfadNeben(configPfad string) string {
	if strings.TrimSpace(configPfad) == "" {
		return DateiName
	}
	return filepath.Join(filepath.Dir(configPfad), DateiName)
}

// Laden liest eine vorhandene Indexdatei. Fehlt sie oder ist sie kaputt,
// kommt ein leerer Index zurueck (kein harter Fehler).
func Laden(pfad string) *Index {
	idx := &Index{}
	f, err := os.Open(pfad)
	if err != nil {
		return idx
	}
	daten, err := io.ReadAll(io.LimitReader(f, (64<<20)+1))
	_ = f.Close()
	if err != nil || len(daten) > 64<<20 {
		return idx
	}
	if json.Unmarshal(daten, idx) != nil {
		return &Index{}
	}
	idx.Bereinigen()
	return idx
}

// Speichern schreibt den Index als JSON-Datei. Der Ordner wird bei Bedarf
// angelegt.
var speichernMu sync.Mutex

func (idx *Index) Speichern(pfad string) error {
	speichernMu.Lock()
	defer speichernMu.Unlock()
	if idx == nil {
		return errors.New("kein Index")
	}
	if pfad == "" {
		return errors.New("kein Pfad")
	}
	if err := os.MkdirAll(filepath.Dir(pfad), 0o755); err != nil {
		return err
	}
	idx.mu.RLock()
	daten, err := json.MarshalIndent(struct {
		Abschnitte []Abschnitt `json:"abschnitte"`
	}{Abschnitte: idx.Abschnitte}, "", "  ")
	idx.mu.RUnlock()
	if err != nil {
		return err
	}
	tmp := pfad + ".tmp"
	if err := os.WriteFile(tmp, daten, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, pfad); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// Einlesen zerlegt einen Text in Abschnitte und haengt neue Abschnitte an.
// Bereits vorhandene gleiche Abschnitte werden nicht doppelt aufgenommen.
func (idx *Index) Einlesen(text string) int {
	if idx == nil {
		return 0
	}
	neu := Zerlegen(text)
	if len(neu) == 0 {
		return 0
	}
	idx.mu.Lock()
	defer idx.mu.Unlock()
	vorhanden := make(map[string]bool, len(idx.Abschnitte))
	for _, a := range idx.Abschnitte {
		vorhanden[schluessel(a)] = true
	}
	hinzu := 0
	for _, a := range neu {
		k := schluessel(a)
		if k == "" || vorhanden[k] || istRohdaten(a) {
			continue
		}
		vorhanden[k] = true
		idx.Abschnitte = append(idx.Abschnitte, a)
		hinzu++
	}
	if hinzu > 0 {
		idx.gen++
		idx.suchCache = nil
	}
	return hinzu
}

// istRohdaten: Die Kapiteluebersicht des Spiels ist JSON und kein Handbuchtext.
func istRohdaten(a Abschnitt) bool {
	t := strings.TrimSpace(a.Titel)
	return strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[{")
}

func schluessel(a Abschnitt) string {
	return strings.Join(strings.Fields(strings.ToLower(a.Titel+"\x00"+a.Text)), " ")
}

// Bereinigen entfernt leere und doppelte Abschnitte.
func (idx *Index) Bereinigen() {
	if idx == nil {
		return
	}
	idx.mu.Lock()
	defer idx.mu.Unlock()
	gesehen := map[string]bool{}
	out := make([]Abschnitt, 0, len(idx.Abschnitte))
	for _, a := range idx.Abschnitte {
		if istRohdaten(a) {
			continue
		}
		a.Titel = strings.TrimSpace(a.Titel)
		a.Text = strings.TrimSpace(a.Text)
		if a.Text == "" {
			continue
		}
		k := schluessel(a)
		if gesehen[k] {
			continue
		}
		gesehen[k] = true
		out = append(out, a)
	}
	idx.Abschnitte = out
	idx.gen++
	idx.suchCache = nil
}

// Zerlegen teilt Text an Ueberschriften und Leerzeilen in Abschnitte.
func Zerlegen(text string) []Abschnitt {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if strings.TrimSpace(text) == "" {
		return nil
	}
	var abschnitte []Abschnitt
	var titel string
	var zeilen []string
	abschliessen := func() {
		body := strings.TrimSpace(strings.Join(zeilen, "\n"))
		if body != "" {
			t := strings.TrimSpace(titel)
			if t == "" {
				// Erste Zeile als Titel verwenden, wenn sie kurz ist.
				if i := strings.IndexByte(body, '\n'); i > 0 && utf8.RuneCountInString(body[:i]) <= 80 {
					t = strings.TrimSpace(body[:i])
				} else if len([]rune(body)) <= 80 {
					t = body
				}
			}
			abschnitte = append(abschnitte, Abschnitt{Titel: t, Text: body})
		}
		titel = ""
		zeilen = nil
	}
	flushes := func() {
		if len(zeilen) > 0 || strings.TrimSpace(titel) != "" {
			abschliessen()
		}
	}
	for _, roh := range strings.Split(text, "\n") {
		zeile := strings.TrimSpace(roh)
		if zeile == "" {
			flushes()
			continue
		}
		if ueberschrift, ok := alsUeberschrift(zeile); ok {
			flushes()
			titel = ueberschrift
			continue
		}
		zeilen = append(zeilen, zeile)
	}
	flushes()
	return abschnitte
}

func alsUeberschrift(zeile string) (string, bool) {
	if strings.HasPrefix(zeile, "#") {
		t := strings.TrimSpace(strings.TrimLeft(zeile, "#"))
		if t != "" {
			return t, true
		}
	}
	// Eine kurze Zeile mit Doppelpunkt am Ende oder reiner Grossschreibung
	// ohne Satzzeichen wird ebenfalls als Ueberschrift erkannt.
	if len([]rune(zeile)) <= 60 && !strings.ContainsAny(zeile, ".!?") {
		if strings.HasSuffix(zeile, ":") {
			return strings.TrimSpace(strings.TrimSuffix(zeile, ":")), true
		}
		hatBuchstabe := false
		nurGross := true
		for _, r := range zeile {
			if unicode.IsLetter(r) {
				hatBuchstabe = true
				if unicode.IsLower(r) {
					nurGross = false
					break
				}
			}
		}
		if hatBuchstabe && nurGross {
			return zeile, true
		}
	}
	return "", false
}

// Durchsuchen liefert den am besten passenden Abschnitt, gekappt auf ca.
// ErgebnisMaxZeichen. Bei keinem Treffer kommt ein leerer String zurueck.
func (idx *Index) Durchsuchen(stichwort string) string {
	a, ok := idx.besterAbschnitt(stichwort)
	if !ok {
		return ""
	}
	return Kuerzen(a.Text, ErgebnisMaxZeichen)
}

func (idx *Index) besterAbschnitt(stichwort string) (Abschnitt, bool) {
	if idx == nil {
		return Abschnitt{}, false
	}
	such := strings.ToLower(strings.TrimSpace(stichwort))
	if such == "" {
		return Abschnitt{}, false
	}
	idx.mu.Lock()
	if len(idx.Abschnitte) == 0 {
		idx.mu.Unlock()
		return Abschnitt{}, false
	}
	if idx.suchCache == nil || idx.suchCacheGen != idx.gen || len(idx.suchCache) != len(idx.Abschnitte) {
		cache := make([]suchEintrag, len(idx.Abschnitte))
		for i, a := range idx.Abschnitte {
			cache[i] = suchEintrag{titel: strings.ToLower(a.Titel), text: strings.ToLower(a.Text)}
		}
		idx.suchCache = cache
		idx.suchCacheGen = idx.gen
	}
	idx.mu.Unlock()
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	if idx.suchCache == nil || idx.suchCacheGen != idx.gen || len(idx.suchCache) != len(idx.Abschnitte) {
		return Abschnitt{}, false
	}
	cache := idx.suchCache
	woerter := suchWoerter(such)
	bester := -1
	besteNote := 0
	for i, a := range cache {
		note := 0
		if strings.Contains(a.titel, such) {
			note += 12
		}
		if strings.Contains(a.text, such) {
			note += 6
		}
		for _, w := range woerter {
			if strings.Contains(a.titel, w) {
				note += 4
			}
			note += 2 * min(strings.Count(a.text, w), 3) // lange Abschnitte nicht bevorzugen
		}
		if note > besteNote {
			besteNote = note
			bester = i
		}
	}
	if bester < 0 || besteNote == 0 || bester >= len(idx.Abschnitte) {
		return Abschnitt{}, false
	}
	return idx.Abschnitte[bester], true
}

// fuellwoerter tragen nichts zur Suche bei. Einige davon ("die", "was") sind
// zugleich englische Woerter und fuehrten im englischen Handbuch in die Irre.
var fuellwoerter = map[string]bool{}

// spielBegriffe uebersetzt deutsche Spielbegriffe in die des englischen Handbuchs.
var spielBegriffe = []struct{ de, en string }{
	{"handel", "trade"}, {"verkauf", "sell"}, {"kauf", "buy"}, {"markt", "market"}, {"preis", "price"}, {"geld", "credits"}, {"gewinn", "profit"},
	{"abbau", "mining"}, {"bergbau", "mining"}, {"schürf", "mining"}, {"erz", "ore"}, {"asteroid", "asteroid"}, {"berg", "salvage"}, {"wrack", "wreck"},
	{"andock", "dock"}, {"station", "station"}, {"fabrik", "factory"}, {"produktion", "production"}, {"bau", "build"}, {"lager", "storage"},
	{"schild", "shield"}, {"hülle", "hull"}, {"panzer", "armor"}, {"repar", "repair"}, {"waffe", "weapon"}, {"rakete", "missile"}, {"geschütz", "turret"},
	{"angriff", "attack"}, {"angreif", "attack"}, {"kampf", "combat"}, {"pirat", "pirate"}, {"enter", "boarding"}, {"flucht", "escape"},
	{"flotte", "fleet"}, {"schiff", "ship"}, {"kapitän", "captain"}, {"besatzung", "crew"}, {"mannschaft", "crew"}, {"begleiter", "companion"},
	{"sprung", "jump"}, {"tor", "gate"}, {"sektor", "sector"}, {"karte", "map"}, {"reise", "travel"}, {"kurs", "autopilot"}, {"treibstoff", "fuel"}, {"fracht", "cargo"},
	{"auftrag", "mission"}, {"aufträge", "mission"}, {"ruf", "reputation"}, {"fraktion", "faction"}, {"krieg", "war"}, {"forsch", "research"}, {"fertigkeit", "skill"},
	{"speicher", "save"}, {"steuer", "controls"}, {"taste", "key"}, {"funk", "radio"}, {"stimme", "voice"},
}

func init() {
	for _, w := range strings.Fields("der die das den dem des ein eine einen einem einer und oder aber ist sind war wie was wo wer wann warum welche welcher welches womit wofür kann können ich du er sie es wir ihr mir mich dir dich uns man mein meine dein deine im in am an auf aus bei mit nach von vom zu zum zur für über unter als auch noch nur nicht kein keine wenn dann denn doch mal bitte sag geht gibt hat haben hast habe wird werden soll sollte muss müssen the a an of to is are how do does can what where when why which my your with for on at and or i you it this that") {
		fuellwoerter[w] = true
	}
}

func suchWoerter(s string) []string {
	teile := strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	gesehen := map[string]bool{}
	out := make([]string, 0, len(teile))
	for _, t := range teile {
		if len([]rune(t)) < 2 || gesehen[t] || fuellwoerter[t] {
			continue
		}
		gesehen[t] = true
		out = append(out, t)
		for _, b := range spielBegriffe {
			if len(out) < 24 && !gesehen[b.en] && (strings.HasPrefix(t, b.de) || len(b.de) > 4 && strings.Contains(t, b.de)) {
				gesehen[b.en] = true
				out = append(out, b.en)
			}
		}
	}
	return out
}

// PassendeStellen sucht in der Antwort des Spiels die Saetze, die zur Frage
// gehoeren, und nennt Kapitel und Seite dazu. Leer heisst: Nichts passt.
func PassendeStellen(raw, frage string, hoechstens int) string {
	var doc struct {
		Pages []struct {
			Chapter, Title, Text string
		} `json:"pages"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return ""
	}
	var staemme []string
	for _, w := range suchWoerter(strings.ToLower(frage)) {
		if !allgemein[w] && len([]rune(w)) > 3 {
			staemme = append(staemme, stamm(w))
		}
	}
	type satz struct{ seite, nr, note int }
	var alle []satz
	saetze := make([][]string, len(doc.Pages))
	for i, s := range doc.Pages {
		kopf := strings.ToLower(s.Title)
		saetze[i] = reSatzende.Split(strings.Join(strings.Fields(s.Text), " "), -1)
		for n, t := range saetze[i] {
			klein, note := strings.ToLower(t), 0
			for _, w := range staemme {
				if strings.Contains(klein, w) {
					note += 3
				}
				if strings.Contains(kopf, w) {
					note += 2
				}
			}
			if note > 0 {
				alle = append(alle, satz{i, n, note*10 - i}) // die Reihenfolge des Spiels entscheidet bei Gleichstand
			}
		}
	}
	sort.SliceStable(alle, func(a, b int) bool { return alle[a].note > alle[b].note })
	if len(alle) == 0 {
		return ""
	}
	alle = alle[:min(hoechstens, len(alle))]
	grenze := alle[0].note / 2
	sort.SliceStable(alle, func(a, b int) bool {
		return alle[a].seite < alle[b].seite || alle[a].seite == alle[b].seite && alle[a].nr < alle[b].nr
	})
	var b strings.Builder
	letzte := -1
	for _, s := range alle {
		if s.note < grenze {
			continue
		}
		if s.seite != letzte {
			p := doc.Pages[s.seite]
			titel := strings.Trim(p.Chapter+", "+p.Title, ", ")
			if p.Chapter == p.Title {
				titel = p.Title
			}
			if b.Len() > 0 {
				b.WriteString("\n")
			}
			b.WriteString(titel + ":")
			letzte = s.seite
		}
		b.WriteString(" " + strings.TrimRight(strings.TrimSpace(saetze[s.seite][s.nr]), ".") + ".")
	}
	return b.String()
}

var (
	reSatzende = regexp.MustCompile(`[.!?] `)
	// allgemein: Diese Woerter stehen auf fast jeder Seite.
	allgemein = map[string]bool{"schiff": true, "schiffe": true, "schiffen": true, "ship": true, "ships": true, "spieler": true, "fragt": true, "station": true, "eigentlich": true, "gerade": true, "lassen": true, "brauche": true, "möchte": true, "frage": true, "player": true, "asks": true}
)

// stamm macht aus reparieren und Reparatur denselben Anfang.
func stamm(w string) string {
	r := []rune(w)
	if len(r) > 6 {
		return string(r[:6])
	}
	return w
}

// Suchbegriffe liefert die wichtigen Woerter einer Frage samt den englischen
// Begriffen des Spiels, fuer eine Anfrage an das Handbuch.
func Suchbegriffe(frage string) string {
	return strings.Join(suchWoerter(strings.ToLower(frage)), " ")
}

// Kuerzen kappt einen Text auf hoechstens max Zeichen (runenbasiert).
func Kuerzen(text string, max int) string {
	text = strings.TrimSpace(text)
	if max <= 0 {
		return text
	}
	r := []rune(text)
	if len(r) <= max {
		return text
	}
	if max <= 1 {
		return string(r[:max])
	}
	return strings.TrimSpace(string(r[:max-1])) + "…"
}

// HandbuchUebersichtsArgumente errät aus dem Schema des handbook-Werkzeugs
// Argumente fuer eine Uebersichts-/Listenabfrage. Wenn nichts erkannt wird,
// bleibt die Argumentliste leer (Aufruf ohne Argumente).
func HandbuchUebersichtsArgumente(schema []byte) map[string]any {
	props := schemaEigenschaften(schema)
	if len(props) == 0 {
		return map[string]any{}
	}
	// Bevorzugt bekannte Index-/Listen-Parameter.
	kandidaten := []string{"index", "list", "overview", "toc", "contents", "verzeichnis", "liste", "uebersicht"}
	for _, k := range kandidaten {
		p, ok := props[k]
		if !ok {
			continue
		}
		if p.Typ == "boolean" {
			return map[string]any{k: true}
		}
		if p.Typ == "string" || p.Typ == "" {
			if v := waehleEnum(p.Enum, k); v != "" {
				return map[string]any{k: v}
			}
			return map[string]any{k: k}
		}
	}
	// Ein "action"/"mode"/"operation"-Parameter mit passender Auswahl.
	for _, k := range []string{"action", "mode", "operation", "auswahl", "modus"} {
		p, ok := props[k]
		if !ok {
			continue
		}
		if v := waehleEnum(p.Enum, "overview", "list", "index", "all", "contents"); v != "" {
			return map[string]any{k: v}
		}
	}
	return map[string]any{}
}

// HandbuchSuchArgumente baut Argumente fuer eine gezielte Handbuchabfrage
// nach einem Stichwort aus dem erkannten Schema.
func HandbuchSuchArgumente(schema []byte, stichwort string) map[string]any {
	stichwort = strings.TrimSpace(stichwort)
	props := schemaEigenschaften(schema)
	if len(props) == 0 {
		return map[string]any{}
	}
	if stichwort == "" {
		return HandbuchUebersichtsArgumente(schema)
	}
	kandidaten := []string{"query", "stichwort", "search", "suche", "thema", "topic", "section", "abschnitt", "begriff", "text"}
	for _, k := range kandidaten {
		if p, ok := props[k]; ok && (p.Typ == "" || p.Typ == "string") {
			return map[string]any{k: stichwort}
		}
	}
	// Einziger String-Parameter: diesen verwenden.
	var einziger string
	anzahl := 0
	for k, p := range props {
		if p.Typ == "string" {
			einziger = k
			anzahl++
		}
	}
	if anzahl == 1 {
		return map[string]any{einziger: stichwort}
	}
	return map[string]any{}
}

type schemaProp struct {
	Typ  string
	Enum []string
}

func schemaEigenschaften(schema []byte) map[string]schemaProp {
	out := map[string]schemaProp{}
	if len(schema) == 0 {
		return out
	}
	var roh struct {
		Properties map[string]struct {
			Type any      `json:"type"`
			Enum []string `json:"enum"`
		} `json:"properties"`
	}
	if json.Unmarshal(schema, &roh) != nil {
		return out
	}
	for k, v := range roh.Properties {
		t, _ := v.Type.(string)
		out[strings.ToLower(k)] = schemaProp{Typ: strings.ToLower(t), Enum: v.Enum}
	}
	return out
}

func waehleEnum(enum []string, bevorzugt ...string) string {
	if len(enum) == 0 {
		return ""
	}
	lower := make([]string, len(enum))
	for i, e := range enum {
		lower[i] = strings.ToLower(e)
	}
	for _, wunsch := range bevorzugt {
		for i, e := range lower {
			if e == wunsch {
				return enum[i]
			}
		}
	}
	for _, wunsch := range bevorzugt {
		for i, e := range lower {
			if strings.Contains(e, wunsch) {
				return enum[i]
			}
		}
	}
	return ""
}

// SpielordnerEinlesen sucht im Spielordner nach Text-/JSON-Dateien, deren
// Name handbook, manual oder guide enthaelt, und liest sie in den Index ein.
// Fehler oder unlesbare Dateien werden uebergangen.
func SpielordnerEinlesen(idx *Index, spielordner string) int {
	if idx == nil || strings.TrimSpace(spielordner) == "" {
		return 0
	}
	info, err := os.Stat(spielordner)
	if err != nil || !info.IsDir() {
		return 0
	}
	var dateien []string
	_ = filepath.WalkDir(spielordner, func(pfad string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := strings.ToLower(d.Name())
			if name == ".git" || name == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		name := strings.ToLower(d.Name())
		if !strings.Contains(name, "handbook") && !strings.Contains(name, "manual") && !strings.Contains(name, "guide") {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(name))
		switch ext {
		case ".txt", ".json", ".md", ".text":
			dateien = append(dateien, pfad)
		}
		return nil
	})
	sort.Strings(dateien)
	hinzu := 0
	for i, pfad := range dateien {
		if i >= 50 {
			break
		}
		f, err := os.Open(pfad)
		if err != nil {
			continue
		}
		daten, err := io.ReadAll(io.LimitReader(f, (2<<20)+1))
		f.Close()
		if err != nil || len(daten) == 0 || len(daten) > 2*1024*1024 {
			continue
		}
		text := string(daten)
		if strings.HasSuffix(strings.ToLower(pfad), ".json") {
			if lesbar := jsonAlsText(daten); lesbar != "" {
				text = lesbar
			}
		}
		hinzu += idx.Einlesen(text)
	}
	return hinzu
}

func jsonAlsText(daten []byte) string {
	var v any
	if json.Unmarshal(daten, &v) != nil {
		return ""
	}
	var b strings.Builder
	var sammeln func(any)
	sammeln = func(x any) {
		switch t := x.(type) {
		case map[string]any:
			keys := make([]string, 0, len(t))
			for k := range t {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				switch t[k].(type) {
				case string:
					b.WriteString("### " + k + "\n")
				}
				sammeln(t[k])
				b.WriteString("\n")
			}
		case []any:
			for _, e := range t {
				sammeln(e)
			}
		case string:
			b.WriteString(t)
			b.WriteString("\n\n")
		}
	}
	sammeln(v)
	return strings.TrimSpace(b.String())
}
