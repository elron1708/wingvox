package companion

import (
	"time"

	"galaxyspar/internal/mitschnitt"
	"galaxyspar/internal/provider"
)

const kontextVoll = 80 // Prozent, ab hier warnt das Protokoll

// notiereKI schreibt zu jeder Anfrage an die KI auf, wofuer sie war, was sie
// bekam und wie voll der Kontext dabei wurde. Nur so laesst sich spaeter sagen,
// ob das Modell etwas nicht verstanden oder nur nie gelesen hat.
func (c *Controller) notiereKI(zweck string, runde int, req provider.Request, antwort *provider.Response, err error, gefragt time.Time) {
	z := map[string]any{"zweck": zweck, "modell": c.aktuellesModell(), "ms": time.Since(gefragt).Milliseconds(), "lokal": c.istLokal()}
	if runde > 0 {
		z["runde"] = runde
	}
	if n := len(req.Messages); n > 0 {
		z["gelesen"] = req.Messages[n-1].Content
	}
	verlauf := 0
	for i, m := range req.Messages {
		if i < len(req.Messages)-1 {
			verlauf += len([]rune(m.Content))
			for _, tc := range m.ToolCalls {
				verlauf += len(tc.Arguments)
			}
		}
	}
	werkzeuge := len(req.Format)
	for _, t := range req.Tools {
		werkzeuge += len(t.Name) + len(t.Description) + len(t.Schema)
	}
	z["zeichen"] = map[string]int{"anleitung": len([]rune(req.System)), "werkzeuge": werkzeuge, "verlauf": verlauf, "nachrichten": len(req.Messages)}
	// Die Anleitung aendert sich selten und steht deshalb nur beim ersten Mal da.
	if mitschnitt.Pfad() != "" && c.notierteAnleitung[zweck] != req.System {
		if c.notierteAnleitung == nil {
			c.notierteAnleitung = map[string]string{}
		}
		c.notierteAnleitung[zweck] = req.System
		z["anleitung"] = req.System
	}
	if err != nil {
		z["fehler"] = provider.Redact(err.Error(), c.schluessel())
	}
	if antwort != nil {
		ein, aus := antwort.Usage.InputTokens, antwort.Usage.OutputTokens
		z["text"], z["aufrufe"] = provider.Redact(antwort.Text, c.schluessel()), antwort.ToolCalls
		z["token"], z["ende"] = []int{ein, aus}, antwort.FinishReason
		if n := antwort.Usage.CachedTokens; n > 0 {
			z["token_verguenstigt"] = n
		}
		if antwort.FinishReason == "length" {
			z["abgeschnitten"] = true
			c.protokoll("info", c.t("Die Antwort der KI wurde abgeschnitten (%s).", zweck))
		}
		if m := antwort.Messung; m != nil {
			prozent := 0
			if m.KontextGrenze > 0 {
				prozent = (ein + aus) * 100 / m.KontextGrenze
			}
			z["kontext"] = map[string]int{"belegt": ein + aus, "grenze": m.KontextGrenze, "prozent": prozent}
			z["dauer_ms"] = map[string]int64{"laden": m.Laden.Milliseconds(), "lesen": m.Lesen.Milliseconds(), "schreiben": m.Schreiben.Milliseconds()}
			if m.ModellBytes > 0 {
				z["speicher_mb"] = map[string]int64{"modell": m.ModellBytes >> 20, "grafikkarte": m.GrafikBytes >> 20}
			}
			c.protokoll("info", c.t("Kontext: %d von %d Token belegt (%d %%), %s.", ein+aus, m.KontextGrenze, prozent, zweck))
			if prozent >= kontextVoll {
				c.protokoll("info", c.t("Der Kontext ist fast voll. Die KI vergisst dann den Anfang."))
			}
		}
	}
	c.notiere("ki", z)
}

// notiereGespraech fasst einen Funkspruch des Spielers in einer Zeile zusammen.
func (c *Controller) notiereGespraech(fakten, antwort string, beginn time.Time) {
	z := map[string]any{"gesagt": c.frage, "tatsachen": fakten, "antwort": antwort, "ms": time.Since(beginn).Milliseconds()}
	if c.deut != nil {
		z["verstanden"], z["sinn"] = c.deut.text(), c.deut.sinn
	}
	c.notiere("gespraech", z)
}

func zweckDerRunde(erzaehler bool, figur string) string {
	switch {
	case erzaehler && figur != "":
		return "figur"
	case erzaehler:
		return "erzählen"
	}
	return "werkzeuge"
}
