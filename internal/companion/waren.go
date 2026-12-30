package companion

import (
	"fmt"
	"regexp"
	"strings"
)

// Das Spiel nennt Waren in Listen nur mit ihrem Schluessel. Gesprochen klingt
// „163 scanning arrays“ falsch, und das Modell findet die Ware nicht wieder.
var warenDeutsch = map[string]string{
	"advanced_electronics": "Hochleistungselektronik", "armour_plating_kits": "Panzerplatten-Kits", "ballistic_rounds": "Ballistische Munition",
	"colony_supplies": "Kolonievorräte", "comfort_systems": "Komfortsysteme", "diamonds": "Diamanten", "energy_cells": "Energiezellen",
	"engine_parts": "Triebwerksteile", "gold": "Gold", "helium": "Helium", "hull_panels": "Hüllenplatten", "hydrogen": "Wasserstoff", "ice": "Eis",
	"industrial_plasma": "Industrieplasma", "life_support": "Lebenserhaltungseinheiten", "life_support_units": "Lebenserhaltungseinheiten",
	"machine_guns": "Maschinengewehre", "missile_ammo": "Raketenmunition", "ore": "Erz", "platinum": "Platin", "quantum_controllers": "Quantensteuereinheiten",
	"reactor_cores": "Reaktorkerne", "scanning_arrays": "Scanner-Arrays", "scrap_metal": "Altmetall", "sealed_cargo": "Versiegelte Fracht",
	"semiconductor_matrix": "Halbleitermatrix", "shield_components": "Schildkomponenten", "silver": "Silber", "spacecraft_parts": "Raumschiffteile",
	"structural_alloy": "Strukturlegierung", "thruster_kits": "Steuerdüsen-Kits", "utility_tools": "Mehrzweckwerkzeuge", "weapon_components": "Waffenkomponenten",
}

var reMengeWare = regexp.MustCompile(`(\d+) (\pL[\pL&-]*(?: \pL[\pL&-]*)??)(?: (?:nach|bei|in|zu|von|to|at|from)\b|[.,;]|$)`)

// lerneWaren liest den Namen neuer Waren aus dem, was das Schiff gerade tut:
// „Bringt 48 Waffenkomponenten nach …“ bei 48 weapon_components an Bord.
func (b *bordbuch) lerneWaren(doing string, ladung any) {
	m := reMengeWare.FindStringSubmatch(doing)
	liste, _ := ladung.(map[string]any)
	if m == nil || len(liste) == 0 {
		return
	}
	treffer := ""
	for ware, menge := range liste {
		if fmt.Sprint(menge) == m[1] {
			if treffer != "" {
				return
			}
			treffer = ware
		}
	}
	if treffer != "" {
		if b.waren == nil {
			b.waren = map[string]string{}
		}
		b.waren[treffer] = m[2]
	}
}

func (c *Controller) wareName(schluessel string) string {
	if n := c.buch.waren[schluessel]; n != "" {
		return n
	}
	if n := warenDeutsch[schluessel]; n != "" && c.spracheJetzt() == "de" {
		return n
	}
	return strings.ReplaceAll(schluessel, "_", " ")
}
