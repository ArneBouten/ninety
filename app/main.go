// Command Ninety is the editor for Mplus inputs: write the model, Ninety handles the
// data file, NAMES, USEVARIABLES, MISSING and the 90 characters, and runs your Mplus.
package main

import (
	"embed"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

var version = "dev"

func main() {
	svc := NewService()
	for _, a := range os.Args[1:] {
		if isInput(a) {
			svc.startFile, _ = filepath.Abs(a)
		}
	}

	var win *application.WebviewWindow
	app := application.New(application.Options{
		Name:             "Ninety",
		Description:      "Editor for Mplus inputs",
		Services:         []application.Service{application.NewService(svc)},
		Assets:           application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Mac:              application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		Windows:          windowsOptions(),
		FileAssociations: []string{".inp"},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.arnebouten.ninety",
			OnSecondInstanceLaunch: func(d application.SecondInstanceData) {
				for _, a := range d.Args[1:] {
					if !filepath.IsAbs(a) {
						a = filepath.Join(d.WorkingDir, a)
					}
					if isInput(a) {
						svc.emit("open", a)
					}
				}
				if win != nil {
					win.Restore()
					win.Focus()
				}
			},
		},
	})
	svc.app = app

	app.Event.OnApplicationEvent(events.Common.ApplicationOpenedWithFile, func(e *application.ApplicationEvent) {
		f := e.Context().Filename()
		if svc.ready {
			svc.emit("open", f)
		} else {
			svc.startFile = f
		}
	})

	app.Menu.Set(buildMenu(app, svc))

	st := loadSettings()
	w, h := 1360, 860
	if st.Width > 800 && st.Height > 500 {
		w, h = st.Width, st.Height
	}
	win = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:              "Ninety",
		Width:              w,
		Height:             h,
		MinWidth:           900,
		MinHeight:          560,
		URL:                "/",
		UseApplicationMenu: true,
		BackgroundColour:   application.NewRGB(245, 247, 250),
		Windows: application.WindowsWindow{
			Theme: application.SystemDefault,
		},
	})
	svc.win = win
	win.OnWindowEvent(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if svc.dirty {
			e.Cancel()
			svc.emit("menu", "close-window")
		}
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// isInput accepts Mplus inputs and outputs given on the command line or by Windows.
func isInput(p string) bool {
	e := filepath.Ext(p)
	return strings.EqualFold(e, ".inp") || strings.EqualFold(e, ".out")
}

// buildMenu copies the Mplus Editor's menu bar and shortcuts, so nothing moves for
// people who switch: File, Edit, View, Mplus, Plot, Diagram, Window, Help.
func buildMenu(app *application.App, s *Service) *application.Menu {
	m := app.NewMenu()
	send := func(action string) func(*application.Context) {
		return func(*application.Context) { s.emit("menu", action) }
	}
	if runtime.GOOS == "darwin" {
		m.AddRole(application.AppMenu)
	}
	file := m.AddSubmenu("File")
	file.Add("New").SetAccelerator("CmdOrCtrl+N").OnClick(send("new"))
	file.Add("Open...").SetAccelerator("CmdOrCtrl+O").OnClick(send("open"))
	file.Add("Save").SetAccelerator("CmdOrCtrl+S").OnClick(send("save"))
	file.Add("Save As...").SetAccelerator("CmdOrCtrl+Shift+S").OnClick(send("save-as"))
	file.AddSeparator()
	file.Add("Export for sharing...").SetAccelerator("CmdOrCtrl+E").OnClick(send("export"))
	file.Add("Print...").SetAccelerator("CmdOrCtrl+P").OnClick(send("print"))
	file.AddSeparator()
	file.Add("Close").SetAccelerator("CmdOrCtrl+W").OnClick(send("close-tab"))
	if runtime.GOOS != "darwin" {
		file.Add("Exit").OnClick(send("close-window"))
	}

	edit := m.AddSubmenu("Edit")
	edit.AddRole(application.Undo)
	edit.AddRole(application.Redo)
	edit.AddSeparator()
	edit.AddRole(application.Cut)
	edit.AddRole(application.Copy)
	edit.AddRole(application.Paste)
	edit.AddRole(application.SelectAll)
	edit.AddSeparator()
	edit.Add("Find").SetAccelerator("CmdOrCtrl+F").OnClick(send("find"))
	edit.Add("Replace").SetAccelerator("CmdOrCtrl+H").OnClick(send("replace"))
	edit.Add("Go to Line...").SetAccelerator("CmdOrCtrl+G").OnClick(send("goto"))
	edit.Add("Comment or Uncomment Lines").SetAccelerator("CmdOrCtrl+/").OnClick(send("comment"))

	view := m.AddSubmenu("View")
	view.Add("Files").SetAccelerator("CmdOrCtrl+Shift+E").OnClick(send("toggle-files"))
	view.Add("Variables").SetAccelerator("CmdOrCtrl+Shift+V").OnClick(send("toggle-vars"))
	view.Add("Output Full Size").SetAccelerator("CmdOrCtrl+Shift+O").OnClick(send("toggle-outmax"))
	view.Add("Output Outline").OnClick(send("toggle-outline"))
	view.Add("Output").SetAccelerator("CmdOrCtrl+J").OnClick(send("toggle-output"))
	view.AddSeparator()
	view.Add("Zoom In").SetAccelerator("CmdOrCtrl+=").OnClick(send("zoom-in"))
	view.Add("Zoom Out").SetAccelerator("CmdOrCtrl+-").OnClick(send("zoom-out"))
	view.Add("Reset Zoom").SetAccelerator("CmdOrCtrl+0").OnClick(send("zoom-reset"))

	mp := m.AddSubmenu("Mplus")
	mp.Add("Run Mplus").SetAccelerator("Alt+R").OnClick(send("run"))
	mp.Add("Stop").OnClick(send("stop"))
	mp.AddSeparator()
	mp.Add("Convert lavaan Model...").OnClick(send("lavaan"))
	mp.AddSeparator()
	mp.Add("Mplus Location...").OnClick(send("mplus-location"))

	plot := m.AddSubmenu("Plot")
	plot.Add("View Plots").SetAccelerator("Alt+V").OnClick(send("plots"))

	diag := m.AddSubmenu("Diagram")
	diag.Add("View Diagram").SetAccelerator("Alt+D").OnClick(send("diagram"))

	win := m.AddSubmenu("Window")
	win.Add("Next Tab").SetAccelerator("Ctrl+Tab").OnClick(send("next-tab"))
	win.Add("Previous Tab").SetAccelerator("Ctrl+Shift+Tab").OnClick(send("prev-tab"))

	help := m.AddSubmenu("Help")
	help.Add("Mplus User's Guide").SetAccelerator("F1").OnClick(send("help-guide"))
	help.Add("Mplus Discussion Forum").OnClick(send("help-forum"))
	help.AddSeparator()
	help.Add("About Ninety").OnClick(send("about"))
	return m
}

// windowsOptions keeps the WebView's cache in Ninety's own folder. NINETY_DEBUG_PORT
// opens the WebView to the interface tests.
func windowsOptions() application.WindowsOptions {
	o := application.WindowsOptions{}
	if dir, err := os.UserCacheDir(); err == nil {
		o.WebviewUserDataPath = filepath.Join(dir, "Ninety", "WebView")
	}
	if p := os.Getenv("NINETY_DEBUG_PORT"); p != "" {
		o.AdditionalBrowserArgs = []string{"--remote-debugging-port=" + p}
	}
	return o
}
