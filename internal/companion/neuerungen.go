package companion

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"galaxyspar/internal/wissen"
)

// Was sich im Spiel geaendert hat, steht in der Aenderungsliste im Spielordner.
// Sie waechst mit jedem Update, also liest Wingvox sie bei jedem Verbinden neu.

var (
	reNeuerung = regexp.MustCompile(`(?i)was (?:ist|gibt'?s|gibt es)(?: \S+){0,3} neu|neuerung|changelog|änderungsliste|\bpatch|\bupdates?\b|spielversion|(?:neue[nr]?|letzte[nr]?) version|what'?s new|what is new|release notes`)
	reNummer   = regexp.MustCompile(`\d+\.\d+(?:\.\d+)?`)
)

// So viele Ueberschriften passen neben der Frage ins Gedaechtnis eines kleinen Modells.
const maxNeuerungen = 120

// neuerungen liefert die Punkte, die zur Frage passen. Das Modell sieht erst nur
// die Ueberschriften und liest dann, was es davon ausgewaehlt hat.
func (c *Controller) neuerungen(ctx context.Context) string {
	liste := c.passendeVersion(c.frage)
	if len(liste) == 0 {
		return ""
	}
	liste = liste[:min(len(liste), maxNeuerungen)]
	var titel strings.Builder
	for i, a := range liste {
		fmt.Fprintf(&titel, "%d. [%s] %s\n", i+1, a.Version, a.Titel)
	}
	system := c.t("Das sind die Neuerungen im Weltraumspiel Galaxy Unwritten, die neueste Version zuerst. Nenne die Nummern der höchstens drei Punkte, die zur Frage des Spielers passen. Fragt er allgemein, nimm die spannendsten aus der neuesten Version.") + "\n\n" + titel.String()
	schema := json.RawMessage(fmt.Sprintf(`{"type":"object","properties":{"punkte":{"type":"array","minItems":1,"maxItems":3,"items":{"type":"integer","minimum":1,"maximum":%d}}},"required":["punkte"]}`, len(liste)))
	var wahl struct {
		Punkte []int `json:"punkte"`
	}
	_ = json.Unmarshal([]byte(c.kurzeAnfrage(ctx, "neuerungen", system, c.t("Frage: %s", KuerzeText(c.frage, 400)), schema, 40)), &wahl)
	da := map[int]bool{}
	var punkte []wissen.Aenderung
	for _, n := range wahl.Punkte {
		if n > 0 && n <= len(liste) && !da[n] {
			da[n] = true
			punkte = append(punkte, liste[n-1])
		}
	}
	if len(punkte) == 0 {
		punkte = liste[:min(len(liste), 3)]
	}
	// Die Liste gibt es nur auf Englisch. In einem Schritt uebersetzen und
	// antworten geht bei einem kleinen Modell schief, also erst uebersetzen.
	if c.spracheJetzt() != "en" {
		for i, a := range punkte {
			antwort := argumentAlsMap(c.kurzeAnfrage(ctx, "uebersetzen", uebersetze, a.Titel+": "+wissen.Kuerzen(a.Text, 300), satzForm, 160))
			if satz := strings.TrimSpace(textFeld(antwort, "deutsch")); satz != "" {
				punkte[i].Titel, punkte[i].Text = "", satz
			}
		}
	}
	return c.neuerungsText(punkte, 300)
}

const uebersetze = "Übersetze diese Neuerung aus einem Weltraumspiel in einfaches, natürliches Deutsch. Sag in ein bis zwei kurzen Sätzen, was der Spieler davon hat. Lass nichts Falsches dazukommen."

var satzForm = json.RawMessage(`{"type":"object","properties":{"deutsch":{"type":"string"}},"required":["deutsch"]}`)

// neuerungenZu sucht ohne KI, fuer das Werkzeug nachschlagen der Cloud-Modelle.
func (c *Controller) neuerungenZu(stichwort string) string {
	liste := c.passendeVersion(stichwort)
	var treffer []wissen.Aenderung
	for _, w := range strings.Fields(strings.ToLower(stichwort)) {
		if len(w) < 4 || reNeuerung.MatchString(w) || w == "version" {
			continue
		}
		for _, a := range liste {
			if strings.Contains(strings.ToLower(a.Titel), w) {
				treffer = append(treffer, a)
			}
		}
	}
	if len(treffer) == 0 && len(liste) > 0 { // allgemein gefragt: die neueste Version ganz
		for _, a := range liste {
			if a.Version == liste[0].Version {
				treffer = append(treffer, a)
			}
		}
	}
	return c.neuerungsText(treffer, 0)
}

func (c *Controller) passendeVersion(frage string) []wissen.Aenderung {
	nummer := reNummer.FindString(frage)
	if nummer == "" {
		return c.aenderungen
	}
	var out []wissen.Aenderung
	for _, a := range c.aenderungen {
		if a.Version == nummer {
			out = append(out, a)
		}
	}
	return out
}

func (c *Controller) neuerungsText(punkte []wissen.Aenderung, laenge int) string {
	if len(punkte) == 0 {
		return ""
	}
	neueste := c.aenderungen[0]
	zeilen := []string{c.t("Neueste Version des Spiels: %s vom %s.", neueste.Version, neueste.Datum)}
	for _, a := range punkte {
		text := a.Text
		if laenge > 0 {
			text = wissen.Kuerzen(text, laenge)
		}
		if a.Titel != "" {
			text = a.Titel + ". " + text
		}
		zeilen = append(zeilen, c.t("Neu in %s: %s", a.Version, text))
	}
	return strings.Join(zeilen, "\n")
}
