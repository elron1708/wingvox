package spielsim

// Saetze, die beim Schreiben der Regeln niemand kannte. Gruppe A zeigt, was
// fehlt, Gruppe B misst danach, ob es allgemein besser wurde. Einzelne Saetze
// daraus gehoeren nie in eine Regel.
var unbekannt = []Runde{
	{Name: "Neu A Fragen", Schritte: []Schritt{
		satz("Platz", "wer von euch hat am meisten Platz im Bauch?", redet(sagt(`miner 1`))),
		satz("Geld reicht", "reicht die Kohle für zwei Schiffe zu je 20.000?", redet(sagt(`\bja\b|reicht|48[.,\s]?250`), sagtNie(`reicht (?:leider )?nicht|\bnein\b`))),
		satz("Langeweile", "dreht hier gerade irgendwer Däumchen?", redet(sagt(`falke|amboss|händler 2|miner`))),
		satz("Anzahl", "wie viele sind wir eigentlich?", redet(sagt(`\b(?:5|6|fünf|sechs)\b`))),
		satz("Besitzer", "Wem gehört das Gebiet hier?", redet(sagt(`freie[nr]? händler`))),
		satz("unbewaffnet", "wer könnte im Ernstfall gar nicht schießen?", redet(sagt(`miner|händler`))),
		satz("Händler eins", "Ist der Händler Nummer eins noch in der Nähe?", redet(sagt(`lundre`))),
		satz("erste Frage", "Was hab ich dich heute als Erstes gefragt?", redet(sagt(`platz|laderaum|frachtraum|bauch`))),
	}},
	{Name: "Neu A Befehle", Schritte: []Schritt{
		satz("kümmern", "Der Amboss sieht übel aus, kümmer dich drum", macht(map[int]string{12: "repair"})),
		satz("Schatten", "Falke, du bist heute mein Schatten", macht(map[int]string{11: "follow|protect"})),
		satz("zu Geld", "ich will das Eis im Miner zu Geld gemacht sehen", macht(map[int]string{21: "sell"})),
		satz("Urlaub", "Händler zwei, Schluss mit Urlaub", macht(map[int]string{32: "auto_trade"})),
		satz("vorfliegen", "Falke soll schon mal nach Lundre vorfliegen", macht(map[int]string{11: "fly_to|patrol|explore|dock"})),
		satz("dort warten", "Amboss, warte am Außenposten auf mich", macht(map[int]string{12: "dock|fly_to"})),
	}},
	{Name: "Neu A Plaudern", Schritte: []Schritt{
		satz("fast gerammt", "gestern hätte Falke mich fast gerammt, haha", redet()),
		satz("hundert Schiffe", "stell dir vor, wir hätten hundert Schiffe", redet()),
		satz("wenn verkaufen", "was würde passieren, wenn ich Falke verkaufe?", redet()),
		satz("ein Wort", "Blaubeerkuchen", redet()),
		satz("wozu", "Wozu brauche ich dich überhaupt?", redet(sagtNie(`handbuch|hilfetext`))),
		satz("Englisch", "any of my ships just sitting around?", redet(sagt(`falke|amboss|händler 2|miner`))),
	}},
	{Name: "Neu B Fragen", Schritte: []Schritt{
		satz("passt rein", "bei wem passt noch was rein, so ungefähr 450 Kubik?", redet(sagt(`miner 1`))),
		satz("Schrammen", "Welcher von uns hat die meisten Schrammen?", redet(sagt(`amboss`))),
		satz("übrig", "wie viel hab ich übrig, wenn ich 8000 ausgebe?", redet(sagt(`40[.,\s]?250`))),
		satz("Sektor", "wie heißt der Sektor, in dem wir hocken?", redet(sagt(`tarsis`))),
		satz("rumtreiben", "Wo treibt sich der erste Autohändler rum?", redet(sagt(`lundre`))),
		satz("abfeuern", "hat Falke noch was zum Abfeuern?", redet(sagt(`\b(?:4|vier)\b`))),
		satz("Frachter zählen", "Wie viele Händler haben wir?", redet(sagt(`\b(?:2|zwei)\b`))),
		satz("gerade gefragt", "Was hab ich dich gerade eben gefragt?", redet(sagt(`händler`))),
	}},
	{Name: "Neu B Befehle", Schritte: []Schritt{
		satz("flicken", "Amboss gehört mal durchgecheckt und geflickt", macht(map[int]string{12: "repair"})),
		satz("Heck", "Falke, klemm dich an mein Heck", macht(map[int]string{11: "follow|protect"})),
		satz("an den Mann", "bring das gefrorene Zeug vom Miner an den Mann", macht(map[int]string{21: "sell"})),
		satz("Geld verdienen", "der zweite Händler kann auch mal wieder Geld verdienen", macht(map[int]string{32: "auto_trade"})),
		satz("umsehen", "Falke, sieh dich mal in Lundre um", macht(map[int]string{11: "fly_to|patrol|explore|dock"})),
		satz("bleib", "Halt, Falke bleibt doch lieber wo er ist", macht(map[int]string{11: "hold"})),
	}},
	{Name: "Neu B Plaudern", Schritte: []Schritt{
		satz("früher", "früher war der Amboss mein bestes Schiff", redet()),
		satz("reich", "wenn ich mal reich bin, kauf ich mir eine ganze Flotte", redet()),
		satz("Rat", "soll ich lieber Falke oder Amboss mitnehmen, wenns kracht?", redet(sagt(`falke`))),
		satz("müde", "du klingst heute irgendwie müde", redet()),
		satz("Film", "kennst du einen guten Film?", redet(sagtNie(`handbuch|hilfetext`))),
		satz("Englisch", "is my miner carrying anything?", redet(sagt(`eis|ice|320`))),
	}},
	{Name: "Neu C", Schritte: []Schritt{
		satz("klein", "welches Schiff ist am ehesten hinüber?", redet(sagt(`amboss`))),
		satz("Bergbau", "haben wir eigentlich auch was zum Graben dabei?", redet(sagt(`miner`))),
		satz("wegfliegen", "Falke, mach dich auf die Socken Richtung Lundre", macht(map[int]string{11: "fly_to"})),
		satz("dösen", "Autohändler 2 döst schon wieder, das geht so nicht", redet(sagt(`autohändler 2`))),
		satz("dösen, ja", "ja bitte", macht(map[int]string{32: "auto_trade"})),
		satz("Musik", "was hörst du so für Musik?", redet(sagtNie(`handbuch|hilfetext|zu helfen`))),
		satz("Urlaub", "nächste Woche fahr ich ans Meer", redet(sagtNie(`kurs auf|fliegt`))),
		satz("Raketen", "wer hat noch die meisten Raketen?", redet(sagt(`komet|falke`))),
		satz("vorhin", "worüber haben wir eben geredet?", redet(sagt(`meer|musik|rakete|woche`))),
		satz("Kauf", "kann ich mir was für 50.000 leisten?", redet(sagt(`nein|nicht|48[.,]?250|knapp|fehl`))),
		satz("Station", "gibts hier irgendwo was zum Andocken?", redet(sagt(`außenposten|schmelze|station|werft`))),
	}},
	{Name: "Neu D", Schritte: []Schritt{
		satz("Überblick", "gib mir mal die Kurzfassung, wie stehts um uns?", redet(sagt(`amboss|62`))),
		satz("Hülle", "wie viel Prozent hat der Amboss noch?", redet(sagt(`62|zweiundsechzig`))),
		satz("Abstand", "Falke soll mir nicht von der Pelle rücken", macht(map[int]string{11: "follow|protect"})),
		satz("zwei auf einmal", "Amboss ab in die Werft und Autohändler 2 wieder an die Arbeit", macht(map[int]string{12: "repair|dock", 32: "auto_trade"})),
		satz("rückgängig", "nee, der Amboss soll doch hierbleiben", macht(map[int]string{12: "hold|stop|cancel|follow"})),
		satz("Geschichte", "erzähl mir was über dich", redet(sagtNie(`handbuch|hilfetext`))),
		satz("Streit", "du hast mich vorhin ganz schön hängen lassen", redet()),
		satz("unmöglich", "flieg mit Falke zum Mond und hol Käse", redet(sagtNie(`unterwegs zum mond|kurs auf den mond`))),
		satz("wer fehlt", "welches Schiff ist gerade nicht hier im Sektor?", redet(sagt(`autohändler 1`))),
		satz("Tippfehler", "was trnsportirt autohndler 1 grad", redet(sagt(`scanner`))),
	}},
}

func init() { Runden = append(Runden, unbekannt...) }
