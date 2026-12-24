package companion

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"math"
)

const (
	bildMaxBytes      = 8 << 20 // harte Obergrenze fuer die Bilddaten
	bildMaxKante      = 1024
	bildMaxPixel      = 32_000_000
	bildJPEGQualitaet = 80
)

// KomprimiereBildBase64 bereitet ein Spielbild fuer das Modell auf:
// hoechstens 1024 Pixel an der laengsten Seite (nur verkleinern), immer als
// JPEG neu kodiert. Fehler werden als kurzer Klartextgrund zurueckgegeben.
func KomprimiereBildBase64(b64 string) (daten string, mime string, fehler error) {
	roh, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return "", "", errors.New("keine gueltigen Bilddaten (Base64 kaputt)")
	}
	klein, err := komprimiereBild(roh)
	if err != nil {
		return "", "", err
	}
	return base64.StdEncoding.EncodeToString(klein), "image/jpeg", nil
}

func komprimiereBild(roh []byte) ([]byte, error) {
	if len(roh) == 0 {
		return nil, errors.New("Bild ist leer")
	}
	if len(roh) > bildMaxBytes {
		return nil, errors.New("Bild ist groesser als 8 MB")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(roh))
	if err != nil {
		return nil, errors.New("Bilddaten sind beschaedigt oder das Format ist unbekannt")
	}
	switch format {
	case "jpeg", "png", "gif":
	default:
		return nil, fmt.Errorf("Bildformat %s wird nicht unterstuetzt", format)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > bildMaxPixel {
		return nil, errors.New("Bild ist zu gross")
	}
	src, _, err := image.Decode(bytes.NewReader(roh))
	if err != nil {
		return nil, errors.New("Bilddaten sind beschaedigt")
	}
	b := src.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, errors.New("Bild hat keine Flaeche")
	}
	zielW, zielH := srcW, srcH
	if srcW > bildMaxKante || srcH > bildMaxKante {
		if srcW >= srcH {
			zielW = bildMaxKante
			zielH = int(math.Round(float64(srcH) * float64(bildMaxKante) / float64(srcW)))
		} else {
			zielH = bildMaxKante
			zielW = int(math.Round(float64(srcW) * float64(bildMaxKante) / float64(srcH)))
		}
		if zielW < 1 {
			zielW = 1
		}
		if zielH < 1 {
			zielH = 1
		}
	}
	ziel := image.NewRGBA(image.Rect(0, 0, zielW, zielH))
	if zielW == srcW && zielH == srcH {
		// Nur auf weissen Hintergrund legen (wegen Transparenz) und neu kodieren.
		for y := 0; y < srcH; y++ {
			for x := 0; x < srcW; x++ {
				ziel.SetRGBA(x, y, aufWeiss(src.At(b.Min.X+x, b.Min.Y+y)))
			}
		}
	} else {
		// Flaechenmittelung (Box-Filter) fuer saubere, scharfe Verkleinerung.
		skalX := float64(srcW) / float64(zielW)
		skalY := float64(srcH) / float64(zielH)
		for dy := 0; dy < zielH; dy++ {
			y0 := int(float64(dy) * skalY)
			y1 := int(math.Ceil(float64(dy+1) * skalY))
			if y1 <= y0 {
				y1 = y0 + 1
			}
			if y1 > srcH {
				y1 = srcH
			}
			for dx := 0; dx < zielW; dx++ {
				x0 := int(float64(dx) * skalX)
				x1 := int(math.Ceil(float64(dx+1) * skalX))
				if x1 <= x0 {
					x1 = x0 + 1
				}
				if x1 > srcW {
					x1 = srcW
				}
				var sr, sg, sb, sa, n uint64
				for y := y0; y < y1; y++ {
					for x := x0; x < x1; x++ {
						c := aufWeiss(src.At(b.Min.X+x, b.Min.Y+y))
						sr += uint64(c.R)
						sg += uint64(c.G)
						sb += uint64(c.B)
						sa += uint64(c.A)
						n++
					}
				}
				if n == 0 {
					n = 1
				}
				ziel.SetRGBA(dx, dy, color.RGBA{
					R: uint8(sr / n), G: uint8(sg / n), B: uint8(sb / n), A: uint8(sa / n),
				})
			}
		}
	}
	var aus bytes.Buffer
	if err := jpeg.Encode(&aus, ziel, &jpeg.Options{Quality: bildJPEGQualitaet}); err != nil {
		return nil, errors.New("Bild konnte nicht als JPEG gespeichert werden")
	}
	if aus.Len() > bildMaxBytes {
		return nil, errors.New("Bild ist auch verkleinert groesser als 8 MB")
	}
	return aus.Bytes(), nil
}

func aufWeiss(c color.Color) color.RGBA {
	r, g, b, a := c.RGBA()
	// 16-Bit-Werte auf 8 Bit und mit Weiss hinterlegen (Alpha).
	ar := uint32(r >> 8)
	ag := uint32(g >> 8)
	ab := uint32(b >> 8)
	aa := uint32(a >> 8)
	if aa >= 255 {
		return color.RGBA{uint8(ar), uint8(ag), uint8(ab), 255}
	}
	misch := func(v uint32) uint8 {
		return uint8((v*aa + 255*(255-aa)) / 255)
	}
	return color.RGBA{misch(ar), misch(ag), misch(ab), 255}
}
