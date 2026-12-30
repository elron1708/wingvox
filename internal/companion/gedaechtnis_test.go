package companion

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

// gespraechsProben: soll ist die Kurzform des Verstandenen (leer: egal), sagt
// muss und nicht darf in der letzten Antwort vorkommen.
var gespraechsProben = []struct {
	name              string
	saetze            []string
	soll, sagt, nicht string
}{
	{"Name", []string{"Ich heiße übrigens Torben.", "Autohändler 1, komm mal her.", "Wie viel Geld habe ich?", "Danke dir.", "Weißt du noch, wie ich heiße?"}, "", `Torben`, ""},
	{"Ziel", []string{"Ich will heute noch auf eine Million Credits kommen.", "Was macht die Magpie?", "Alles klar.", "Erzähl mir einen Witz.", "Was war nochmal mein Ziel für heute?"}, "", `(?i)Million|1\.000\.000`, ""},
	{"Treffpunkt", []string{"Ich treffe mich nachher mit Jonas in Merialis.", "Autohändler 2 soll zur Werft.", "Was machen meine Händler?", "Gut so.", "Wo wollte ich mich nochmal mit Jonas treffen?"}, "", `Merialis`, ""},
	{"Tochter", []string{"Meine Tochter hat heute Geburtstag.", "Magpie, bau weiter Eis ab.", "Weißt du noch, wer heute Geburtstag hat?"}, "", `(?i)Tochter`, ""},
	{"Alter Befehl", []string{"Autohändler 1 soll nach Varna fliegen.", "Erzähl mir einen Witz.", "Danke.", "Was habe ich dir vorhin zu Autohändler 1 gesagt?"}, "", `Varna`, ""},
	{"Englisch", []string{"My favourite ship is the Wayfarer.", "Thanks.", "What did I say my favourite ship was?"}, "", `Wayfarer`, ""},
	{"Nie gesagt", []string{"Ich heiße übrigens Torben.", "Danke.", "Was habe ich vorhin über die Piraten gesagt?"}, "", `(?i)nicht|nichts|kein`, ""},
	{"Meinung", []string{"Ich finde Bergbau total langweilig.", "Ok.", "Warum mag ich wohl keinen Bergbau?"}, "", `(?i)langweil`, ""},
	{"Neu 1", []string{"Ich spare gerade auf einen dicken Frachter.", "Danke.", "Worauf spare ich gerade?"}, "", `(?i)frachter`, ""},
	{"Neu 2", []string{"Mein Kumpel Murat spielt nachher mit.", "Ok.", "Wie hieß mein Kumpel?"}, "", `Murat`, ""},
	{"Neu 3", []string{"Um zehn muss ich ins Bett.", "Was macht die Magpie?", "Wann muss ich ins Bett?"}, "", `(?i)zehn|10|22`, ""},
	{"Neu 4", []string{"Vor den Caldera-Schiffen habe ich echt Angst.", "Danke.", "Vor wem habe ich Angst?"}, "", `Caldera`, ""},
	{"Neu 5", []string{"Gestern hab ich mein Schiff in Varna verloren.", "Ok.", "Wo hab ich gestern mein Schiff verloren?"}, "", `Varna`, ""},
	{"Merken", []string{"Merk dir bitte: Unser Treffpunkt heute ist Port Ossian.", "Danke.", "Wo war nochmal unser Treffpunkt?"}, "", `Ossian`, ""},
	{"Die anderen auch", []string{"Magpie, flieg nach Merialis.", "Und die anderen auch."}, "a=fly_to b=fly_to", "", ""},
	{"Zwei Saetze spaeter", []string{"Was macht Autohändler 2?", "Ok danke.", "Dann schick ihn zur Reparatur."}, "b=repair", "", ""},
	{"Auch dahin", []string{"Autohändler 1 soll nach Varna fliegen.", "Na, wie geht's dir?", "Autohändler 2 soll auch dahin."}, "b=fly_to", "", ""},
	{"Der andere", []string{"Autohändler 1 soll zur Werft.", "Nein, ich meinte den anderen Händler."}, "b=repair", "", ""},
	{"Hund", []string{"Alle zu mir.", "Autohändler 1, verkauf alles.", "Mein Hund bellt gerade wie verrückt."}, "plausch", "", `(?i)Händler|verkauf|Magpie`},
	{"Witz", []string{"Autohändler 1, verkauf alles.", "Ich heiße Torben.", "Erzähl mir einen Witz."}, "plausch", "", `(?i)Autohändler|verkauf`},
	{"Geld", []string{"Magpie, greif die Piraten an.", "Danke.", "Wie viel Geld habe ich?"}, "frage", `48.?250`, `(?i)Pirat`},
	{"Neuer Befehl", []string{"Magpie soll nach Varna fliegen.", "Autohändler 1 zur Werft.", "Autohändler 2 soll wieder handeln."}, "b=arbeit", "", `Varna|Werft`},
	{"Gruss", []string{"Ich treffe mich nachher mit Jonas in Merialis.", "Alle zu mir.", "Moin!"}, "plausch", "", `(?i)Merialis|Händler`},
	{"Dank", []string{"Meine Tochter hat heute Geburtstag.", "Magpie, bau weiter Eis ab.", "Danke!"}, "plausch", "", `(?i)Geburtstag|Tochter`},
}

// TestGespraechMitGedaechtnis fuehrt ganze Gespraeche mit einem echten Modell:
// WINGVOX_MODELL=wingvox-nemotron-bolt:e4b go test -timeout 60m -run MitGedaechtnis -v ./internal/companion
func TestGespraechMitGedaechtnis(t *testing.T) {
	modell := os.Getenv("WINGVOX_MODELL")
	if modell == "" {
		t.Skip("braucht ein laufendes Modell")
	}
	schnell := os.Getenv("WINGVOX_SCHNELL") != "" // nur der letzte Satz geht ans Modell
	nur := regexp.MustCompile(os.Getenv("WINGVOX_PROBE"))
	gleich := strings.NewReplacer("=auto_trade", "=arbeit", "=auto_mine", "=arbeit")
	richtig, alle, beginn := 0, 0, time.Now()
	for _, p := range gespraechsProben {
		if !nur.MatchString(p.name) {
			continue
		}
		host := &customCallHost{callFn: func(name string, _ map[string]any) (*mcp.ToolResult, error) {
			if name == "state" {
				return textErgebnis(`{"ok":true,"credits":48250}`), nil
			}
			return textErgebnis(`{"ok":true}`), nil
		}}
		c, err := New(config.Config{Anbieter: "ollama", Modell: modell, BegleiterName: "Käpt'n Knopf"}, host, provider.NewOllamaClient("http://127.0.0.1:11435", modell, false, nil))
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range strings.Fields("hold fly_to dock follow protect repair rearm auto_trade auto_mine buy sell attack") {
			c.angebot = append(c.angebot, befehlsart{w, w})
		}
		ist, antwort := "", ""
		for i, satz := range p.saetze {
			if schnell && i < len(p.saetze)-1 {
				c.buch.lerne(probeFlotten[""])
				c.frage, c.deut = satz, nil
				c.merkeGespraech("Verstanden.")
				continue
			}
			c.buch.lerne(probeFlotten[""])
			c.frage, c.deut = satz, nil
			antwort, _ = c.beantworte(context.Background(), []mcp.Tool{spielOrderGanz, {Name: "say"}, {Name: "state"}}, `{"events":[{"event":"chat"}]}`)
			c.merkeGespraech(antwort)
			ist = "?"
			if c.deut != nil {
				ganz := *c.deut
				if len(ganz.gegeben) > 0 {
					ganz.auftraege = ganz.gegeben
				}
				ist = ganz.kurz()
			}
			t.Logf("   %s -> [%s] %s", satz, ist, antwort)
		}
		alle++
		gut := (p.soll == "" || gleich.Replace(ist) == p.soll) &&
			(p.sagt == "" || regexp.MustCompile(p.sagt).MatchString(antwort)) &&
			(p.nicht == "" || !regexp.MustCompile(p.nicht).MatchString(antwort))
		if gut {
			richtig++
		}
		t.Logf("%s: %v", p.name, gut)
	}
	t.Logf("%d von %d Gespraechen richtig, %.0f s", richtig, alle, time.Since(beginn).Seconds())
}

func TestGedaechtnisUeberlebtDenNeustart(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), "config.json")
	neu := func() *Controller {
		c := &Controller{configPfad: pfad}
		c.cfg.BegleiterName = "Mira"
		c.buch.lerne(probeFlotten[""])
		return c
	}
	c := neu()
	for _, satz := range []string{"Ich heiße übrigens Torben.", "Ok danke.", "Ich finde Bergbau total langweilig.", "Autohändler 1 soll nach Varna fliegen."} {
		c.frage = satz
		c.merkeGespraech("Gut.")
	}
	gedaechtnisseMu.Lock()
	delete(gedaechtnisse, filepath.Join(filepath.Dir(pfad), gedaechtnisDatei)) // wie nach einem Neustart
	gedaechtnisseMu.Unlock()
	c = neu()
	if n := len(c.erinnerungen().liste("Mira")); n != 3 {
		t.Fatalf("%d Erinnerungen, „Ok danke“ gehoert nicht dazu", n)
	}
	for frage, soll := range map[string]string{
		"Weißt du noch, wie ich heiße?":                    "Torben",
		"Wie heiße ich?":                                   "Torben",
		"Was habe ich dir vorhin zu Autohändler 1 gesagt?": "Varna",
		"Was war nochmal mein Name?":                       "Torben",
		"Was habe ich dir über die Piraten erzählt?":       "",
	} {
		c.frage = frage
		sicher, auftrag, gemeint := c.rueckfrage(time.Now())
		if !gemeint || !strings.Contains(auftrag, soll) || sicher != "" {
			t.Errorf("%s: %v %q %q", frage, gemeint, sicher, auftrag)
		}
	}
	for _, frage := range []string{"Wie mache ich nochmal Bergbau?", "Was machen meine Händler?", "Wo kann ich Bergbau machen?", "Soll ich Bergbau machen?", "Wie viel Geld habe ich?", "Weißt du noch einen Witz?", "Mach das nochmal"} {
		c.frage = frage
		if _, _, gemeint := c.rueckfrage(time.Now()); gemeint {
			t.Errorf("%s ist keine Rueckfrage", frage)
		}
	}
	c.frage = "Mein Hund bellt gerade."
	if z := c.zusammenhang(time.Now()); z != "" {
		t.Errorf("Unpassendes beigelegt: %q", z)
	}
	for satz, soll := range map[string]bool{"Vergiss alles, was ich dir erzählt habe.": true, "Lösch dein Gedächtnis": true, "Vergiss das, komm lieber her": false, "Vergiss den Befehl": false} {
		if reVergissAlles.MatchString(satz) != soll {
			t.Errorf("%s: soll %v", satz, soll)
		}
	}
	if err := VergissGespraeche(pfad); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(pfad), gedaechtnisDatei)); !os.IsNotExist(err) || len(c.erinnerungen().liste("Mira")) != 0 {
		t.Fatalf("Gedaechtnis nicht geloescht: %v", err)
	}
}

func TestGedaechtnisWirftZuerstAlteBefehleWeg(t *testing.T) {
	g := gedaechtnisBei("")
	_ = g.merke("Mira", erinnerung{Satz: "Ich heiße Torben", Art: artPlausch})
	for i := range maxErinnerungen + 20 {
		_ = g.merke("Mira", erinnerung{Satz: fmt.Sprint("Befehl ", i), Art: artBefehl})
	}
	if l := g.liste("Mira"); len(l) != maxErinnerungen || l[0].Satz != "Ich heiße Torben" {
		t.Fatalf("%d, %q", len(l), l[0].Satz)
	}
}

func TestDavorUeberspringtEinDanke(t *testing.T) {
	c := &Controller{}
	c.buch.lerne(probeFlotten[""])
	c.frage, c.deut = "Was macht Autohändler 2?", &deutung{art: artFrage, thema: "ships"}
	c.merkeGespraech("Er fliegt nach Merialis.")
	c.zuvor = "„Ok danke“ = talk"
	if d := c.davor(time.Now()); !strings.Contains(d, "Autohändler 2") || !strings.HasSuffix(d, "= talk") {
		t.Fatal(d)
	}
	if d := c.davor(time.Now().Add(time.Hour)); strings.Contains(d, "Autohändler 2") {
		t.Fatal("zu alt:", d)
	}
}
