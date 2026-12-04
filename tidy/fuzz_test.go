package tidy

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var autoBlockRe = regexp.MustCompile(`(?ims)^[ \t]*! Ninety keeps USEVARIABLES up to date[^\n]*\n[^;]*;`)

// meaning reduces an input to what Mplus acts on: code without comments, the
// USEVARIABLES block Ninety maintains, quotes and whitespace.
func meaning(src string) string {
	src = strings.ReplaceAll(strings.ReplaceAll(src, "\r\n", "\n"), "\r", "\n")
	src = autoBlockRe.ReplaceAllString(src, "")
	info := scanLines(strings.Split(src, "\n"))
	var b strings.Builder
	for _, li := range info {
		b.WriteString(li.code)
		b.WriteByte('\n') // keeps bytes of neighbouring lines from forming one character
	}
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '"' || r == '\n' {
			return -1
		}
		return r
	}, b.String())
}

func seeds(f *testing.F) {
	files, _ := filepath.Glob("../testdata/*.inp")
	ex, _ := filepath.Glob(filepath.Join(os.Getenv("NINETY_EXAMPLES"), "*.inp"))
	for _, p := range append(files, ex...) {
		if b, err := os.ReadFile(p); err == nil {
			f.Add(string(b))
		}
	}
	long := strings.Repeat("item1 ", 30)
	for _, s := range []string{
		"",
		"\n",
		"TITLE:",
		"VARIABLE: NAMES = " + long + ";\nMODEL: f BY item1;\n",
		"VARIABLE: NAMES = a b;\r\nMODEL: a ON b;",
		"VARIABLE: NAMES = a b;\rMODEL: a ON b;\r",
		"!* " + long + long + "\n" + long + " *!\nVARIABLE: NAMES = a b;\nMODEL: a ON b;\n",
		"DATA: FILE = \"C:\\a b\\" + strings.Repeat("x", 120) + ".dat\";\n",
		"DATA: FILE = " + strings.Repeat("/very/long", 12) + "/d.dat; ! " + long + "\n",
		"TITLE: " + strings.Repeat("a", 200) + "\nMODEL: y ON x;\n",
		"TITLE:\t" + strings.Repeat("word ", 25) + "model: x\nVARIABLE: NAMES = y x;\nMODEL: y ON x;\n",
		"VARIABLE: NAMES = é ñ ü;\nMODEL: é ON ñ; ! ünïcödé " + long + "\n",
		"VARIABLE: NAMES = y1-y3 x;\nDEFINE: z = y1 + y2;\n  DO(1,3) w# = y#;\nMODEL: y1 ON z x;\n",
		"VARIABLE: NAMES = a\"b c;\nMODEL: c ON a;\n",
		"MODEL: f BY y1-y5 (p1-p5) ! \"quoted ! inside\" " + long + "\n",
	} {
		f.Add(s)
	}
}

func FuzzTidy(f *testing.F) {
	seeds(f)
	f.Fuzz(func(t *testing.T, src string) {
		r := Tidy(src, Options{})
		// Stable: a second pass changes nothing.
		if r2 := Tidy(r.Text, Options{}); r2.Text != r.Text {
			t.Fatalf("not idempotent\n--- first\n%s\n--- second\n%s", r.Text, r2.Text)
		}
		// Every line fits, or Ninety says which one doesn't.
		flagged := map[int]bool{}
		for _, p := range r.Problems {
			if strings.HasPrefix(p.Msg, "Line is") {
				flagged[p.Line] = true
			}
		}
		for i, l := range strings.Split(strings.ReplaceAll(strings.ReplaceAll(r.Text, "\r\n", "\n"), "\r", "\n"), "\n") {
			if len(l) > MaxLine && !flagged[i+1] {
				t.Fatalf("line %d is %d long and not reported: %q", i+1, len(l), l)
			}
		}
		// What Mplus acts on stays the same, apart from the USEVARIABLES Ninety writes.
		if meaning(src) != meaning(r.Text) {
			t.Fatalf("meaning changed\n--- in\n%q\n--- out\n%q", src, r.Text)
		}
	})
}
