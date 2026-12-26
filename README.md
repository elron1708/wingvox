# Wingvox

**KI-Begleiter für Galaxy Unwritten (inoffiziell)**

Wingvox ist ein kostenloses, inoffizielles Hobby-Programm für Windows: ein kleiner Begleiter, der dir während des Spielens Fragen zu Galaxy Unwritten beantwortet, dir Stellen zeigt und auf Wunsch auf deinen Bildschirm schaut. Das Programm verbindet sich dafür direkt mit dem KI-Anbieter deiner Wahl (mit deinem eigenen Schlüssel) oder läuft komplett lokal mit Ollama auf deinem PC.


## Besatzung einrichten (Entwicklungsstand)

1. Im Spiel unter **AI companions** bis zu acht Begleiter einladen.
2. Unter **Einrichtung** Anbieter, gegebenenfalls Schlüssel und den ersten Namen eintragen.
3. Unter **Besatzung** die weiteren Namen genau wie im Spiel eintragen. Unbenutzte Plätze leer lassen.
4. **Start** verbindet die Crew. Unter **Protokoll** steht der Name vor jeder Meldung. Zum Ändern der Crew zuerst **Stopp** drücken.

Jeder Begleiter hat einen eigenen Verlauf und eine eigene MCP-Verbindung. Alle teilen sich ein Modell. Die Crew fragt es nacheinander an. Mehr aktive Begleiter können Wartezeiten und Kosten erhöhen. Wingvox begrenzt OpenRouter auf 50 Chatversuche pro Kalendertag und Konfiguration, einschließlich Tests und Ausweichmodellen. Nur eine Wingvox-Instanz pro Konfiguration verwenden. Für andere Anbieter gilt diese Sperre nicht.

Windows schützt gespeicherte API-Schlüssel beim nächsten Speichern mit DPAPI für das aktuelle Benutzerkonto. Auf einem anderen PC den Schlüssel neu einrichten. Bei aktivierter Bildschirmfreigabe können alle Begleiter Spielbilder an den gewählten Anbieter senden. Dafür ist ein bildfähiges Modell nötig.

**English** — Invite up to eight companions in the game. Enter the first name in Setup and the remaining names in Crew. Leave unused slots blank. Start and Stop control the whole group. Sessions share one model and a local OpenRouter cap of 50 chat attempts per day. Screenshot sharing applies to the whole crew.

## Neu in v1.5.2

**Deutsch**

- **Neue Befehle:** Wingvox fragt das Spiel vor jedem Befehl, was das genannte Schiff gerade kann, und gibt das der lokalen KI mit. Damit soll deine Crew auch Module reparieren und tauschen und treibende Container einsammeln.
- **Übersichtlicher:** Die Brücke zeigt auf einen Blick, ob Spiel, KI und Crew bereit sind. Jeder Begleiter hat eine eigene Farbe, im Orbit und im Funk, und unter dem Namen steht, was er gerade tut.
- **Leichter zu bedienen:** Drei Schriftgrößen, größere Knöpfe, stärkere Kontraste. Alles geht auch nur mit der Tastatur und mit Vorleseprogrammen. „Etwas klappt nicht?“ hilft jetzt auch, während die Crew verbunden ist.
- **Die lokale KI versteht mehr:** „Schick sie zur Reparatur“, „Der Jäger soll angreifen“, „Alle außer Kestrel folgen mir“, verschriebene Namen, Verbote und Bedingungen. Mit „Merk dir …“ behält deine Crew etwas für den ganzen Abend.
- **Lernt aus deinen Korrekturen (lokale KI):** Sagst du „Nein, die sollen handeln“, merkt sich Wingvox, was du mit dem Satz davor gemeint hast, auch nach einem Neustart. Das steht nur auf deinem PC in `gelernt.json`. „Vergiss, was du gelernt hast“ löscht es wieder.
- **Weniger Last neben dem Spiel:** Animationen ruhen, sobald das Spiel vorn ist, und das Fenster zeichnet nur neu, was sich ändert.
- **Crew mit Stimme:** Wingvox zeigt dir, dass deine Begleiter im Spiel laut sprechen können, und wo du das einschaltest.

**English**

- **Learns from your corrections (local AI):** say “No, they should trade” and Wingvox remembers what you meant by the sentence before, even after a restart. It is kept only on your PC in `gelernt.json`. “Forget what you learned” deletes it.
- **New orders:** before every order Wingvox asks the game what the named ship can do right now and passes that on to the local AI. This is meant to let your crew repair and swap modules and collect floating containers.
- **Clearer:** the bridge shows at a glance whether game, AI and crew are ready. Every companion has a colour of its own, in orbit and on the radio, and the name tells you what they are doing.
- **Easier to use:** three text sizes, larger buttons, stronger contrast. Everything also works with the keyboard alone and with screen readers. “Something not working?” now helps while the crew is connected, too.
- **The local AI understands more:** “Send her to repair”, “The fighter should attack”, “Everyone except Kestrel follow me”, misspelled names, prohibitions and conditions. With “Remember …” your crew keeps something in mind for the whole evening.
- **Less load next to the game:** animations rest while the game is in front, and the window only redraws what has changed.
- **A voice for your crew:** Wingvox points out that companions can speak aloud in the game and where to turn it on.

## Neu in v1.5.1

**Deutsch**

- **Lokale KI viel schneller:** Ab 8 GB Grafikspeicher läuft sie auf der Grafikkarte statt auf dem Prozessor. Bestehende Installationen stellt Wingvox einmalig um. Empfohlen ist jetzt Qwen3 4B (2,5 GB). Bei weniger als 8 GB ist die kostenlose Anmeldung besser.
- **Kein Abbruch mehr bei langsamen Antworten:** Braucht die lokale KI zu lange, springt ein eingerichteter Dienst ein oder die Crew bleibt an Bord und versucht es gleich noch einmal.
- **Bestes Modell finden:** Unter KI, lokale KI, stellt ein Knopf allen geladenen Modellen dieselben 15 Funkaufgaben, misst Treffer und Tempo auf deinem PC und stellt das beste ein.
- **Befehle kommen an:** Wingvox erkennt, ob du befiehlst, fragst oder dich bedankst, und hilft der lokalen KI dabei. Leere Zusagen, falsche und vergessene Schiffe werden abgefangen, Bestätigungen bleiben kurz.
- Zur Auswahl stehen nur noch Modelle, die zum Spiel passen. Überholte sieht nur, wer sie schon geladen hat.

**English**

- **Local AI is much faster:** with 8 GB of video memory or more it runs on the graphics card instead of the processor. Existing installations are switched once. Qwen3 4B (2.5 GB) is now recommended. Below 8 GB, signing in for free is better.
- **Slow answers no longer end the session:** if the local AI takes too long, a connected service steps in, or the crew stays on board and tries again shortly.
- **Find the best model:** one button under AI, local AI, gives every downloaded model the same 15 radio tasks, measures accuracy and speed on your PC and selects the best one.
- **Orders get through:** Wingvox recognises whether you give an order, ask a question or say thanks, and guides the local AI. Empty promises, wrong ships and forgotten ships are caught, and confirmations stay short.
- Only models that suit the game are offered. Outdated ones appear only if you already have them.

## Neu in v1.5.0

**Deutsch**

- **Start in vier Schritten:** Es steht immer nur ein Schritt da. Wingvox merkt selbst, ob das Spiel läuft und wen du eingeladen hast, und verbindet sich danach jedes Mal von allein. „Etwas klappt nicht?“ sagt dir, was fehlt.
- **KI verbinden ohne Technik:** „Kostenlos anmelden“ öffnet OpenRouter im Browser, der Schlüssel kommt von selbst zurück. Bei NVIDIA genügt es, den Schlüssel auf der Webseite zu kopieren. Lokal reicht ein Klick auf „Herunterladen“.
- **Stundenlang spielen:** Kostenlose Tageskontingente werden über rund vier Stunden eingeteilt, Fragen des Spielers haben Vorrang. Macht ein Dienst Pause, springt der nächste eingerichtete Dienst oder das lokale Modell ein. Aussetzer beenden die Sitzung nicht mehr.
- **Lokal arbeitet wie die Cloud:** gleiche Werkzeuge, gleiche Rolle, gleiche Ereignisse. Wingvox sieht vorher nach, merkt sich Schiffe und Befehle, prüft Eingaben und achtet darauf, dass auf eine Zusage der Befehl folgt. Neu wählbar ist Qwen4 35B für PCs mit 64 GB Arbeitsspeicher.
- **Alle KI-Dienste durchgesehen:** Bei OpenAI, Claude, Gemini, DeepSeek, Mistral und NVIDIA sind die Anfragen an die aktuellen Schnittstellen angepasst. Doppelte Anfragen, die das Kontingent halbierten, gibt es nicht mehr.
- **Spielwissen:** Fragen auf Deutsch finden jetzt den passenden Abschnitt im englischen Handbuch des Spiels. Einmal Nachgeschlagenes bleibt auf deinem PC gespeichert.
- **Funkdisziplin:** keine Hilfsangebote wie „Kann ich dir helfen?“, keine Wiederholungen, kein endloses Hin und Her zwischen Begleitern. Einstellbar mit „Nur auf Anfrage“, „Selten“ (Standard) und „Gesprächig“.
- **Neue Oberfläche** im eigenen Programmfenster, auf Wunsch mit großer Schrift. Das klassische Fenster bleibt unter Einstellungen erreichbar.

**English**

- **Four steps to get going:** you only ever see one step. Wingvox notices whether the game is running and whom you invited, and connects by itself from then on. “Something not working?” tells you what is missing.
- **Connect an AI without the tech:** “Sign in for free” opens OpenRouter in your browser and the key returns by itself. For NVIDIA, copying the key on their web page is enough. Local takes one click on “Download”.
- **Play for hours:** free daily allowances are spread over about four hours, and the player's questions come first. If one service pauses, the next one you set up or the local model takes over. Outages no longer end the session.
- **Local works like the cloud:** same tools, same role, same events. Wingvox looks things up first, remembers ships and orders, checks inputs and makes sure a promise is followed by the order. Qwen4 35B is available for PCs with 64 GB of RAM.
- **All AI services reviewed:** requests to OpenAI, Claude, Gemini, DeepSeek, Mistral and NVIDIA now match the current interfaces. Duplicate requests that halved the allowance are gone.
- **Game knowledge:** questions in German now find the right section of the English in-game handbook. Anything looked up once stays on your PC.
- **Radio discipline:** no offers such as “Can I help you?”, no repetition, no endless chatter between companions. Choose “Only when asked”, “Rarely” (default) or “Talkative”.
- **New interface** in its own program window, with larger text if you like. The classic window stays available under Settings.

Vorschau der Oberfläche ohne Spiel und Windows: `go run ./tools/uidemo`

## Patch v1.2.1

**Deutsch:** Bugfix- und Performance-Runde, Spiel-Bilder werden vor dem Senden auf max. 1024 px verkleinert und als JPEG komprimiert, OpenRouter-Pool nur noch mit Modellen mit Bilderkennung (Vision), und ein neues Onboarding-Fenster führt beim ersten Start durch die Einrichtung. Details im [Release v1.2.1](https://github.com/elron1708/wingvox/releases/tag/v1.2.1).

**English:** Bug-fix and performance round, game images are downscaled to max. 1024 px and JPEG-compressed before sending, the OpenRouter pool now only contains vision-capable models, and a new onboarding window guides you through setup on first start. Details in the [v1.2.1 release](https://github.com/elron1708/wingvox/releases/tag/v1.2.1).

## Patch v1.2.0

**Deutsch:** Automatisches Selbst-Update mit SHA-256-Prüfsumme aus dem Release, sicherem Tausch über `Wingvox.exe.alt`, Rückrollung bei Fehlern, Startmeldung nach der Aktualisierung und neuem Schalter **Automatische Updates** in den Einstellungen. Details im [Release v1.2.0](https://github.com/elron1708/wingvox/releases/tag/v1.2.0).

**English:** Automatic self-update with SHA-256 checksum from the release, safe swap via `Wingvox.exe.alt`, rollback on errors, a startup notice after updating, and a new **Automatic updates** switch in the settings. Details in the [v1.2.0 release](https://github.com/elron1708/wingvox/releases/tag/v1.2.0).

## Neu in v1.2.0: Selbst-Update

**Deutsch:** Wingvox aktualisiert sich ab jetzt selbst: Beim Start wird geprueft, ob eine neuere Version vorliegt; sie wird dann automatisch heruntergeladen, per SHA-256-Pruefsumme verifiziert und sicher ausgetauscht (mit automatischer Rueckrollung bei Fehlern). In den Einstellungen abschaltbar. Details im [Release v1.2.0](https://github.com/elron1708/wingvox/releases/tag/v1.2.0).

**English:** Wingvox now updates itself: at startup it checks for a newer version, downloads it automatically, verifies the SHA-256 checksum and swaps itself safely (with automatic rollback on errors). Can be switched off in the settings. Details in the [v1.2.0 release](https://github.com/elron1708/wingvox/releases/tag/v1.2.0).

## Patch v1.1.1

**Deutsch:** Bis zu 8 Begleiter-Sitzungen gleichzeitig, neu organisierte Windows-Oberflaeche und technische Korrekturen an Anbieter-, MCP- und Ollama-Anbindung (aus dem Branch wingvox-crew-fixes). Versionsnummer durchgaengig auf 1.1.1 angehoben. Details im [Release v1.1.1](https://github.com/elron1708/wingvox/releases/tag/v1.1.1).

**English:** Up to 8 companion sessions at once, a reorganized Windows UI and technical corrections to provider, MCP and Ollama handling (from the wingvox-crew-fixes branch). Version bumped consistently to 1.1.1. Details in the [v1.1.1 release](https://github.com/elron1708/wingvox/releases/tag/v1.1.1).

## Neu in v1.1.0 / What's new in v1.1.0

🇬🇧 **English version below ↓**

**Deutsch:** Der Windows-Startabsturz der v1.0.0 ist behoben (Fehlerbehandlung, Start-Protokoll `startup.log`, sichtbarer Fehlerdialog) – verifiziert durch einen automatischen Starttest auf einem echten Windows-System (GitHub Actions). Außerdem neu: Update-Hinweis, Fehler in Klartext, OpenRouter-Limit-Warnung, Tray-Symbol, Deutsch/English umschaltbar, ausführliche Anleitung zu lokaler KI + Anbieter-Tipps, Aktivitäten-Protokoll, lokale KI per Ein-Klick inkl. Modell-Tweaks, Auto-Start mit dem Spiel, Test-Chat, Erste-Hilfe-Knopf, Ein-Klick-Start wie zuletzt und ein modernes, aufgeräumtes Fenster. Alle Details im [Release v1.1.0](https://github.com/elron1708/wingvox/releases/tag/v1.1.0).

**English:** The Windows startup crash of v1.0.0 is fixed (error handling, `startup.log`, visible error dialog) – verified by an automated startup test on a real Windows system (GitHub Actions). Also new: update notice, plain-language errors, OpenRouter limit warning, tray icon, German/English switching, detailed guide to local AI + provider tips, activity log, one-click local AI including model tweaks, auto-start with the game, test chat, first-aid button, one-click start like last time, and a modern, tidy window. Full details in the [v1.1.0 release](https://github.com/elron1708/wingvox/releases/tag/v1.1.0).

## Was Wingvox ist und was es tut

- Verbindet sich mit dem eingebauten MCP-Server des Spiels auf deinem PC (kein offener Port, keine Cloud dazwischen).
- Nimmt den von dir gewählten KI-Anbieter mit **deinem eigenen API-Schlüssel** als Gehirn.
- Hat das Spiel-Handbuch eingebaut und schlägt nur nach, wenn es nötig ist – das spart viele Tokens.
- Hört mit `wait(continuous=true)` zu, statt dauernd neue Anfragen zu schicken.
- Hat `look` (Bildschirm ansehen) standardmäßig **aus** – nur wenn du es einschaltest.
- Bietet einen 1-Klick-Lokal-Modus mit eigener Ollama-Instanz (kein Konto, kein Schlüssel, keine Kosten). Ollama und die Modelle liegen im Unterordner `KI` neben der Wingvox.exe. In einem OneDrive-Ordner oder ohne Schreibrecht bleiben sie im Windows-Benutzerordner.
- Speichert alle Einstellungen und deinen Schlüssel nur lokal in `config.json` neben der Programmdatei.

## Verbindungen – wohin gehen Daten?

Wingvox spricht **nur** mit zwei Stellen:

1. **Dem Spiel auf deinem eigenen PC** – über den lokalen MCP-Server im Spielordner (stdio, also nur ein lokaler Kindprozess, kein Netzwerk).
2. **Dem von dir gewählten KI-Anbieter** – direkt an dessen offizielle Adresse, mit deinem eigenen API-Schlüssel und deinem eigenen Konto. Im Lokal-Modus stattdessen nur an deine eigene Ollama-Instanz auf `127.0.0.1`.

Es gibt **keine Telemetrie, kein Tracking und keine Uploads** an den Autor oder Dritte. Dein Schlüssel bleibt auf deinem PC.

## Download und Bauen

- **Download:** Die fertige `Wingvox.exe` liegt bei den GitHub-Releases dieses Projekts (einfach herunterladen und per Doppelklick starten, keine Installation nötig).
- **Selbst bauen:** Der vollständige Quellcode liegt bei. Wie du daraus `Wingvox.exe` baust, steht Schritt für Schritt in [BUILD.md](BUILD.md).
- **Bedienung:** Eine einfache Anleitung für Einsteiger steht in [ANLEITUNG.md](ANLEITUNG.md).

## Windows-Warnungen (SmartScreen und Defender)

Wingvox ist ein kostenloses, unsigniertes Hobby-Projekt. Die Release-EXE enthält saubere Windows-Versionsinformationen und wird in der Release-Prüfsumme (`pruefsumme.txt` bzw. `.sha256` beim Release) veröffentlicht; vergleiche die SHA-256 nach dem Download. Windows SmartScreen kann bei unsignierten Programmen trotzdem eine Warnung anzeigen – diese verschwindet ohne gültige Codesignatur nicht garantiert. Schalte Defender oder andere Sicherheitsfunktionen niemals ab und trage keine Ausnahmen ein. Falls Defender einen Fehlalarm meldet, melde ihn bitte bei Microsoft; die Prüfsumme und der vollständige Quellcode helfen beim Nachprüfen.

## Startprotokoll und Diagnose

Wingvox schreibt früh und dauerhaft nach `%LOCALAPPDATA%\WingVox\startup.log` (falls nicht beschreibbar, in einen Ausweichpfad unter `%TEMP%`). Fehler landen zusätzlich in `wingvox-fehler.txt` neben der Programmdatei. Mit `Wingvox.exe -diagnose` werden ausführliche Startschritte protokolliert; API-Schlüssel und Tokens werden vor dem Schreiben entfernt. Bei einem Startfehler erscheint ein sichtbarer Fehlerdialog. Bitte beim Melden eines Problems die `startup.log` beilegen (vorher auf Schlüssel prüfen).

## Verantwortung und Rechtliches

1. Dieses Programm ist ein inoffizielles, kostenloses Hobby-Projekt. Es steht in keiner Verbindung zum Entwickler von Galaxy Unwritten oder zu den genannten KI-Anbietern und wird von diesen weder unterstuetzt noch empfohlen.
2. Du nutzt das Programm auf eigene Verantwortung und verwendest ausschliesslich deinen eigenen API-Schluessel und dein eigenes Konto beim jeweiligen Anbieter.
3. Es gelten die Nutzungsbedingungen des Spiels und des von dir gewaehlten KI-Anbieters. Bitte lies sie vor der Nutzung und halte sie ein.
4. Alle Kosten und jeder Verbrauch von Guthaben oder Anfragen entstehen auf deinem eigenen Konto und gehen zu deinen Lasten. Der Autor erhaelt davon nichts und erstattet nichts.
5. Das Programm wird ohne jede Gewaehrleistung bereitgestellt (siehe GNU-GPLv3-Lizenz). Der Autor haftet nicht fuer dein Handeln mit dem Programm; gesetzlich zwingende Haftung, zum Beispiel bei Vorsatz, bleibt unberuehrt.

## Lizenz

Wingvox ist freie/Open-Source-Software unter der **GNU General Public License Version 3 (GPLv3)** (Copyright (c) 2026 Elronidas). Der vollständige Lizenztext liegt in [LICENSE](LICENSE).

> **Hinweis:** Wer Wingvox verändert und weitergibt, muss den Quellcode offen und unter der GNU GPLv3 lassen.

Lizenzen der verwendeten Fremdkomponenten und Modelle stehen in [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md).

---

## English (short overview)

Wingvox is a free, unofficial hobby companion for **Galaxy Unwritten** on Windows. It connects to the game's built-in local MCP server and to the AI provider you choose with **your own API key**, or runs completely locally with Ollama. There is no telemetry and no upload to the author; your key stays local in `config.json`.

- **Interface language:** select Deutsch or English right at the top of the window; the manual and all UI texts switch immediately.
- **Updates:** Wingvox checks once at startup for a newer GitHub release. With automatic updates enabled (default), it downloads `Wingvox.exe` and `pruefsumme.txt`, verifies the SHA-256 checksum, swaps the running exe via `Wingvox.exe.alt` and restarts itself; failures roll back and are shown in plain text. The switch is in the settings. If disabled, a visible notice with a download button remains. Offline means no message and no delay.
- **Free limits:** with OpenRouter the window warns from 40 requests per day how many free requests are left; at 50 it shows the daily-limit notice and a link to top up credit.
- **Plain-language errors:** invalid key, rate limit, missing internet connection and empty balance are shown as clear messages with a concrete next step; the technical original text appears below in small type.
- **Tray:** closing the window asks once whether to minimize to the notification area or quit. Your choice can be remembered; the tray menu offers Open, Start, Stop and Quit.
- **Full English manual:** [ANLEITUNG-EN.md](ANLEITUNG-EN.md)
- **Startup log:** `%LOCALAPPDATA%\WingVox\startup.log` (fallback under `%TEMP%`), errors also in `wingvox-fehler.txt` next to the exe; `-diagnose` adds detailed startup steps; secrets are redacted. A visible error dialog appears on startup failures.
- **SmartScreen / Defender:** this is a free unsigned hobby build. Clean Windows version info is embedded and the SHA-256 is published with each release, but SmartScreen may still warn without a code signature. Never disable Defender or add exclusions; report false positives to Microsoft.

Wingvox is licensed under the **GNU General Public License Version 3 (GPLv3)** (Copyright (c) 2026 Elronidas, see [LICENSE](LICENSE)).
