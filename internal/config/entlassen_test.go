package config

import "testing"

func TestOhneBegleiter(t *testing.T) {
	c := Config{BegleiterName: "Nova", Weitere: [7]string{"RED", "", "Kim"}}
	if !c.OhneBegleiter("red") || c.BegleiterName != "Nova" || c.Weitere != [7]string{"Kim"} {
		t.Fatalf("%q %q", c.BegleiterName, c.Weitere)
	}
	if !c.OhneBegleiter("Nova") || c.BegleiterName != "Kim" {
		t.Fatal("der Zweite rückt nicht nach")
	}
	if c.OhneBegleiter("Kim") || c.BegleiterName != "Kim" {
		t.Fatal("der Letzte muss stehen bleiben")
	}
}
