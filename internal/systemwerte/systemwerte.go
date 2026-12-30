// Package systemwerte schreibt in Testversionen mit, wie stark Spiel, KI und
// Wingvox den PC belasten. Daran laesst sich sehen, wo noch zu sparen ist. Es
// misst nur, solange ein Mitschnitt laeuft, und nennt keine fremden Programme.
package systemwerte

import (
	"math"
	"strconv"
	"strings"
)

// Die Programme, um die es geht. Alles Uebrige zaehlt zusammen als andere.
const (
	spiel   = "spiel"
	ki      = "ki"
	wingvox = "wingvox"
	andere  = "andere"
)

type prozess struct {
	pid, eltern uint32
	name        string
}

// gruppen ordnet jeden Prozess Spiel, KI oder Wingvox zu. Hilfsprogramme zaehlen
// zu dem Programm, das sie gestartet hat, etwa das Fenster zu Wingvox. Ollama
// startet Wingvox selbst, darum geht der eigene Name vor.
func gruppen(liste []prozess, selbst uint32, istSpiel func(string) bool) map[uint32]string {
	eltern, eigene := map[uint32]uint32{}, map[uint32]string{}
	for _, p := range liste {
		eltern[p.pid] = p.eltern
		n := strings.ToLower(p.name)
		switch {
		case p.pid == selbst:
			eigene[p.pid] = wingvox
		case strings.HasPrefix(n, "ollama") || strings.HasPrefix(n, "llama-server"):
			eigene[p.pid] = ki
		case istSpiel(p.name):
			eigene[p.pid] = spiel
		}
	}
	out := map[uint32]string{}
	for _, p := range liste {
		for pid, tiefe := p.pid, 0; tiefe < 8 && pid != 0; pid, tiefe = eltern[pid], tiefe+1 {
			if g := eigene[pid]; g != "" {
				out[p.pid] = g
				break
			}
		}
	}
	return out
}

// instanz zerlegt „pid_1234_luid_0x0_0x1_phys_0_eng_3_engtype_3D“.
func instanz(name string) (pid uint32, art string) {
	rest, ok := strings.CutPrefix(name, "pid_")
	if !ok {
		return 0, ""
	}
	nr, _, _ := strings.Cut(rest, "_")
	n, err := strconv.ParseUint(nr, 10, 32)
	if err != nil {
		return 0, ""
	}
	_, art, _ = strings.Cut(rest, "engtype_")
	return uint32(n), art
}

func gruppe(g map[uint32]string, pid uint32) string {
	if n := g[pid]; n != "" {
		return n
	}
	return andere
}

func rund(x float64) float64 { return math.Round(x*10) / 10 }

func mb(bytes uint64) uint64 { return bytes >> 20 }

// nvidia liest „65, 210.53, 98, 2700“ in der Reihenfolge der Namen.
func nvidia(zeile string, namen []string) map[string]any {
	zeile, _, _ = strings.Cut(zeile, "\n")
	z := map[string]any{}
	for i, w := range strings.Split(zeile, ",") {
		if x, err := strconv.ParseFloat(strings.TrimSpace(w), 64); err == nil && i < len(namen) {
			z[namen[i]] = x
		}
	}
	return z
}
