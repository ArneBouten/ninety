package tidy

import "strings"

// Span marks a statement in the source: lines are 0-based, columns are byte offsets,
// End is the position just after the statement's last code character (before any ';').
type Span struct {
	StartLine, StartCol int
	EndLine, EndCol     int
}

// Info is what an input says about its data and variables, read without changing it.
type Info struct {
	DataFile     string // value of DATA: FILE, quotes removed; "" when absent
	DataFileSpan *Span  // the FILE statement, nil when absent
	DataEnd      int    // last line of the DATA section's code, -1 when there is no DATA command

	HasVariable  bool // a VARIABLE command exists
	VariableLine int  // line of the VARIABLE header, -1 when absent
	HasNames     bool
	Names        []string // expanded NAMES, nil when absent or unreadable
	HasMissing   bool
	MissingValue string // value of MISSING as written
	HasUsev      bool

	// Used holds the analysis variables when Ninety can tell them: USEVARIABLES as written,
	// or the variables the model needs. Nil when NAMES are missing or Ninety leaves
	// USEVARIABLES to the user (mixture models, Monte Carlo, DATA transformations).
	Used []string
	// Manual is the reason Used is nil, in Ninety's words.
	Manual string
}

// Inspect reads an input's DATA and VARIABLE commands.
func Inspect(src string) Info {
	norm := strings.ReplaceAll(strings.ReplaceAll(src, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(norm, "\n")
	d := parse(lines)
	info := Info{DataEnd: -1, VariableLine: -1}

	if ds := d.section("DATA"); ds != nil {
		info.DataEnd = ds.header
		for _, p := range ds.pieces {
			if strings.TrimSpace(p.text) != "" && p.line > info.DataEnd {
				info.DataEnd = p.line
			}
		}
		for _, st := range ds.stmts {
			opt, val := option(st.text(), []string{"FILE"})
			if opt != "FILE" {
				continue
			}
			info.DataFile = unquote(strings.TrimSpace(strings.ReplaceAll(val, "\n", "")))
			info.DataFileSpan = spanOf(st)
		}
	}

	vs := d.section("VARIABLE")
	if vs != nil {
		info.HasVariable = true
		info.VariableLine = vs.header
		for _, st := range vs.stmts {
			opt, val := option(st.text(), varOptions)
			switch opt {
			case "NAMES":
				info.HasNames = true
			case "MISSING":
				info.HasMissing = true
				info.MissingValue = strings.TrimSpace(val)
			case "USEVARIABLES":
				info.HasUsev = true
			}
		}
	}
	v := d.readVars()
	if v.ok && v.names != nil {
		info.Names = append([]string(nil), v.names.names...)
		switch {
		case v.usev != nil:
			info.Used = v.usev
		case v.manual != "":
			info.Manual = v.manual
		default:
			ok := true
			for _, r := range v.modelRef {
				ok = ok && r.known
			}
			if ok {
				info.Used = v.wanted()
			}
		}
	} else {
		info.Manual = v.manual
	}
	return info
}

func spanOf(st statement) *Span {
	var first, last *piece
	for i := range st.pieces {
		p := &st.pieces[i]
		if strings.TrimSpace(p.text) == "" {
			continue
		}
		if first == nil {
			first = p
		}
		last = p
	}
	if first == nil {
		return nil
	}
	lead := len(first.text) - len(strings.TrimLeft(first.text, " \t"))
	trimmed := strings.TrimRight(last.text, " \t")
	return &Span{
		StartLine: first.line, StartCol: first.col + lead,
		EndLine: last.line, EndCol: last.col + len(trimmed),
	}
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}
