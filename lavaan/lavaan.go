// Package lavaan converts lavaan model syntax (R) to Mplus MODEL syntax.
package lavaan

import (
	"fmt"
	"regexp"
	"strings"
)

// Result is a converted model.
type Result struct {
	Model      []string // statements for MODEL, without the header
	Constraint []string // statements for MODEL CONSTRAINT, without the header
	New        []string // parameters for NEW(...) in MODEL CONSTRAINT
	Notes      []string // what the user should check by hand
}

// Text returns the converted syntax with MODEL and, when needed, MODEL CONSTRAINT headers.
func (r Result) Text(withHeader bool) string {
	var b strings.Builder
	if withHeader {
		b.WriteString("MODEL:\n")
	}
	for _, s := range r.Model {
		b.WriteString("  " + s + "\n")
	}
	if len(r.Constraint) > 0 || len(r.New) > 0 {
		b.WriteString("MODEL CONSTRAINT:\n")
		if len(r.New) > 0 {
			b.WriteString("  NEW(" + strings.Join(r.New, " ") + ");\n")
		}
		for _, s := range r.Constraint {
			b.WriteString("  " + s + "\n")
		}
	}
	return b.String()
}

var (
	rAssign  = regexp.MustCompile(`(?s)^\s*[A-Za-z.][A-Za-z0-9._]*\s*(<-|=)\s*['"](.*)['"]\s*$`)
	looksOps = regexp.MustCompile(`=~|~~|~|:=`)
)

// Looks reports whether text is probably lavaan syntax rather than Mplus.
func Looks(text string) bool {
	t := stripRString(text)
	if !looksOps.MatchString(t) {
		return false
	}
	return strings.Contains(t, "=~") || strings.Contains(t, "~~") || regexp.MustCompile(`(?m)^\s*[A-Za-z.][\w.]*\s*(\+\s*[A-Za-z.][\w.]*\s*)*~[^~]`).MatchString(t)
}

var rBlock = regexp.MustCompile(`(?s)[A-Za-z.][A-Za-z0-9._]*\s*(?:<-|=)\s*(['"])(.*?)(['"])`)

// stripRString takes the model out of R code such as model <- ' ... ', also when
// the code goes on with a cfa() or sem() call.
func stripRString(text string) string {
	if m := rAssign.FindStringSubmatch(text); m != nil {
		return m[2]
	}
	if m := rBlock.FindStringSubmatch(text); m != nil && m[1] == m[3] && looksOps.MatchString(m[2]) {
		return m[2]
	}
	return text
}

var (
	rOrdered = regexp.MustCompile(`ordered\s*=\s*c\(([^)]*)\)`)
	rEstim   = regexp.MustCompile(`estimator\s*=\s*["']([A-Za-z]+)["']`)
	rGroup   = regexp.MustCompile(`group\s*=\s*["']([A-Za-z.][\w.]*)["']`)
	rCluster = regexp.MustCompile(`cluster\s*=\s*["']([A-Za-z.][\w.]*)["']`)
	rStdLV   = regexp.MustCompile(`std\.lv\s*=\s*(TRUE|T)\b`)
)

// callOptions reads the options of a cfa(), sem() or lavaan() call pasted with the
// model and says where they go in Mplus.
func callOptions(text string) []string {
	call := text
	if m := rBlock.FindStringIndex(text); m != nil {
		call = text[:m[0]] + text[m[1]:]
	}
	var out []string
	if m := rOrdered.FindStringSubmatch(call); m != nil {
		var names []string
		for _, n := range strings.Split(m[1], ",") {
			if n = strings.Trim(strings.TrimSpace(n), `"'`); n != "" {
				names = append(names, n)
			}
		}
		out = append(out, "Add to VARIABLE: CATEGORICAL = "+strings.Join(names, " ")+";")
	}
	if m := rEstim.FindStringSubmatch(call); m != nil {
		out = append(out, "Add to ANALYSIS: ESTIMATOR = "+strings.ToUpper(m[1])+";")
	}
	if m := rGroup.FindStringSubmatch(call); m != nil {
		out = append(out, "Add to VARIABLE: GROUPING = "+m[1]+" (1 = name 2 = name); with the values and names of your groups.")
	}
	if m := rCluster.FindStringSubmatch(call); m != nil {
		out = append(out, "Add to VARIABLE: CLUSTER = "+m[1]+"; and to ANALYSIS: TYPE = COMPLEX;")
	}
	if rStdLV.MatchString(call) {
		out = append(out, "std.lv = TRUE: free the first loading with * (f BY y1* y2 y3;) and fix the factor variance (f@1;).")
	}
	return out
}

type term struct {
	name  string
	fixed string // value after @
	start string // value after * (free with start value)
	label string
	free  bool // NA*
}

var (
	reStart = regexp.MustCompile(`^start\(\s*([-0-9.eE]+)\s*\)$`)
	reNum   = regexp.MustCompile(`^-?[0-9.]+([eE]-?[0-9]+)?$`)
	reName  = regexp.MustCompile(`^[A-Za-z.][A-Za-z0-9._]*$`)
)

func parseTerms(rhs string, notes *[]string) ([]term, bool) {
	var out []term
	for _, part := range strings.Split(rhs, "+") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		t := term{}
		mods := strings.Split(p, "*")
		t.name = strings.TrimSpace(mods[len(mods)-1])
		for _, m := range mods[:len(mods)-1] {
			m = strings.TrimSpace(m)
			switch {
			case m == "NA":
				t.free = true
			case reNum.MatchString(m):
				t.fixed = m
			case reStart.MatchString(m):
				t.start = reStart.FindStringSubmatch(m)[1]
			case strings.HasPrefix(m, "c(") || strings.HasPrefix(m, "equal("):
				*notes = append(*notes, fmt.Sprintf("%s: group-specific values (%s) need a MODEL for each group in Mplus.", p, m))
				return nil, false
			case reName.MatchString(m):
				t.label = m
			default:
				*notes = append(*notes, fmt.Sprintf("%s: Ninety doesn't know the modifier %s.", p, m))
				return nil, false
			}
		}
		out = append(out, t)
	}
	return out, true
}

// mplusTerm writes a term the Mplus way: x@1, x*, x*.5, x (a).
func mplusTerm(t term) string {
	s := t.name
	switch {
	case t.fixed != "":
		s += "@" + t.fixed
	case t.start != "":
		s += "*" + t.start
	case t.free:
		s += "*"
	}
	return s
}

// group writes terms that share no modifiers on one statement and the others on their own.
func emit(lhs, op string, ts []term) []string {
	var plain []string
	var out []string
	for _, t := range ts {
		if t.label == "" {
			plain = append(plain, mplusTerm(t))
		}
	}
	if len(plain) > 0 {
		out = append(out, fmt.Sprintf("%s %s %s;", lhs, op, strings.Join(plain, " ")))
	}
	for _, t := range ts {
		if t.label != "" {
			out = append(out, fmt.Sprintf("%s %s %s (%s);", lhs, op, mplusTerm(t), t.label))
		}
	}
	return out
}

// Convert translates lavaan model syntax. It accepts the bare model or R code that
// assigns it to a string.
func Convert(text string) Result {
	var r Result
	src := stripRString(text)
	src = strings.ReplaceAll(src, "\r\n", "\n")

	// Join continued lines: a line ending in an operator or +, or a line starting with +.
	var lines []string
	for _, raw := range strings.Split(src, "\n") {
		code, comment := raw, ""
		if k := strings.Index(raw, "#"); k >= 0 {
			code, comment = raw[:k], strings.TrimSpace(raw[k+1:])
		}
		for _, stmt := range strings.Split(code, ";") {
			s := strings.TrimSpace(stmt)
			if s == "" {
				continue
			}
			if n := len(lines); n > 0 && (strings.HasPrefix(s, "+") || endsOp(lines[n-1])) {
				lines[n-1] += " " + s
				continue
			}
			lines = append(lines, s)
		}
		if comment != "" && strings.TrimSpace(code) == "" {
			lines = append(lines, "#"+comment)
		}
	}

	for _, l := range lines {
		if strings.HasPrefix(l, "#") {
			r.Model = append(r.Model, "! "+strings.TrimPrefix(l, "#"))
			continue
		}
		switch {
		case strings.Contains(l, ":="):
			k := strings.Index(l, ":=")
			name, expr := strings.TrimSpace(l[:k]), strings.TrimSpace(l[k+2:])
			r.New = append(r.New, name)
			r.Constraint = append(r.Constraint, fmt.Sprintf("%s = %s;", name, expr))
		case strings.Contains(l, "=~"):
			k := strings.Index(l, "=~")
			lhs := strings.TrimSpace(l[:k])
			ts, ok := parseTerms(l[k+2:], &r.Notes)
			if ok {
				// lavaan fixes the first loading at 1 unless it is freed with NA*, as Mplus does.
				r.Model = append(r.Model, emit(lhs, "BY", ts)...)
			}
		case strings.Contains(l, "~~"):
			k := strings.Index(l, "~~")
			lhs := strings.TrimSpace(l[:k])
			ts, ok := parseTerms(l[k+2:], &r.Notes)
			if !ok {
				continue
			}
			for _, t := range ts {
				if strings.EqualFold(t.name, lhs) {
					s := mplusTerm(t) + ";"
					if t.label != "" {
						s = mplusTerm(t) + " (" + t.label + ");"
					}
					r.Model = append(r.Model, s)
				} else {
					r.Model = append(r.Model, emit(lhs, "WITH", []term{t})...)
				}
			}
		case strings.Contains(l, "|"):
			k := strings.Index(l, "|")
			v := strings.TrimSpace(l[:k])
			ts, ok := parseTerms(l[k+1:], &r.Notes)
			if !ok {
				continue
			}
			var parts []string
			for i, t := range ts {
				tt := t
				tt.name = fmt.Sprintf("%s$%d", v, i+1)
				s := mplusTerm(tt)
				if t.label != "" {
					s += " (" + t.label + ")"
				}
				parts = append(parts, s)
			}
			r.Model = append(r.Model, "["+strings.Join(parts, " ")+"];")
		case strings.Contains(l, "~"):
			k := strings.Index(l, "~")
			lhs := strings.Join(strings.Fields(strings.ReplaceAll(l[:k], "+", " ")), " ")
			rhs := strings.TrimSpace(l[k+1:])
			ts, ok := parseTerms(rhs, &r.Notes)
			if !ok {
				continue
			}
			var regs []term
			for _, t := range ts {
				if t.name == "1" {
					continue
				}
				regs = append(regs, t)
			}
			for _, t := range ts {
				if t.name != "1" {
					continue
				}
				for _, y := range strings.Fields(lhs) {
					tt := t
					tt.name = y
					s := "[" + mplusTerm(tt) + "]"
					if t.label != "" {
						s += " (" + t.label + ")"
					}
					r.Model = append(r.Model, s+";")
				}
			}
			if len(regs) > 0 {
				r.Model = append(r.Model, emit(lhs, "ON", regs)...)
			}
		case strings.Contains(l, "=="), strings.Contains(l, "<"), strings.Contains(l, ">"):
			r.Constraint = append(r.Constraint, strings.ReplaceAll(l, "==", "=")+";")
		default:
			r.Notes = append(r.Notes, "Not converted: "+l)
		}
	}
	if len(r.Model) > 0 {
		r.Notes = append(r.Notes, callOptions(text)...)
	}
	return r
}

func endsOp(s string) bool {
	t := strings.TrimSpace(s)
	for _, op := range []string{"+", "=~", "~~", "~", ":=", "*", "=="} {
		if strings.HasSuffix(t, op) {
			return true
		}
	}
	return false
}
