// Package wissen baut zur Laufzeit einen rein lokalen, durchsuchbaren Index
// aus dem Handbuch des Spiels. Es werden keine Spielinhalte im Programm oder
// Repository gespeichert; die Datei handbuch.json entsteht nur auf dem Rechner
// des Nutzers neben der config.json.
package wissen

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"galaxyspar/internal/mcp"
)

// Abschnitt ist ein einzelner Textteil des Nachschlagewerks.
type Abschnitt struct {
	Titel string `json:"titel,omitempty"`
	Text  string `json:"text"`
}

// Index ist das lokale, durchsuchbare Nachschlagewerk.
type Index struct {
	Abschnitte []Abschnitt `json:"abschnitte"`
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
	daten, err := os.ReadFile(pfad)
	if err != nil {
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
func (idx *Index) Speichern(pfad string) error {
	if idx == nil {
		return errors.New("kein Index")
	}
	if pfad == "" {
		return errors.New("kein Pfad")
	}
	if err := os.MkdirAll(filepath.Dir(pfad), 0o755); err != nil {
		return err
	}
	daten, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return err
	}
	tmp := pfad + ".tmp"
	if err := os.WriteFile(tmp, daten, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, pfad)
}

// Leer meldet, ob noch kein Abschnitt vorhanden ist.
func (idx *Index) Leer() bool {
	return idx == nil || len(idx.Abschnitte) == 0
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
	vorhanden := make(map[string]bool, len(idx.Abschnitte))
	for _, a := range idx.Abschnitte {
		vorhanden[schluessel(a)] = true
	}
	hinzu := 0
	for _, a := range neu {
		k := schluessel(a)
		if k == "" || vorhanden[k] {
			continue
		}
		vorhanden[k] = true
		idx.Abschnitte = append(idx.Abschnitte, a)
		hinzu++
	}
	return hinzu
}

func schluessel(a Abschnitt) string {
	return strings.Join(strings.Fields(strings.ToLower(a.Titel+"\x00"+a.Text)), " ")
}

// Bereinigen entfernt leere und doppelte Abschnitte.
func (idx *Index) Bereinigen() {
	if idx == nil {
		return
	}
	gesehen := map[string]bool{}
	out := make([]Abschnitt, 0, len(idx.Abschnitte))
	for _, a := range idx.Abschnitte {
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
				if i := strings.IndexByte(body, '\n'); i > 0 && i <= 80 {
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
		if hatBuchstabe && nurGross && strings.Contains(zeile, " ") {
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
	if idx == nil || len(idx.Abschnitte) == 0 {
		return Abschnitt{}, false
	}
	such := strings.ToLower(strings.TrimSpace(stichwort))
	if such == "" {
		return Abschnitt{}, false
	}
	woerter := suchWoerter(such)
	bester := -1
	besteNote := 0
	for i, a := range idx.Abschnitte {
		titel := strings.ToLower(a.Titel)
		text := strings.ToLower(a.Text)
		note := 0
		if strings.Contains(titel, such) {
			note += 12
		}
		if strings.Contains(text, such) {
			note += 6
		}
		for _, w := range woerter {
			if strings.Contains(titel, w) {
				note += 4
			}
			note += 2 * strings.Count(text, w)
		}
		if note > besteNote {
			besteNote = note
			bester = i
		}
	}
	if bester < 0 || besteNote == 0 {
		return Abschnitt{}, false
	}
	return idx.Abschnitte[bester], true
}

func suchWoerter(s string) []string {
	teile := strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	gesehen := map[string]bool{}
	out := make([]string, 0, len(teile))
	for _, t := range teile {
		if len([]rune(t)) < 2 || gesehen[t] {
			continue
		}
		gesehen[t] = true
		out = append(out, t)
	}
	return out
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
		daten, err := os.ReadFile(pfad)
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

// WerkzeugName ist der Name des lokalen Nachschlage-Werkzeugs.
const WerkzeugName = "nachschlagen"

// LokalesWerkzeug liefert die Werkzeugdefinition fuer das Modell.
func LokalesWerkzeug() mcp.Tool {
	return mcp.Tool{
		Name:        WerkzeugName,
		Description: "Schlaegt ein Stichwort im lokalen Nachschlagewerk nach und liefert den passenden Abschnitt.",
		InputSchema: []byte(`{"type":"object","properties":{"stichwort":{"type":"string","description":"Stichwort oder kurze Frage zum Nachschlagen"}},"required":["stichwort"]}`),
	}
}
