package wissen

// Tipps schliessen Luecken in den Hilfetexten des Spiels: Antworten, die Spieler
// auf Fragen in der Steam-Community bekommen haben, in eigenen Worten (Stand
// Spiel 1.0.8, im Spiel nicht nachgeprueft), und Wegweiser fuer haeufige Fragen,
// deren Antwort in den Hilfetexten unter einer unerwarteten Ueberschrift steht. Aendert das Spiel etwas davon, gehoert die Zeile weg.
func Tipps(sprache string) []Seite {
	kapitel, tipps := "Tipps von Spielern", tippsDe
	if sprache == "en" {
		kapitel, tipps = "Player tips", tippsEn
	}
	seiten := make([]Seite, len(tipps))
	for i, t := range tipps {
		seiten[i] = Seite{Kapitel: kapitel, Titel: t[0], Text: t[1]}
	}
	return seiten
}

var tippsDe = [][2]string{
	{"Fracht über Bord werfen", "Öffne im All das Inventar, rechtsklicke die Ware und wirf sie ab. Angedockt geht das nicht. Versiegelte Missionsfracht lässt sich nicht abwerfen."},
	{"Ein eigenes Schiff verkaufen", "Verkauft wird an einer Werft. Wähle auf der Karte mit Linksklick das Schiff, das weg soll, rechtsklicke dann die Werft und verkaufe es ihr. Das Schiff, das du gerade selbst fliegst, geht nicht."},
	{"Geld vom Stationskonto abheben", "Öffne deine Station zum Bearbeiten und geh auf Versorgung & Budget. Dort zahlst du Geld ein und hebst es auch wieder ab. Abreißen musst du sie dafür nicht."},
	{"Der Bergbaulaser schießt nicht oder geht aus", "Schießt er gar nicht, schalte den Reiseantrieb aus und flieg nah an den Asteroiden heran.\nGeht er mittendrin aus, ist er überhitzt: Lass ihn abkühlen und schieß in kurzen Stößen, damit die Hitze im grünen Bereich bleibt."},
	{"Die Fabrik oder Station produziert nichts", "Meist fehlt ihr eine Ware. Im Reiter Produktionsfluss der Station ist die fehlende rot markiert. Kaufe sie oder baue die Fabrik, die sie herstellt."},
	{"Der Schiffbau kommt nicht voran", "Die Werft wartet meist auf Material. Die Seite Imperium zeigt deine Schiffe im Bau und was ihnen fehlt, oft Schiffsteile. Bring das Fehlende selbst zur Werft, dann geht es schneller."},
	{"Große Schiffe mit Torpedos treffen", "Geschütztürme schießen Torpedos aus der Ferne ab. Flieg von hinten dicht an die Triebwerke heran und feuere den Torpedo erst dort ab."},
	{"Schnell Geld verdienen", "Am Anfang bringen leichte Missionen am Außenposten Geld und Ansehen. Kaufe davon Händler und Bergbauschiffe und lass sie mit Auto-Handel und Auto-Bergbau arbeiten. Was sie verdienen, steckst du in weitere Schiffe."},
	{"Welcher Start für Anfänger", "Für den Einstieg empfehlen Spieler den Freelancer mit der Wayfarer: ein vielseitiges Schiff mit ordentlich Laderaum. Der Pirat ist der schwerste Start."},
	{"Eine Station bewaffnen und verteidigen", "Öffne den Stationsdesigner deiner Station und geh auf den Reiter Verteidigung. Dort planst du Geschütztürme und eine Kampfplattform ein. Auch Wachschiffe helfen."},
	{"Preise der eigenen Station ändern", "Ja, das geht. Auf dem Handelsreiter deiner Station legst du fest, zu welchem Preis sie kauft und verkauft."},
	{"Ansehen und Ruf bei einer Fraktion verbessern", "Erledige Missionen für diese Fraktion und verkaufe Waren an ihre Stationen. Gescheiterte Aufträge kosten Ansehen. Wie eine Fraktion dich sieht, zeigt die Seite Fraktionen."},
	{"Was die eigenen Schiffe verdienen", "Die Seite Imperium hat einen Reiter Finanzen. Er zeigt Einnahmen und Ausgaben nach Schiff und Station."},
	{"Geschütztürme schießen nicht", "Öffne die Feuerleitung. Dort sagst du den Türmen, ob sie dein Ziel angreifen, dich verteidigen oder das Feuer einstellen. Steht dort Feuer einstellen, schießen sie nicht."},
	{"Eigene Schiffe, Frachter oder Bergbauschiffe tun nichts und stehen herum", "Prüfe drei Dinge: ob das Schiff einen Kapitän hat, ob sein Laderaum voll ist und ob seine Automatisierung läuft. Sie startest du auf der Karte per Rechtsklick auf das Schiff."},
	{"Gamepad und Joystick", "Gamepad und Joystick werden unterstützt, aber noch als Beta. Macht das Probleme, hilft oft Steam Input."},
}

var tippsEn = [][2]string{
	{"Dropping cargo", "In space, open the inventory, right-click the item and jettison it. It does not work while docked. Sealed mission cargo cannot be jettisoned."},
	{"Selling one of your ships", "Ships are sold at a shipyard. On the map, left-click the ship you want to sell, then right-click the shipyard and sell it to the station. The ship you are flying yourself cannot be sold."},
	{"Withdrawing money from a station", "Open your station for editing and go to Supply & Budget. You can deposit money there and withdraw it again. There is no need to dismantle the station."},
	{"The mining laser does not fire or cuts out", "If it does not fire at all, switch the travel drive off and fly close to the asteroid.\nIf it cuts out while mining, it has overheated: let it cool down and use short bursts to keep the heat in the green."},
	{"The factory or station produces nothing", "It is usually missing an input. The Production Flow tab of the station marks the missing one in red. Buy it or build the factory that makes it."},
	{"Ship construction is stuck", "The shipyard is usually waiting for materials. The Empire page lists your ships in production and what they are missing, often ship parts. Bring the missing goods to the shipyard yourself to speed it up."},
	{"Hitting large ships with torpedoes", "Turrets shoot down torpedoes fired from afar. Fly up close behind the engines and only fire the torpedo there."},
	{"Earning money fast", "Early on, easy missions at the outpost bring money and standing. Use it to buy traders and miners and let them work with auto trade and auto mining. Put what they earn into more ships."},
	{"Best start for beginners", "Players recommend starting as a Freelancer with the Wayfarer: a versatile ship with decent cargo space. The Pirate is the hardest start."},
	{"Arming and defending a station", "Open the station designer of your station and go to the Defence tab. Plan turrets and a combat platform there. Guard ships help too."},
	{"Changing the prices of your station", "Yes, you can. On the trade tab of your station you set the prices it buys and sells at."},
	{"Improving your standing with a faction", "Complete missions for that faction and sell goods to its stations. Failed missions cost standing. The Factions page shows how a faction sees you."},
	{"What your own ships earn", "The Empire page has a Finances tab. It shows income and expenses by ship and station."},
	{"Turrets do not fire", "Open fire control. There you tell the turrets to attack your target, defend you or hold fire. If they are set to hold fire, they do not shoot."},
	{"Your own ships, freighters or miners do nothing and stand still", "Check three things: whether the ship has a captain, whether its cargo hold is full and whether its automation is running. You start automation on the map by right-clicking the ship."},
	{"Gamepad and joystick", "Gamepads and joysticks are supported, but still in beta. If that causes trouble, Steam Input often helps."},
}
