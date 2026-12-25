# Wingvox – Anleitung

**KI-Begleiter für Galaxy Unwritten (inoffiziell)**

Wingvox hilft dir beim Spielen: Du kannst Fragen zum Spiel stellen, dir Stellen zeigen lassen und – wenn du willst – den Begleiter auf deinen Bildschirm schauen lassen. Alles bleibt auf deinem PC; er redet nur mit dem Spiel und mit dem KI-Anbieter, den du auswählst.

---

## 1. Start

1. Doppelklicke auf **`Wingvox.exe`**.
2. Es öffnet sich das Fenster **Wingvox** – ohne Installation und ohne Browser.
3. Oben siehst du den geführten Start mit vier Schritten. Unten stehen Steuerung, Protokoll und die Fußzeile mit dem **Info**-Knopf (dort findest du alle rechtlichen Hinweise).

> **Wichtig:** Wingvox ist ein inoffizielles Hobby-Projekt und hängt nicht mit dem Spiel-Entwickler oder den KI-Anbietern zusammen. Du nutzt deinen eigenen Schlüssel und dein eigenes Konto auf eigene Verantwortung.

### Der geführte Start – Schritt für Schritt

1. **Schritt 1: Anbieter wählen**
   - Wähle in der Liste deinen KI-Anbieter. Ganz oben stehen die empfohlenen: **OpenRouter (nur kostenlose Modelle)** und **Google Gemini (AI Studio)**. Darunter findest du weitere Anbieter und ganz unten **Eigener Endpunkt**.
   - Willst du kein Konto und keinen Schlüssel? Dann wähle den **Lokal-Modus** (siehe Abschnitt 4).
2. **Schritt 2: Schlüssel**
   - Füge deinen API-Schlüssel ein (das Feld zeigt ihn verdeckt an).
   - Hast du noch keinen? Klicke auf **„Ich habe noch kein Konto“** – Wingvox zeigt dir eine Kurzanleitung und öffnet die offizielle Seite des Anbieters. Hilfe findest du auch in Abschnitt 3.
3. **Schritt 3: Name deines Begleiters**
   - Gib genau den Namen ein, den du im Spiel unter **„AI companions“** angelegt hast (z. B. „Nova“).
4. **Schritt 4: Test und Start**
   - Klicke auf **„Verbindung testen“**. Wingvox prüft deinen Schlüssel und die Verbindung zum Spiel. Steht dort „Alles bereit“, ist alles gut.
   - Klicke dann auf **„Jetzt starten“** (oder oben auf **Start**).

### Start und Stopp

- **Start:** Der Begleiter nimmt im Spiel Platz und hört zu. Im Protokoll siehst du, was passiert.
- **Stopp:** Klicke auf **Stopp**, wenn du aufhören willst. Der Begleiter wird sauber getrennt.
- Mit **„Erste Schritte anzeigen/ausblenden“** kannst du den geführten Start später wieder öffnen bzw. einklappen.

> **Tipp:** Bei OpenRouter zeigt das Fenster, welches kostenlose Modell gerade aktiv ist und wie viele Anfragen du heute schon verbraucht hast.

---

## 2. Warum das spart (und wie es arbeitet)

Wingvox ist absichtlich sparsam gebaut:

- **Zuhören mit `continuous`:** Der Begleiter wartet mit `wait(continuous=true)` auf Ereignisse, statt ständig neue Anfragen zu schicken. Nur wenn das nicht geht, wird in größeren Abständen gewartet.
- **Mini-Kontext:** Der Begleiter bekommt einen kurzen, festen Auftrag und nur die nötigen Werkzeuge – keine riesigen Dauer-Prompts.
- **Eingebautes Nachschlagewerk:** Das Programm hat das Spiel-Handbuch eingebaut und schlägt nur nach, wenn es nötig ist - das spart viele Tokens.
- **Spar-Tricks + Cache:** Knappe Antworten, wiederholter Text wird beim Anbieter automatisch günstiger abgerechnet (Prefix-Caching), und alte Gesprächsteile werden gekürzt.
- **`look` ist standardmäßig aus:** Der Begleiter schaut nur auf deinen Bildschirm, wenn du es in den Einstellungen erlaubst und ausdrücklich darum bittest. Das spart Tokens und schützt deine Privatsphäre.

---

## 3. Du hast noch kein Konto? So holst du dir eins (kostenlos)

> **Hinweis:** Die Anbieter können ihre kostenlosen Angebote und Limits jederzeit ändern. Es gelten immer die Bedingungen des Anbieters. Verwende nur offizielle Seiten und lege deinen Schlüssel nie weiter.

### OpenRouter (empfohlen, nur kostenlose Modelle)

1. Öffne **https://openrouter.ai** im Browser.
2. Klicke oben rechts auf **Sign in** und erstelle ein Konto (z. B. mit Google oder E-Mail).
3. Klicke oben rechts auf dein Profil und dann auf **Keys** (direct: https://openrouter.ai/keys).
4. Klicke auf **Create Key**, gib einen Namen ein (z. B. „Wingvox“) und erstelle den Schlüssel.
5. Kopiere den Schlüssel **sofort** (er wird nur einmal angezeigt) und füge ihn in Wingvox ein.
6. **Tagesgrenze:** Mit einem frischen Konto gibt es ca. **50 Anfragen pro Tag** über kostenlose Modelle. Nach einer einmaligen Zahlung von **10 Dollar** (Guthaben) steigt die Grenze auf ca. **1.000 Anfragen pro Tag**.
7. Wingvox wählt bei OpenRouter **automatisch nur kostenlose Modelle** aus – es entstehen keine Token-Kosten.

### OpenCode (Konto und kostenlose Modelle)

1. Öffne **https://opencode.ai** im Browser.
2. Klicke auf **Sign up** / **Anmelden** und erstelle ein Konto.
3. Bestätige deine E-Mail bzw. folge den Anmeldeschritten.
4. Kostenlose Modelle (z. B. Big Pickle) gibt es in der OpenCode-App; sie können sich ändern. In Wingvox trägst du beim Anbieter **OpenCode Zen** deinen Schlüssel aus der Console ein (Guthaben nötig) – oder du nutzt für kostenlose Modelle OpenRouter bzw. den Lokal-Modus.

> **Tipp:** Der OpenCode-Anbieter in Wingvox ist für **OpenCode Zen** (Guthaben) und **OpenCode Go** (Abo) gedacht. Die kostenlosen Modelle der OpenCode-App laufen nicht über diesen API-Schlüssel.

### DeepSeek (sehr günstig)

1. Öffne **https://platform.deepseek.com** im Browser.
2. Erstelle ein Konto und melde dich an.
3. Lade unter **Top up** etwas Guthaben auf (schon kleine Beträge reichen lange).
4. Gehe zu **API keys** (https://platform.deepseek.com/api_keys) und klicke auf **Create new API key**.
5. **Wichtig:** Der Schlüssel wird **nur einmal angezeigt**. Kopiere ihn sofort und lege ihn sicher ab (z. B. in einem Passwort-Manager). Danach kannst du ihn in Wingvox einfügen.
6. DeepSeek ist kostenpflichtig, aber sehr günstig; wiederholter Text wird automatisch billiger (Prefix-Caching).

### Google AI Studio (Gemini)

1. Öffne **https://aistudio.google.com** im Browser und melde dich mit einem Google-Konto an.
2. Klicke auf **Get API key** (bzw. https://aistudio.google.com/app/apikey) und erstelle einen Schlüssel.
3. Kopiere den Schlüssel und füge ihn in Wingvox beim Anbieter **Google Gemini (AI Studio)** ein.
4. **EU-Hinweis:** In der EU (EWR) laesst Google die Gemini-Schnittstelle fuer solche Programme nur mit einem Projekt mit aktivierter Abrechnung zu - die Gratis-Stufe kann hier eingeschraenkt sein. Bei der kostenlosen Stufe darf Google Eingaben zur Produktverbesserung verwenden.
5. Ob und wie viel Gemini kostet, hängt von deinem Google-Projekt und den aktuellen Bedingungen ab. Wingvox kann keine dauerhaft kostenlose Nutzung von Gemini zusagen.

---

## 4. Lokal-Modus (ohne Konto, ohne Schlüssel, ohne Cloud) – Anleitung für deine lokale KI

Beim Lokal-Modus läuft die KI komplett auf deinem eigenen PC – ohne Konto, ohne Schlüssel, ohne Cloud. Wingvox nutzt dafür eine **eigene Ollama-Instanz** auf `127.0.0.1:11435` – du musst nichts in einer anderen Ollama-App eintragen.

### So einfach geht's (1-Klick-Einrichtung)

1. Wähle in Schritt 1 den Anbieter **Lokal (Ollama)**.
2. Klicke auf den großen Knopf **„Lokale KI einrichten (kostenlos, ohne Konto)“** (im Assistenten und in den Einstellungen).
3. Bestätige den Download mit der angezeigten Größe. Wingvox prüft bzw. startet die eigene Ollama-Instanz, lädt das empfohlene Modell herunter (Fortschrittsbalken im Fenster) und macht einen kurzen Verbindungstest.
4. Danach zeigt Wingvox **„Lokale KI ist eingerichtet“**. Du kannst wie gewohnt „Verbindung testen“ und „Jetzt starten“ klicken.
5. Auf stärkeren PCs bietet Wingvox danach den Wechsel auf das stärkere Modell **Qwen3 8B** an. Die Warnung nennt Speicherbedarf und Tempo: 8B braucht mindestens 16 GB Grafikspeicher, ist langsamer und belastet die Grafikkarte deutlich mehr.

> **Wichtig:** Der erste Download ist einige Gigabyte groß (ca. 2,5 GB für das 4B-Modell, ca. 5,2 GB für das 8B-Modell). Dafür brauchst du Internet und freien Speicherplatz. Danach läuft alles offline.

### Modell-Empfehlung nach Grafikspeicher

| Grafikspeicher | Empfehlung | Modus |
| --- | --- | --- |
| 16 GB oder mehr | **Qwen3 8B** (stärker, ca. 5,2 GB) oder **Qwen3.5 4B** (ca. 2,5 GB) | ausgewogen (GPU) |
| bis 12 GB oder unbekannt | **Qwen3.5 2B** (ca. 1,5 GB, **Vision + Tools**) | leise (CPU, 0 MB VRAM) |

**Warum bis 12 GB Grafikspeicher auf CPU („leise“)?** *Galaxy Unwritten* belegt beim Fliegen selbst schon fast 12 GB Grafikspeicher. Mit **Qwen3.5 2B** im Modus **leise (CPU)** verbraucht die KI **0 MB VRAM** – deine Grafikkarte gehört zu 100 % dem Spiel, es ruckelt nichts, und sowohl **Vision** (auf den Bildschirm schauen) als auch **Tools** laufen trotzdem zuverlässig.

### Grafikkarte schonen

Unter **„Mehr Einstellungen“** gibt es die Stufen:

- **ausgewogen:** Modell nutzt die Grafikkarte mit, Antworten kommen schneller (empfohlen ab 16 GB VRAM).
- **leise (CPU):** Modell läuft nur auf dem Prozessor (**0 MB VRAM**), die Grafikkarte bleibt komplett für das Spiel frei (empfohlen bis 12 GB VRAM). Langsamer, aber ruckelfrei und sparsam.

### Automatische Optimierungen

Wingvox stellt das lokale Modell automatisch **feinabgestimmt für das Spiel** ein: kurze Antworten, wenig Speicherbedarf, Entladen nach 30 Minuten Pause und sofort beim Stoppen.

### Ehrliche Grenzen

Der Lokal-Modus ist praktisch und kostenlos, aber **bei BRAIN-Autonomie schwächer als ein Cloud-Modell**. Für Fragen zum Spiel und einfache Befehle reicht das kleine Modell gut aus; komplexe mehrstufige Aufgaben lösen Cloud-Modelle besser.

### Freiwilliger Tipp für leise Grafikkarten

Wenn deine Grafikkarte unter Last laut wird, kannst du ihr Leistungslimit senken (Terminal als Administrator öffnen):

```bash
nvidia-smi -pl <Wattzahl>
```

Das **braucht Admin-Rechte**, senkt den Verbrauch um ca. **15–25 %** bei nur **1–3 % Tempo-Verlust**. Welche Wattzahl deine Karte erlaubt, zeigt `nvidia-smi -q -d POWER`. Zum Zurücksetzen einfach wieder den Standardwert setzen.

---

## 4b. Anbieter-Vergleich und Tipps

| Anbieter | Kosten / Kontingent | Stärken | Merken |
| --- | --- | --- | --- |
| **OpenRouter** (nur kostenlose Modelle) | ca. 50 Anfragen/Tag gratis; nach 10 $ Guthaben ca. 1.000/Tag | viele Modelle, einfachster Einstieg | Wingvox filtert auf kostenlose Modelle; Tagesanzeige im Fenster beachten |
| **Google Gemini** (AI Studio) | Gratis-Stufe in der EU/EWR oft nur mit Abrechnungsprojekt | schnell, gut für längere Texte | Kontingent und Preise hängen vom Google-Projekt ab; nichts dauerhaft Gratis zugesagt |
| **OpenCode Zen** | Guthaben nötig; kostenlose Modelle nur in der OpenCode-App | viele Modelle über ein Konto | Schlüssel aus der OpenCode-Konsole |
| **OpenCode Go** | im Abo enthalten | feste Monatskosten, großes Kontingent | Nutzung nach den Limits des Abos |
| **OpenAI** | kostenpflichtig nach Tokens | sehr gute Qualität | kein kostenloses Kontingent |
| **Anthropic Claude** | kostenpflichtig nach Tokens | gute Texte und Werkzeugaufrufe | kein kostenloses Kontingent |
| **Groq** | großzügige Gratis-Stufe mit Rate-Limits | sehr schnelle Antworten | Limits pro Minute/Tag; bei 429 kurz warten |
| **Cerebras** | Gratis-Stufe mit Rate-Limits | extrem schnelle Antworten | Kontingent kann sich kurzfristig ändern |
| **Mistral** | Gratis-Stufe mit Rate-Limits | europäischer Anbieter | Grenzen pro Minute/Monat prüfen |
| **xAI Grok** | kostenpflichtig nach Tokens | schnelle Antworten | Guthaben im Konto nötig |
| **Hugging Face** | Gratis-Stufe mit kleinem Monatskontingent | viele offene Modelle | Limit pro Monat |
| **DeepSeek** | kostenpflichtig, sehr günstig | gutes Preis-Leistungs-Verhältnis | wiederholter Text wird automatisch billiger; Schlüssel nur einmal sichtbar |
| **Lokal (Ollama)** | 0 €, nur Strom | offline, privat, kein Konto, unbegrenzt | braucht ca. 2,5–5,2 GB Speicher und leistet bei komplexen Aufgaben weniger |
| **Eigener Endpunkt** | je nach eigener Schnittstelle | volle Freiheit | Basis-URL, Modell und Schlüssel selbst eintragen |

**Empfehlung:** Am längsten spielst du mit lokaler KI (unbegrenzt, 0 €). Kostenlos in der Cloud: OpenRouter mit einem zweiten kostenlosen Anbieter als Reserve (z. B. Gemini oder Groq). Wer gar nicht warten will, nimmt einen günstigen Bezahl-Anbieter wie DeepSeek.

**Tipps zum Sparen:**

- Lass **„Bildschirm ansehen“ (look) aus**, wenn du es nicht brauchst – das spart Anfragen und Tokens.
- Im Spiel unter **Speaks up** **Only when asked** wählen, damit der Begleiter nicht ungefragt redet.
- Bei **„429“** oder **„Rate-Limit“** kurz warten, Modell wechseln oder Guthaben aufladen.
- Der **Budget-Regler** im Spiel begrenzt nur Spiel-Credits, nicht die Token deines KI-Anbieters.
- Nutze nur offizielle Anbieter-Seiten und lege deinen Schlüssel nie öffentlich ab. Der Schlüssel steht nur in deiner `config.json` und **nie in der Protokolldatei**.

---

## 4c. Protokoll – was Wingvox tut

Hier kannst du jederzeit nachsehen, was Wingvox tut. Jeder Eintrag wird zusätzlich mit Uhrzeit in die Datei `wingvox-protokoll.txt` neben Wingvox geschrieben (ohne API-Schlüssel). Bei 1 MB wird die Datei rotiert: die alte wird zu `wingvox-protokoll.alt`. Der Knopf **„Protokoll-Datei öffnen“** zeigt die Datei. Typische Einträge sind „Verbindung zum Spiel aufgebaut“, „Anfrage an Anbieter … geschickt (Modell …)“, „Antwort erhalten“, die say-Aktion im Spiel und benutzte Werkzeuge.

## 4d. Begleiter testen (ohne Spiel starten)

Im Hauptfenster gibt es das kleine Eingabefeld **„Begleiter testen“** mit einem Knopf. Tippe eine Frage ein und drücke Enter oder den Knopf. Wingvox schickt sie mit einer kurzen festen System-Anweisung (Rolle wie im Spielbetrieb), aber ohne Werkzeuge (kein look), ohne Spielverbindung und ohne say-Aktion. Bei Cloud-Anbietern siehst du Antwort, Dauer und ungefähre Token/Kosten, im Lokal-Modus nur die Dauer. Fragen zählen beim Tageszähler mit.

## 4e. Automatisch starten

Unter **„Mehr Einstellungen“** gibt es die Option **„Automatisch starten, wenn Galaxy Unwritten startet“**. Wingvox prüft alle paar Sekunden, ob das Spiel läuft, verbindet automatisch und trennt bei Spielende wieder. Der Status zeigt dann **„Automatisch verbunden“**; nach dem Spielende bleibt Wingvox in der Warteposition für den nächsten Spielstart. Ist die Option aus, passiert nichts.

## 4f. Geht nicht? Hier prüfen

Der Knopf **„Geht nicht? Hier prüfen“** führt der Reihe nach Prüfschritte aus:

1. **Spiel gefunden?**
2. **Schlüssel gültig?** (Mini-Testanfrage)
3. **Modell/Anbieter erreichbar?**
4. **Lokale KI läuft (falls Lokal-Modus)?** – startet die Ollama-Instanz bei Bedarf neu.
5. **Verbindung zum Spiel?** – baut die Verbindung bei Bedarf neu auf.

Kleinigkeiten repariert Wingvox selbst. Am Ende steht **„Alles bereit.“** oder eine klare Ansage, welcher Schritt noch fehlt.

---

## 5. Spiel-Checkliste (zum Abhaken)

Hake diese Punkte im Spiel bzw. in deinen Einstellungen ab, bevor du Wingvox startest:

- [ ] Im Spiel unter **„AI companions“** ist der Begleiter angelegt und hat die Rolle **Helper**.
- [ ] Unter **Speaks up** steht **Only when asked** (nicht „Always“), damit der Begleiter nicht ungefragt dazwischenredet und Tokens verbraucht.
- [ ] **BRAIN-Warnung:** Ich habe verstanden, dass die BRAIN-Autonomie beim lokalen Modell schwächer ist als bei Cloud-Modellen – für selbstständige Aufgaben lieber ein Cloud-Modell wählen oder die Aufgabe klein halten.
- [ ] **Auto-Disconnect** bei langen Ruhephasen ist im Spiel aktiviert (bzw. ich drücke in Pausen manuell **Stopp**), damit keine unnötigen Anfragen laufen.
- [ ] **Budget-Regler-Irrtum geklärt:** Der Budget-Regler im Spiel begrenzt nur **Spiel-Credits**, nicht die **Token** deines KI-Anbieters. Deine API-Kosten siehst du beim Anbieter.

---

## 6. Fehlerhilfe

Jede Meldung in Wingvox sagt dir auch, was du jetzt tun kannst. Die häufigsten Fälle:

| Problem | Was du jetzt tust |
| --- | --- |
| **Der Begleiter schläft / reagiert nicht** | Tippe im Spiel **`continue`** und drücke in Wingvox **Stopp** und danach wieder **Start**. Prüfe, ob der Name genau wie im Spiel geschrieben ist. |
| **Schlüssel falsch** | Prüfe, ob du den ganzen Schlüssel ohne Leerzeichen eingefügt hast und ob er zum gewählten Anbieter gehört. Erstelle notfalls beim Anbieter einen neuen Schlüssel. |
| **Spiel nicht gefunden** | Klicke unter **„Mehr Einstellungen“** auf **„Spielordner wählen …“** und wähle den Ordner von Galaxy Unwritten (dort liegt die Spiel-EXE bzw. die `.mcpb`-Datei). |
| **Ollama läuft nicht** | Klicke auf **„Geht nicht? Hier prüfen“** – die Prüfung startet die Ollama-Instanz bei Bedarf neu. Alternativ den Knopf **„Lokale KI einrichten (kostenlos, ohne Konto)“** erneut drücken. |
| **Wingvox startet nicht / schließt sich** | Öffne `%LOCALAPPDATA%\WingVox\startup.log` und `wingvox-fehler.txt` neben der Programmdatei; starte zur genaueren Diagnose `Wingvox.exe -diagnose`. Schlüssel stehen nicht im Protokoll. |

---

## 7. Sicherheit und Lizenz

- **Keine Uploads:** Wingvox lädt nichts an den Autor oder an Dritte hoch. Es gibt keine Telemetrie.
- **Schlüssel bleibt lokal:** Dein API-Schlüssel wird nur in `config.json` auf deinem PC gespeichert und nur an den von dir gewählten Anbieter geschickt. Im Lokal-Modus brauchst du gar keinen Schlüssel.
- **Protokolldatei ohne Schlüssel:** Jeder Protokolleintrag wird zusätzlich in `wingvox-protokoll.txt` geschrieben; Zugangsdaten werden entfernt.
- **Direkte Verbindungen:** Wingvox spricht nur mit dem Spiel auf deinem PC (lokaler MCP-Server) und mit dem gewählten KI-Anbieter bzw. deiner lokalen Ollama-Instanz.
- **Quellcode liegt bei:** Der vollständige Quellcode ist offen einsehbar und kann in [BUILD.md](BUILD.md) selbst gebaut werden.
- **Lizenz:** Wingvox ist freie/Open-Source-Software unter der **GNU General Public License Version 3 (GPLv3)** (Copyright (c) 2026 Elronidas, siehe [LICENSE](LICENSE)). Wer Wingvox verändert und weitergibt, muss den Quellcode offen und unter der GNU GPLv3 lassen.
- **Rechtliches:** Die vollständigen fünf Verantwortungs-Sätze stehen im **Info**-Knopf im Programm und in der [README.md](README.md).

---

## Neu in Version 1.1.0

- **Sprache:** Oben im Fenster kannst du zwischen **Deutsch** und **English** wechseln; alle Texte, Meldungen und das Handbuch schalten sofort um.
- **Update-Hinweis:** Beim Start prüft Wingvox höchstens 5 Sekunden lang, ob es auf GitHub eine neuere Version gibt. Ist eine da, erscheint oben ein deutlicher Hinweis mit **„Download öffnen“**. Ohne Internet passiert nichts.
- **OpenRouter-Tageslimit:** Ab 40 Anfragen am Tag zeigt das Fenster, wie viele kostenlose Anfragen noch übrig sind. Bei 50 erscheint der Hinweis **„Tageslimit erreicht – morgen geht es weiter oder Guthaben aufladen“** mit Link zum Aufladen.
- **Klartext-Fehler:** Abgelehnter Schlüssel, Limit/Pause, fehlende Internetverbindung und leeres Guthaben werden in einfachen Worten mit einem konkreten nächsten Schritt erklärt; der technische Originaltext steht klein darunter.
- **Infobereich (Tray):** Das **X** fragt einmal, ob Wingvox in den Infobereich minimiert oder beendet werden soll. Mit **„Nicht mehr fragen“** wird die Wahl gemerkt. Über das Tray-Symbol (Doppelklick öffnet das Fenster) gibt es **Öffnen, Start, Stopp, Beenden**. Im Fenster beendet der Knopf **„Beenden“** das Programm sofort.
- **Lokale KI in einem Klick:** Der Knopf **„Lokale KI einrichten (kostenlos, ohne Konto)“** bestätigt die Download-Größe, richtet alles ein, zeigt danach **„Lokale KI ist eingerichtet“** und bietet den Wechsel auf das stärkere 8B-Modell mit klarer Warnung an. Die Anleitung hat einen großen Abschnitt zur lokalen KI und einen Anbieter-Vergleich.
- **Protokolldatei:** Jeder Protokolleintrag wird zusätzlich in `wingvox-protokoll.txt` neben Wingvox geschrieben (ohne Schlüssel, automatisch rotiert bei 1 MB als `wingvox-protokoll.alt`). Der Knopf **„Protokoll-Datei öffnen“** zeigt die Datei.
- **Begleiter testen:** Im Hauptfenster gibt es ein kleines Eingabefeld **„Begleiter testen“** mit Knopf. Antwort, Dauer und ungefähre Token/Kosten (im Lokal-Modus nur die Dauer) werden angezeigt; Fragen zählen beim Tageszähler mit.
- **Geht nicht? Hier prüfen:** Der Knopf prüft der Reihe nach Spiel, Schlüssel, Modell/Anbieter, lokale KI und Verbindung, repariert Kleinigkeiten (Ollama neu starten, Verbindung neu aufbauen) und meldet **„Alles bereit.“** oder was fehlt.
- **Automatisch starten:** Unter **Einstellungen** (oder direkt am Ende der Einrichtung) kann Wingvox den Begleiter automatisch starten, sobald das Spiel läuft; bei Spielende trennt es sich und wartet auf den nächsten Start.
- **Startprotokoll und Diagnose:** `%LOCALAPPDATA%\WingVox\startup.log` protokolliert den Start dauerhaft; Fehler zusätzlich in `wingvox-fehler.txt`; `-diagnose` schreibt ausführliche Schritte, ein sichtbarer Fehlerdialog meldet Startprobleme.

---

## Neu: NVIDIA NIM, Qwen 3.5 2B & Komfort-Funktionen

- **NVIDIA NIM (kostenlos ohne Tageslimit):** Unter **Einstellungen → KI-Anbieter** (und in der Einrichtung) steht **NVIDIA NIM** bereit (~40 Anfragen/Minute, keine Kreditkarte nötig). Schlüssel kostenlos unter `https://build.nvidia.com/` holen (`nvapi-...`). Bei `404`-Fehlern wechselt Wingvox automatisch auf das nächste Modell der Liste.
- **Qwen 3.5 2B (Lokal, extra leicht):** Im Lokal-Modus (Ollama) steht **Qwen3.5 2B** (~1,5 GB, mit Tools & Vision) bereit – läuft locker neben dem Spiel.
- **Automatischer Lokal-Fallback:** Unter **Einstellungen → Spiel & Verhalten** kann **„Bei Tageslimit automatisch auf lokale KI wechseln“** aktiviert werden.
- **Extra sparsam & Dark Mode:** Im selben Bereich lassen sich **Extra sparsam** (kürzerer Verlauf) und das **Dunkle Design (Dark Mode)** einschalten.
- **Protokoll-Filter & Besatzung 01–08:** Alle 8 Plätze lassen sich im Tab **Besatzung** direkt bearbeiten (inkl. **„Aus Spiel-Einladung einfügen“**); im Tab **Protokoll** gibt es Filter nach Typ/Begleiter sowie **Auto-Scroll**.

