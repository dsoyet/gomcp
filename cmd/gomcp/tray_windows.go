package main

import (
	"github.com/lxn/walk"
	"github.com/lxn/win"
	"unicode/utf16"
)

func (m *manager) toggleTunnel() {
	if m.stopping || m.closing {
		return
	}
	if m.cancel == nil {
		m.enable()
	} else {
		m.disable()
	}
}

func (m *manager) installTray() error {
	icon, err := walk.NewIconFromResourceId(12) // Manifest, application group and nine sizes precede this group.
	if err != nil {
		return err
	}
	m.online = icon
	tray, err := walk.NewNotifyIcon(m.window)
	if err != nil {
		return err
	}
	m.tray = tray
	show := func() {
		h := m.window.Handle()
		if win.IsIconic(h) {
			win.ShowWindow(h, win.SW_RESTORE)
		} else {
			m.window.Show()
		}
		win.SetForegroundWindow(h)
	}
	tray.MouseUp().Attach(func(_, _ int, b walk.MouseButton) {
		if b == walk.LeftButton {
			show()
		}
	})
	m.trayToggle = walk.NewAction()
	for _, item := range []struct {
		a     *walk.Action
		title string
		click func()
	}{
		{walk.NewAction(), "Show Window", show},
		{m.trayToggle, "Enable", m.toggleTunnel},
		{walk.NewAction(), "Exit", func() { m.closing = true; m.window.Close() }},
	} {
		item.a.SetText(item.title)
		item.a.Triggered().Attach(item.click)
		if err := tray.ContextMenu().Actions().Add(item.a); err != nil {
			return err
		}
	}
	m.syncTray()
	return tray.SetVisible(true)
}

func (m *manager) syncTray() {
	if m.tray == nil {
		return
	}
	icon := m.window.Icon()
	if m.state == connected {
		icon = m.online
	}
	m.tray.SetIcon(icon)
	name := displayName(m.selected)
	if name == "" {
		name = "No profile"
	}
	suffix := " - " + m.state
	for len(utf16.Encode([]rune(name+suffix))) > 127 {
		r := []rune(name)
		name = string(r[:len(r)-1])
	}
	m.tray.SetToolTip(name + suffix)
	m.trayToggle.SetText(m.toggle.Text())
	m.trayToggle.SetEnabled(m.toggle.Enabled())
}
