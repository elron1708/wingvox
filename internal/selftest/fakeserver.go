// Package selftest enthaelt den Linux-Selbsttest mit Fake-Spielordner und
// einem kleinen Test-MCP-Server (stdio, JSON-RPC 2.0).
package selftest

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// FakeServer spricht MCP ueber stdin/stdout. Nur fuer Tests und den Selbsttest.
func FakeServer(in io.Reader, out io.Writer) error {
	leser := bufio.NewReaderSize(in, 64*1024)
	schreibe := func(v any) error {
		daten, err := json.Marshal(v)
		if err != nil {
			return err
		}
		_, err = out.Write(append(daten, '\n'))
		return err
	}

	for {
		zeile, err := leser.ReadBytes('\n')
		zeile = []byte(strings.TrimSpace(string(zeile)))
		if len(zeile) > 0 {
			var nachricht struct {
				JSONRPC string          `json:"jsonrpc"`
				ID      json.RawMessage `json:"id"`
				Method  string          `json:"method"`
				Params  json.RawMessage `json:"params"`
			}
			if json.Unmarshal(zeile, &nachricht) == nil && nachricht.Method != "" {
				hatID := len(nachricht.ID) > 0 && string(nachricht.ID) != "null"
				if !hatID {
					// Benachrichtigung vom Client (z. B. notifications/initialized).
					if nachricht.Method == "notifications/initialized" {
						_ = schreibe(map[string]any{
							"jsonrpc": "2.0",
							"method":  "notifications/message",
							"params":  map[string]any{"level": "info", "data": "Fake-Server bereit"},
						})
					}
				} else {
					antwort := map[string]any{"jsonrpc": "2.0", "id": nachricht.ID}
					switch nachricht.Method {
					case "initialize":
						pv := "2025-06-18"
						var p struct {
							ProtocolVersion string `json:"protocolVersion"`
						}
						if json.Unmarshal(nachricht.Params, &p) == nil && p.ProtocolVersion != "" {
							pv = p.ProtocolVersion
						}
						antwort["result"] = map[string]any{
							"protocolVersion": pv,
							"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
							"serverInfo":      map[string]any{"name": "fake-echo", "version": "1.0.0"},
						}
					case "ping":
						antwort["result"] = map[string]any{}
					case "tools/list":
						antwort["result"] = map[string]any{"tools": fakeTools()}
					case "tools/call":
						antwort["result"] = fakeCall(nachricht.Params)
					default:
						antwort["error"] = map[string]any{"code": -32601, "message": "Methode nicht gefunden: " + nachricht.Method}
					}
					if err := schreibe(antwort); err != nil {
						return err
					}
				}
			}
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

func fakeTools() []map[string]any {
	textSchema := func(beschreibung string) map[string]any {
		return map[string]any{
			"type":       "object",
			"properties": map[string]any{"text": map[string]any{"type": "string", "description": beschreibung}},
		}
	}
	return []map[string]any{
		{"name": "echo", "description": "Gibt Text und Testumgebung zurueck.", "inputSchema": textSchema("Text zum Zurueckgeben")},
		{"name": "say", "description": "Sagt etwas im Spiel.", "inputSchema": textSchema("Was gesagt wird")},
		{"name": "wait", "description": "Wartet auf das naechste Ereignis.", "inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"continuous": map[string]any{"type": "boolean"},
				"seconds":    map[string]any{"type": "number"},
			},
		}},
		{"name": "pilots", "description": "Listet Begleiter.", "inputSchema": map[string]any{"type": "object"}},
		{"name": "take_pilot", "description": "Nimmt einen Begleiter.", "inputSchema": map[string]any{
			"type":       "object",
			"properties": map[string]any{"pilot": map[string]any{"type": "string"}},
		}},
		{"name": "look", "description": "Sieht sich den Bildschirm an.", "inputSchema": textSchema("Frage")},
		{"name": "handbook", "description": "Liest im Handbuch.", "inputSchema": textSchema("Thema")},
		{"name": "show", "description": "Zeigt eine Stelle.", "inputSchema": textSchema("Ziel")},
	}
}

func fakeCall(params json.RawMessage) map[string]any {
	var p struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	_ = json.Unmarshal(params, &p)
	text := func(s string) map[string]any {
		return map[string]any{"content": []map[string]any{{"type": "text", "text": s}}}
	}
	argText := func() string {
		if p.Arguments == nil {
			return ""
		}
		if v, ok := p.Arguments["text"]; ok {
			return fmt.Sprint(v)
		}
		if v, ok := p.Arguments["pilot"]; ok {
			return fmt.Sprint(v)
		}
		return ""
	}
	switch p.Name {
	case "echo":
		return text("echo:" + argText() + "|env:" + os.Getenv("GALAXY_TEST_ENV") + "|args:" + strings.Join(os.Args[1:], " "))
	case "say":
		return text("gesagt:" + argText())
	case "wait":
		if os.Getenv("GALAXY_FAKE_WAIT_IDLE") == "1" {
			// Messmodus: blockiert wie das echte Spiel bis zum naechsten Ereignis.
			// Der Client beendet den Prozess beim Schliessen hart.
			time.Sleep(10 * time.Minute)
			return text("ereignis:spaet")
		}
		return text("ereignis:ruhe")
	case "pilots":
		return text("piloten:Spar")
	case "take_pilot":
		return text("pilot:" + argText())
	case "look":
		return text("bild:test")
	case "handbook":
		return text("handbuch:test")
	case "show":
		return text("zeige:test")
	}
	return map[string]any{"isError": true, "content": []map[string]any{{"type": "text", "text": "unbekanntes Werkzeug: " + p.Name}}}
}
