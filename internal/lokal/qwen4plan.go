package lokal

import (
	"fmt"
	"runtime"
)

// Bedarf von Qwen4 (Fassung UD-IQ2_XXS, 32K Kontext) in GiB, gemessen auf einer
// RTX 5070 Ti mit 32 GB Arbeitsspeicher.
const (
	qwen4Karte    = 3.1  // alles ausser den Experten, samt Gespraech
	qwen4Ganz     = 13.0 // dazu alle Experten auf der Karte
	qwen4RAM      = 12.1 // Experten im Arbeitsspeicher
	qwen4RAMCache = 1.1  // kommt dazu, sobald die Karte haeufige Experten haelt
	qwen4RAMWenig = 7.0  // darunter wartet er zu oft auf die SSD
	qwen4RAMOhne  = 1.5  // wenn alles auf der Karte liegt

	// Was frei bleiben muss, damit Spiel, Windows und Aufnahme Luft haben. Mit
	// 0,8 GB freier Karte ruckelte das Spiel beim Sektorwechsel.
	luftKarte = 1.5
	luftRAM   = 2.5
	// Mehr Platz auf der Karte nimmt er sich nur, wenn danach so viel frei bleibt.
	luftMehr = 3.0
)

// Spitzen neben der KI, gemessen auf einem PC mit 16-GB-Karte und 32 GB
// Arbeitsspeicher samt Aufnahme. Nur fuer die Vorhersage, solange das Spiel
// nicht laeuft; sonst zaehlt, was wirklich frei ist.
const (
	spitzeKarte = 9.0 + 1.6
	spitzeRAM   = 14.0 + 3.0
)

// Qwen4Plan sagt, wie Qwen4 auf diesen PC verteilt wird.
type Qwen4Plan struct {
	Geht        bool
	KarteFehlt  bool    // zu wenig Platz auf der Karte, sonst fehlt Arbeitsspeicher
	Ganz        bool    // alles auf der Karte
	CacheGB     float64 // Platz fuer haeufige Experten auf der Karte
	VonSSD      bool    // nicht alle Experten passen in den Arbeitsspeicher, der Rest kommt von der SSD
	KarteBedarf float64
	RAMBedarf   float64
}

// PlaneQwen4 verteilt das Modell nach dem freien Speicher in GiB, gemessen bei
// geladenem Spielstand und ohne laufende KI.
func PlaneQwen4(karteFrei, ramFrei float64) Qwen4Plan {
	platz := ramFrei - luftRAM
	switch {
	case karteFrei < qwen4Karte+luftKarte:
		return Qwen4Plan{KarteFehlt: true}
	case karteFrei >= qwen4Ganz+luftMehr && platz >= qwen4RAMOhne:
		return Qwen4Plan{Geht: true, Ganz: true, KarteBedarf: qwen4Ganz, RAMBedarf: qwen4RAMOhne}
	case platz < qwen4RAMWenig:
		return Qwen4Plan{}
	}
	p := Qwen4Plan{Geht: true, KarteBedarf: qwen4Karte}
	// Haeufige Experten auf der Karte: 0,5 GB verdoppeln das Tempo (68 statt 35
	// Token/s), 1,5 GB bringen 87, 2 GB nur noch 92.
	switch {
	case karteFrei >= qwen4Karte+1.5+luftMehr:
		p.CacheGB = 1.5
	case karteFrei >= qwen4Karte+1+luftKarte:
		p.CacheGB = 1
	case karteFrei >= qwen4Karte+0.5+luftKarte:
		p.CacheGB = 0.5
	}
	p.KarteBedarf += p.CacheGB
	braucht := qwen4RAM
	if p.CacheGB > 0 {
		braucht += qwen4RAMCache
	}
	p.RAMBedarf, p.VonSSD = min(platz, braucht), platz < braucht
	return p
}

// SchaetzeQwen4 sagt vorher, ob Qwen4 neben dem Spiel Platz haben wird.
func SchaetzeQwen4(karteGB, ramGB float64) Qwen4Plan {
	return PlaneQwen4(karteGB-spitzeKarte, ramGB-spitzeRAM)
}

// Qwen4Schalter gelten auf jedem PC. Kurz nachdenken: halb so viel Text, im
// nachgestellten Spiel nicht schlechter. Zwischenstaende: Ohne sie liest es alles
// neu, sobald das Gespraech anders weitergeht. Grosse Lesestuecke: doppelt so schnell.
// Kleineres Gedaechtnisformat: 350 MB weniger auf der Karte, gleich schnell.
var Qwen4Schalter = []string{"-c", "32768", "-np", "1", "-ngl", "99", "--jinja",
	"--reasoning-effort", "low", "--reasoning-budget", "400", "-cram", "1024", "-cms", "512", "-ctxcp", "24",
	"-b", "2048", "-ub", "2048", "-ctk", "q8_0", "-ctv", "q8_0"}

// Schalter sind die passenden Angaben fuer llama-server.
func (p Qwen4Plan) Schalter() []string {
	// Das Spiel braucht auch Kerne; mehr als sechs brachten hier kaum Tempo.
	kerne := fmt.Sprint(max(2, min(6, runtime.NumCPU()/2)))
	out := append([]string{"-t", kerne, "-tb", kerne}, Qwen4Schalter...)
	if !p.Ganz {
		out = append(out, "--cpu-moe")
	}
	if p.CacheGB > 0 {
		out = append(out, "--moe-cache-mib", fmt.Sprint(int(p.CacheGB*1024)))
	}
	return out
}
