package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const startupRunKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const startupValueName = "gomcp"

func acquireInstance() (windows.Handle, bool, error) {
	name, _ := windows.UTF16PtrFromString(`Local\gomcp.desktop.manager`)
	handle, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		windows.CloseHandle(handle)
		return 0, true, nil
	}
	return handle, false, err
}

func releaseInstance(handle windows.Handle) {
	windows.CloseHandle(handle)
}

func showExistingWindow() {
	// Match Walk's main window class and the application's title.
	class, _ := windows.UTF16PtrFromString(`\o/ Walk_MainWindow_Class \o/`)
	title, _ := windows.UTF16PtrFromString("gomcp")
	for i := 0; i < 40; i++ {
		if hwnd := win.FindWindow(class, title); hwnd != 0 {
			win.ShowWindow(hwnd, win.SW_RESTORE)
			win.SetForegroundWindow(hwnd)
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func stableStartupExecutable(exe string) string {
	// Scoop may launch an executable from a version directory. Prefer the
	// current junction when it resolves to the same installed file.
	dir := filepath.Dir(exe)
	app := filepath.Dir(dir)
	if !strings.EqualFold(filepath.Base(app), "gomcp") ||
		!strings.EqualFold(filepath.Base(filepath.Dir(app)), "apps") {
		return exe
	}
	current := filepath.Join(app, "current", filepath.Base(exe))
	a, err := os.Stat(exe)
	if err != nil {
		return exe
	}
	b, err := os.Stat(current)
	if err == nil && os.SameFile(a, b) {
		return current
	}
	return exe
}

func startupCommand(exe string) string {
	return `"` + stableStartupExecutable(exe) + `" --startup`
}

func registerLoginStartup() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	// Do not register temporary Go builds or test executables.
	if !strings.EqualFold(filepath.Base(exe), "gomcp.exe") {
		return nil
	}
	if rel, err := filepath.Rel(os.TempDir(), exe); err == nil &&
		rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil
	}

	key, _, err := registry.CreateKey(registry.CURRENT_USER, startupRunKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	command := startupCommand(exe)
	old, _, err := key.GetStringValue(startupValueName)
	if err == nil && old == command {
		// Leave the user's Windows Startup Apps enabled/disabled choice alone.
		return nil
	}
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return key.SetStringValue(startupValueName, command)
}
