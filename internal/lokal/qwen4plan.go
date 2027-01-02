package lokal

import (
	"fmt"
	"math"
	"runtime"
	"slices"
)

// Bedarf von Qwen4 (Fassung UD-IQ2_XXS, 32K Kontext) in GiB, gemessen auf einer
// RTX 5070 Ti mit 32 GB Arbeitsspeicher.
const (
	qwen4Karte    = 3.1  // alles ausser den Experten, samt Gespraech
	qwen4Klein    = 2.75 // dasselbe mit kleinen Lesestuecken
	qwen4Halb     = 1.75 // dasselbe, aber nur 20 Schichten auf der Karte
	qwen4Null     = 0.85 // die Karte hilft nur beim Lesen
	qwen4Vulkan   = 3.5  // wie qwen4Karte, aber ueber Vulkan ohne haeufige Experten
	qwen4Ganz     = 13.0 // dazu alle Experten auf der Karte
	qwen4RAM      = 12.1 // Experten im Arbeitsspeicher
	qwen4RAMCache = 1.1  // kommt dazu, sobald die Karte haeufige Experten haelt
	// Die seltenen rund 3 GB duerfen von der SSD kommen. Mit nur 7 GB dauerten
	// Folgefragen 20 Sekunden, das ist Dan zu lang. 10 ist geschaetzt.
	qwen4RAMWenig = 10.0
	// Darunter teilt das Programm von llama.cpp die Experten auf, siehe sparprogramm.go.
	// Gemessen mit halb so viel Platz fuer Experten wie frei war.
	// Mit 8 GB dauerten Folgefragen meist 7, hoechstens 24 s, mit 6 GB 13,5 und 41.
	sparRAMFrei  = 7.5
	qwen4RAMOhne = 1.5 // wenn alles auf der Karte liegt

	// Was frei bleiben muss, damit Spiel, Windows und Aufnahme Luft haben. Mit
	// 0,8 GB freier Karte ruckelte das Spiel beim Sektorwechsel.
	luftKarte = 2.0
	luftKlein = 1.0 // auf kleinen Karten: lieber knapp als gar nicht
	luftRAM   = 2.5
	// Mehr als 0,5 GB fuer haeufige Experten bringen nur wenige Zehntelsekunden. In
	// zwei Mitschnitten brauchte das Spiel spaeter bis zu 3 GB mehr als beim
	// Verbinden, darum muss dafuer viel frei sein.
	luftMehr = 4.0
	luftViel = 5.0
	luftGanz = 3.0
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
	Vulkan      bool    // Karten von AMD und Intel
	Ganz        bool    // alles auf der Karte
	Klein       bool    // liest in kleinen Stuecken, das spart Platz auf der Karte
	Halb        bool    // rechnet zur Haelfte auf dem Prozessor: 14 Token/s, Folgefragen um 11 s
	Prozessor   bool    // kein Platz auf der Karte: 9 Token/s, Folgefragen um 14 s, die erste Minuten
	CacheGB     float64 // Platz fuer haeufige Experten auf der Karte
	VonSSD      bool    // nicht alle Experten passen in den Arbeitsspeicher, der Rest kommt von der SSD
	Stufen      bool    // Karte, Arbeitsspeicher und SSD teilen sich die Experten, siehe sparprogramm.go
	HalteGB     float64 // dabei der Platz fuer Experten im Arbeitsspeicher
	MerkenMB    int     // Arbeitsspeicher fuer die Gespraeche der Crew, 0: 1.024 MB
	KarteBedarf float64
	RAMBedarf   float64
}

// PlaneQwen4 verteilt das Modell nach dem freien Speicher in GiB, gemessen bei
// geladenem Spielstand und ohne laufende KI.
func PlaneQwen4(karteFrei, ramFrei float64, vulkan bool) Qwen4Plan {
	platz := ramFrei - luftRAM
	switch {
	case karteFrei >= qwen4Ganz+luftGanz && platz >= qwen4RAMOhne:
		return Qwen4Plan{Geht: true, Vulkan: vulkan, Ganz: true, KarteBedarf: qwen4Ganz, RAMBedarf: qwen4RAMOhne}
	case platz < qwen4RAMWenig:
		return planeStufen(karteFrei, ramFrei, vulkan)
	}
	p := Qwen4Plan{Geht: true, Vulkan: vulkan, KarteBedarf: qwen4Karte}
	// Haeufige Experten auf der Karte: 0,5 GB verdoppeln das Tempo (68 statt 35
	// Token/s), 1,5 GB bringen 87, 2 GB nur noch 92. Ueber Vulkan lohnen sich erst
	// 1,5 GB (31 statt 24), 0,5 GB bremsen sogar (18).
	switch {
	case vulkan && karteFrei >= qwen4Karte+1.5+luftKarte:
		p.CacheGB = 1.5
	case vulkan && karteFrei >= qwen4Vulkan+luftKarte:
		p.KarteBedarf = qwen4Vulkan
	case vulkan && karteFrei >= qwen4Klein+luftKlein:
		p.Klein, p.KarteBedarf = true, qwen4Klein
	case !vulkan && karteFrei >= qwen4Karte+1.5+luftViel:
		p.CacheGB = 1.5
	case !vulkan && karteFrei >= qwen4Karte+1+luftMehr:
		p.CacheGB = 1
	case !vulkan && karteFrei >= qwen4Karte+0.5+luftKarte:
		p.CacheGB = 0.5
	case !vulkan && karteFrei >= qwen4Klein+0.25+luftKlein: // 57 Token/s, liest halb so schnell
		p.Klein, p.KarteBedarf, p.CacheGB = true, qwen4Klein, 0.25
	case karteFrei >= qwen4Halb+luftKlein:
		p.Klein, p.Halb, p.KarteBedarf = true, true, qwen4Halb
	case karteFrei >= qwen4Null+luftKlein:
		p.Prozessor, p.KarteBedarf = true, qwen4Null
	default:
		p.Prozessor, p.KarteBedarf = true, 0
	}
	p.KarteBedarf += p.CacheGB
	braucht := qwen4RAM
	if p.CacheGB > 0 {
		braucht += qwen4RAMCache
	}
	p.RAMBedarf, p.VonSSD = min(platz, braucht), platz < braucht
	// Neben dem Spiel war ein Gespraech mit 24 Zwischenstaenden 480 bis 1.140 MB gross,
	// in 1.024 MB passte kaum eines, und die Crew las fast jedes Mal alles neu.
	switch {
	case platz >= braucht+2:
		p.MerkenMB, p.RAMBedarf = 3072, braucht+2
	case platz >= braucht+1:
		p.MerkenMB, p.RAMBedarf = 2048, braucht+1
	}
	return p
}

// planeStufen verteilt auf Karte, Arbeitsspeicher und SSD. Gemessen nur mit NVIDIA.
func planeStufen(karteFrei, ramFrei float64, vulkan bool) Qwen4Plan {
	if vulkan || ramFrei < sparRAMFrei {
		return Qwen4Plan{}
	}
	p := Qwen4Plan{Geht: true, Stufen: true, VonSSD: true, HalteGB: math.Floor(ramFrei*2) / 4}
	switch {
	case karteFrei >= qwen4Karte+0.5+luftKarte:
		p.CacheGB, p.KarteBedarf = 0.5, qwen4Karte+0.5
	case karteFrei >= qwen4Klein+0.25+luftKlein:
		p.Klein, p.CacheGB, p.KarteBedarf = true, 0.25, qwen4Klein+0.25
	default:
		return Qwen4Plan{}
	}
	p.RAMBedarf = p.HalteGB + 1.2 // geschaetzt, das Uebrige ist Lesepuffer und Gespraech
	return p
}

// Kleiner ist die naechste Stufe mit weniger Platz auf der Karte, fuer den Fall,
// dass das Spiel waehrend der Runde mehr braucht.
func (p Qwen4Plan) Kleiner() (Qwen4Plan, bool) {
	alt := p
	switch {
	case p.Ganz || p.Halb || p.Prozessor || p.Vulkan && p.CacheGB == 0:
		return p, false
	case p.Vulkan:
		p.CacheGB, p.KarteBedarf = 0, qwen4Vulkan
	case p.CacheGB > 0.5:
		p.CacheGB, p.KarteBedarf = 0.5, qwen4Karte+0.5
	case !p.Klein:
		p.Klein, p.CacheGB, p.KarteBedarf = true, 0.25, qwen4Klein+0.25
	default:
		return p, false // danach kaeme nur noch die langsame Halbe
	}
	return p, p.KarteBedarf < alt.KarteBedarf
}

// Langsam sagt, ob der Spieler auf Antworten merklich warten muss.
func (p Qwen4Plan) Langsam() bool { return p.Geht && (p.Halb || p.Prozessor || p.VonSSD) }

// denken: Auf langsamen PCs hoechstens 150 statt 400 Token, in den Messfragen
// genauso richtig.
func (p Qwen4Plan) denken() string {
	if p.Langsam() && !p.Stufen {
		return "150"
	}
	return "400"
}

// Baustein ist der Teil von Ollama, der die Karte anspricht.
func (p Qwen4Plan) Baustein() string {
	switch {
	case p.KarteBedarf == 0:
		return ""
	case p.Vulkan:
		return "vulkan"
	}
	return "cuda_v13"
}

// SchaetzeQwen4 sagt vorher, ob Qwen4 neben dem Spiel Platz haben wird.
func SchaetzeQwen4(karteGB, ramGB float64) Qwen4Plan {
	return PlaneQwen4(karteGB-spitzeKarte, ramGB-spitzeRAM, false)
}

// Qwen4Schalter gelten auf jedem PC. Kurz nachdenken: halb so viel Text, im
// nachgestellten Spiel nicht schlechter. Zwischenstaende: Ohne sie liest es alles
// neu, sobald das Gespraech anders weitergeht.
// -sps: Reden zwei Begleiter abwechselnd, gleicht sich nur der Anfang ihrer
// Gespraeche. Mit dem Wert ab Werk (0,1) ueberschrieb eines das andere, und Nova las
// jedes Mal 6.000 Token neu. So hebt der Server beide auf.
// Kleineres Gedaechtnisformat: 350 MB weniger auf der Karte, gleich schnell.
var Qwen4Schalter = []string{"-c", "32768", "-np", "1", "-ngl", "99", "--jinja",
	"--reasoning-effort", "low", "--reasoning-budget", "400", "-cram", "1024", "-cms", "512", "-ctxcp", "6", "-sps", "0.8",
	"-ctk", "q8_0", "-ctv", "q8_0"}

// Schalter sind die passenden Angaben fuer llama-server.
func (p Qwen4Plan) Schalter() []string {
	// Mit den haeufigen Experten auf der Karte waren zwei Kerne so schnell wie sechs.
	kerne := 2
	if (p.CacheGB == 0 || p.Vulkan) && !p.Ganz {
		kerne = max(2, min(6, runtime.NumCPU()/2))
	}
	stueck := "2048"
	if p.Klein {
		stueck = "512"
	}
	out := append([]string{"-t", fmt.Sprint(kerne), "-tb", fmt.Sprint(kerne), "--prio", "-1", "-b", "2048", "-ub", stueck}, Qwen4Schalter...)
	out[slices.Index(out, "--reasoning-budget")+1] = p.denken()
	if p.MerkenMB > 0 {
		out[slices.Index(out, "-cram")+1] = fmt.Sprint(p.MerkenMB)
	}
	switch {
	case p.Halb:
		out[slices.Index(out, "-ngl")+1] = "20"
	case p.Prozessor:
		out[slices.Index(out, "-ngl")+1] = "0"
		if p.KarteBedarf == 0 {
			out = append(out, "--device", "none")
		}
	}
	if !p.Ganz {
		out = append(out, "--cpu-moe")
	}
	if p.CacheGB > 0 {
		out = append(out, "--moe-cache-mib", fmt.Sprint(int(p.CacheGB*1024)))
	}
	if p.Stufen {
		out = append(out, "--moe-cache-host-mib", fmt.Sprint(int(p.HalteGB*1024)))
	}
	return out
}
