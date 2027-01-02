package main

import (
	"errors"
	"time"

	"galaxyspar/internal/companion"
	"galaxyspar/internal/config"
	"galaxyspar/internal/kitest"
	"galaxyspar/internal/lokal"
	"galaxyspar/internal/provider"
	"galaxyspar/internal/texte"
	"galaxyspar/internal/webui"
)

// Laenger als langsamAb Sekunden wartet im Funk niemand gern.
const langsamAb = 15

type bericht struct {
	webui.KiPruefung
	sprache string
}

func (b *bericht) t(text string, args ...any) string { return texte.T(b.sprache, text, args...) }

func (b *bericht) zeile(gut bool, text string, args ...any) {
	b.Zeilen = append(b.Zeilen, webui.Befund{Gut: gut, Text: b.t(text, args...)})
	b.Gut = b.Gut && gut
}

func neuerBericht(c config.Config) *bericht {
	return &bericht{sprache: c.Sprache, KiPruefung: webui.KiPruefung{Gut: true}}
}

// berichtCloud uebersetzt die Kurzpruefung eines Dienstes in klare Saetze.
func berichtCloud(c config.Config, p provider.Profil, probe kitest.Probe, err error, jetzt time.Time) webui.KiPruefung {
	b := neuerBericht(c)
	heute, grenze := anfragenHeute(c, c.Anbieter, jetzt), c.Tagesgrenze(c.Anbieter, p.TagesGrenze)
	switch {
	case err != nil && companion.IstTageslimit(err):
		b.Titel = b.t("Für heute ist das Gratis-Kontingent aufgebraucht")
		b.zeile(false, "Morgen geht es von selbst weiter. Willst du heute noch spielen, richte unter KI einen zweiten kostenlosen Weg ein.")
	case err != nil:
		b.Titel = b.t("Die KI antwortet gerade nicht")
		text := companion.AnbieterFehlerFuer(err, c.Sprache)
		var f *companion.Fehler
		if errors.As(text, &f) {
			b.zeile(false, "%s", f.Titel+" "+f.WasTun)
		} else {
			b.zeile(false, "%s", text.Error())
		}
	default:
		b.zeile(true, "%s antwortet. Benutztes Modell: %s", b.t(p.Name), probe.Modell)
		if probe.Story {
			if probe.Werkzeug {
				b.zeile(true, "Das Modell kann Befehle des Spiels benutzen.")
			} else {
				b.zeile(false, "Das Modell hat keinen Befehl des Spiels benutzt. Prüfe noch einmal. Passiert es wieder, wähle ein anderes Modell.")
			}
		} else {
			befehlZeile(b, probe.Befehl)
		}
		tempoZeile(b, probe.Sekunden)
		b.titelNachErgebnis(probe.Befehl)
	}
	switch {
	case !p.Kostenlos:
		b.Zeilen = append(b.Zeilen, webui.Befund{Gut: true, Text: b.t("Dieser Dienst kann Geld kosten.") + " " + b.t(provider.PreisHinweis)})
	case grenze > 0:
		b.Zeilen = append(b.Zeilen, webui.Befund{Gut: heute < grenze, Text: b.t("Kostenlos, du brauchst kein Abo. Heute benutzt: %d von etwa %d Gratis-Anfragen.", heute, grenze)})
	default:
		b.Zeilen = append(b.Zeilen, webui.Befund{Gut: true, Text: b.t("Kostenlos, du brauchst kein Abo.")})
	}
	return b.KiPruefung
}

// berichtLokal macht dasselbe fuer die KI auf dem eigenen PC. keinPlatz: Das
// Modell wurde gar nicht erst geladen, weil das Spiel sonst ruckelt.
func berichtLokal(c config.Config, e kitest.Bericht, lage lokal.Speicherlage, keinPlatz bool) webui.KiPruefung {
	b := neuerBericht(c)
	if keinPlatz {
		b.Titel = b.t("Die Grafikkarte ist zu voll für die lokale KI")
		b.zeile(false, "Gerade sind %.0f von %.0f GB belegt, die KI braucht etwa %.0f GB. Das Spiel würde stark ruckeln.", lage.BelegtGB, lage.GesamtGB, lokal.BedarfGB(lokalesModell(c)))
		b.zeile(false, "Stelle im Spiel die Texturen niedriger oder wähle unter KI einen Dienst im Internet. Der braucht keinen Grafikspeicher.")
		return b.KiPruefung
	}
	if e.Abbruch != "" || len(e.Ergebnisse) == 0 {
		b.Titel = b.t("Die lokale KI antwortet nicht")
		b.zeile(false, "Klicke unter KI, „Für Fortgeschrittene“, auf „Prüfen und reparieren“ oder wähle dort einen Dienst im Internet.")
		return b.KiPruefung
	}
	name := e.Modell
	if m, ok := lokal.ModellNachID(name); ok {
		name = b.t(m.Anzeige)
	}
	b.zeile(true, "Die KI auf deinem PC antwortet. Benutztes Modell: %s", name)
	versteht := e.Treffer()*2 > len(e.Ergebnisse)
	befehlZeile(b, versteht)
	tempoZeile(b, e.Mittel())
	b.titelNachErgebnis(versteht)
	if lage.GesamtGB > 0 && c.GrakaSchonen != "leise" {
		b.Zeilen = append(b.Zeilen, webui.Befund{Gut: true, Text: b.t("Neben dem Spiel ist auf der Grafikkarte genug Platz.")})
	}
	b.Zeilen = append(b.Zeilen, webui.Befund{Gut: true, Text: b.t("Läuft auf deinem PC, ohne Konto und ohne Abo. Es fallen Stromkosten an.")})
	return b.KiPruefung
}

// berichtQwen4 prueft, ob das grosse Modell auf dem PC laeuft und gehorcht.
func berichtQwen4(c config.Config, probe kitest.Probe, err error) webui.KiPruefung {
	b := neuerBericht(c)
	if err != nil {
		b.Titel = b.t("Qwen4 läuft auf diesem PC gerade nicht")
		b.zeile(false, "%s", err.Error())
		b.zeile(false, "Spielen kannst du trotzdem: Dann übernimmt automatisch Nemotron.")
		return b.KiPruefung
	}
	b.zeile(true, "Die KI auf deinem PC antwortet. Benutztes Modell: %s", "Qwen4 35B")
	befehlZeile(b, probe.Befehl)
	tempoZeile(b, probe.Sekunden)
	b.titelNachErgebnis(probe.Befehl)
	b.Zeilen = append(b.Zeilen, webui.Befund{Gut: true, Text: b.t("Läuft auf deinem PC, ohne Konto und ohne Abo. Es fallen Stromkosten an.")})
	return b.KiPruefung
}

// mitErzaehler haengt an die Pruefung der lokalen Crew die des Storytellers an.
func mitErzaehler(crew, story webui.KiPruefung, sprache string) webui.KiPruefung {
	if !story.Gut {
		if crew.Gut {
			crew.Titel = texte.T(sprache, "Deine Crew ist bereit, der Storyteller noch nicht")
		}
		crew.Gut = false
	} else if crew.Gut {
		crew.Titel = texte.T(sprache, "Alles in Ordnung, Crew und Storyteller sind bereit")
	}
	for _, z := range story.Zeilen {
		crew.Zeilen = append(crew.Zeilen, webui.Befund{Gut: z.Gut, Text: "Storyteller: " + z.Text})
	}
	return crew
}

func befehlZeile(b *bericht, gut bool) {
	if gut {
		b.zeile(true, "Befehle kommen richtig an. Getestet mit „Magpie, folge mir“.")
	} else {
		b.zeile(false, "Der Testbefehl „Magpie, folge mir“ kam nicht richtig an. Prüfe noch einmal. Passiert es wieder, nimm unter KI einen anderen Weg.")
	}
}

func tempoZeile(b *bericht, sekunden float64) {
	if sekunden <= langsamAb {
		b.zeile(true, "Antwort nach etwa %.0f Sekunden.", max(sekunden, 1))
	} else {
		b.zeile(false, "Die Antwort hat etwa %.0f Sekunden gedauert. Das ist langsam, im Funk wartest du dann lange.", sekunden)
	}
}

func (b *bericht) titelNachErgebnis(versteht bool) {
	switch {
	case b.Gut:
		b.Titel = b.t("Alles in Ordnung, deine Crew kann reden und Befehle ausführen")
	case versteht:
		b.Titel = b.t("Es funktioniert, ist aber gerade langsam")
	default:
		b.Titel = b.t("Die KI antwortet, versteht Befehle aber nicht sicher")
	}
}
