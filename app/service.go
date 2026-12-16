package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ArneBouten/ninety/lavaan"
	"github.com/ArneBouten/ninety/prep"
	"github.com/ArneBouten/ninety/tidy"
	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/text/encoding/charmap"
)

// Service is what the window calls.
type Service struct {
	app       *application.App
	win       *application.WebviewWindow
	startFile string
	ready     bool
	dirty     bool

	mu   sync.Mutex
	cmd  *exec.Cmd
	menu *menus
}

func NewService() *Service { return &Service{} }

func (s *Service) emit(name string, data any) {
	if s.app != nil {
		s.app.Event.Emit(name, data)
	}
}

// Init is what the window needs at start.
type Init struct {
	Version   string   `json:"version"`
	Platform  string   `json:"platform"`
	Mplus     string   `json:"mplus"`
	MplusName string   `json:"mplusName"`
	Recent    []string `json:"recent"`
	StartFile string   `json:"startFile"`
	FontSize  int      `json:"fontSize"`
	Layout    Layout   `json:"layout"`
	AutoRun   bool     `json:"autoRun"` // NINETY_AUTORUN=1: run the start file once (smoke tests)
	Theme     string   `json:"theme"`   // NINETY_THEME=light or dark; empty follows the system
}

func (s *Service) Init() Init {
	st := loadSettings()
	mp := st.Mplus
	if mp == "" || !exists(mp) {
		mp = findMplus()
	}
	s.ready = true
	return Init{Version: version, Platform: platform(), Mplus: mp, MplusName: mplusName(mp),
		Recent: existing(st.Recent), StartFile: s.startFile, FontSize: st.FontSize, Layout: st.Layout,
		AutoRun: os.Getenv("NINETY_AUTORUN") == "1", Theme: os.Getenv("NINETY_THEME")}
}

// SetDirty tells the app whether there are unsaved changes, for the close check.
func (s *Service) SetDirty(d bool) { s.dirty = d }

// Quit closes the app after the window has dealt with unsaved changes.
func (s *Service) Quit() {
	s.dirty = false
	if s.app != nil {
		s.app.Quit()
	}
}

func (s *Service) SetTitle(t string) {
	if s.win != nil {
		s.win.SetTitle(t)
	}
}

// SaveLayout keeps panel sizes, font size and window size between sessions.
func (s *Service) SaveLayout(l Layout, fontSize int) {
	st := loadSettings()
	st.Layout, st.FontSize = l, fontSize
	if s.win != nil {
		st.Width, st.Height = s.win.Size()
	}
	saveSettings(st)
}

// ---- files ----

// Doc is a file opened in the editor.
type Doc struct {
	Path    string `json:"path"`
	Text    string `json:"text"`
	OutPath string `json:"outPath"`
	Out     string `json:"out"`
	OutTime int64  `json:"outTime"`
	Plots   bool   `json:"plots"`
}

func (s *Service) OpenDialog() (string, error) {
	return s.app.Dialog.OpenFile().SetTitle("Open").
		AddFilter("Mplus input (*.inp)", "*.inp").
		AddFilter("Mplus output (*.out)", "*.out").
		AddFilter("All files", "*.*").PromptForSingleSelection()
}

func (s *Service) SaveDialog(name string) (string, error) {
	p, err := s.app.Dialog.SaveFile().SetFilename(name).
		AddFilter("Mplus input (*.inp)", "*.inp").PromptForSingleSelection()
	if err == nil && p != "" && filepath.Ext(p) == "" {
		p += ".inp"
	}
	return p, err
}

// DataDialog lets the user pick a data file; it returns a path relative to dir when it can.
func (s *Service) DataDialog(dir string) (string, error) {
	p, err := s.app.Dialog.OpenFile().SetTitle("Choose data file").
		AddFilter("Data files", "*.sav;*.zsav;*.xlsx;*.xlsm;*.csv;*.tsv;*.txt;*.dat").
		AddFilter("All files", "*.*").PromptForSingleSelection()
	if err != nil || p == "" {
		return "", err
	}
	if dir != "" {
		if rel, err := filepath.Rel(dir, p); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel), nil
		}
	}
	return p, nil
}

// ReadDoc opens an input, with its latest output when there is one.
func (s *Service) ReadDoc(path string) (Doc, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Doc{}, friendly(err)
	}
	d := Doc{Path: path, Text: decode(b)}
	if strings.EqualFold(filepath.Ext(path), ".out") {
		d.OutPath, d.Out = path, d.Text
		d.Text = ""
		if fi, err := os.Stat(path); err == nil {
			d.OutTime = fi.ModTime().UnixMilli()
		}
	} else {
		d.OutPath = strings.TrimSuffix(path, filepath.Ext(path)) + ".out"
		if fi, err := os.Stat(d.OutPath); err == nil {
			if ob, err := os.ReadFile(d.OutPath); err == nil {
				d.Out, d.OutTime = decode(ob), fi.ModTime().UnixMilli()
			}
		}
	}
	d.Plots = exists(strings.TrimSuffix(d.OutPath, filepath.Ext(d.OutPath)) + ".gh5")
	addRecent(path)
	return d, nil
}

// Exists reports whether a file is there, such as the input next to an output.
func (s *Service) Exists(path string) bool { return exists(path) }

// SaveDoc writes the input as the user wrote it. Before overwriting, the previous
// version goes to Ninety's backup folder.
func (s *Service) SaveDoc(path, text string) error {
	if old, err := os.ReadFile(path); err == nil && string(old) != text {
		backup(path, old)
	}
	tmp := path + ".ninety-tmp"
	if err := os.WriteFile(tmp, []byte(text), 0o644); err != nil {
		return friendly(err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return friendly(err)
	}
	addRecent(path)
	return nil
}

// Entry is a file in the input's folder.
type Entry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Kind string `json:"kind"` // inp, out, data, dir
}

// Folder lists the inputs, outputs and data files in dir.
func (s *Service) Folder(dir string) []Entry {
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []Entry
	for _, e := range es {
		n := e.Name()
		if strings.HasPrefix(n, ".") || strings.HasPrefix(n, "_") {
			continue
		}
		kind := ""
		switch strings.ToLower(filepath.Ext(n)) {
		case ".inp":
			kind = "inp"
		case ".out":
			kind = "out"
		case ".sav", ".zsav", ".xlsx", ".xlsm", ".csv", ".tsv", ".txt", ".dat":
			kind = "data"
		}
		if e.IsDir() {
			kind = "dir"
		}
		if kind != "" {
			out = append(out, Entry{n, filepath.Join(dir, n), kind})
		}
	}
	order := map[string]int{"dir": 0, "inp": 1, "out": 2, "data": 3}
	sort.SliceStable(out, func(i, j int) bool {
		if order[out[i].Kind] != order[out[j].Kind] {
			return order[out[i].Kind] < order[out[j].Kind]
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// ---- data ----

// Data reads the input's data file for the variables panel.
func (s *Service) Data(path, text string) (*prep.DataInfo, error) {
	if path == "" {
		return nil, nil
	}
	return prep.Data(path, text)
}

// Answer records whether a value in a data file means missing.
func (s *Service) Answer(path, dataFile string, code float64, missing bool) error {
	return prep.Answer(path, dataFile, code, missing)
}

// ---- run ----

// RunStart is what happens when the user presses Run.
type RunStart struct {
	Started   bool            `json:"started"`
	Questions []prep.Question `json:"questions,omitempty"`
	Problems  []prep.Problem  `json:"problems,omitempty"`
	Full      string          `json:"full,omitempty"`
	Error     string          `json:"error,omitempty"`
}

// RunDone arrives as the event "run:done".
type RunDone struct {
	Path    string  `json:"path"`
	OutPath string  `json:"outPath"`
	Out     string  `json:"out"`
	Seconds float64 `json:"seconds"`
	Stopped bool    `json:"stopped"`
	Error   string  `json:"error,omitempty"`
	Plots   bool    `json:"plots"`
}

// Run prepares the input and starts Mplus. With force, problems at warning level don't stop it.
func (s *Service) Run(path, text, mplusExe string, force bool) RunStart {
	if mplusExe == "" || !exists(mplusExe) {
		return RunStart{Error: "mplus-missing"}
	}
	res, err := prep.Prepare(path, text)
	if err != nil {
		return RunStart{Error: err.Error()}
	}
	if len(res.Questions) > 0 {
		return RunStart{Questions: res.Questions, Problems: res.Problems}
	}
	if res.Errors() > 0 && !force {
		return RunStart{Problems: res.Problems, Full: res.Full}
	}
	s.mu.Lock()
	if s.cmd != nil {
		s.mu.Unlock()
		return RunStart{Error: "Mplus is already running."}
	}
	dir := filepath.Dir(res.Input)
	rel, _ := filepath.Rel(dir, res.FullPath)
	cmd := exec.Command(mplusExe, rel, filepath.Base(res.OutPath))
	cmd.Dir = dir
	hideConsole(cmd)
	stdout, _ := cmd.StdoutPipe()
	cmd.Stderr = cmd.Stdout
	start := time.Now()
	if err := cmd.Start(); err != nil {
		s.mu.Unlock()
		return RunStart{Error: "Mplus could not start: " + err.Error()}
	}
	s.cmd = cmd
	s.mu.Unlock()

	go func() {
		if stdout != nil {
			sc := bufio.NewScanner(stdout)
			last := time.Time{}
			for sc.Scan() {
				l := strings.TrimSpace(sc.Text())
				if l != "" && time.Since(last) > 150*time.Millisecond {
					s.emit("run:log", l)
					last = time.Now()
				}
			}
		}
		werr := cmd.Wait()
		s.mu.Lock()
		stopped := s.cmd == nil
		s.cmd = nil
		s.mu.Unlock()
		d := RunDone{Path: res.Input, OutPath: res.OutPath, Seconds: time.Since(start).Seconds(), Stopped: stopped}
		if b, err := os.ReadFile(res.OutPath); err == nil {
			if fi, _ := os.Stat(res.OutPath); fi != nil && !fi.ModTime().Before(start.Add(-2*time.Second)) {
				d.Out = decode(b)
			}
		}
		if d.Out == "" && !stopped {
			d.Error = "Mplus stopped without writing an output."
			if werr != nil {
				d.Error += " " + werr.Error()
			}
		}
		d.Plots = exists(strings.TrimSuffix(res.OutPath, ".out") + ".gh5")
		s.emit("run:done", d)
	}()
	return RunStart{Started: true, Problems: res.Problems, Full: res.Full}
}

// Stop ends a running Mplus.
func (s *Service) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd != nil && s.cmd.Process != nil {
		p := s.cmd.Process
		s.cmd = nil
		killTree(p)
	}
}

// Check returns the problems Ninety finds without running, for the editor's gutter.
func (s *Service) Check(text string) []prep.Problem {
	r := tidy.Tidy(text, tidy.Options{})
	var out []prep.Problem
	for _, p := range r.Problems {
		out = append(out, prep.Problem{Level: p.Level.String(), Line: p.Line, Msg: p.Msg})
	}
	return out
}

// Lint checks the input while it is being written: the full check for a saved input,
// the syntax only for a new one.
func (s *Service) Lint(path, text string) []prep.Problem {
	if path == "" {
		return s.Check(text)
	}
	p, err := prep.Check(path, text)
	if err != nil {
		return s.Check(text)
	}
	return p
}

// ---- export, Mplus programs ----

// Export writes a folder that runs in plain Mplus and shows it.
func (s *Service) Export(path, text string, onlyUsed bool) (string, error) {
	dir, err := prep.Export(path, text, onlyUsed)
	if err != nil {
		return "", err
	}
	reveal(dir)
	return dir, nil
}

// ChooseMplus asks for the Mplus program and remembers it.
func (s *Service) ChooseMplus() (Init, error) {
	p, err := s.app.Dialog.OpenFile().SetTitle("Where is Mplus?").
		AddFilter("Mplus", mplusFilter()).PromptForSingleSelection()
	if err != nil || p == "" {
		return s.Init(), err
	}
	st := loadSettings()
	st.Mplus = p
	saveSettings(st)
	return s.Init(), nil
}

func (s *Service) OpenPlots(outPath, mplusExe string) error {
	return openInMplusEditor(mplusExe, outPath)
}
func (s *Service) OpenDiagram(outPath, mplusExe string) error {
	return openDiagrammer(mplusExe, outPath)
}
func (s *Service) OpenURL(u string) { openURL(u) }
func (s *Service) Reveal(p string)  { reveal(p) }

// Lavaan converts lavaan model syntax to Mplus.
type LavaanResult struct {
	Text  string   `json:"text"`
	Notes []string `json:"notes"`
}

func (s *Service) Lavaan(text string, withHeader bool) LavaanResult {
	r := lavaan.Convert(text)
	return LavaanResult{Text: r.Text(withHeader), Notes: r.Notes}
}

func (s *Service) LooksLavaan(text string) bool { return lavaan.Looks(text) }

// ---- helpers ----

// decode reads Mplus files, which are Windows-1252 on Windows and often UTF-8 elsewhere.
func decode(b []byte) string {
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		b = b[3:]
	}
	if utf8.Valid(b) {
		return string(b)
	}
	if s, err := charmap.Windows1252.NewDecoder().Bytes(b); err == nil {
		return string(s)
	}
	return string(b)
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return p != "" && err == nil
}

func existing(ps []string) []string {
	var out []string
	for _, p := range ps {
		if exists(p) {
			out = append(out, p)
		}
	}
	return out
}

func friendly(err error) error {
	switch {
	case os.IsNotExist(err):
		return fmt.Errorf("the file isn't there anymore")
	case os.IsPermission(err):
		return fmt.Errorf("Ninety isn't allowed to change this file (it may be read-only or open elsewhere)")
	}
	return err
}

func backup(path string, old []byte) {
	dir := filepath.Join(settingsDir(), "backups")
	os.MkdirAll(dir, 0o755)
	name := fmt.Sprintf("%s %s", time.Now().Format("2006-01-02 150405"), filepath.Base(path))
	os.WriteFile(filepath.Join(dir, name), old, 0o644)
	// Keep the last 200 versions.
	es, _ := os.ReadDir(dir)
	if len(es) > 200 {
		for _, e := range es[:len(es)-200] {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
