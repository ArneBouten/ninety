// Command Ninety is the editor for Mplus inputs: write the model, Ninety handles the
// data file, NAMES, USEVARIABLES, MISSING and the 90 characters, and runs your Mplus.
package main

import (
	"embed"
	"log"
	"os"
	"path/filepath"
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

	app.Menu.Set(svc.buildMenu())
	svc.buildContextMenus()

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
