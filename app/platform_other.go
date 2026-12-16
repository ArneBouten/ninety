//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func platform() string { return runtime.GOOS }

func mplusFilter() string { return "*" }

func findMplus() string {
	if p := os.Getenv("NINETY_MPLUS"); p != "" && exists(p) {
		return p
	}
	for _, pat := range []string{"/Applications/Mplus/mplus", "/Applications/Mplus*/mplus", "/Applications/Mplus Demo/mpdemo", "/opt/mplus/*/mplus"} {
		if m, _ := filepath.Glob(pat); len(m) > 0 {
			return m[0]
		}
	}
	for _, n := range []string{"mplus", "mpdemo"} {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}

func mplusName(exe string) string {
	if exe == "" {
		return ""
	}
	return "Mplus"
}

func hideConsole(*exec.Cmd) {}

func killTree(p *os.Process) { p.Kill() }

func opener() string {
	if runtime.GOOS == "darwin" {
		return "open"
	}
	return "xdg-open"
}

func openURL(u string) { exec.Command(opener(), u).Start() }

func reveal(p string) {
	if runtime.GOOS == "darwin" {
		exec.Command("open", "-R", p).Start()
		return
	}
	exec.Command("xdg-open", filepath.Dir(p)).Start()
}

// On macOS Mplus has no separate editor or Diagrammer; the output opens in the default app.
func openInMplusEditor(_, outPath string) error { return exec.Command(opener(), outPath).Start() }
func openDiagrammer(_, outPath string) error    { return exec.Command(opener(), outPath).Start() }
