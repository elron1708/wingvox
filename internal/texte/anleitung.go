package texte

// Anleitung liefert das eingebaute Handbuch in der gewaehlten Sprache.
func Anleitung(sprache string) string {
	if Normalisiere(sprache) == "en" {
		return anleitungEN
	}
	return anleitungDE
}

const anleitungDE = `Wingvox – Schritt für Schritt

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
• NVIDIA NIM (kostenlos, ohne festes Tageslimit – Empfehlung für lange Cloud-Sessions):
  1. Öffne https://build.nvidia.com im Browser.
  2. Klicke oben rechts auf Login / Sign up und erstelle ein kostenloses NVIDIA-Konto (keine Kreditkarte nötig).
  3. Klicke oben rechts auf dein Profil und wähle „API Keys“ (oder öffne ein Modell wie Llama 3.3 70B und klicke auf „Get API Key“).
  4. Klicke auf „Generate Key“, kopiere den Schlüssel sofort (beginnt mit nvapi-) und füge ihn in Wingvox beim Anbieter „NVIDIA NIM“ ein.
• Cloudflare Workers AI (10.000 Neurons/Tag dauerhaft kostenlos, keine Kreditkarte):
  1. Öffne https://dash.cloudflare.com im Browser und lege ein kostenloses Konto an.
  2. Klicke im linken Menü auf „AI → Workers AI“.
  3. Rechts auf der Seite steht deine „Account ID“ – kopiere sie.
  4. Klicke darunter auf „Use REST API → Create a Workers AI API Token“ und erstelle den Token.
  5. Trage in Wingvox im Schlüssel-Feld beides mit Doppelpunkt getrennt ein: ACCOUNT_ID:API_TOKEN (Beispiel: 1234abcd:meinToken).
• Groq (100 Anfragen/Tag kostenlos, sehr schnell):
  1. Öffne https://console.groq.com im Browser und melde dich an (z. B. mit Google oder E-Mail, keine Kreditkarte nötig).
  2. Gehe links auf „API Keys“ (direkt: https://console.groq.com/keys).
  3. Klicke auf „Create API Key“, vergib einen Namen (z. B. „Wingvox“) und kopiere den Schlüssel (beginnt mit gsk_).
  4. Füge ihn in Wingvox beim Anbieter „Groq“ ein.
• Cerebras (5 $ Testguthaben für 30 Tage):
  1. Öffne https://cloud.cerebras.ai im Browser und erstelle ein Konto.
  2. Hinterlege im Billing-Bereich eine Zahlungsmethode, um das einmalige 5-$-Testguthaben (30 Tage gültig) freizuschalten.
  3. Erstelle unter „API Keys“ einen neuen Schlüssel und füge ihn in Wingvox ein.
• OpenAI (kostenpflichtig nach Verbrauch):
  1. Öffne https://platform.openai.com im Browser und melde dich an.
  2. Gehe zu „Settings → Billing“ und lade ein kleines Prepaid-Guthaben auf (z. B. 5 $).
  3. Gehe zu „API keys“ (https://platform.openai.com/api-keys), klicke auf „Create new secret key“ und kopiere ihn sofort (beginnt mit sk-).
• Anthropic Claude (kostenpflichtig nach Verbrauch):
  1. Öffne https://platform.claude.com im Browser und erstelle ein Konto.
  2. Lade unter „Billing“ Guthaben auf.
  3. Erstelle unter „API keys“ einen neuen Schlüssel (beginnt mit sk-ant-) und füge ihn in Wingvox ein.
• Mistral AI (europäischer Anbieter, Prepaid-Guthaben):
  1. Öffne https://console.mistral.ai im Browser und melde dich an.
  2. Lade unter „Billing“ Prepaid-Guthaben auf (ohne Guthaben lehnt die API Anfragen ab).
  3. Gehe zu „API keys“ (https://console.mistral.ai/api-keys), erstelle einen Schlüssel und füge ihn in Wingvox ein.
• Hugging Face (Inference Providers):
  1. Öffne https://huggingface.co im Browser und melde dich an.
  2. Lade unter „Billing“ Guthaben auf (oder nutze PRO mit 2 $/Monat Guthaben).
  3. Gehe zu „Settings → Access Tokens“ (https://huggingface.co/settings/tokens), erstelle einen Token mit der Berechtigung „Make calls to Inference Providers“ und füge ihn in Wingvox ein.
• xAI Grok (kostenpflichtig nach Verbrauch):
  1. Öffne https://console.x.ai im Browser und melde dich an.
  2. Lade unter „Billing“ Guthaben auf.
  3. Erstelle unter „API Keys“ einen Schlüssel und füge ihn in Wingvox ein.

Schritt 4: „Verbindung testen“
1. Klicke auf „Verbindung testen“. Wingvox prüft deinen Schlüssel und die Verbindung zum Spiel.
2. Steht dort „Alles bereit“, ist alles gut.
Falls etwas nicht klappt: Jede Meldung in Wingvox sagt dir auch, was du jetzt tun kannst.
• Schlüssel falsch: Prüfe, ob du den ganzen Schlüssel ohne Leerzeichen eingefügt hast und ob er zum gewählten Anbieter gehört. Erstelle notfalls beim Anbieter einen neuen Schlüssel.
• Spiel nicht gefunden: Klicke unter „Mehr Einstellungen“ auf „Spielordner wählen …“ und wähle den Ordner von Galaxy Unwritten (dort liegt die Spiel-EXE bzw. die .mcpb-Datei).
• Ollama läuft nicht: Klicke im Lokal-Modus erneut auf „Lokale KI einrichten (kostenlos, ohne Konto)“. Prüfe, ob genug Speicherplatz frei ist und ob ein Virenprogramm den Start blockiert. Danach „Verbindung testen“.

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

Schritt 6: Lokal-Modus (optional) – Anleitung für deine lokale KI
Beim Lokal-Modus läuft die KI komplett auf deinem eigenen PC – ohne Konto, ohne Schlüssel, ohne Cloud. Wingvox nutzt dafür eine eigene Ollama-Instanz auf 127.0.0.1:11435; du musst nichts in einer anderen Ollama-App eintragen.
So einfach geht's:
1. Wähle in Schritt 1 den Anbieter Lokal (Ollama).
2. Klicke auf den großen Knopf „Lokale KI einrichten (kostenlos, ohne Konto)“ (im Assistenten und in den Einstellungen).
3. Bestätige den Download mit der angezeigten Größe. Wingvox prüft bzw. startet die eigene Ollama-Instanz, lädt das empfohlene Modell herunter (Fortschrittsbalken im Fenster) und macht einen kurzen Verbindungstest.
4. Danach zeigt Wingvox „Lokale KI ist eingerichtet“. Du kannst wie gewohnt „Verbindung testen“ und „Jetzt starten“ klicken.
5. Auf stärkeren PCs bietet Wingvox danach den Wechsel auf das stärkere Modell Qwen3 8B an. Die Warnung nennt Speicherbedarf und Tempo: 8B braucht mindestens 16 GB Grafikspeicher, ist langsamer und belastet die Grafikkarte deutlich mehr.
Wichtig: Der erste Download ist je nach Modell ca. 1,5 GB (Qwen3.5 2B), ca. 2,5 GB (Qwen3.5 4B) oder ca. 5,2 GB (Qwen3 8B) groß. Dafür brauchst du Internet und freien Speicherplatz. Danach läuft alles offline.

Modell-Empfehlung nach Grafikspeicher:
• 16 GB oder mehr: Qwen3 8B (stärker, ca. 5,2 GB) oder Qwen3.5 4B (ca. 2,5 GB), ausgewogen (GPU).
• bis 12 GB oder unbekannt: Qwen3.5 2B (ca. 1,5 GB, Vision + Tools), leise (CPU, 0 MB VRAM).
Warum? Galaxy Unwritten belegt beim Fliegen selbst schon fast 12 GB Grafikspeicher. Mit Qwen3.5 2B auf der CPU („leise“) verbraucht die KI 0 MB VRAM – die Grafikkarte bleibt komplett fürs Spiel frei, und Vision (auf den Bildschirm schauen) sowie Tools funktionieren trotzdem.

Grafikkarte schonen (unter „Mehr Einstellungen“):
• ausgewogen: Modell nutzt die Grafikkarte mit, Antworten kommen schneller (ab 16 GB VRAM).
• leise (CPU): Modell läuft nur auf dem Prozessor (0 MB VRAM), die Grafikkarte bleibt komplett für das Spiel frei (empfohlen bis 12 GB VRAM).

Automatische Optimierungen: Wingvox stellt das lokale Modell automatisch feinabgestimmt für das Spiel ein (kurze Antworten, wenig Speicherbedarf, entlädt es nach 30 Minuten Pause und beim Stoppen sofort).

Ehrliche Grenzen: Der Lokal-Modus ist praktisch und kostenlos, aber bei BRAIN-Autonomie schwächer als ein Cloud-Modell. Für Fragen zum Spiel und einfache Befehle reicht das kleine Modell gut aus; komplexe mehrstufige Aufgaben lösen Cloud-Modelle besser.

Freiwilliger Tipp für leise Grafikkarten: Wenn deine Grafikkarte unter Last laut wird, kannst du ihr Leistungslimit senken (Terminal als Administrator): nvidia-smi -pl <Wattzahl>. Das braucht Admin-Rechte, senkt den Verbrauch um ca. 15–25 % bei nur 1–3 % Tempo-Verlust. Welche Wattzahl deine Karte erlaubt, zeigt nvidia-smi -q -d POWER.

Schritt 7: Anbieter-Vergleich und Tipps
Anbieter-Vergleich (praktische Tipps, Stand 1.1.0):
| Anbieter | Kosten / Kontingent | Stärken | Merken |
| --- | --- | --- | --- |
| OpenRouter (nur kostenlose Modelle) | ca. 50 Anfragen/Tag gratis; nach 10 $ Guthaben ca. 1.000/Tag | viele Modelle, einfachster Einstieg | Wingvox filtert auf kostenlose Modelle; Tagesanzeige im Fenster beachten |
| NVIDIA NIM | kostenlos ohne Tageslimit (~40 Anfragen/Min., keine Kreditkarte) | ideal für lange Gratis-Sessions | Schlüssel unter build.nvidia.com erstellen (nvapi-); automatischer Modell-Fallback |
| Cloudflare Workers AI | 10.000 Neurons/Tag dauerhaft kostenlos (keine Kreditkarte) | Edge-Server auch in Deutschland, gutes Tool-Calling | Im Schlüssel-Feld ACCOUNT_ID:API_TOKEN mit Doppelpunkt eintragen |
| Google Gemini (AI Studio) | Gratis-Stufe in der EU/EWR oft nur mit Abrechnungsprojekt | schnell, gut für längere Texte | Kontingent und Preise hängen vom Google-Projekt ab; nichts dauerhaft Gratis zugesagt |
| OpenCode Zen | Guthaben nötig; kostenlose Modelle nur in der OpenCode-App | viele Modelle über ein Konto | Schlüssel aus der OpenCode-Konsole |
| OpenCode Go | im Abo enthalten | feste Monatskosten, großes Kontingent | Nutzung nach den Limits des Abos |
| OpenAI | kostenpflichtig nach Tokens | sehr gute Qualität | kein kostenloses Kontingent |
| Anthropic Claude | kostenpflichtig nach Tokens | gute Texte und Werkzeugaufrufe | kein kostenloses Kontingent |
| Groq | 100 Anfragen/Tag, 10 Anfragen/Min. gratis | sehr schnelle Antworten | bei 429 kurz warten |
| Cerebras | Testguthaben (5 $ / 30 Tage mit Zahlungsmittel) | extrem schnelle Antworten | kein dauerhafter Free-Tier |
| Mistral | kostenpflichtig nach Tokens | europäischer Anbieter | Prepaid-Guthaben nötig |
| xAI Grok | kostenpflichtig nach Tokens | schnelle Antworten | Guthaben im Konto nötig |
| Hugging Face | PRO (2 $/Monat) oder Prepaid-Guthaben | viele offene Modelle | kein Gratis-Guthaben für freie Konten |
| DeepSeek | kostenpflichtig, sehr günstig | gutes Preis-Leistungs-Verhältnis | wiederholter Text wird automatisch billiger; Schlüssel nur einmal sichtbar |
| Lokal (Ollama) | 0 €, nur Strom | offline, privat, kein Konto, unbegrenzt | Tipp: Qwen3.5 2B (~1,5 GB) läuft locker neben dem Spiel; mit Tools & Vision |
| Eigener Endpunkt | je nach eigener Schnittstelle | volle Freiheit | Basis-URL, Modell und Schlüssel selbst eintragen |

Empfehlung: Am längsten spielst du mit lokaler KI (Qwen3.5 2B, unbegrenzt, 0 €) oder kostenlos in der Cloud mit NVIDIA NIM (ohne Tageslimit), Cloudflare Workers AI (10.000 Neurons/Tag) bzw. OpenRouter + automatischem Lokal-Fallback in den Einstellungen.
Tipps zum Sparen: Aktiviere in den Einstellungen „Extra sparsam“ sowie „Bei Tageslimit automatisch auf lokale KI wechseln“. Dort findest du auch „Dunkles Design (Dark Mode)“ und im Protokoll Filter sowie Auto-Scroll.
• Lass „Bildschirm ansehen“ (look) aus, wenn du es nicht brauchst – das spart Anfragen und Tokens.
• Im Spiel unter Speaks up „Only when asked“ wählen, damit der Begleiter nicht ungefragt redet.
• Bei 429/Rate-Limit kurz warten, Modell wechseln oder Guthaben aufladen.
• Der Budget-Regler im Spiel begrenzt nur Spiel-Credits, nicht die Token deines KI-Anbieters.
• Nutze nur offizielle Anbieter-Seiten und lege deinen Schlüssel nie öffentlich ab. Der Schlüssel steht nur in deiner config.json und nie in der Protokolldatei.

Schritt 8: Protokoll – was Wingvox tut
Hier kannst du jederzeit nachsehen, was Wingvox tut. Jeder Eintrag wird zusätzlich mit Uhrzeit in die Datei wingvox-protokoll.txt neben Wingvox geschrieben (ohne API-Schlüssel). Bei 1 MB wird die Datei rotiert: die alte wird zu wingvox-protokoll.alt. Der Knopf „Protokoll-Datei öffnen“ zeigt die Datei. Typische Einträge sind „Verbindung zum Spiel aufgebaut“, „Anfrage an Anbieter … geschickt (Modell …)“, „Antwort erhalten“, die say-Aktion im Spiel und benutzte Werkzeuge.

Schritt 9: Begleiter testen (ohne Spiel starten)
Im Hauptfenster gibt es das kleine Eingabefeld „Begleiter testen“ mit einem Knopf. Tippe eine Frage ein und drücke Enter oder den Knopf. Wingvox schickt sie mit einer kurzen festen System-Anweisung (Rolle wie im Spielbetrieb), aber ohne Werkzeuge (kein look), ohne Spielverbindung und ohne say-Aktion. Bei Cloud-Anbietern siehst du Antwort, Dauer und ungefähre Token/Kosten, im Lokal-Modus nur die Dauer. Fragen zählen beim Tageszähler mit.

Schritt 10: Automatisch starten
Unter „Mehr Einstellungen“ gibt es die Option „Automatisch starten, wenn Galaxy Unwritten startet“. Wingvox prüft alle paar Sekunden, ob das Spiel läuft, verbindet automatisch und trennt bei Spielende wieder. Der Status zeigt dann „Automatisch verbunden“; nach dem Spielende bleibt Wingvox in der Warteposition für den nächsten Spielstart. Ist die Option aus, passiert nichts.

Schritt 11: Geht nicht? Hier prüfen
Der Knopf „Geht nicht? Hier prüfen“ führt der Reihe nach Prüfschritte aus: Spiel gefunden?, Schlüssel gültig? (Mini-Testanfrage), Modell/Anbieter erreichbar?, Lokale KI läuft (falls Lokal-Modus)? und Verbindung zum Spiel?. Kleinigkeiten repariert Wingvox selbst (Ollama-Instanz neu starten, Verbindung neu aufbauen). Am Ende steht „Alles bereit.“ oder eine klare Ansage, welcher Schritt noch fehlt.

Neu in Version 1.1.0:
• Sprache: Oben rechts schaltest du sofort zwischen Deutsch und English um. Die Auswahl wird gespeichert.
• Update-Hinweis: Ist auf GitHub eine neuere Version verfügbar, erscheint oben ein deutlicher Hinweis mit „Download öffnen“.
• Klartext-Fehler: Falscher Schlüssel, Rate-Limit, fehlende Internetverbindung und leeres Guthaben werden verständlich erklärt.
• OpenRouter-Tageslimit: Ab 40 Anfragen am Tag zeigt das Fenster die verbleibenden kostenlosen Anfragen; bei 50 erscheint ein Hinweis mit Link zum Aufladen.
• Infobereich (Tray): Das X fragt einmal, ob Wingvox in den Infobereich minimiert oder beendet werden soll. Über das Tray-Symbol gibt es Öffnen, Start, Stopp und Beenden.
• Lokale KI in einem Klick: Der Knopf „Lokale KI einrichten (kostenlos, ohne Konto)“ bestätigt die Download-Größe, richtet alles ein und zeigt danach „Lokale KI ist eingerichtet“ samt Modellwechsel auf das stärkere 8B-Modell mit klarer Warnung.
• Protokolldatei: Jeder Eintrag landet zusätzlich in wingvox-protokoll.txt (ohne Schlüssel, Rotation bei 1 MB nach wingvox-protokoll.alt); „Protokoll-Datei öffnen“ zeigt sie.
• Begleiter testen: Kleines Eingabefeld im Hauptfenster testet den Anbieter ohne das Spiel; Fragen zählen beim Tageszähler mit.
• Geht nicht? Hier prüfen: Automatische Prüfung der Reihe nach mit Reparatur kleiner Probleme und klarer Ansage, was fehlt.
• Automatisch starten: Unter „Mehr Einstellungen“ startet Wingvox den Begleiter automatisch, sobald das Spiel läuft, und trennt bei Spielende.
`

const anleitungEN = `Step 6: Local mode (optional) – Guide to your local AI
In local mode the AI runs entirely on your own PC – no account, no key, no cloud. Wingvox uses its own Ollama instance on 127.0.0.1:11435; you do not need to enter anything in another Ollama app.
This is how easy it is:
1. In step 1 select the provider Local (Ollama).
2. Click the large button “Set up local AI (free, no account)” (in the assistant and in the settings).
3. Confirm the download with the displayed size. Wingvox checks or starts its own Ollama instance, downloads the recommended model (progress bar in the window) and runs a quick connection test.
4. Wingvox then shows “Local AI is set up”. You can click “Test connection” and “Start now” as usual.
5. On stronger PCs Wingvox then offers to switch to the stronger model Qwen3 8B. The warning names memory and speed: 8B needs at least 16 GB of video memory, is slower and puts much more load on the graphics card.
Important: The first download is about 1.5 GB (Qwen3.5 2B), 2.5 GB (Qwen3.5 4B), or 5.2 GB (Qwen3 8B). You need internet and free disk space. After that everything runs offline.

Model recommendation by video memory:
• 16 GB or more: Qwen3 8B (stronger, about 5.2 GB) or Qwen3.5 4B (about 2.5 GB), balanced mode (GPU).
• up to 12 GB or unknown: Qwen3.5 2B (about 1.5 GB, Vision + Tools), quiet mode (CPU, 0 MB VRAM).
Why? Galaxy Unwritten already uses nearly 12 GB of VRAM while flying. Running Qwen3.5 2B on CPU (“quiet”) uses 0 MB VRAM – keeping 100% of your graphics card for the game while Vision (looking at the screen) and Tools still work.

Spare the graphics card (under “More settings”):
• balanced: the model also uses the graphics card, answers are faster (16 GB+ VRAM).
• quiet (CPU): the model runs only on the processor (0 MB VRAM), leaving the graphics card completely free for the game (recommended up to 12 GB VRAM).

Automatic optimisations: Wingvox tunes the local model automatically, fine-tuned for the game (short answers, low memory use, unloads the model after 30 minutes of inactivity and immediately when you press Stop).

Honest limits: Local mode is practical and free, but weaker than a cloud model for BRAIN autonomy. For game questions and simple commands the small model is sufficient; complex multi-step tasks are better solved by cloud models.

Optional tip for quiet graphics cards: if your graphics card gets loud under load, you can lower its power limit (open a terminal as administrator): nvidia-smi -pl <watts>. This requires admin rights, lowers consumption by about 15–25 % with only 1–3 % speed loss. Which wattage your card allows is shown by nvidia-smi -q -d POWER.

Step 7: Provider comparison and tips
Provider comparison (practical tips, as of 1.1.0):
| Provider | Cost / quota | Strengths | Keep in mind |
| --- | --- | --- | --- |
| OpenRouter (free models only) | about 50 requests/day free; after 10 USD credit about 1,000/day | many models, easiest start | Wingvox filters to free models; watch the daily display in the window |
| NVIDIA NIM | free without a daily limit (~40 requests/min., no credit card) | ideal for long free sessions | create key at build.nvidia.com (nvapi-); automatic model fallback |
| Cloudflare Workers AI | 10,000 Neurons/day permanently free (no credit card) | edge servers incl. EU, reliable tool calling | enter ACCOUNT_ID:API_TOKEN separated by a colon in the key field |
| Google Gemini (AI Studio) | free tier in the EU/EEA often only with a billing project | fast, good for longer texts | quota and prices depend on your Google project; no permanent free use promised |
| OpenCode Zen | credit required; free models only in the OpenCode app | many models via one account | key from the OpenCode console |
| OpenCode Go | included in the subscription | fixed monthly cost, large quota | usage subject to the subscription limits |
| OpenAI | paid per token | very high quality | no free quota |
| Anthropic Claude | paid per token | good text and tool calls | no free quota |
| Groq | 100 requests/day, 10 requests/min. free | very fast answers | on 429 wait briefly |
| Cerebras | trial credit ($5 / 30 days with payment method) | extremely fast inference | no permanent free tier |
| Mistral | paid per token | European provider | prepaid credit required |
| xAI Grok | paid per token | fast answers | credit required in your account |
| Hugging Face | PRO ($2/month) or prepaid credit | many open models | no free credits for free accounts |
| DeepSeek | paid, very inexpensive | good value for money | repeated text becomes cheaper automatically; key shown only once |
| Local (Ollama) | 0 EUR, only electricity | offline, private, no account, unlimited | tip: Qwen 3.5 2B (~1.5 GB) runs smoothly alongside the game; with tools & vision |
| Custom endpoint | depends on your own endpoint | full freedom | enter base URL, model and key yourself |

Recommendation: you can play longest with local AI (Qwen 3.5 2B, unlimited, 0 EUR) or free in the cloud with NVIDIA NIM (no daily limit), Cloudflare Workers AI (10,000 Neurons/day), or OpenRouter + automatic local fallback in Settings.
Tips to save quota:
• Leave “View screen” (look) off if you do not need it – this saves requests and tokens.
• In the game under Speaks up choose “Only when asked” so the companion does not talk unasked.
• On 429/rate limit wait briefly, switch model or top up credit.
• The budget slider in the game only limits game credits, not your AI provider's tokens.
• Only use official provider pages and never expose your key publicly. The key is stored only in your config.json and never in the log file.

Step 8: Log file – what Wingvox is doing
Here you can always look up what Wingvox is doing. Every entry is also written with a timestamp to wingvox-protokoll.txt next to Wingvox (without API keys). At 1 MB the file is rotated: the old one becomes wingvox-protokoll.alt. The “Open log file” button shows the file. Typical entries are “Connection to game established”, “Request sent to provider … (model …)”, “Response received”, the say action in the game and used tools.

Step 9: Test companion (without starting the game)
In the main window there is a small input field “Test companion” and a button. Type a question and press Enter or the button. Wingvox sends it with a short fixed system prompt (same role as in game operation), but without tools (no look), without a game connection and without a say action. With cloud providers you see answer, duration and approximate tokens/cost; in local mode only the duration. Questions count towards the daily counter.

Step 10: Start automatically
Under “More settings” there is the option “Start automatically when Galaxy Unwritten starts”. Wingvox checks every few seconds whether the game is running, connects automatically and disconnects when the game ends. The status then shows “Automatically connected”; after the game ends Wingvox waits for the next game start. If the option is off, nothing happens.

Step 11: Not working? Check here
The button “Not working? Check here” runs checks in order: Game found?, Key valid? (mini test request), Model/provider reachable?, Local AI running (if local mode)? and Connection to game? Wingvox repairs small problems itself (restart Ollama instance, rebuild connection). At the end it says “Everything ready.” or clearly names the missing step.

New in version 1.1.0:
• Language: top right switches immediately between Deutsch and English. The choice is saved.
• Update notice: if a newer version is available on GitHub, a clear banner appears at the top with “Open download”.
• Plain-language errors: wrong key, rate limit, no internet connection and empty credit are explained clearly.
• OpenRouter daily limit: from 40 requests per day the window shows the remaining free requests; at 50 a notice with a link to top up credit appears.
• Notification area (tray): the X asks once whether Wingvox should minimize to the notification area or exit. The tray icon gives you Open, Start, Stop and Exit.
• Local AI in one click: the button “Set up local AI (free, no account)” confirms the download size, sets everything up and then shows “Local AI is set up” including a model switch to the stronger 8B model with a clear warning.
• Log file: every entry is also written to wingvox-protokoll.txt (without keys, rotated at 1 MB to wingvox-protokoll.alt); “Open log file” shows it.
• Test companion: small input field in the main window tests the provider without the game; questions count towards the daily counter.
• Not working? Check here: automatic checks in order with repair of small problems and a clear statement of what is missing.
• Start automatically: under “Settings” (or at the end of Setup) Wingvox starts the companion automatically as soon as the game is running and disconnects when the game ends.

New: NVIDIA NIM, Qwen 3.5 2B & Comfort Features:
• NVIDIA NIM (free, no daily limit): available in Setup and Settings (~40 requests/min, no credit card, key from build.nvidia.com), with automatic model fallback on 404 errors.
• Qwen 3.5 2B (local, extra light): approx. 1.5 GB with tools & vision, runs smoothly alongside the game.
• Auto local fallback, Extra frugal & Dark Mode: all available in Settings → Game & behavior; Activity tab includes filters and Auto-scroll.
`
