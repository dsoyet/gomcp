package main

import (
	"context"
	"encoding/json"
	mock "github.com/openai/tunnel-client/testsupport/mocktunnelservice"
	"testing"
	"time"
)

func TestForward(t *testing.T) {
	p := sample()
	received := make(chan bool, 1)
	command := mock.CommandResponse{
		Command: mock.NewCommand("echo-test", json.RawMessage(`{"jsonrpc":"2.0","id":"1","method":"tools/call","params":{"name":"echo","arguments":{"text":"  中文\n🌍 "}}}`), nil),
		ExpectedResponses: []mock.ExpectedResponse{{RequestID: "echo-test", Assert: func(tb testing.TB, r mock.ReceivedResponse) {
			var v struct {
				Result struct{ Content []struct{ Text string } }
			}
			received <- r.ResponseCode == 200 && json.Unmarshal(r.JSONResponse, &v) == nil && len(v.Result.Content) == 1 && v.Result.Content[0].Text == "  中文\n🌍 "
		}}},
	}
	cp := mock.NewMockTunnelService(mock.WithAPIKey(p.Control.Key), mock.WithTunnelID(p.Control.ID), mock.WithInitializationPhaseCommandsWithoutSessionHeaders(), mock.WithCommandResponses(command))
	cp.Start(t)
	p.Control.URL = cp.BaseURL().String()
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	done := make(chan string, 1)
	go func() { done <- runTunnel(ctx, p, func(string) {}) }()
	select {
	case ok := <-received:
		if !ok {
			t.Error("invalid echo response")
		}
	case <-ctx.Done():
		t.Error("no echo response")
	}
	cancel()
	if s := <-done; s != stopped {
		t.Error(s)
	}
}
