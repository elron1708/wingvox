package companion

import "testing"

func TestIchTue(t *testing.T) {
	for frage, soll := range map[string]bool{
		"wenn ich mal reich bin, kauf ich mir eine ganze Flotte": true,
		"Irgendwann hol ich mir einen Kreuzer":                   true,
		"when I'm rich I'll buy a whole fleet":                   true,
		"ich fliege mal zur Station":                             true,
		"wenn ich andocke, brauch ich dich draußen":              false,
		"wenn ich angegriffen werde, hilf mir":                   false,
		"wenn der Miner voll ist, soll er verkaufen":             false,
		"Falke, flieg nach Lundre":                               false,
	} {
		if ichTue(frage) != soll {
			t.Errorf("%q: soll %v sein", frage, soll)
		}
	}
}
