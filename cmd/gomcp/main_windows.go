//go:generate go run ../../tools/genicon assets/gomcp.ico assets/connected.ico
//go:generate go tool rsrc -arch amd64 -manifest assets/gomcp.manifest -ico assets/gomcp.ico,assets/connected.ico -o gomcp_windows_amd64.syso

package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/lxn/walk"
	d "github.com/lxn/walk/declarative"
)

type manager struct {
	auto                                         autoConnect
	autoCheck                                    *walk.CheckBox
	current                                      profile
	tray                                         *walk.NotifyIcon
	online                                       *walk.Icon
	trayToggle                                   *walk.Action
	window                                       *walk.MainWindow
	list                                         *walk.ListBox
	name, status                                 *walk.Label
	url, id, key, cmd                            *walk.Label
	add, edit, remove, importBtn, export, toggle *walk.PushButton
	log                                          *walk.TextEdit
	dir, selected, state                         string
	names                                        []string
	cancel                                       context.CancelFunc
	done                                         chan struct{}
	stopping, closing                            bool
}

func alert(owner walk.Form, msg string) {
	walk.MsgBox(owner, "gomcp", msg, walk.MsgBoxIconWarning)
}

func (m *manager) path() string { return filepath.Join(m.dir, m.selected) }

func (m *manager) refresh(name string) {
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		alert(m.window, "Cannot read profiles folder.")
		return
	}
	names := []string{}
	for _, e := range entries {
		if e.Type().IsRegular() && profileName(e.Name()) {
			names = append(names, e.Name())
		}
	}
	m.names = names
	labels := make([]string, len(names))
	for i, n := range names {
		labels[i] = displayName(n)
	}
	m.list.SetModel(labels)
	i := slices.Index(names, name)
	if i < 0 && len(names) > 0 {
		i = 0
	}
	m.list.SetCurrentIndex(i)
	m.selectProfile()
}

func (m *manager) selectProfile() {
	i := m.list.CurrentIndex()
	m.selected = ""
	title := "Add or import a profile"
	var p profile
	if i >= 0 && i < len(m.names) {
		m.selected = m.names[i]
		title = displayName(m.selected)
		var err error
		p, err = readProfile(m.path())
		if err != nil {
			title += " (invalid profile)"
		}
	}
	m.current = p
	m.autoCheck.SetEnabled(p.valid())
	m.autoCheck.SetChecked(m.auto.matches(m.selected, p))
	m.name.SetText(title)
	m.url.SetText(p.Control.URL)
	m.id.SetText(p.Control.ID)
	mask := ""
	if p.Control.Key != "" {
		mask = "••••••••"
	}
	m.key.SetText(mask)
	if p.command() == "" && mask != "" {
		m.cmd.SetText("Built-in echo")
	} else {
		m.cmd.SetText(p.command())
	}
	for _, label := range []*walk.Label{m.name, m.url, m.id, m.cmd} {
		label.SetToolTipText(label.Text())
	}
	m.setState(stopped, false)
}

func (m *manager) appendLog(line string) {
	if len(m.log.Text()) > 32000 {
		m.log.SetText("")
	}
	m.log.AppendText(time.Now().Format("15:04:05") + "    " + line + "\r\n")
}

func (m *manager) setState(state string, record bool) {
	if record && state != m.state {
		m.appendLog(state)
	}
	m.state = state
	m.status.SetText(state)
	m.status.SetTextColor(stateColor(state))
	m.list.Invalidate()
	idle := m.cancel == nil
	valid := m.id.Text() != ""
	m.list.SetEnabled(idle)
	m.add.SetEnabled(idle)
	m.importBtn.SetEnabled(idle)
	m.edit.SetEnabled(idle && valid)
	m.remove.SetEnabled(idle && m.selected != "")
	m.export.SetEnabled(valid)
	if idle {
		m.toggle.SetText("Enable")
	} else {
		m.toggle.SetText("Disable")
	}
	m.toggle.SetEnabled(!m.stopping && (!idle || valid))
	m.syncTray()
}

func (m *manager) enable() {
	if m.cancel != nil {
		return
	}
	p, err := readProfile(m.path())
	if err != nil {
		alert(m.window, err.Error())
		return
	}
	if p.Control != m.current.Control || p.command() != m.current.command() {
		m.selectProfile()
		alert(m.window, "The profile changed on disk. Review it before enabling.")
		return
	}
	m.start(p)
}

func (m *manager) start(p profile) {
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	done := make(chan struct{})
	m.done = done
	m.setState(connecting, true)
	go func() {
		defer close(done)
		result := runTunnel(ctx, p, func(s string) {
			m.window.Synchronize(func() {
				if m.done == done && !m.stopping {
					if strings.HasPrefix(s, "MCP: ") {
						m.appendLog(s)
					} else {
						m.setState(s, true)
					}
				}
			})
		})
		cancel()
		m.window.Synchronize(func() {
			m.cancel = nil
			m.done = nil
			m.stopping = false
			m.setState(result, true)
			if m.closing {
				m.window.Close()
			}
		})
	}()
}

func (m *manager) disable() {
	if m.cancel != nil {
		m.stopping = true
		m.setState("Stopping", true)
		m.cancel()
	}
}

func (m *manager) editor(edit bool) {
	var dlg *walk.Dialog
	var ok, cancel *walk.PushButton
	var name, url, id, key, cmd *walk.LineEdit
	title := "Add profile"
	p := profile{Version: 1}
	p.Control.URL = "https://api.openai.com"
	filename := ""
	if edit {
		title = "Edit profile"
		filename = m.selected
		var err error
		p, err = readProfile(m.path())
		if err != nil {
			alert(m.window, err.Error())
			return
		}
	}
	commit := func() {
		n := strings.TrimSpace(name.Text())
		if edit {
			n = filename
		} else if !strings.EqualFold(filepath.Ext(n), ".yaml") && !strings.EqualFold(filepath.Ext(n), ".yml") {
			n += ".yaml"
		}
		if !profileName(n) {
			alert(dlg, "Enter a valid profile filename.")
			return
		}
		p.Control.URL = strings.TrimSpace(url.Text())
		p.Control.ID = strings.TrimSpace(id.Text())
		p.Control.Key = strings.TrimSpace(key.Text())
		p.MCP.Commands = nil
		if c := strings.TrimSpace(cmd.Text()); c != "" {
			p.MCP.Commands = []command{{"main", c}}
		}
		if !p.valid() {
			alert(dlg, invalid.Error())
			return
		}
		if edit && !m.auto.matches(n, p) && !m.revokeAutoConnect(n) {
			return
		}
		if err := save(filepath.Join(m.dir, n), p, edit); err != nil {
			alert(dlg, "Cannot save profile. Check for duplicate names and folder permissions.")
			return
		}
		filename = n
		dlg.Accept()
	}
	err := (d.Dialog{AssignTo: &dlg, Icon: m.window.Icon(), Title: title, DefaultButton: &ok, CancelButton: &cancel, MinSize: d.Size{Width: 510}, Layout: d.VBox{}, Children: []d.Widget{
		d.Label{Text: "Profile name"}, d.LineEdit{AssignTo: &name, Text: displayName(filename), ReadOnly: edit},
		d.Label{Text: "Control plane URL"}, d.LineEdit{AssignTo: &url, Text: p.Control.URL},
		d.Label{Text: "Tunnel ID"}, d.LineEdit{AssignTo: &id, Text: p.Control.ID},
		d.Label{Text: "Runtime API Key"}, d.LineEdit{AssignTo: &key, PasswordMode: true, Text: p.Control.Key},
		d.Label{Text: "MCP Command (optional, leave blank for built-in echo)"}, d.LineEdit{AssignTo: &cmd, Text: p.command()},
		d.Label{Text: "The key is stored in plain text in the local YAML file."},
		d.Composite{Layout: d.HBox{MarginsZero: true}, Children: []d.Widget{
			d.HSpacer{}, d.PushButton{AssignTo: &ok, Text: "Save", OnClicked: commit}, d.PushButton{AssignTo: &cancel, Text: "Cancel", OnClicked: func() { dlg.Cancel() }},
		}},
	}}).Create(m.window)
	if err != nil {
		alert(m.window, "Cannot open profile editor.")
		return
	}
	watchTheme(dlg, nil)
	if dlg.Run() == walk.DlgCmdOK {
		m.refresh(filename)
	}
}

func (m *manager) transfer(export bool) {
	fd := walk.FileDialog{Filter: "YAML (*.yaml, *.yml)|*.yaml;*.yml"}
	var ok bool
	var err error
	if export {
		fd.Title = "Export profile (includes plaintext API key)"
		fd.FilePath = m.selected
		ok, err = fd.ShowSave(m.window)
	} else {
		fd.Title = "Import profile"
		ok, err = fd.ShowOpen(m.window)
	}
	if err != nil {
		alert(m.window, "Cannot open file dialog.")
		return
	}
	if !ok {
		return
	}
	src, dst := fd.FilePath, filepath.Join(m.dir, filepath.Base(fd.FilePath))
	if export {
		src, dst = m.path(), fd.FilePath
		if filepath.Ext(dst) == "" {
			dst += ".yaml"
		}
		if strings.EqualFold(filepath.Dir(dst), m.dir) {
			alert(m.window, "Export outside the profiles folder.")
			return
		}
	}
	if !profileName(filepath.Base(dst)) {
		alert(m.window, "Choose a .yaml or .yml file.")
		return
	}
	p, err := readProfile(src)
	if err != nil {
		alert(m.window, err.Error())
		return
	}
	_, err = os.Stat(dst)
	replace := err == nil
	if replace && walk.MsgBox(m.window, "Confirm overwrite", "Replace the existing file?", walk.MsgBoxYesNo|walk.MsgBoxIconWarning|walk.MsgBoxDefButton2) != walk.DlgCmdYes {
		return
	}
	if !export && !m.revokeAutoConnect(filepath.Base(dst)) {
		return
	}
	if err = save(dst, p, replace); err != nil {
		alert(m.window, "Cannot write profile.")
		return
	}
	if !export {
		m.refresh(filepath.Base(dst))
	}
}

func (m *manager) deleteProfile() {
	if walk.MsgBox(m.window, "Delete profile", "Delete "+m.selected+"?", walk.MsgBoxYesNo|walk.MsgBoxIconWarning|walk.MsgBoxDefButton2) != walk.DlgCmdYes {
		return
	}
	if !m.revokeAutoConnect(m.selected) {
		return
	}
	if os.Remove(m.path()) != nil {
		alert(m.window, "Cannot delete profile.")
		return
	}
	m.refresh("")
}

func main() {
	startup := slices.Contains(os.Args[1:], "--startup")
	instance, duplicate, err := acquireInstance()
	if err != nil {
		alert(nil, "Cannot initialize single-instance protection.")
		return
	}
	if duplicate {
		if !startup {
			showExistingWindow()
		}
		return
	}
	defer releaseInstance(instance)

	root, err := os.UserCacheDir()
	m := &manager{dir: filepath.Join(root, "gomcp", "profiles")}
	if err != nil || os.MkdirAll(m.dir, 0700) != nil {
		alert(nil, "Cannot create profiles folder.")
		return
	}
	icon, _ := walk.NewIconFromResourceId(2)
	heading := d.Font{Family: "Segoe UI", PointSize: 11, Bold: true}
	detail := func(title string, target **walk.Label) d.Composite {
		return d.Composite{Layout: d.HBox{MarginsZero: true}, Children: []d.Widget{
			d.Label{Text: title, MinSize: d.Size{Width: 104}},
			d.Label{AssignTo: target, EllipsisMode: d.EllipsisEnd}, d.HSpacer{},
		}}
	}
	action := func(target **walk.PushButton, title string, click func()) d.PushButton {
		return d.PushButton{AssignTo: target, Text: title, MinSize: d.Size{Width: 92, Height: 29}, OnClicked: click}
	}
	profiles := d.TabPage{Title: "Profiles", Layout: d.HBox{Spacing: 14}, Children: []d.Widget{
		d.Composite{MinSize: d.Size{Width: 206}, MaxSize: d.Size{Width: 238}, Layout: d.VBox{MarginsZero: true}, Children: []d.Widget{
			d.ListBox{AssignTo: &m.list, Model: []string{}, ItemStyler: m, OnCurrentIndexChanged: m.selectProfile},
			d.Composite{Layout: d.Grid{Columns: 2, MarginsZero: true}, Children: []d.Widget{
				action(&m.add, "Add", func() { m.editor(false) }), action(&m.edit, "Edit", func() { m.editor(true) }),
				action(&m.importBtn, "Import", func() { m.transfer(false) }), action(&m.export, "Export", func() { m.transfer(true) }),
			}},
			action(&m.remove, "Delete", m.deleteProfile),
		}},
		d.Composite{StretchFactor: 3, Layout: d.VBox{MarginsZero: true, Spacing: 10}, Children: []d.Widget{
			d.Label{AssignTo: &m.name, Font: heading, EllipsisMode: d.EllipsisEnd},
			d.GroupBox{Title: "Connection", Layout: d.VBox{Spacing: 12}, Children: []d.Widget{
				d.Composite{Layout: d.HBox{MarginsZero: true}, Children: []d.Widget{
					d.Label{AssignTo: &m.status}, d.HSpacer{},
					action(&m.toggle, "Enable", m.toggleTunnel),
				}},
				detail("Control plane", &m.url), detail("Tunnel ID", &m.id), detail("Runtime API Key", &m.key),
				d.CheckBox{AssignTo: &m.autoCheck, Alignment: d.AlignHNearVCenter, Text: "Connect automatically on startup", OnClicked: m.toggleAutoConnect},
			}},
			d.GroupBox{Title: "MCP Server", Layout: d.VBox{}, Children: []d.Widget{detail("Command", &m.cmd)}},
			d.VSpacer{},
		}},
	}}
	// Keep the window hidden until Walk resumes layout and Show sets the DPI-scaled size.
	err = (d.MainWindow{AssignTo: &m.window, Title: "gomcp", Icon: icon, Visible: false, Size: d.Size{Width: 810, Height: 400}, MinSize: d.Size{Width: 710, Height: 390},
		Layout: d.VBox{}, Children: []d.Widget{
			d.TabWidget{Pages: []d.TabPage{profiles, {Title: "Log", Layout: d.VBox{}, Children: []d.Widget{d.TextEdit{AssignTo: &m.log, ReadOnly: true, VScroll: true}}}}},
		},
	}).Create()
	if err != nil {
		alert(nil, "Cannot open main window.")
		return
	}
	watchTheme(m.window, func() { m.status.SetTextColor(stateColor(m.state)) })
	m.appendLog("Tunnel manager started.")
	if err := m.loadAutoConnect(); err != nil {
		m.appendLog("Cannot read the automatic connection setting.")
	}
	m.refresh(m.auto.Name)
	if err := m.installTray(); err != nil {
		if m.tray != nil {
			m.tray.Dispose()
		}
		alert(m.window, "Cannot create system tray icon.")
		return
	}
	if !startup {
		if err := registerLoginStartup(); err != nil {
			m.appendLog("Cannot register login startup: " + err.Error())
		}
	}
	m.window.Closing().Attach(func(cancel *bool, _ walk.CloseReason) {
		if !m.closing {
			*cancel = true
			m.window.Hide()
		} else if m.cancel != nil {
			*cancel = true
			if !m.stopping {
				m.disable()
			}
		} else {
			m.tray.Dispose()
		}
	})
	if !startup {
		m.window.Show()
	}
	if m.auto.Name != "" {
		if m.auto.matches(m.selected, m.current) {
			m.start(m.current)
		} else {
			m.appendLog("Automatic connection skipped. The profile is missing, invalid or changed.")
			if err := m.setAutoConnect(autoConnect{}); err != nil {
				m.appendLog("Cannot clear the automatic connection setting.")
			}
		}
	}
	m.window.Run()
	if m.cancel != nil {
		m.cancel()
		<-m.done
	}
}
