# Third-Party Notices

Wingvox selbst ist freie/Open-Source-Software unter der GNU GPLv3 (siehe [LICENSE](LICENSE)). Im Projekt und zur Laufzeit werden folgende fremde Komponenten verwendet:

Die vollständigen Lizenztexte mit allen Copyright-Hinweisen stehen in [LIZENZEN.txt](internal/webui/seite/LIZENZEN.txt). Die Datei steckt auch in der Wingvox.exe (Einstellungen → „Lizenzen ansehen“) und liegt nach der Installation neben dem Programm. Nach einer Änderung an `go.mod`: `go run ./tools/lizenzen`.

## Eingebundene Bibliotheken

| Komponente | Verwendung | Lizenz |
| --- | --- | --- |
| Go (Standardbibliothek und Toolchain) | Programmiersprache und Standardbibliothek | BSD-3-Clause |
| github.com/lxn/walk | Native Windows-Oberfläche | BSD-3-Clause |
| github.com/lxn/win | Windows-API-Anbindung (Abhängigkeit von walk) | BSD-3-Clause |
| github.com/akavel/rsrc | Einbetten von Icon und Manifest als `.syso` (nur beim Bauen); `tools/mkwinres/rsrcwrite.go` ist daraus abgeleitet | MIT, Copyright (c) 2013-2017 The rsrc Authors |
| gopkg.in/Knetic/govaluate.v3 | Ausdrucks-Auswertung (Abhängigkeit von walk) | MIT |
| golang.org/x/sys | Systemaufrufe (Abhängigkeit von walk) | BSD-3-Clause |
| github.com/wailsapp/go-webview2 | Einbettung der Windows-Komponente WebView2 in das eigene Fenster | MIT, Teil `webviewloader` ISC |
| github.com/jchv/go-winloader | Abhängigkeit von go-webview2 (nicht im Programm benutzt) | ISC |
| Wingvox Funk, verkleinerte und umbenannte Fassung von Saira Semi Condensed (The Saira Project Authors) | Schrift der neuen Oberfläche, eingebettet; Lizenztext in `internal/webui/seite/SCHRIFT-OFL.txt` | SIL OFL 1.1 |
| [Squadron](https://github.com/iladin/galaxy-unwritten-squadron) | Nicht eingebunden; daraus abgeleitet sind die Abläufe in `internal/companion/auftragsflug.go`, `rueckkehr.go` und der Gesprächspartner in `crew.go` | MIT, Copyright (c) 2026 iladin |

## Programme zur Laufzeit

| Komponente | Verwendung | Lizenz |
| --- | --- | --- |
| Ollama | Lokal-Modus: wird auf Knopfdruck des Nutzers unverändert von der offiziellen Release-Seite https://github.com/ollama/ollama geladen und als eigene Instanz gestartet; nicht mit Wingvox gebündelt | MIT, Copyright (c) Ollama |
| llama.cpp (Fassung b13842) | Nur für Qwen4 auf PCs mit wenig Arbeitsspeicher: wird nach Bestätigung des Nutzers unverändert von der offiziellen Release-Seite https://github.com/ggml-org/llama.cpp geladen und als eigener Prozess gestartet; nicht mit Wingvox gebündelt. Die CUDA-Dateien von NVIDIA kommen dabei aus dem geladenen Ollama | MIT, Copyright (c) 2023-2026 The ggml authors; enthält LLVM OpenMP (Apache-2.0 mit LLVM-Ausnahme) |
| Microsoft WebView2 | Zeigt die Oberfläche an; Teil von Windows, nicht mit Wingvox gebündelt | Lizenz von Microsoft |

## Modelle (nur Laufzeit-Downloads im Lokal-Modus)

| Modell | Verwendung | Lizenz |
| --- | --- | --- |
| NVIDIA Nemotron 3.5 Bolt E4B | Wird auf Knopfdruck von Ollama unverändert von https://huggingface.co/lmstudio-community geladen; nicht mit Wingvox gebündelt. Aufbauend auf Google Gemma 4 (Apache-2.0) | [OpenMDW-1.1](https://openmdw.ai/license/1-1/) |
| NVIDIA Nemotron 3.5 Lightning 30B | Wird auf Knopfdruck von Ollama in der verkleinerten Fassung (IQ4_NL) von https://huggingface.co/bartowski geladen; nicht mit Wingvox gebündelt | [OpenMDW-1.1](https://openmdw.ai/license/1-1/) |
| Google Gemma 4 12B | Wird auf Knopfdruck von Ollama unverändert (QAT, Q4_0) von https://huggingface.co/google geladen; nicht mit Wingvox gebündelt | [Apache-2.0](https://www.apache.org/licenses/LICENSE-2.0) |
| NVIDIA Nemotron 3.5 Bolt E2B | Wird auf Knopfdruck von Ollama in der verkleinerten Fassung (i1-Q4_K_M) von https://huggingface.co/mradermacher geladen; nicht mit Wingvox gebündelt. Aufbauend auf Google Gemma 4 (Apache-2.0) | [OpenMDW-1.1](https://openmdw.ai/license/1-1/) |
| Qwen (Qwen3 4B, Qwen3.5 4B) | Wird auf Knopfdruck von Ollama unverändert von https://huggingface.co/lmstudio-community geladen; nicht mit Wingvox gebündelt | Apache-2.0 |
| Qwen4 35B-A3B | Wird auf Knopfdruck in der verkleinerten Fassung (UD-IQ2_XXS) von https://huggingface.co/unsloth geladen; nicht mit Wingvox gebündelt. Läuft mit dem Programm llama-server aus Ollama (MIT) | [Apache-2.0](https://www.apache.org/licenses/LICENSE-2.0) |
| Qwen3 8B, Qwen3.5 2B, Qwen4 35B-A3B (Q4_K_M) (Apache-2.0) und Phi-4-mini (MIT) | Lädt Wingvox nicht mehr herunter; werden nur weiter benutzt, wenn sie schon auf dem PC liegen | siehe links |

Alle im Projekt verwendeten Lizenzen sind freizügige Lizenzen (MIT, BSD, ISC, Apache-2.0, OpenMDW-1.1, für die Schrift SIL OFL). Die Lizenz des Programms selbst ist davon unberührt.
