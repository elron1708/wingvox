package lokal

import "fmt"

// Bedarf von Qwen4 (Fassung UD-IQ2_XXS, 32K Kontext) in GiB, gelesen aus der
// Modelldatei und dem Protokoll von llama-server.
const (
	qwen4Schichten = 40
	qwen4Schicht   = 9.5 / qwen4Schichten // Experten einer Schicht
	qwen4Fest      = 3.0                  // alles ausser den Experten: Gewichte 1,8, Gespraech 0,7, Rechenplatz
	qwen4Prozess   = 1.0                  // Arbeitsspeicher von llama-server ohne Experten
	qwen4MinCache  = 2.0                  // darunter wartet er zu oft auf die SSD

	// Was frei bleiben muss, damit Spiel, Windows und Aufnahme Luft haben.
	luftKarte = 0.8
	luftRAM   = 2.5
	// Experten kommen nur auf die Karte, wenn danach so viel frei bleibt: Mit
	// 15,5 von 16,3 GB belegt ruckelte das Spiel beim Sektorwechsel.
	luftExperten = 3.0
)

// Spitzen neben der KI, gemessen auf einem PC mit 16-GB-Karte und 32 GB
// Arbeitsspeicher samt Aufnahme. Nur fuer die Vorhersage, solange das Spiel
// nicht laeuft; sonst zaehlt, was wirklich frei ist.
const (
	spitzeKarte = 9.0 + 1.6
	spitzeRAM   = 14.0 + 7.5
)

// Qwen4Plan sagt, wie Qwen4 auf diesen PC verteilt wird.
type Qwen4Plan struct {
	Geht        bool
	KarteFehlt  bool    // zu wenig Platz auf der Karte, sonst fehlt Arbeitsspeicher
	AufKarte    int     // Schichten, deren Experten auf der Karte liegen
	CacheGB     float64 // Platz fuer Experten im Arbeitsspeicher
	VonSSD      bool    // nicht alle Experten passen in den Arbeitsspeicher, der Rest kommt von der SSD
	KarteBedarf float64
	RAMBedarf   float64
}

// PlaneQwen4 verteilt das Modell nach dem freien Speicher in GiB, gemessen bei
// geladenem Spielstand und ohne laufende KI.
func PlaneQwen4(karteFrei, ramFrei float64) Qwen4Plan {
	if karteFrei < qwen4Fest+luftKarte {
		return Qwen4Plan{KarteFehlt: true}
	}
	fuerExperten := max(0, karteFrei-qwen4Fest-luftExperten)
	p := Qwen4Plan{AufKarte: min(qwen4Schichten, int(fuerExperten/qwen4Schicht))}
	rest := float64(qwen4Schichten-p.AufKarte) * qwen4Schicht
	platz := ramFrei - luftRAM - qwen4Prozess
	if platz < min(rest, qwen4MinCache) {
		return Qwen4Plan{}
	}
	p.Geht, p.VonSSD, p.CacheGB = true, platz < rest, min(rest, platz)
	p.KarteBedarf = qwen4Fest + float64(p.AufKarte)*qwen4Schicht
	p.RAMBedarf = qwen4Prozess + p.CacheGB
	return p
}

// SchaetzeQwen4 sagt vorher, ob Qwen4 neben dem Spiel Platz haben wird.
func SchaetzeQwen4(karteGB, ramGB float64) Qwen4Plan {
	return PlaneQwen4(karteGB-spitzeKarte, ramGB-spitzeRAM)
}

// Qwen4Denken laesst das Modell kurz statt lang nachdenken (halb so viel Text,
// im nachgestellten Spiel nicht schlechter) und legt Zwischenstaende an: Ohne sie
// liest es alles neu, sobald das Gespraech anders weitergeht als zuvor.
var Qwen4Denken = []string{"--reasoning-effort", "low", "-cms", "512", "-ctxcp", "24"}

// Schalter sind die passenden Angaben fuer llama-server.
func (p Qwen4Plan) Schalter() []string {
	return []string{"-ngl", "99", "--n-cpu-moe", fmt.Sprint(qwen4Schichten - p.AufKarte)}
}
