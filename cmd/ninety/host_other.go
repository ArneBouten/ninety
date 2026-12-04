//go:build !windows && !darwin

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func attachConsole() {}

const caseInsensitiveFS = false

func dataDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "ninety")
}

func alert(title, msg string) { fmt.Println(msg) }

func confirm(title, msg, okLabel string) bool {
	fmt.Println(msg)
	fmt.Print(okLabel + "? [y/N] ")
	var a string
	fmt.Scanln(&a)
	return a == "y" || a == "Y"
}

func findMplus() string {
	if p := os.Getenv("NINETY_MPLUS"); p != "" {
		return p
	}
	if p := firstExisting("/opt/mplus/*/mplus"); p != "" {
		return p
	}
	return findOnPath("mplus")
}

func runMplus(exe, inp, out string) error {
	cmd := exec.Command(exe, inp, out)
	cmd.Dir = filepath.Dir(inp)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func openFile(path string) { exec.Command("xdg-open", path).Start() }

func defaultAction() { fmt.Print(usage) }

func install(bool) {
	fmt.Println("On Linux there is no right-click menu. Put ninety on your PATH and use:")
	for _, a := range actions {
		fmt.Printf("  ninety %s model.inp    (%s)\n", a.verb, a.label)
	}
}

func uninstall() {
	if !quiet {
		fmt.Println("Remove the ninety program from your PATH; nothing else was installed.")
	}
}
