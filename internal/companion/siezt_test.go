package companion

import "testing"

func TestFigurSiezt(t *testing.T) {
	for rede, siezt := range map[string]bool{
		"Im Sektor Halvern sind zwei Jäger, vertreiben Sie dort beide.": true,
		"Ich danke Ihnen für Ihre Mühe.":                                true,
		"Zwei Jäger sind dort. Sie warten auf dich, vertreib sie.":      false,
	} {
		if reSiezt.MatchString(rede) != siezt {
			t.Errorf("%q", rede)
		}
	}
}
