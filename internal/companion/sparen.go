package companion

import "time"

// Der Sparschalter („Token sparen“) drosselt nur Cloud-Modelle und nur, was der
// Spieler nicht selbst angestossen hat: Zwischen zwei ungefragten Anfragen liegt
// eine Pause, Meldungen dazwischen kommen gesammelt mit der naechsten mit, und
// der Verlauf ist kuerzer. Fragen und Befehle gehen immer sofort durch. Ohne den
// Schalter gibt allein das Spiel den Takt vor.

// spielStunden: So lange soll beim Sparen ein Tageskontingent reichen.
const spielStunden = 4

// sparVerlauf: so viele Nachrichten bleiben beim Sparen im Verlauf.
const sparVerlauf = 16

// SetzeSparen schaltet das Sparen um, auch waehrend die Crew verbunden ist.
func (c *Controller) SetzeSparen(an bool) {
	c.mu.Lock()
	c.cfg.SparModus = an
	c.mu.Unlock()
}

func (c *Controller) spart() bool {
	if c.istLokal() {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg.SparModus
}

// sparPause: Abstand zur letzten Anfrage, ab dem eine ungefragte Meldung wieder
// eine eigene Anfrage wert ist. „Oft“ und „Ab und zu“ gelten weiter.
func sparPause(stufe string, k ereignisKlasse) time.Duration {
	oft := stufe == redenOft
	switch k {
	case klasseGefahr:
		if oft {
			return 10 * time.Second
		}
		return 30 * time.Second
	case klasseWichtig:
		if oft {
			return 15 * time.Second
		}
		return time.Minute
	case klasseKollege:
		if oft {
			return time.Minute
		}
	case klasseLage:
		if oft {
			return 45 * time.Second
		}
	default:
		return 0 // Spieler, neue Rolle, unbekanntes Format
	}
	return 4 * time.Minute
}

// sparWartet meldet, ob diese Meldung beim Sparen auf die naechste warten soll.
// Eine Lage, in der sich nur Zahlen geaendert haben, wartet dreimal so lange.
func (c *Controller) sparWartet(k ereignisKlasse, raw string, jetzt time.Time) bool {
	sig := reZiffern.ReplaceAllString(NormalisiereText(raw), "#")
	gleich := sig == c.letzteSignatur
	if k == klasseGefahr && gleich {
		k = klasseLage
	}
	pause := sparPause(c.stufe(), k)
	if k == klasseLage && gleich {
		pause *= 3
	}
	if pause > 0 && !c.letzteAnfrage.IsZero() && jetzt.Sub(c.letzteAnfrage) < pause {
		return true
	}
	c.letzteSignatur = sig
	return false
}
