package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func platform() string { return "windows" }

func mplusFilter() string { return "Mplus.exe;Mpdemo*.exe" }

// findMplus looks where Mplus installs itself, then on PATH.
func findMplus() string {
	if p := os.Getenv("NINETY_MPLUS"); p != "" && exists(p) {
		return p
	}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Muthen & Muthen`, registry.READ); err == nil {
		if d, _, err := k.GetStringValue("Path"); err == nil {
			for _, n := range []string{"Mplus.exe", "Mpdemo.exe"} {
				if p := filepath.Join(d, n); exists(p) {
					k.Close()
					return p
				}
			}
		}
		k.Close()
	}
	var dirs []string
	for _, env := range []string{"ProgramFiles", "ProgramW6432", "ProgramFiles(x86)"} {
		if d := os.Getenv(env); d != "" {
			dirs = append(dirs, d)
		}
	}
	for _, d := range dirs {
		if p := filepath.Join(d, "Mplus", "Mplus.exe"); exists(p) {
			return p
		}
	}
	for _, d := range dirs {
		for _, pat := range []string{filepath.Join(d, "Mplus*", "Mplus.exe"), filepath.Join(d, "Mplus*", "Mpdemo*.exe")} {
			if m, _ := filepath.Glob(pat); len(m) > 0 {
				return m[0]
			}
		}
	}
	if p, err := exec.LookPath("Mplus.exe"); err == nil {
		return p
	}
	return ""
}

// mplusName reads the version from the Mplus program, such as "Mplus 9.1.1".
func mplusName(exe string) string {
	if exe == "" {
		return ""
	}
	v := fileVersion(exe)
	if v == "" {
		v = fileVersion(filepath.Join(filepath.Dir(exe), "Mpluswin.exe"))
	}
	name := "Mplus"
	if strings.Contains(strings.ToLower(filepath.Base(exe)), "demo") {
		name = "Mplus Demo"
	}
	if v != "" {
		return name + " " + v
	}
	return name
}

func fileVersion(path string) string {
	size, err := windows.GetFileVersionInfoSize(path, nil)
	if err != nil || size == 0 {
		return ""
	}
	buf := make([]byte, size)
	if err := windows.GetFileVersionInfo(path, 0, size, unsafe.Pointer(&buf[0])); err != nil {
		return ""
	}
	var p unsafe.Pointer
	var l uint32
	if err := windows.VerQueryValue(unsafe.Pointer(&buf[0]), `\`, unsafe.Pointer(&p), &l); err != nil || p == nil {
		return ""
	}
	fixed := (*windows.VS_FIXEDFILEINFO)(p)
	ms, ls := fixed.FileVersionMS, fixed.FileVersionLS
	parts := []uint32{ms >> 16, ms & 0xffff, ls >> 16}
	var s []string
	for _, x := range parts {
		s = append(s, strconv.Itoa(int(x)))
	}
	v := strings.Join(s, ".")
	return strings.TrimSuffix(v, ".0")
}

func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

func killTree(p *os.Process) {
	exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(p.Pid)).Run()
	p.Kill()
}

func shellOpen(file, args, dir string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	f, _ := windows.UTF16PtrFromString(file)
	var a *uint16
	if args != "" {
		a, _ = windows.UTF16PtrFromString(args)
	}
	d, _ := windows.UTF16PtrFromString(dir)
	return windows.ShellExecute(0, verb, f, a, d, windows.SW_SHOWNORMAL)
}

func openURL(u string) { shellOpen(u, "", "") }

func reveal(p string) {
	if fi, err := os.Stat(p); err == nil && fi.IsDir() {
		shellOpen(p, "", "")
		return
	}
	exec.Command("explorer.exe", "/select,", p).Start()
}

func openInMplusEditor(mplusExe, outPath string) error {
	ed := filepath.Join(filepath.Dir(mplusExe), "Mpluswin.exe")
	if !exists(ed) {
		return fmt.Errorf("the Mplus Editor (Mpluswin.exe) isn't next to Mplus")
	}
	outPath = filepath.Clean(outPath)
	return shellOpen(ed, `"`+outPath+`"`, filepath.Dir(outPath))
}

func openDiagrammer(mplusExe, outPath string) error {
	d := filepath.Join(filepath.Dir(mplusExe), "Diagrammer.exe")
	if !exists(d) {
		return fmt.Errorf("the Mplus Diagrammer isn't installed next to Mplus")
	}
	if outPath == "" {
		return shellOpen(d, "", filepath.Dir(d))
	}
	outPath = filepath.Clean(outPath)
	return shellOpen(d, `"`+outPath+`"`, filepath.Dir(outPath))
}
