package companion

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// erzaehleGeteilt: Die Geschichte schreibt ein Dienst im Internet, die lokale KI funkt.
func erzaehleGeteilt(t *testing.T, cloud, lokal *drehbuchModell, ereignisse ...string) string {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var rufe []string
	i := 0
	host := &customCallHost{callFn: func(name string, args map[string]any) (*mcp.ToolResult, error) {
		switch name {
		case "wait":
			if i >= len(ereignisse) {
				cancel()
				return nil, context.Canceled
			}
			i++
			return textErgebnis(ereignisse[i-1]), nil
		case "take_pilot":
			return textErgebnis(storyStart), nil
		case "act":
			b, _ := json.Marshal(args)
			rufe = append(rufe, string(b))
			return textErgebnis(gut("")), nil
		}
		return textErgebnis(`{"ok":true}`), nil
	}}
	c, err := New(config.Config{Anbieter: "nvidia", Modell: "gross", Schluessel: "x", BegleiterName: "Storyteller"}, host, cloud)
	if err != nil {
		t.Fatal(err)
	}
	c.SetzeKonfigurationspfad(t.TempDir() + "/config.json")
	c.SetzeFunker(lokal)
	if err := c.schleifeFuerTest(ctx, []mcp.Tool{{Name: "wait"}, {Name: "take_pilot"}, {Name: "act"}, {Name: "see"}, {Name: "story"}}); err != nil {
		t.Fatal(err)
	}
	return strings.Join(rufe, "\n")
}

const (
	gideonRuft = `{"events":[{"event":"hailed","ship":3744,"they_say":"hi","offers_a_job":"Mit Aurora nach Tyialan Fields fliegen, for 15000 credits: they tell","who":{"person":"gideon","name":"Gideon N. Kepler","nature":"Calm."}}]}`
	gideonJa   = `{"events":[{"event":"answered","they_were_asked":"Fliegst du mit?","answer":"Ja, mach ich.","who":{"person":"gideon","name":"Gideon N. Kepler"}}]}`
	benceFrage = `{"events":[{"event":"hailed","ship":2927,"they_say":"Welchen Auftrag hast du für mich?","who":{"person":"bence","name":"Bence C. Mbeki","nature":"Proud."}}]}`
)

func inhalt(m *drehbuchModell) string {
	var b strings.Builder
	for _, a := range m.anfragen {
		for _, n := range a.Messages {
			b.WriteString(n.Content + "\n")
		}
	}
	return b.String()
}

func TestLokaleKIFunktFuerSchiffeMitAuftrag(t *testing.T) {
	cloud, lokal := &drehbuchModell{}, &drehbuchModell{antworten: []*provider.Response{{Text: `{"rede":"Hallo Alex."}`}, {Text: `{"rede":"Danke dir."}`}, {Text: `{"rede":"Ich habe keinen."}`}}}
	alles := erzaehleGeteilt(t, cloud, lokal, gideonRuft, gideonJa, benceFrage, angedockt)
	nennt(t, alles, "15000 Credits", `"do":"take_job"`, "Ich habe keinen.")
	if len(lokal.anfragen) != 3 || len(cloud.anfragen) == 0 || strings.Contains(inhalt(cloud), "\"hailed\"") {
		t.Fatalf("lokal %d, Cloud %d", len(lokal.anfragen), len(cloud.anfragen))
	}
	// Das grosse Modell erfaehrt, was schon gesagt wurde.
	nennt(t, inhalt(cloud), "Außenposten", "Gideon N. Kepler (gideon)", "Ich habe keinen.")
}

// Wer zur Geschichte gehoert, spricht immer mit der Stimme des grossen Modells.
func TestFigurenDerGeschichteBleibenBeimGrossenModell(t *testing.T) {
	cloud := &drehbuchModell{antworten: []*provider.Response{antwort(ruf("act", `{"actions":[{"do":"call","person":"bence","text":"Ich brauche dich, Alex."}]}`))}}
	lokal := &drehbuchModell{}
	erzaehleGeteilt(t, cloud, lokal, angedockt, benceFrage, strings.ReplaceAll(benceFrage, `"person":"bence"`, `"person":"st1_dock"`))
	if len(lokal.anfragen) != 0 {
		t.Error("die lokale KI hat fuer eine Figur der Geschichte gesprochen")
	}
}

// Faellt der Dienst aus, bekommt der Spieler trotzdem eine Antwort.
func TestFunkerSpringtEin(t *testing.T) {
	cloud := &drehbuchModell{fehler: []error{&provider.APIError{Anbieter: "x", Art: "rate_limit", Nachricht: "daily limit"}}}
	lokal := &drehbuchModell{antworten: []*provider.Response{{Text: "Plattform zwei ist frei, Alex."}, {Text: "Gern, Alex."}}}
	alles := erzaehleGeteilt(t, cloud, lokal, angerufen, angedockt, strings.Replace(angerufen, "darf ich landen", "danke", 1))
	nennt(t, alles, "Plattform zwei", "Gern, Alex.")
	if len(cloud.anfragen) != 1 {
		t.Errorf("der Dienst macht Pause, wurde aber %d-mal gefragt", len(cloud.anfragen))
	}
}
