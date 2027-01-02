# Wingvox

**KI-Begleiter für Galaxy Unwritten (inoffiziell)**

[![Downloads](https://img.shields.io/github/downloads/elron1708/wingvox/total)](https://github.com/elron1708/wingvox/releases)

Wingvox ist ein kostenloses, inoffizielles Hobby-Programm für Windows: ein kleiner Begleiter, der dir während des Spielens Fragen zu Galaxy Unwritten beantwortet, dir Stellen zeigt und auf den Spielbildschirm schauen kann (ab Werk an, abschaltbar). Das Programm verbindet sich dafür direkt mit dem KI-Anbieter deiner Wahl (mit deinem eigenen Schlüssel) oder läuft lokal mit Ollama auf deinem PC. Läuft deine Crew lokal, übernimmt ihre KI auch den Storyteller. Gibst du ihm stattdessen einen Dienst im Internet, gehen die Gespräche mit den Figuren dorthin, auch wenn die Crew lokal läuft.

> **Hinweis:** Wingvox ist ein Hobby-Projekt in Entwicklung und kann noch Fehler enthalten. Keine Gewähr auf Vollständigkeit, Richtigkeit und fehlerfreie Funktion.
>
> **Note:** Wingvox is a hobby project in development and may still contain bugs. No guarantee of completeness, accuracy or error-free operation.

> **Spiel-Version 1.1.3:** KI-Begleiter und Storyteller gehören laut den [Patchnotes](https://steamdb.info/patchnotes/27793903/) wieder zum normalen Spiel. Wer nur dafür in den Steam-Zweig „modder“ gewechselt ist, kann in die Standardversion zurück. Dafür brauchst du Wingvox ab 1.5.29. Stand 1.1.2027, die Verbindung haben wir in einer Spielrunde bestätigt.
>
> **Game version 1.1.3:** according to the [patch notes](https://steamdb.info/patchnotes/27793903/), AI companions and the storyteller are part of the regular game again. If you only switched to the Steam branch “modder” for them, you can go back to the default version. You need Wingvox 1.5.29 or later for this. As of 1 January 2027, we confirmed the connection in one play session.

> **Für wen ist Wingvox?** Für Spieler, die einen KI-Dienst selbst einrichten können. Welche KI du nimmst, entscheidest du. Wingvox sagt dir nur, ob deine Grafikkarte für die KI auf deinem PC reicht, und empfiehlt keinen bestimmten Dienst. In der Auswahl stehen nur Dienste, bei denen wir keine Regel gegen private Nutzung im Spiel gefunden haben (Stand Dezember 2026, ohne Gewähr). Alles andere kannst du auf eigene Gefahr selbst eintragen.
>
> **Who is Wingvox for?** For players who can set up an AI service themselves. You decide which AI you use, Wingvox only tells you whether your graphics card is enough for the AI on your PC, and recommends no particular service. The list only contains services where we found no rule against private use in a game (as of December 2026, no guarantee). You can enter anything else yourself at your own risk.

> **Kostenlose KI-Dienste sind stark eingeschränkt:** Sie erlauben meist nur wenige Anfragen am Tag oder pro Stunde. Je nach Dienst ist nach kurzer Spielzeit Schluss, bis das Limit neu startet. Wer länger spielen will, braucht Guthaben beim Dienst oder die KI auf dem eigenen PC. Die Limits legt der Anbieter fest und kann sie jederzeit ändern.
>
> **Free AI services are heavily limited:** most allow only a few requests per day or hour. Depending on the service, you may have to stop after a short time until the limit resets. To play longer you need credit with the service or the AI on your own PC. The provider sets the limits and can change them at any time.

## Warum es kaum noch kostenlose Online-KI gibt

Ich habe lange gesucht und vieles ausprobiert, aber ehrlich: Es gibt kaum noch Möglichkeiten, KI kostenlos über Online-Dienste zu nutzen – außer lokal auf dem eigenen PC.

Die Anbieter, bei denen das nicht eindeutig erlaubt war, sind zu eurem und meinem Schutz aus Wingvox rausgeflogen. Ihr könnt sie aber weiterhin unter Einstellungen → „Eigene KI einbinden" selbst eintragen, wenn ihr sie nutzen wollt – dann allerdings auf eigene Gefahr und auf eigene Kosten. Und falls ihr nicht wisst, wie das geht: Fragt einfach eure bevorzugte KI – die kann euch bei der Einrichtung sicherlich helfen.

Neben dem Spiel braucht die lokale KI nach meiner Erfahrung eine Grafikkarte mit mindestens 16 GB. Ab 8 GB lässt sie sich einrichten, das Spiel kann dann aber ruckeln.

Dafür ein ehrliches Sorry von mir. Wingvox lässt sich aber weiterhin nutzen – lokal, mit einem Dienst aus der Auswahl oder mit einem selbst eingetragenen.

## So startest du (geführter Start)

Die KI wählst und richtest du selbst ein. Wingvox zeigt dir dabei immer nur einen Schritt:

1. **KI:** Du wählst zwischen **„KI auf diesem PC“** (kein Konto nötig; der Storyteller vergibt damit einfache Aufträge, für lange Geschichten gibst du ihm ein größeres Modell) und **„Dienst im Internet“** (eigenes Konto nötig, mit den Limits des Anbieters). Wingvox empfiehlt dir passend zu deiner Grafikkarte einen der beiden Wege und sagt, warum.
2. **Spiel:** **„Spiel starten“** klicken (oder wie gewohnt über Steam starten) und den Spielstand laden.
3. **Begleiter:** Im Spiel unter **AI companions** bis zu acht Begleiter (und auf Wunsch den Storyteller) einladen – Wingvox findet die Namen selbst („Im Spiel suchen“).
4. **Losfliegen:** Knopf klicken oder 45 Sekunden warten. Danach verbindet sich Wingvox von selbst, sobald das Spiel läuft.

Die **Brücke** zeigt jederzeit, ob Spiel, KI und Crew bereit sind; **„Etwas klappt nicht?“** hilft bei der Fehlersuche. Du sprichst im Spiel einfach frei mit deiner Crew, feste Sprachbefehle gibt es nicht. Die ausführliche Anleitung steht in [ANLEITUNG.md](ANLEITUNG.md).

Jeder Begleiter hat einen eigenen Verlauf und eine eigene MCP-Verbindung. Alle teilen sich ein Modell. Die Crew fragt es nacheinander an. Mehr aktive Begleiter können Wartezeiten und Kosten erhöhen. Wingvox begrenzt die kostenlosen OpenRouter-Modelle auf das Tageslimit, das OpenRouter für dein Konto meldet (ohne Auskunft 50 Chatversuche), einschließlich Tests und Ausweichmodellen. Nur eine Wingvox-Instanz pro Konfiguration verwenden. Für andere Anbieter gilt diese Sperre nicht.

Windows schützt gespeicherte API-Schlüssel beim nächsten Speichern mit DPAPI für das aktuelle Benutzerkonto. Auf einem anderen PC den Schlüssel neu einrichten. Bei aktivierter Bildschirmfreigabe können alle Begleiter Spielbilder an den gewählten Anbieter senden. Dafür ist ein bildfähiges Modell nötig.

**English** — Invite up to eight companions in the game. Enter the first name in Setup and the remaining names in Crew. Leave unused slots blank. Start and Stop control the whole group. Sessions share one model and the daily limit OpenRouter reports for your account when using free models (50 chat attempts if unknown). Screenshot sharing applies to the whole crew.

## Neu in v1.5.32

**Deutsch**

- **Großes Modell für die Crew, auch neben dem Spiel (Qwen4 35B):** Unter **KI** → „Für Fortgeschrittene“ kannst du es laden, der Download ist etwa 24 GB groß. Es entscheidet selbst wie eine große KI im Internet, statt von Wingvox geführt zu werden. Wingvox misst beim Verbinden, was das Spiel an Speicher übrig lässt, und stellt es danach ein. Ist nur wenig Arbeitsspeicher frei, liest Qwen4 einen Teil von der SSD und antwortet langsamer; dafür lädt Wingvox nach deiner Bestätigung ein Zusatzprogramm (llama.cpp, etwa 0,4 GB, nur mit Karten von NVIDIA). Ist zu wenig Platz, übernimmt für diese Runde Nemotron. Neben dem Spiel ist das noch kaum erprobt.
- **Nachfrage vor jedem KI-Download:** Bevor Wingvox ein Modell oder Ollama lädt, siehst du, was es ist, woher es kommt und wie groß es ist. Modelle kommen nur von Hugging Face, Ollama von der offiziellen Seite.
- **Neue Befehle nach einem Spiel-Update:** Bringt ein Update neue Befehle für die Crew, zeigt Wingvox sie dir beim Verbinden.
- **Empfehlung beim ersten Start:** Wingvox sieht sich deine Grafikkarte an, empfiehlt dir die KI auf diesem PC oder einen Dienst im Internet und sagt, warum. Ändern kannst du es jederzeit unter **KI**. Der Hinweis auf ein größeres Modell beim Start ist weg.
- **CEO deiner Fraktion:** Führt ein Begleiter deine Fraktion, versteht er mit der KI auf deinem PC jetzt auch Aufträge wie Bauen, Schiffe bestellen oder Frieden schließen. Bei allem, was viel kostet oder Folgen hat, fragt er vorher nach. Mit einer echten Fraktion ist das noch ungetestet.
- **Dein Helfer:** Erklärt er dir etwas, zeigt er dir die passende Seite oder Station im Spiel. Auf „Wo ist die nächste Werft?“ nennt er sie dir mit Entfernung.
- **Modelle löschen:** Unter Einstellungen → „Geladene KI-Modelle“ siehst du, wie viel Platz jedes Modell belegt, und kannst es löschen.
- **Mehr Aufträge kommen an:** Angebote am Missionsbrett blockieren die Aufträge des Storytellers nicht mehr, und gekämpft wird gegen den, um den es im Auftrag geht.
- **Klingt mehr nach Mensch:** Mit der KI auf deinem PC erzählen Begleiter Neuigkeiten in eigenen Worten statt immer im selben Satz. Den Missionsnamen sagen sie nicht mehr bei jedem Schritt, und was eine Figur dir gerade erzählt hat, wiederholen sie nicht.
- **Kurze Nachfragen:** „Status“ oder „und Händler 2?“ werden als Frage verstanden.
- **Transporter fliehen:** Wird ein unbewaffnetes Transportschiff wie eine Kurierdrohne beschossen, bringt der Begleiter es in Sicherheit.
- **BRAIN kümmert sich selbst:** Schaltest du im Spiel BRAIN ein, handelt der Begleiter mit der KI auf deinem PC jetzt ungefragt. Volle Schiffe verkaufen und arbeiten danach weiter. Händler und Miner ohne Arbeit legen wieder los.
- **BRAIN im Kampf:** Sind Feinde bei dir, greifen geführte Kampfschiffe in deinem Sektor ein, nicht erst nach dem ersten Treffer. Bei großer Übermacht ziehen sie sich früher zurück. Was du ihnen gerade befohlen hast, geht vor.
- **Nachladen und reparieren:** Hat ein geführtes Schiff keine Raketen mehr oder ist es stark beschädigt, schickt er es los, sobald bei dir Ruhe ist. Immer nur eines. Das kostet Credits, höchstens so viel, wie du im Spiel unter „Was sie ausgeben dürfen“ erlaubst.
- **Verkauf läuft zu Ende:** „An die Arbeit“ bricht einen laufenden Verkauf nicht mehr ab.
- **Storyteller beginnt gleich:** Mit der KI deiner Crew bietet er den ersten Auftrag bald nach dem Verbinden an, auch wenn du noch angedockt bist.
- **Aufträge mit Action:** Gibt es Gegner in der Gegend, gehört zu den Aufträgen mit der KI deiner Crew ein Kampf. Nur hinfliegen und warten gibt es dann nicht mehr. Nach einem Kampf kann ein ruhiger Botengang kommen. Auch Axiom und Rift Brood können Gegner sein.
- **Aufträge ergeben mehr Sinn:** Der Anlass muss zum Ziel passen, und die Figur sagt, wozu der Auftrag gut ist.
- **Keine veralteten Warnungen:** Sind die Feinde schon weg, warnt dich niemand mehr vor ihnen.
- **Raketen:** Eine Station, an der du keine bekommen hast, nennt der Begleiter nicht noch einmal. Ob es an einer anderen welche gibt, zeigt das Spiel vorher nicht.
- **Storyteller mit größeren KIs:** Häufige Formfehler in Aufträgen werden berichtigt, statt dass das Spiel sie ablehnt.

**English**

- **A large model for the crew, even alongside the game (Qwen4 35B):** You can download it under **AI** → “For advanced users”, it is about 24 GB. It decides for itself like a large online AI instead of being guided by Wingvox. When connecting, Wingvox measures how much memory the game leaves and adjusts the model to that. If only little RAM is free, Qwen4 reads part of the model from the SSD and answers more slowly; for this Wingvox downloads an extra program after you confirm it (llama.cpp, about 0.4 GB, NVIDIA cards only). If there is not enough room, Nemotron takes over for that session. This has hardly been tested alongside the game yet.
- **A question before every AI download:** Before Wingvox downloads a model or Ollama, you see what it is, where it comes from and how large it is. Models only come from Hugging Face, Ollama from its official site.
- **New orders after a game update:** If an update brings new orders for the crew, Wingvox shows them to you when connecting.
- **A recommendation on first start:** Wingvox looks at your graphics card, recommends the AI on this PC or a service on the internet and tells you why. You can change it at any time under **AI**. The note about a larger model at startup is gone.
- **CEO of your faction:** If a companion leads your faction, it now also understands orders such as building, ordering ships or making peace with the AI on your PC. It asks first before anything costly or far-reaching. This is still untested with a real faction.
- **Your helper:** When it explains something, it shows you the matching page or station in the game. Ask “where is the nearest shipyard?” and it names one and how far it is.
- **Delete models:** Under Settings → “Downloaded AI models” you see how much space each model takes and can delete it.
- **More jobs arrive:** Offers on mission boards no longer block the storyteller's jobs, and you fight the enemy the job is about.
- **Sounds more human:** With the AI on your PC, companions tell you news in their own words instead of the same sentence every time. They no longer repeat the mission name at every step or what a character has just told you.
- **Short follow-ups:** “Status” or “and trader 2?” are understood as questions.
- **Transports flee:** If an unarmed transport such as a courier drone comes under fire, the companion takes it to safety.
- **BRAIN takes care of things:** With BRAIN switched on in the game, a companion using the AI on your PC now acts without being asked. Full ships sell and then go back to work. Idle traders and miners start again.
- **BRAIN in combat:** When enemies are near you, the combat ships it leads in your sector step in, not only after the first hit. Heavily outnumbered, they pull back earlier. What you have just ordered comes first.
- **Rearming and repairs:** If a ship it leads is out of missiles or badly damaged, it is sent off once things are quiet around you. Only one at a time. This costs credits, never more than you allow in the game for what they may spend.
- **Sales run to the end:** Telling a ship to get to work no longer cancels a sale in progress.
- **The Storyteller starts right away:** Using your crew's AI, it offers the first job soon after connecting, even while you are docked.
- **Jobs with action:** If there are enemies in the area, jobs using your crew's AI include a fight. Just flying there and waiting is gone in that case. After a fight, a quiet errand can follow. Axiom and Rift Brood can be enemies too.
- **Jobs make more sense:** The reason has to match the destination, and the character says what the job is good for.
- **No outdated warnings:** Once the enemies are gone, nobody warns you about them any more.
- **Missiles:** A station where you could not get any is not suggested again. The game does not show in advance whether another one has them.
- **Storyteller with larger AIs:** Common format mistakes in jobs are corrected instead of being rejected by the game.

## Neu in v1.5.31

**Deutsch**

- **Storyteller ohne zweites Modell:** Denkt deine Crew auf deinem PC, übernimmt ihre KI jetzt auch den Storyteller. Figuren bieten dir einzelne Aufträge an. Die KI erfindet Anlass, Schritte und Ausgang selbst. Zur Wahl stehen ihr die Orte, Gegner, Stationen und Nachrichten aus deinem laufenden Spielstand, und Wingvox prüft, ob der Auftrag fliegbar ist.
- **Aufträge mit Ziel:** Jeder dieser Aufträge besteht aus Schritten mit einem festen Ort und startet erst nach deinem „Annehmen“.
- **Kleine Geschichten:** Aufträge bauen aufeinander auf, mit derselben Figur und denselben Gegnern. Die KI entscheidet, welcher Auftrag kommt, wie es weitergeht und wann Schluss ist. Eine Geschichte hat höchstens fünf Aufträge.
- **Versprochene Hilfe kommt:** Bittest du eine Figur um Jäger und sie sagt zu, schickt Wingvox zwei echte Schiffe. Geht es gerade nicht, sagt sie das.
- **Storyteller bleibt aus:** Schaltest du „Storyteller mitnehmen“ aus, kommt er auch nach dem Laden nicht mehr von selbst zurück.
- **Immer ein Auftrag:** Ist ein Auftrag fertig, darf der nächste gleich kommen. Bisher gab es 10 Minuten Pause. Nach einem Nein oder Abbruch hast du etwa eine Minute Ruhe. Das gilt für alle KIs.
- **Mehr Abwechslung:** Kampf, Botengang und Erkundung wechseln sich öfter ab. Größere KIs bekommen dafür einen Hinweis, welche Art zuletzt dran war.
- **Fragen bleiben Fragen:** „Wie geht's der …?“ oder ein Widerspruch löst mit der KI auf deinem PC keinen Befehl mehr aus. Widersprichst du, sieht der Begleiter im Spiel nach, was das Schiff wirklich tut.
- **Das richtige Schiff:** Schiffe mit einem Zusatz in Klammern im Namen werden erkannt. Kennt der Begleiter ein Schiff nicht, sagt er das, statt von einem anderen zu erzählen.
- **Orte von der Karte:** „In welchem System liegt …?“ beantwortet der Begleiter mit der Karte deines Spielstands. Eine Station lässt sich jetzt beschützen, und findet er sie nicht, ändert er nichts.
- **Einfachere Einstellungen:** Unter KI siehst du nur noch zwei Karten, „Crew“ und „Storyteller“. Dort steht, womit sie denken, und mit „Ändern“ wählst du etwas anderes. Seltenes ist eingeklappt.
- **Unbekannte Fragen:** Die KI auf deinem PC bekommt für Fragen, die Wingvox nicht kennt, jetzt den ganzen Überblick: alle Schiffe, Laderaum, Geld, Gebiet und Feinde in Sicht.
- **Besseres Gedächtnis im Gespräch:** Der Begleiter weiß, was ihr zuletzt besprochen habt und womit ihr angefangen habt.
- **Eigene Modelle:** Selbst in das Ollama von Wingvox geladene Modelle stehen unter KI → „Für Fortgeschrittene“ in der Liste. Geprüft sind sie nicht.
- **Kontextgröße:** Ebenfalls dort stellst du ein, wie viel sich die lokale KI im Gespräch merkt. Mehr braucht mehr Grafikspeicher.
- **Fehlerbericht speichern:** Unter Einstellungen → Hilfe speicherst du mit einem Klick, was zuletzt passiert ist, ohne Namen. Verschickt wird nichts.
- **Ehrlich gesagt:** Die Geschichten sind einfacher als mit einem großen Modell, und nach einem Neustart von Wingvox beginnt eine neue. Getestet in einem nachgestellten Spiel, im echten Spiel noch nicht (Stand 1.1.2027).

**English**

- **Unknown questions:** for questions Wingvox does not know, the AI on your PC now gets the full picture: all ships, cargo space, money, territory and enemies in sight.
- **Better memory in the talk:** the companion knows what you discussed last and how you started.
- **Your own models:** models you downloaded into Wingvox's Ollama yourself are in the list under AI → “Advanced”. They are not tested.
- **Context size:** also there you set how much the local AI remembers in a talk. More needs more graphics memory.
- **Save error report:** under Settings → Help you save with one click what happened last, without names. Nothing is sent.
- **Storyteller without a second model:** if your crew thinks on your PC, its AI now runs the storyteller too. Characters offer you single missions. The AI invents the reason, the steps and the outcome itself. It can choose from the places, enemies, stations and news in your running save, and Wingvox checks that the mission can be flown.
- **Missions with a destination:** each of these missions is made of steps with a fixed place and only starts after your “Accept”.
- **Storyteller stays off:** if you switch off “Bring the storyteller”, it no longer comes back by itself after loading.
- **Small stories:** missions build on each other, with the same character and the same enemies. The AI decides which mission comes, how it goes on and when it ends. A story has five missions at most.
- **Promised help arrives:** if you ask a character for fighters and they agree, Wingvox sends two real ships. If it is not possible right now, they say so.
- **Always a mission:** when one is done, the next may come right away. Before, there was a 10-minute pause. After a no or an abort you get about a minute of peace. This applies to all AIs.
- **More variety:** fights, errands and scouting alternate more often. Larger AIs get a hint about which kind came last.
- **Questions stay questions:** with the AI on your PC, "How is the …?" or an objection no longer triggers an order. If you object, the companion checks in the game what the ship is really doing.
- **The right ship:** ships with an addition in brackets in their name are recognised. If the companion does not know a ship, they say so instead of talking about another one.
- **Places from the map:** the companion answers "Which system is … in?" from the map of your save. Stations can now be guarded, and if one can't be found, nothing is changed.
- **Simpler settings:** under AI you only see two cards, “Crew” and “Storyteller”. They show what each one thinks with, and “Change” lets you pick something else. Rarely used things are folded away.
- **To be honest:** the stories are simpler than with a large model, and a new one begins after restarting Wingvox. Tested in a simulated game, not yet in the real one (as of 1 January 2027).

## Neu in v1.5.30

**Deutsch**

- **Ein großes Modell für alles:** Denkt auch der Storyteller auf deinem PC, benutzt deine Crew ab 24 GB Grafikspeicher dasselbe Modell. Ein zweites läuft dann nicht mehr. Für Karten mit 24 GB gibt es dafür neu Gemma 4 12B (Download etwa 7 GB), ab etwa 32 GB das große Nemotron (etwa 19 GB). Auf kleineren Karten behält die Crew ihr kleines Modell. Hast du auf einer 24-GB-Karte schon das große, lädst du das neue unter „KI“ beim Storyteller.
- **Bitte Figuren um Arbeit:** Fragst du eine Figur selbst nach einem Auftrag, darf sie dir sofort einen anbieten. Bisher galt auch dann die Pause zwischen zwei Aufträgen.
- **Kampfschiffe graben nicht mehr:** Sollen alle Geld verdienen, bekommen nur Händler und Miner den Befehl.
- **Aufträge des Storytellers starten zuverlässiger:** Wingvox prüft Orte, Schiffe und Aufbau eines Auftrags, bevor die Figur dich fragt. Bisher konntest du „Annehmen“ wählen und das Spiel lehnte den Auftrag danach ab.
- **Kein Auftrag mehr ohne dein Ja:** In manchen Fällen konnte ein Auftrag die Frage umgehen. Dein Ja gilt jetzt nur für den Auftrag, nach dem du gefragt wurdest.
- **Keine Aufträge, die sofort vorbei sind:** Spielt ein Auftrag nur dort, wo du gerade bist, und ohne Gegner, muss der Storyteller ihn ändern.
- **Storyteller lernt aus Absagen:** Lehnt das Spiel eine ganze Szene ab, erfährt er jetzt den Grund und kann sie verbessern, statt dasselbe noch einmal zu schicken.
- **Figuren bleiben an ihrem Ort:** Die Flugleitung einer Station meldet sich nicht mehr im Namen einer anderen.
- **Keine leeren Versprechen der kleinen KI:** Läuft auf deinem PC nur die KI deiner Crew und kein großes Modell für den Storyteller, können Figuren keine Schiffe schicken. Bittest du um Jäger, sollen sie das jetzt ehrlich sagen.
- **Keine Notizen des Storytellers im Funk:** Seine internen Stichworte liest dir keine Figur mehr vor.
- **Keine wörtlichen Wiederholungen:** Denselben Text schickt dir der Storyteller nicht kurz nacheinander noch einmal.

**Bekannte Fehler und offene Punkte**

- **Bekannt, Autoroute:** Die Änderungen sind in einem nachgestellten Spiel getestet, im echten Spiel noch nicht (Stand 1.1.2027). Ob die Autoroute bei jedem Auftrag des Storytellers ein Ziel findet, ist dort noch nicht bestätigt.
- **Bekannt, Storyteller:** Er kann weiter Aufträge anbieten, die das Spiel ablehnt, oder Dinge erzählen, die nicht zum Spiel passen. Wie gut er ist, hängt stark vom Modell ab.
- **Bekannt, ohne großes Modell:** Es gibt keine eigenen Aufträge des Storytellers, Figuren antworten dann nur.
- **Bekannt, Storyteller auf dem eigenen PC:** Er ist auf echten Grafikkarten noch nicht getestet. Das gilt auch für das eine Modell für Crew und Storyteller. Auf Karten unter 24 GB läuft das große neben dem kleinen Modell deiner Crew und braucht viel Speicher.
- **Bekannt, Befehle:** Sehr locker formulierte Befehle und zwei Befehle in einem Satz versteht die KI auf dem eigenen PC manchmal falsch.
- **Bekannt, Abdocken:** In einer Testrunde ließ sich das Abdocken einmal erst nach neuem Laden starten. Ob das an Wingvox lag, ist nicht geklärt.

**English**

- **One large model for everything:** if the storyteller also thinks on your PC, your crew uses the same model from 24 GB of graphics memory. A second one no longer runs then. Cards with 24 GB now get Gemma 4 12B for this (download about 7 GB), from about 32 GB it is the large Nemotron (about 19 GB). On smaller cards the crew keeps its small model. If you already have the large one on a 24 GB card, download the new one under “AI” at the storyteller.
- **Ask characters for work:** if you ask a character for a job yourself, they may offer you one right away. Until now the pause between two missions applied even then.
- **Warships no longer mine:** if everyone is to earn money, only traders and miners get the order.
- **Storyteller missions start more reliably:** Wingvox checks the places, ships and structure of a mission before the character asks you. Until now you could choose “Accept” and the game would then reject the mission.
- **No mission without your yes:** in some cases a mission could bypass the question. Your yes now only counts for the mission you were asked about.
- **No missions that are over at once:** if a mission only takes place where you already are, and without enemies, the storyteller has to change it.
- **The storyteller learns from rejections:** if the game rejects a whole scene, it now gets the reason and can correct it instead of sending the same again.
- **Characters stay in their place:** the traffic control of one station no longer speaks in the name of another.
- **No empty promises from the small AI:** if only your crew's AI runs on your PC and no large model for the storyteller, characters cannot send ships. If you ask for fighters, they should now say so honestly.
- **No storyteller notes on the radio:** characters no longer read its internal keywords to you.
- **No word-for-word repeats:** the storyteller does not send you the same text again shortly afterwards.

**Known bugs and open points**

- **Known, auto route:** The changes were tested in a simulated game, not yet in the real one (as of 1 January 2027). Whether the auto route finds a destination for every storyteller mission is not confirmed there yet.
- **Known, storyteller:** It can still offer missions that the game rejects, or tell things that do not fit the game. How good it is depends heavily on the model.
- **Known, without a large model:** There are no missions by the storyteller, characters then only answer.
- **Known, storyteller on your own PC:** It has not been tested on real graphics cards yet. The same goes for the one model for crew and storyteller. On cards below 24 GB the large one runs next to your crew's small model and needs a lot of memory.
- **Known, orders:** The AI on your own PC sometimes misunderstands very loosely worded orders and two orders in one sentence.
- **Known, undocking:** In one test session, undocking only worked after reloading. Whether Wingvox caused it is unclear.

## Neu in v1.5.29

**Deutsch**

- **Läuft wieder mit Spiel 1.1.3:** Die KI-Erweiterung liegt seit diesem Update an einer anderen Stelle im Spielordner, bisherige Versionen von Wingvox finden sie dort nicht. Node.js, das die Erweiterung sonst braucht, musst du nicht installieren: Fehlt es, übernimmt Wingvox die Verbindung selbst.
- **Crew kommt und geht von selbst:** Lädst du im Spiel jemanden ein, fliegt er nach wenigen Sekunden mit. Entlassene gehen sofort.
- **Begleiter fragen nach, statt zu raten:** Ist ein Satz unklar, fragt die KI auf dem eigenen PC kurz nach und merkt sich deine Antwort.
- **Antworten aus den Spieldaten:** Gewinn je Schiff, Schiffe im Bau und die nächste Station für Raketen, soweit das Spiel die Daten liefert.
- **Dauerbefehl bei Angriff:** „Wenn ihr angegriffen werdet, immer fliehen“ gilt, bis du es änderst oder Wingvox neu startest.
- **Storyteller hält Versprechen:** Versprochene Ziele trägt Wingvox auf dem Bildschirm ein. Kündigt eine Figur Schiffe an, müssen sie auch kommen, sonst entfällt die Ankündigung.
- **Aufträge des Storytellers nur mit deinem Ja:** Die Figur, von der ein Auftrag kommt, bietet ihn dir erst an. Er beginnt, wenn du „Annehmen“ wählst.
- **Aufträge mit Ziel:** Jeder Schritt eines neuen Storyteller-Auftrags bekommt einen Ort für die Autoroute. Hängt ein Auftrag an einem Schritt ohne Ort, schließt Wingvox den Schritt nach etwa zwei Minuten ab.
- **Weniger Funk ohne Inhalt:** Figuren schreiben nicht mehr mehrmals hintereinander dasselbe, und Begleiter auf dem eigenen PC melden nicht mehr jede einzelne Fracht.
- **Händler und Miner fliehen früher:** Meldet das Spiel bewaffnete Feinde, schickt die KI auf dem eigenen PC unbewaffnete Schiffe sofort in Sicherheit und sagt dir, wer dort ist.
- **Nach dem Laden wieder verbunden:** Lädst du einen Spielstand, verbinden sich alle Begleiter von selbst neu.
- **Storyteller auf dem eigenen PC, ohne Schlüssel:** Auf der Seite „KI“ als eigene Auswahl für sehr große Grafikkarten. Der Download ist etwa 19 GB groß. Auf einer echten Grafikkarte noch nicht getestet.
- **Download von Ollama bricht nicht mehr nach 20 Minuten ab:** Reißt die Verbindung, geht es an derselben Stelle weiter.
- **Freie Sätze besser verstanden:** Das betrifft die KI auf dem eigenen PC, vor allem Befehle an alle Schiffe und Befehle ohne genaue Worte.
- **Neues kleines KI-Modell für Karten ab 8 GB:** Für Grafikkarten mit 8 bis unter 16 GB und für PCs ohne passende Karte lädt Wingvox jetzt Nemotron 3.5 Bolt klein statt Qwen3 4B. In unseren Tests war es schneller, brauchte weniger Speicher und verstand frei gesprochene Befehle etwa gleich gut.
- **Befehle werden mit festen Sätzen bestätigt:** Das gilt für das neue kleine Modell, damit es dabei nichts verwechselt. Fragen und Plaudern beantwortet weiter die KI.
- **Du nutzt schon Qwen3 4B?** Es bleibt eingestellt. Willst du wechseln, lade das neue Modell auf der Seite „KI“.

Getestet ohne Grafikkarte und ohne Spiel (Stand 1.1.2027). Der Download ist etwa 3,4 GB groß. Das Modell stammt von NVIDIA (Lizenz OpenMDW-1.1) und kommt in der verkleinerten Fassung von mradermacher über Hugging Face.

**English**

- **Works with game 1.1.3 again:** since that update the AI extension sits in a different place in the game folder, where earlier versions of Wingvox do not find it. You do not need to install Node.js, which the extension otherwise requires: if it is missing, Wingvox makes the connection itself.
- **Crew joins and leaves by itself:** invite someone in the game and they fly along after a few seconds. Dismissed companions leave at once.
- **Companions ask instead of guessing:** if a sentence is unclear, the AI on your own PC asks briefly and remembers your answer.
- **Answers from the game data:** profit per ship, ships being built and the nearest station for missiles, as far as the game provides the data.
- **Standing order under attack:** “If you are attacked, always flee” holds until you change it or restart Wingvox.
- **The storyteller keeps promises:** Wingvox marks promised destinations on the screen. If a character announces ships, they have to come, otherwise the announcement is dropped.
- **Storyteller missions only with your yes:** the character a mission comes from offers it to you first. It begins when you choose “Accept”.
- **Missions with a destination:** every step of a new storyteller mission gets a place for the auto route. If a mission is stuck on a step without a place, Wingvox completes that step after about two minutes.
- **Less empty radio:** characters no longer write the same thing several times in a row, and companions on your own PC no longer report every single cargo run.
- **Traders and miners flee earlier:** when the game reports armed enemies, the AI on your own PC sends unarmed ships to safety at once and tells you who is there.
- **Connected again after loading:** when you load a savegame, all companions reconnect by themselves.
- **Storyteller on your own PC, without a key:** a separate choice on the “AI” page for very large graphics cards. The download is about 19 GB. Not yet tested on a real graphics card.
- **The Ollama download no longer stops after 20 minutes:** if the connection drops, it continues where it left off.
- **Free speech understood better:** this concerns the AI on your own PC, above all orders to all ships and loosely worded orders.
- **New small AI model for cards from 8 GB:** for graphics cards with 8 to under 16 GB and PCs without a suitable card, Wingvox now downloads Nemotron 3.5 Bolt small instead of Qwen3 4B. In our tests it was faster, needed less memory and understood freely spoken orders about equally well.
- **Orders are confirmed with fixed sentences:** this applies to the new small model, so that it does not mix anything up. Questions and small talk are still answered by the AI.
- **Already using Qwen3 4B?** It stays selected. If you want to switch, download the new model on the “AI” page.

Tested without a graphics card and without the game (as of 1 January 2027). The download is about 3.4 GB. The model comes from NVIDIA (OpenMDW-1.1 licence) and is loaded in the reduced version by mradermacher from Hugging Face.

## Neu in v1.5.28

**Deutsch**

- **Statusbericht ist vollständig:** Fragst du die lokale KI, was deine Schiffe machen, nennt sie bei bis zu vier Schiffen jedes davon.
- **Klare Antworten statt Ausreden:** Restzeit von Aufträgen, dein Laderaum, das Aufrüsten und die Einnahmen deiner Händler beantwortet Wingvox bei lokaler KI jetzt direkt aus den Spieldaten. Zeigt das Spiel etwas nicht, sagt der Begleiter das und wo du es findest.
- **Weniger Missverständnisse:** „Und was macht der andere Händler?“, „Was gibt es hier an Jobs?“ oder „Ihr zwei Händler, macht mal Pause“ sollen richtig ankommen. Beim Plaudern geht die lokale KI besser auf dich ein.

Geprüft mit Funksprüchen aus früheren Spielrunden und dem Modell Nemotron, noch nicht im Spiel selbst.

**English**

- **Complete status report:** ask the local AI what your ships are doing and, with up to four ships, it mentions every one of them.
- **Clear answers instead of excuses:** with local AI, Wingvox now answers the time left for missions, your hold, refitting and your traders' income directly from the game data. If the game does not show something, the companion says so and tells you where to find it.
- **Fewer misunderstandings:** “And what is the other trader doing?”, “Any jobs around here?” or “You two traders, take a break” should now be understood. In small talk the local AI responds to you better.

Checked with radio messages from earlier play sessions and the Nemotron model, not yet in the game itself.

## Neu in v1.5.27

**Deutsch**

- **Aufträge werden auch geflogen:** Nimmt ein Schiff deiner Crew mit lokaler KI einen Auftrag an, soll es jetzt selbst losfliegen, Abschnitt für Abschnitt. Lehnt das Spiel das ab, nennt dir der Begleiter den Grund. Bei Kämpfen musst du womöglich selbst in der Nähe sein.
- **Nach dem Kampf geht es weiter:** Schiffe, die Wingvox dir zu Hilfe schickt, sollen danach zu ihrer Arbeit zurückkehren. Schwer beschädigte lässt es an einer Station reparieren, soweit dein Ausgaberahmen im Spiel das zulässt, und schickt sie dann zurück.
- **Das Gespräch bleibt beim selben Begleiter:** Hast du einen mit Namen angesprochen, gehen deine nächsten Sätze ohne Namen weiter an ihn. Nach 45 Sekunden Pause entscheidet wieder das Spiel. Das gilt nur zwischen Begleitern mit lokaler KI.

Alles drei ist im Spiel noch nicht bestätigt (Stand 31.12.2026). Die Abläufe stammen aus [Squadron](https://github.com/iladin/galaxy-unwritten-squadron) von iladin (MIT-Lizenz).

**English**

- **Missions are actually flown:** when a ship of your crew with local AI accepts a mission, it should now set off by itself, step by step. If the game refuses, the companion tells you why. For fights you may have to be nearby yourself.
- **Back to work after a fight:** ships that Wingvox sends to help you should return to their work afterwards. Badly damaged ones are repaired at a station, as far as your spending limit in the game allows, and are then sent back.
- **The conversation stays with the same companion:** once you have addressed one by name, your next sentences without a name go to them too. After a pause of 45 seconds the game decides again. This only applies between companions with local AI.

None of the three is confirmed in the game yet (as of 31 December 2026). The procedures come from [Squadron](https://github.com/iladin/galaxy-unwritten-squadron) by iladin (MIT licence).

## Neu in v1.5.26

**Deutsch**

- **Spiel direkt starten:** Läuft das Spiel noch nicht, startet der Knopf „Spiel starten“ auf der Brücke es über Steam.
- **KI auf dem PC mit einem Klick:** Passt sie auf deine Grafikkarte, lädt Wingvox sie beim ersten Start sofort und sagt vorher, wie groß der Download ist.
- **Die Seite „KI“ ist viel kürzer:** Ist deine KI eingerichtet, steht dort nur noch, was gerade läuft. Andere KIs und die Reserve klappst du bei Bedarf auf.
- **Weniger Text, klarere Reihenfolge:** In den Einstellungen steht das Wichtige oben. „Token sparen“ erscheint nur noch, wenn es etwas bewirkt.

**English**

- **Start the game directly:** if the game is not running yet, the “Start game” button on the bridge starts it through Steam.
- **AI on your PC with one click:** if it fits your graphics card, Wingvox downloads it right away on first start and tells you the size of the download beforehand.
- **The “AI” page is much shorter:** once your AI is set up, it only shows what is in use. Other AIs and the backup open when you need them.
- **Less text, clearer order:** in the settings the important things come first. “Save tokens” only appears when it has an effect.

## Neu in v1.5.25

**Deutsch**

- **Lokale KI braucht weniger Speicher:** Sie belegt weniger Grafikspeicher zum Rechnen. Ihr Zwischenspeicher im Arbeitsspeicher ist jetzt auf 1 GB begrenzt, vorher waren bis zu 8 GB möglich. Bei Nemotron kann Windows außerdem einen Teil des Modells aus dem Arbeitsspeicher nehmen, wenn dieser knapp wird: Fest belegt waren auf unserem Testrechner ohne Grafikkarte etwa 2 statt 6 GB.

**English**

- **Local AI needs less memory:** it uses less graphics memory for its calculations. Its cache in main memory is now limited to 1 GB, before it could grow to 8 GB. With Nemotron, Windows can also drop part of the model from main memory when it runs low: on our test PC without a graphics card, about 2 instead of 6 GB were firmly in use.

## Neu in v1.5.24

**Deutsch**

- **Weniger Arbeitsspeicher beim Spielen:** Ist das Fenster von Wingvox minimiert, im Infobereich oder ganz vom Spiel verdeckt, gibt es nach etwa 20 Sekunden den meisten Speicher frei. Holst du es wieder hervor, ist es nach etwa einer Sekunde da. Auf unserem Testrechner sank der Verbrauch ohne verbundene Crew von etwa 75 auf 14 MB. Die lokale KI zählt dabei nicht mit.
- **Code aufgeräumt:** Am Verhalten deiner Crew ändert sich dadurch nichts.

**English**

- **Less memory while playing:** when the Wingvox window is minimized, in the notification area or fully covered by the game, it frees most of its memory after about 20 seconds. When you bring it back, it is there again after about a second. On our test PC, usage without a connected crew dropped from about 75 to 14 MB. The local AI is not included.
- **Code cleaned up:** this does not change how your crew behaves.

## Neu in v1.5.23

**Deutsch**

- **Weniger Aufträge vom Storyteller:** Er soll immer nur einen Auftrag zugleich geben und danach mindestens 10 Minuten bis zum nächsten warten. Im Spiel noch nicht bestätigt (Stand 30.12.2026).
- **Wo kann ich reparieren?** Deine Crew mit lokaler KI nennt jetzt Außenposten und Werften in der Nähe, soweit das Spiel sie zeigt.
- **„Gib mir Geleitschutz“:** Der Befehl soll jetzt auch ankommen, wenn die Spracherkennung „gibt mir Gleitschutz“ versteht.
- **Entlassene Begleiter:** Wen du entlassen hast, während Wingvox nicht verbunden war, der verschwindet jetzt beim nächsten Verbinden aus der Crew, sofern ein anderer aus deiner Crew im Spielstand ist.

**English**

- **Dismissed companions:** anyone you dismissed while Wingvox was not connected now disappears from the crew the next time you connect, provided another member of your crew is in the savegame.
- **Fewer missions from the storyteller:** it should give only one mission at a time and then wait at least 10 minutes before the next. Not yet confirmed in the game (as of 30 December 2026).
- **Where can I repair?** With local AI your crew now names outposts and shipyards nearby, as far as the game shows them.
- **“Give me an escort”:** the German order should now also work when speech recognition mishears it.

## Neu in v1.5.22

**Deutsch**

- **Keine zu festen Versprechen mehr:** Aussagen wie „kein Limit“ oder „nie“ sind gestrichen oder nennen jetzt die Ausnahmen. Für Dienste im Internet gelten immer die Limits des Anbieters.
- **Hinweis: KI kann sich irren:** Er steht jetzt in den Einstellungen und in der Anleitung.
- **Keine Protokolldateien mehr:** Wingvox schreibt nicht mehr mit, was passiert. Alte Protokolle und Mitschnitte aus Testversionen löscht das Update beim ersten Start. Fehler beschreibst du am besten im Discord.
- **Storyteller und Internet:** Wingvox sagt jetzt klar, dass Gespräche mit den Figuren an den gewählten Dienst im Internet gehen, auch wenn deine Crew auf deinem PC läuft.

**English**

- **No more overly firm promises:** statements such as “no limit” or “never” are gone or now name the exceptions. Services on the internet always have the limits of the provider.
- **Note: AI can be wrong:** it is now shown in the settings and in the manual.
- **No more log files:** Wingvox no longer writes down what happens. The update deletes old logs and recordings from test versions at the first start. Errors are best described on Discord.
- **Storyteller and internet:** Wingvox now says clearly that conversations with the characters go to the service you chose on the internet, even if your crew runs on your PC.

## Neu in v1.5.21

**Deutsch**

- **Ehrlichere Texte:** Einige Angaben in Programm und Anleitung waren falsch oder widersprüchlich, zum Beispiel zu Grafikkarten, zum Token-Sparen und zum Blick auf den Bildschirm. Sie sind berichtigt.
- **Cerebras ist nicht dauerhaft kostenlos:** Es gibt nur ein Testguthaben für 30 Tage. Darum steht der Dienst nicht mehr unter „Kostenlos“ und springt nicht mehr von selbst als Reserve ein, damit kein gekauftes Guthaben verbraucht wird.
- **Keine Empfehlung:** Meldungen raten nicht mehr zu einem bestimmten KI-Dienst.

**English**

- **More honest texts:** some statements in the program and the manual were wrong or contradictory, for example about graphics cards, saving tokens and looking at the screen. They are corrected.
- **Cerebras is not permanently free:** there is only a trial credit for 30 days. The service is therefore no longer listed under “Free” and no longer steps in as a backup by itself, so that no purchased credit is used up.
- **No recommendation:** messages no longer steer you to a particular AI service.

## Neu in v1.5.20

**Deutsch**

- **Aufträge mit Wegpunkt:** Schreibt der Storyteller einen Auftrag nur als Text, ergänzt Wingvox das Ziel, damit das Spiel Wegpunkt und Autopilot anbieten kann. Untersuchungen sollen enden, wenn du am Ziel warst. Im Spiel noch nicht bestätigt (Stand 30.12.2026).
- **Weniger doppelte Aufträge:** Was du an einer Station angenommen oder abgebrochen hast, soll der Storyteller nicht noch einmal nachstellen.
- **Entlassene Begleiter:** Entlässt du einen Begleiter im Spiel, nimmt Wingvox ihn aus der Crew und versucht nicht mehr, ihn zu verbinden.
- **Geleitschutz und Angriff:** Mit lokaler KI beschützen dich die Schiffe bei „Gib mir Geleitschutz“, statt nur mitzufliegen. „Angriff“ allein führt nicht mehr zu falschen Befehlen.

**English**

- **Missions with a waypoint:** if the storyteller writes a mission as text only, Wingvox adds the destination so that the game can offer a waypoint and the autopilot. Investigations should end once you have been there. Not yet confirmed in the game (as of 30 December 2026).
- **Fewer duplicate missions:** the storyteller should no longer recreate what you accepted at a station or gave up.
- **Dismissed companions:** if you dismiss a companion in the game, Wingvox takes them out of the crew and no longer tries to connect them.
- **Escort and attack:** with local AI, ships now protect you when you ask for an escort instead of only flying along. “Attack” alone no longer leads to wrong orders.

## Neu in v1.5.19

**Deutsch**

- **Mit ChatGPT-Abo spielen:** Hast du ChatGPT Plus oder Pro, kannst du dich unter KI mit „Weiter mit ChatGPT“ anmelden, für die Crew oder nur für den Storyteller. Einen Schlüssel brauchst du nicht. Mit dem kostenlosen Konto geht es nicht.
- **Vorher wissen, was passiert:** Vor der Anmeldung steht, dass jede Anfrage auf dein Abo-Limit zählt, dass die Crew auch von selbst fragt und welche Daten an OpenAI gehen. Erst wenn du zustimmst, geht es weiter.
- **Jederzeit abmelden:** Unter KI löschst du den Zugang mit einem Klick.

**English**

- **Play with your ChatGPT plan:** if you have ChatGPT Plus or Pro, you can sign in under AI with “Continue with ChatGPT”, for the crew or only for the storyteller. You need no key. It does not work with the free account.
- **Know what happens first:** before you sign in, Wingvox tells you that every request counts towards your plan limit, that the crew also asks by itself, and which data goes to OpenAI. It only continues once you agree.
- **Sign out at any time:** under AI you delete the access with one click.

## Neu in v1.5.18

**Deutsch**

- **Code aufgeräumt:** Für dich ändert sich nichts.

**English**

- **Code cleaned up:** nothing changes for you.

## Neu in v1.5.17

**Deutsch**

- **Manche Online-Dienste musst du neu einrichten:** Dienste, deren Bedingungen private Nutzung im Spiel nicht oder nicht klar erlauben, sind jetzt ganz aus Wingvox entfernt, auch wenn du sie schon benutzt hast. Der gespeicherte Zugang wird beim Update gelöscht, und Wingvox zeigt dir einen Hinweis. Wähle dann unter KI einen anderen Weg.
- **Deinen bisherigen Dienst weiter nutzen:** Das geht nur noch auf eigenes Risiko. Trage ihn unter Einstellungen bei „Eigene KI einbinden“ mit Adresse, Modell und Schlüssel selbst ein und prüfe vorher, was der Anbieter erlaubt.
- **Alles andere bleibt:** Nutzt du einen Dienst, der weiter zur Auswahl steht, oder die KI auf deinem PC, ändert sich nichts.

**English**

- **Some online services have to be set up again:** services whose terms do not, or not clearly, allow private use in a game are now completely removed from Wingvox, even if you already used them. The saved access is deleted with the update and Wingvox shows you a note. Then choose another way under AI.
- **Keep using your previous service:** this is only possible at your own risk. Enter it yourself under Settings with “Add your own AI” with address, model and key, and check first what the provider allows.
- **Everything else stays:** if you use a service that is still listed, or the AI on your PC, nothing changes.

## Was Wingvox ist und was es tut

- Verbindet sich mit dem eingebauten MCP-Server des Spiels auf deinem PC (kein offener Port, keine Cloud dazwischen).
- Nimmt den von dir gewählten KI-Anbieter mit **deinem eigenen API-Schlüssel** als Gehirn.
- Liest das Handbuch aus deinem installierten Spiel, speichert es nur auf deinem PC und schlägt bei Bedarf darin nach. Spielinhalte liegen Wingvox nicht bei.
- Hört mit `wait(continuous=true)` zu, statt dauernd neue Anfragen zu schicken.
- Hat `look` (Bildschirm ansehen) standardmäßig **an**, damit die Crew dir Stellen zeigen kann. Abschalten: **Einstellungen → „Crew darf auf den Bildschirm schauen“**.
- Kann eine lokale KI mit eigener Ollama-Instanz einrichten (kein Konto, kein Schlüssel; braucht einen passenden PC). Ollama und die Modelle liegen im Unterordner `KI` neben der Wingvox.exe. In einem OneDrive-Ordner oder ohne Schreibrecht bleiben sie im Windows-Benutzerordner.
- Speichert alle Einstellungen und deinen Schlüssel nur lokal in `config.json` neben der Programmdatei.

## Verbindungen – wohin gehen Daten?

Wingvox verbindet sich nur mit diesen Stellen:

1. **Dem Spiel auf deinem eigenen PC** – über den lokalen MCP-Server im Spielordner (stdio, also nur ein lokaler Kindprozess, kein Netzwerk).
2. **Dem von dir gewählten KI-Anbieter** – direkt an dessen offizielle Adresse, mit deinem eigenen Konto (Schlüssel oder Anmeldung). Trägst du selbst eine KI ein, an die Adresse, die du angibst. Er bekommt deine Funksprüche, Spieldaten und, wenn die Crew hinschaut, Inhalte des Spielbildschirms. Im Lokal-Modus geht das stattdessen nur an deine eigene Ollama-Instanz auf `127.0.0.1`. Macht ein Dienst Pause, kann ein anderer von dir eingerichteter einspringen.
3. **GitHub** – beim Start für die Suche nach neuen Versionen, außerdem für Updates und den Download von Ollama.
4. **Hugging Face** – nur wenn du ein lokales Modell herunterlädst.

Es gibt **keine Telemetrie und kein Tracking**, und der Autor bekommt keine Daten. Dein Schlüssel liegt auf deinem PC und geht nur an den Dienst, zu dem er gehört.

Ausführlich: [Datenschutzhinweis](internal/webui/seite/DATENSCHUTZ.txt) · [Privacy notice](internal/webui/seite/DATENSCHUTZ-EN.txt)

## Download und Bauen

- **Download:** Die fertige `Wingvox.exe` liegt bei den GitHub-Releases dieses Projekts (einfach herunterladen und per Doppelklick starten, keine Installation nötig).
- **Selbst bauen:** Der vollständige Quellcode liegt bei. Wie du daraus `Wingvox.exe` baust, steht Schritt für Schritt in [BUILD.md](BUILD.md).
- **Bedienung:** Die Anleitung steht in [ANLEITUNG.md](ANLEITUNG.md).

## Windows-Warnungen (SmartScreen und Defender)

Wingvox ist ein kostenloses, unsigniertes Hobby-Projekt. Die Release-EXE enthält saubere Windows-Versionsinformationen und wird in der Release-Prüfsumme (`pruefsumme.txt` bzw. `.sha256` beim Release) veröffentlicht; vergleiche die SHA-256 nach dem Download. Windows SmartScreen kann bei unsignierten Programmen trotzdem eine Warnung anzeigen – diese verschwindet ohne gültige Codesignatur nicht garantiert. Schalte Defender oder andere Sicherheitsfunktionen niemals ab und trage keine Ausnahmen ein. Falls Defender einen Fehlalarm meldet, melde ihn bitte bei Microsoft; die Prüfsumme und der vollständige Quellcode helfen beim Nachprüfen.

## Fehler melden

Wingvox schreibt von selbst keine Protokolldateien. Klappt etwas nicht, klicke unter Einstellungen → Hilfe auf „Fehlerbericht speichern“, lies die Datei durch und häng sie an. Beschreibe den Fehler im Discord oder unter [Issues](https://github.com/elron1708/wingvox/issues): Was hast du gemacht, was ist passiert, was stand auf dem Bildschirm? Bei einem Startfehler zeigt Wingvox ein Fenster mit der Ursache, ein Bild davon hilft. Nur Testversionen schreiben ein Protokoll, das steht dann im Fenster.

## Verantwortung und Rechtliches

1. Dieses Programm ist ein inoffizielles, kostenloses Hobby-Projekt. Es steht in keiner Verbindung zum Entwickler von Galaxy Unwritten oder zu den genannten KI-Anbietern und wird von diesen weder unterstützt noch empfohlen.
2. Du nutzt das Programm auf eigene Verantwortung und verwendest ausschließlich deinen eigenen API-Schlüssel und dein eigenes Konto beim jeweiligen Anbieter.
3. Es gelten die Nutzungsbedingungen des Spiels und des von dir gewählten KI-Anbieters. Bitte lies sie vor der Nutzung und halte sie ein.
4. Alle Kosten und jeder Verbrauch von Guthaben oder Anfragen entstehen auf deinem eigenen Konto und gehen zu deinen Lasten. Der Autor erhält davon nichts und erstattet nichts.
5. Das Programm wird ohne jede Gewährleistung bereitgestellt (siehe GNU-GPLv3-Lizenz). Der Autor haftet nur für Vorsatz und darüber hinaus nur, wo das Gesetz es zwingend vorschreibt. Für dein Handeln mit dem Programm und deinem KI-Konto bist du selbst verantwortlich. Den Vertrag mit dem KI-Anbieter schließt du, nicht der Autor.
6. Nutzt du einen KI-Dienst im Internet, gehen Gespräche, Spieldaten und, wenn die Crew hinschaut, Bildschirminhalte an diesen Dienst. Viele Dienste sind erst ab 18 Jahren erlaubt.
7. KI kann sich irren: Antworten, Tipps und Befehle der Crew können falsch sein. Prüfe selbst, worauf es dir ankommt, zum Beispiel bevor du im Spiel viel Geld ausgibst.
8. Alle genannten Produkt-, Firmen- und Markennamen gehören ihren jeweiligen Inhabern und dienen nur der Beschreibung.

## Lizenz

Wingvox ist freie/Open-Source-Software unter der **GNU General Public License Version 3 (GPLv3)** (Copyright (c) 2026 Elronidas). Der vollständige Lizenztext liegt in [LICENSE](LICENSE).

> **Hinweis:** Wer Wingvox verändert und weitergibt, muss den Quellcode offen und unter der GNU GPLv3 lassen.

Lizenzen der verwendeten Fremdkomponenten und Modelle stehen in [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md).

---

## English (short overview)

Wingvox is a free, unofficial hobby companion for **Galaxy Unwritten** on Windows. It connects to the game's built-in local MCP server and to the AI provider you choose with **your own API key**, or runs locally with Ollama. If your crew runs locally, its AI also runs the storyteller. If you give the storyteller a service on the internet instead, conversations with the characters go there, even with local AI for the crew. The crew may look at the game screen by default; you can switch this off under Settings, “Crew may look at the screen”. There is no telemetry and the author receives no data. An AI service on the internet receives your conversations, game data and screen contents when the crew looks ([privacy notice](internal/webui/seite/DATENSCHUTZ-EN.txt)). You use Wingvox at your own risk. AI can be wrong: answers, tips and orders of the crew may be incorrect. The author is liable only for intent and beyond that only where the law makes it mandatory; the contract with the AI provider is yours. Many services are only allowed from the age of 18; your key stays local in `config.json`. All product, company and brand names mentioned belong to their respective owners and are used for description only.

- **Interface language:** choose Deutsch or English under Settings; it switches immediately.
- **Updates:** Wingvox checks once at startup for a newer GitHub release. With automatic updates enabled (default), it downloads `Wingvox.exe` and `pruefsumme.txt`, verifies the SHA-256 checksum, swaps the running exe via `Wingvox.exe.alt` and restarts itself; failures roll back and are shown in plain text. The switch is in the settings. If disabled, a visible notice with a download button remains. Offline means no message and no delay.
- **Free limits:** for services with a daily limit the window shows how many requests you have used today.
- **Plain-language errors:** invalid key, rate limit, missing internet connection and empty balance are shown as clear messages with a concrete next step; the technical original text appears below in small type.
- **Tray:** while the crew is connected or “Connect crew automatically” is on, closing the window leaves Wingvox running in the notification area. The tray menu offers Open, Start, Stop and Quit.
- **Full English manual:** [ANLEITUNG-EN.md](ANLEITUNG-EN.md)
- **Reporting errors:** Wingvox writes no log files by itself. If something does not work, click “Save error report” under Settings → Help, read through the file and attach it. Describe the problem on Discord or under [Issues](https://github.com/elron1708/wingvox/issues). If Wingvox cannot start, a window shows the cause. Only test versions write a log, and their window says so.
- **SmartScreen / Defender:** this is a free unsigned hobby build. Clean Windows version info is embedded and the SHA-256 is published with each release, but SmartScreen may still warn without a code signature. Never disable Defender or add exclusions; report false positives to Microsoft.

Wingvox is licensed under the **GNU General Public License Version 3 (GPLv3)** (Copyright (c) 2026 Elronidas, see [LICENSE](LICENSE)).

### Why there is hardly any free online AI left

I searched for a long time and tried a lot of things, but honestly: there are hardly any ways left to use AI for free through online services – except locally on your own PC.

The providers where this was not clearly allowed have been removed from Wingvox for your protection and mine. You can still add them yourself under Settings → "Add your own AI" if you want to use them – but then at your own risk and at your own cost. And if you don't know how to do that: just ask your preferred AI – it can surely help you with the setup.

Alongside the game, the local AI needs a graphics card with at least 16 GB, in my experience. You can set it up from 8 GB, but the game may stutter then.

I'm honestly sorry about that. But Wingvox can still be used – locally, with a listed service or with one you add yourself.
