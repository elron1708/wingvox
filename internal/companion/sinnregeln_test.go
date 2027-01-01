package companion

import (
	"context"
	"testing"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
)

func TestNachDemAuftragNenntErDenNaechsten(t *testing.T) {
	for antwort, soll := range map[string]string{
		`{"missions":{"active":[{"id":1,"title":"Patrouille in Lundre"}],"offers":[]}}`: "Offen ist noch „Patrouille in Lundre“.",
		`{"missions":{"active":[],"boards":[{"station":203,"name":"Lundre Werft"}],"offers":[{"title":"Klein","board":203,"reward_credits":100},{"title":"Groß","board":203,"reward_credits":900},{"title":"Zu schwer","board":203,"reward_credits":9999,"can_take_now":false}]}}`: "Der lohnendste freie Auftrag ist gerade „Groß“, anzunehmen bei Lundre Werft.",
		`{"missions":{"active":[],"offers":[]}}`: "",
	} {
		c, err := New(config.Config{Anbieter: "ollama", Modell: "x", BegleiterName: "Kim"}, &customCallHost{callFn: func(string, map[string]any) (*mcp.ToolResult, error) { return textErgebnis(antwort), nil }}, &drehbuchModell{})
		if err != nil {
			t.Fatal(err)
		}
		c.sprache = "de"
		if ist := c.wieWeiter(context.Background(), []mcp.Tool{{Name: "missions"}}); ist != soll {
			t.Errorf("%q statt %q", ist, soll)
		}
	}
}

// E2B schrieb den Befehl von vorhin ab: „stay close and cover me“ wurde Anhalten.
func TestAbgeschriebenesAnhalten(t *testing.T) {
	hold := []rohBefehl{{Ship: "Falke", Order: "hold"}}
	c := &Controller{}
	for satz, soll := range map[string]bool{"Falke, stay close and cover me": false, "und was springt dabei raus?": false, "Falke, bleib da stehen": true, "Keiner bewegt sich": true} {
		if c.frage = satz; c.willAnhalten() != soll {
			t.Errorf("%s: %v", satz, !soll)
		}
	}
	c.frage = "Falke, stay close and cover me"
	if o := c.ohneFalschesHalten(hold, []rohBefehl{{Ship: "Falke", Order: "protect"}}); len(o) != 1 || o[0].Order != "protect" {
		t.Errorf("%v", o)
	}
	if o := c.ohneFalschesHalten(hold, nil); len(o) != 0 {
		t.Errorf("%v", o)
	}
	if o := c.ohneFalschesHalten(hold, hold); len(o) != 1 {
		t.Error("zweimal gelesen ist es doch ein Anhalten, etwa in einer anderen Sprache")
	}
}
