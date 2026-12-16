// Package tidy cleans up Mplus input files: it wraps lines Mplus would cut off,
// keeps USEVARIABLES in step with the model, and finds mistakes before Mplus runs.
package tidy

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type Level int

const (
	Note Level = iota
	Warning
	Error
)

func (l Level) String() string {
	return [...]string{"note", "warning", "error"}[l]
}

type Problem struct {
	Level Level
	Line  int // 1-based; 0 when it concerns the whole file
	Msg   string
}

type Result struct {
	Text     string
	Changed  bool
	Changes  []string
	Problems []Problem
}

func (r Result) Errors() int {
	n := 0
	for _, p := range r.Problems {
		if p.Level == Error {
			n++
		}
	}
	return n
}

// Options tell Tidy how to reach the data file. ReadHead returns the start of a file.
type Options struct {
	Dir      string
	ReadHead func(path string) ([]byte, error)
}

// Marker sits on the line above a USEVARIABLES statement that Ninety maintains.
const Marker = "! Ninety keeps USEVARIABLES up to date. Delete this line to edit it yourself."

var markerRe = regexp.MustCompile(`(?i)^\s*!\s*Ninety keeps USEVARIABLES up to date`)

func Tidy(src string, opt Options) Result {
	// Keep the file's own line ending: CRLF (Windows), LF, or CR alone (old Mac files).
	// A stray CR inside an LF or CRLF file is read as a line break, as Mplus does.
	eol := "\n"
	switch {
	case strings.Contains(src, "\r\n"):
		eol = "\r\n"
	case strings.Contains(src, "\r") && !strings.Contains(src, "\n"):
		eol = "\r"
	}
	norm := strings.ReplaceAll(strings.ReplaceAll(src, "\r\n", "\n"), "\r", "\n")
	trailing := strings.HasSuffix(norm, "\n")
	lines := strings.Split(strings.TrimSuffix(norm, "\n"), "\n")
	if src == "" {
		lines = nil
	}

	var res Result
	// Mplus can't read a file that starts with a UTF-8 byte order mark.
	if len(lines) > 0 && strings.HasPrefix(lines[0], "\uFEFF") {
		lines[0] = strings.TrimPrefix(lines[0], "\uFEFF")
		res.Changes = append(res.Changes, "Removed the byte order mark at the start, which Mplus can't read.")
	}
	lines = res.useVariables(lines)
	lines = res.wrap(lines)
	res.check(lines, opt)

	out := strings.Join(lines, eol)
	if trailing {
		out += eol
	}
	res.Text = out
	res.Changed = out != src
	sort.SliceStable(res.Problems, func(i, j int) bool {
		if res.Problems[i].Level != res.Problems[j].Level {
			return res.Problems[i].Level > res.Problems[j].Level
		}
		return res.Problems[i].Line < res.Problems[j].Line
	})
	return res
}

func (r *Result) add(level Level, line int, format string, a ...any) {
	r.Problems = append(r.Problems, Problem{Level: level, Line: line, Msg: fmt.Sprintf(format, a...)})
}

// ---- USEVARIABLES ----

func (r *Result) useVariables(lines []string) []string {
	d := parse(lines)
	v := d.readVars()
	vs := d.section("VARIABLE")
	if vs == nil || !v.ok {
		return lines
	}

	marker := -1
	if v.usevStmt != nil {
		first := v.usevStmt.firstLine()
		for k := first - 1; k >= vs.header && k >= 0; k-- {
			if markerRe.MatchString(lines[k]) {
				marker = k
				break
			}
			if strings.TrimSpace(d.info[k].code) != "" {
				break
			}
		}
		if marker < 0 {
			return lines // written by hand: only checked later
		}
		if !startsLine(d, *v.usevStmt) {
			r.add(Note, first+1, "USEVARIABLES left as it is: it shares a line with other code.")
			return lines
		}
	}

	if v.manual != "" {
		if marker >= 0 {
			r.add(Note, marker+1, "USEVARIABLES left as it is because %s.", v.manual)
		}
		return lines
	}

	// Don't write a list from a model that still has mistakes in it.
	var pre Result
	pre.checkSemicolons(d)
	if len(pre.Problems) > 0 {
		return lines
	}
	for _, ref := range v.modelRef {
		if !ref.known {
			return lines
		}
	}

	want := v.wanted()
	if len(want) == 0 {
		return lines
	}
	if marker < 0 && len(v.created) == 0 && sameSet(want, v.defaultUse()) {
		return lines // Mplus already uses exactly these variables
	}

	indent := r.optionIndent(d, vs)
	block := usevBlock(indent, compress(want, v.names))

	if marker >= 0 {
		end := v.usevStmt.lastLine()
		if !endsStatement(d.info[end].code) {
			r.add(Note, end+1, "USEVARIABLES left as it is: other code follows it on the same line.")
			return lines
		}
		old := lines[marker : end+1]
		if strings.Join(old, "\n") == strings.Join(block, "\n") {
			return lines
		}
		r.Changes = append(r.Changes, fmt.Sprintf("Updated USEVARIABLES (%s).", plural(len(want), "variable")))
		return splice(lines, marker, end+1, block)
	}

	// Insert after the NAMES statement.
	var namesEnd = -1
	for _, st := range vs.stmts {
		if o, _ := option(st.text(), varOptions); o == "NAMES" {
			namesEnd = st.lastLine()
			if !st.closed {
				return lines
			}
		}
	}
	if namesEnd < 0 || !endsStatement(d.info[namesEnd].code) {
		r.add(Note, v.namesAt+1, "USEVARIABLES not added: other code follows NAMES on the same line.")
		return lines
	}
	r.Changes = append(r.Changes, fmt.Sprintf("Added USEVARIABLES (%s).", plural(len(want), "variable")))
	return splice(lines, namesEnd+1, namesEnd+1, block)
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[string]bool{}
	for _, x := range a {
		m[strings.ToUpper(x)] = true
	}
	for _, x := range b {
		if !m[strings.ToUpper(x)] {
			return false
		}
	}
	return true
}

// startsLine: the statement is the first code on its first line.
func startsLine(d *doc, st statement) bool {
	ln := st.firstLine()
	for _, p := range st.pieces {
		if p.line == ln {
			return strings.TrimSpace(d.info[ln].code[:p.col]) == "" || strings.HasSuffix(strings.TrimSpace(d.info[ln].code[:p.col]), ":") && strings.Count(d.info[ln].code[:p.col], ";") == 0
		}
	}
	return false
}

// endsStatement: the line's code holds one ';', at its end.
func endsStatement(code string) bool {
	t := strings.TrimRight(code, " \t")
	return strings.HasSuffix(t, ";") && strings.Count(t, ";") == 1
}

func (r *Result) optionIndent(d *doc, vs *section) string {
	for _, st := range vs.stmts {
		ln := st.firstLine()
		if ln != vs.header {
			return leading(d.lines[ln])
		}
	}
	h := d.lines[vs.header]
	if k := strings.Index(h, ":"); k >= 0 && strings.HasPrefix(h[k+1:], "\t") {
		return "\t"
	}
	return "    "
}

func usevBlock(indent string, list []string) []string {
	out := []string{indent + Marker}
	cur := indent + "USEVARIABLES ="
	cont := indent + "    "
	if strings.HasPrefix(indent, "\t") {
		cont = indent + "  "
	}
	for _, n := range list {
		if len(cur)+1+len(n)+1 > MaxLine {
			out = append(out, cur)
			cur = cont + n
			continue
		}
		cur += " " + n
	}
	return append(out, cur+";")
}

func splice(lines []string, from, to int, with []string) []string {
	out := make([]string, 0, len(lines)-(to-from)+len(with))
	out = append(out, lines[:from]...)
	out = append(out, with...)
	return append(out, lines[to:]...)
}

func leading(s string) string {
	return s[:len(s)-len(strings.TrimLeft(s, " \t"))]
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// ---- checks ----

func (r *Result) check(lines []string, opt Options) {
	d := parse(lines)

	for i, ln := range lines {
		if len(ln) > MaxLine {
			r.add(Error, i+1, "Line is %d characters; Mplus reads only the first %d.", len(ln), MaxLine)
		}
	}
	r.checkMisplacedModel(d)
	before := len(r.Problems)
	r.checkSemicolons(d)
	// A missing semicolon makes NAMES swallow the next option, so its count is wrong.
	statementsOK := len(r.Problems) == before

	v := d.readVars()
	if !v.ok {
		if d.section("VARIABLE") != nil && v.names != nil && !d.has("MONTECARLO") {
			r.add(Warning, v.namesAt+1, "NAMES has a range Ninety can't expand, so variables weren't checked.")
		}
		return
	}
	if d.has("MONTECARLO") || v.transform {
		if statementsOK {
			r.checkData(d, v, opt)
		}
		return
	}

	// Unknown names in the model.
	reported := map[string]bool{}
	for _, ref := range v.modelRef {
		if ref.known || reported[strings.ToUpper(ref.name)] {
			continue
		}
		reported[strings.ToUpper(ref.name)] = true
		if s := suggest(ref.name, v.names.names); s != "" {
			r.add(Error, ref.line+1, "%s is not in NAMES. Did you mean %s?", ref.name, s)
		} else {
			r.add(Error, ref.line+1, "%s is not in NAMES and is not defined in the model.", ref.name)
		}
	}

	// USEVARIABLES written by hand.
	if v.usev != nil && v.manual == "" {
		inUse := map[string]bool{}
		for _, n := range v.usev {
			inUse[strings.ToUpper(n)] = true
		}
		line := v.usevStmt.firstLine() + 1
		var missing []string
		seen := map[string]bool{}
		for _, ref := range v.modelRef {
			for _, n := range ref.names {
				u := strings.ToUpper(n)
				if !inUse[u] && !v.exclude[u] && !seen[u] {
					seen[u] = true
					missing = append(missing, n)
				}
			}
		}
		if len(missing) > 0 {
			r.add(Error, line, "Used in MODEL but missing from USEVARIABLES: %s.", strings.Join(missing, " "))
		}
		used := map[string]bool{}
		for _, ref := range v.modelRef {
			for _, n := range ref.names {
				used[strings.ToUpper(n)] = true
			}
		}
		var idle []string
		for _, n := range v.usev {
			u := strings.ToUpper(n)
			if !used[u] {
				if _, inc := v.include[n]; !inc {
					idle = append(idle, n)
				}
			}
		}
		if len(idle) > 0 {
			r.add(Warning, line, "In USEVARIABLES but not in MODEL: %s. Mplus will add them to the model.", strings.Join(idle, " "))
		}
	}
	if v.usev != nil {
		inUse := map[string]bool{}
		for _, n := range v.usev {
			inUse[strings.ToUpper(n)] = true
		}
		for _, n := range sortedKeys(v.include) {
			if !inUse[strings.ToUpper(n)] {
				r.add(Error, v.include[n]+1, "%s must also be in USEVARIABLES.", n)
			}
		}
		// New DEFINE variables must come last.
		lastOrig, firstNew := -1, -1
		for i, n := range v.usev {
			if containsFold(v.created, n) {
				if firstNew < 0 {
					firstNew = i
				}
			} else {
				lastOrig = i
			}
		}
		if firstNew >= 0 && lastOrig > firstNew {
			r.add(Error, v.usevStmt.firstLine()+1, "New variables from DEFINE must come last in USEVARIABLES.")
		}
	}

	// Names Mplus shortens.
	var long []string
	short := map[string]string{}
	use := v.usev
	if use == nil {
		use = v.defaultUse()
		use = append(use, v.created...)
	}
	for _, n := range use {
		if len(n) > 8 {
			long = append(long, n)
			k := strings.ToUpper(n[:8])
			if other, clash := short[k]; clash {
				r.add(Error, v.namesAt+1, "%s and %s look the same in Mplus output, which shows only 8 characters.", other, n)
			}
			short[k] = n
		} else {
			short[strings.ToUpper(n)] = n
		}
	}
	if len(long) > 0 {
		r.add(Warning, v.namesAt+1, "Longer than 8 characters, so cut short in Mplus output: %s.", strings.Join(long, " "))
	}

	if statementsOK {
		r.checkData(d, v, opt)
	}
}

var optionLineRe = regexp.MustCompile(`^\s*[A-Za-z][A-Za-z0-9]*\s*(=|\b(?i:IS|ARE)\b)`)

func (r *Result) checkSemicolons(d *doc) {
	for si, s := range d.sections {
		if s.name == "TITLE" || s.name == "DEFINE" || strings.HasPrefix(s.name, "MODEL") {
			if strings.HasPrefix(s.name, "MODEL") && s.isModel() {
				for _, st := range s.stmts {
					prev := -1
					for _, p := range st.pieces {
						t := cleanModel(p.text)
						if !relRe.MatchString(t) {
							continue
						}
						if prev >= 0 && prev != p.line {
							r.add(Error, prev+1, "Missing semicolon at the end of this line?")
							break
						}
						prev = p.line
					}
				}
			}
		} else {
			for _, st := range s.stmts {
				for k, p := range st.pieces {
					if k == 0 || strings.TrimSpace(st.pieces[0].text) == "" && k == 1 {
						continue
					}
					if optionLineRe.MatchString(p.text) && hasCodeBefore(st, k) {
						r.add(Error, prevCodeLine(st, k)+1, "Missing semicolon at the end of this line?")
						break
					}
				}
			}
		}
		// A statement still open when the next command starts.
		if s.name == "TITLE" || len(s.stmts) == 0 || si == len(d.sections)-1 {
			continue
		}
		last := s.stmts[len(s.stmts)-1]
		if !last.closed && strings.TrimSpace(cleanModel(last.text())) != "" {
			r.add(Error, last.lastLine()+1, "Missing semicolon before %s:", strings.SplitN(d.sections[si+1].name, " ", 2)[0])
		}
	}
}

func hasCodeBefore(st statement, k int) bool {
	for _, p := range st.pieces[:k] {
		if strings.TrimSpace(p.text) != "" {
			return true
		}
	}
	return false
}

func prevCodeLine(st statement, k int) int {
	for i := k - 1; i >= 0; i-- {
		if strings.TrimSpace(st.pieces[i].text) != "" {
			return st.pieces[i].line
		}
	}
	return st.pieces[k].line
}

// checkData compares the number of NAMES with the number of values on the first data row.
func (r *Result) checkData(d *doc, v *vars, opt Options) {
	ds := d.section("DATA")
	if ds == nil || opt.ReadHead == nil || v.names == nil {
		return
	}
	var file string
	line := ds.header
	for _, st := range ds.stmts {
		o, val := option(st.text(), []string{"FILE", "FORMAT", "TYPE"})
		switch o {
		case "FILE":
			file = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(val, "\n", ""), "\"", ""))
			line = st.firstLine()
		case "FORMAT":
			if !strings.EqualFold(strings.TrimSpace(val), "FREE") {
				return
			}
		case "TYPE":
			if !strings.EqualFold(strings.TrimSpace(val), "INDIVIDUAL") {
				return
			}
		}
	}
	if file == "" || strings.ContainsAny(file, "*") {
		return
	}
	path := file
	if !filepath.IsAbs(path) && !strings.Contains(path, ":") {
		path = filepath.Join(opt.Dir, file)
	}
	// Network shares and devices are left alone: opening one from a downloaded input
	// could reach another computer or wait forever.
	if strings.HasPrefix(path, `\\`) || strings.HasPrefix(path, "//") || isDevice(file) || isDevice(path) {
		return
	}
	head, err := opt.ReadHead(path)
	if err != nil {
		r.add(Warning, line+1, "Can't find the data file %s.", file)
		return
	}
	row := ""
	for _, l := range strings.Split(strings.ReplaceAll(string(head), "\r", ""), "\n") {
		if strings.TrimSpace(l) != "" {
			row = l
			break
		}
	}
	if row == "" {
		return
	}
	n := len(strings.FieldsFunc(row, func(c rune) bool { return c == ' ' || c == '\t' || c == ',' }))
	want := len(v.names.names)
	switch {
	case n == 0:
	case hasText(row):
		r.add(Error, line+1, "The first row of %s holds names or text. Mplus needs numbers only, without a header row.", file)
	case n == want:
	case n < want:
		r.add(Error, v.namesAt+1, "NAMES lists %s, but rows in %s have %d values. Mplus would read across rows and mix up the data.", plural(want, "variable"), file, n)
	default:
		r.add(Note, v.namesAt+1, "Rows in %s have %d values and NAMES lists %d. Mplus ignores the last %d.", file, n, want, n-want)
	}
}

// hasText: a value in the row starts with a letter, as a variable name does.
// Numbers, signs, decimal points and the missing-value marks . and * don't.
func hasText(row string) bool {
	for _, f := range strings.FieldsFunc(row, func(c rune) bool { return c == ' ' || c == '\t' || c == ',' }) {
		c := f[0]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' {
			return true
		}
	}
	return false
}

var deviceRe = regexp.MustCompile(`(?i)^(CON|PRN|AUX|NUL|COM[0-9]|LPT[0-9])(\..*)?$`)

func isDevice(path string) bool {
	slashed := strings.ReplaceAll(path, `\`, "/")
	return deviceRe.MatchString(filepath.Base(slashed)) || strings.HasPrefix(slashed, "/dev/")
}

// suggest finds the closest name within two edits.
func suggest(s string, names []string) string {
	best, bestD := "", 3
	for _, n := range names {
		if d := distance(strings.ToLower(s), strings.ToLower(n)); d < bestD {
			best, bestD = n, d
		}
	}
	if bestD > 2 || len(s) < 3 {
		return ""
	}
	return best
}

func distance(a, b string) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

var modelVerb = regexp.MustCompile(`(?i)^\s*[A-Za-z_][\w#.\-]*(\s+[A-Za-z_][\w#.\-]*)*\s+(BY|ON|WITH)\s+\S`)

// checkMisplacedModel finds model statements written under a later command, which
// happens when a line is added at the end of the input.
func (r *Result) checkMisplacedModel(d *doc) {
	for _, sec := range d.sections {
		switch sec.name {
		case "OUTPUT", "SAVEDATA", "PLOT", "ANALYSIS":
		default:
			continue
		}
		for _, st := range sec.stmts {
			if modelVerb.MatchString(st.text()) {
				r.add(Error, st.firstLine()+1, "This line is a MODEL statement, but it is under %s. Move it up into MODEL.", sec.name)
			}
		}
	}
}
