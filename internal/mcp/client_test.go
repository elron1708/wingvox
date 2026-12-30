package mcp

import (
	"bufio"
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestLieZeileBegrenzt(t *testing.T) {
	br := bufio.NewReaderSize(strings.NewReader("eins\r\nzwei\n"), 16)
	for _, want := range []string{"eins", "zwei"} {
		got, err := liesZeileBegrenzt(br, 100)
		if err != nil || string(got) != want {
			t.Fatalf("liesZeileBegrenzt=%q err=%v, erwartet %q", got, err, want)
		}
	}
	br = bufio.NewReader(strings.NewReader(strings.Repeat("x", 200)))
	if _, err := liesZeileBegrenzt(br, 32); err == nil {
		t.Fatal("zu lange Zeile wurde akzeptiert")
	}
}

func TestCloseIdempotentUndUmgebung(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cfg := Config{
		Command: os.Args[0],
		Args:    []string{"-test.run=TestMCPHelper", "--"},
		Env:     map[string]string{"GO_WANT_MCP_HELPER": "1", "PATH": "a", "path": "b"},
	}
	c, err := Start(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_ = c.Close()
		_ = c.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("doppeltes Close blockierte")
	}
	if _, err := c.request(ctx, "ping", nil); err == nil {
		t.Fatal("Request nach Close lieferte keinen Fehler")
	}
}

func TestMCPHelper(t *testing.T) {
	if os.Getenv("GO_WANT_MCP_HELPER") != "1" {
		return
	}
	// PATH/path dupliziert: Start muss auch unter Windows funktionieren.
	if strings.ToLower(os.Getenv("PATH")) == "" && strings.ToLower(os.Getenv("Path")) == "" {
		os.Exit(3)
	}
	select {}
}
