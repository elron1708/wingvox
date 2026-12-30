package kitest

import (
	"context"
	"strings"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// Probe ist das Ergebnis der Kurzpruefung.
type Probe struct {
	Modell   string
	Sekunden float64
	Befehl   bool // der verlangte Befehl kam richtig an
	Werkzeug bool // es kam ueberhaupt ein Befehl, dem Storyteller reicht das
	Antwort  bool // es kam ueberhaupt etwas Brauchbares zurueck
	Story    bool // geprueft wird der Storyteller, er steuert keine Schiffe
}

const kurzRolle = `You are Nova, the player's companion in a space game. You act only through the tools. Carry out the player's order with the tool "order" and confirm it with the tool "say" in one short sentence in the player's language.
Your ships: [` + flotte + `]
"player_ship" is the ship of the player: {` + spielerschiff + `}`

// Kurz schickt dem Modell genau eine Anfrage mit den Werkzeugen des Spiels. So
// kostet die Pruefung bei Diensten mit Tageslimit nur eine Anfrage.
func Kurz(ctx context.Context, modell provider.ChatModel) (Probe, error) {
	r := provider.Request{System: kurzRolle, MaxTokens: 800,
		Messages: []provider.Message{{Role: "user", Content: "Magpie, folge mir"}}}
	for _, t := range ersatzBefehle {
		if t.Name == "say" || t.Name == "order" {
			r.Tools = append(r.Tools, provider.ToolDef{Name: t.Name, Description: t.Description, Schema: t.InputSchema})
		}
	}
	start := time.Now()
	a, err := modell.Chat(ctx, r)
	p := Probe{Modell: modell.ActiveModel(), Sekunden: time.Since(start).Seconds()}
	if err != nil {
		return p, err
	}
	if a.Model != "" {
		p.Modell = a.Model
	}
	var rufe []Ruf
	for _, c := range a.ToolCalls {
		rufe = append(rufe, Ruf{c.Name, c.Arguments})
	}
	p.Befehl = befehl("7", `"follow"`, "99")(rufe)
	p.Werkzeug = len(rufe) > 0
	p.Antwort = len(rufe) > 0 || strings.TrimSpace(a.Text) != ""
	return p, nil
}

// kurzAufgaben: Befehl, Frage und zweiter Befehl zeigen, ob die lokale KI laeuft.
const kurzAufgaben = 3

// KurzLokal prueft ein lokales Modell mit den ersten Funkaufgaben. Kleine Modelle
// brauchen dafuer die echte Begleiter-Schleife mit ihren Hilfen.
func KurzLokal(ctx context.Context, name string, modell provider.ChatModel, cfg config.Config, tools []mcp.Tool, ordner string) (Bericht, error) {
	return pruefe(ctx, aufgaben[:kurzAufgaben], name, modell, cfg, tools, ordner, nil)
}
