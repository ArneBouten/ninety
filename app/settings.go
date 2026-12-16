package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Layout keeps the panel sizes the user chose.
type Layout struct {
	Files     bool `json:"files"`
	Vars      bool `json:"vars"`
	Output    bool `json:"output"`
	FilesW    int  `json:"filesW"`
	VarsW     int  `json:"varsW"`
	OutputPct int  `json:"outputPct"`
	// OutlineHidden folds the output's outline away; it shows by default.
	OutlineHidden bool `json:"outlineHidden"`
}

type settings struct {
	Mplus    string   `json:"mplus"`
	Recent   []string `json:"recent"`
	FontSize int      `json:"fontSize"`
	Width    int      `json:"width"`
	Height   int      `json:"height"`
	Layout   Layout   `json:"layout"`
}

var settingsMu sync.Mutex

func settingsDir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = os.TempDir()
	}
	return filepath.Join(d, "Ninety")
}

func loadSettings() settings {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	st := settings{FontSize: 13, Layout: Layout{Vars: true, Output: true, FilesW: 220, VarsW: 280, OutputPct: 44}}
	if b, err := os.ReadFile(filepath.Join(settingsDir(), "settings.json")); err == nil {
		json.Unmarshal(b, &st)
	}
	if st.FontSize < 9 || st.FontSize > 28 {
		st.FontSize = 13
	}
	return st
}

func saveSettings(st settings) {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	os.MkdirAll(settingsDir(), 0o755)
	b, _ := json.MarshalIndent(st, "", "  ")
	p := filepath.Join(settingsDir(), "settings.json")
	os.WriteFile(p+".tmp", b, 0o644)
	os.Rename(p+".tmp", p)
}

func addRecent(path string) {
	if !strings.EqualFold(filepath.Ext(path), ".inp") {
		return
	}
	st := loadSettings()
	out := []string{path}
	for _, p := range st.Recent {
		if !strings.EqualFold(p, path) && len(out) < 12 {
			out = append(out, p)
		}
	}
	st.Recent = out
	saveSettings(st)
}
