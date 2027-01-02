package lokal

import (
	"path/filepath"
	"testing"
)

func legeModell(t *testing.T, ordner, pfad, gewichte, config string) {
	t.Helper()
	schreibe(t, filepath.Join(ordner, "blobs", "sha256-"+gewichte), "gewichte")
	schreibe(t, filepath.Join(ordner, "blobs", "sha256-"+config), "{}")
	schreibe(t, filepath.Join(ordner, filepath.FromSlash(pfad)), `{"config":{"digest":"sha256:`+config+`","size":2},"layers":[{"digest":"sha256:`+gewichte+`","size":8}]}`)
}

func TestModellLoeschen(t *testing.T) {
	wingvox, alt := neueAblage(t)
	o := filepath.Join(wingvox, "KI", "Modelle")
	// Wingvox-Modell samt seiner Quelle, ein zweites Modell teilt eine kleine Datei.
	legeModell(t, o, "manifests-v2/ollama.com/library/wingvox-a/x", "aa", "gemeinsam")
	legeModell(t, o, "manifests-v2/huggingface.co/firma/a-GGUF/Q4", "aa", "ca")
	legeModell(t, o, "manifests/huggingface.co/firma/a-GGUF/Q4", "aa", "ca")
	legeModell(t, o, "manifests/registry.ollama.ai/library/eigenes/12b", "bb", "gemeinsam")
	altesTestmodell(t, alt, "wingvox-a:x")
	schreibe(t, filepath.Join(Qwen4Ordner(), "modell.gguf"), "1234")
	schreibe(t, filepath.Join(Qwen4Ordner(), "spiel.profil"), "profil")

	liste, err := GeladeneModelle()
	if err != nil || len(liste) != 3 || liste[0].ID != "eigenes:12b" || liste[2].ID != "wingvox-a:x" || liste[2].Bytes != 10 {
		t.Fatalf("Liste falsch: %+v %v", liste, err)
	}
	if frei, err := LoescheModell("wingvox-a:x"); err != nil || frei != 10 {
		t.Fatalf("frei %d, %v", frei, err)
	}
	for datei, da := range map[string]bool{"sha256-aa": false, "sha256-ca": false, "sha256-gemeinsam": true, "sha256-bb": true} {
		if istDatei(filepath.Join(o, "blobs", datei)) != da {
			t.Errorf("%s: vorhanden soll %v sein", datei, da)
		}
	}
	if !LiegtAuchBeiOllama("wingvox-a:x") || !istDatei(filepath.Join(alt, "blobs", "sha256-aa")) {
		t.Error("die gemeinsame Ablage von Ollama darf sich nicht ändern")
	}
	if _, err := LoescheModell("wingvox-a:x"); err == nil {
		t.Error("zweimal löschen muss einen Fehler geben")
	}
	if _, err := LoescheModell(Qwen4ID); err != nil || !istDatei(filepath.Join(Qwen4Ordner(), "spiel.profil")) || istDatei(filepath.Join(Qwen4Ordner(), "modell.gguf")) {
		t.Errorf("Qwen4 falsch gelöscht: %v", err)
	}
	if liste, _ = GeladeneModelle(); len(liste) != 1 {
		t.Errorf("übrig: %+v", liste)
	}
	// Ein unlesbares Verzeichnis: lieber nichts löschen.
	schreibe(t, filepath.Join(o, "manifests-v2", "ollama.com", "library", "kaputt", "x"), "{")
	if _, err := LoescheModell("eigenes:12b"); err == nil || !istDatei(filepath.Join(o, "blobs", "sha256-bb")) {
		t.Error("bei unlesbarem Verzeichnis darf nichts verschwinden")
	}
}
