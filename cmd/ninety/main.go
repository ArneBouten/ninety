// Command ninety tidies Mplus input files and runs them in Mplus.
//
//	ninety                 install (or show where to find it)
//	ninety tidy FILE...    tidy files in place and print what changed
//	ninety check FILE...   print problems without changing anything
//	ninety run FILE        tidy, then run in Mplus and open the output
//	ninety undo FILE       put back the version from before the last tidy
//	ninety install         add Ninety to the right-click menu
//	ninety uninstall
//
// menu-tidy is the right-click Tidy: like tidy, but it answers in a dialog.
// tidy, check and the right-click actions exit with 1 when Ninety finds an error.
package main

import (
	"errors"
	"fmt"
	"hash/fnv"
	"runtime"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ArneBouten/ninety/tidy"
)

var version = "dev"

// quiet skips the closing dialog, for scripted uninstalls (Windows and Mac).
var quiet bool

// The right-click actions, in menu order, with one label on every platform.
type action struct{ verb, label string }

var actions = []action{
	{"run", "Tidy and run in Mplus"},
	{"menu-tidy", "Tidy"},
	{"undo", "Undo last tidy"},
}

const appName = "Ninety"

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		defaultAction()
		return
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "tidy", "check":
		attachConsole()
		os.Exit(cli(rest, cmd == "tidy"))
	case "run":
		each(rest, menuRun)
	case "menu-tidy":
		each(rest, menuTidy)
	case "undo":
		each(rest, menuUndo)
	case "install":
		install(false)
	case "uninstall":
		quiet = len(rest) > 0 && rest[0] == "--quiet"
		uninstall()
	case "version", "--version", "-v":
		attachConsole()
		fmt.Println("ninety", version)
	case "help", "--help", "-h":
		attachConsole()
		fmt.Print(usage)
	default:
		if strings.EqualFold(filepath.Ext(cmd), ".inp") {
			each(args, menuTidy) // a file dropped on the program
			return
		}
		attachConsole()
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
}

const usage = `Ninety tidies Mplus input files.

  ninety tidy FILE...    tidy files in place and print what changed
  ninety check FILE...   print problems, change nothing (exit 1 on errors)
  ninety run FILE        tidy, run in Mplus, open the output
  ninety undo FILE       put back the version from before the last tidy
  ninety install         add Ninety to the right-click menu
  ninety uninstall
`

func each(files []string, f func(string)) {
	for _, p := range files {
		f(p)
	}
}

// ---- tidying files ----

func readHead(path string) ([]byte, error) {
	fi, err := os.Stat(path)
	if err != nil && !utf8.ValidString(path) {
		// A name written in Windows-1252, as the Mplus editor saves it.
		if p, derr := charmap.Windows1252.NewDecoder().String(path); derr == nil {
			path = p
			fi, err = os.Stat(path)
		}
	}
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b := make([]byte, 64<<10)
	n, err := io.ReadFull(f, b)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return b[:n], nil
}

func process(path string, write bool) (tidy.Result, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return tidy.Result{}, friendly(path, err)
	}
	abs, _ := filepath.Abs(path)
	r := tidy.Tidy(string(b), tidy.Options{Dir: filepath.Dir(abs), ReadHead: readHead})
	if text, note := mplusEncoding(r.Text); note != "" {
		r.Text = text
		r.Changes = append(r.Changes, note)
		r.Changed = true
	}
	if write && r.Changed {
		if err := backup(abs, b); err != nil {
			return r, fmt.Errorf("could not save a backup, so nothing was changed: %w", err)
		}
		if err := writeAtomic(abs, []byte(r.Text)); err != nil {
			return r, friendly(path, err)
		}
	}
	return r, nil
}

// mplusEncoding converts a tidied UTF-8 file with accented letters to the Windows text
// encoding (Windows-1252) that Mplus for Windows reads; otherwise Mplus can't find
// a data file such as données.dat. Files that are plain ASCII stay as they are.
func mplusEncoding(text string) (string, string) {
	if runtime.GOOS != "windows" || !utf8.ValidString(text) || isASCII([]byte(text)) {
		return text, ""
	}
	out, err := charmap.Windows1252.NewEncoder().String(text)
	if err != nil {
		return text, "" // has characters Windows-1252 lacks: leave it
	}
	return out, "Saved in the Windows text encoding Mplus reads, so accented letters work."
}

func isASCII(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 {
			return false
		}
	}
	return true
}

// userError is a message written for the person using Ninety.
type userError string

func (e userError) Error() string { return string(e) }

// friendly turns file errors into words a user can act on.
func friendly(path string, err error) error {
	name := filepath.Base(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return userError("Ninety can't find " + name + ".")
	case errors.Is(err, os.ErrPermission), strings.Contains(err.Error(), "being used by another process"):
		return userError("Ninety can't change " + name + ". It may be read-only or open in a program that locks it.")
	}
	return fmt.Errorf("%s: %v", name, err)
}

func writeAtomic(path string, data []byte) error {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target // write through a link, don't replace it
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".ninety-*")
	if err != nil {
		return os.WriteFile(path, data, info.Mode().Perm())
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	serr := tmp.Sync()
	cerr := tmp.Close()
	if err := errors.Join(werr, serr, cerr); err != nil {
		os.Remove(name)
		return err
	}
	os.Chmod(name, info.Mode().Perm())
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return os.WriteFile(path, data, info.Mode().Perm())
	}
	return nil
}

func cli(files []string, write bool) int {
	if len(files) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	code := 0
	for _, f := range files {
		r, err := process(f, write)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			code = 1
			continue
		}
		fmt.Print(report(f, r, write))
		if r.Errors() > 0 {
			code = 1
		}
	}
	return code
}

func report(path string, r tidy.Result, showChanges bool) string {
	var b strings.Builder
	name := filepath.Base(path)
	if showChanges && len(r.Changes) > 0 {
		for _, c := range r.Changes {
			fmt.Fprintf(&b, "%s: %s\n", name, c)
		}
	}
	for _, p := range r.Problems {
		fmt.Fprintf(&b, "%s\n", problemLine(name, p))
	}
	if b.Len() == 0 {
		fmt.Fprintf(&b, "%s: nothing to change.\n", name)
	}
	return b.String()
}

// shown makes text readable on screen when it holds a file name in Windows-1252.
func shown(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	if d, err := charmap.Windows1252.NewDecoder().String(s); err == nil {
		return d
	}
	return strings.ToValidUTF8(s, "?")
}

func problemLine(name string, p tidy.Problem) string {
	p.Msg = shown(p.Msg)
	where := name
	if p.Line > 0 {
		where = fmt.Sprintf("%s line %d", name, p.Line)
	}
	return fmt.Sprintf("%s (%s): %s", where, p.Level, p.Msg)
}

// ---- right-click actions ----

func checkInput(path string) bool {
	if !strings.EqualFold(filepath.Ext(path), ".inp") {
		alert(appName, filepath.Base(path)+" is not an Mplus input file (.inp).")
		return false
	}
	return true
}

func dialogProblems(r tidy.Result) string {
	var lines []string
	for _, p := range r.Problems {
		if p.Level == tidy.Note {
			continue
		}
		if p.Line > 0 {
			lines = append(lines, fmt.Sprintf("Line %d: %s", p.Line, shown(p.Msg)))
		} else {
			lines = append(lines, shown(p.Msg))
		}
	}
	return strings.Join(lines, "\n")
}

func menuTidy(path string) {
	if !checkInput(path) {
		return
	}
	r, err := process(path, true)
	if err != nil {
		alert(appName, err.Error())
		return
	}
	var parts []string
	if len(r.Changes) > 0 {
		parts = append(parts, strings.Join(r.Changes, "\n"))
	}
	if s := dialogProblems(r); s != "" {
		parts = append(parts, s)
	}
	for _, p := range r.Problems {
		if p.Level == tidy.Note {
			parts = append(parts, shown(p.Msg))
		}
	}
	if len(parts) == 0 {
		alert(appName, filepath.Base(path)+" is already tidy.")
		return
	}
	alert(appName, filepath.Base(path)+"\n\n"+strings.Join(parts, "\n\n"))
}

func menuRun(path string) {
	if !checkInput(path) {
		return
	}
	r, err := process(path, true)
	if err != nil {
		alert(appName, err.Error())
		return
	}
	if s := dialogProblems(r); s != "" {
		if !confirm(appName, filepath.Base(path)+"\n\n"+s, "Run anyway") {
			return
		}
	}
	mplus := findMplus()
	if mplus == "" {
		alert(appName, "Ninety can't find Mplus on this computer. The file is tidied; run it from the Mplus editor.")
		return
	}
	abs, _ := filepath.Abs(path)
	out := strings.TrimSuffix(abs, filepath.Ext(abs)) + ".out"
	start := time.Now()
	if err := runMplus(mplus, abs, out); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			alert(appName, "Ninety couldn't start Mplus ("+mplus+"). Run the file from the Mplus editor instead.")
			return
		}
		// Mplus exits with an error code when the input has errors; its output says why.
	}
	if fi, err := os.Stat(out); err != nil || fi.ModTime().Before(start.Add(-2*time.Second)) {
		alert(appName, "Mplus didn't write "+filepath.Base(out)+".")
		return
	}
	openFile(out)
}

func menuUndo(path string) {
	abs, _ := filepath.Abs(path)
	ok, err := restore(abs)
	switch {
	case err != nil:
		alert(appName, err.Error())
	case !ok:
		alert(appName, "Ninety has no earlier version of "+filepath.Base(path)+".")
	default:
		alert(appName, filepath.Base(path)+" is back to how it was before the last tidy.")
	}
}

// ---- finding and running Mplus ----

func findOnPath(names ...string) string {
	for _, n := range names {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}

func firstExisting(paths ...string) string {
	for _, p := range paths {
		if matches, _ := filepath.Glob(p); len(matches) > 0 {
			return matches[len(matches)-1]
		}
	}
	return ""
}

// ---- backups ----

// storeDir is where backups live; NINETY_DATA moves it (for tests).
func storeDir() string {
	if d := os.Getenv("NINETY_DATA"); d != "" {
		return d
	}
	return dataDir()
}

func backupDir(abs string) string {
	key := abs
	if caseInsensitiveFS {
		key = strings.ToLower(abs)
	}
	h := fnv.New64a()
	h.Write([]byte(key))
	return filepath.Join(storeDir(), "backups", fmt.Sprintf("%016x", h.Sum64()))
}

func backup(abs string, data []byte) error {
	dir := backupDir(abs)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	name := fmt.Sprintf("%d_%s", time.Now().UnixNano(), filepath.Base(abs))
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		return err
	}
	entries := backupsOf(dir, abs)
	for i := 0; i < len(entries)-20; i++ {
		os.Remove(filepath.Join(dir, entries[i]))
	}
	return nil
}

// backupsOf lists the backups of one file, oldest first.
func backupsOf(dir, abs string) []string {
	entries, _ := os.ReadDir(dir)
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), "_"+filepath.Base(abs)) {
			out = append(out, e.Name())
		}
	}
	return out
}

// restore puts back the newest backup. The text it replaces is kept in "undone",
// so edits made after the tidy are never lost.
func restore(abs string) (bool, error) {
	dir := backupDir(abs)
	entries := backupsOf(dir, abs)
	if len(entries) == 0 {
		return false, nil
	}
	last := filepath.Join(dir, entries[len(entries)-1])
	data, err := os.ReadFile(last)
	if err != nil {
		return false, err
	}
	if cur, err := os.ReadFile(abs); err == nil {
		undone := filepath.Join(dir, "undone")
		if os.MkdirAll(undone, 0o755) == nil {
			os.WriteFile(filepath.Join(undone, fmt.Sprintf("%d_%s", time.Now().UnixNano(), filepath.Base(abs))), cur, 0o644)
		}
	}
	if err := writeAtomic(abs, data); err != nil {
		return false, err
	}
	os.Remove(last)
	return true, nil
}
