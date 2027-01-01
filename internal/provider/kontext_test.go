package provider

import "testing"

func TestLokalerKontext(t *testing.T) {
	defer SetzeLokalenKontext(0)
	if LokalerKontext(false) != OllamaNumCtx || LokalerKontext(true) != OllamaNumCtxCPU {
		t.Fatal("Standard")
	}
	SetzeLokalenKontext(32768)
	if LokalerKontext(false) != 32768 || LokalerKontext(true) != 32768 {
		t.Fatal("gewaehlt")
	}
}
