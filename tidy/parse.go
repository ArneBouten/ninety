package tidy

import (
	"regexp"
	"strconv"
	"strings"
)

// MaxLine is the longest line Mplus reads in full.
const MaxLine = 90

var commands = []string{"TITLE", "DATA", "VARIABLE", "DEFINE", "ANALYSIS", "MODEL", "OUTPUT", "SAVEDATA", "PLOT", "MONTECARLO"}

var dataSubcommands = map[string]bool{
	"IMPUTATION": true, "WIDETOLONG": true, "LONGTOWIDE": true, "TWOPART": true,
	"MISSING": true, "SURVIVAL": true, "COHORT": true,
}

var headerRe = regexp.MustCompile(`^\s*([A-Za-z]+)(?:[ \t]+([A-Za-z0-9_#.\-]+))?[ \t]*:`)

// piece is the code on one physical line that belongs to a statement or section.
type piece struct {
	line int    // 0-based line index
	col  int    // byte offset of text within the line
	text string // code only, comments removed
}

type statement struct {
	pieces []piece
	closed bool // ended with ';'
}

func (s statement) text() string {
	parts := make([]string, len(s.pieces))
	for i, p := range s.pieces {
		parts[i] = p.text
	}
	return strings.Join(parts, "\n")
}

// firstLine is the line of the first non-blank code in the statement.
func (s statement) firstLine() int {
	for _, p := range s.pieces {
		if strings.TrimSpace(p.text) != "" {
			return p.line
		}
	}
	if len(s.pieces) > 0 {
		return s.pieces[0].line
	}
	return 0
}

func (s statement) lastLine() int {
	for i := len(s.pieces) - 1; i >= 0; i-- {
		if strings.TrimSpace(s.pieces[i].text) != "" {
			return s.pieces[i].line
		}
	}
	return s.firstLine()
}

// lineAt maps an offset in text() to a line index.
func (s statement) lineAt(off int) int {
	pos := 0
	for _, p := range s.pieces {
		end := pos + len(p.text)
		if off <= end {
			return p.line
		}
		pos = end + 1
	}
	return s.lastLine()
}

type section struct {
	name   string // e.g. "VARIABLE", "MODEL", "MODEL INDIRECT", "MODEL FEMALE", "DATA IMPUTATION"
	header int
	pieces []piece
	stmts  []statement
}

// isModel reports whether the section holds model statements that refer to variables.
func (s *section) isModel() bool {
	if s.name == "MODEL" {
		return true
	}
	if !strings.HasPrefix(s.name, "MODEL ") {
		return false
	}
	switch strings.TrimPrefix(s.name, "MODEL ") {
	case "CONSTRAINT", "TEST", "PRIORS", "POPULATION", "MISSING", "INDIRECT":
		return false
	}
	return !strings.HasPrefix(s.name, "MODEL POPULATION")
}

type lineInfo struct {
	code       string // code part (comment removed)
	commentAt  int    // index of '!' starting a comment, -1 if none
	inBlock    bool   // line starts inside a !* *! block comment
	quoteStart bool   // line starts inside an open quoted string
}

type doc struct {
	lines    []string
	info     []lineInfo
	sections []*section
}

var openPathRe = regexp.MustCompile(`(?i)(?:=|\bIS\b)\s*"[^"]*[\\/][^"]*$`)

// openPath reports whether a line ends inside a quoted file path, which goes on below.
func openPath(ln string) bool { return openPathRe.MatchString(ln) }

// scanLines splits each line into code and comment, following quotes and block comments.
func scanLines(lines []string) []lineInfo {
	info := make([]lineInfo, len(lines))
	inBlock, inQuote := false, false
	for i, ln := range lines {
		li := lineInfo{commentAt: -1, inBlock: inBlock, quoteStart: inQuote}
		var code strings.Builder
		for j := 0; j < len(ln); j++ {
			c := ln[j]
			if inBlock {
				if c == '*' && j+1 < len(ln) && ln[j+1] == '!' {
					inBlock = false
					j++
				}
				continue
			}
			if c == '"' {
				inQuote = !inQuote
			}
			if !inQuote && c == '!' {
				if j+1 < len(ln) && ln[j+1] == '*' {
					inBlock = true
					if li.commentAt < 0 {
						li.commentAt = j
					}
					j++
					continue
				}
				li.commentAt = j
				break
			}
			code.WriteByte(c)
		}
		li.code = code.String()
		// Only a file path may run on to the next line inside quotes. Any other
		// unclosed quote (a 12" ruler in a title) ends with its line.
		if inQuote && !openPath(ln) {
			inQuote = false
		}
		info[i] = li
	}
	return info
}

func matchCommand(word string) string {
	w := strings.ToUpper(word)
	if len(w) < 4 {
		return ""
	}
	for _, c := range commands {
		if strings.HasPrefix(c, w) {
			return c
		}
	}
	return ""
}

// headerOf returns the section name and the byte offset after the colon, or "" if the code is not a header.
func headerOf(code string) (string, int) {
	m := headerRe.FindStringSubmatchIndex(code)
	if m == nil {
		return "", 0
	}
	cmd := matchCommand(code[m[2]:m[3]])
	if cmd == "" {
		return "", 0
	}
	name := cmd
	if m[4] >= 0 {
		sub := strings.ToUpper(code[m[4]:m[5]])
		switch cmd {
		case "MODEL":
			name = "MODEL " + sub
		case "DATA":
			if !dataSubcommands[sub] {
				return "", 0
			}
			name = "DATA " + sub
		default:
			return "", 0
		}
	}
	return name, m[1]
}

func parse(lines []string) *doc {
	d := &doc{lines: lines, info: scanLines(lines)}
	var cur *section
	for i := range lines {
		code := d.info[i].code
		col := 0
		if !d.info[i].quoteStart {
			if name, after := headerOf(code); name != "" {
				cur = &section{name: name, header: i}
				d.sections = append(d.sections, cur)
				code = code[after:]
				col = after
			}
		}
		if cur != nil {
			cur.pieces = append(cur.pieces, piece{line: i, col: col, text: code})
		}
	}
	for _, s := range d.sections {
		if s.name == "TITLE" {
			continue
		}
		s.stmts = splitStatements(s.pieces)
	}
	return d
}

func splitStatements(pieces []piece) []statement {
	var out []statement
	var cur statement
	for _, p := range pieces {
		rest, col := p.text, p.col
		for {
			k := strings.IndexByte(rest, ';')
			if k < 0 {
				cur.pieces = append(cur.pieces, piece{line: p.line, col: col, text: rest})
				break
			}
			cur.pieces = append(cur.pieces, piece{line: p.line, col: col, text: rest[:k]})
			cur.closed = true
			out = append(out, cur)
			cur = statement{}
			rest = rest[k+1:]
			col += k + 1
		}
	}
	if strings.TrimSpace(cur.text()) != "" {
		out = append(out, cur)
	}
	return out
}

func (d *doc) section(name string) *section {
	for _, s := range d.sections {
		if s.name == name {
			return s
		}
	}
	return nil
}

func (d *doc) has(prefix string) bool {
	for _, s := range d.sections {
		if strings.HasPrefix(s.name, prefix) {
			return true
		}
	}
	return false
}

// ---- options ----

var varOptions = []string{
	"NAMES", "USEVARIABLES", "MISSING", "CATEGORICAL", "GROUPING", "IDVARIABLE", "FREQWEIGHT",
	"TSCORES", "AUXILIARY", "CONSTRAINT", "PATTERN", "STRATIFICATION", "CLUSTER", "WEIGHT",
	"WTSCALE", "BWEIGHT", "B2WEIGHT", "B3WEIGHT", "BWTSCALE", "B2WTSCALE", "B3WTSCALE",
	"REPWEIGHTS", "SUBPOPULATION", "FINITE", "CENSORED", "NOMINAL", "COUNT", "DSURVIVAL",
	"WITHIN", "BETWEEN", "SURVIVAL", "TIMECENSORED", "LAGGED", "TINTERVAL", "CLASSES",
	"KNOWNCLASS", "TRAINING", "COHORT", "COPATTERN", "COHRECODE", "TIMEMEASURES", "TNAMES",
	"CENTERING", "IMPUTE",
}

var optRe = regexp.MustCompile(`(?is)^\s*([A-Za-z][A-Za-z0-9]*)\s*(?:=|\bIS\b|\bARE\b)(.*)$`)

// option splits "NAMES ARE a b c" into the canonical option name and its value.
func option(stmt string, known []string) (string, string) {
	m := optRe.FindStringSubmatch(stmt)
	if m == nil {
		return "", ""
	}
	w := strings.ToUpper(m[1])
	var hit string
	for _, o := range known {
		if o == w {
			return o, m[2]
		}
		if len(w) >= 4 && strings.HasPrefix(o, w) {
			if hit != "" {
				return "?" + w, m[2]
			}
			hit = o
		}
	}
	if hit == "" {
		return "?" + w, m[2]
	}
	return hit, m[2]
}

// ---- variable lists ----

var (
	parenRe   = regexp.MustCompile(`\([^()]*\)`)
	rangeRe   = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_]*)\s*-\s*([A-Za-z][A-Za-z0-9_]*)`)
	identRe   = regexp.MustCompile(`[A-Za-z][A-Za-z0-9_]*`)
	numTailRe = regexp.MustCompile(`^(.*?)(\d+)$`)
)

func stripParens(s string) string {
	for {
		t := parenRe.ReplaceAllString(s, " ")
		if t == s {
			return t
		}
		s = t
	}
}

// numericRange expands y1-y5, item01-item12 or u1a-u1c into names, if both ends share a prefix.
func numericRange(a, b string) []string {
	if r := letterRange(a, b); r != nil {
		return r
	}
	ma, mb := numTailRe.FindStringSubmatch(a), numTailRe.FindStringSubmatch(b)
	if ma == nil || mb == nil || !strings.EqualFold(ma[1], mb[1]) {
		return nil
	}
	x, err1 := strconv.Atoi(ma[2])
	y, err2 := strconv.Atoi(mb[2])
	if err1 != nil || err2 != nil || y < x || y-x > 100000 {
		return nil
	}
	width := 0
	if len(ma[2]) > 1 && ma[2][0] == '0' {
		width = len(ma[2])
	}
	out := make([]string, 0, y-x+1)
	for k := x; k <= y; k++ {
		n := strconv.Itoa(k)
		for len(n) < width {
			n = "0" + n
		}
		out = append(out, ma[1]+n)
	}
	return out
}

type token struct {
	name string
	off  int
}

// listTokens returns identifiers and ranges in order. Ranges come back as "a-b".
func listTokens(s string) []token {
	var out []token
	i := 0
	for i < len(s) {
		loc := identRe.FindStringIndex(s[i:])
		if loc == nil {
			break
		}
		start := i + loc[0]
		if r := rangeRe.FindStringSubmatchIndex(s[start:]); r != nil {
			out = append(out, token{name: s[start+r[2]:start+r[3]] + "-" + s[start+r[4]:start+r[5]], off: start})
			i = start + r[1]
			continue
		}
		out = append(out, token{name: s[start : i+loc[1]], off: start})
		i += loc[1]
	}
	return out
}

// expandNames reads the NAMES list. ok is false if a range cannot be expanded.
func expandNames(value string) ([]string, bool) {
	var out []string
	for _, t := range listTokens(stripParens(value)) {
		if a, b, isRange := strings.Cut(t.name, "-"); isRange {
			r := numericRange(a, b)
			if r == nil {
				return out, false
			}
			out = append(out, r...)
			continue
		}
		out = append(out, t.name)
	}
	return out, true
}

type nameIndex struct {
	names []string
	pos   map[string]int // upper-case name -> position
}

func newIndex(names []string) *nameIndex {
	ix := &nameIndex{names: names, pos: map[string]int{}}
	for i, n := range names {
		if _, dup := ix.pos[strings.ToUpper(n)]; !dup {
			ix.pos[strings.ToUpper(n)] = i
		}
	}
	return ix
}

func (ix *nameIndex) has(n string) bool { _, ok := ix.pos[strings.ToUpper(n)]; return ok }

// expandRef resolves one list token against NAMES: a name, or a range by position or number.
func (ix *nameIndex) expandRef(t string) ([]string, bool) {
	a, b, isRange := strings.Cut(t, "-")
	if !isRange {
		if ix.has(t) {
			return []string{ix.names[ix.pos[strings.ToUpper(t)]]}, true
		}
		return nil, false
	}
	pa, okA := ix.pos[strings.ToUpper(a)]
	pb, okB := ix.pos[strings.ToUpper(b)]
	if okA && okB && pa <= pb {
		return ix.names[pa : pb+1], true
	}
	if r := numericRange(a, b); r != nil {
		return r, false
	}
	return nil, false
}

// letterRange expands u1a-u1c: same name up to a final letter.
func letterRange(a, b string) []string {
	if len(a) != len(b) || len(a) < 2 || !strings.EqualFold(a[:len(a)-1], b[:len(b)-1]) {
		return nil
	}
	x, y := a[len(a)-1], b[len(b)-1]
	if !isLetter(x) || !isLetter(y) || (x >= 'a') != (y >= 'a') || y < x {
		return nil
	}
	var out []string
	for c := x; c <= y; c++ {
		out = append(out, a[:len(a)-1]+string(c))
	}
	return out
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
