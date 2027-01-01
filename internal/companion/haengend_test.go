package companion

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
)

func TestHaengenderSchrittWirdAbgeschlossen(t *testing.T) {
	var gesendet []string
	crew := &Crew{}
	neu := func(name string) *Controller {
		c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: name}, &customCallHost{callFn: func(n string, args map[string]any) (*mcp.ToolResult, error) {
			gesendet = append(gesendet, fmt.Sprint(n, args))
			return textErgebnis(`{"ok":true}`), nil
		}}, &drehbuchModell{})
		if err != nil {
			t.Fatal(err)
		}
		c.crew = crew
		return c
	}
	pilot, erz := neu("Kim"), neu("Storyteller")
	lage := `{"events":[{"event":"situation","missions":[
		{"id":41,"kind":"Story","title":"Lagebild","objective":"Schritt 2/2: Lagebild übermitteln"},
		{"id":42,"kind":"Story","title":"Jagd","objective":"Schritt 1/1: Zerstöre die Plünderer"},
		{"id":43,"kind":"Story","title":"Flug","objective":"Schritt 1/2: Nach Varna","where":{"sector_name":"Varna"}},
		{"id":44,"kind":"Delivery","title":"Fracht","objective":"Ziel: Lieferung"}]}]}`
	jetzt, tools := time.Now(), []mcp.Tool{{Name: "act"}}
	pilot.merkeHaengende(lage, jetzt)
	pilot.merkeHaengende(lage, jetzt.Add(3*time.Minute))
	erz.schliesseHaengende(context.Background(), tools, jetzt.Add(3*time.Minute))
	if len(gesendet) != 0 {
		t.Fatalf("zu frueh: %v", gesendet)
	}
	erz.schliesseHaengende(context.Background(), tools, jetzt.Add(5*time.Minute))
	if len(gesendet) != 1 || !strings.Contains(gesendet[0], "mission_step") || !strings.Contains(gesendet[0], "mission:41") {
		t.Errorf("%v", gesendet)
	}
}

func TestJederSchrittHatEinenOrt(t *testing.T) {
	c := &Controller{}
	c.erz.missionen.karte = true
	plan := func(steps ...any) []any {
		a := map[string]any{"do": "mission", "title": "Lagebild", "text": "x", "steps": steps}
		if _, fehlt := c.richteMission(context.Background(), nil, a); fehlt != "" {
			t.Fatal(fehlt)
		}
		return a["steps"].([]any)
	}
	hin := map[string]any{"goto": map[string]any{"sector": 9.0}}
	s := plan(hin, map[string]any{"task": "Lagebild übermitteln"})[1].(map[string]any)
	if s["wait"] == nil || s["task"] != nil {
		t.Errorf("endet nicht von selbst: %v", s)
	}
	s = plan(hin, map[string]any{"task": "Verhandle mit dem Händler"})[1].(map[string]any)
	if s["task"] == nil || fmt.Sprint(s["at"]) != "map[sector:9]" {
		t.Errorf("ohne Ort: %v", s)
	}
}
