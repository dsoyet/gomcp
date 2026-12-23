package main

import (
	"github.com/lxn/walk"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

func displayName(s string) string { return strings.TrimSuffix(s, filepath.Ext(s)) }

var dark bool

func tone(light, night walk.Color) walk.Color {
	if dark {
		return night
	}
	return light
}
func foreground() walk.Color { return tone(0x202020, 0xf2f2f2) }
func paper() walk.Color      { return tone(0xffffff, 0x242424) }
func field() walk.Color      { return tone(0xffffff, 0x303030) }
func accent() walk.Color     { return tone(0xb06000, 0xffce70) }
func stateColor(state string) walk.Color {
	switch {
	case state == connected:
		return tone(0x357500, 0x89df69)
	case strings.HasPrefix(state, "Error"):
		return tone(0x2020ae, 0x8484ff)
	case state == connecting || state == "Stopping":
		return accent()
	}
	return tone(0x555555, 0xcacaca)
}
func (m *manager) ItemHeightDependsOnWidth() bool { return false }
func (m *manager) DefaultItemHeight() int         { return m.list.IntFrom96DPI(32) }
func (m *manager) ItemHeight(int, int) int        { return m.DefaultItemHeight() }
func (m *manager) StyleItem(s *walk.ListItemStyle) {
	i := s.Index()
	if i < 0 || i >= len(m.names) {
		return
	}
	bg, state := field(), stopped
	if i == m.list.CurrentIndex() {
		bg = tone(0xffebd8, 0x60452c)
		state = m.state
	}
	c, r := s.Canvas(), s.Bounds()
	b, _ := walk.NewSolidColorBrush(bg)
	defer b.Dispose()
	c.FillRectangle(b, r)
	glyph := "○"
	switch {
	case state == connected:
		glyph = "●"
	case state == connecting || state == "Stopping":
		glyph = "◷"
	case strings.HasPrefix(state, "Error"):
		glyph = "⚠"
	}
	flags := walk.TextSingleLine | walk.TextVCenter | walk.TextNoPrefix
	c.DrawText(glyph, s.Font, stateColor(state), walk.Rectangle{X: r.X, Y: r.Y, Width: 32, Height: r.Height}, flags|walk.TextCenter)
	r.X += 32
	r.Width -= 38
	c.DrawText(displayName(m.names[i]), s.Font, foreground(), r, flags|walk.TextEndEllipsis)
}

var (
	frameRect = windows.NewLazySystemDLL("user32.dll").NewProc("FrameRect")
	comctl    = windows.NewLazySystemDLL("comctl32.dll")
	subclass  = comctl.NewProc("SetWindowSubclass")
	nextProc  = comctl.NewProc("DefSubclassProc")
	dwmSet    = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	dcColor   = windows.NewLazySystemDLL("gdi32.dll").NewProc("SetDCBrushColor")
	fillRect  = windows.NewLazySystemDLL("user32.dll").NewProc("FillRect")
	themeProc = syscall.NewCallback(themeMessage)
	forms     = map[win.HWND]func(){}
)

const (
	rootWindow = iota + 1
	containerWindow
	tabWindow
	groupWindow
	pushWindow
)

func watchTheme(f walk.Form, changed func()) {
	h := f.Handle()
	forms[h] = func() {
		var value int32
		if dark {
			value = 1
		}
		dwmSet.Call(uintptr(h), 20, uintptr(unsafe.Pointer(&value)), 4)
		bg, _ := walk.NewSolidColorBrush(paper())
		f.SetBackground(bg)
		f.AsWindowBase().ForEachDescendant(func(w walk.Widget) bool {
			switch v := w.(type) {
			case *walk.Label:
				v.SetTextColor(foreground())
			case *walk.TabPage:
				v.SetBackground(bg)
			case *walk.LineEdit, *walk.TextEdit, *walk.ListBox, *walk.CheckBox:
				theme := "Explorer"
				if dark {
					theme = "DarkMode_Explorer"
				}
				win.SetWindowTheme(w.Handle(), syscall.StringToUTF16Ptr(theme), nil)
			}
			return true
		})
		if changed != nil {
			changed()
		}
		win.RedrawWindow(h, nil, 0, win.RDW_INVALIDATE|win.RDW_ERASE|win.RDW_ALLCHILDREN|win.RDW_FRAME)
	}
	subclass.Call(uintptr(h), themeProc, rootWindow, 0)
	win.EnumChildWindows(h, installProc, 0)
	updateTheme()
	forms[h]()
}
func updateTheme() {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	n, _, err := k.GetIntegerValue("AppsUseLightTheme")
	if err == nil && dark != (n == 0) {
		dark = n == 0
		for _, apply := range forms {
			apply()
		}
	}
}

var installProc = syscall.NewCallback(func(h win.HWND, _ uintptr) uintptr {
	var buf [128]uint16
	win.GetClassName(h, &buf[0], len(buf))
	kind := containerWindow
	switch syscall.UTF16ToString(buf[:]) {
	case "SysTabControl32":
		kind = tabWindow
	case "Button":
		switch win.GetWindowLong(h, win.GWL_STYLE) & 15 {
		case win.BS_GROUPBOX:
			kind = groupWindow
		case win.BS_PUSHBUTTON, win.BS_DEFPUSHBUTTON:
			kind = pushWindow
		}
	}
	subclass.Call(uintptr(h), themeProc, uintptr(kind), 0)
	return 1
})

func themeMessage(h win.HWND, msg uint32, wp, lp, kind, _ uintptr) uintptr {
	switch msg {
	case win.WM_NCDESTROY:
		delete(forms, h)
	case win.WM_SETTINGCHANGE, win.WM_THEMECHANGED:
		if kind == rootWindow {
			updateTheme()
		}
	case win.WM_CTLCOLOREDIT, win.WM_CTLCOLORLISTBOX, win.WM_CTLCOLORSTATIC:
		var buf [32]uint16
		win.GetClassName(win.HWND(lp), &buf[0], len(buf))
		switch syscall.UTF16ToString(buf[:]) {
		case "Edit", "ListBox":
			win.SetTextColor(win.HDC(wp), win.COLORREF(foreground()))
			win.SetBkColor(win.HDC(wp), win.COLORREF(field()))
			dcColor.Call(wp, uintptr(field()))
			return uintptr(win.GetStockObject(18))
		}
	case win.WM_PAINT:
		if kind == pushWindow || dark && (kind == tabWindow || kind == groupWindow) {
			paintControl(h, kind)
			return 0
		}
	}
	r, _, _ := nextProc.Call(uintptr(h), uintptr(msg), wp, lp)
	return r
}

var icons = map[string]string{"Add": "\ue710", "Edit": "\ue70f", "Delete": "\ue74d", "Import": "\ue896", "Export": "\ue898", "Enable": "\ue768", "Disable": "\ue71a", "Save": "\ue74e", "Cancel": "\ue711"}

func paintControl(h win.HWND, kind uintptr) {
	var ps win.PAINTSTRUCT
	dc := win.BeginPaint(h, &ps)
	defer win.EndPaint(h, &ps)
	var r win.RECT
	win.GetClientRect(h, &r)
	px := func(n int32) int32 { return (n*int32(win.GetDpiForWindow(h)) + 48) / 96 }
	fill := func(rect win.RECT, color walk.Color) {
		dcColor.Call(uintptr(dc), uintptr(color))
		fillRect.Call(uintptr(dc), uintptr(unsafe.Pointer(&rect)), uintptr(win.GetStockObject(18)))
	}
	win.SetBkMode(dc, win.TRANSPARENT)
	font := win.SelectObject(dc, win.HGDIOBJ(win.SendMessage(h, win.WM_GETFONT, 0, 0)))
	defer win.SelectObject(dc, font)
	text := func(s string, rect win.RECT, color walk.Color, flags uint32) win.RECT {
		win.SetTextColor(dc, win.COLORREF(color))
		if flags&win.DT_CALCRECT == 0 {
			flags |= win.DT_VCENTER
		}
		win.DrawTextEx(dc, syscall.StringToUTF16Ptr(s), -1, &rect, win.DT_SINGLELINE|win.DT_NOPREFIX|flags, nil)
		return rect
	}
	border := tone(0xb5b5b5, 0x555555)
	if kind == tabWindow {
		fill(r, paper())
		for i, title := range []string{"Profiles", "Log"} {
			var item win.RECT
			win.SendMessage(h, win.TCM_GETITEMRECT, uintptr(i), uintptr(unsafe.Pointer(&item)))
			if int(win.SendMessage(h, win.TCM_GETCURSEL, 0, 0)) == i {
				fill(item, field())
				line := item
				line.Top = line.Bottom - px(2)
				fill(line, accent())
			}
			text(title, item, foreground(), win.DT_CENTER)
		}
		return
	}
	var buf [64]uint16
	win.SendMessage(h, win.WM_GETTEXT, uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])))
	title := syscall.UTF16ToString(buf[:])
	size := text(title, win.RECT{}, foreground(), win.DT_CALCRECT)
	if kind == groupWindow {
		r.Top = size.Bottom / 2
		dcColor.Call(uintptr(dc), uintptr(border))
		frameRect.Call(uintptr(dc), uintptr(unsafe.Pointer(&r)), uintptr(win.GetStockObject(18)))
		caption := win.RECT{Left: px(8), Right: px(16) + size.Right, Bottom: size.Bottom}
		fill(caption, paper())
		text(title, caption, foreground(), win.DT_CENTER)
		return
	}
	bg, fg := tone(0xf9f9f9, 0x363636), foreground()
	state := win.SendMessage(h, win.BM_GETSTATE, 0, 0)
	if !win.IsWindowEnabled(h) {
		fg = tone(0x777777, 0xababab)
		bg = tone(0xeeeeee, 0x2c2c2c)
	} else if state&win.BST_PUSHED != 0 {
		bg = tone(0xffe0c0, 0x575757)
	} else if state&0x200 != 0 {
		bg = tone(0xffeddd, 0x454545)
	}
	if win.GetFocus() == h {
		border = accent()
	}
	fill(r, border)
	r.Left++
	r.Top++
	r.Right--
	r.Bottom--
	fill(r, bg)
	r.Left = (r.Right - size.Right - px(21)) / 2
	lf := win.LOGFONT{LfHeight: -px(14)}
	copy(lf.LfFaceName[:], syscall.StringToUTF16("Segoe MDL2 Assets"))
	symbol := win.CreateFontIndirect(&lf)
	old := win.SelectObject(dc, win.HGDIOBJ(symbol))
	text(icons[title], r, fg, 0)
	win.SelectObject(dc, old)
	win.DeleteObject(win.HGDIOBJ(symbol))
	r.Left += px(21)
	text(title, r, fg, 0)
}
