package selftest

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"

	"galaxyspar/internal/companion"
	"galaxyspar/internal/config"
	"galaxyspar/internal/provider"
)

// runV121 prueft die Neuerungen der Version 1.2.1: Onboarding-Zustand,
// Bildverkleinerung und den OpenRouter-Filter kostenlos+Vision.
func runV121(basis string, ok func(string)) error {
	// --- Onboarding: Erster Start, Fortschritt, Abschluss, Neustart ---
	onbPfad := filepath.Join(basis, "onboarding-test.json")
	c, err := config.Load(onbPfad)
	if err != nil {
		return fmt.Errorf("Onboarding: Konfiguration laden fehlgeschlagen: %w", err)
	}
	if !c.OnboardingNoetig() {
		return fmt.Errorf("Onboarding: fehlende Konfiguration muss als erster Start erkannt werden")
	}
	c.OnboardingFortschritt(3)
	if err := config.Save(onbPfad, c); err != nil {
		return fmt.Errorf("Onboarding: Fortschritt speichern fehlgeschlagen: %w", err)
	}
	c2, err := config.Load(onbPfad)
	if err != nil {
		return err
	}
	if !c2.OnboardingNoetig() || c2.OnboardingSchritt != 3 {
		return fmt.Errorf("Onboarding: Fortschritt nach Abbruch nicht erhalten (noetig=%v schritt=%d)", c2.OnboardingNoetig(), c2.OnboardingSchritt)
	}
	c2.OnboardingAbschliessen()
	if err := config.Save(onbPfad, c2); err != nil {
		return err
	}
	c3, err := config.Load(onbPfad)
	if err != nil {
		return err
	}
	if c3.OnboardingNoetig() {
		return fmt.Errorf("Onboarding: abgeschlossen-Flag wurde nicht gespeichert")
	}
	c3.OnboardingNeuStarten()
	if !c3.OnboardingNoetig() || c3.OnboardingSchritt != 0 {
		return fmt.Errorf("Onboarding: erneutes Aufrufen setzt den Fortschritt nicht zurueck")
	}
	legacyPfad := filepath.Join(basis, "legacy-config.json")
	if err := os.WriteFile(legacyPfad, []byte(`{"sprache":"de","schluessel":"x","begleiterName":"Alt"}`), 0o600); err != nil {
		return err
	}
	legacy, err := config.Load(legacyPfad)
	if err != nil {
		return err
	}
	if legacy.OnboardingNoetig() {
		return fmt.Errorf("Onboarding: bestehende v1.2.0-Konfiguration darf nicht erneut ins Onboarding fuehren")
	}
	ok("Onboarding: Erster-Start-Erkennung, Fortschritt nach Abbruch, abgeschlossen-Flag und Neustart")

	// --- Bildverkleinerung: Zielmaße, JPEG, kaputte Daten ---
	gross := image.NewRGBA(image.Rect(0, 0, 1600, 1200))
	for y := 0; y < 1200; y++ {
		for x := 0; x < 1600; x++ {
			gross.Set(x, y, color.RGBA{uint8(x % 256), uint8(y % 256), 120, 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, gross); err != nil {
		return err
	}
	klein, mime, err := companion.KomprimiereBildBase64(base64.StdEncoding.EncodeToString(pngBuf.Bytes()))
	if err != nil {
		return fmt.Errorf("Bildverkleinerung gross fehlgeschlagen: %w", err)
	}
	if mime != "image/jpeg" {
		return fmt.Errorf("Bildverkleinerung: Format ist %q statt image/jpeg", mime)
	}
	roh, err := base64.StdEncoding.DecodeString(klein)
	if err != nil {
		return err
	}
	if _, err := jpeg.Decode(bytes.NewReader(roh)); err != nil {
		return fmt.Errorf("Bildverkleinerung: Ergebnis ist kein gueltiges JPEG: %w", err)
	}
	bild, err := jpeg.DecodeConfig(bytes.NewReader(roh))
	if err != nil {
		return err
	}
	if bild.Width != 1024 || bild.Height != 768 {
		return fmt.Errorf("Bildverkleinerung: Zielmaße %dx%d statt 1024x768", bild.Width, bild.Height)
	}
	kleinBild := image.NewRGBA(image.Rect(0, 0, 640, 480))
	var pngKlein bytes.Buffer
	if err := png.Encode(&pngKlein, kleinBild); err != nil {
		return err
	}
	unveraendert, mime2, err := companion.KomprimiereBildBase64(base64.StdEncoding.EncodeToString(pngKlein.Bytes()))
	if err != nil {
		return err
	}
	roh2, _ := base64.StdEncoding.DecodeString(unveraendert)
	kcfg, err := jpeg.DecodeConfig(bytes.NewReader(roh2))
	if err != nil || mime2 != "image/jpeg" || kcfg.Width != 640 || kcfg.Height != 480 {
		return fmt.Errorf("Bildverkleinerung: kleines Bild wurde vergroessert oder nicht als JPEG kodiert (%v, %dx%d)", mime2, kcfg.Width, kcfg.Height)
	}
	if _, _, err := companion.KomprimiereBildBase64(base64.StdEncoding.EncodeToString([]byte("kaputte Bilddaten"))); err == nil {
		return fmt.Errorf("Bildverkleinerung: kaputte Bilddaten wurden nicht abgelehnt")
	}
	grossRoh := make([]byte, (8<<20)+16)
	if _, _, err := companion.KomprimiereBildBase64(base64.StdEncoding.EncodeToString(grossRoh)); err == nil {
		return fmt.Errorf("Bildverkleinerung: 8-MB-Obergrenze greift nicht")
	}
	ok("Bilder: Verkleinerung auf 1024x768 JPEG, kein Vergroessern, kaputte/zu grosse Bilder werden verworfen")

	// --- OpenRouter: nur kostenlos + Vision ---
	rohdaten := []byte(`[
		{"id":"frei/vision:free","name":"Vision","pricing":{"prompt":"0","completion":"0","request":"0"},"supported_parameters":["tools"],"architecture":{"input_modalities":["text","image"]}},
		{"id":"frei/text:free","name":"Text","pricing":{"prompt":"0","completion":"0","request":"0"},"supported_parameters":["tools"],"architecture":{"input_modalities":["text"]}},
		{"id":"bezahlt/vision:free","name":"Bezahlt","pricing":{"prompt":"0.001","completion":"0.001"},"supported_parameters":["tools"],"architecture":{"input_modalities":["text","image"]}}
	]`)
	rohModelle, err := provider.ParseOpenRouterModelle(rohdaten)
	if err != nil {
		return err
	}
	gefiltert := provider.FiltereFreieModelle(rohModelle)
	if len(gefiltert) != 1 || gefiltert[0].ID != "frei/vision:free" {
		return fmt.Errorf("OpenRouter-Filter: erwartet nur frei/vision:free, erhalten %+v", gefiltert)
	}
	if provider.ModellKannBildSehen("openai", "gpt-oss-120b") || !provider.ModellKannBildSehen("openrouter", "irgendein-modell") {
		return fmt.Errorf("Bildhinweis: Modellerkennung fuer Modelle ohne Bilderkennung ist falsch")
	}
	ok("OpenRouter: kostenlos+Vision-Filter nimmt Vision und ueberspringt kostenlos ohne Vision")

	return nil
}
