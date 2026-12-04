package tidy

import (
	"regexp"
	"sort"
	"strings"
)

// Options whose variables must also be in USEVARIABLES.
var includeOpts = map[string]bool{
	"CATEGORICAL": true, "NOMINAL": true, "COUNT": true, "CENSORED": true, "WITHIN": true,
	"BETWEEN": true, "LAGGED": true, "SURVIVAL": true, "TIMECENSORED": true, "DSURVIVAL": true,
}

// Options whose variables must stay out of USEVARIABLES.
var excludeOpts = map[string]bool{
	"CLUSTER": true, "WEIGHT": true, "BWEIGHT": true, "B2WEIGHT": true, "B3WEIGHT": true,
	"FREQWEIGHT": true, "GROUPING": true, "IDVARIABLE": true, "AUXILIARY": true,
	"STRATIFICATION": true, "TSCORES": true, "CONSTRAINT": true, "PATTERN": true,
	"COHORT": true, "COPATTERN": true, "SUBPOPULATION": true, "REPWEIGHTS": true,
}

// Options Ninety does not model well enough to write USEVARIABLES for.
var manualOpts = map[string]bool{"TINTERVAL": true, "TRAINING": true, "COHRECODE": true, "TIMEMEASURES": true, "TNAMES": true}

var modelKeywords = map[string]bool{
	"BY": true, "ON": true, "WITH": true, "PON": true, "PWITH": true, "XWITH": true,
	"AT": true, "IND": true, "VIA": true, "MOD": true,
}

var (
	pctRe     = regexp.MustCompile(`%[^%\n]*%`)
	suffixRe  = regexp.MustCompile(`[$#&]\d+`)
	valueRe   = regexp.MustCompile(`[@*][-+]?(?:\d+\.?\d*|\.\d+)(?:[eE][-+]?\d+)?|[@*]`)
	byRe      = regexp.MustCompile(`(?i)\bBY\b`)
	relRe     = regexp.MustCompile(`(?i)\b(BY|ON|WITH|PON|PWITH)\b`)
	defineRe  = regexp.MustCompile(`(?is)^\s*(?:IF\s*\(.*\)\s*THEN\s+)?([A-Za-z][A-Za-z0-9_]*)\s*=[^=]`)
	doLoopRe  = regexp.MustCompile(`(?i)^\s*DO\s*\(`)
	typeMixRe = regexp.MustCompile(`(?i)\b(MIXTURE|EFA|BASIC)\b`)
)

// cleanModel removes labels, values, class labels and suffixes so only names remain.
func cleanModel(s string) string {
	s = pctRe.ReplaceAllStringFunc(s, blank)
	s = blankParens(s)
	s = suffixRe.ReplaceAllStringFunc(s, blank)
	s = valueRe.ReplaceAllStringFunc(s, blank)
	return s
}

func blank(m string) string { return strings.Repeat(" ", len(m)) }

// blankParens removes parenthesized text but keeps offsets stable.
func blankParens(s string) string {
	for {
		t := parenRe.ReplaceAllStringFunc(s, blank)
		if t == s {
			return t
		}
		s = t
	}
}

// vars holds what the input says about its variables.
type vars struct {
	ok        bool       // NAMES could be read
	names     *nameIndex // NAMES
	namesAt   int        // line of NAMES statement
	created   []string   // new variables from DEFINE, in order
	latent    map[string]bool
	include   map[string]int // variable -> line of the option listing it
	exclude   map[string]bool
	usev      []string // USEVARIABLES as written (expanded), nil if absent
	usevStmt  *statement
	manual    string // reason Ninety leaves USEVARIABLES alone
	transform bool   // a DATA command creates variables NAMES doesn't list
	modelRef  []ref  // variable references in model sections
	hasModel  bool
}

type ref struct {
	name  string // as written, or "a-b" for a range
	names []string
	line  int
	known bool
}

func (d *doc) readVars() *vars {
	v := &vars{latent: map[string]bool{}, include: map[string]int{}, exclude: map[string]bool{}}
	vs := d.section("VARIABLE")
	if vs == nil {
		v.manual = "there is no VARIABLE command"
		return v
	}
	for i := range vs.stmts {
		st := &vs.stmts[i]
		opt, val := option(st.text(), varOptions)
		switch {
		case opt == "NAMES":
			n, ok := expandNames(val)
			v.names, v.ok, v.namesAt = newIndex(n), ok, st.firstLine()
		case opt == "USEVARIABLES":
			v.usevStmt = st
		case opt == "CLASSES":
			for _, t := range listTokens(stripParens(val)) {
				v.latent[strings.ToUpper(t.name)] = true
			}
		}
	}
	if v.names == nil || !v.ok || len(v.names.names) == 0 {
		v.ok = false
		if v.manual == "" {
			v.manual = "NAMES could not be read"
		}
		return v
	}
	ix := v.names

	// DEFINE: new variables.
	if ds := d.section("DEFINE"); ds != nil {
		for _, st := range ds.stmts {
			t := st.text()
			if doLoopRe.MatchString(t) || strings.Contains(t, "#") {
				v.manual = "DEFINE uses a DO loop"
				continue
			}
			if m := defineRe.FindStringSubmatch(t + " "); m != nil {
				n := m[1]
				if !ix.has(n) && !containsFold(v.created, n) {
					v.created = append(v.created, n)
				}
			}
		}
	}

	// Option lists in VARIABLE.
	for i := range vs.stmts {
		st := &vs.stmts[i]
		opt, val := option(st.text(), varOptions)
		if manualOpts[opt] {
			v.manual = opt + " is used"
		}
		if opt == "USEVARIABLES" {
			v.usev = d.expandList(val, ix, v)
			continue
		}
		if !includeOpts[opt] && !excludeOpts[opt] {
			continue
		}
		list := val
		if opt != "SUBPOPULATION" {
			list = stripParens(val)
		}
		for _, n := range d.expandList(list, ix, v) {
			if includeOpts[opt] {
				if _, seen := v.include[n]; !seen {
					v.include[n] = st.firstLine()
				}
			} else {
				v.exclude[strings.ToUpper(n)] = true
			}
		}
	}

	// DATA IMPUTATION: imputed variables are analysis variables.
	if di := d.section("DATA IMPUTATION"); di != nil {
		for _, st := range di.stmts {
			if opt, val := option(st.text(), []string{"IMPUTE"}); opt == "IMPUTE" {
				for _, n := range d.expandList(stripParens(val), ix, v) {
					if _, seen := v.include[n]; !seen {
						v.include[n] = st.firstLine()
					}
				}
			}
		}
	}

	// Latent variables defined in the model.
	for _, s := range d.sections {
		if !s.isModel() {
			continue
		}
		for _, st := range s.stmts {
			t := cleanModel(st.text())
			if strings.TrimSpace(t) != "" {
				v.hasModel = true
			}
			lhs := ""
			rest := t
			if k := strings.Index(t, "|"); k >= 0 {
				lhs, rest = t[:k]+" ", t[k+1:]
			}
			if loc := byRe.FindStringIndex(rest); loc != nil {
				lhs += rest[:loc[0]]
			}
			for _, tk := range listTokens(lhs) {
				if a, b, isRange := strings.Cut(tk.name, "-"); isRange {
					for _, n := range numericRange(a, b) {
						v.latent[strings.ToUpper(n)] = true
					}
					v.latent[strings.ToUpper(a)] = true
					v.latent[strings.ToUpper(b)] = true
					continue
				}
				if !modelKeywords[strings.ToUpper(tk.name)] {
					v.latent[strings.ToUpper(tk.name)] = true
				}
			}
		}
	}

	// Variable references in the model, including MODEL INDIRECT.
	for _, s := range d.sections {
		if !s.isModel() && s.name != "MODEL INDIRECT" {
			continue
		}
		for _, st := range s.stmts {
			t := cleanModel(st.text())
			t = strings.ReplaceAll(t, "|", " ")
			for _, tk := range listTokens(t) {
				if modelKeywords[strings.ToUpper(tk.name)] {
					continue
				}
				r := ref{name: tk.name, line: st.lineAt(tk.off)}
				if names, ok := ix.expandRef(tk.name); ok {
					r.names, r.known = names, true
				} else if containsFold(v.created, tk.name) {
					r.names, r.known = []string{canonical(v.created, tk.name)}, true
				} else if a, b, isRange := strings.Cut(tk.name, "-"); isRange {
					// A range of latent or created variables.
					r.known = (v.latent[strings.ToUpper(a)] || containsFold(v.created, a)) &&
						(v.latent[strings.ToUpper(b)] || containsFold(v.created, b))
					for _, n := range numericRange(a, b) {
						if containsFold(v.created, n) {
							r.names = append(r.names, canonical(v.created, n))
						}
					}
				} else if v.latent[strings.ToUpper(tk.name)] {
					r.known = true
				}
				v.modelRef = append(v.modelRef, r)
			}
		}
	}

	// Situations where the model does not list every analysis variable.
	if a := d.section("ANALYSIS"); a != nil {
		for _, st := range a.stmts {
			if opt, val := option(st.text(), []string{"TYPE"}); opt == "TYPE" {
				if m := typeMixRe.FindString(val); m != "" {
					v.manual = "TYPE = " + strings.ToUpper(m)
				}
			}
		}
	}
	switch {
	case d.has("MONTECARLO"):
		v.manual = "this is a Monte Carlo input"
	case d.has("DATA WIDETOLONG"), d.has("DATA LONGTOWIDE"), d.has("DATA TWOPART"),
		d.has("DATA MISSING"), d.has("DATA SURVIVAL"), d.has("DATA COHORT"):
		v.manual = "a DATA transformation creates new variables"
		v.transform = true
	case !v.hasModel:
		v.manual = "there is no MODEL"
	}
	return v
}

// expandList expands a USEVARIABLES-style list against NAMES and the created variables.
func (d *doc) expandList(val string, ix *nameIndex, v *vars) []string {
	var out []string
	for _, t := range listTokens(val) {
		if names, ok := ix.expandRef(t.name); ok {
			out = append(out, names...)
			continue
		}
		if containsFold(v.created, t.name) {
			out = append(out, canonical(v.created, t.name))
			continue
		}
		if a, b, isRange := strings.Cut(t.name, "-"); isRange {
			for _, n := range numericRange(a, b) {
				if ix.has(n) {
					out = append(out, ix.names[ix.pos[strings.ToUpper(n)]])
				} else if containsFold(v.created, n) {
					out = append(out, canonical(v.created, n))
				}
			}
		}
	}
	return out
}

// wanted returns the variables the analysis uses: NAMES order first, then new DEFINE variables.
func (v *vars) wanted() []string {
	use := map[string]bool{}
	for _, r := range v.modelRef {
		for _, n := range r.names {
			use[strings.ToUpper(n)] = true
		}
	}
	for n := range v.include {
		use[strings.ToUpper(n)] = true
	}
	var out []string
	for _, n := range v.names.names {
		u := strings.ToUpper(n)
		if use[u] && !v.exclude[u] {
			out = append(out, n)
			delete(use, u)
		}
	}
	for _, n := range v.created {
		if use[strings.ToUpper(n)] {
			out = append(out, n)
		}
	}
	return out
}

// defaultUse is what Mplus analyzes without USEVARIABLES: all NAMES except special roles.
func (v *vars) defaultUse() []string {
	var out []string
	for _, n := range v.names.names {
		if !v.exclude[strings.ToUpper(n)] {
			out = append(out, n)
		}
	}
	return out
}

// compress writes a variable list with ranges for runs like y1 y2 ... y9.
func compress(list []string, ix *nameIndex) []string {
	var out []string
	for i := 0; i < len(list); {
		j := i
		for j+1 < len(list) && consecutive(list[j], list[j+1], ix) {
			j++
		}
		if j-i >= 2 {
			out = append(out, list[i]+"-"+list[j])
		} else {
			out = append(out, list[i:j+1]...)
		}
		i = j + 1
	}
	return out
}

// consecutive: same prefix, next number, and next to each other in NAMES.
func consecutive(a, b string, ix *nameIndex) bool {
	pa, okA := ix.pos[strings.ToUpper(a)]
	pb, okB := ix.pos[strings.ToUpper(b)]
	if !okA || !okB || pb != pa+1 {
		return false
	}
	r := numericRange(a, b)
	return len(r) == 2 && r[1] == b
}

func containsFold(list []string, s string) bool {
	for _, x := range list {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}

func canonical(list []string, s string) string {
	for _, x := range list {
		if strings.EqualFold(x, s) {
			return x
		}
	}
	return s
}

func sortedKeys(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
