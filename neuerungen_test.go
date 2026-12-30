package main

import "testing"

func TestNeuerungenAusDerLiesmich(t *testing.T) {
	for _, sprache := range []string{"de", "en"} {
		n := neuerungen(liesmich, "", version, sprache)
		if len(n) != 1 || n[0].Version != version || len(n[0].Punkte) == 0 {
			t.Fatalf("%s: Die README braucht „Neu in v%s“ mit Punkten auf Deutsch und Englisch: %+v", sprache, version, n)
		}
		for _, p := range n[0].Punkte {
			if p.Titel == "" || p.Text == "" {
				t.Fatalf("%s: unvollständiger Punkt: %+v", sprache, p)
			}
		}
	}
}

func TestNeuerungenSeitDerLetztenVersion(t *testing.T) {
	text := "## Neu in v1.6.0\n\n**Deutsch**\n\n- **Kommt noch:** Später.\n\n**English**\n\n- **Later:** Later.\n\n" +
		"## Neu in v1.5.3\n\n**Deutsch**\n\n- **Drei:** Text `x`.\n\n**English**\n\n- **Three:** Text.\n\n" +
		"## Neu in v1.5.2\n\n**Deutsch**\n\n- **Zwei:** Text.\n\n## Neu in v1.5.1\n\n**Deutsch**\n\n- **Eins:** Text.\n"
	n := neuerungen(text, "1.5.1", "1.5.3", "de")
	if len(n) != 2 || n[0].Version != "1.5.3" || n[1].Version != "1.5.2" || n[0].Punkte[0].Titel != "Drei" || n[0].Punkte[0].Text != "Text x." {
		t.Fatalf("%+v", n)
	}
	if n := neuerungen(text, "1.5.3", "1.5.3", "en"); len(n) != 1 || n[0].Punkte[0].Titel != "Three" {
		t.Fatalf("schon gelesen, von Hand geöffnet: %+v", n)
	}
}
