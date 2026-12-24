# Optimierungen (Paket D2)

Stand: 24.12.2026 · Wingvox 0.4.0-paketD2

## 1. Direkt eingebaut

| # | Hebel | Was es bringt / spart | Nachweis |
|---|-------|-----------------------|----------|
| 1 | **Anthropic: rollender Prompt-Cache-Bruchpunkt am Gesprächsende** (`internal/provider/anthropic.go`) | Systemtext, Werkzeugliste und der bisherige Verlauf werden bereits als Cache-Prefix markiert; der letzte Text-/Tool-Ergebnis-Block bekommt nun `cache_control: ephemeral`. Bei Folgeaufrufen im Werkzeug-Loop und beim nächsten Spielereignis liest Anthropic den stabilen Prefix aus dem Cache (bis zu 90 % günstigere Eingabe-Tokens für den gecachten Teil; neuer Suffix wird einmalig mit 1,25× geschrieben). Keine Qualitätsänderung. | `go test ./internal/provider` prüft den Cache-Block am Verlauf Ende (`provider_protocol_test.go`). |
| 2 | **GUI-Ticker ruht ohne Begleiter** (`gui_windows.go`) | Der 500-ms-Ticker liest ohne laufenden Controller nicht mehr alle 500 ms Status/Quota/Anbieter neu, sondern wartet nur noch auf das Ticker-Signal und kehrt sofort zurück. Spart unnötige UI-Aktualisierungen/Repaints und HTTP-lose Statusarbeit im Leerlauf (2 Wakeups/s statt UI-Arbeit 2×/s). Sobald ein Controller läuft, wird wie bisher aktualisiert; beim Stoppen gibt es genau einen Abschluss-Refresh. | Windows-Build + Code-Review; Linux-Selbsttest unverändert grün. |
| 3 | **Änderungsbasierte UI-Aktualisierung** (`gui_windows.go`, `internal/companion/companion.go`) | Neues `LogVersion` im Snapshot: Protokoll wird nur noch neu aufgebaut, wenn sich wirklich Einträge geändert haben. Statuszeile, Modell-/Quota-Zeile und Anbieteranzeige werden nur bei geändertem Text/Status neu gesetzt (weniger Text-Recoloring/Repaints, weniger Kopien pro Tick). | `go test ./...`, Selbsttest. |
| 4 | **Konfigurationsdatei atomar mit eindeutiger Temp-Datei** (`internal/config/config.go`) | Kein gemeinsames `.tmp` mehr: parallele Speichervorgänge (z. B. GUI „Speichern“ + OpenRouter-Zähler im Controller) kollidieren nicht mehr und verlieren keine Einstellungen. | Neuer Test `TestSaveParallelUndLesbar` unter `go test -race`-tauglicher Last (16 parallele Schreiber/Leser). |
| 5 | **Messmodus `-leerlauf`** (`main.go`, `internal/selftest/leerlauf.go`, Fake-Server) | Nur bei ausdrücklichem Flag aktiv; verändert den Normalbetrieb nicht. Startet Begleiter am Fake-MCP-Server mit blockierendem `wait` (keine Ereignisse) für die Leerlauf-Messung. | Messung siehe Abschnitt 2. |

Nicht sinnvoll / bewusst nicht eingebaut:
- **OpenRouter-Modellliste**: Die erneute Gratis-Prüfung vor jedem Aufruf bleibt (harte Kostensicherheit aus B2); sie kostet nur lokale CPU, kein Netz und keine Tokens.
- **MCP-Lese-Schleife**: blockiert bereits in `ReadBytes('\n')` (kein Polling, kein Timer); Stderr-Ringpuffer ist begrenzt. Keine Änderung nötig.
- **Ollama**: Thinking aus, `num_predict` 300, `num_ctx` 16384, KV-Cache Q8_0, `keep_alive` 30m und Entladen am Sitzungsende waren bereits eingebaut; keine weiteren sicheren Einsparungen ohne Qualitätsverlust gefunden.
- **DeepSeek / OpenAI / OpenCode**: automatisches Prefix-Caching wird bereits genutzt, weil System-Prompt und Werkzeugliste byte-stabil bleiben; OpenCode-Session-Header gesetzt. Kein zusätzlicher Hebel ohne Anbieter-Risiko.

## 2. Leerlauf-Messung (Linux-Build, VPS)

Szenario: `wingvox-linux -leerlauf`, Begleiter mit Fake-MCP-Server verbunden, Status `wartet` (blockierendes `wait`, keine Ereignisse), 30 Sekunden Messung über `/proc/<pid>/stat` (utime+stime) und `/proc/<pid>/status` (VmRSS), CLK_TCK 100.

| Prozess | CPU-Ticks (30 s) | CPU-Last | RSS Start | RSS Ende |
|---------|------------------|----------|-----------|----------|
| Wingvox (Hauptprozess) | 0 | **0,0000 %** | 9.884 KB (≈ 9,7 MiB) | 9.884 KB (≈ 9,7 MiB) |
| Fake-MCP-Kindprozess (Spiel-Ersatz) | 0 | 0,0000 % | 8.728 KB (≈ 8,5 MiB) | 8.728 KB (≈ 8,5 MiB) |

- Speicher stabil (kein Wachstum in 30 s), keine CPU-Zeit verbraucht, Prozess reagiert auf SIGTERM und beendet sich sauber samt Kindprozess.
- Vorher/nachher: Der headless Leerlaufpfad war schon vor der Performance-Runde blockierend und ohne Timer; die eingebauten Performance-Hebel betreffen die Windows-GUI (Ticker/Repaints) und Anthropic-Tokenkosten, nicht diesen Messpfad. Deshalb ist der Vergleichswert identisch; die Messung des fertigen Linux-Builds ist oben angegeben.

## 3. Vorschläge (riskant/unklar, nicht eingebaut)

| # | Vorschlag | Mögliche Ersparnis | Warum nur Vorschlag |
|---|-----------|--------------------|---------------------|
| 1 | **OpenRouter:** bei Aufrufen `reasoning: {"effort":"low"}` (oder `{"exclude":true}` nur fürs Protokoll) senden | Reasoning-Modelle im Gratis-Pool erzeugen sonst viele unsichtbare Denk-Tokens (teils 50–80 % der Ausgabezeit/-Tokens); `effort: low` kann Latenz und Tokenverbrauch deutlich senken. `exclude` allein spart keine Abrechnung, nur Bandbreite. | Nicht jedes freie Modell unterstützt den Parameter gleich; Qualitätsverlust bei schwierigen Fragen möglich. Erst mit Anbieter-Testmatrix und ggf. Schalter in den Einstellungen einführen. |
| 2 | **Gemini:** `generationConfig.thinkingConfig.thinkingBudget = 0` für Flash-Modelle (nicht für Pro) | Flash-Modelle denken standardmäßig dynamisch mit; Abschalten spart spürbar Ausgabe-Tokens und Latenz bei kurzen Begleiter-Antworten. | Modellabhängig (Pro-Modelle erlauben 0 nicht; künftige Modelle können das Feld anders behandeln). Bräuchte Modell-Erkennung und Fallback bei HTTP 400. |
| 3 | **OpenAI-kompatible Anbieter:** `reasoning_effort: "low"` nur für bekannte Reasoning-Modelle (OpenAI/OpenCode/Groq) | Bei GPT-6-/o-Modellen deutlich weniger Denk-Tokens pro Ereignis. | Viele kompatible Anbieter lehnen unbekannte Felder mit HTTP 400 ab; Modellnamen ändern sich. Nur mit anbieterspezifischer Whitelist sinnvoll. |
| 4 | **Verlauf noch stärker kürzen** (z. B. `VerlaufMaxNachrichten` 12 → 8, `ToolErgebnisMaxZeichen` 400 → 300, Sammelnotiz optional abschalten) | Ca. 20–35 % weniger Eingabe-Tokens pro Ereignis in langen Sitzungen. | Bereits sehr knapp (12 Nachrichten, 400 Zeichen); weiteres Kürzen kann Kontext/Fakten verlieren. Nur als abschaltbarer „Sparmodus“ in den Einstellungen vorstellbar. |
| 5 | **OpenRouter:** Modelle ohne Werkzeug-/Temperatur-Unterstützung schneller aussortieren bzw. Reasoning-Modelle im Gratis-Pool nachrangig sortieren | Weniger 429-/Fehlversuche und schnellere Antworten im Gratis-Betrieb; mittelbar weniger Token-Verbrauch durch Fehlrunden. | Auswahlheuristik kann für bestimmte Nutzer das beste Modell verdrängen; aktuelle Filterung ist bewusst konservativ und getestet. |

Fazit: Über die eingebauten Punkte hinaus wurde kein weiterer **sicher** und ohne Qualitäts-/Kompatibilitätsrisiko umsetzbarer Spar-Hebel gefunden; die sinnvollen Kandidaten stehen als Vorschläge oben.
