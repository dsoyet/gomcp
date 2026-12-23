package main

import (
	"context"
	"encoding/json"
	mock "github.com/openai/tunnel-client/testsupport/mocktunnelservice"
	"os"
	"strings"
	"testing"
	"time"
)

func windowsMCPCommand() string {
	if cmd := os.Getenv("GOMCP_WINDOWS_MCP_COMMAND"); cmd != "" {
		return cmd
	}
	return "uvx windows-mcp serve"
}

func TestWindowsMCP(t *testing.T) {
	if os.Getenv("GOMCP_WINDOWS_MCP") != "1" {
		t.Skip("requires uvx and Windows-MCP")
	}
	p := sample()
	p.MCP.Commands = []command{{"main", windowsMCPCommand()}}
	received := make(chan bool, 1)
	command := mock.CommandResponse{
		Command: mock.NewCommand("list-test", json.RawMessage(`{"jsonrpc":"2.0","id":"1","method":"tools/list","params":{}}`), nil),
		ExpectedResponses: []mock.ExpectedResponse{{RequestID: "list-test", Assert: func(tb testing.TB, r mock.ReceivedResponse) {
			var v struct {
				Result struct{ Tools []struct{ Name string } }
			}
			ok := r.ResponseCode == 200 && json.Unmarshal(r.JSONResponse, &v) == nil && len(v.Result.Tools) > 0
			for _, tool := range v.Result.Tools {
				if tool.Name == "echo" {
					ok = false
				}
			}
			received <- ok
		}}},
	}
	call := mock.CommandResponse{
		Command: mock.NewCommand("call-test", json.RawMessage(`{"jsonrpc":"2.0","id":"2","method":"tools/call","params":{"name":"DisplayInventory","arguments":{}}}`), nil),
		ExpectedResponses: []mock.ExpectedResponse{{RequestID: "call-test", Assert: func(tb testing.TB, r mock.ReceivedResponse) {
			var v struct {
				Result struct {
					Content []json.RawMessage
					IsError bool
				}
			}
			received <- r.ResponseCode == 200 && json.Unmarshal(r.JSONResponse, &v) == nil && !v.Result.IsError && len(v.Result.Content) > 0
		}}},
	}
	cp := mock.NewMockTunnelService(mock.WithAPIKey(p.Control.Key), mock.WithTunnelID(p.Control.ID), mock.WithInitializationPhaseCommandsWithoutSessionHeaders(), mock.WithCommandResponses(command, call))
	cp.Start(t)
	p.Control.URL = cp.BaseURL().String()
	ctx, cancel := context.WithTimeout(t.Context(), 70*time.Second)
	defer cancel()
	done := make(chan string, 1)
	go func() { done <- runTunnel(ctx, p, func(string) {}) }()
	for range 2 {
		select {
		case ok := <-received:
			if !ok {
				t.Error("invalid MCP response")
			}
		case <-ctx.Done():
			t.Fatal("no MCP response")
		}
	}
	if path := os.Getenv("GOMCP_EXPECT_INSTRUCTIONS"); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		prefix := strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
		var init struct{ Result struct{ Instructions string } }
		responses := cp.ReceivedResponses(mock.ResponseMatchAll)
		if prefix == "" || len(responses) == 0 || json.Unmarshal(responses[0].JSONResponse, &init) != nil ||
			!strings.HasPrefix(init.Result.Instructions, prefix+"\n\nUse Windows-MCP to see and operate") {
			t.Error("missing custom or original Windows-MCP instructions")
		}
	}
	cancel()
	if s := <-done; s != stopped {
		t.Error(s)
	}
}
