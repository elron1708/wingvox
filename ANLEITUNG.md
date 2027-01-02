# Wingvox – Anleitung

**KI-Begleiter für Galaxy Unwritten (inoffiziell)**

Wingvox hilft dir beim Spielen: Du kannst Fragen zum Spiel stellen, dir Stellen zeigen lassen und den Begleiter auf den Spielbildschirm schauen lassen (ab Werk an, abschaltbar). Mit der KI auf deinem PC bleiben die Gespräche mit Helfer und Begleitern dort, solange kein Dienst im Internet als Reserve einspringt (siehe Datenschutz). Nutzt du einen KI-Dienst im Internet, gehen Funksprüche, Spieldaten und, wenn die Crew hinschaut, Bilder vom Spielbildschirm an diesen Dienst (siehe Abschnitt 7). Bezahlte Dienste rechnen über dein eigenes Konto ab. Preise nennt Wingvox nicht, sie stehen auf der Webseite des Anbieters.

---

## 1. Start

1. Doppelklicke auf **`Wingvox.exe`**.
2. Es öffnet sich das Fenster **Wingvox**, ohne Installation. Alternativ richtet die **`Wingvox-Setup.exe`** Wingvox per Installationsprogramm ein.
3. Rechts steht immer genau ein Schritt mit einem großen Knopf. Ist er erledigt, geht es von selbst weiter.

> **Wichtig:** Wingvox ist ein inoffizielles Hobby-Projekt und hängt nicht mit dem Spiel-Entwickler oder den KI-Anbietern zusammen. Du nutzt deinen eigenen Schlüssel und dein eigenes Konto auf eigene Verantwortung. Alle genannten Produkt-, Firmen- und Markennamen gehören ihren jeweiligen Inhabern und dienen nur der Beschreibung.

> **Für wen ist Wingvox?** Für Spieler, die einen KI-Dienst selbst einrichten können. Welche KI du nimmst, entscheidest du. Wingvox sagt dir nur, ob deine Grafikkarte für die KI auf deinem PC reicht, und empfiehlt keinen bestimmten Dienst. In der Auswahl stehen nur Dienste, bei denen wir keine Regel gegen private Nutzung im Spiel gefunden haben (Stand Dezember 2026, ohne Gewähr). Alles andere kannst du auf eigene Gefahr selbst eintragen.

### Der geführte Start – Schritt für Schritt

1. **KI:** Du wählst zwischen **„KI auf diesem PC“** (kein Konto nötig, siehe Abschnitt 4) und **„Dienst im Internet“** (eigenes Konto nötig, mit den Limits des Anbieters). Wingvox empfiehlt dir passend zu deiner Grafikkarte einen der beiden Wege und sagt, warum. Ändern kannst du das jederzeit unter **KI**. Bei jedem Dienst stehen Limit und Regeln.
2. **Spiel:** Klicke auf **„Spiel starten“** oder starte Galaxy Unwritten wie gewohnt über Steam. Lade dann deinen Spielstand. Wingvox merkt das selbst.
3. **Begleiter:** Lade im Spiel unter **„AI companions“** einen oder mehrere Begleiter ein. Wingvox findet die Namen selbst.
4. **Losfliegen:** Klicke auf **„Losfliegen“** oder warte 45 Sekunden. Beim nächsten Mal verbindet sich Wingvox von selbst, sobald das Spiel läuft. Abschalten kannst du das unter **Einstellungen**.

### Danach

- **Crew trennen** oben rechts beendet die Verbindung, **Crew verbinden** startet sie wieder.
- **Etwas klappt nicht?** auf der Brücke prüft Spiel und KI und sagt dir, was fehlt.
- **Schriftgröße:** Oben rechts stellst du eine von drei Schriftgrößen ein. Wingvox ist für Tastatur, Vorleseprogramme und stärkere Kontraste ausgelegt.
- **Updates:** Wingvox aktualisiert sich ab Werk selbst. Abschalten kannst du es unter **Einstellungen** mit „Automatisch aktualisieren“. Dort gibt es zusätzlich den Knopf **„Nach Updates suchen“**.
- Andere KI-Dienste findest du unter **KI** in der Karte **„Crew“** mit **„Ändern“** und ganz unten bei **„Für Fortgeschrittene“**: Webseite öffnen, Schlüssel kopieren, auf **„Kopierten Schlüssel einfügen“** klicken.

> **Tipp:** Bei OpenRouter zeigt das Fenster, welches kostenlose Modell gerade aktiv ist und wie viele Anfragen du heute schon verbraucht hast.

---

## 2. Warum das spart (und wie es arbeitet)

Mit der KI auf deinem PC und mit dem Schalter **„Token sparen“** arbeitet Wingvox sparsam. Ohne den Schalter bekommt ein Dienst im Internet alles im Wortlaut, so wie das Spiel es schickt. Das verbraucht mehr.

- **Zuhören mit `continuous`:** Der Begleiter wartet mit `wait(continuous=true)` auf Ereignisse, statt ständig neue Anfragen zu schicken. Nur wenn das nicht geht, wird in größeren Abständen gewartet.
- **Mini-Kontext (KI auf dem PC oder „Token sparen“):** Der Begleiter bekommt einen kurzen, festen Auftrag und nur die nötigen Werkzeuge – keine riesigen Dauer-Prompts.
- **Eingebautes Nachschlagewerk:** Wingvox liest das Handbuch aus deinem installierten Spiel, speichert es nur auf deinem PC und schlägt bei Bedarf darin nach.
- **Spar-Tricks + Cache (KI auf dem PC oder „Token sparen“):** Knappe Antworten, wiederholter Text wird beim Anbieter automatisch günstiger abgerechnet (Prefix-Caching), und alte Gesprächsteile werden gekürzt.
- **Nur Änderungen senden (KI auf dem PC oder „Token sparen“):** Bei Statusmeldungen des Spiels schickt Wingvox nur das mit, was sich geändert hat (Delta-Ereignisse). Wie viel das spart, hängt von Spiel und Dienst ab. Am meisten spart der Schalter „Token sparen“, dafür meldet sich die Crew seltener. Auch die Werkzeug-Beschreibungen des Spiels werden gekürzt an die KI gegeben, ohne dass etwas Wichtiges fehlt.
- **`look` (Bildschirm ansehen) ist standardmäßig an:** So kann dir der Begleiter Stellen zeigen und Fragen zu deinem Bildschirm beantworten. Abschalten kannst du es unter **Einstellungen → „Crew darf auf den Bildschirm schauen“** – das spart Tokens und schützt deine Privatsphäre.

---

## 3. Du hast noch kein Konto? So holst du dir eins

> **Kostenlose Dienste sind stark eingeschränkt:** Je nach Dienst ist nach kurzer Spielzeit Schluss, bis das Limit neu startet. Wer länger spielen will, braucht Guthaben beim Dienst oder die KI auf dem eigenen PC.
>
> **Hinweis:** Die Anbieter können ihre kostenlosen Angebote und Limits jederzeit ändern. Es gelten immer die Bedingungen des Anbieters. Verwende nur offizielle Seiten und lege deinen Schlüssel nie weiter.

### OpenRouter (nur kostenlose Modelle, ab 18 Jahren)

1. Öffne **https://openrouter.ai** im Browser.
2. Klicke oben rechts auf **Sign in** und erstelle ein Konto (z. B. mit Google oder E-Mail).
3. Klicke oben rechts auf dein Profil und dann auf **Keys** (direct: https://openrouter.ai/keys).
4. Klicke auf **Create Key**, gib einen Namen ein (z. B. „Wingvox“) und erstelle den Schlüssel.
5. Kopiere den Schlüssel **sofort** (er wird nur einmal angezeigt) und füge ihn in Wingvox ein.
6. **Tagesgrenze:** Mit einem frischen Konto gibt es ca. **50 Anfragen pro Tag** über kostenlose Modelle. Mit Guthaben auf dem Konto ist die Grenze höher. Ab welchem Betrag, steht bei OpenRouter. Wingvox fragt dein echtes Limit selbst bei OpenRouter ab.
7. Beim Dienst **„OpenRouter (nur kostenlose Modelle)“** wählt Wingvox nur Modelle, die OpenRouter mit Preis 0 meldet. Was gilt und abgerechnet wird, bestimmt OpenRouter.
8. **Bezahlte Modelle:** Wähle den Dienst **„OpenRouter (bezahlte Modelle)“**. Derselbe Schlüssel gilt, abgerechnet wird über dein Guthaben bei OpenRouter.

### ChatGPT-Abo (nur Plus oder Pro)

1. Klicke in Wingvox unter **KI** bei **„Mit ChatGPT-Abo“** auf **„Weiter mit ChatGPT“**.
2. Lies die Hinweise und setze den Haken.
3. Melde dich im Browser bei OpenAI an und erlaube Wingvox, dein Abo zu nutzen. Fertig, einen Schlüssel brauchst du nicht.

> **Wichtig:** Jede Anfrage zählt auf das Limit deines Abos, auch wenn die Crew von selbst funkt. Hast du bei ChatGPT zusätzliches Guthaben, kann auch das verbraucht werden. Nutzung und ein eigenes Limit für Wingvox findest du in den ChatGPT-Einstellungen unter Nutzung. Abmelden kannst du dich jederzeit unter **KI**. Wingvox ist inoffiziell und wird von OpenAI nicht unterstützt.

### DeepSeek

1. Öffne **https://platform.deepseek.com** im Browser.
2. Erstelle ein Konto und melde dich an.
3. Lade unter **Top up** etwas Guthaben auf.
4. Gehe zu **API keys** (https://platform.deepseek.com/api_keys) und klicke auf **Create new API key**.
5. **Wichtig:** Der Schlüssel wird **nur einmal angezeigt**. Kopiere ihn sofort und lege ihn sicher ab (z. B. in einem Passwort-Manager). Danach kannst du ihn in Wingvox einfügen.
6. DeepSeek ist kostenpflichtig. Was es kostet, steht auf der Webseite des Anbieters. Die günstigeren Zeiten zeigt dir Wingvox beim Dienst DeepSeek an (Stand Dezember 2026, ohne Gewähr).

### Eigene KI einbinden

Eine Anleitung gibt es in Wingvox nur für Dienste, bei denen wir keine Regel gegen private Nutzung gefunden haben. Jeden anderen Dienst kannst du selbst eintragen, wenn er eine OpenAI-kompatible Schnittstelle hat:

1. Öffne **Einstellungen** und klicke auf **„Eigene KI einbinden“**.
2. Trage **Adresse**, **Modell** und **Schlüssel** ein. Alle drei stehen auf der Webseite deines Anbieters. Die Adresse beginnt mit `https://` und endet oft auf `/v1`.
3. Bestätige, dass du die Bedingungen deines Anbieters geprüft hast, und klicke auf **„Speichern und prüfen“**.

Das Modell muss Werkzeuge benutzen können („Tools“ oder „Function Calling“), sonst kann die Crew keine Befehle ausführen.

> **Wichtig:** Selbst eingetragene Dienste nutzt du auf eigenes Risiko. Wingvox prüft sie nicht. Kosten, Altersgrenze und Regeln bestimmt der Anbieter.

### LiteRouter (nur kostenlose Modelle)

1. Klicke in Wingvox unter **KI** in der Karte **„Storyteller“** auf **„Ändern“**, dann auf **„Dienste ansehen“**. Klicke bei LiteRouter auf **„Jetzt einrichten“**, dann auf **„Webseite öffnen“**.
2. Lege auf [literouter.com](https://literouter.com/) ein kostenloses Konto an und öffne dort **„API Keys“**. Erstelle einen Schlüssel und kopiere ihn.
3. Füge den Schlüssel in Wingvox ein. Fertig.

> **Wichtig:** Deine Texte können zum Trainieren von KI genutzt werden. Gib nichts Persönliches ein. Jeder Spieler braucht sein eigenes Konto. Zwischen zwei Anfragen liegen 7 Sekunden Pause, und bei langen Abenden vergisst die Geschichte ältere Einzelheiten schneller als bei anderen Diensten.

### Cloudflare Workers AI (kostenloses Tageskontingent)

1. Erstelle ein kostenloses Konto bei **Cloudflare** und lege unter Workers AI einen API-Token an.
2. In Wingvox trägst du beim Anbieter **Cloudflare Workers AI** im Schlüssel-Feld beides zusammen ein: `ACCOUNT_ID:API_TOKEN`.
3. Enthalten sind **10.000 Neurons pro Tag** kostenlos. Wie lange das reicht, hängt vom Modell ab. Auf welchem Server gerechnet wird, bestimmt Cloudflare.

---

## 4. Lokal-Modus (ohne Konto, ohne Schlüssel, ohne Cloud) – Anleitung für deine lokale KI

Beim Lokal-Modus laufen Helfer und Begleiter auf deinem eigenen PC – ohne Konto, ohne Schlüssel, ohne Cloud. Auch der **Storyteller** läuft damit: Figuren antworten dir und bieten dir einzelne Aufträge mit Orten und Gegnern aus deinem Spielstand an. Für lange Geschichten kannst du ihm ein größeres Modell geben, auf einem starken PC oder über einen Dienst im Internet. **Nimmst du einen Dienst, gehen deine Gespräche mit den Figuren und Spieldaten dorthin, auch wenn deine Crew lokal läuft.** Wingvox nutzt dafür eine **eigene Ollama-Instanz** auf `127.0.0.1:11435` – du musst nichts in einer anderen Ollama-App eintragen.

### So einfach geht's (1-Klick-Einrichtung)

1. Beende das Spiel. Klicke beim ersten Start auf der Brücke auf **„KI auf diesem PC“**. Passt sie auf deine Grafikkarte, beginnt der Download sofort.
2. Sonst öffne **KI** und klicke bei **„Auf deinem eigenen PC“** auf **„Herunterladen“**. Nutzt du schon eine andere KI, klicke dort zuerst in der Karte **„Crew“** auf **„Ändern“**. Wingvox lädt Ollama und das Modell, das zu deiner Grafikkarte passt, und zeigt den Fortschritt.
3. Der Storyteller nutzt dieselbe KI und vergibt einfache Aufträge. Willst du lange Geschichten, klicke in der Karte **„Storyteller“** auf **„Ändern“** und gib ihm ein größeres Modell oder einen Dienst im Internet.
4. Ist alles geladen, steht dort **„In Benutzung“**. Mit **„Jetzt prüfen“** testest du, ob alles klappt.
5. Spiel und KI teilen sich die Grafikkarte. Ab 8 GB Grafikspeicher läuft die KI auf der Grafikkarte, darunter auf dem Prozessor.

> **Wichtig:** Der erste Download ist je nach Modell 2,5 bis 6,2 GB groß. Dafür brauchst du Internet und freien Speicherplatz. Danach können Helfer und Begleiter ohne Internet laufen.

> **Alles in einem Ordner:** Ollama und die Modelle liegen neben Wingvox im Ordner **`KI`**. Hast du schon eine lokale KI, kopiert Wingvox sie beim ersten Verbinden dorthin – das kann ein paar Minuten dauern.

### Modelle nach Grafikspeicher

| Grafikspeicher | Modell | Läuft auf |
| --- | --- | --- |
| ab 16 GB | **Nemotron 3.5 Bolt** (ca. 6,2 GB) oder **Nemotron 3.5 Bolt klein** (ca. 3,4 GB) | Grafikkarte |
| 8 bis 16 GB | **Nemotron 3.5 Bolt klein** (ca. 3,4 GB), neben dem Spiel kann es ruckeln | Grafikkarte |
| unter 8 GB / ohne passende Karte | **Nemotron 3.5 Bolt klein** (ca. 3,4 GB), sehr langsam | Prozessor |

Diese Modelle übernehmen Crew und Storyteller zusammen. Für längere Geschichten gibt es auf großen Karten ein größeres, das dann ebenfalls beides macht. Du lädst es unter **KI** in der Karte **„Storyteller“** mit **„Ändern“** bei **„Eigenes großes Modell auf deinem PC“**:

| Grafikspeicher | Modell |
| --- | --- |
| 24 GB | **Gemma 4 12B** (ca. 7 GB) |
| ab etwa 32 GB | **Nemotron 3.5 Lightning 30B** (ca. 19 GB) |

Auf echten Grafikkarten dieser Größe sind beide noch nicht getestet (Stand 1.1.2027).

**Qwen4 35B** (ca. 24 GB, am besten ab 32 GB Arbeitsspeicher) kannst du unter „Für Fortgeschrittene“ laden. Es versteht dich am besten und entscheidet selbst. Die häufig gebrauchten Teile liegen auf der Grafikkarte, der Rest im Arbeitsspeicher. Beim Verbinden misst Wingvox den freien Platz und stellt das Modell danach ein. Starte darum zuerst das Spiel und lade deinen Spielstand. Die erste Antwort nach dem Verbinden dauert länger, weil sich die KI einliest, auf schwächeren PCs auch einige Minuten. Danach geht es meist schneller. Auf schwächeren PCs dauern auch die weiteren Antworten länger. Mit Karten von AMD läuft es über Vulkan und ist langsamer; auf einer echten AMD-Karte ist das noch nicht geprüft. Ist neben dem Spiel nur wenig Arbeitsspeicher frei, liest Qwen4 einen Teil von der SSD. Dafür braucht es ein Zusatzprogramm (llama.cpp, etwa 0,4 GB, nur mit Karten von NVIDIA). Wingvox sagt dir Bescheid und lädt es erst, wenn du zustimmst. Reicht der Arbeitsspeicher auch dafür nicht, übernimmt für diese Runde Nemotron.

Auf dem Prozessor kann eine Antwort Minuten dauern. Dann ist ein Dienst im Internet die spielbare Alternative.

### Welches Modell ist auf deinem PC das beste?

Unter **KI → „Für Fortgeschrittene“** gibt es bei der lokalen KI den Knopf **„Bestes Modell finden“**: Er stellt allen geladenen Modellen dieselben 15 Funkaufgaben, misst Treffer und Tempo auf deinem PC und stellt das beste Modell ein.

### Eigenes Modell benutzen

Hast du selbst ein Modell in das Ollama von Wingvox geladen, steht es unter **KI → „Für Fortgeschrittene“** in der Liste bei **„Modell“**, mit dem Zusatz **„(von dir geladen)“**. Wingvox hat solche Modelle nicht geprüft.

### Gedächtnis im Gespräch

Ebenfalls unter **„Für Fortgeschrittene“** stellst du bei **„Gedächtnis im Gespräch“** ein, wie viel sich die lokale KI in einem Gespräch merkt (Kontextgröße). Ab Werk steht es auf **Automatisch**. Mehr braucht mehr Grafikspeicher. Ruckelt das Spiel danach, stell es zurück.

### Grafikkarte schonen

Unter **KI → „Für Fortgeschrittene“** wählst du bei der lokalen KI, worauf sie läuft:

- **Grafikkarte:** Antworten kommen schnell.
- **Prozessor, sehr langsam:** nur als Notbehelf.

Ist die Grafikkarte durch das Spiel schon fast voll, warnt Wingvox, bevor es die KI lädt. Dann hilft ein Dienst im Internet, der keinen Grafikspeicher braucht, oder eine niedrigere Texturstufe im Spiel.

### Automatische Optimierungen

Wingvox stellt das lokale Modell automatisch **feinabgestimmt für das Spiel** ein: kurze Antworten, wenig Speicherbedarf, Entladen nach 30 Minuten Pause und sofort beim Trennen der Crew.

### Ehrliche Grenzen

Der Lokal-Modus ist praktisch und kostet nur Strom, aber **bei BRAIN-Autonomie schwächer als ein Cloud-Modell**. Für Fragen zum Spiel und einfache Befehle reicht das kleine Modell gut aus; komplexe mehrstufige Aufgaben lösen Cloud-Modelle besser.

### Freiwilliger Tipp für leise Grafikkarten

Wenn deine Grafikkarte unter Last laut wird, kannst du ihr Leistungslimit senken (Terminal als Administrator öffnen):

```bash
nvidia-smi -pl <Wattzahl>
```

Das **braucht Admin-Rechte**, senkt den Verbrauch und kostet etwas Tempo. Welche Wattzahl deine Karte erlaubt, zeigt `nvidia-smi -q -d POWER`. Zum Zurücksetzen einfach wieder den Standardwert setzen.

---

## 4a. Frei sprechen, Storyteller und Lernen (lokale KI)

- **Sprich frei:** Du brauchst keine festen Sprachbefehle. Sage im Spiel ganz normal, was du meinst – die KI überlegt zuerst, was du vorhast, und gibt dann den Befehl. Wingvox versucht dabei zu erkennen, ob du befiehlst, etwas fragst oder dich bedankst.
- **Antworten mit echten Daten:** Die Crew nennt Missionsziel und Restzeit, Marktpreise und den Zustand jedes Schiffs und schlägt in den Hilfetexten des Spiels nach. Kennt Wingvox eine Frage nicht, bekommt die KI den Überblick über alle Schiffe, Laderaum, Geld und Umgebung. Versteht sie einen Satz nicht sicher, fragt sie nach. Redewendungen versteht sie manchmal falsch. KI kann sich irren: Antworten, Tipps und Befehle der Crew können falsch sein.
- **Der Storyteller spricht mit:** Figuren des Spiels antworten auf deine Funksprüche – in kurzen, ganzen Sätzen. Schalte dafür unter **Crew** **„Storyteller mitnehmen“** ein. Mit der KI deiner Crew bekommst du einfache Aufträge und kurze Geschichten mit bis zu fünf Aufträgen. Ein Auftrag startet erst, wenn du im Spiel auf „Annehmen“ gehst. Ist einer fertig, darf der nächste gleich kommen. Lange Geschichten brauchen ein größeres Modell (unter **KI**). Nimmst du dafür einen Dienst im Internet, gehen die Gespräche mit den Figuren dorthin, auch bei lokaler KI.
- **Ruhiger Funk:** Wie oft sich die Crew meldet, bestimmt das Spiel (Einstellung **Speaks up** dort). Wingvox redet nicht dazwischen.
- **Lernen aus Korrekturen:** Sagst du „Nein, die sollen handeln“, merkt sich Wingvox, was du mit dem Satz davor gemeint hast – auch nach einem Neustart. Das Gelernte steht nur auf deinem PC in der Datei `gelernt.json`. Mit „Vergiss, was du gelernt hast“ löschst du es wieder.

## 4b. Anbieter-Vergleich und Tipps

| Anbieter | Kosten / Kontingent | Stärken | Merken |
| --- | --- | --- | --- |
| **OpenRouter** (nur kostenlose Modelle) | ca. 50 Anfragen/Tag gratis; mit Guthaben mehr | viele Modelle, Anmeldung mit einem Klick | Wingvox filtert auf kostenlose Modelle; Tagesanzeige im Fenster beachten |
| **LiteRouter** (nur kostenlose Modelle) | laut Anbieter bis 200 Anfragen/Stunde, dazu ein Tageslimit je Modell | viele kostenlose Modelle | 7 Sekunden Pause je Anfrage; Texte können zum Trainieren genutzt werden |
| **Cloudflare Workers AI** | 10.000 Neurons/Tag gratis | Limit startet täglich neu | manche Modelle verlangen eine Zahlungsart; Schlüssel-Feld: `ACCOUNT_ID:API_TOKEN` |
| **Cerebras** | nur Probeguthaben, Zahlungsmittel nötig | schnelle Antworten | danach kostenpflichtig |
| **Hugging Face** | Guthaben oder PRO-Abo nötig | viele offene Modelle | freie Konten bekommen kein Guthaben |
| **ChatGPT-Abo** | bezahltes Abo (Plus oder Pro) | Anmeldung ohne Schlüssel | zählt auf das Limit deines Abos |
| **DeepSeek** | kostenpflichtig, siehe Webseite des Anbieters | schnelle Antworten | zu manchen Zeiten günstiger; Schlüssel nur einmal sichtbar |
| **Lokal (Ollama)** | kostenlos, nur Strom | kein Konto nötig | Tempo hängt von deinem PC ab; der Storyteller vergibt einfache Aufträge, lange Geschichten brauchen ein größeres Modell; Modelle 2,5–6,2 GB im Ordner `KI`; leistet bei komplexen Aufgaben weniger als die Cloud |
| **Eigene KI** | je nach Anbieter | volle Freiheit | auf eigenes Risiko; Einstellungen, „Eigene KI einbinden“ |

Welchen Dienst du nimmst, entscheidest du selbst. Die Tabelle zeigt nur die Unterschiede. Richtest du zwei Dienste ein, springt der zweite ein, wenn der erste Pause macht.

**Tipps zum Sparen:**

- **„Bildschirm ansehen“ (look) ist standardmäßig an.** Schalte es unter **Einstellungen** aus, wenn du es nicht brauchst – das spart Anfragen und Tokens.
- Im Spiel unter **Speaks up** **Only when asked** wählen, damit der Begleiter nicht ungefragt redet.
- Bei **„429“** oder **„Rate-Limit“** kurz warten, Modell wechseln oder Guthaben aufladen.
- Der **Budget-Regler** im Spiel begrenzt nur Spiel-Credits, nicht die Token deines KI-Anbieters.
- Nutze nur offizielle Anbieter-Seiten und lege deinen Schlüssel nie öffentlich ab. Der Schlüssel steht nur in deiner `config.json` (ein ChatGPT-Zugang in `chatgpt-zugang.txt`).

---

## 4c. Funk ansehen

Auf der **Brücke** siehst du den Funk deiner Crew. Mit **„Technik zeigen“** kommen die technischen Meldungen dazu. Beides ist weg, wenn du Wingvox beendest. Von selbst schreibt Wingvox nichts in eine Datei. Für eine Fehlermeldung klickst du unter **Einstellungen → Hilfe** auf **„Fehlerbericht speichern“**. Namen werden dabei ersetzt, soweit Wingvox sie erkennt.

## 4d. Probefunk (ohne Spiel)

Auf der **Brücke** kannst du deiner KI unten eine Frage schreiben, auch wenn das Spiel nicht läuft. Das zählt wie jede andere Anfrage bei deinem KI-Dienst mit.

## 4e. Automatisch verbinden

Unter **Einstellungen** schaltest du **„Crew automatisch verbinden“** ein oder aus. Eingeschaltet verbindet sich die Crew, sobald das Spiel läuft und ein Spielstand geladen ist, und trennt sich, wenn du das Spiel beendest. Schließt du dabei das Fenster, läuft Wingvox neben der Uhr weiter. Ganz beenden kannst du es unter **Einstellungen → „Wingvox beenden“**.

## 4f. Etwas klappt nicht?

Der Knopf **„Etwas klappt nicht?“** auf der Brücke prüft der Reihe nach:

1. **Spiel gefunden?**
2. **Schlüssel gültig?** (kleine Testanfrage)
3. **KI erreichbar?**
4. **Lokale KI läuft?** Bei Bedarf startet Wingvox sie neu.
5. **Verbindung zum Spiel?**

Am Ende steht **„Alles bereit.“** oder welcher Schritt noch fehlt. Dort findest du auch Hilfe zu den Einstellungen im Spiel. Ob deine KI richtig arbeitet, zeigt **„Jetzt prüfen“** auf der Seite **KI**.

---

## 5. Spiel-Checkliste (zum Abhaken)

Hake diese Punkte im Spiel bzw. in deinen Einstellungen ab, bevor du Wingvox startest:

- [ ] Im Spiel unter **„AI companions“** ist der Begleiter angelegt und hat die Rolle **Helper**.
- [ ] Unter **Speaks up** steht **Only when asked** (nicht „Always“), damit der Begleiter nicht ungefragt dazwischenredet und Tokens verbraucht.
- [ ] **BRAIN-Warnung:** Ich habe verstanden, dass die BRAIN-Autonomie beim lokalen Modell schwächer ist als bei Cloud-Modellen – für selbstständige Aufgaben lieber ein Cloud-Modell wählen oder die Aufgabe klein halten.
- [ ] **Auto-Disconnect** bei langen Ruhephasen ist im Spiel aktiviert (bzw. ich klicke in Pausen auf **„Crew trennen“**), damit keine unnötigen Anfragen laufen.
- [ ] **Budget-Regler-Irrtum geklärt:** Der Budget-Regler im Spiel begrenzt nur **Spiel-Credits**, nicht die **Token** deines KI-Anbieters. Deine API-Kosten siehst du beim Anbieter.

---

## 6. Fehlerhilfe

Jede Meldung in Wingvox sagt dir auch, was du jetzt tun kannst. Die häufigsten Fälle:

| Problem | Was du jetzt tust |
| --- | --- |
| **Der Begleiter schläft / reagiert nicht** | Tippe im Spiel **`continue`** und klicke in Wingvox auf **„Crew trennen“** und danach auf **„Crew verbinden“**. Prüfe, ob der Name genau wie im Spiel geschrieben ist. |
| **Schlüssel falsch** | Prüfe, ob du den ganzen Schlüssel ohne Leerzeichen eingefügt hast und ob er zum gewählten Anbieter gehört. Erstelle notfalls beim Anbieter einen neuen Schlüssel. |
| **Spiel nicht gefunden** | Trage unter **Einstellungen** bei **„Spielordner“** den Ordner von Galaxy Unwritten (dort liegt die Spiel-EXE bzw. die `.mcpb`-Datei) ein. |
| **Lokale KI läuft nicht** | Klicke auf **„Etwas klappt nicht?“**. Hilft das nicht, klicke unter **KI → „Für Fortgeschrittene“** auf **„Prüfen und reparieren“**. |
| **Windows meldet, dass „WebView2 Runtime“ fehlt** | Das ist eine kostenlose Komponente von Microsoft, mit der Wingvox sein Fenster zeigt. Klicke auf **Ja**, öffne die geladene Datei und starte Wingvox neu. |
| **Die Crew versteht dich falsch oder etwas anderes stimmt nicht** | Klicke unter **Einstellungen → Hilfe** auf **„Fehlerbericht speichern“**. Die Datei bleibt auf deinem PC. Lies sie durch und häng sie im Discord oder auf GitHub an deine Meldung. |
| **Wingvox startet nicht / schließt sich** | Starte den PC neu und versuche es noch einmal. Klappt es nicht, beschreibe den Fehler im Discord, am besten mit einem Bild des Fehlerfensters. |

---

## 7. Sicherheit und Lizenz

- **Datenschutz:** Der Autor bekommt keine Daten, es gibt keine Telemetrie. Ein KI-Dienst im Internet bekommt deine Funksprüche, Spieldaten und, wenn die Crew hinschaut, Inhalte des Spielbildschirms. Alles Genaue steht unter **Einstellungen → „Datenschutz ansehen“** und im [Datenschutzhinweis](internal/webui/seite/DATENSCHUTZ.txt).
- **Alter:** Viele KI-Dienste sind erst ab 18 Jahren erlaubt, auch OpenRouter.
- **Schlüssel bleibt lokal:** Dein API-Schlüssel wird nur in `config.json` auf deinem PC gespeichert und nur an den von dir gewählten Anbieter geschickt. Im Lokal-Modus brauchst du keinen Schlüssel, außer du gibst dem Storyteller einen Dienst im Internet.
- **Keine Protokolldateien:** Wingvox schreibt nicht von selbst mit, was passiert, nur wenn du einen Fehlerbericht speicherst. Nur Testversionen tun das, das steht dann im Fenster.
- **Direkte Verbindungen:** Wingvox spricht mit dem Spiel auf deinem PC (lokaler MCP-Server), mit deinem KI-Dienst bzw. deiner lokalen Ollama-Instanz, mit GitHub (Updates, Ollama) und mit Hugging Face (nur beim Laden eines Modells).
- **Quellcode liegt bei:** Der vollständige Quellcode ist offen einsehbar und kann in [BUILD.md](BUILD.md) selbst gebaut werden.
- **Lizenz:** Wingvox ist freie/Open-Source-Software unter der **GNU General Public License Version 3 (GPLv3)** (Copyright (c) 2026 Elronidas, siehe [LICENSE](LICENSE)). Wer Wingvox verändert und weitergibt, muss den Quellcode offen und unter der GNU GPLv3 lassen.
- **Rechtliches:** Die Hinweise zu Haftung und Verantwortung stehen unter **Einstellungen** und vollständig in der [README.md](README.md).

---

Was in welcher Version neu ist, steht in der [README.md](README.md).
