package main

// anleitungText ist die fest eingebaute Schritt-fuer-Schritt-Anleitung.
// Inhaltlich aus ANLEITUNG.md uebernommen, in einfacher deutscher Sprache.
const anleitungText = `Wingvox – Schritt für Schritt

Schritt 1: Wingvox herunterladen und starten
1. Lade dir Wingvox herunter und doppelklicke auf Wingvox.exe.
2. Es öffnet sich das Fenster Wingvox – ohne Installation und ohne Browser.
3. Oben siehst du den geführten Start mit vier Schritten. Unten stehen Steuerung, Protokoll und die Fußzeile mit dem Info-Knopf (dort findest du alle rechtlichen Hinweise).
Wichtig: Wingvox ist ein inoffizielles Hobby-Projekt und hängt nicht mit dem Spiel-Entwickler oder den KI-Anbietern zusammen. Du nutzt deinen eigenen Schlüssel und dein eigenes Konto auf eigene Verantwortung.

Schritt 2: Anbieter wählen (die kostenlose Empfehlung steht zuerst)
1. Wähle in der Liste deinen KI-Anbieter. Ganz oben stehen die empfohlenen Anbieter: OpenRouter (nur kostenlose Modelle) und Google Gemini (AI Studio). Darunter findest du weitere Anbieter und ganz unten Eigener Endpunkt.
2. Willst du kein Konto und keinen Schlüssel? Dann wähle den Lokal-Modus (siehe Schritt 6).
3. Bei OpenRouter gibt es kostenlose Modelle mit einer Tagesgrenze von ca. 50 Anfragen pro Tag. Nach einer einmaligen Zahlung von 10 Dollar Guthaben steigt die Grenze auf ca. 1.000 Anfragen pro Tag. Wingvox wählt bei OpenRouter automatisch nur kostenlose Modelle aus – es entstehen keine Token-Kosten. Bei OpenRouter zeigt das Fenster, welches kostenlose Modell gerade aktiv ist und wie viele Anfragen du heute schon verbraucht hast.
4. Bei Google Gemini (AI Studio): In der EU (EWR) lässt Google die Gemini-Schnittstelle für solche Programme nur mit einem Projekt mit aktivierter Abrechnung zu – die Gratis-Stufe kann hier eingeschränkt sein. Ob und wie viel Gemini kostet, hängt von deinem Google-Projekt und den aktuellen Bedingungen ab. Wingvox kann keine dauerhaft kostenlose Nutzung von Gemini zusagen.

Schritt 3: Eigenen Schlüssel eintragen
1. Füge deinen API-Schlüssel in das Feld ein (das Feld zeigt ihn verdeckt an).
2. Hast du noch keinen? Klicke auf „Ich habe noch kein Konto“ – Wingvox zeigt dir eine Kurzanleitung und öffnet die offizielle Seite des Anbieters.
Hinweis: Die Anbieter können ihre kostenlosen Angebote und Limits jederzeit ändern. Es gelten immer die Bedingungen des Anbieters. Verwende nur offizielle Seiten und lege deinen Schlüssel nie weiter.

Hilfe, wenn du noch kein Konto hast:
• OpenRouter (empfohlen, nur kostenlose Modelle):
  1. Öffne https://openrouter.ai im Browser.
  2. Klicke oben rechts auf Sign in und erstelle ein Konto (z. B. mit Google oder E-Mail).
  3. Klicke oben rechts auf dein Profil und dann auf Keys (direkt: https://openrouter.ai/keys).
  4. Klicke auf Create Key, gib einen Namen ein (z. B. „Wingvox“) und erstelle den Schlüssel.
  5. Kopiere den Schlüssel sofort (er wird nur einmal angezeigt) und füge ihn in Wingvox ein.
• OpenCode (Konto und kostenlose Modelle):
  1. Öffne https://opencode.ai im Browser.
  2. Klicke auf Sign up / Anmelden und erstelle ein Konto.
  3. Bestätige deine E-Mail bzw. folge den Anmeldeschritten.
  4. Kostenlose Modelle (z. B. Big Pickle) gibt es in der OpenCode-App; sie können sich ändern. In Wingvox trägst du beim Anbieter OpenCode Zen deinen Schlüssel aus der Console ein (Guthaben nötig) – oder du nutzt für kostenlose Modelle OpenRouter bzw. den Lokal-Modus.
  Tipp: Der OpenCode-Anbieter in Wingvox ist für OpenCode Zen (Guthaben) und OpenCode Go (Abo) gedacht. Die kostenlosen Modelle der OpenCode-App laufen nicht über diesen API-Schlüssel.
• DeepSeek (sehr günstig):
  1. Öffne https://platform.deepseek.com im Browser.
  2. Erstelle ein Konto und melde dich an.
  3. Lade unter Top up etwas Guthaben auf (schon kleine Beträge reichen lange).
  4. Gehe zu API keys (https://platform.deepseek.com/api_keys) und klicke auf Create new API key.
  5. Wichtig: Der Schlüssel wird nur einmal angezeigt. Kopiere ihn sofort und lege ihn sicher ab (z. B. in einem Passwort-Manager). Danach kannst du ihn in Wingvox einfügen.
  6. DeepSeek ist kostenpflichtig, aber sehr günstig; wiederholter Text wird automatisch billiger (Prefix-Caching).
• Google AI Studio (Gemini):
  1. Öffne https://aistudio.google.com im Browser und melde dich mit einem Google-Konto an.
  2. Klicke auf Get API key (bzw. https://aistudio.google.com/app/apikey) und erstelle einen Schlüssel.
  3. Kopiere den Schlüssel und füge ihn in Wingvox beim Anbieter Google Gemini (AI Studio) ein.
  4. EU-Hinweis: In der EU (EWR) lässt Google die Gemini-Schnittstelle für solche Programme nur mit einem Projekt mit aktivierter Abrechnung zu – die Gratis-Stufe kann hier eingeschränkt sein. Bei der kostenlosen Stufe darf Google Eingaben zur Produktverbesserung verwenden.
  5. Ob und wie viel Gemini kostet, hängt von deinem Google-Projekt und den aktuellen Bedingungen ab. Wingvox kann keine dauerhaft kostenlose Nutzung von Gemini zusagen.

Schritt 4: „Verbindung testen“
1. Klicke auf „Verbindung testen“. Wingvox prüft deinen Schlüssel und die Verbindung zum Spiel.
2. Steht dort „Alles bereit“, ist alles gut.
Falls etwas nicht klappt: Jede Meldung in Wingvox sagt dir auch, was du jetzt tun kannst.
• Schlüssel falsch: Prüfe, ob du den ganzen Schlüssel ohne Leerzeichen eingefügt hast und ob er zum gewählten Anbieter gehört. Erstelle notfalls beim Anbieter einen neuen Schlüssel.
• Spiel nicht gefunden: Klicke unter „Mehr Einstellungen“ auf „Spielordner wählen …“ und wähle den Ordner von Galaxy Unwritten (dort liegt die Spiel-EXE bzw. die .mcpb-Datei).
• Ollama läuft nicht: Klicke im Lokal-Modus erneut auf „Lokal einrichten“. Prüfe, ob genug Speicherplatz frei ist und ob ein Virenprogramm den Start blockiert. Danach „Verbindung testen“.

Schritt 5: Begleiter-Name eingeben und starten
1. Gib genau den Namen ein, den du im Spiel unter „AI companions“ angelegt hast (z. B. „Nova“).
2. Klicke auf „Jetzt starten“ (oder oben auf Start).
3. Start: Der Begleiter nimmt im Spiel Platz und hört zu. Im Protokoll siehst du, was passiert.
4. Stopp: Klicke auf Stopp, wenn du aufhören willst. Der Begleiter wird sauber getrennt.
5. Mit „Erste Schritte anzeigen/ausblenden“ kannst du den geführten Start später wieder öffnen bzw. einklappen.
Falls der Begleiter schläft oder nicht reagiert: Tippe im Spiel continue und drücke in Wingvox Stopp und danach wieder Start. Prüfe, ob der Name genau wie im Spiel geschrieben ist.
Checkliste vor dem Start:
• Im Spiel unter „AI companions“ ist der Begleiter angelegt und hat die Rolle Helper.
• Unter Speaks up steht Only when asked (nicht „Always“), damit der Begleiter nicht ungefragt dazwischenredet und Tokens verbraucht.
• BRAIN-Warnung: Die BRAIN-Autonomie beim lokalen Modell ist schwächer als bei Cloud-Modellen – für selbstständige Aufgaben lieber ein Cloud-Modell wählen oder die Aufgabe klein halten.
• Auto-Disconnect bei langen Ruhephasen ist im Spiel aktiviert (bzw. du drückst in Pausen manuell Stopp), damit keine unnötigen Anfragen laufen.
• Budget-Regler-Irrtum geklärt: Der Budget-Regler im Spiel begrenzt nur Spiel-Credits, nicht die Token deines KI-Anbieters. Deine API-Kosten siehst du beim Anbieter.

Schritt 6: Lokal-Modus (optional)
Beim Lokal-Modus läuft das KI-Modell komplett auf deinem eigenen PC – ohne Konto, ohne Schlüssel, ohne Cloud. Wingvox nutzt dafür eine eigene Ollama-Instanz auf 127.0.0.1:11435 – du musst nichts in einer anderen Ollama-App eintragen.
So einfach geht es:
1. Wähle in Schritt 1 den Anbieter Lokal (Ollama).
2. Klicke auf „Lokal einrichten“.
3. Wingvox prüft bzw. startet die eigene Ollama-Instanz, lädt das empfohlene Modell herunter (Fortschrittsbalken im Fenster) und macht einen kurzen Test.
4. Danach kannst du wie gewohnt „Verbindung testen“ und „Jetzt starten“ klicken.
Wichtig: Der erste Download ist einige Gigabyte groß (ca. 2,5 GB für das 4B-Modell, ca. 5,2 GB für das 8B-Modell). Dafür brauchst du Internet und freien Speicherplatz. Danach läuft alles offline.
Modell-Empfehlung nach Grafikspeicher:
• 16 GB oder mehr: Qwen3 8B (stärker, ca. 5,2 GB), Modus ausgewogen (GPU).
• 8–12 GB: Qwen3.5 4B (ca. 2,5 GB), Modus ausgewogen (GPU).
• ca. 6 GB oder unbekannt: Qwen3.5 4B, Modus leise (CPU).
Faustregel: Spielst du in hoher Auflösung/episch, nimm das kleine Modell oder den CPU-Betrieb – sonst konkurriert das Modell mit dem Spiel um Grafikspeicher und Bildrate.
Grafikkarte schonen (unter „Mehr Einstellungen“):
• ausgewogen: Modell nutzt die Grafikkarte mit, Antworten kommen schneller.
• leise (CPU): Modell läuft nur auf dem Prozessor, die Grafikkarte bleibt für das Spiel frei. Langsamer, aber leiser und sparsamer.
Ehrliche Grenzen: Der Lokal-Modus ist praktisch und kostenlos, aber bei BRAIN-Autonomie schwächer als ein Cloud-Modell. Für Fragen zum Spiel und einfache Befehle reicht das kleine Modell gut aus; komplexe mehrstufige Aufgaben lösen Cloud-Modelle besser.
Freiwilliger Tipp für leise Grafikkarten: Wenn deine Grafikkarte unter Last laut wird, kannst du ihr Leistungslimit senken (Terminal als Administrator öffnen): nvidia-smi -pl <Wattzahl>. Das braucht Admin-Rechte, senkt den Verbrauch um ca. 15–25 % bei nur 1–3 % Tempo-Verlust. Welche Wattzahl deine Karte erlaubt, zeigt nvidia-smi -q -d POWER. Zum Zurücksetzen einfach wieder den Standardwert setzen.`
