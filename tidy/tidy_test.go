package tidy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func lines(s string) []string { return strings.Split(strings.TrimRight(s, "\r\n"), "\n") }

func checkFits(t *testing.T, s string) {
	t.Helper()
	for i, l := range lines(strings.ReplaceAll(s, "\r", "")) {
		if len(l) > MaxLine {
			t.Errorf("line %d has %d characters: %q", i+1, len(l), l)
		}
	}
}

func TestExamplesUnchangedAndIdempotent(t *testing.T) {
	files, _ := filepath.Glob("../testdata/*.inp")
	ex, _ := filepath.Glob(filepath.Join(os.Getenv("NINETY_EXAMPLES"), "*.inp"))
	for _, f := range append(files, ex...) {
		b, _ := os.ReadFile(f)
		r := Tidy(string(b), Options{})
		checkFits(t, r.Text)
		if r2 := Tidy(r.Text, Options{}); r2.Text != r.Text || r2.Changed {
			t.Errorf("%s: second tidy changed the file", f)
		}
	}
}

func TestUseVariablesFollowsModel(t *testing.T) {
	in := "DATA: FILE = d.dat;\nVARIABLE: NAMES = id a1-a5 b c;\n  MISSING = ALL (-99);\nMODEL: f BY a1-a3;\n  f ON b;\n"
	r := Tidy(in, Options{})
	if !strings.Contains(r.Text, Marker) || !strings.Contains(r.Text, "USEVARIABLES = a1-a3 b;") {
		t.Fatalf("no USEVARIABLES:\n%s", r.Text)
	}
	// The model changes: the list follows, the marker stays.
	edited := strings.Replace(r.Text, "f ON b;", "f ON b c;", 1)
	r2 := Tidy(edited, Options{})
	if !strings.Contains(r2.Text, "USEVARIABLES = a1-a3 b c;") || strings.Count(r2.Text, Marker) != 1 {
		t.Fatalf("not updated:\n%s", r2.Text)
	}
	// Without the marker, the list is the user's and stays as written.
	hand := strings.Replace(r2.Text, Marker+"\n", "", 1)
	hand = strings.Replace(hand, "f ON b c;", "f ON b;", 1)
	r3 := Tidy(hand, Options{})
	if !strings.Contains(r3.Text, "USEVARIABLES = a1-a3 b c;") {
		t.Fatalf("hand-written list changed:\n%s", r3.Text)
	}
	if !strings.Contains(fmtProblems(r3), "not in MODEL: c") {
		t.Fatalf("missing warning: %s", fmtProblems(r3))
	}
}

func TestDefineVariablesGoLast(t *testing.T) {
	in := "VARIABLE: NAMES = x z y w;\nDEFINE: xz = x*z;\nMODEL: y ON x xz;\n"
	r := Tidy(in, Options{})
	if !strings.Contains(r.Text, "USEVARIABLES = x y xz;") {
		t.Fatalf("got:\n%s", r.Text)
	}
}

func TestNoListWhenEverythingIsUsed(t *testing.T) {
	in := "VARIABLE: NAMES = y x1 x2 clus;\n  CLUSTER = clus;\nANALYSIS: TYPE = TWOLEVEL;\nMODEL: %WITHIN%\n  y ON x1 x2;\n"
	if r := Tidy(in, Options{}); r.Changed {
		t.Fatalf("changed:\n%s", r.Text)
	}
}

func TestMixtureLeftAlone(t *testing.T) {
	in := "VARIABLE: NAMES = id y1-y6;\n  CLASSES = c (3);\nANALYSIS: TYPE = MIXTURE;\nMODEL: %OVERALL%\n  y1 WITH y2;\n"
	if r := Tidy(in, Options{}); r.Changed {
		t.Fatalf("changed:\n%s", r.Text)
	}
}

func TestLongPathSplitsInsideQuotes(t *testing.T) {
	p := `C:\Users\someone\OneDrive - University\Projects\Motivation study 2026\data\wave2_cleaned_final_version.dat`
	r := Tidy("DATA: FILE = "+p+";\nVARIABLE: NAMES = y x;\nMODEL: y ON x;\n", Options{})
	checkFits(t, r.Text)
	ls := lines(r.Text)
	joined := ""
	for _, l := range ls[:3] {
		joined += l
		if strings.HasSuffix(l, `";`) {
			break
		}
	}
	if !strings.Contains(joined, `"`+p+`"`) {
		t.Fatalf("path not intact when lines are joined:\n%s", r.Text)
	}
	for _, l := range ls[1:] {
		if strings.HasPrefix(l, " ") && !strings.HasPrefix(strings.TrimSpace(l), "VARIABLE") && strings.Contains(joined, l) {
			t.Fatalf("continuation of a path starts with a blank: %q", l)
		}
	}
}

func TestCRLFKept(t *testing.T) {
	in := "TITLE: " + strings.Repeat("word ", 30) + "\r\nVARIABLE: NAMES = y x;\r\nMODEL: y ON x;\r\n"
	r := Tidy(in, Options{})
	if strings.Count(r.Text, "\r\n") != strings.Count(r.Text, "\n") {
		t.Fatalf("mixed line endings: %q", r.Text)
	}
}

func TestTypoAndSemicolon(t *testing.T) {
	in := "VARIABLE: NAMES = anxiety motiv grade\n  MISSING = ALL (-99);\nMODEL: motiv ON anxety\n  grade ON motiv;\n"
	got := fmtProblems(Tidy(in, Options{}))
	for _, want := range []string{"Did you mean anxiety", "L1 Missing semicolon", "L3 Missing semicolon"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
}

func TestHeaderNeverStartsAContinuation(t *testing.T) {
	in := "TITLE: " + strings.Repeat("x", 70) + " this model: one\nVARIABLE: NAMES = y x;\nMODEL: y ON x;\n"
	r := Tidy(in, Options{})
	for _, l := range lines(r.Text)[1:] {
		if n, _ := headerOf(l); n == "MODEL THIS" {
			t.Fatalf("continuation reads as a command: %q", l)
		}
	}
}

func fmtProblems(r Result) string {
	var b strings.Builder
	for _, p := range r.Problems {
		b.WriteString("L")
		b.WriteString(strings.TrimSpace(strings.Repeat(" ", 0)))
		b.WriteString(itoa(p.Line))
		b.WriteString(" ")
		b.WriteString(p.Msg)
		b.WriteString(" | ")
	}
	return b.String()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}

// Regression tests from the full checkup (December 2026).

func TestFormulaWithSlashIsNotAPath(t *testing.T) {
	long := strings.Repeat("a1 + ", 14)
	for _, sec := range []string{"DEFINE", "MODEL CONSTRAINT"} {
		in := "VARIABLE: NAMES = a1 t1;\nMODEL: a1 ON t1 (p1);\n" + sec + ":\n  ratio = (" + long + "a1)/(" + long + "t1);\n"
		r := Tidy(in, Options{})
		if strings.Contains(r.Text, `"`) {
			t.Fatalf("%s formula quoted like a path:\n%s", sec, r.Text)
		}
		checkFits(t, r.Text)
	}
}

func TestManyNamesIsFast(t *testing.T) {
	var b strings.Builder
	b.WriteString("VARIABLE: NAMES =")
	for i := 0; i < 3000; i++ {
		b.WriteString(" v" + itoa(i+1))
	}
	b.WriteString(";\nMODEL: f BY v1-v3000;\n")
	start := testingNow()
	Tidy(b.String(), Options{})
	if d := testingSince(start); d > 2e9 {
		t.Fatalf("3,000 names took %v", d)
	}
}

func TestUseVariablesSharingALineIsLeftAlone(t *testing.T) {
	in := "VARIABLE:\n  " + Marker + "\n  NAMES = y1 y2 y3 x; USEVARIABLES = y1\n    x;\nMODEL: y1 ON x y2;\n"
	r := Tidy(in, Options{})
	if !strings.Contains(r.Text, "NAMES = y1 y2 y3 x;") {
		t.Fatalf("NAMES lost:\n%s", r.Text)
	}
}

func TestStrayQuoteInTitle(t *testing.T) {
	in := "TITLE: a 12\" ruler\nVARIABLE: NAMES = a1-a5 b;\nMODEL: f BY a1-a3;\n"
	r := Tidy(in, Options{})
	if !strings.Contains(r.Text, "USEVARIABLES = a1-a3;") {
		t.Fatalf("quote in the title stopped the rest of the file being read:\n%s", r.Text)
	}
}

func TestBlockCommentStaysClosedWhenWrapped(t *testing.T) {
	long := strings.Repeat("word ", 30)
	in := "!* " + long + "\n" + long + "*!\nVARIABLE: NAMES = y x;\nMODEL: y ON x;\n"
	r := Tidy(in, Options{})
	checkFits(t, r.Text)
	if meaning(in) != meaning(r.Text) {
		t.Fatalf("block comment broken:\n%s", r.Text)
	}
}

func TestPathWithAccentsIsNotCutInsideACharacter(t *testing.T) {
	p := `C:\Users\someone\Documents\` + strings.Repeat("Résultats_", 9) + `\data.dat`
	r := Tidy("DATA: FILE = \""+p+"\";\nVARIABLE: NAMES = y x;\nMODEL: y ON x;\n", Options{})
	for _, l := range lines(r.Text) {
		if !utf8Valid(l) {
			t.Fatalf("line cut inside a character: %q", l)
		}
	}
}

func TestNetworkDataFileIsNotOpened(t *testing.T) {
	opened := false
	opt := Options{Dir: ".", ReadHead: func(string) ([]byte, error) { opened = true; return nil, nil }}
	for _, f := range []string{`\\server\share\d.dat`, `//server/share/d.dat`, `CON`, `/dev/stdin`} {
		Tidy("DATA: FILE = "+f+";\nVARIABLE: NAMES = y x;\nMODEL: y ON x;\n", opt)
		if opened {
			t.Fatalf("opened %s", f)
		}
	}
}

func TestCarriageReturnOnlyFile(t *testing.T) {
	in := "TITLE: " + strings.Repeat("word ", 25) + "\rVARIABLE: NAMES = y x;\rMODEL: y ON x;\r"
	r := Tidy(in, Options{})
	if strings.Contains(r.Text, "\n") || !strings.HasSuffix(r.Text, "\r") {
		t.Fatalf("line endings changed: %q", r.Text)
	}
}

func testingNow() time.Time                  { return time.Now() }
func testingSince(t time.Time) time.Duration { return time.Since(t) }
func utf8Valid(s string) bool                { return utf8.ValidString(s) }

func TestByteOrderMarkRemoved(t *testing.T) {
	r := Tidy("\ufeffTITLE: t\nVARIABLE: NAMES = y x;\nMODEL: y ON x;\n", Options{})
	if strings.HasPrefix(r.Text, "\ufeff") || !r.Changed {
		t.Fatalf("BOM kept: %q", r.Text)
	}
}

func TestHeaderRowInData(t *testing.T) {
	opt := Options{Dir: ".", ReadHead: func(string) ([]byte, error) { return []byte("y1 y2\n1 2\n"), nil }}
	r := Tidy("DATA: FILE = d.dat;\nVARIABLE: NAMES = y1 y2;\nMODEL: y1 ON y2;\n", opt)
	if !strings.Contains(fmtProblems(r), "header row") {
		t.Fatalf("header row missed: %s", fmtProblems(r))
	}
	opt.ReadHead = func(string) ([]byte, error) { return []byte("1.5 -2e-3\n"), nil }
	if r := Tidy("DATA: FILE = d.dat;\nVARIABLE: NAMES = y1 y2;\nMODEL: y1 ON y2;\n", opt); len(r.Problems) != 0 {
		t.Fatalf("numbers flagged: %s", fmtProblems(r))
	}
}

func TestNoDataCountAfterMissingSemicolon(t *testing.T) {
	opt := Options{Dir: ".", ReadHead: func(string) ([]byte, error) { return []byte("1 2 3\n"), nil }}
	r := Tidy("DATA: FILE = d.dat;\nVARIABLE: NAMES = y1 y2 y3\n  MISSING = ALL (-99);\nMODEL: y1 ON y2;\n", opt)
	if got := fmtProblems(r); strings.Contains(got, "NAMES lists") || !strings.Contains(got, "Missing semicolon") {
		t.Fatalf("got %s", got)
	}
}

func TestMisplacedModel(t *testing.T) {
	src := "DATA: FILE = d.dat;\nVARIABLE: NAMES = y1-y4 x;\nMODEL: f BY y1-y4;\nOUTPUT: STDYX;\n  f ON x;\n"
	r := Tidy(src, Options{})
	found := false
	for _, p := range r.Problems {
		if strings.Contains(p.Msg, "not under OUTPUT") {
			found = true
		}
	}
	if !found {
		t.Errorf("no problem for the model line under OUTPUT: %+v", r.Problems)
	}
	if r := Tidy("DATA: FILE = d.dat;\nVARIABLE: NAMES = y1-y4 x;\nANALYSIS: ESTIMATOR = MLR;\nMODEL: f BY y1-y4;\nOUTPUT: STDYX MODINDICES(3.84);\n", Options{}); r.Errors() != 0 {
		t.Errorf("false alarm: %+v", r.Problems)
	}
}
