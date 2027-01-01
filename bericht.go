package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"galaxyspar/internal/companion"
	"galaxyspar/internal/protokoll"
)

// Meldung 21 auf GitHub: Wer einen Fehler meldet, speichert mit einem Klick, was
// Wingvox gerade im Speicher hat. Von selbst schreibt Wingvox weiterhin nichts mit
// und schickt nichts weg.

var (
	reNameImLog = regexp.MustCompile(`"(?:name|ship_name|sector_name|docked_at_name|pilot|from|to|player)"\s*:\s*"([^"]{2,80})"`)
	reNutzer    = regexp.MustCompile(`(?i)([a-z]:[\\/]+users[\\/]+)[^\\/"\r\n]+`)
	reMail      = regexp.MustCompile(`[\w.+-]+@[\w-]+\.[\w.-]+`)
)

// berichtText baut die Datei. kopf sind Angaben zu Version, KI und PC.
func berichtText(t func(string, ...any) string, kopf []string, logs []companion.LogEntry, crew []string, ohneNamen bool) string {
	slices.SortStableFunc(logs, func(a, b companion.LogEntry) int { return a.Zeit.Compare(b.Zeit) })
	var b strings.Builder
	for _, l := range logs {
		fmt.Fprintf(&b, "%s [%s] %s\n", l.Zeit.Local().Format("15:04:05"), l.Art, strings.ReplaceAll(l.Text, "\n", "\n         "))
	}
	text := b.String()
	hinweis := t("Die Namen stehen im Klartext darin.")
	if ohneNamen {
		hinweis = t("Namen von Begleitern, Schiffen und Orten sind ersetzt, soweit Wingvox sie erkennt.")
		text = ersetzeNamen(t, text, crew)
	}
	kopf = append(slices.Clone(kopf), hinweis, t("Was du der Crew gesagt hast, steht mit darin. Lies die Datei durch, bevor du sie weitergibst."),
		t("Wingvox behält nur die letzten Zeilen im Speicher. Frühere fehlen hier."))
	return protokoll.Bereinige(strings.Join(kopf, "\n") + "\n\n" + text)
}

// ersetzeNamen gibt jedem Namen einen festen Ersatz, damit der Ablauf lesbar bleibt.
func ersetzeNamen(t func(string, ...any) string, text string, crew []string) string {
	ersatz := map[string]string{}
	var namen []string
	nimm := func(name, muster string) {
		name = strings.TrimSpace(name)
		if len([]rune(name)) < 2 || ersatz[strings.ToLower(name)] != "" {
			return
		}
		ersatz[strings.ToLower(name)] = t(muster, len(ersatz)+1)
		namen = append(namen, name)
	}
	for _, n := range crew {
		nimm(n, "Begleiter-%d")
	}
	for _, m := range reNameImLog.FindAllStringSubmatch(text, -1) {
		nimm(m[1], "Name-%d")
	}
	text = reMail.ReplaceAllString(reNutzer.ReplaceAllString(text, "${1}…"), "…")
	if len(namen) == 0 {
		return text
	}
	slices.SortStableFunc(namen, func(a, b string) int { return len(b) - len(a) }) // „Jäger 12“ vor „Jäger 1“
	for i, n := range namen {
		namen[i] = regexp.QuoteMeta(n)
	}
	// \b kennt keine Umlaute, darum die Nachbarzeichen selbst pruefen.
	re := regexp.MustCompile(`(?i)` + strings.Join(namen, "|"))
	var b strings.Builder
	ende := 0
	for _, s := range re.FindAllStringIndex(text, -1) {
		if reBuchstabeEnde.MatchString(text[:s[0]][max(0, s[0]-4):]) || reBuchstabeAnfang.MatchString(text[s[1]:min(len(text), s[1]+4)]) {
			continue
		}
		b.WriteString(text[ende:s[0]])
		b.WriteString(ersatz[strings.ToLower(text[s[0]:s[1]])])
		ende = s[1]
	}
	b.WriteString(text[ende:])
	return b.String()
}

var (
	reBuchstabeEnde   = regexp.MustCompile(`[\p{L}\p{N}]$`)
	reBuchstabeAnfang = regexp.MustCompile(`^(?:\p{N}|\p{L}{2})`) // „Novas“ zaehlt als Nova
)

func berichtName(jetzt time.Time) string {
	return "Wingvox-Fehlerbericht-" + jetzt.Format("2006-01-02-150405") + ".txt"
}
