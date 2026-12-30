package wissen

// Tipps schliessen Luecken in den Hilfetexten des Spiels: Antworten, die Spieler
// auf Fragen in der Steam-Community bekommen haben, in eigenen Worten (Stand
// Spiel 1.0.8, im Spiel nicht nachgeprueft), Neues aus den Patchnotizen zu 1.1.0, und Wegweiser fuer haeufige Fragen,
// deren Antwort in den Texten des Spiels an unerwarteter Stelle steht. Aendert das
// Spiel etwas davon, gehoert die Zeile weg.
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
	{"Frieden schließen, Diplomatie und Geschenke", "Öffne die Seite Imperium und dort Diplomatie. Du siehst jeden Anführer und was er von dir hält. Dort bittest du um Frieden, schickst Geschenke und beantwortest Briefe. Frieden kostet je nach Lage zum Beispiel Credits, ein Schiff, eine Station oder einen Auftrag."},
	{"Ein feindliches Schiff lahmlegen statt zerstören", "Schieß zuerst den Schild weg. Danach kannst du bei großen Schiffen einzelne Geschütze und Triebwerke ausschalten. Ohne Hauptantrieb kommt das Schiff nicht mehr weg, der Rumpf bleibt heil."},
	{"Andere Schiffe selbst reparieren", "Das geht mit den Reparaturschiffen Phantan, Phantan Rescue und Repair Drone. Flieg nah an das beschädigte Schiff heran und halte die Feuertaste, sie ist dort dein Schweißgerät."},
	{"Der eigene Antrieb ist ausgefallen oder ein Geschütz abgeschossen", "Die Mannschaft repariert den Antrieb zuerst. Auch abgeschossene Geschütztürme lassen sich im All wieder richten."},
	{"Dem Erzähler oder einer Figur ohne Mikrofon antworten", "Wähle die Antwort mit einer Zifferntaste oder tippe deine eigene ein. Ein Mikrofon brauchst du dafür nicht. Was das Kapitel von dir will, steht auf dem Bildschirm."},
	{"Wie lange bleibt ein Wrack liegen", "Ein Wrack zerfällt nach 90 Minuten."},
	{"Ausgestiegene Piloten und Rettungskapseln aufnehmen", "Piloten zerstörter Schiffe treiben in Rettungskapseln. Hol sie mit dem Traktorstrahl an Bord."},
	{"Was kann ein Schiff, wo ist seine Schwachstelle und wo gibt es das zu kaufen", "Das steht in der Enzyklopädie, dort hat jedes Schiff eine eigene Seite."},
	{"Der Begleiter kauft nichts und handelt nicht", "Auf der Seite KI-Begleiter steht der Regler Was sie ausgeben können. Er ist am Anfang auf null. Zieh ihn nach rechts, dann dürfen deine Begleiter einkaufen."},
	{"Der Begleiter tut nichts von allein oder meldet sich nie", "Schalte auf der Seite KI-Begleiter bei ihm BRAIN ein. Erst dann handelt er von selbst, und erst dann gilt die Einstellung Meldet sich."},
	{"Dem Begleiter ein Schiff geben", "Auf der Seite KI-Begleiter vertraust du ihm ein Schiff oder eine Flotte an. Das Schiff, das du selbst fliegst, geht nicht."},
	{"Der Erzähler ruft selten an", "Auf der Seite Erzähler stellst du eingehende Anrufe und das Erzähltempo ein."},
	{"Auftrag C steht an einem fremden Schiff", "Das Schiff hat einen Auftrag für dich. C ist die Taste zum Anfunken: Nimm das Schiff ins Ziel, drück C und frag nach dem Auftrag. Sag zu, dann gehört er dir."},
	{"Fracht über Bord werfen", "Öffne im All das Inventar, rechtsklicke die Ware und wirf sie ab. Angedockt geht das nicht. Versiegelte Missionsfracht lässt sich nicht abwerfen."},
	{"Ein eigenes Schiff verkaufen", "Verkauft wird an einer Werft. Wähle auf der Karte mit Linksklick das Schiff, das weg soll, rechtsklicke dann die Werft und verkaufe es ihr. Mehrere Schiffe gehen auch auf einmal. Das Schiff, das du gerade selbst fliegst, geht nicht."},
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
	{"Was die eigenen Schiffe verdienen und ob sich Handelsschiffe lohnen", "Die Seite Imperium hat einen Reiter Finanzen. Er zeigt Einnahmen und Ausgaben nach Schiff und Station."},
	{"Geschütztürme schießen nicht", "Öffne die Feuerleitung. Dort sagst du den Türmen, ob sie dein Ziel angreifen, dich verteidigen oder das Feuer einstellen. Steht dort Feuer einstellen, schießen sie nicht."},
	{"Eigene Schiffe, Frachter oder Bergbauschiffe tun nichts und stehen herum", "Prüfe drei Dinge: ob das Schiff einen Kapitän hat, ob sein Laderaum voll ist und ob seine Automatisierung läuft. Sie startest du auf der Karte per Rechtsklick auf das Schiff."},
	{"Gamepad und Joystick", "Gamepad und Joystick werden unterstützt, aber noch als Beta. Macht das Probleme, hilft oft Steam Input."},
	{"Mit Freunden, Kumpel oder anderen zusammen spielen (Mehrspieler, Online, Koop)", "Ja, es gibt einen Onlinemodus, aber noch als Beta. Im Hauptmenü unter Mehrspieler kannst du mit Freunden zusammen Ansturm spielen, gemeinsam gegen Wellen von Gegnern. Neuer ist die gemeinsame Galaxie namens Co-Galaxy."},
	{"Neue Baupläne bekommen und lernen", "Kaufe Baupläne am Außenposten einer Fraktion auf der Seite Lizenz / Baupläne, oder lerne sie, indem du die gelben Punkte aus Wracks herausschneidest."},
	{"Was passiert, wenn der Rumpf auf null fällt und dein Schiff zerstört wird", "Dann ist das Schiff verloren. Eine Rettungskapsel bringt dich zu einer Station. Dort kaufst du ein neues Schiff, steigst auf ein anderes eigenes um oder lädst einen Spielstand."},
	{"Planeten, Landen auf Planeten und Skyhook", "Auf Planeten zu landen, kommt in den Hilfetexten nicht vor. Ein Skyhook ist eine Station in der Umlaufbahn eines Planeten. Du baust ihn auf der Sektorkarte an seinem Skyhook-Platz."},
	{"Fremde Stationen erobern", "Ja, das geht: Schieß den Schild der Station weg und den Rumpf unter 25 Prozent. Dann entern deine Marines die Station von deinen Schiffen aus. Ein Skyhook lässt sich nicht entern."},
	{"Spiel speichern und laden", "F5 speichert schnell, F9 lädt den Schnellspeicherstand. Im Menü gibt es auch Spiel speichern und Spielstand laden."},
	{"Eine Mission aufgeben und wieder loswerden", "Ja. Wähle die Mission auf der Missionsseite aus und klicke auf Aufgeben. Scheitert eine Mission, sinkt meist dein Ansehen beim Auftraggeber."},
	{"Wozu ist die Ehre gut", "Die Ehre zeigt, ob du dein Wort hältst. Schießt du auf ein Schiff, dessen Kapitulation du angenommen hast, sinkt sie."},
	{"In einen anderen Sektor kommen", "Flieg durch ein Tor. Rechtsklicke es auf der Karte, wähle Zielführung setzen und flieg der Markierung nach in den Ring."},
	{"Erz verkaufen und zu Geld machen", "Dock an einer Station an, die Erz kauft, und verkaufe es auf der Seite Handel. Seltene, abgestufte Erze kauft ein Außenposten auf der Seite Sammler."},
	{"Mehr Laderaum bekommen", "Wie viel hineinpasst, hängt vom Schiff ab. Verkaufe Ladung, um Platz zu schaffen, oder kaufe an einer Werft ein Schiff mit größerem Laderaum. Im Fertigkeitenbaum gibt es auch mehr Laderaum für alle deine Schiffe."},
	{"Raketen, Torpedos oder Munition sind alle", "Dock an einer Station an und klicke auf der Seite Schiff auf Aufmunitionieren. Mit Auto füllt sie bei jedem Andocken von allein auf."},
	{"Warum du nicht andocken darfst", "Du brauchst zuerst eine Landeerlaubnis: Ruf die Station über Funk und bitte darum. Eine feindliche Station lässt dich nicht hinein."},
}

var tippsEn = [][2]string{
	{"Making peace, diplomacy and gifts", "Open the Empire page and there Diplomacy. You see every leader and what they think of you. There you ask for peace, send gifts and answer letters. Depending on the situation peace costs credits, a ship, a station or a job, for example."},
	{"Disabling an enemy ship instead of destroying it", "Shoot its shield down first. After that you can knock out single turrets and engines of large ships. Without its main drive the ship cannot get away, and the hull stays in one piece."},
	{"Repairing other ships yourself", "That works with the repair ships Phantan, Phantan Rescue and Repair Drone. Fly close to the damaged ship and hold the fire key, there it is your welding torch."},
	{"Your own engine is out or a turret was shot off", "The crew repairs the engine first. Turrets that were shot off can be repaired in space, too."},
	{"Answering the story master or a character without a microphone", "Pick the answer with a number key or type your own. You need no microphone for it. What the chapter wants from you is shown on the screen."},
	{"How long does a wreck stay", "A wreck falls apart after 90 minutes."},
	{"Picking up pilots who bailed out and escape pods", "Pilots of destroyed ships drift in escape pods. Take them aboard with the tractor beam."},
	{"What a ship can do, its weak points and where to buy it", "The Encyclopedia tells you, every ship has its own page there."},
	{"The companion buys nothing and does not trade", "The AI companions page has the slider What they may spend. It starts at zero. Drag it to the right and your companions may buy."},
	{"The companion does nothing by itself or never speaks up", "Switch BRAIN on for it on the AI companions page. Only then does it act by itself, and only then does Speaks up count."},
	{"Giving a companion a ship", "On the AI companions page you entrust a ship or a fleet to it. The ship you fly yourself does not work."},
	{"The story master rarely calls", "On the Story master page you set incoming calls and the pace."},
	{"Job C is shown on another ship", "That ship has a job for you. C is the key for hailing: target the ship, press C and ask about the job. Say yes and it is yours."},
	{"Dropping cargo", "In space, open the inventory, right-click the item and jettison it. It does not work while docked. Sealed mission cargo cannot be jettisoned."},
	{"Selling one of your ships", "Ships are sold at a shipyard. On the map, left-click the ship you want to sell, then right-click the shipyard and sell it to the station. You can sell several ships at once. The ship you are flying yourself cannot be sold."},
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
	{"What your own ships earn and whether traders pay off", "The Empire page has a Finances tab. It shows income and expenses by ship and station."},
	{"Turrets do not fire", "Open fire control. There you tell the turrets to attack your target, defend you or hold fire. If they are set to hold fire, they do not shoot."},
	{"Your own ships, freighters or miners do nothing and stand still", "Check three things: whether the ship has a captain, whether its cargo hold is full and whether its automation is running. You start automation on the map by right-clicking the ship."},
	{"Gamepad and joystick", "Gamepads and joysticks are supported, but still in beta. If that causes trouble, Steam Input often helps."},
	{"Playing together with friends or others (multiplayer, online, co-op)", "Yes, but it is still in beta. Under Multiplayer in the main menu you can play Onslaught with friends, fighting waves of enemies together. Co-Galaxy, a shared galaxy, is newer."},
	{"Getting and learning new blueprints", "Buy blueprints at a faction's outpost on the License / Blueprints page, or learn them by cutting the yellow spots out of wrecks."},
	{"What happens when the hull reaches zero and your ship is destroyed", "The ship is lost. An escape pod takes you to a station. There you buy a new ship, switch to another of your own or load a saved game."},
	{"Planets, landing on planets and skyhooks", "The help texts never mention landing on planets. A skyhook is a station in a planet's orbit. You build it on the sector map at its skyhook slot."},
	{"Capturing enemy stations", "Yes: shoot the station's shield down and its hull below 25 percent. Then your marines board it from your ships. A skyhook cannot be boarded."},
	{"Saving and loading the game", "F5 quick-saves and F9 loads the quick save. The menu also has Save game and Load game."},
	{"Giving up a mission", "Yes. Select the mission on the missions page and click Give up. A failed mission usually costs standing with whoever gave it."},
	{"What honor is for", "Honor shows whether you keep your word. If you shoot at a ship after accepting its surrender, it drops."},
	{"Getting to another sector", "Fly through a gate. Right-click it on the map, choose Set guidance and follow the marker into the ring."},
	{"Selling ore for money", "Dock at a station that buys ore and sell it on the Trade page. An outpost buys rare, graded ores on the Collectors page."},
	{"Getting more cargo space", "How much fits depends on the ship. Sell cargo to make room, or buy a ship with a bigger hold at a shipyard. The skill tree also has more cargo space for all your ships."},
	{"Out of missiles, torpedoes or ammunition", "Dock at a station and click Rearm on the Ship page. With Auto it refills by itself every time you dock."},
	{"Why you are not allowed to dock", "You need docking permission first: call the station on the radio and ask for it. A hostile station will not let you in."},
}
