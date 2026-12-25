package companion

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"galaxyspar/internal/mcp"
)

// Auskunft holt zu einer Frage die Tatsachen aus dem Spiel. Das Modell fasst sie
// danach nur noch in Worte. Leer heisst: Dafuer braucht es die Werkzeuge.
func (c *Controller) auskunft(ctx context.Context, tools []mcp.Tool, thema string) string {
	switch thema {
	case "ships":
		c.frischeLage(ctx, tools)
		return c.schiffsbericht()
	case "money":
		c.frischeLage(ctx, tools)
		if c.buch.geld <= 0 {
			return ""
		}
		text := c.t("Auf dem Konto des Spielers sind %s Credits.", c.tausender(c.buch.geld)) + c.rechnung()
		if reErloes.MatchString(c.frage) {
			text += " " + c.t("Was ein einzelner Handel eingebracht hat, zeigt das Spiel den Begleitern nicht.")
		}
		return text
	case "missions", "enemies":
		if text := strings.TrimSpace(c.vorabblick(ctx, tools, c.frage+" "+map[string]string{"missions": "mission", "enemies": "enemy"}[thema])); text != "" {
			return text + "\n" + strings.TrimSpace(c.schiffsbericht())
		}
	case "game":
		if treffer := c.handbuchFuer(ctx, c.frage, tools); treffer != "" {
			return KuerzeText(treffer, 1200)
		}
	}
	return ""
}

var reErloes = regexp.MustCompile(`(?i)gebracht|eingebracht|verdient|gewinn|erlös|earn|made|profit`)

func (c *Controller) frischeLage(ctx context.Context, tools []mcp.Tool) {
	if tool, ok := FindeTool(tools, "state"); ok {
		if res, err := c.host.CallTool(ctx, tool.Name, map[string]any{}); err == nil && res != nil && !res.IsError {
			c.buch.lerne(res.Text())
		}
	}
}

// tausender schreibt 1369187 als 1.369.187, damit es sich vorlesen laesst.
func (c *Controller) tausender(n float64) string {
	z := strconv.FormatFloat(n, 'f', 0, 64)
	punkt := "."
	if c.spracheJetzt() == "en" {
		punkt = ","
	}
	for i := len(z) - 3; i > 0; i -= 3 {
		z = z[:i] + punkt + z[i:]
	}
	return z
}

// schiffsbericht: was die genannten oder alle Schiffe gerade tun, in ganzen Saetzen.
func (c *Controller) schiffsbericht() string {
	schiffe := c.ziele()
	if len(schiffe) == 0 {
		schiffe = nachKennung(c.buch.mitKennung())
	}
	var zeilen []string
	for _, s := range schiffe[:min(8, len(schiffe))] {
		z := fmt.Sprintf("%v %s", s["name"], c.taetigkeit(s))
		if ort := textFeld(s, "sector_name"); ort != "" {
			z += c.t(", Sektor %s", ort)
		}
		if h, ok := s["hull"].(float64); ok && s["zustand"] != nil {
			z += c.t(", beschädigt, nur noch %.0f Prozent Hülle", h)
		} else if ok && reBefinden.MatchString(c.frage) {
			z += c.t(", unbeschädigt")
		}
		if ladung := ladungsText(s["cargo"]); ladung != "" {
			z += c.t(", geladen: %s", ladung)
		}
		if grund := c.absagen[fmt.Sprint(s["id"])]; grund != "" && arbeitAus(textFeld(s, "order")) == "" {
			z += c.t(", konnte den letzten Befehl nicht ausführen: %s", grund)
		}
		zeilen = append(zeilen, strings.TrimSuffix(z, ".")+".")
	}
	return strings.Join(zeilen, "\n")
}

func ladungsText(v any) string {
	ladung, _ := v.(map[string]any)
	waren := make([]string, 0, len(ladung))
	for w := range ladung {
		waren = append(waren, w)
	}
	sort.Strings(waren)
	for i, w := range waren {
		waren[i] = fmt.Sprintf("%v %s", ladung[w], strings.ReplaceAll(w, "_", " "))
	}
	return strings.Join(waren, ", ")
}

var (
	reKauftDort = regexp.MustCompile(`^Nach (.+): kauft (.+)$`)
	reTutEtwas  = regexp.MustCompile(`^(?:Bringt|Holt|Verkauft|Kauft|Baut|Liefert|Sammelt|Repariert|Entlädt|Belädt|Lädt|Fliegt|Wartet|Folgt|Greift|Beschützt|Hält|Schleppt) `)
	reAngelegt  = regexp.MustCompile(`^(?:Angedockt|Unterwegs)\b`)
)

// taetigkeit macht aus „Nach Varna: kauft 59 Eis“ den Rest eines ganzen Satzes.
func (c *Controller) taetigkeit(s map[string]any) string {
	tut := strings.TrimSuffix(strings.TrimSpace(textFeld(s, "doing")), ".")
	arbeit := arbeitAus(textFeld(s, "order"))
	klein := func(t string) string {
		r, n := utf8.DecodeRuneInString(t)
		return string(unicode.ToLower(r)) + t[n:]
	}
	switch {
	case tut == "":
		return c.t("meldet gerade nichts")
	case reArbeitslos.MatchString(tut) && arbeit != "":
		return c.t("arbeitet selbstständig und sucht gerade das nächste Geschäft")
	case reArbeitslos.MatchString(tut):
		return c.t("hat gerade nichts zu tun")
	case c.spracheJetzt() == "en":
		return ": " + tut
	}
	if m := reKauftDort.FindStringSubmatch(tut); m != nil {
		return "fliegt nach " + m[1] + " und kauft dort " + m[2]
	}
	switch {
	case reTutEtwas.MatchString(tut):
		return klein(tut)
	case reAngelegt.MatchString(tut):
		return "ist " + klein(tut)
	}
	return "meldet: " + tut
}
