// mkwinres erzeugt das eigene Programm-Icon (icon.ico, 16/32/48/256 px),
// das Windows-Manifest (app.manifest) und bettet beides mit github.com/akavel/rsrc
// als rsrc_windows_amd64.syso in das Hauptpaket ein.
//
// Aufruf im Modulwurzelverzeichnis: go run ./tools/mkwinres
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

const manifest = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="Wingvox" version="1.3.16.0" processorArchitecture="*"/>
  <description>Wingvox - KI-Begleiter fuer Galaxy Unwritten (inoffiziell)</description>
  <dependency>
    <dependentAssembly>
      <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0"
        processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
    </dependentAssembly>
  </dependency>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
    <security>
      <requestedPrivileges>
        <requestedExecutionLevel level="asInvoker" uiAccess="false"/>
      </requestedPrivileges>
    </security>
  </trustInfo>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application>
      <supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/>
    </application>
  </compatibility>
  <application xmlns="urn:schemas-microsoft-com:asm.v3">
    <windowsSettings>
      <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
      <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2, PerMonitor</dpiAwareness>
    </windowsSettings>
  </application>
</assembly>
`

func main() {
	dir := "."
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		panic(err)
	}
	icoPfad := filepath.Join(dir, "icon.ico")
	manPfad := filepath.Join(dir, "app.manifest")
	sysoPfad := filepath.Join(dir, "rsrc_windows_amd64.syso")

	if err := writeIcon(icoPfad); err != nil {
		panic(err)
	}
	if err := os.WriteFile(manPfad, []byte(manifest), 0o644); err != nil {
		panic(err)
	}
	if err := schreibeRessourcen(sysoPfad, "amd64", []byte(manifest), icoPfad, versionRessource()); err != nil {
		panic(err)
	}
	fmt.Println("geschrieben:", icoPfad, manPfad, sysoPfad)
}

// writeIcon zeichnet einen stilisierten orangen Planeten mit Ring und
// Begleiter-Punkt auf dunklem Blau und verpackt ihn als ICO mit PNG-Eintraegen.
func writeIcon(pfad string) error {
	groessen := []int{16, 32, 48, 256}
	var bilder [][]byte
	for _, g := range groessen {
		var buf bytes.Buffer
		if err := png.Encode(&buf, drawIcon(g)); err != nil {
			return err
		}
		bilder = append(bilder, buf.Bytes())
	}

	var out bytes.Buffer
	// ICONDIR
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))
	_ = binary.Write(&out, binary.LittleEndian, uint16(1))
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(groessen)))
	offset := 6 + 16*len(groessen)
	for i, g := range groessen {
		b := byte(g)
		if g >= 256 {
			b = 0
		}
		out.WriteByte(b) // Breite
		out.WriteByte(b) // Hoehe
		out.WriteByte(0) // Farben
		out.WriteByte(0) // reserviert
		_ = binary.Write(&out, binary.LittleEndian, uint16(1))
		_ = binary.Write(&out, binary.LittleEndian, uint16(32))
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(bilder[i])))
		_ = binary.Write(&out, binary.LittleEndian, uint32(offset))
		offset += len(bilder[i])
	}
	for _, b := range bilder {
		out.Write(b)
	}
	return os.WriteFile(pfad, out.Bytes(), 0o644)
}

func drawIcon(size int) *image.NRGBA {
	const ss = 4
	n := size * ss
	hi := image.NewNRGBA(image.Rect(0, 0, n, n))

	// Farben
	bgOben := [3]float64{18, 40, 66}
	bgUnten := [3]float64{7, 17, 30}
	planetHell := [3]float64{255, 178, 92}
	planetDunkel := [3]float64{244, 111, 20}
	ringFarbe := [3]float64{255, 214, 150}
	begleiter := [3]float64{255, 166, 64}

	f := float64(n)
	cx, cy := 0.47*f, 0.52*f
	pr := 0.26 * f
	// Ring (Ellipse, leicht gedreht)
	rx, ry := 0.43*f, 0.125*f
	rot := -0.38
	cosR, sinR := math.Cos(rot), math.Sin(rot)
	ringBreite := 0.042 * f
	bx, by := 0.78*f, 0.23*f
	br := 0.075 * f

	setze := func(x, y int, c [3]float64, a float64) {
		if x < 0 || y < 0 || x >= n || y >= n {
			return
		}
		hi.SetNRGBA(x, y, color.NRGBA{
			R: uint8(clamp(c[0])),
			G: uint8(clamp(c[1])),
			B: uint8(clamp(c[2])),
			A: uint8(clamp(a * 255)),
		})
	}
	mische := func(x, y int, c [3]float64, a float64) {
		if x < 0 || y < 0 || x >= n || y >= n {
			return
		}
		alt := hi.NRGBAAt(x, y)
		aa := a + float64(alt.A)/255*(1-a)
		if aa <= 0 {
			return
		}
		r := (c[0]*a + float64(alt.R)*float64(alt.A)/255*(1-a)) / aa
		g := (c[1]*a + float64(alt.G)*float64(alt.A)/255*(1-a)) / aa
		b := (c[2]*a + float64(alt.B)*float64(alt.A)/255*(1-a)) / aa
		hi.SetNRGBA(x, y, color.NRGBA{uint8(clamp(r)), uint8(clamp(g)), uint8(clamp(b)), uint8(clamp(aa * 255))})
	}

	// Hintergrund: abgerundetes dunkles Glas-Blau
	ecke := 0.20 * f
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			dx := math.Max(0, math.Max(ecke-px, px-(f-ecke)))
			dy := math.Max(0, math.Max(ecke-py, py-(f-ecke)))
			abstand := math.Hypot(dx, dy)
			if abstand > ecke {
				continue
			}
			a := 1.0
			if abstand > ecke-ss {
				a = (ecke - abstand) / ss
			}
			t := py / f
			c := [3]float64{
				bgOben[0] + (bgUnten[0]-bgOben[0])*t,
				bgOben[1] + (bgUnten[1]-bgOben[1])*t,
				bgOben[2] + (bgUnten[2]-bgOben[2])*t,
			}
			// zarter oranger Schimmer oben rechts
			schimmer := math.Exp(-(math.Pow(px-0.85*f, 2) + math.Pow(py-0.1*f, 2)) / (2 * math.Pow(0.38*f, 2)))
			c[0] += 48 * schimmer
			c[1] += 22 * schimmer
			c[2] += 6 * schimmer
			setze(x, y, c, a)
		}
	}

	// Ring in lokalen Ellipsenkoordinaten pruefen
	ringAbstand := func(px, py float64) (float64, float64) {
		dx, dy := px-cx, py-cy
		lx := dx*cosR + dy*sinR
		ly := -dx*sinR + dy*cosR
		// normierter Radius der Ellipse
		return (lx*lx)/(rx*rx) + (ly*ly)/(ry*ry), ly
	}
	zeichneRing := func(vorne bool) {
		for y := 0; y < n; y++ {
			for x := 0; x < n; x++ {
				px, py := float64(x)+0.5, float64(y)+0.5
				q, ly := ringAbstand(px, py)
				// Abstand zur Ellipse ueber Naeherung
				if q <= 0 {
					continue
				}
				sq := math.Sqrt(q)
				// ungefaehre Pixel-Dicke entlang des Radius
				d := math.Abs(sq-1) * math.Min(rx, ry*1.8)
				if d > ringBreite/2 {
					continue
				}
				if vorne != (ly > 0.0) {
					continue
				}
				a := 1.0 - math.Max(0, d-ringBreite/2+ss)/ss
				if a <= 0 {
					continue
				}
				mische(x, y, ringFarbe, a*0.95)
			}
		}
	}

	// hinterer Teil des Rings
	zeichneRing(false)

	// Planet mit leichtem Verlauf
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			dist := math.Hypot(px-cx, py-cy)
			if dist > pr {
				continue
			}
			a := 1.0
			if dist > pr-ss {
				a = (pr - dist) / ss
			}
			// Licht von oben links
			licht := ((px-cx)*(-0.6) + (py-cy)*(-0.8)) / pr
			t := clamp01(0.5 - 0.45*licht)
			c := [3]float64{
				planetHell[0] + (planetDunkel[0]-planetHell[0])*t,
				planetHell[1] + (planetDunkel[1]-planetHell[1])*t,
				planetHell[2] + (planetDunkel[2]-planetHell[2])*t,
			}
			mische(x, y, c, a)
		}
	}

	// vorderer Teil des Rings
	zeichneRing(true)

	// Begleiter-Punkt
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			dist := math.Hypot(px-bx, py-by)
			if dist > br {
				continue
			}
			a := 1.0
			if dist > br-ss {
				a = (br - dist) / ss
			}
			mische(x, y, begleiter, a)
		}
	}

	// Herunterrechnen (Alpha-gewichtet)
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var r, g, b, a float64
			for dy := 0; dy < ss; dy++ {
				for dx := 0; dx < ss; dx++ {
					c := hi.NRGBAAt(x*ss+dx, y*ss+dy)
					ca := float64(c.A) / 255
					r += float64(c.R) * ca
					g += float64(c.G) * ca
					b += float64(c.B) * ca
					a += ca
				}
			}
			if a <= 0 {
				continue
			}
			out.SetNRGBA(x, y, color.NRGBA{
				R: uint8(clamp(r / a)),
				G: uint8(clamp(g / a)),
				B: uint8(clamp(b / a)),
				A: uint8(clamp(a / (ss * ss) * 255)),
			})
		}
	}
	return out
}

func clamp(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
