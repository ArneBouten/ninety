// Package prep turns the input a researcher writes into the full input Mplus runs:
// it reads the data file they already have, writes it as Mplus data when it changed,
// fills in NAMES and MISSING, points FILE at the converted data, and tidies the result
// (USEVARIABLES, 90 characters, checks). Everything it writes lives in a .ninety folder
// next to the input; the input and the data file are never changed.
package prep

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ArneBouten/ninety/data"
	"github.com/ArneBouten/ninety/tidy"
	"golang.org/x/text/encoding/charmap"
)

// Dir is the folder next to an input where Ninety keeps what it builds.
const Dir = ".ninety"

// Var is one data column as the editor shows it.
type Var struct {
	Name        string            `json:"name"`               // Mplus name
	Original    string            `json:"original,omitempty"` // name in the file, when it differs
	Label       string            `json:"label,omitempty"`
	Text        bool              `json:"text,omitempty"`
	Used        bool              `json:"used,omitempty"`
	ValueLabels []data.ValueLabel `json:"valueLabels,omitempty"`
	Missing     string            `json:"missing,omitempty"` // declared in the file, as text
	TextExample string            `json:"textExample,omitempty"`
	TextRow     int               `json:"textRow,omitempty"`
}

// DataInfo describes the input's data file.
type DataInfo struct {
	Path      string   `json:"path"`
	Name      string   `json:"name"`
	Rows      int      `json:"rows"`
	Vars      []Var    `json:"vars"`
	Converted bool     `json:"converted"` // Ninety writes it as Mplus data
	Notes     []string `json:"notes,omitempty"`
	Error     string   `json:"error,omitempty"`
}

// Question asks the user about a value that may be a missing-data code.
type Question struct {
	DataFile string   `json:"dataFile"`
	Code     float64  `json:"code"`
	Rows     int      `json:"rows"`
	Vars     []string `json:"vars"`
}

// Problem is something the user should know before Mplus runs.
type Problem struct {
	Level string `json:"level"` // error, warning, note
	Line  int    `json:"line"`  // line in the user's input, 0 when unknown
	Msg   string `json:"msg"`
}

// Result is a prepared run.
type Result struct {
	Input     string     `json:"input"`
	FullPath  string     `json:"fullPath"`
	OutPath   string     `json:"outPath"`
	Full      string     `json:"full"`
	Data      *DataInfo  `json:"data,omitempty"`
	Questions []Question `json:"questions,omitempty"`
	Problems  []Problem  `json:"problems,omitempty"`
}

// Errors counts problems at error level.
func (r *Result) Errors() int {
	n := 0
	for _, p := range r.Problems {
		if p.Level == "error" {
			n++
		}
	}
	return n
}

// cached is what Ninety remembers about a converted data file.
type cached struct {
	Version  int                `json:"version"`
	Size     int64              `json:"size"`
	Mtime    int64              `json:"mtime"`
	Answers  string             `json:"answers"`
	Rows     int                `json:"rows"`
	Vars     []Var              `json:"vars"`
	Notes    []string           `json:"notes,omitempty"`
	Suspects []data.Suspect     `json:"suspects,omitempty"`
	HasNaN   map[string]bool    `json:"hasNaN,omitempty"`
	DupIDs   map[string]float64 `json:"dupIDs,omitempty"`
	Variance map[string]float64 `json:"variance,omitempty"`
}

const cacheVersion = 5

// Prepare builds the full input for the input at path whose current text is src.
// It writes the full input and, when needed, the converted data into the .ninety folder.
func Prepare(path, src string) (*Result, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(abs)
	base := strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))
	nd := filepath.Join(dir, Dir)
	if err := os.MkdirAll(nd, 0o755); err != nil {
		return nil, fmt.Errorf("Ninety can't create its folder next to the input: %w", err)
	}
	hide(nd)
	res := &Result{
		Input:    abs,
		FullPath: filepath.Join(nd, base+".inp"),
		OutPath:  filepath.Join(dir, base+".out"),
	}
	text, err := build(res, dir, src, buildOpts{})
	if err != nil {
		return nil, err
	}
	res.Full = text
	if err := writeInput(res.FullPath, text); err != nil {
		return nil, err
	}
	return res, nil
}

// Data reads what the input's data file holds, for the variables panel, without running.
// It converts the file when it changed since the last time.
func Data(path, src string) (*DataInfo, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	res := &Result{Input: abs}
	if _, err := build(res, filepath.Dir(abs), src, buildOpts{dataOnly: true}); err != nil {
		return nil, err
	}
	return res.Data, nil
}

// Check finds the problems Prepare would find, for checks while typing. It writes
// neither the full input nor the data.
func Check(path, src string) ([]Problem, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	res := &Result{Input: abs}
	if _, err := build(res, filepath.Dir(abs), src, buildOpts{check: true}); err != nil {
		return nil, err
	}
	return res.Problems, nil
}

type buildOpts struct {
	dataOnly bool
	check    bool   // find the problems, write no data
	export   string // folder to write a self-contained copy into
	subset   bool   // export only the variables the model uses
}

var marker = regexp.MustCompile(`(?im)^[ \t]*!\s*Ninety keeps USEVARIABLES up to date.*\n?`)

func build(res *Result, dir, src string, o buildOpts) (string, error) {
	src = strings.ReplaceAll(strings.ReplaceAll(src, "\r\n", "\n"), "\r", "\n")
	info := tidy.Inspect(src)
	text := src
	nd := filepath.Join(dir, Dir)
	outDir, runDir := nd, dir
	if o.export != "" {
		outDir, runDir = o.export, o.export
	}

	if info.DataFile != "" {
		dp := info.DataFile
		if !filepath.IsAbs(dp) {
			dp = filepath.Join(dir, dp)
		}
		di := &DataInfo{Path: dp, Name: filepath.Base(dp)}
		res.Data = di
		if _, err := os.Stat(dp); err != nil {
			di.Error = "not found"
			res.Problems = append(res.Problems, Problem{"error", info.DataFileSpan.StartLine + 1,
				fmt.Sprintf("The data file %s isn't in %s.", filepath.Base(dp), filepath.Dir(dp))})
			return src, nil
		}
		if why := unreadable(dp); why != "" {
			di.Error = why
			res.Problems = append(res.Problems, Problem{"error", info.DataFileSpan.StartLine + 1, why})
			return src, nil
		}
		if data.Convertible(dp) {
			text = convertAndFill(res, di, nd, outDir, dir, text, info, o)
			if o.dataOnly {
				return text, nil
			}
			if res.Errors() > 0 && !tidy.Inspect(text).HasNames {
				// Without NAMES the full check can't run; show the syntax mistakes, so
				// one run still reports everything to fix.
				syntaxProblems(res, src)
				return text, nil
			}
		} else {
			di.Rows = -1
			if o.export != "" {
				// A .dat file goes along as it is.
				if err := copyFile(dp, filepath.Join(o.export, filepath.Base(dp))); err != nil {
					return "", err
				}
				text = replaceFile(text, info, filepath.Base(dp))
			}
			// Otherwise FILE stays as written: Mplus runs in the input's folder, and
			// reads relative paths from there.
			if o.dataOnly {
				return text, nil
			}
		}
	} else if o.dataOnly {
		return text, nil
	}

	// Tidy: USEVARIABLES, 90 characters, checks.
	opt := tidy.Options{Dir: runDir, ReadHead: readHead}
	if o.check && res.Data != nil && res.Data.Converted {
		// The check writes no data, so there is no converted file to look at yet.
		opt.ReadHead = nil
	}
	tr := tidy.Tidy(text, opt)
	text = marker.ReplaceAllString(tr.Text, "")
	for _, p := range tr.Problems {
		line := 0
		if p.Line > 0 {
			line = findLine(src, tr.Text, p.Line)
		}
		res.Problems = append(res.Problems, Problem{p.Level.String(), line, p.Msg})
	}
	if res.Data != nil && res.Data.Vars != nil {
		used := tidy.Inspect(text).Used
		set := map[string]bool{}
		for _, u := range used {
			set[strings.ToUpper(u)] = true
		}
		for i := range res.Data.Vars {
			res.Data.Vars[i].Used = set[strings.ToUpper(res.Data.Vars[i].Name)]
		}
	}
	return text, nil
}

// syntaxProblems adds the mistakes in the input itself (semicolons, line length,
// statements under the wrong command) when the data problems stop the full check.
func syntaxProblems(res *Result, src string) {
	tr := tidy.Tidy(src, tidy.Options{})
	for _, p := range tr.Problems {
		if p.Level == tidy.Error && (strings.HasPrefix(p.Msg, "Missing semicolon") || strings.HasPrefix(p.Msg, "Line is") || strings.Contains(p.Msg, "belong under MODEL")) {
			res.Problems = append(res.Problems, Problem{"error", findLine(src, tr.Text, p.Line), p.Msg})
		}
	}
}

// findLine maps a line of the built text back to the user's input by its content.
func findLine(src, built string, n int) int {
	bl := strings.Split(built, "\n")
	if n < 1 || n > len(bl) {
		return 0
	}
	want := strings.TrimSpace(bl[n-1])
	for i, l := range strings.Split(src, "\n") {
		if want != "" && strings.Contains(l, want) {
			return i + 1
		}
	}
	return 0
}

func convertAndFill(res *Result, di *DataInfo, nd, outDir, dir, text string, info tidy.Info, o buildOpts) string {
	di.Converted = true
	answers := loadAnswers(nd)[filepath.Base(di.Path)]
	c, ds, err := load(di.Path, nd, answers)
	if err != nil {
		di.Error = err.Error()
		res.Problems = append(res.Problems, Problem{"error", info.DataFileSpan.StartLine + 1,
			fmt.Sprintf("%s: %v", filepath.Base(di.Path), err)})
		return text
	}
	di.Rows, di.Vars, di.Notes = c.Rows, append([]Var(nil), c.Vars...), c.Notes

	// Columns: all numeric ones, or the ones NAMES lists when the user wrote NAMES.
	var cols []string
	if info.HasNames {
		for _, n := range info.Names {
			k := indexOf(c.Vars, n)
			switch {
			case k < 0:
				res.Problems = append(res.Problems, Problem{"error", 0,
					fmt.Sprintf("NAMES lists %s, which isn't in %s.", n, di.Name)})
			case c.Vars[k].Text:
				res.Problems = append(res.Problems, Problem{"error", 0, textMsg(c.Vars[k], di.Name)})
			default:
				cols = append(cols, c.Vars[k].Name)
			}
		}
	} else {
		for _, v := range c.Vars {
			if !v.Text {
				cols = append(cols, v.Name)
			}
		}
	}

	datName := strings.TrimSuffix(di.Name, filepath.Ext(di.Name)) + ".dat"
	// Mplus runs in the input's folder and reads FILE relative to it.
	fileRef := filepath.Join(Dir, datName)
	if o.export != "" {
		fileRef = datName
	}
	text = replaceFile(text, info, fileRef)
	text = mapNames(text, c.Vars)
	if !info.HasNames {
		text = insertNames(text, cols)
	}

	// Which variables does the model use? Ask only about those.
	after := tidy.Inspect(text)
	used := after.Used
	if !info.HasNames && !after.HasUsev && after.Manual != "" && after.Manual != "there is no MODEL" {
		res.Problems = append(res.Problems, Problem{"error", 0, fmt.Sprintf(
			"Add USEVARIABLES: %s, so Ninety can't tell from MODEL which of the %d variables in %s to analyze. Without it Mplus would use all of them.",
			after.Manual, len(cols), di.Name)})
	}
	usedSet := map[string]bool{}
	for _, u := range used {
		usedSet[strings.ToUpper(u)] = true
	}
	inUse := func(n string) bool { return used == nil || usedSet[strings.ToUpper(n)] }
	for _, s := range c.Suspects {
		if _, done := answers[codeKey(s.Code)]; done {
			continue
		}
		var vs []string
		for _, v := range s.Vars {
			if inUse(v) {
				vs = append(vs, v)
			}
		}
		if len(vs) > 0 {
			res.Questions = append(res.Questions, Question{DataFile: di.Name, Code: s.Code, Rows: s.Rows, Vars: vs})
		}
	}
	// IDVARIABLE must identify one row each.
	if m := idRe.FindStringSubmatch(text); m != nil {
		if x, dup := c.DupIDs[strings.ToUpper(m[1])]; dup {
			res.Problems = append(res.Problems, Problem{"error", 0,
				fmt.Sprintf("%s is the IDVARIABLE but has the same value twice (%s) in %s.", m[1], codeKey(x), di.Name)})
		}
	}
	// Mplus refuses continuous variables with a variance above 1,000,000.
	notCont := listed(text, cols, `CATEGORICAL|NOMINAL|COUNT|CENSORED|CLUSTER|IDVARIABLE|GROUPING|WEIGHT|AUXILIARY`)
	for _, n := range used {
		u := strings.ToUpper(n)
		if v, ok := c.Variance[u]; ok && v > 1e6 && !notCont[u] {
			res.Problems = append(res.Problems, Problem{"error", 0, fmt.Sprintf(
				"%s has a variance of %s, above the 1,000,000 Mplus accepts. Rescale it in DEFINE, for example %s = %s/%s;",
				n, bigNum(v), n, n, scaleFor(v))})
		}
	}
	// BETWEEN variables must be the same for everyone in a cluster.
	// With several cluster variables (three-level models) only the lowest level, listed
	// last, is checked; cross-classified models are left alone.
	if cl := lowestCluster(text); len(cl) > 0 && !regexp.MustCompile(`(?i)CROSSCLASSIFIED`).MatchString(stripComments(text)) {
		if bw := listed(text, cols, `BETWEEN`); len(bw) > 0 {
			if ds == nil {
				ds, _ = readWithAnswers(di.Path, answers)
			}
			if ds != nil {
				res.Problems = append(res.Problems, betweenCheck(ds, cl, bw, di.Name)...)
			}
		}
	}
	// A used column that holds text can't go to Mplus.
	for _, v := range c.Vars {
		if v.Text && (usedSet[strings.ToUpper(v.Name)] || mentions(text, v.Name)) {
			res.Problems = append(res.Problems, Problem{"error", 0, textMsg(v, di.Name)})
		}
	}
	if o.dataOnly {
		return text
	}

	// MISSING: "." for every missing value, unless the user wrote MISSING.
	nan := false
	for _, n := range cols {
		if c.HasNaN[strings.ToUpper(n)] {
			nan = true
		}
	}
	missCode := ""
	if info.HasMissing {
		missCode = singleCode(info.MissingValue)
		if nan && missCode == "" {
			res.Problems = append(res.Problems, Problem{"warning", 0,
				"Ninety writes missing values as a period. Write MISSING = ALL (code) with one code, or remove MISSING and let Ninety write it."})
		}
	} else if nan {
		text = insertAfterNames(text, "MISSING = .;")
	}

	// Subset for export: NAMES lists only the variables the model uses.
	if o.subset && used != nil {
		var keep []string
		for _, n := range cols {
			if usedSet[strings.ToUpper(n)] {
				keep = append(keep, n)
			}
		}
		if len(keep) > 0 && !info.HasNames {
			text = strings.Replace(text, namesLine(cols), namesLine(keep), 1)
			cols = keep
		}
	}

	if o.check {
		return text
	}
	// Write the data when it isn't current.
	target := filepath.Join(outDir, datName)
	if info.HasNames || o.export != "" || missCode != "" || !upToDate(target, nd, di.Path, answers) {
		if ds == nil {
			if ds, err = readWithAnswers(di.Path, answers); err != nil {
				res.Problems = append(res.Problems, Problem{"error", 0, err.Error()})
				return text
			}
		}
		var idx []int
		for _, n := range cols {
			idx = append(idx, ds.Index(n))
		}
		if err := writeDat(target, ds, idx, missCode); err != nil {
			res.Problems = append(res.Problems, Problem{"error", 0, "Ninety can't write the data for Mplus: " + err.Error()})
			return text
		}
		if o.export == "" && !info.HasNames && missCode == "" {
			stamp(nd, di.Path, answers)
		}
	}
	return text
}

// unreadable explains formats that neither Ninety nor Mplus reads.
func unreadable(p string) string {
	n := filepath.Base(p)
	switch strings.ToLower(filepath.Ext(p)) {
	case ".xls", ".xlsb", ".ods":
		return fmt.Sprintf("Ninety reads Excel files saved as .xlsx. Save %s as .xlsx or .csv.", n)
	case ".dta":
		return fmt.Sprintf("Ninety doesn't read Stata files yet. Save %s as .csv (export delimited) or .sav.", n)
	case ".rds", ".rdata", ".rda":
		return fmt.Sprintf("Ninety doesn't read R files. Save the data frame with write.csv() or haven::write_sav() and use that file.")
	case ".por", ".sas7bdat":
		return fmt.Sprintf("Ninety doesn't read %s files. Save %s as .sav or .csv.", strings.ToLower(filepath.Ext(p)), n)
	}
	return ""
}

func textMsg(v Var, file string) string {
	if v.TextExample != "" {
		return fmt.Sprintf("%s holds text (\"%s\" in row %d of %s), which Mplus can't read.", v.Name, v.TextExample, v.TextRow, file)
	}
	return fmt.Sprintf("%s holds text, which Mplus can't read.", v.Name)
}

func indexOf(vs []Var, name string) int {
	for i, v := range vs {
		if strings.EqualFold(v.Name, name) {
			return i
		}
	}
	for i, v := range vs {
		if strings.EqualFold(v.Original, name) {
			return i
		}
	}
	return -1
}

var singleRe = regexp.MustCompile(`(?i)^ALL\s*\(\s*(-?[0-9.]+)\s*\)$|^(-?[0-9.]+|\*|\.)$`)

// singleCode returns the one code a MISSING statement declares for all variables.
func singleCode(v string) string {
	m := singleRe.FindStringSubmatch(strings.TrimSpace(v))
	if m == nil {
		return ""
	}
	if m[1] != "" {
		return m[1]
	}
	return m[2]
}

var idRe = regexp.MustCompile(`(?im)^[^!\n]*\bIDVARIABLE\s*(?:=|\bIS\b)\s*([A-Za-z_][A-Za-z0-9_]*)`)

// idLike reports whether a column looks like an identifier: whole numbers, nearly all different.
func idLike(col []float64) bool {
	if len(col) < 2 {
		return false
	}
	seen := map[float64]bool{}
	for _, x := range col {
		if math.IsNaN(x) {
			continue
		}
		if x != math.Trunc(x) {
			return false
		}
		seen[x] = true
	}
	return float64(len(seen)) >= 0.9*float64(len(col))
}

var headerRe = regexp.MustCompile(`(?i)^\s*(TITLE|DATA|VARIABLE|DEFINE|ANALYSIS|MODEL|OUTPUT|SAVEDATA|PLOT|MONTECARLO)\b[^:;]*:`)

// mapNames lets the user write the names from the data file: in the code (not in TITLE,
// DATA or comments) a file name that Mplus can't use becomes the Mplus name.
func mapNames(text string, vars []Var) string {
	type pair struct {
		re   *regexp.Regexp
		name string
	}
	var ps []pair
	for _, v := range vars {
		if v.Original == "" || v.Text {
			continue
		}
		re, err := regexp.Compile(`(?i)(^|[^\pL\pN_.])` + regexp.QuoteMeta(v.Original) + `($|[^\pL\pN_.])`)
		if err == nil {
			ps = append(ps, pair{re, v.Name})
		}
	}
	if len(ps) == 0 {
		return text
	}
	lines := strings.Split(text, "\n")
	skip := false
	for i, l := range lines {
		if m := headerRe.FindStringSubmatch(l); m != nil {
			cmd := strings.ToUpper(m[1])
			skip = cmd == "TITLE" || cmd == "DATA"
		}
		if skip {
			continue
		}
		code, comment := l, ""
		if k := strings.Index(l, "!"); k >= 0 {
			code, comment = l[:k], l[k:]
		}
		for _, p := range ps {
			for k := 0; k < 10 && p.re.MatchString(code); k++ {
				code = p.re.ReplaceAllString(code, "${1}"+p.name+"${2}")
			}
		}
		lines[i] = code + comment
	}
	return strings.Join(lines, "\n")
}

// mentions reports whether name appears in the code outside TITLE, DATA and comments.
func mentions(text, name string) bool {
	re, err := regexp.Compile(`(?i)(^|[^\pL\pN_.])` + regexp.QuoteMeta(name) + `($|[^\pL\pN_.])`)
	if err != nil {
		return false
	}
	skip := false
	for _, l := range strings.Split(text, "\n") {
		if m := headerRe.FindStringSubmatch(l); m != nil {
			cmd := strings.ToUpper(m[1])
			skip = cmd == "TITLE" || cmd == "DATA"
		}
		if k := strings.Index(l, "!"); k >= 0 {
			l = l[:k]
		}
		if !skip && re.MatchString(l) {
			return true
		}
	}
	return false
}

// lowestCluster returns the last variable on CLUSTER, the lowest level.
func lowestCluster(text string) map[string]bool {
	m := regexp.MustCompile(`(?is)\bCLUSTER\s*(?:=|\bIS\b|\bARE\b)\s*([^;]*)`).FindStringSubmatch(stripComments(text))
	if m == nil {
		return nil
	}
	f := strings.Fields(m[1])
	if len(f) == 0 {
		return nil
	}
	return map[string]bool{strings.ToUpper(f[len(f)-1]): true}
}

// betweenCheck finds BETWEEN variables that vary within a cluster.
func betweenCheck(ds *data.Dataset, clusters, between map[string]bool, file string) []Problem {
	var out []Problem
	for c := range clusters {
		ci := ds.Index(c)
		if ci < 0 || ds.Column(ci) == nil {
			continue
		}
		cv := ds.Column(ci)
		for b := range between {
			bi := ds.Index(b)
			if bi < 0 || ds.Column(bi) == nil || strings.EqualFold(b, c) {
				continue
			}
			bv := ds.Column(bi)
			seen := map[float64]float64{}
			for r := range cv {
				if math.IsNaN(cv[r]) || math.IsNaN(bv[r]) {
					continue
				}
				if v, ok := seen[cv[r]]; ok && v != bv[r] {
					out = append(out, Problem{"error", 0, fmt.Sprintf(
						"%s is on the BETWEEN list but differs within %s %s (%s and %s in %s). A BETWEEN variable has one value per cluster.",
						ds.Vars[bi].Mplus, ds.Vars[ci].Mplus, codeKey(cv[r]), codeKey(v), codeKey(bv[r]), file)})
					break
				}
				seen[cv[r]] = bv[r]
			}
		}
	}
	return out
}

// listed returns the variables named in the given VARIABLE options, ranges expanded
// against names.
func listed(text string, names []string, opts string) map[string]bool {
	out := map[string]bool{}
	re := regexp.MustCompile(`(?is)\b(?:` + opts + `)\s*(?:=|\bARE\b|\bIS\b)\s*([^;]*)`)
	pos := map[string]int{}
	for i, n := range names {
		pos[strings.ToUpper(n)] = i
	}
	for _, m := range re.FindAllStringSubmatch(stripComments(text), -1) {
		val := regexp.MustCompile(`\([^)]*\)`).ReplaceAllString(m[1], " ")
		for _, tok := range strings.Fields(val) {
			if a, b, ok := strings.Cut(tok, "-"); ok {
				i, okA := pos[strings.ToUpper(a)]
				j, okB := pos[strings.ToUpper(b)]
				if okA && okB && i <= j {
					for k := i; k <= j; k++ {
						out[strings.ToUpper(names[k])] = true
					}
				}
				continue
			}
			out[strings.ToUpper(tok)] = true
		}
	}
	return out
}

func stripComments(text string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if k := strings.Index(l, "!"); k >= 0 {
			lines[i] = l[:k]
		}
	}
	return strings.Join(lines, "\n")
}

// bigNum writes a large number readably: 1.2 million, 3.4 billion.
func bigNum(x float64) string {
	switch {
	case x >= 1e12:
		return strconv.FormatFloat(x/1e12, 'f', 1, 64) + " trillion"
	case x >= 1e9:
		return strconv.FormatFloat(x/1e9, 'f', 1, 64) + " billion"
	default:
		return strconv.FormatFloat(x/1e6, 'f', 1, 64) + " million"
	}
}

// scaleFor picks a power of ten that brings the variance under 1,000,000.
func scaleFor(v float64) string {
	f := 10.0
	for v/(f*f) > 1e4 {
		f *= 10
	}
	return strconv.FormatFloat(f, 'f', 0, 64)
}

func codeKey(x float64) string { return strconv.FormatFloat(x, 'g', -1, 64) }

// ---- text edits ----

func replaceFile(text string, info tidy.Info, value string) string {
	sp := info.DataFileSpan
	if sp == nil {
		return text
	}
	lines := strings.Split(text, "\n")
	pre := lines[sp.StartLine][:sp.StartCol]
	post := lines[sp.EndLine][sp.EndCol:]
	repl := pre + "FILE = " + value + post
	out := append([]string{}, lines[:sp.StartLine]...)
	out = append(out, repl)
	out = append(out, lines[sp.EndLine+1:]...)
	return strings.Join(out, "\n")
}

func quotePath(p string) string {
	if strings.ContainsAny(p, " ;!") {
		return `"` + p + `"`
	}
	return p
}

func namesLine(cols []string) string { return "NAMES = " + strings.Join(cols, " ") + ";" }

// insertNames adds NAMES to VARIABLE, or a VARIABLE command after DATA.
func insertNames(text string, cols []string) string {
	info := tidy.Inspect(text)
	lines := strings.Split(text, "\n")
	stmt := "  " + namesLine(cols)
	if info.HasVariable {
		at := info.VariableLine + 1
		return strings.Join(append(lines[:at:at], append([]string{stmt}, lines[at:]...)...), "\n")
	}
	at := info.DataEnd + 1
	if at <= 0 {
		at = 0
	}
	block := []string{"VARIABLE:", stmt}
	return strings.Join(append(lines[:at:at], append(block, lines[at:]...)...), "\n")
}

func insertAfterNames(text, stmt string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "NAMES = ") {
			return strings.Join(append(lines[:i+1:i+1], append([]string{"  " + stmt}, lines[i+1:]...)...), "\n")
		}
	}
	return text
}

// ---- data cache ----

func metaPath(nd, dataPath string) string {
	return filepath.Join(nd, strings.TrimSuffix(filepath.Base(dataPath), filepath.Ext(dataPath))+".json")
}

func answersKey(a map[string]string) string {
	var ks []string
	for k, v := range a {
		ks = append(ks, k+"="+v)
	}
	sort.Strings(ks)
	return strings.Join(ks, ",")
}

// load returns the cached description of a data file, reading the file only when it
// changed. ds is nil when the cache was used.
func load(path, nd string, answers map[string]string) (*cached, *data.Dataset, error) {
	size, mtime, err := data.Stat(path)
	if err != nil {
		return nil, nil, err
	}
	mp := metaPath(nd, path)
	if raw, err := os.ReadFile(mp); err == nil {
		var c cached
		if json.Unmarshal(raw, &c) == nil && c.Version == cacheVersion && c.Size == size && c.Mtime == mtime && c.Answers == answersKey(answers) {
			return &c, nil, nil
		}
	}
	ds, err := readWithAnswers(path, nil)
	if err != nil {
		return nil, nil, err
	}
	c := &cached{Version: cacheVersion, Size: size, Mtime: mtime, Answers: answersKey(answers), Rows: ds.Rows, Notes: ds.Notes, HasNaN: map[string]bool{}}
	c.Suspects = ds.Suspects(ds.NumericCols())
	for code, a := range answers {
		if a == "missing" {
			if x, err := strconv.ParseFloat(code, 64); err == nil {
				ds.MarkMissing(x)
			}
		}
	}
	for i, v := range ds.Vars {
		pv := Var{Name: v.Mplus, Label: v.Label, Text: v.Text, ValueLabels: v.ValueLabels, TextExample: v.TextExample, TextRow: v.TextRow}
		if v.Name != v.Mplus {
			pv.Original = v.Name
		}
		pv.Missing = declared(v)
		c.Vars = append(c.Vars, pv)
		if !v.Text && idLike(ds.Column(i)) {
			if x, dup := ds.Duplicates(i); dup {
				if c.DupIDs == nil {
					c.DupIDs = map[string]float64{}
				}
				c.DupIDs[strings.ToUpper(v.Mplus)] = x
			}
		}
		if !v.Text {
			n, sum, sq := 0.0, 0.0, 0.0
			for _, x := range ds.Column(i) {
				if math.IsNaN(x) {
					c.HasNaN[strings.ToUpper(v.Mplus)] = true
					continue
				}
				n, sum, sq = n+1, sum+x, sq+x*x
			}
			if n > 1 {
				if c.Variance == nil {
					c.Variance = map[string]float64{}
				}
				c.Variance[strings.ToUpper(v.Mplus)] = (sq - sum*sum/n) / (n - 1)
			}
		}
	}
	if raw, err := json.Marshal(c); err == nil {
		os.WriteFile(mp, raw, 0o644)
	}
	return c, ds, nil
}

func readWithAnswers(path string, answers map[string]string) (*data.Dataset, error) {
	ds, err := data.Read(path)
	if err != nil {
		return nil, err
	}
	for code, a := range answers {
		if a == "missing" {
			if x, err := strconv.ParseFloat(code, 64); err == nil {
				ds.MarkMissing(x)
			}
		}
	}
	return ds, nil
}

func declared(v data.Var) string {
	var parts []string
	for _, m := range v.MissingCodes {
		parts = append(parts, codeKey(m))
	}
	for _, r := range v.MissingRanges {
		parts = append(parts, codeKey(r[0])+" to "+codeKey(r[1]))
	}
	return strings.Join(parts, ", ")
}

// stamp records which source state the .dat in nd was written from.
func stamp(nd, src string, answers map[string]string) {
	size, mtime, err := data.Stat(src)
	if err != nil {
		return
	}
	s := fmt.Sprintf("%d %d %s", size, mtime, answersKey(answers))
	os.WriteFile(stampPath(nd, src), []byte(s), 0o644)
}

func stampPath(nd, src string) string {
	return filepath.Join(nd, strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))+".stamp")
}

func upToDate(target, nd, src string, answers map[string]string) bool {
	if _, err := os.Stat(target); err != nil {
		return false
	}
	size, mtime, err := data.Stat(src)
	if err != nil {
		return false
	}
	raw, err := os.ReadFile(stampPath(nd, src))
	return err == nil && string(raw) == fmt.Sprintf("%d %d %s", size, mtime, answersKey(answers))
}

func writeDat(path string, ds *data.Dataset, cols []int, missCode string) error {
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	miss := "."
	if missCode != "" {
		miss = missCode
	}
	err = ds.WriteDatWith(f, cols, miss)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// ---- answers ----

func loadAnswers(nd string) map[string]map[string]string {
	out := map[string]map[string]string{}
	if raw, err := os.ReadFile(filepath.Join(nd, "answers.json")); err == nil {
		json.Unmarshal(raw, &out)
	}
	return out
}

// Answer records whether code in dataFile means missing (true) or is a real value.
func Answer(inputPath, dataFile string, code float64, missing bool) error {
	abs, err := filepath.Abs(inputPath)
	if err != nil {
		return err
	}
	nd := filepath.Join(filepath.Dir(abs), Dir)
	if err := os.MkdirAll(nd, 0o755); err != nil {
		return err
	}
	all := loadAnswers(nd)
	if all[dataFile] == nil {
		all[dataFile] = map[string]string{}
	}
	v := "value"
	if missing {
		v = "missing"
	}
	all[dataFile][codeKey(code)] = v
	raw, _ := json.MarshalIndent(all, "", "  ")
	return os.WriteFile(filepath.Join(nd, "answers.json"), raw, 0o644)
}

// ---- files ----

func readHead(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b := make([]byte, 64<<10)
	n, err := f.Read(b)
	if err != nil && n == 0 {
		return nil, err
	}
	return b[:n], nil
}

// writeInput saves the full input with CRLF line ends. On Windows, input with accented
// letters is written in Windows-1252, since that is what Mplus reads there.
func writeInput(path, text string) error {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\n", "\r\n")
	b := []byte(text)
	if runtime.GOOS == "windows" && !isASCII(b) && utf8.Valid(b) {
		if enc, err := charmap.Windows1252.NewEncoder().Bytes(b); err == nil {
			b = enc
		}
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func isASCII(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 {
			return false
		}
	}
	return true
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}
