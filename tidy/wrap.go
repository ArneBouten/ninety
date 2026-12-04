package tidy

import (
	"fmt"
	"regexp"
	"strings"
)

// wrap rewrites every line longer than MaxLine. Lines that fit stay exactly as they are.
func (r *Result) wrap(lines []string) []string {
	info := scanLines(lines)
	var out []string
	wrapped, paths := 0, 0
	for i, ln := range lines {
		if len(ln) <= MaxLine {
			out = append(out, ln)
			continue
		}
		if t := strings.TrimRight(ln, " \t"); len(t) <= MaxLine {
			out = append(out, t)
			wrapped++
			continue
		}
		li := info[i]
		var repl []string
		var isPath bool
		switch {
		case li.inBlock:
			repl = wrapWords(ln, leading(ln), "")
		case li.quoteStart:
			repl = nil // inside a path that already spans lines
		default:
			repl, isPath = wrapCode(ln, li)
		}
		if repl == nil {
			out = append(out, ln)
			continue
		}
		out = append(out, repl...)
		if isPath {
			paths++
		} else {
			wrapped++
		}
	}
	if wrapped > 0 {
		r.Changes = append(r.Changes, fmt.Sprintf("Wrapped %s over %d characters.", plural(wrapped, "line"), MaxLine))
	}
	if paths > 0 {
		r.Changes = append(r.Changes, fmt.Sprintf("Split %s across lines.", plural(paths, "long file path")))
	}
	return out
}

// wrapWords fills words into lines of at most MaxLine, each starting with indent+prefix.
func wrapWords(text, indent, prefix string) []string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return []string{strings.TrimRight(text, " \t")}
	}
	var out []string
	cur := indent + prefix + words[0]
	for _, w := range words[1:] {
		if len(cur)+1+len(w) > MaxLine {
			out = append(out, cur)
			cur = indent + prefix + w
			continue
		}
		cur += " " + w
	}
	return append(out, cur)
}

// wrapCode wraps a line of code and moves its comment onto lines of its own above it.
func wrapCode(ln string, li lineInfo) ([]string, bool) {
	indent := leading(ln)
	code, comment := ln, ""
	if li.commentAt >= 0 {
		code, comment = ln[:li.commentAt], ln[li.commentAt:]
	}
	code = strings.TrimRight(code, " \t")

	var out []string
	if comment != "" {
		text := strings.TrimLeft(comment, "!")
		if strings.TrimSpace(code) == "" {
			return wrapWords(text, indent, "! "), false
		}
		out = append(out, wrapWords(text, indent, "! ")...)
	}
	if len(code) <= MaxLine {
		return append(out, code), false
	}
	lines, isPath := wrapAtoms(code, indent)
	if lines == nil {
		return nil, false
	}
	return append(out, lines...), isPath
}

var pathValRe = regexp.MustCompile(`(?i)(?:=|\bIS\b)[ \t]*("[^"]*"|[^";]*[\\/][^";]*)`)

// atoms splits code at blanks, keeping quoted strings and file paths whole.
func atoms(code string) []string {
	var out []string
	var cur strings.Builder
	inQ := false
	whole := map[int]int{} // start -> end of a path value that must stay one atom
	for _, m := range pathValRe.FindAllStringSubmatchIndex(code, -1) {
		v := strings.TrimRight(code[m[2]:m[3]], " \t")
		if strings.ContainsAny(v, `\/`) {
			whole[m[2]] = m[2] + len(v)
		}
	}
	for i := 0; i < len(code); i++ {
		if end, ok := whole[i]; ok && !inQ {
			cur.WriteString(code[i:end])
			i = end - 1
			continue
		}
		c := code[i]
		if c == '"' {
			inQ = !inQ
		}
		if !inQ && (c == ' ' || c == '\t') {
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
			continue
		}
		cur.WriteByte(c)
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func wrapAtoms(code, indent string) ([]string, bool) {
	as := atoms(code)
	if len(as) == 0 {
		return nil, false
	}
	cont := indent + "    "
	if strings.Contains(indent, "\t") {
		cont = indent + "  "
	}
	var out []string
	cur := indent + as[0]
	isPath := false
	start := 1
	if len(cur) > MaxLine {
		if !looksLikePath(as[0]) {
			return nil, false
		}
		cur = indent
		start = 0
	}
	for i := start; i < len(as); i++ {
		a := as[i]
		sep := " "
		if strings.TrimSpace(cur) == "" {
			sep = ""
		}
		if len(cur)+len(sep)+len(a) <= MaxLine {
			cur += sep + a
			continue
		}
		if looksLikePath(a) && len(cont)+len(a) > MaxLine {
			// Start the path on this line when there is room for a useful part of it.
			if MaxLine-len(cur) < 20 {
				out = append(out, cur)
				cur = cont
				sep = ""
			}
			pl := splitPath(cur+sep, a)
			out = append(out, pl[:len(pl)-1]...)
			cur = pl[len(pl)-1]
			isPath = true
			continue
		}
		if len(cont)+len(a) > MaxLine {
			return nil, false // a single word longer than a line
		}
		// Never start a line with something Mplus reads as a new command.
		if i > 0 && startsHeader(as[i:]) && strings.Count(strings.TrimSpace(cur), " ") > 0 {
			k := strings.LastIndex(cur, " ")
			moved := cur[k+1:]
			out = append(out, cur[:k])
			cur = cont + moved + " " + a
			continue
		}
		out = append(out, cur)
		cur = cont + a
	}
	return append(out, cur), isPath
}

func startsHeader(rest []string) bool {
	n := len(rest)
	if n > 3 {
		n = 3
	}
	name, _ := headerOf(strings.Join(rest[:n], " "))
	return name != ""
}

func looksLikePath(a string) bool {
	return strings.ContainsAny(a, `\/`) && len(a) > 20
}

// splitPath puts a file path in quotes and breaks it after separators. Mplus joins the
// lines of a quoted path, so continuation lines start in column 1 without blanks.
func splitPath(prefix, atom string) []string {
	tail := ""
	core := atom
	for strings.HasSuffix(core, ";") {
		core = strings.TrimSuffix(core, ";")
		tail += ";"
	}
	core = strings.Trim(core, `"`)
	rest := `"` + core + `"` + tail
	var out []string
	line := prefix
	for len(line)+len(rest) > MaxLine {
		room := MaxLine - len(line)
		cut := -1
		for k := room; k > 0; k-- {
			if k <= len(rest) && (rest[k-1] == '\\' || rest[k-1] == '/') {
				cut = k
				break
			}
		}
		if cut <= 0 {
			cut = room
		}
		out = append(out, line+rest[:cut])
		rest = rest[cut:]
		line = ""
	}
	return append(out, line+rest)
}
