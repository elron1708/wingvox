package wissen

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Aenderung ist ein Punkt aus der Aenderungsliste, die das Spiel mitbringt.
type Aenderung struct {
	Version, Datum, Titel, Text string
}

var (
	reVersion = regexp.MustCompile(`^## \[(\d[\d.]*)\](?:\s*\S\s*(\d{4}-\d\d-\d\d))?`)
	rePunkt   = regexp.MustCompile(`^- \*\*(.+?):?\*\*:?\s*(.*)$`)
)

// Aenderungen liest die Aenderungsliste im Spielordner, die neueste Version
// zuerst. Sie steht dort nur auf Englisch.
func Aenderungen(spielOrdner string) []Aenderung {
	for _, unter := range []string{"GalaxyUnwritten", ""} {
		if roh, err := os.ReadFile(filepath.Join(spielOrdner, unter, "Content", "Data", "Changelog.md")); err == nil {
			return LiesAenderungen(string(roh))
		}
	}
	return nil
}

// LiesAenderungen laesst weg, was noch keine Versionsnummer hat.
func LiesAenderungen(text string) (out []Aenderung) {
	version, datum := "", ""
	for _, z := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(z, "## ") {
			version, datum = "", ""
			if m := reVersion.FindStringSubmatch(z); m != nil {
				version, datum = m[1], m[2]
			}
		} else if m := rePunkt.FindStringSubmatch(z); m != nil && version != "" {
			out = append(out, Aenderung{version, datum, m[1], m[2]})
		}
	}
	return out
}
