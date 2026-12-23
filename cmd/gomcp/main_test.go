package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func sample() profile {
	p := profile{Version: 1}
	p.Control.URL = "https://api.openai.com"
	p.Control.ID = "tunnel_sdktestaaaaaaaaaaaaaaaaaaaaaaaaa"
	p.Control.Key = "sk-test-only"
	return p
}

func TestProfile(t *testing.T) {
	p := sample()
	for _, dir := range []string{t.TempDir(), t.TempDir()} {
		path := filepath.Join(dir, "测试.yaml")
		if err := save(path, p, false); err != nil {
			t.Fatal(err)
		}
		if save(path, p, false) == nil {
			t.Fatal("overwrote existing file")
		}
		got, err := readProfile(path)
		if err != nil || !reflect.DeepEqual(got, p) {
			t.Fatal("round trip failed", err)
		}
		p = got
		p.MCP.Commands = []command{{"main", "uvx windows-mcp serve"}}
	}
	for _, n := range []string{"../x.yaml", "CON.yaml", "x.yaml:stream.yaml", "x.txt"} {
		if profileName(n) {
			t.Fatal(n)
		}
	}
}

func TestEcho(t *testing.T) {
	a, b := mcp.NewInMemoryTransports()
	ctx := t.Context()
	go echoServer().Run(ctx, a)
	s, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	list, err := s.ListTools(ctx, nil)
	if err != nil || len(list.Tools) != 1 || list.Tools[0].Name != "echo" {
		t.Fatal("unexpected tools", err)
	}
	for _, text := range []string{"  你好\n🌍 ", ""} {
		r, err := s.CallTool(ctx, &mcp.CallToolParams{Name: "echo", Arguments: map[string]string{"text": text}})
		if err != nil || r.IsError || len(r.Content) != 1 || r.Content[0].(*mcp.TextContent).Text != text {
			t.Fatal("echo mismatch", err)
		}
	}
}

func TestTunnel(t *testing.T) {
	p := sample()
	var offline atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+p.Control.Key {
			t.Error("missing auth")
		}
		if strings.HasSuffix(r.URL.Path, "/poll") {
			time.Sleep(20 * time.Millisecond)
			if offline.Load() {
				http.Error(w, p.Control.Key, 401)
				return
			}
			w.WriteHeader(204)
		} else {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"id":"` + p.Control.ID + `","name":"test"}`))
		}
	}))
	defer srv.Close()
	p.Control.URL = srv.URL
	for attempt := range 2 {
		offline.Store(attempt == 0)
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		states := make(chan string, 10)
		go func() { states <- runTunnel(ctx, p, func(s string) { states <- s }) }()
		expect := func(want string) {
			t.Helper()
			select {
			case got := <-states:
				if got != want {
					t.Fatalf("got %s want %s", got, want)
				}
			case <-time.After(12 * time.Second):
				t.Fatal("timeout", want)
			}
		}
		if attempt == 0 {
			expect(retrying)
		}
		offline.Store(false)
		expect(connected)
		offline.Store(true)
		expect(retrying)
		offline.Store(false)
		expect(connected)
		cancel()
		expect(stopped)
	}
}

func TestCommandPolicy(t *testing.T) {
	p := sample()
	for _, cmds := range [][]command{
		{{"main", "one"}, {"main", "two"}}, {{"other", "one"}}, {{"main", " "}}, {{"main", "run " + p.Control.Key}},
	} {
		p.MCP.Commands = cmds
		if p.valid() {
			t.Fatal("accepted invalid commands")
		}
	}
	p.MCP.Commands = []command{{"main", "gomcp-nonexistent-test-command.exe"}}
	if result := runTunnel(t.Context(), p, func(string) {}); !strings.HasPrefix(result, "Error") {
		t.Fatal("missing startup error")
	}
}

func TestRedaction(t *testing.T) {
	var got string
	logErrors(strings.NewReader("failure: local-key Authorization: Bearer hidden\n"), "local-key", func(s string) { got = s })
	if !strings.Contains(got, "failure") || strings.Contains(got, "local-key") || strings.Contains(got, "hidden") {
		t.Fatal("unsafe diagnostic")
	}
}
