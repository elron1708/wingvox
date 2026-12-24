// Package mcp ist ein schlanker MCP-Client (Model Context Protocol) fuer
// stdio-Server. Er spricht JSON-RPC 2.0 ueber stdin/stdout eines Kind-Prozesses.
// Nur Go-Standardbibliothek.
package mcp

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Tool beschreibt ein Werkzeug, das der Server ueber tools/list meldet.
type Tool struct {
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
	Annotations json.RawMessage `json:"annotations,omitempty"`
}

// Content ist ein Teil einer Werkzeug-Antwort (meist type "text").
type Content struct {
	Type     string          `json:"type"`
	Text     string          `json:"text,omitempty"`
	Data     string          `json:"data,omitempty"`
	MimeType string          `json:"mimeType,omitempty"`
	URI      string          `json:"uri,omitempty"`
	Raw      json.RawMessage `json:"-"`
}

// ToolResult ist das Ergebnis eines tools/call-Aufrufs.
type ToolResult struct {
	Content           []Content       `json:"content,omitempty"`
	StructuredContent json.RawMessage `json:"structuredContent,omitempty"`
	IsError           bool            `json:"isError,omitempty"`
}

// Text fasst alle Text-Teile einer Werkzeug-Antwort zu einem String zusammen.
func (r *ToolResult) Text() string {
	if r == nil {
		return ""
	}
	var teile []string
	for _, c := range r.Content {
		switch c.Type {
		case "text", "":
			if c.Text != "" {
				teile = append(teile, c.Text)
			}
		case "resource":
			if c.Text != "" {
				teile = append(teile, c.Text)
			}
		default:
			if c.Text != "" {
				teile = append(teile, c.Text)
			}
		}
	}
	if len(teile) == 0 && len(r.StructuredContent) > 0 && string(r.StructuredContent) != "null" {
		return string(r.StructuredContent)
	}
	if len(teile) == 0 {
		for _, c := range r.Content {
			if c.Type == "image" {
				return "Bild empfangen (kein Text)."
			}
		}
	}
	return strings.Join(teile, "\n")
}

// RPCError ist ein JSON-RPC-Fehler des Servers.
type RPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *RPCError) Error() string {
	if e == nil {
		return ""
	}
	if len(e.Data) > 0 && string(e.Data) != "null" {
		return fmt.Sprintf("Server-Fehler %d: %s (%s)", e.Code, e.Message, string(e.Data))
	}
	return fmt.Sprintf("Server-Fehler %d: %s", e.Code, e.Message)
}

// InitializeResult ist die Antwort des Servers auf initialize.
type InitializeResult struct {
	ProtocolVersion string          `json:"protocolVersion"`
	Capabilities    json.RawMessage `json:"capabilities,omitempty"`
	ServerInfo      struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"serverInfo"`
	Instructions string `json:"instructions,omitempty"`
}

// ParseToolResult liest eine tools/call-Antwort tolerant ein. Manche Server
// liefern statt {content:[...]} direkt ein Objekt oder eine Liste von Text-Teilen.
func ParseToolResult(raw json.RawMessage) (*ToolResult, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return &ToolResult{}, nil
	}
	var res ToolResult
	if err := json.Unmarshal(raw, &res); err == nil {
		// Inhalt tolerant nachlesen, falls Content-Felder anders heissen.
		var lose map[string]json.RawMessage
		if json.Unmarshal(raw, &lose) == nil {
			if _, ok := lose["content"]; !ok {
				if txt, ok := lose["text"]; ok {
					var s string
					if json.Unmarshal(txt, &s) == nil {
						res.Content = append(res.Content, Content{Type: "text", Text: s})
					}
				}
			}
		}
		if len(res.Content) == 0 && len(res.StructuredContent) == 0 && !res.IsError && !strings.Contains(string(raw), `"content"`) {
			res.StructuredContent = raw
		}
		return &res, nil
	}
	// Fallback: reiner Text oder Liste von Text-Teilen.
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return &ToolResult{Content: []Content{{Type: "text", Text: s}}}, nil
	}
	var anyList []any
	if json.Unmarshal(raw, &anyList) == nil {
		out := &ToolResult{}
		for _, item := range anyList {
			switch v := item.(type) {
			case string:
				out.Content = append(out.Content, Content{Type: "text", Text: v})
			case map[string]any:
				if t, ok := v["text"].(string); ok {
					out.Content = append(out.Content, Content{Type: "text", Text: t})
				}
			}
		}
		return out, nil
	}
	return &ToolResult{StructuredContent: raw}, nil
}
