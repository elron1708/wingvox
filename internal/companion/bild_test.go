package companion

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestKomprimiereBildVerkleinertUndJPEG(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 2000, 1500))
	for y := 0; y < 1500; y++ {
		for x := 0; x < 2000; x++ {
			src.SetRGBA(x, y, color.RGBA{uint8(x % 256), uint8(y % 256), 100, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	daten, mime, err := KomprimiereBildBase64(base64.StdEncoding.EncodeToString(buf.Bytes()))
	if err != nil || mime != "image/jpeg" {
		t.Fatalf("mime=%q err=%v", mime, err)
	}
	roh, _ := base64.StdEncoding.DecodeString(daten)
	cfg, format, err := image.DecodeConfig(bytes.NewReader(roh))
	if err != nil || format != "jpeg" {
		t.Fatalf("format=%q err=%v", format, err)
	}
	if cfg.Width > 1024 || cfg.Height > 1024 || cfg.Width != 1024 || cfg.Height != 768 {
		t.Fatalf("Zielmaße falsch: %dx%d", cfg.Width, cfg.Height)
	}
	if _, err := jpeg.Decode(bytes.NewReader(roh)); err != nil {
		t.Fatalf("kein gueltiges JPEG: %v", err)
	}
}

func TestKomprimiereBildKleinBleibtGroesse(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 320, 200))
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	daten, _, err := KomprimiereBildBase64(base64.StdEncoding.EncodeToString(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	roh, _ := base64.StdEncoding.DecodeString(daten)
	cfg, format, err := image.DecodeConfig(bytes.NewReader(roh))
	if err != nil || format != "jpeg" || cfg.Width != 320 || cfg.Height != 200 {
		t.Fatalf("ungueltig: %q %dx%d err=%v", format, cfg.Width, cfg.Height, err)
	}
}

func TestKomprimiereBildKaputtUndZuGross(t *testing.T) {
	if _, _, err := KomprimiereBildBase64("a2FwdXR0"); err == nil {
		t.Fatal("kaputte Bilddaten muessen abgelehnt werden")
	}
	gross := make([]byte, bildMaxBytes+1)
	if _, _, err := KomprimiereBildBase64(base64.StdEncoding.EncodeToString(gross)); err == nil {
		t.Fatal("Bild ueber 8 MB muss abgelehnt werden")
	}
}
