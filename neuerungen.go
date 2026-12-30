package main

import (
	_ "embed"
	"regexp"
	"strings"

	"galaxyspar/internal/updatecheck"
	"galaxyspar/internal/webui"
)

// Die Neuerungen stehen nur einmal, in der README unter „Neu in vX“. Von dort
// kommen sie auch ins Programm.
//
//go:embed README.md
var liesmich string

var (
	reNeuIn = regexp.MustCompile(`(?m)^## Neu in v(\d+\.\d+\.\d+)\s*$`)
	reNeu   = regexp.MustCompile(`(?m)^- \*\*(.+?):?\*\*:?\s*(.*)$`)
)

const hoechstensNeu = 3 // Versionen auf einmal, wer lange weg war, liest sonst ewig

func groesser(a, b string) bool {
	ja, err := updatecheck.VersionGroesser(a, b)
	return err == nil && ja
}

// neuerungen liefert, was seit der Version seit dazukam, das Neueste zuerst.
// Ist seit leer oder schon aktuell, kommt nur die laufende Version.
func neuerungen(text, seit, version, sprache string) (out []webui.Neuerung) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	stellen := reNeuIn.FindAllStringSubmatchIndex(text, -1)
	for _, m := range stellen {
		v, teil := text[m[2]:m[3]], text[m[1]:]
		neuer := seit != "" && groesser(v, seit) && !groesser(v, version)
		if v != version && !neuer {
			continue
		}
		if i := strings.Index(teil, "\n## "); i >= 0 {
			teil = teil[:i]
		}
		de, en, _ := strings.Cut(teil, "**English**")
		if sprache == "en" {
			de = en
		}
		n := webui.Neuerung{Version: v}
		for _, p := range reNeu.FindAllStringSubmatch(de, -1) {
			n.Punkte = append(n.Punkte, webui.NeuerungPunkt{Titel: p[1], Text: strings.ReplaceAll(p[2], "`", "")})
		}
		if len(n.Punkte) > 0 {
			out = append(out, n)
		}
		if len(out) == hoechstensNeu {
			break
		}
	}
	return out
}
