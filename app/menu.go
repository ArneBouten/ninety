package main

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The menu bar follows the Mplus Editor: the same menus in the same order, the same
// names and shortcuts, and the Windows conventions for the rest (access keys,
// sentence-style capitals, an ellipsis when a command asks for more input,
// check marks for what can be shown or hidden, unavailable rather than hidden).

// lbl drops the access-key ampersands on macOS, which shows them as text.
func lbl(s string) string {
	if runtime.GOOS == "darwin" {
		return strings.ReplaceAll(s, "&", "")
	}
	return s
}

// MenuState is what the interface reports, so the menu can show check marks and
// make commands unavailable when they don't apply.
type MenuState struct {
	Files, Vars, Output, OutMax, Outline bool
	HasDoc, CanSave, CanRun, Running     bool
	HasOut, Plots, CanExport, OutOnly    bool
	Recent                               []string
	Tabs                                 []MenuTab
}

type MenuTab struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

type menus struct {
	bar       *application.Menu
	items     map[string]*application.MenuItem
	recent    *application.Menu
	window    *application.Menu
	last      string
	lastLists string
}

func (s *Service) send(action string) func(*application.Context) {
	return func(*application.Context) { s.emit("menu", action) }
}

func (s *Service) buildMenu() *application.Menu {
	s.menu = &menus{items: map[string]*application.MenuItem{}}
	m := s.app.NewMenu()
	s.menu.bar = m
	if runtime.GOOS == "darwin" {
		m.AddRole(application.AppMenu)
	}
	add := func(sub *application.Menu, label, key, action string) *application.MenuItem {
		it := sub.Add(lbl(label)).OnClick(s.send(action))
		if key != "" {
			it.SetAccelerator(key)
		}
		s.menu.items[action] = it
		return it
	}
	check := func(sub *application.Menu, label, key, action string, on bool) {
		it := sub.AddCheckbox(lbl(label), on).OnClick(s.send(action))
		if key != "" {
			it.SetAccelerator(key)
		}
		s.menu.items[action] = it
	}

	file := m.AddSubmenu(lbl("&File"))
	add(file, "&New", "CmdOrCtrl+N", "new")
	add(file, "&Open...", "CmdOrCtrl+O", "open")
	add(file, "&Close", "CmdOrCtrl+W", "close-tab")
	add(file, "&Save", "CmdOrCtrl+S", "save")
	add(file, "Save &as...", "CmdOrCtrl+Shift+S", "save-as")
	file.AddSeparator()
	add(file, "&Export for sharing...", "CmdOrCtrl+E", "export")
	file.AddSeparator()
	add(file, "&Print...", "CmdOrCtrl+P", "print")
	file.AddSeparator()
	s.menu.recent = file.AddSubmenu(lbl("Recent &files"))
	if runtime.GOOS != "darwin" {
		file.AddSeparator()
		add(file, "E&xit", "", "close-window")
	}

	edit := m.AddSubmenu(lbl("&Edit"))
	add(edit, "&Undo", "CmdOrCtrl+Z", "undo")
	add(edit, "&Redo", "CmdOrCtrl+Y", "redo")
	edit.AddSeparator()
	for _, r := range []struct {
		role  application.Role
		label string
	}{{application.Cut, "Cu&t"}, {application.Copy, "&Copy"}, {application.Paste, "&Paste"}} {
		edit.AddRole(r.role)
		if it := edit.FindByRole(r.role); it != nil {
			it.SetLabel(lbl(r.label))
		}
	}
	edit.AddSeparator()
	add(edit, "Select &all", "CmdOrCtrl+A", "select-all")
	edit.AddSeparator()
	add(edit, "&Find...", "CmdOrCtrl+F", "find")
	add(edit, "Find &next", "F3", "find-next")
	add(edit, "Find pre&vious", "Shift+F3", "find-prev")
	add(edit, "R&eplace...", "CmdOrCtrl+H", "replace")
	add(edit, "&Go to line...", "CmdOrCtrl+G", "goto")
	add(edit, "Next pro&blem", "F8", "next-problem")
	edit.AddSeparator()
	add(edit, "Co&mment or uncomment lines", "CmdOrCtrl+/", "comment")

	view := m.AddSubmenu(lbl("&View"))
	check(view, "&Files", "CmdOrCtrl+Shift+E", "toggle-files", false)
	check(view, "&Variables", "CmdOrCtrl+Shift+V", "toggle-vars", true)
	check(view, "&Output", "CmdOrCtrl+J", "toggle-output", true)
	view.AddSeparator()
	check(view, "Output &full size", "CmdOrCtrl+Shift+O", "toggle-outmax", false)
	check(view, "Output &sections", "", "toggle-outline", true)
	view.AddSeparator()
	add(view, "Zoom &in", "CmdOrCtrl+=", "zoom-in")
	add(view, "Zoom o&ut", "CmdOrCtrl+-", "zoom-out")
	add(view, "&Reset zoom level", "CmdOrCtrl+0", "zoom-reset")

	mp := m.AddSubmenu(lbl("&Mplus"))
	add(mp, "&Run Mplus", "Alt+R", "run")
	add(mp, "&Stop Mplus", "", "stop")
	mp.AddSeparator()
	add(mp, "&Convert lavaan model...", "", "lavaan")
	mp.AddSeparator()
	add(mp, "Mplus &location...", "", "mplus-location")

	plot := m.AddSubmenu(lbl("&Plot"))
	add(plot, "&View plots", "Alt+V", "plots")

	diag := m.AddSubmenu(lbl("&Diagram"))
	add(diag, "&Open Diagrammer", "", "diagrammer")
	add(diag, "&View diagram", "Alt+D", "diagram")

	s.menu.window = m.AddSubmenu(lbl("&Window"))
	s.fillWindow(nil)

	help := m.AddSubmenu(lbl("&Help"))
	add(help, "Mplus &User's Guide", "F1", "help-guide")
	add(help, "Mplus &Discussion forum", "", "help-forum")
	help.AddSeparator()
	add(help, "&Keyboard shortcuts", "", "shortcuts")
	add(help, "&Report a problem", "", "report")
	help.AddSeparator()
	add(help, "&About Ninety", "", "about")

	s.fillRecent(loadSettings().Recent)
	return m
}

func (s *Service) fillRecent(recent []string) {
	r := s.menu.recent
	r.Clear()
	if len(recent) == 0 {
		r.Add(lbl("No recent files")).SetEnabled(false)
		return
	}
	for i, p := range recent {
		if i == 9 {
			break
		}
		p := p
		r.Add(lbl(fmt.Sprintf("&%d %s", i+1, shortPath(p)))).OnClick(func(*application.Context) { s.emit("open", p) })
	}
}

func (s *Service) fillWindow(tabs []MenuTab) {
	w := s.menu.window
	w.Clear()
	s.menu.items["next-tab"] = w.Add(lbl("&Next tab")).SetAccelerator("Ctrl+Tab").OnClick(s.send("next-tab"))
	s.menu.items["prev-tab"] = w.Add(lbl("&Previous tab")).SetAccelerator("Ctrl+Shift+Tab").OnClick(s.send("prev-tab"))
	if len(tabs) == 0 {
		return
	}
	w.AddSeparator()
	for i, t := range tabs {
		if i == 9 {
			break
		}
		id := strconv.Itoa(t.ID)
		w.AddCheckbox(lbl(fmt.Sprintf("&%d %s", i+1, t.Name)), t.Active).OnClick(s.send("tab:" + id))
	}
}

// shortPath keeps the file name and its folder, which is what tells recent files apart.
func shortPath(p string) string {
	dir := filepath.Base(filepath.Dir(p))
	name := filepath.Base(p)
	if dir == "." || dir == string(filepath.Separator) {
		return name
	}
	return name + "  (" + dir + ")"
}

// SetMenuState applies what the interface reports; it does nothing when nothing changed.
func (s *Service) SetMenuState(st MenuState) {
	if s.menu == nil {
		return
	}
	key := fmt.Sprintf("%+v", st)
	if key == s.menu.last {
		return
	}
	s.menu.last = key
	it := s.menu.items
	set := func(action string, enabled bool) {
		if i := it[action]; i != nil {
			i.SetEnabled(enabled)
		}
	}
	checked := func(action string, on bool) {
		if i := it[action]; i != nil {
			i.SetChecked(on)
		}
	}
	checked("toggle-files", st.Files)
	checked("toggle-vars", st.Vars)
	checked("toggle-output", st.Output)
	checked("toggle-outmax", st.OutMax)
	checked("toggle-outline", st.Outline)
	set("toggle-vars", st.HasDoc && !st.OutOnly)
	set("toggle-outmax", st.HasOut && !st.OutOnly)
	set("toggle-outline", st.HasOut)
	set("close-tab", st.HasDoc)
	set("save", st.CanSave)
	set("save-as", st.HasDoc && !st.OutOnly)
	set("export", st.CanExport)
	set("print", st.HasDoc)
	set("run", st.CanRun && !st.Running)
	set("stop", st.Running)
	set("plots", st.Plots)
	set("diagram", st.HasOut)
	set("lavaan", st.HasDoc && !st.OutOnly)
	for _, a := range []string{"undo", "redo", "find", "find-next", "find-prev", "replace", "goto", "comment", "select-all", "next-problem"} {
		set(a, st.HasDoc)
	}
	set("replace", st.HasDoc && !st.OutOnly)
	set("comment", st.HasDoc && !st.OutOnly)
	// Recent files and the open tabs change the structure of the menu, which
	// Windows only shows after the menu bar is set again.
	lists := fmt.Sprintf("%v|%+v", st.Recent, st.Tabs)
	if lists != s.menu.lastLists {
		s.menu.lastLists = lists
		s.fillRecent(st.Recent)
		s.fillWindow(st.Tabs)
		if runtime.GOOS == "windows" && s.win != nil {
			s.win.SetMenu(s.menu.bar)
		} else {
			s.menu.bar.Update()
		}
	}
	set("next-tab", len(st.Tabs) > 1)
	set("prev-tab", len(st.Tabs) > 1)
}

// Context menus: the editor, the output, a tab and a file in the Files panel. They
// hold the commands that apply to what was clicked, without shortcuts, as on Windows.
func (s *Service) buildContextMenus() {
	data := func(f func(string)) func(*application.Context) {
		return func(ctx *application.Context) {
			if d := ctx.ContextMenuData(); d != "" {
				f(strings.TrimSpace(d))
			}
		}
	}
	clip := func(m *application.Menu, cut bool) {
		roles := []struct {
			role  application.Role
			label string
		}{{application.Copy, "&Copy"}}
		if cut {
			roles = []struct {
				role  application.Role
				label string
			}{{application.Cut, "Cu&t"}, {application.Copy, "&Copy"}, {application.Paste, "&Paste"}}
		}
		for _, r := range roles {
			m.AddRole(r.role)
			if it := m.FindByRole(r.role); it != nil {
				it.SetLabel(lbl(r.label))
			}
		}
	}

	ed := application.NewContextMenu("editor")
	clip(ed.Menu, true)
	ed.AddSeparator()
	ed.Add(lbl("Select &all")).OnClick(s.send("select-all"))
	ed.AddSeparator()
	ed.Add(lbl("Co&mment or uncomment lines")).OnClick(s.send("comment"))
	ed.Add(lbl("C&onvert lavaan model...")).OnClick(s.send("lavaan"))
	ed.Update()

	out := application.NewContextMenu("output")
	clip(out.Menu, false)
	out.Add(lbl("Select &all")).OnClick(s.send("select-all"))
	out.AddSeparator()
	out.Add(lbl("&Find...")).OnClick(s.send("find"))
	out.Update()

	tab := application.NewContextMenu("tab")
	tab.Add(lbl("&Close")).OnClick(data(func(id string) { s.emit("menu", "close-tab:"+id) }))
	tab.Add(lbl("Close &other tabs")).OnClick(data(func(id string) { s.emit("menu", "close-others:"+id) }))
	tab.AddSeparator()
	tab.Add(lbl("Show in &folder")).OnClick(data(func(id string) { s.emit("menu", "reveal-tab:"+id) }))
	tab.Update()

	file := application.NewContextMenu("file")
	file.Add(lbl("&Open")).OnClick(data(func(i string) { s.emit("menu", "open-file:"+i) }))
	file.Add(lbl("&Use as data file")).OnClick(data(func(i string) { s.emit("menu", "use-data:"+i) }))
	file.AddSeparator()
	file.Add(lbl("Show in &folder")).OnClick(data(func(i string) { s.emit("menu", "reveal-file:"+i) }))
	file.Update()
}
