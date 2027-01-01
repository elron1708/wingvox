package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/companion"
)

func TestBericht(t *testing.T) {
	jetzt := time.Now()
	logs := []companion.LogEntry{
		{Zeit: jetzt.Add(time.Second), Art: "antwort", Text: "[Kira] Falke 1 fliegt los, Falke 12 bleibt. Kiras Schiff wartet, Kirasaki nicht."},
		{Zeit: jetzt, Art: "aktion", Text: `{"ship":{"name":"Falke 1"},"x":{"name":"Falke 12"}} C:\Users\Erika\Wingvox, erika@example.org, sk-abcdefgh12345678`},
	}
	tr := func(s string, a ...any) string {
		if len(a) == 0 {
			return s
		}
		return fmt.Sprintf(s, a...)
	}
	text := berichtText(tr, []string{"Kopf"}, logs, []string{"Kira", ""}, true)
	for _, weg := range []string{"Falke", "Kira]", "Kiras Schiff", "Erika", "erika@", "sk-abc"} {
		if strings.Contains(text, weg) {
			t.Errorf("%q steht noch im Bericht:\n%s", weg, text)
		}
	}
	for _, da := range []string{"Kopf", "[Begleiter-1] Name-2 fliegt los, Name-3 bleibt", "Kirasaki"} {
		if !strings.Contains(text, da) {
			t.Errorf("%q fehlt:\n%s", da, text)
		}
	}
	if strings.Index(text, "[aktion]") > strings.Index(text, "[antwort]") {
		t.Error("nicht nach Zeit geordnet")
	}
	if offen := berichtText(tr, nil, logs, nil, false); !strings.Contains(offen, "Falke 12") || strings.Contains(offen, "sk-abc") {
		t.Error(offen)
	}
}
