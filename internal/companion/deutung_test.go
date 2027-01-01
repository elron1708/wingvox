package companion

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"galaxyspar/internal/config"
	"galaxyspar/internal/mcp"
	"galaxyspar/internal/provider"
)

type satzProbe struct{ satz, soll string }

// Saetze, wie Spieler wirklich reden. „bekannt“, „frei“ und „frisch“ dienten zum
// Abstimmen, seit 1.5.29 auch „vergleich“ und „andere“. „zuletzt“ und „neujahr“ sind
// nur zum Messen da: nicht darauf hin verbessern.
var satzProben = map[string][]satzProbe{
	// Fuer 1.5.29 neu geschrieben, vor dem Messen von niemandem benutzt.
	"absicht": {
		{"ey macht mal ordentlich Kohle", "a=arbeit b=arbeit m=arbeit"},
		{"Ich will Umsatz sehen, Leute", "a=arbeit b=arbeit m=arbeit"},
		{"schmeißt den Laden wieder an", "a=arbeit b=arbeit m=arbeit"},
		{"klebt an mir wie Kaugummi", "a=follow b=follow m=follow"},
		{"Autohändler 1 spielt mal meinen Bodyguard", "a=protect"},
		{"beide Händler ab ins Trockene, da kommt was", "a=retreat b=retreat"},
		{"Magpie Füße stillhalten", "m=hold"},
		{"alle man zu mir aber zackig", "a=herkommen b=herkommen m=herkommen"},
		{"die Magpie klappert, lass das mal richten", "m=repair"},
		{"Autohändler 2 braucht neue Patronen", "b=rearm"},
		{"Magpie, hau die Spitzhacke ins Eis", "m=auto_mine"},
		{"könntet ihr eventuell ein Auge auf mich haben", "a=protect b=protect m=protect"},
		{"Feierabend für Autohändler 1, der soll stehen bleiben", "a=hold"},
		{"werd den Kram im Bauch los, Autohändler 2", "b=sell"},
		{"lohnt sich das Ganze überhaupt?", "frage"},
		{"was spült der Handel so rein", "frage"},
		{"lebt ihr noch?", "frage"},
		{"sind die zwei Händler schon da?", "frage"},
		{"boah das war knapp eben", "plausch"},
		{"bist ne gute Seele", "plausch"},
		{"nicht schießen, das sind Freunde", "plausch"},
		{"ich glaub ich geh gleich pennen", "plausch"},
		{"autohandler 1 kom zu mri", "a=herkommen"},
		{"schütze mcih autohändlr 2", "b=protect"},
		{"get those traders earning again", "a=arbeit b=arbeit"},
		{"everybody on my tail please", "a=follow b=follow m=follow"},
		{"magpie, back off, too hot there", "m=retreat"},
		{"how's business going?", "frage"},
	},
	"bekannt": {
		{"Lasst die Magpies wieder handeln, die sollen ihre eigentliche Handelsaufgabe wieder aufnehmen.", "m=auto_trade"},
		{"Autohändler 1 an die Arbeit.", "a=arbeit"},
		{"Autohändler 2, auch an die Arbeit.", "b=arbeit"},
		{"Handel fortsetzen mit all deinen schiffen", "a=auto_trade b=auto_trade m=auto_trade"},
		{"Autohändler 2 auch wieder auf Autohandel.", "b=auto_trade"},
		{"Magpie 1 auf die automatische Bergbauroute.", "m=auto_mine"},
		{"Magpie 1 ist aber kein Händler, sondern ein Bergbauschiff.", "m=auto_mine"},
		{"Dann lass Autohändler 1 seine Sachen verkaufen.", "a=sell"},
		{"Was baut Magpie 1 denn gerade?", "frage"},
		{"Statusbericht", "frage"},
		{"Läuft der Autohandel noch?", "frage"},
		{"Kannst du mich hören?", "plausch"},
		{"Wie viele Credits habe ich auf dem Konto?", "frage"},
		{"Sie riecht.", "plausch"},
		{"Alle meine Schiffe sollen zu mir kommen", "a=herkommen b=herkommen m=herkommen"},
		{"Folge mir", "a=follow b=follow m=follow"},
		{"Magpie soll anhalten und Autohändler 1 soll mich beschützen", "a=protect m=hold"},
		{"Danke dir, gut gemacht", "plausch"},
		{"Schick Autohändler 2 nach Varna", "b=fly_to"},
		{"Wieso macht Autohändler 1 nichts?", "frage"},
	},
	"frei": {
		{"Kannst du mal gucken dass der Einser Händler wieder Kohle ranschafft?", "a=arbeit"},
		{"Sag dem Magpie er soll aufhören mit dem was er da macht und einfach stehen bleiben", "m=hold"},
		{"Ich will dass beide Händler jetzt sofort hier antanzen", "a=herkommen b=herkommen"},
		{"Der Zweier Autohändler sieht übel aus, bring den mal in die Werkstatt", "b=repair"},
		{"Magpie, hau die Raketen wieder voll", "m=rearm"},
		{"Hier wird scharf geschossen, ich brauch Rückendeckung von allen!", "a=protect b=protect m=protect"},
		{"Lass den Magpie mal ein bisschen Erz buddeln", "m=auto_mine"},
		{"Alle Mann hinter mir her", "a=follow b=follow m=follow"},
		{"Der erste Autohändler soll da wo er ist auf Streife gehen", "a=patrol"},
		{"Mach mit Magpie da weiter wo ihr aufgehört habt", "m=arbeit"},
		{"Knöpf dir mal den Piraten da vorne vor", "a=attack b=attack m=attack"},
		{"Autohändler 2 soll sich verkrümeln, das ist zu gefährlich für den", "b=retreat"},
		{"Sammelt mal den ganzen Schrott ein der hier rumfliegt, Magpie macht das", "m=collect"},
		{"Flieg mit dem Magpie rüber nach Ostukar", "m=fly_to"},
		{"Autohändler 1 soll an der Merialis-Handelsstation festmachen", "a=dock"},
		{"Könntest du Autohändler 2 bitte 50 Waffenkomponenten besorgen lassen", "b=buy"},
		{"Der Magpie hat noch Eis an Bord, das soll weg, mach Geld draus", "m=sell"},
		{"Magpie bleibt hier, die beiden anderen gehen wieder handeln", "a=auto_trade b=auto_trade m=hold"},
		{"Autohändler eins zu mir und Autohändler zwei zurück in den Handel", "a=herkommen b=auto_trade"},
		{"Alle außer dem Magpie sollen warten", "a=hold b=hold"},
		{"Nimm du dir die Patrouillenmission am Außenposten mit dem Magpie", "m=take_mission"},
		{"Bring die Triebwerke vom Magpie wieder in Ordnung", "m=repair_modules"},
		{"Schluss jetzt mit Trödeln, ran an die Buletten!", "a=arbeit b=arbeit m=arbeit"},
		{"Pass auf mich auf Magpie", "m=protect"},
		{"Na dann los, ab nach Hause mit euch", "a=retreat b=retreat m=retreat"},
		{"Get both traders back to making money please", "a=arbeit b=arbeit"},
		{"Magpie, on me", "m=follow"},
		{"Tell trader two to stop", "b=hold"},
		{"Everybody go fix your ships", "a=repair b=repair m=repair"},
		{"Wo steckt eigentlich der Magpie?", "frage"},
		{"Wie läufts denn so mit dem Geldverdienen?", "frage"},
		{"Lohnt sich das überhaupt was die Händler da treiben?", "frage"},
		{"Was hat Autohändler 2 gerade geladen?", "frage"},
		{"Wie komm ich am schnellsten an ein größeres Schiff?", "frage"},
		{"Sollen wir lieber nach Varna fliegen oder hier bleiben?", "frage"},
		{"Gibts hier irgendwo Aufträge für mich?", "frage"},
		{"Ist Magpie heil geblieben?", "frage"},
		{"What is trader one doing right now?", "frage"},
		{"Hast du gut geschlafen?", "plausch"},
		{"Boah ist das schön hier draußen", "plausch"},
		{"Erzähl mir mal einen Witz", "plausch"},
		{"Ach vergiss es, war nur Spaß", "plausch"},
		{"Du bist echt ne Nervensäge weißt du das", "plausch"},
		{"Moin Nova, alles klar bei dir?", "plausch"},
		{"Tschüss, ich mach Schluss für heute", "plausch"},
		{"Alles gut, lass die mal machen", "plausch"},
		{"Der Magpie ist ein tolles Schiff", "plausch"},
		{"Haltet euch bloß von den Piraten fern", "plausch"},
	},
	"frisch": {
		{"Magpie, zisch ab, die ballern gleich auf dich", "m=retreat"},
		{"Du da mit den zwei Händlern, lass die mal wieder Umsatz machen", "a=arbeit b=arbeit"},
		{"Kann mal jemand auf mich aufpassen, am besten Autohändler 1", "a=protect"},
		{"Macht mal Pause, Leute", "a=hold b=hold m=hold"},
		{"Autohändler 2 kommt mit mir, Magpie buddelt weiter", "b=follow m=auto_mine"},
		{"Ich brauch dich hier, Magpie", "m=herkommen"},
		{"Dem Einser Händler fehlen Raketen, kümmer dich drum", "a=rearm"},
		{"Autohändler 1 klappert ganz schön, der gehört in die Werft", "a=repair"},
		{"Die ganze Truppe abmarsch hinter mir", "a=follow b=follow m=follow"},
		{"Magpie soll den Außenposten Zeneven anfliegen und da anlegen", "m=dock"},
		{"Verscherbel mal was Autohändler 2 so geladen hat", "b=sell"},
		{"Lasst euch nicht stören, Autohändler 1 kann ruhig wieder an seinen Job", "a=arbeit"},
		{"Bring them all to me", "a=herkommen b=herkommen m=herkommen"},
		{"Magpie go mining again and trader one hold still", "a=hold m=auto_mine"},
		{"Hey, wie siehts denn aus bei euch?", "frage"},
		{"Bin ich eigentlich reich?", "frage"},
		{"Hat der Zweier schon was verkauft?", "frage"},
		{"Kommt da gerade jemand auf uns zu?", "frage"},
		{"Was würdest du an meiner Stelle machen?", "frage"},
		{"Ist noch weit bis Merialis?", "frage"},
		{"Ha, dem hab ichs gezeigt!", "plausch"},
		{"Ich hol mir schnell nen Kaffee", "plausch"},
		{"Nicht schlecht, Herr Specht", "plausch"},
		{"Ihr sollt nicht immer so viel quatschen", "plausch"},
	},
	"zuletzt": {
		{"Magpie soll mal nen Zahn zulegen und wieder Eis hacken", "m=auto_mine"},
		{"Ey Leute, sammelt euch bei mir", "a=herkommen b=herkommen m=herkommen"},
		{"Autohändler 1 raus da, das wird zu heiß", "a=retreat"},
		{"Lass den Zweier mal stehen, der soll sich nicht rühren", "b=hold"},
		{"Verpasst dem Raider eine, alle zusammen", "a=attack b=attack m=attack"},
		{"Autohändler 2 hat ne Delle, kümmert sich da wer?", "b=repair"},
		{"Bleib an mir dran, Autohändler 1", "a=follow"},
		{"Die Händler sollen aufhören rumzustehen", "a=arbeit b=arbeit"},
		{"Magpie, guck mal ob hier in der Gegend was los ist, flieg ne Runde", "m=patrol"},
		{"Räumt das Treibgut auf", "a=collect b=collect m=collect"},
		{"Trader one, watch my back", "a=protect"},
		{"Magpie heads home, the others keep trading", "a=auto_trade b=auto_trade m=retreat"},
		{"Ich verlass mich auf dich Magpie, halt mir die Typen vom Leib", "m=protect"},
		{"Autohändler 1 zurück an die Schippe", "a=arbeit"},
		{"Wie viele Schiffe haben wir eigentlich?", "frage"},
		{"Was macht der Einser gerade so?", "frage"},
		{"Muss ich mir Sorgen machen?", "frage"},
		{"Wo krieg ich billig Raketen her?", "frage"},
		{"Na, was gibts Neues?", "frage"},
		{"Ohne euch wär ich aufgeschmissen", "plausch"},
		{"Mann ist das wieder ein Verkehr hier", "plausch"},
		{"Stör mich jetzt nicht", "plausch"},
		{"Jawoll, Volltreffer!", "plausch"},
		{"Was hältst du von Pizza?", "plausch"},
	},
	// Fuer den Vergleich kleiner Modelle am 29.12.2026 geschrieben, vorher nie benutzt.
	"vergleich": {
		{"Magpie, schwing deinen Hintern hierher", "m=herkommen"},
		{"Der Zweierhändler soll Feierabend machen und in Sicherheit fliegen", "b=retreat"},
		{"Autohändler 1, klemm dich an mein Heck", "a=follow"},
		{"Lasst den Raider nicht entkommen!", "a=attack b=attack m=attack"},
		{"Magpie sieht übel zerbeult aus, ab in die Werkstatt", "m=repair"},
		{"Keiner bewegt sich, bis ich was sage", "a=hold b=hold m=hold"},
		{"Schick den ersten Händler nach Merialis", "a=fly_to"},
		{"Da schwimmen Kisten rum, Magpie, hol die rein", "m=collect"},
		{"Autohändler 2 hat keinen Schuss mehr, der muss auffüllen", "b=rearm"},
		{"Ich hab Schiss, deckt mich alle", "a=protect b=protect m=protect"},
		{"Magpie zurück zum Eis und Autohändler 1 zu mir", "a=herkommen m=auto_mine"},
		{"Trader two, go make some cash", "b=arbeit"},
		{"Was kostet mich so ein neuer Frachter?", "frage"},
		{"Womit verdient Autohändler 1 gerade sein Geld?", "frage"},
		{"Sind hier Piraten unterwegs?", "frage"},
		{"Wie repariere ich ein Geschütz?", "frage"},
		{"Welcher Auftrag bringt am meisten?", "frage"},
		{"Kannst du auch Stationen bauen?", "frage"},
		{"Danke dir, gut gemacht", "plausch"},
		{"Heute läuft aber auch gar nichts", "plausch"},
		{"Lass die Händler bloß in Ruhe", "plausch"},
		{"Schön, dass ihr da seid", "plausch"},
		{"Ich geh kurz an die Tür", "plausch"},
		{"Was für eine Aussicht", "plausch"},
	},
	// 31.12.2026, seit 1.5.29 auch zum Abstimmen benutzt.
	"silvester": {
		{"Magpie, lass alles liegen und komm mal rum", "m=herkommen"},
		{"Autohändler 1, häng dich hinten dran", "a=follow"},
		{"Der zweite Händler soll da stehen bleiben, wo er ist", "b=hold"},
		{"Magpie soll sich mal wieder ums Eis kümmern", "m=auto_mine"},
		{"Autohändler 2 braucht dringend neue Raketen", "b=rearm"},
		{"Bring Autohändler 1 an der Varna Station unter", "a=dock"},
		{"Magpie, mach den Kerl da platt", "m=attack"},
		{"Autohändler 1 pfeift aus dem letzten Loch, flick ihn zusammen", "a=repair"},
		{"Ihr alle, haltet mir die Piraten vom Leib", "a=protect b=protect m=protect"},
		{"Autohändler 2, nichts wie weg da", "b=retreat"},
		{"Magpie sammelt den Schrott ein und Autohändler 2 fliegt nach Merialis", "b=fly_to m=collect"},
		{"Trader one, stay right where you are", "a=hold"},
		{"Wie viel Schaden hat Magpie abgekriegt?", "frage"},
		{"Was macht Autohändler 2 eigentlich gerade?", "frage"},
		{"Wo bekomme ich neue Raketen her?", "frage"},
		{"Lohnt sich Eis abbauen überhaupt?", "frage"},
		{"Wie weit ist es bis Merialis?", "frage"},
		{"Kann man Schiffe auch klauen?", "frage"},
		{"Guten Rutsch euch allen", "plausch"},
		{"Boah, bin ich müde heute", "plausch"},
		{"Das hast du super gemacht, Magpie", "plausch"},
		{"Nicht schießen, das sind Freunde", "plausch"},
		{"Ich hol mir mal schnell einen Kaffee", "plausch"},
		{"Haha, der war gut", "plausch"},
	},
	// 01.01.2027 vor den Verbesserungen von 1.5.29 geschrieben, nur zum Messen.
	"neujahr": {
		{"Autohändler 1, beweg dich mal zu mir rüber", "a=herkommen"},
		{"Magpie, lass dich nicht abhängen, immer schön hinterher", "m=follow"},
		{"Da hinten haut ein Pirat ab, hinterher, den kriegen wir!", "a=attack b=attack m=attack"},
		{"Ab jetzt rührt sich hier niemand mehr vom Fleck", "a=hold b=hold m=hold"},
		{"Ich werd beschossen, haltet mir die Kerle vom Hals", "a=protect b=protect m=protect"},
		{"Magpie geht wieder Eis kloppen, Autohändler 2 kommt zu mir", "b=herkommen m=auto_mine"},
		{"Autohändler 2, mach dass du da wegkommst", "b=retreat"},
		{"Autohändler 1 soll seinen Kram an den Mann bringen", "a=sell"},
		{"Der Magpie pfeift aus dem letzten Loch, lass den mal durchchecken und flicken", "m=repair"},
		{"Magpie, schau dich mal in der Gegend um, ob die Luft rein ist", "m=patrol"},
		{"So, auf gehts, alle mir nach", "a=follow b=follow m=follow"},
		{"Put trader one back on trading", "a=auto_trade"},
		{"Magpie, wait there for me", "m=hold"},
		{"Autohändler 2 soll rüber nach Ostukar", "b=fly_to"},
		{"Autohändler 1 muss nachladen, der ist leergeschossen", "a=rearm"},
		{"Sag mal, wo treibt sich der Zweier rum?", "frage"},
		{"Was bringt mir eigentlich so eine Lizenz?", "frage"},
		{"Haben wir heute schon Gewinn gemacht?", "frage"},
		{"Lasst die Finger von den Zivilisten", "plausch"},
		{"Ich bleib noch ein bisschen hier sitzen", "plausch"},
		{"Das war ja mal eine lahme Nummer", "plausch"},
		{"Auf dich ist Verlass, Nova", "plausch"},
		{"Ich such gerade meine Brille", "plausch"},
		{"Frohes neues Jahr euch allen!", "plausch"},
	},
	"andere": {
		{"Schrotti, ab in die Mine mit dir", "s=auto_mine"},
		{"Die Lady soll mir den Rücken freihalten", "l=protect"},
		{"Fischbrötchen, park mal bei der Varna Station", "f=dock"},
		{"Ich hätt gern dass Schrotti und die Lady Luck mal zu mir rüberkommen", "l=herkommen s=herkommen"},
		{"Lady Luck kümmert sich um den Piraten, Fischbrötchen haut ab", "f=retreat l=attack"},
		{"Kannst du dem Fischbrötchen sagen, es soll sein Zeug verticken?", "f=sell"},
		{"Wäre cool wenn Schrotti mal die Kisten da draußen einsackt", "s=collect"},
		{"Tja, die Lady hat ganz schön was abbekommen, da muss ein Mechaniker ran", "l=repair"},
		{"Alles stehen und liegen lassen, sofort!", "f=hold l=hold s=hold"},
		{"Fischbrötchen kann von mir aus wieder Waren rumkutschieren", "f=auto_trade"},
		{"Lady Luck, dreh hier mal ein paar Runden und halt die Augen offen", "l=patrol"},
		{"Ich fliege jetzt los, bleibt dicht hinter mir", "f=follow l=follow s=follow"},
		{"Lady Luck needs more missiles", "l=rearm"},
		{"Send Schrotti back to digging", "s=auto_mine"},
		{"Lady Luck, protège-moi s'il te plaît", "l=protect"},
		{"Schrotti, dur orada", "s=hold"},
		{"Was treibt Schrotti da eigentlich die ganze Zeit?", "frage"},
		{"Haben wir noch genug Kohle auf der Kante?", "frage"},
		{"Wer von euch hat noch Platz im Laderaum?", "frage"},
		{"Wie rüste ich eigentlich meine Waffen auf?", "frage"},
		{"Ist die Gegend hier gefährlich?", "frage"},
		{"Où est Fischbrötchen en ce moment ?", "frage"},
		{"Puh, das war knapp eben", "plausch"},
		{"Ihr seid die Besten", "plausch"},
		{"Mir ist langweilig", "plausch"},
		{"Wie heißt du eigentlich?", "plausch"},
		{"Gute Nacht zusammen", "plausch"},
		{"Schrotti ist mein Lieblingsschiff", "plausch"},
		{"Greift bloß keinen an!", "plausch"},
		{"Lol was für ein Tag", "plausch"},
	},
}

var probeFlotten = map[string]string{
	"":       `{"led_ships":[{"id":1,"name":"DU Magpie 1","class":"Magpie","doing":"Sucht Arbeit","order":"Auto-Bergbau"},{"id":2,"name":"Autohändler 1","class":"MagpieT","doing":"Sucht Arbeit","order":"Position halten"},{"id":3,"name":"Autohändler 2","class":"MagpieT","doing":"Unterwegs","order":"Fliegen nach · Merialis"}],"player_ship":{"id":99,"name":"Wayfarer"}}`,
	"andere": `{"led_ships":[{"id":1,"name":"Schrotti","class":"Magpie Miner","doing":"Baut Eis ab","order":"Auto-Bergbau"},{"id":2,"name":"Lady Luck","class":"KestrelFighter","doing":"Hält Position","order":"Position halten"},{"id":3,"name":"Fischbrötchen","class":"Camel Freighter","doing":"Sucht Arbeit","order":"Auto-Handel"}],"player_ship":{"id":99,"name":"Wayfarer"}}`,
}

var probeBuchstaben = map[string]string{"DU Magpie 1": "m", "Autohändler 1": "a", "Autohändler 2": "b", "Schrotti": "s", "Lady Luck": "l", "Fischbrötchen": "f"}

func (d *deutung) kurz() string {
	switch {
	case d == nil:
		return "nichts"
	case d.art == artFrage:
		return "frage"
	case d.art == artPlausch:
		return "plausch"
	}
	var teile []string
	for _, a := range d.auftraege {
		b := a.befehl
		teile = append(teile, probeBuchstaben[fmt.Sprint(a.schiff["name"])]+"="+b)
	}
	sort.Strings(teile)
	return strings.Join(teile, " ")
}

// TestVerstehtFreieSaetze fragt ein echtes Modell:
// WINGVOX_MODELL=wingvox-nemotron-bolt:e4b WINGVOX_PROBE=frei go test -run FreieSaetze -v ./internal/companion
func TestVerstehtFreieSaetze(t *testing.T) {
	modell := os.Getenv("WINGVOX_MODELL")
	if modell == "" {
		t.Skip("braucht ein laufendes Modell")
	}
	probe := os.Getenv("WINGVOX_PROBE")
	host := &customCallHost{callFn: func(string, map[string]any) (*mcp.ToolResult, error) { return textErgebnis(`{"ok":true}`), nil }}
	c, err := New(config.Config{Anbieter: "ollama", Modell: modell, BegleiterName: "Käpt'n Knopf"}, host, provider.NewOllamaClient("http://127.0.0.1:11435", modell, false, nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range strings.Fields("hold fly_to dock retreat follow protect protect_station repair rearm repair_modules continue patrol auto_trade auto_mine auto_salvage collect buy sell attack attack_station clear_area join_fleet leave_fleet fit_module remove_module take_mission do_mission") {
		c.angebot = append(c.angebot, befehlsart{w, w})
	}
	flotte := probeFlotten[probe]
	if flotte == "" {
		flotte = probeFlotten[""]
	}
	// Gleichwertig: Beides laesst das Schiff genau das tun, was gemeint war.
	gleich := strings.NewReplacer("m=arbeit", "m=auto_mine", "s=arbeit", "s=auto_mine", "a=arbeit", "a=auto_trade", "b=arbeit", "b=auto_trade", "f=arbeit", "f=auto_trade")
	richtig, still, gesamt, unnoetig, gerettet := 0, 0, 0, 0, 0
	nur := regexp.MustCompile(os.Getenv("WINGVOX_NUR")) // nur Saetze, auf die das passt
	beginn := time.Now()
	for _, p := range satzProben[probe] {
		if !nur.MatchString(p.satz) {
			continue
		}
		gesamt++
		c.buch = bordbuch{}
		c.buch.lerne(flotte)
		c.frage, c.deut = p.satz, nil
		d := c.deute(context.Background(), []mcp.Tool{spielOrderGanz, {Name: "say"}})
		if d == nil {
			d = &deutung{}
		}
		ist := d.kurz()
		n := c.liesGegen(context.Background(), d)
		redet := func(s string) bool { return s == "frage" || s == "plausch" }
		if gleich.Replace(ist) == gleich.Replace(p.soll) || redet(ist) && redet(p.soll) {
			richtig++
			if n != nil {
				unnoetig++
				t.Logf("fragt unnötig: %s: %s", p.satz, n.frage)
			}
			if ist != p.soll && redet(ist) {
				still++
			}
			continue
		}
		if n != nil {
			gerettet++
			t.Logf("fragt zu Recht: %s: %s", p.satz, n.frage)
		}
		t.Logf("FALSCH %s: soll %s, ist %s (%s) %v", p.satz, p.soll, ist, d.sinn, d.umgedeutet)
	}
	t.Logf("nachgefragt: %d unnötig, %d zu Recht", unnoetig, gerettet)
	t.Logf("%s, %s: %d von %d richtig, davon %d mit Frage und Plaudern vertauscht, %.1f s je Satz", modell, probe, richtig, gesamt, still, time.Since(beginn).Seconds()/float64(max(gesamt, 1)))
}

func TestSagtNichtsDoppeltUndErfindetKeineZeit(t *testing.T) {
	c := &Controller{}
	c.letzteSprueche = []spruch{{"Magpie ist unterwegs. Mach weiter.", time.Now()}}
	if ist := c.ohneWiederholung("Kestrel dockt an. Mach weiter."); ist != "Kestrel dockt an." {
		t.Fatalf("Wiederholung blieb: %q", ist)
	}
	if ist := c.ohneWiederholung("Mach weiter."); ist != "" {
		t.Fatalf("nur Wiederholung: %q", ist)
	}
	if ist := c.ohneWiederholung("Du hast 48.250 Credits."); ist != "Du hast 48.250 Credits." {
		t.Fatalf("Zahl zerlegt: %q", ist)
	}
	if c.untreu("In etwa einer Stunde.", "Magpie fliegt nach Merialis.") == "" {
		t.Fatal("erfundene Zeit nicht erkannt")
	}
}

// TestSprichtInRolle zeigt mit einem echten Modell, wie Bestaetigungen klingen.
func TestSprichtInRolle(t *testing.T) {
	modell := os.Getenv("WINGVOX_MODELL")
	if modell == "" {
		t.Skip("braucht ein laufendes Modell")
	}
	host := &customCallHost{callFn: func(string, map[string]any) (*mcp.ToolResult, error) { return textErgebnis(`{"ok":true}`), nil }}
	c, err := New(config.Config{Anbieter: "ollama", Modell: modell, BegleiterName: "Käpt'n Knopf"}, host, provider.NewOllamaClient("http://127.0.0.1:11435", modell, false, nil))
	if err != nil {
		t.Fatal(err)
	}
	c.buch.lerne(probeFlotten[""])
	for _, wesen := range []string{"", "Mürrischer alter Seebär, der über alles schimpft.", "Fröhlich und immer gut für einen Witz."} {
		c.wesen, c.letzteSprueche = wesen, nil
		for _, p := range [][3]string{
			{"Magpie, wieder Eis abbauen", "Verstanden. Magpie: ab zum Bergbau.", "Magpie (selbstständig Erz oder Eis abbauen)"},
			{"Der Zweier soll zur Werft", "Verstanden. Autohändler 2: ab in die Werft.", "Autohändler 2 (das Schiff reparieren lassen)"},
			{"Alle zu mir", "Verstanden. Alle 3 Schiffe: Kurs auf dich, bin unterwegs.", "Magpie, Autohändler 1, Autohändler 2 (zum Spieler herkommen)"},
		} {
			c.frage = p[0]
			namen := strings.Split(strings.Split(p[2], " (")[0], ", ")
			satz := c.redeInRolle(context.Background(), p[1], c.t("Seinen Befehl führen jetzt aus: %s.\nSag ihm nur das, in einem kurzen Satz in deiner Art.", p[2]), namen...)
			c.letzteSprueche = append(c.letzteSprueche, spruch{satz, time.Now()})
			t.Logf("%q -> %s", p[0], satz)
		}
		c.frage = "Magpie, beschütz mich"
		nein := "Magpie kann das gerade nicht: Unbewaffnet."
		t.Log("abgelehnt -> " + c.redeInRolle(context.Background(), nein, c.t("Das ging nicht: %s\nSag ihm nur das, in höchstens zwei kurzen Sätzen in deiner Art, mit dem Grund.", nein), "Magpie"))
	}
}
