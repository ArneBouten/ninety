package tidy

import (
	"fmt"
	"regexp"
	"strings"
)

// wrap rewrites every line longer than MaxLine. Lines that fit stay exactly as they are.
func (r *Result) wrap(lines []string) []string {
	info := scanLines(lines)
	// File paths are only split in DATA and SAVEDATA. Elsewhere a value with a /
	// is a formula (DEFINE, MODEL CONSTRAINT), and quotes would break it.
	pathOK := make([]bool, len(lines))
	for _, s := range parse(lines).sections {
		ok := s.name == "SAVEDATA" || s.name == "DATA" || strings.HasPrefix(s.name, "DATA ")
		for _, p := range s.pieces {
			pathOK[p.line] = ok
		}
	}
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
			repl, isPath = wrapCode(ln, li, pathOK[i])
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
func wrapCode(ln string, li lineInfo, pathOK bool) ([]string, bool) {
	indent := leading(ln)
	code, comment := ln, ""
	if li.commentAt >= 0 {
		code, comment = ln[:li.commentAt], ln[li.commentAt:]
	}
	code = strings.TrimRight(code, " \t")

	// A block comment (!* ... *!) runs on over the next lines without '!', and it must
	// stay after the code on its line, or the code would end up inside it.
	block := strings.HasPrefix(comment, "!*")
	var commentLines []string
	switch {
	case comment == "":
	case block:
		commentLines = wrapWords(comment, indent, "")
	default:
		commentLines = wrapWords(strings.TrimLeft(comment, "!"), indent, "! ")
	}
	if strings.TrimSpace(code) == "" {
		return commentLines, false
	}
	codeLines := []string{code}
	isPath := false
	if len(code) > MaxLine {
		codeLines, isPath = wrapAtoms(code, indent, pathOK)
		if codeLines == nil {
			return nil, false
		}
	}
	if block {
		return append(codeLines, commentLines...), isPath
	}
	return append(commentLines, codeLines...), isPath
}

var pathValRe = regexp.MustCompile(`(?i)(?:=|\bIS\b)[ \t]*("[^"]*"|[^";]*[\\/][^";]*)`)

// atoms splits code at blanks, keeping quoted strings and file paths whole.
func atoms(code string, pathOK bool) []string {
	var out []string
	var cur strings.Builder
	inQ := false
	whole := map[int]int{} // start -> end of a path value that must stay one atom
	for _, m := range pathValRe.FindAllStringSubmatchIndex(code, -1) {
		if !pathOK {
			break
		}
		v := strings.TrimRight(code[m[2]:m[3]], " \t")
		if strings.ContainsAny(v, `\/`) {
			whole[m[2]] = m[2] + len(v)
		}
	}
	for i := 0; i < len(code); i++ {
		if end, ok := whole[i]; ok && !inQ {
			if cur.Len() > 0 { // "FILE=path": the path becomes an atom of its own
				out = append(out, cur.String())
				cur.Reset()
			}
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

func wrapAtoms(code, indent string, pathOK bool) ([]string, bool) {
	as := atoms(code, pathOK)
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
		if !looksLikePath(as, 0) {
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
		if pathOK && looksLikePath(as, i) && len(cont)+len(a) > MaxLine {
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

// looksLikePath: a value after = or IS that holds a folder separator and, apart from
// its own outer quotes, no quote characters.
func looksLikePath(as []string, i int) bool {
	a := as[i]
	core := strings.Trim(strings.TrimRight(a, ";"), `"`)
	if !strings.ContainsAny(core, `\/`) || len(a) <= 20 || strings.Contains(core, `"`) || i == 0 {
		return false
	}
	prev := strings.ToUpper(as[i-1])
	return strings.HasSuffix(prev, "=") || prev == "IS" || prev == "ARE"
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
			// Never cut inside a multi-byte character such as é in a folder name.
			for cut > 1 && cut < len(rest) && rest[cut]&0xC0 == 0x80 {
				cut--
			}
		}
		out = append(out, line+rest[:cut])
		rest = rest[cut:]
		line = ""
	}
	return append(out, line+rest)
}
