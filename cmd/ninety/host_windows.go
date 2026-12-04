package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	menuKey      = `Software\Classes\SystemFileAssociations\.inp\shell\Ninety`
	uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Ninety`
)

var (
	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	procAttach       = kernel32.NewProc("AttachConsole")
	shell32          = windows.NewLazySystemDLL("shell32.dll")
	procChangeNotify = shell32.NewProc("SHChangeNotify")
)

// attachConsole lets the windowless program print when it is started from a terminal.
func attachConsole() {
	if h, err := windows.GetStdHandle(windows.STD_OUTPUT_HANDLE); err == nil && h != 0 && h != windows.InvalidHandle {
		return // output already goes to a pipe or file
	}
	const attachParent = ^uint32(0)
	if r, _, _ := procAttach.Call(uintptr(attachParent)); r == 0 {
		return
	}
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout, os.Stderr = f, f
	}
	fmt.Println()
}

func dataDir() string { return filepath.Join(localAppData(), "Ninety") }

func localAppData() string {
	if p, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0); err == nil && p != "" {
		return p
	}
	return os.Getenv("LOCALAPPDATA")
}

func installDir() string { return filepath.Join(localAppData(), "Programs", "Ninety") }

const caseInsensitiveFS = true

const shcneAssocChanged = 0x08000000

func msgBox(text, title string, style uint32) int32 {
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString(title)
	r, _ := windows.MessageBox(0, t, c, style|windows.MB_SETFOREGROUND|windows.MB_TOPMOST)
	return r
}

func alert(title, msg string) {
	msgBox(msg, title, windows.MB_OK|windows.MB_ICONINFORMATION)
}

// confirm shows the problems and asks whether to run anyway (OK) or stop (Cancel).
func confirm(title, msg, okLabel string) bool {
	text := msg + "\n\n" + okLabel + "?"
	return msgBox(text, title, windows.MB_OKCANCEL|windows.MB_ICONWARNING|windows.MB_DEFBUTTON2) == 1 // IDOK
}

func findMplus() string {
	if p := os.Getenv("NINETY_MPLUS"); p != "" {
		return p
	}
	if p := findOnPath("Mplus.exe"); p != "" {
		return p
	}
	var dirs []string
	for _, env := range []string{"ProgramFiles", "ProgramW6432", "ProgramFiles(x86)"} {
		if d := os.Getenv(env); d != "" {
			dirs = append(dirs, d)
		}
	}
	var candidates []string
	for _, d := range dirs {
		candidates = append(candidates, filepath.Join(d, "Mplus", "Mplus.exe"))
	}
	for _, d := range dirs {
		candidates = append(candidates, filepath.Join(d, "Mplus Demo", "Mpdemo*.exe"), filepath.Join(d, "Mplus*", "Mplus.exe"))
	}
	if p := firstExisting(candidates...); p != "" {
		return p
	}
	return findOnPath("Mpdemo9.exe", "Mpdemo8.exe")
}

func runMplus(exe, inp, out string) error {
	cmd := exec.Command(exe, inp, out)
	cmd.Dir = filepath.Dir(inp)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE}
	return cmd.Run()
}

func openFile(path string) {
	verb, _ := windows.UTF16PtrFromString("open")
	file, _ := windows.UTF16PtrFromString(path)
	dir, _ := windows.UTF16PtrFromString(filepath.Dir(path))
	if err := windows.ShellExecute(0, verb, file, nil, dir, windows.SW_SHOWNORMAL); err != nil {
		exec.Command("notepad.exe", path).Start()
	}
}

func self() string {
	p, _ := os.Executable()
	p, _ = filepath.EvalSymlinks(p)
	return p
}

func installedExe() string { return filepath.Join(installDir(), "ninety.exe") }

func defaultAction() {
	if strings.EqualFold(self(), installedExe()) {
		alert(appName, "Ninety is installed.\n\nRight-click an .inp file and choose Ninety. On Windows 11 it's under Show more options.\n\nTo remove Ninety, go to Settings > Apps > Installed apps.")
		return
	}
	install(true)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".new"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	out.Close()
	os.Remove(dst + ".old")
	if _, err := os.Stat(dst); err == nil {
		// A running copy can be renamed but not overwritten.
		if err := os.Rename(dst, dst+".old"); err != nil {
			return err
		}
	}
	return os.Rename(tmp, dst)
}

func setKey(path string, values map[string]string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.ALL_ACCESS)
	if err != nil {
		return err
	}
	defer k.Close()
	for name, v := range values {
		if err := k.SetStringValue(name, v); err != nil {
			return err
		}
	}
	return nil
}

func install(fromDoubleClick bool) {
	exe := installedExe()
	if err := os.MkdirAll(installDir(), 0o755); err != nil {
		alert(appName, "Ninety could not be installed: "+err.Error())
		return
	}
	if !strings.EqualFold(self(), exe) {
		if err := copyFile(self(), exe); err != nil {
			alert(appName, "Ninety could not be installed: "+err.Error())
			return
		}
	}
	q := `"` + exe + `"`
	type step struct {
		path   string
		values map[string]string
	}
	steps := []step{{menuKey, map[string]string{"MUIVerb": "Ninety", "Icon": exe + ",0", "SubCommands": ""}}}
	for i, a := range actions {
		key := fmt.Sprintf(`%s\shell\%d%s`, menuKey, i+1, a.verb)
		steps = append(steps,
			step{key, map[string]string{"MUIVerb": a.label}},
			step{key + `\command`, map[string]string{"": q + " " + a.verb + ` "%1"`}})
	}
	steps = append(steps, step{uninstallKey, map[string]string{
		"DisplayName":     "Ninety for Mplus",
		"DisplayVersion":  version,
		"Publisher":       "Arne Bouten",
		"DisplayIcon":     exe,
		"InstallLocation": installDir(),
		"UninstallString": q + " uninstall",
		"URLInfoAbout":    "https://github.com/ArneBouten/ninety",
	}})
	for _, s := range steps {
		if err := setKey(s.path, s.values); err != nil {
			alert(appName, "Ninety could not be installed: "+err.Error())
			return
		}
	}
	if k, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallKey, registry.ALL_ACCESS); err == nil {
		k.SetDWordValue("NoModify", 1)
		k.SetDWordValue("NoRepair", 1)
		k.SetDWordValue("EstimatedSize", 4096)
		k.Close()
	}
	procChangeNotify.Call(shcneAssocChanged, 0, 0, 0)
	if fromDoubleClick {
		alert(appName, "Ninety is installed.\n\nRight-click an .inp file and choose Ninety. On Windows 11 it's under Show more options.")
	}
}

func deleteTree(root registry.Key, path string) {
	k, err := registry.OpenKey(root, path, registry.ALL_ACCESS)
	if err == nil {
		subs, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, s := range subs {
			deleteTree(root, path+`\`+s)
		}
	}
	registry.DeleteKey(root, path)
}

func uninstall() {
	deleteTree(registry.CURRENT_USER, menuKey)
	deleteTree(registry.CURRENT_USER, uninstallKey)
	procChangeNotify.Call(shcneAssocChanged, 0, 0, 0)
	dir := installDir()
	// The program can't delete itself while it runs, so a short-lived cmd does it afterwards.
	script := fmt.Sprintf(`ping -n 3 127.0.0.1 >nul & del /f /q "%s\ninety.exe" "%s\ninety.exe.old" & rmdir "%s"`, dir, dir, dir)
	sys32, err := windows.GetSystemDirectory()
	if err != nil {
		alert(appName, "Ninety is removed from the menu. Delete the folder "+dir+" to finish.")
		return
	}
	c := exec.Command(filepath.Join(sys32, "cmd.exe"))
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /c ` + script, CreationFlags: windows.CREATE_NO_WINDOW, HideWindow: true}
	c.Start()
	if !quiet {
		alert(appName, "Ninety is removed.")
	}
}
