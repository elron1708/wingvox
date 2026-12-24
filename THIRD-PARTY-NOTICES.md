# Third-Party Notices

Wingvox selbst steht unter der PolyForm Noncommercial License 1.0.0 (siehe [LICENSE](LICENSE)). Im Projekt und zur Laufzeit werden folgende fremde Komponenten verwendet:

## Eingebundene Bibliotheken

| Komponente | Verwendung | Lizenz |
| --- | --- | --- |
| Go (Standardbibliothek und Toolchain) | Programmiersprache und Standardbibliothek | BSD-3-Clause |
| github.com/lxn/walk | Native Windows-Oberfläche | MIT |
| github.com/lxn/win | Windows-API-Anbindung (Abhängigkeit von walk) | BSD-3-Clause |
| github.com/akavel/rsrc | Einbetten von Icon und Manifest als `.syso` (nur beim Bauen) | MIT |
| gopkg.in/Knetic/govaluate.v3 | Ausdrucks-Auswertung (Abhängigkeit von walk) | MIT |
| golang.org/x/sys | Systemaufrufe (Abhängigkeit von walk) | BSD-3-Clause |

## Laufzeit-Programm (nur wenn der Nutzer es installiert)

| Komponente | Verwendung | Lizenz |
| --- | --- | --- |
| Ollama | Lokal-Modus: wird vom Nutzer selbst installiert und als eigene Instanz des Programms gestartet; nicht mit Wingvox gebündelt | MIT |

## Modelle (nur Laufzeit-Downloads im Lokal-Modus)

| Modell | Verwendung | Lizenz |
| --- | --- | --- |
| Qwen (Qwen3.5 4B, Qwen3 8B) | Wird bei Bedarf von Ollama heruntergeladen; nicht mit Wingvox gebündelt | Apache-2.0 |
| Phi-4-mini | Alternative für den Lokal-Modus, wird bei Bedarf von Ollama heruntergeladen; nicht mit Wingvox gebündelt | MIT |

Alle im Projekt verwendeten Lizenzen sind freizügige Lizenzen (MIT, BSD, Apache-2.0). Die Lizenz des Programms selbst ist davon unberührt.
