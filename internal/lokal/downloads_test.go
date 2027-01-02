package lokal

import "testing"

func TestDownloadsNennenAllesWasFehlt(t *testing.T) {
	klein, _ := ModellNachID(nemotronKleinID)
	qwen4, _ := ModellNachID(Qwen4ID)
	if d := Downloads(klein, klein, nil, false); len(d) != 2 || d[0].Quelle != "ollama.com" || d[1].Quelle != "huggingface.co" || d[1].GB <= 0 {
		t.Errorf("alles fehlt: %+v", d)
	}
	if d := Downloads(klein, klein, []string{klein.ID}, true); len(d) != 0 {
		t.Errorf("nichts fehlt: %+v", d)
	}
	if d := Downloads(qwen4, klein, nil, true); len(d) != 2 || d[0].Was != klein.Anzeige {
		t.Errorf("Qwen4 bringt das kleine mit: %+v", d)
	}
}
