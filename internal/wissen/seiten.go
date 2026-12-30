package wissen

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Seite ist eine Seite aus dem Handbuch des Spiels. Wingvox liest es einmal ganz
// und legt spaeter nur die eine Seite vor, um die es geht.
type Seite struct {
	Kapitel, Titel, Text string
}

func (s Seite) Name() string {
	if s.Kapitel == "" || s.Kapitel == s.Titel {
		return s.Titel
	}
	return s.Kapitel + ": " + s.Titel
}

// LiesUebersicht liefert die Nummern der Kapitel und die Seite mit den Menues.
func LiesUebersicht(raw string) (kapitel []string, menues Seite) {
	var doc struct {
		Chapters []struct {
			Topic any `json:"topic"`
		} `json:"chapters"`
		MenuPages []string `json:"menu_pages"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return nil, Seite{}
	}
	for _, k := range doc.Chapters {
		if k.Topic != nil {
			kapitel = append(kapitel, fmt.Sprint(k.Topic))
		}
	}
	if len(doc.MenuPages) > 0 {
		menues = Seite{Titel: "Menüseiten und ihre Tasten", Text: strings.Join(doc.MenuPages, "\n")}
	}
	return kapitel, menues
}

// LiesSeiten sammelt die Seiten aus der Antwort zu einem Kapitel, egal wie tief
// sie darin stecken.
func LiesSeiten(raw string) []Seite {
	var doc any
	if json.Unmarshal([]byte(strings.TrimSpace(raw)), &doc) != nil {
		return nil
	}
	var seiten []Seite
	var suche func(v any, kapitel string)
	suche = func(v any, kapitel string) {
		switch x := v.(type) {
		case []any:
			for _, e := range x {
				suche(e, kapitel)
			}
		case map[string]any:
			text, _ := x["text"].(string)
			titel, _ := x["title"].(string)
			if k, ok := x["chapter"].(string); ok {
				kapitel = k
			}
			if text = strings.TrimSpace(text); text != "" && titel != "" {
				for _, t := range alsTexte(x["keys"]) {
					text += "\n" + t
				}
				seiten = append(seiten, Seite{kapitel, titel, text})
				return
			}
			if titel != "" {
				kapitel = titel
			}
			for _, k := range []string{"chapter", "pages", "sections"} {
				suche(x[k], kapitel)
			}
		}
	}
	suche(doc, "")
	return seiten
}

func alsTexte(v any) (out []string) {
	liste, _ := v.([]any)
	for _, e := range liste {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// Ersetzen macht die gelesenen Seiten zum Nachschlagewerk. Alte Fassungen aus
// einer frueheren Spielversion oder Sprache fallen dabei weg.
func (idx *Index) Ersetzen(seiten []Seite) {
	idx.mu.Lock()
	defer idx.mu.Unlock()
	idx.Abschnitte = make([]Abschnitt, 0, len(seiten))
	for _, s := range seiten {
		idx.Abschnitte = append(idx.Abschnitte, Abschnitt{Titel: s.Name(), Text: s.Text})
	}
	idx.gen++
	idx.suchCache = nil
}

// Zeilen kuerzt eine lange Seite auf die Zeilen, die zur Frage passen.
func (s Seite) Zeilen(frage string, laenge int) string {
	var gut, rest []string
	for _, z := range strings.Split(s.Text, "\n") {
		klein := strings.ToLower(z)
		if slices.ContainsFunc(suchWoerter(strings.ToLower(frage)), func(w string) bool {
			return len([]rune(w)) > 3 && strings.Contains(klein, stamm(w))
		}) {
			gut = append(gut, z)
		} else {
			rest = append(rest, z)
		}
	}
	switch {
	case len(gut) == 1:
		// Genau eine Zeile handelt davon: Die steht vorn, sonst liest ein
		// kleines Modell die Antwort aus dem Satz davor.
		return Kuerzen(strings.Join(append(gut, rest...), "\n"), laenge)
	case len(gut) == 0 || len([]rune(s.Text)) <= laenge:
		return Kuerzen(s.Text, laenge)
	}
	return Kuerzen(strings.Join(gut, "\n"), laenge)
}

// Stichwortseiten sucht bis zu zwei Seiten, auf denen die seltenen Woerter der Frage stehen,
// etwa „Radar“ oder „Farbe“. Aus der Ueberschrift allein sieht man das nicht.
func Stichwortseiten(seiten []Seite, frage string) (out []Seite) {
	texte := make([][]string, len(seiten))
	for i, s := range seiten {
		texte[i] = inWorte(s.Titel + " " + s.Text)
	}
	noten := make([]float64, len(seiten))
	for _, w := range suchWoerter(strings.ToLower(frage)) {
		if len([]rune(w)) < 4 {
			continue
		}
		w = stamm(w)
		var drin []int
		for i, t := range texte {
			if slices.ContainsFunc(t, func(x string) bool { return strings.HasPrefix(x, w) }) {
				drin = append(drin, i)
			}
		}
		for _, i := range drin {
			noten[i] += math.Log(float64(len(seiten)) / float64(len(drin)))
		}
	}
	for len(out) < 2 {
		beste := slices.Index(noten, slices.Max(append(noten, 0)))
		if beste < 0 || noten[beste] < stichwortNote {
			break
		}
		out = append(out, seiten[beste])
		noten[beste] = 0
	}
	return out
}

// Stellen sucht einzelne Absaetze, in denen mehrere Woerter der Frage zusammen stehen.
// So findet sich auch, was unter einer ganz anderen Ueberschrift steht.
func Stellen(seiten []Seite, frage string, anzahl int) (out []string) {
	var absaetze []string
	for _, s := range seiten {
		for _, z := range strings.Split(s.Text, "\n") {
			if !reTaste.MatchString(z) {
				absaetze = append(absaetze, z)
			}
		}
	}
	noten, treffer := make([]float64, len(absaetze)), make([]int, len(absaetze))
	gesehen := map[string]bool{}
	for _, w := range suchWoerter(strings.ToLower(frage)) {
		if w = stamm(w); len([]rune(w)) < 4 || gesehen[w] {
			continue
		}
		gesehen[w] = true
		var drin []int
		for i, s := range absaetze {
			if slices.ContainsFunc(inWorte(s), func(x string) bool { return strings.HasPrefix(x, w) }) {
				drin = append(drin, i)
			}
		}
		for _, i := range drin {
			noten[i] += math.Log(float64(len(absaetze)) / float64(len(drin)))
			treffer[i]++
		}
	}
	for len(out) < anzahl && len(absaetze) > 0 {
		beste := slices.Index(noten, slices.Max(noten))
		if noten[beste] < stichwortNote {
			break
		}
		if treffer[beste] > 1 {
			out = append(out, absaetze[beste])
		}
		noten[beste] = 0
	}
	return out
}

// Stichworte nennt zu jeder Seite die Hauptwoerter, die sonst kaum vorkommen. Neben
// der Ueberschrift im Inhaltsverzeichnis zeigen sie, was wirklich auf der Seite steht.
func Stichworte(seiten []Seite, anzahl int) []string {
	haeufig := map[string]int{}
	for _, s := range seiten {
		da := map[string]bool{}
		for _, w := range inWorte(s.Titel + " " + s.Text) {
			if w = stamm(w); !da[w] {
				da[w] = true
				haeufig[w]++
			}
		}
	}
	out := make([]string, len(seiten))
	for i, s := range seiten {
		var worte []string
		da := map[string]bool{}
		for _, w := range inWorte(s.Name()) {
			da[stamm(w)] = true
		}
		for _, w := range strings.FieldsFunc(s.Text, func(r rune) bool { return !unicode.IsLetter(r) }) {
			r := []rune(w)
			if k := stamm(strings.ToLower(w)); len(r) > 4 && unicode.IsUpper(r[0]) && !unicode.IsUpper(r[1]) && !da[k] {
				da[k] = true
				worte = append(worte, w)
			}
		}
		slices.SortStableFunc(worte, func(a, b string) int {
			return haeufig[stamm(strings.ToLower(a))] - haeufig[stamm(strings.ToLower(b))]
		})
		out[i] = strings.Join(worte[:min(len(worte), anzahl)], ", ")
	}
	return out
}

// Tasten sammelt die Tastenzeilen aller Seiten, jede einmal.
func Tasten(seiten []Seite) (out []string) {
	for _, s := range seiten {
		for _, z := range strings.Split(s.Text, "\n") {
			if reTaste.MatchString(z) && !slices.Contains(out, z) {
				out = append(out, z)
			}
		}
	}
	return out
}

// reTaste: „SHIFT + A: Autopilot zur Markierung“
var reTaste = regexp.MustCompile(`^(?:(?:Linke|Rechte|Mittlere) Maustaste|Mausrad|(?:Left|Right|Middle) mouse\w*(?: button)?|Mouse wheel|[A-Z]|F\d+|\d|[A-Z]{2,}(?:[ +]+[A-Z0-9]+)*|(?:[A-Z] / )+[A-Z])(?: \([^)]*\))?: `)

const stichwortNote = 4.2 // etwa ein Wort, das im ganzen Handbuch nur auf einer Seite steht

func inWorte(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}
