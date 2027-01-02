package lokal

// Download ist etwas, das Wingvox aus dem Internet laden will. Der Spieler
// bestaetigt jeden vorher (Dan am 2.1.2027).
type Download struct {
	Was    string
	Quelle string // die Seite, von der es kommt
	GB     float64
}

const ollamaGB = 1.7

// Downloads nennt, was fuer dieses Modell noch fehlt. da sind die Modelle auf dem
// PC, ersatz ist das kleine Modell, das neben Qwen4 immer dabei ist.
func Downloads(m, ersatz Modell, da []string, ollamaDa bool) []Download {
	var out []Download
	if !ollamaDa {
		out = append(out, Download{"Ollama", "ollama.com", ollamaGB})
	}
	if m.ID == Qwen4ID && !ModellVorhanden(da, ersatz.ID) {
		out = append(out, Download{ersatz.Anzeige, modellSeite, ersatz.GroesseGB})
	}
	if !ModellVorhanden(da, m.ID) {
		gb := m.GroesseGB
		if ordner := Qwen4Ordner(); m.ID == Qwen4ID && ordner != "" {
			gb = float64(Qwen4Fehlt(ordner)) / 1e9 // ein halber Download geht weiter
		}
		if gb > 0 {
			out = append(out, Download{m.Anzeige, modellSeite, gb})
		}
		if ordner := Qwen4Ordner(); m.ID == Qwen4ID && sparFehlt(ordner) {
			out = append(out, Download{"Zusatzprogramm für Qwen4 bei wenig Arbeitsspeicher (llama.cpp)", "github.com", float64(fehltVon(ordner, sparZip)) / 1e9})
		}
	}
	return out
}

const modellSeite = "huggingface.co"
