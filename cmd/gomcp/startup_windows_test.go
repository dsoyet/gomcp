package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStartupCommandQuotesExecutable(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "folder with spaces", "gomcp.exe")
	if got, want := startupCommand(exe), `"`+exe+`" --startup`; got != want {
		t.Fatalf("startup command = %q, want %q", got, want)
	}
}

func TestStartupCommandPrefersScoopCurrent(t *testing.T) {
	app := filepath.Join(t.TempDir(), "apps", "gomcp")
	exe := filepath.Join(app, "0.1.0", "gomcp.exe")
	current := filepath.Join(app, "current", "gomcp.exe")
	for _, dir := range []string{filepath.Dir(exe), filepath.Dir(current)} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(exe, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(exe, current); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	if got := stableStartupExecutable(exe); got != current {
		t.Fatalf("startup executable = %q, want %q", got, current)
	}
	if err := os.Remove(current); err != nil {
		t.Fatal(err)
	}
	if got := stableStartupExecutable(exe); got != exe {
		t.Fatalf("startup executable without current = %q, want %q", got, exe)
	}
}
