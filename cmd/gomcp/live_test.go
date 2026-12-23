package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestLive(t *testing.T) {
	if os.Getenv("GOMCP_LIVE") != "1" {
		t.Skip()
	}
	p, err := readProfile("../../CS64.yaml")
	if err != nil || p.Control.URL != "https://api.openai.com" {
		t.Fatal("check local test profile")
	}
	p.MCP.Commands = nil
	for i := range 3 {
		if i == 2 {
			p.MCP.Commands = []command{{"main", "uvx windows-mcp serve"}}
		}
		ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
		done := make(chan string, 1)
		ready := make(chan bool, 1)
		go func() {
			done <- runTunnel(ctx, p, func(s string) {
				if strings.Contains(s, p.Control.Key) {
					t.Error("credential leak")
				}
				if s == connected {
					select {
					case ready <- true:
					default:
					}
				}
			})
		}()
		select {
		case <-ready:
			t.Log("connected", i)
		case s := <-done:
			cancel()
			t.Fatal(s)
		case <-ctx.Done():
			cancel()
			t.Fatal("connection timeout")
		}
		time.Sleep(2 * time.Second)
		cancel()
		if s := <-done; s != stopped {
			t.Fatal(s)
		}
	}
}
