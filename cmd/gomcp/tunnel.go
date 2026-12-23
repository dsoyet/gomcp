package main

import (
	"bytes"
	"context"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	tunnel "github.com/openai/tunnel-client"
)

const (
	stopped    = "Stopped"
	connecting = "Connecting"
	connected  = "Connected"
	retrying   = "Error (poll failed, reconnecting)"
	failed     = "Error (check profile and network)"
)

func echoServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "gomcp", Version: "1.0.0"}, nil)
	type input struct {
		Text string `json:"text"`
	}
	mcp.AddTool(s, &mcp.Tool{Name: "echo", Description: "Return the supplied text unchanged."}, func(_ context.Context, _ *mcp.CallToolRequest, in input) (*mcp.CallToolResult, any, error) {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: in.Text}}}, nil, nil
	})
	return s
}

// Ready closes only once. Observe the pinned SDK's poller events for later outages.
// Never forward payloads, headers or raw diagnostics to the UI.
type pollMonitor struct {
	mu             sync.Mutex
	ready, offline bool
	report         func(string)
}

func (m *pollMonitor) Write(b []byte) (int, error) {
	down := bytes.Contains(b, []byte(`msg="poll failed; backing off"`)) || bytes.Contains(b, []byte(`msg="poll timed out; backing off"`))
	if down || bytes.Contains(b, []byte(`msg="poller recovered; polling operational"`)) {
		m.mu.Lock()
		if m.offline != down {
			m.offline = down
			if down {
				m.report(retrying)
			} else if m.ready {
				m.report(connected)
			}
		}
		m.mu.Unlock()
	}
	return len(b), nil
}

func runTunnel(ctx context.Context, p profile, report func(string)) (result string) {
	var b mcp.Transport
	var done chan struct{}
	var failure <-chan struct{}
	if p.command() != "" {
		s, err := startExternal(p, report)
		if err != nil {
			return "Error (cannot start MCP server)"
		}
		defer s.stop()
		b = s
		failure = s.failure
	} else {
		a, peer := mcp.NewInMemoryTransports()
		b = peer
		serverCtx, cancel := context.WithCancel(ctx)
		done = make(chan struct{})
		go func() { defer close(done); _ = echoServer().Run(serverCtx, a) }()
		defer func() { cancel(); <-done }()
	}
	monitor := &pollMonitor{report: report}
	c := p.Control
	client, err := tunnel.New(tunnel.Config{ControlPlaneBaseURL: c.URL, TunnelID: c.ID, APIKey: c.Key, LogWriter: monitor}, b)
	if err != nil {
		return failed
	}

	if err = client.Start(ctx); err != nil {
		if ctx.Err() != nil {
			return stopped
		}
		return failed
	}
	defer func() {
		shutdown, end := context.WithTimeout(context.Background(), 5*time.Second)
		defer end()
		if client.Stop(shutdown) != nil {
			result = "Error (shutdown failed)"
		}
	}()
	ready := client.Ready()
	for {
		select {
		case <-ready:
			ready = nil
			monitor.mu.Lock()
			monitor.ready = true
			if !monitor.offline {
				report(connected)
			}
			monitor.mu.Unlock()
		case <-ctx.Done():
			return stopped
		case <-client.Done():
			if ctx.Err() != nil {
				return stopped
			}
			return failed
		case <-failure:
			if ctx.Err() != nil {
				return stopped
			}
			return "Error (MCP server exited or communication failed)"
		case <-done:
			if ctx.Err() != nil {
				return stopped
			}
			return failed
		}
	}
}
