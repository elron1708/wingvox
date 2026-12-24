<p align="center">
  <img src="banner.png" alt="Wingvox – KI-Begleiter für Galaxy Unwritten">
</p>

<h1 align="center">Wingvox</h1>

<p align="center">
  <strong>KI-Begleiter für Galaxy Unwritten (inoffiziell)</strong><br>
  Dein Begleiter im Spiel – mit dem KI-Anbieter deiner Wahl, auch komplett kostenlos.<br>
  Eine einzige .exe, keine Installation, keine Telemetrie.
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Lizenz-GPLv3-blue" alt="Lizenz: GPLv3">
  <img src="https://img.shields.io/badge/Plattform-Windows-lightgrey" alt="Plattform: Windows">
  <img src="https://img.shields.io/badge/Preis-kostenlos-green" alt="Preis: kostenlos">
  <img src="https://img.shields.io/badge/Telemetrie-keine-brightgreen" alt="Telemetrie: keine">
</p>

<p align="center">
  <a href="https://github.com/elron1708/wingvox/releases/latest"><strong>⬇️ Wingvox herunterladen (Release-Seite)</strong></a>
</p>

---

## ✨ Was Wingvox kann

- 🎙️ **Begleiter an Bord holen:** Wingvox verbindet sich mit dem eingebauten MCP-Server von Galaxy Unwritten und lässt deinen KI-Begleiter mitfliegen – er beantwortet Fragen, zeigt dir Stellen und hilft im Spiel.
- 💸 **Token-Spar-Technik:** Das Programm baut sich aus **deiner eigenen** Spiel-Installation ein lokales Nachschlagewerk und schlägt nur nach, wenn es nötig ist. Dazu kommen gekürzte Tool-Ergebnisse, ein verdichteter Verlauf und ein byte-stabiler Anfrage-Anfang fürs Zwischenspeichern (Caching) beim Anbieter – das alles senkt den Verbrauch deutlich.
- 🔇 **Ruhiges Zuhören:** Die Hörschleife nutzt `wait(continuous=true)` statt Dauer-Anfragen. `look` (auf deinen Bildschirm schauen) ist standardmäßig **aus** und wird nur aktiv, wenn du es einschaltest.
- 🏠 **Lokal-Modus ohne Konto:** Auf Wunsch läuft alles komplett auf deinem PC über eine eigene Ollama-Instanz – kein Schlüssel, keine Cloud, keine Kosten.
- 🔑 **Dein Schlüssel bleibt deiner:** Alle Einstellungen und dein API-Schlüssel liegen nur lokal in `config.json` neben der Programmdatei.

## 🔌 Anbieter – du hast die Wahl

| Anbieter | Hinweis |
|---|---|
| **OpenRouter** | ⭐ Empfehlung für Kostenlos-Nutzer: Wingvox nutzt **ausschließlich Gratis-Modelle** und wechselt bei einem Limit automatisch aufs nächste freie Modell |
| **Google Gemini** | Eigener Schlüssel aus dem AI Studio |
| **DeepSeek** | Eigener Schlüssel, mit Prefix-Caching besonders sparsam |
| **OpenAI, Anthropic, Groq, Mistral, Cerebras, Hugging Face, xAI** | Jeweils mit eigenem Schlüssel |
| **OpenCode (Zen/Go)** | Mit deinem OpenCode-Konto |
| **Ollama (lokal)** | Komplett offline auf deinem PC, Einrichtung per Knopfdruck |
| **Eigener Endpunkt** | Jeder OpenAI-kompatible Server |

> ℹ️ Ein Abo-Login (z. B. von ChatGPT oder Claude) funktioniert in fremden Programmen nicht – Wingvox arbeitet deshalb immer mit deinem eigenen API-Schlüssel.

## 🚀 So einfach geht's

1. **Herunterladen:** `Wingvox.exe` von der [Release-Seite](https://github.com/elron1708/wingvox/releases/latest) laden
2. **Starten:** Doppelklick – keine Installation nötig
3. **Assistent folgen:** Anbieter wählen → Schlüssel eintragen → **„Verbindung testen"** → Begleiter-Name vergeben → **Start**
4. **Jederzeit nachlesen:** Die komplette Schritt-für-Schritt-Anleitung ist fest im Programm eingebaut (Knopf **„Anleitung"**) und steht auch in der [ANLEITUNG.md](ANLEITUNG.md)

## 🔒 Verbindungen – wohin gehen Daten?

Wingvox spricht **nur** mit zwei Stellen:

1. **Dem Spiel auf deinem eigenen PC** – über den lokalen MCP-Server im Spielordner (stdio, nur ein lokaler Prozess, kein offener Port, keine Cloud dazwischen)
2. **Dem von dir gewählten KI-Anbieter** – direkt an dessen offizielle Adresse, mit deinem eigenen Schlüssel und deinem eigenen Konto. Im Lokal-Modus stattdessen nur an deine eigene Ollama-Instanz auf `127.0.0.1`

Es gibt **keine Telemetrie, kein Tracking und keine Uploads** an den Autor oder Dritte.

## 🛡️ Virenprüfung

- **VirusTotal-Bericht zur aktuellen Version:** https://www.virustotal.com/gui/file/879e0134d4049903e4b58e50f7d533923edd50d390cae5e6cfa69836ea945929
- **Ergebnis: 2 von 70** Scannern melden einen Verdacht – beide sind reine Maschinen-Lern-Heuristiken (Microsoft „Wacatac.B!ml", Trapmine „Malicious.high.ml.score"), ein bekannter Fehlalarm bei neuen, unsignierten Go-Programmen. Die übrigen 68 Scanner melden „sauber".
- **SHA-256 der Wingvox.exe (v1.0.0):** `879e0134d4049903e4b58e50f7d533923edd50d390cae5e6cfa69836ea945929`
- Der komplette Quellcode liegt offen in diesem Repo – prüfe alles selbst und baue Wingvox bei Bedarf mit der [BUILD.md](BUILD.md) selbst.

## 🛠️ Selbst bauen

Der vollständige Quellcode liegt bei. Wie du daraus Schritt für Schritt deine eigene `Wingvox.exe` baust, steht in der [BUILD.md](BUILD.md).

## ⚖️ Verantwortung und Rechtliches

1. Dieses Programm ist ein inoffizielles, kostenloses Hobby-Projekt. Es steht in keiner Verbindung zum Entwickler von Galaxy Unwritten oder zu den genannten KI-Anbietern und wird von diesen weder unterstuetzt noch empfohlen.
2. Du nutzt das Programm auf eigene Verantwortung und verwendest ausschliesslich deinen eigenen API-Schluessel und dein eigenes Konto beim jeweiligen Anbieter.
3. Es gelten die Nutzungsbedingungen des Spiels und des von dir gewaehlten KI-Anbieters. Bitte lies sie vor der Nutzung und halte sie ein.
4. Alle Kosten und jeder Verbrauch von Guthaben oder Anfragen entstehen auf deinem eigenen Konto und gehen zu deinen Lasten. Der Autor erhaelt davon nichts und erstattet nichts.
5. Das Programm wird ohne jede Gewaehrleistung bereitgestellt (siehe GNU-GPLv3-Lizenz). Der Autor haftet nicht fuer dein Handeln mit dem Programm; gesetzlich zwingende Haftung, zum Beispiel bei Vorsatz, bleibt unberuehrt.

## 📄 Lizenz

Wingvox ist freie/Open-Source-Software unter der **GNU General Public License Version 3 (GPLv3)** (Copyright (c) 2026 Elronidas). Der vollständige Lizenztext liegt in [LICENSE](LICENSE).

> **Hinweis:** Wer Wingvox verändert und weitergibt, muss den Quellcode offen und unter der GNU GPLv3 lassen.

Lizenzen der verwendeten Fremdkomponenten und Modelle stehen in [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md).
