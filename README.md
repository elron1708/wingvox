# Wingvox

**KI-Begleiter für Galaxy Unwritten (inoffiziell)**

Wingvox ist ein kostenloses, inoffizielles Hobby-Programm für Windows: ein kleiner Begleiter, der dir während des Spielens Fragen zu Galaxy Unwritten beantwortet, dir Stellen zeigt und auf Wunsch auf deinen Bildschirm schaut. Das Programm verbindet sich dafür direkt mit dem KI-Anbieter deiner Wahl (mit deinem eigenen Schlüssel) oder läuft komplett lokal mit Ollama auf deinem PC.

## Was Wingvox ist und was es tut

- Verbindet sich mit dem eingebauten MCP-Server des Spiels auf deinem PC (kein offener Port, keine Cloud dazwischen).
- Nimmt den von dir gewählten KI-Anbieter mit **deinem eigenen API-Schlüssel** als Gehirn.
- Hat das Spiel-Handbuch eingebaut und schlägt nur nach, wenn es nötig ist – das spart viele Tokens.
- Hört mit `wait(continuous=true)` zu, statt dauernd neue Anfragen zu schicken.
- Hat `look` (Bildschirm ansehen) standardmäßig **aus** – nur wenn du es einschaltest.
- Bietet einen 1-Klick-Lokal-Modus mit eigener Ollama-Instanz (kein Konto, kein Schlüssel, keine Kosten).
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

## Verantwortung und Rechtliches

1. Dieses Programm ist ein inoffizielles, kostenloses Hobby-Projekt. Es steht in keiner Verbindung zum Entwickler von Galaxy Unwritten oder zu den genannten KI-Anbietern und wird von diesen weder unterstuetzt noch empfohlen.
2. Du nutzt das Programm auf eigene Verantwortung und verwendest ausschliesslich deinen eigenen API-Schluessel und dein eigenes Konto beim jeweiligen Anbieter.
3. Es gelten die Nutzungsbedingungen des Spiels und des von dir gewaehlten KI-Anbieters. Bitte lies sie vor der Nutzung und halte sie ein.
4. Alle Kosten und jeder Verbrauch von Guthaben oder Anfragen entstehen auf deinem eigenen Konto und gehen zu deinen Lasten. Der Autor erhaelt davon nichts und erstattet nichts.
5. Das Programm wird ohne jede Gewaehrleistung bereitgestellt (siehe PolyForm-Noncommercial-Lizenz). Der Autor haftet nicht fuer dein Handeln mit dem Programm; gesetzlich zwingende Haftung, zum Beispiel bei Vorsatz, bleibt unberuehrt.

## Lizenz

Wingvox steht unter der **PolyForm Noncommercial License 1.0.0** (Required Notice: Copyright (c) 2026 Elronidas). Der vollständige Lizenztext liegt in [LICENSE](LICENSE).

> **Ehrlich gesagt:** Der Quellcode ist offen einsehbar und für alle kostenlos nutzbar. Es ist aber **keine OSI-Open-Source-Lizenz**, weil die PolyForm-Lizenz die kommerzielle Nutzung ausschließt.

Lizenzen der verwendeten Fremdkomponenten und Modelle stehen in [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md).
