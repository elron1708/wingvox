package mcp

import "testing"

func TestNonText(t *testing.T) {
	for _, s := range []string{`{"speed":7}`, `{"content":[{"type":"image","data":"AAAA"}]}`} {
		r, e := ParseToolResult([]byte(s))
		if e != nil || r.Text() == "" {
			t.Fatal(s, e)
		}
	}
}
