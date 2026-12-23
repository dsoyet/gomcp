package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestAutoConnect(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "profiles")
	load := func() autoConnect {
		t.Helper()
		m := manager{dir: dir}
		if err := m.loadAutoConnect(); err != nil {
			t.Fatal(err)
		}
		return m.auto
	}
	p := sample()
	m := manager{dir: dir}
	if load().Name != "" {
		t.Fatal("automatic connection enabled by default")
	}
	for _, name := range []string{"A.yaml", "B.yaml"} {
		if err := m.setAutoConnect(authorization(name, p)); err != nil {
			t.Fatal(err)
		}
	}
	a := load()
	if !a.matches("B.yaml", p) || a.matches("A.yaml", p) {
		t.Fatal("expected only the last selected profile")
	}
	data, err := os.ReadFile(m.autoPath())
	if err != nil || bytes.Contains(data, []byte(p.Control.Key)) {
		t.Fatal("expected a readable setting without the API key")
	}
	p.MCP.Commands = []command{{"main", "other-server"}}
	if a.matches("B.yaml", p) {
		t.Fatal("changed command inherited authorization")
	}
	if err := m.setAutoConnect(autoConnect{}); err != nil {
		t.Fatal(err)
	}
	if load().Name != "" {
		t.Fatal("authorization survived removal")
	}
}
