package prep

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// setup copies data files from ../data/testdata into a fresh folder.
func setup(t *testing.T, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join("..", "data", "testdata", f))
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(dir, f), b, 0o644)
	}
	return dir
}

func prepare(t *testing.T, dir, name, src string) *Result {
	t.Helper()
	p := filepath.Join(dir, name)
	os.WriteFile(p, []byte(src), 0o644)
	r, err := Prepare(p, src)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func has(t *testing.T, text, re string) {
	t.Helper()
	if !regexp.MustCompile(re).MatchString(text) {
		t.Errorf("full input lacks %s:\n%s", re, text)
	}
}

func lacks(t *testing.T, text, re string) {
	t.Helper()
	if regexp.MustCompile(re).MatchString(text) {
		t.Errorf("full input has %s:\n%s", re, text)
	}
}

func noLongLines(t *testing.T, text string) {
	t.Helper()
	for i, l := range strings.Split(text, "\n") {
		if len(l) > 90 {
			t.Errorf("line %d has %d characters: %s", i+1, len(l), l)
		}
	}
}

const savModel = `TITLE: Need frustration, a title that is long enough to run past the ninety characters Mplus reads
DATA: FILE = plain.sav;
ANALYSIS: ESTIMATOR = MLR;
MODEL: f BY autf1 teacher_support edad_años;
OUTPUT: STDYX;
`

func TestSavShortInput(t *testing.T) {
	dir := setup(t, "plain.sav")
	r := prepare(t, dir, "cfa.inp", savModel)
	if r.Errors() > 0 || len(r.Questions) > 0 {
		t.Fatalf("problems %+v questions %+v", r.Problems, r.Questions)
	}
	full := r.Full
	has(t, full, `(?m)^DATA: FILE = \.ninety[\\/]plain\.dat;`)
	has(t, full, `NAMES = id teachsup autf1 edadanos big;`)
	has(t, full, `MISSING = \.;`)
	has(t, full, `USEVARIABLES = teachsup autf1 edadanos;`)
	has(t, full, `f BY autf1 teachsup edadanos;`)
	has(t, full, `TITLE: Need frustration, a title`) // TITLE keeps the user's words
	lacks(t, full, `Ninety keeps`)
	noLongLines(t, full)
	dat, err := os.ReadFile(filepath.Join(dir, Dir, "plain.dat"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(dat)), "\r\n")
	if len(lines) != 57 || len(strings.Fields(lines[0])) != 5 {
		t.Fatalf("plain.dat: %d rows, first %q", len(lines), lines[0])
	}
	if f := strings.Fields(lines[5]); f[2] != "." { // autf1 -999 declared missing in SPSS
		t.Errorf("row 6: %v", f)
	}
	if r.Data == nil || r.Data.Rows != 57 || len(r.Data.Vars) != 7 {
		t.Fatalf("data info %+v", r.Data)
	}
	used := 0
	for _, v := range r.Data.Vars {
		if v.Used {
			used++
		}
	}
	if used != 3 {
		t.Errorf("%d variables marked used", used)
	}
	if _, err := os.Stat(r.FullPath); err != nil {
		t.Error(err)
	}
	if b, _ := os.ReadFile(r.FullPath); !strings.Contains(string(b), "\r\n") {
		t.Error("full input should have CRLF line ends")
	}
}

func TestCacheAndChange(t *testing.T) {
	dir := setup(t, "excel_es.csv")
	src := "DATA: FILE = excel_es.csv;\nMODEL: edad ON satisfac;\n"
	prepare(t, dir, "m.inp", src)
	dat := filepath.Join(dir, Dir, "excel_es.dat")
	st1, _ := os.Stat(dat)
	time.Sleep(20 * time.Millisecond)
	prepare(t, dir, "m.inp", src)
	st2, _ := os.Stat(dat)
	if !st1.ModTime().Equal(st2.ModTime()) {
		t.Error("unchanged data was converted again")
	}
	future := time.Now().Add(time.Hour)
	os.Chtimes(filepath.Join(dir, "excel_es.csv"), future, future)
	prepare(t, dir, "m.inp", src)
	st3, _ := os.Stat(dat)
	if st3.ModTime().Equal(st2.ModTime()) {
		t.Error("changed data was not converted again")
	}
}

func TestQuestionAndAnswer(t *testing.T) {
	dir := setup(t, "excel_es.csv")
	src := "DATA: FILE = excel_es.csv;\nMODEL: edad ON ingreso;\n"
	r := prepare(t, dir, "m.inp", src)
	if len(r.Questions) != 1 || r.Questions[0].Code != -999 || r.Questions[0].Rows != 2 {
		t.Fatalf("questions %+v", r.Questions)
	}
	if err := Answer(filepath.Join(dir, "m.inp"), "excel_es.csv", -999, true); err != nil {
		t.Fatal(err)
	}
	r = prepare(t, dir, "m.inp", src)
	if len(r.Questions) != 0 {
		t.Fatalf("asked again: %+v", r.Questions)
	}
	dat, _ := os.ReadFile(filepath.Join(dir, Dir, "excel_es.dat"))
	if strings.Contains(string(dat), "-999") {
		t.Errorf("-999 still in data:\n%s", dat)
	}
	has(t, r.Full, `MISSING = \.;`)

	// A model without the variables that hold -999 asks nothing.
	dir2 := setup(t, "excel_es.csv")
	r = prepare(t, dir2, "m.inp", "DATA: FILE = excel_es.csv;\nMODEL: satisfac ON id;\n")
	if len(r.Questions) != 0 {
		t.Errorf("asked about variables the model doesn't use: %+v", r.Questions)
	}
}

func TestTextColumnInModel(t *testing.T) {
	dir := setup(t, "r_write.csv")
	r := prepare(t, dir, "m.inp", "DATA: FILE = r_write.csv;\nMODEL: x1 ON grp;\n")
	if r.Errors() == 0 || !strings.Contains(r.Problems[0].Msg, `grp holds text ("a" in row 2`) {
		t.Fatalf("problems %+v", r.Problems)
	}
	r = prepare(t, dir, "m.inp", "DATA: FILE = r_write.csv;\nMODEL: x1 ON x2;\n")
	if r.Errors() > 0 {
		t.Fatalf("problems %+v", r.Problems)
	}
	has(t, r.Full, `NAMES = x1 x2;`)
}

func TestMissingDataFile(t *testing.T) {
	dir := t.TempDir()
	r := prepare(t, dir, "m.inp", "DATA: FILE = gone.sav;\nMODEL: a ON b;\n")
	if r.Errors() != 1 || r.Problems[0].Line != 1 || !strings.Contains(r.Problems[0].Msg, "gone.sav isn't in") {
		t.Fatalf("%+v", r.Problems)
	}
}

func TestUserNamesAndMissing(t *testing.T) {
	dir := setup(t, "plain.sav")
	src := "DATA: FILE = plain.sav;\nVARIABLE: NAMES = autf1 id;\n  MISSING = ALL (-99);\nMODEL: autf1 ON id;\n"
	r := prepare(t, dir, "m.inp", src)
	if r.Errors() > 0 {
		t.Fatalf("%+v", r.Problems)
	}
	dat, _ := os.ReadFile(filepath.Join(dir, Dir, "plain.dat"))
	first := strings.Split(string(dat), "\r\n")
	if len(strings.Fields(first[0])) != 2 || strings.Fields(first[5])[0] != "-99" {
		t.Errorf("data: %q %q", first[0], first[5])
	}
	r = prepare(t, dir, "m.inp", "DATA: FILE = plain.sav;\nVARIABLE: NAMES = autf1 nothere;\nMODEL: autf1 ON nothere;\n")
	if r.Errors() == 0 || !strings.Contains(r.Problems[0].Msg, "nothere, which isn't in plain.sav") {
		t.Errorf("%+v", r.Problems)
	}
}

func TestDatFileGoesAsItIs(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "my data")
	os.MkdirAll(sub, 0o755)
	os.WriteFile(filepath.Join(sub, "d.dat"), []byte("1 2\n3 4\n"), 0o644)
	r := prepare(t, dir, "m.inp", "DATA: FILE = my data/d.dat;\nVARIABLE: NAMES = a b;\nMODEL: a ON b;\n")
	if r.Errors() > 0 {
		t.Fatalf("%+v", r.Problems)
	}
	has(t, r.Full, `FILE = my data/d.dat;`)
	noLongLines(t, r.Full)
}

func TestNoVariableCommand(t *testing.T) {
	dir := setup(t, "tab.txt")
	r := prepare(t, dir, "m.inp", "TITLE: t\nDATA: FILE = tab.txt;\nMODEL: a ON b c;\n")
	has(t, r.Full, `(?m)^VARIABLE:\n  NAMES = a b c;\n  MISSING = \.;`)
}

func TestExport(t *testing.T) {
	dir := setup(t, "plain.sav")
	p := filepath.Join(dir, "cfa.inp")
	os.WriteFile(p, []byte(savModel), 0o644)
	out, err := Export(p, savModel, true)
	if err != nil {
		t.Fatal(err)
	}
	full, _ := os.ReadFile(filepath.Join(out, "cfa.inp"))
	has(t, string(full), `NAMES = teachsup autf1 edadanos;`)
	has(t, string(full), `FILE = plain\.dat;`)
	dat, _ := os.ReadFile(filepath.Join(out, "plain.dat"))
	if n := len(strings.Fields(strings.Split(string(dat), "\r\n")[0])); n != 3 {
		t.Errorf("export data has %d columns", n)
	}
	cb, _ := os.ReadFile(filepath.Join(out, "codebook.txt"))
	for _, want := range []string{"teachsup  Perceived teacher support  [teacher_support in plain.sav]", "1 = Not at all"} {
		if !strings.Contains(string(cb), want) {
			t.Errorf("codebook lacks %q:\n%s", want, cb)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "id")); err == nil {
		t.Error("stray file")
	}
	// All variables.
	out, err = Export(p, savModel, false)
	if err != nil {
		t.Fatal(err)
	}
	full, _ = os.ReadFile(filepath.Join(out, "cfa.inp"))
	has(t, string(full), `NAMES = id teachsup autf1 edadanos big;`)
}

func TestDuplicateIDs(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "d.csv"), []byte("pid,x,y\n1,2,3\n2,3,4\n3,4,5\n4,1,1\n5,2,2\n6,3,3\n7,4,4\n8,5,5\n9,6,6\n9,1,2\n10,2,2\n"), 0o644)
	r := prepare(t, dir, "m.inp", "DATA: FILE = d.csv;\nVARIABLE: IDVARIABLE = pid;\nMODEL: x ON y;\n")
	if r.Errors() == 0 || !strings.Contains(r.Problems[0].Msg, "same value twice (9)") {
		t.Fatalf("%+v", r.Problems)
	}
}

func TestOriginalNamesInModel(t *testing.T) {
	dir := setup(t, "excel_es.csv")
	r := prepare(t, dir, "m.inp", "DATA: FILE = excel_es.csv;\nMODEL: edad ON satisfacción; ! satisfacción stays in comments\n")
	has(t, r.Full, `edad ON satisfac; ! satisfacción stays`)
}

func TestCRLFAndNoData(t *testing.T) {
	dir := t.TempDir()
	r := prepare(t, dir, "m.inp", "TITLE: x\r\nMONTECARLO: NAMES = y1-y4; NOBSERVATIONS = 500; NREPS = 10;\r\nMODEL POPULATION: f BY y1-y4*.7; f@1; y1-y4*.51;\r\nMODEL: f BY y1-y4*.7;\r\n")
	if r.Data != nil || r.Errors() > 0 {
		t.Fatalf("%+v %+v", r.Data, r.Problems)
	}
}

func TestHugeVariance(t *testing.T) {
	dir := setup(t, "plain.sav")
	r := prepare(t, dir, "m.inp", "DATA: FILE = plain.sav;\nMODEL: autf1 ON big;\n")
	if r.Errors() == 0 || !strings.Contains(r.Problems[0].Msg, "big has a variance of") || !strings.Contains(r.Problems[0].Msg, "big = big/") {
		t.Fatalf("%+v", r.Problems)
	}
	r = prepare(t, dir, "m.inp", "DATA: FILE = plain.sav;\nVARIABLE: CATEGORICAL = big;\nMODEL: autf1 ON big;\n")
	for _, p := range r.Problems {
		if strings.Contains(p.Msg, "variance") {
			t.Fatalf("categorical variable flagged: %+v", p)
		}
	}
}

func TestBetweenVaries(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "d.csv"), []byte("school,size,y,x\n1,300,2,1\n1,300,3,2\n2,150,1,1\n2,160,4,3\n3,90,2,2\n"), 0o644)
	r := prepare(t, dir, "m.inp", "DATA: FILE = d.csv;\nVARIABLE: CLUSTER = school; BETWEEN = size;\nANALYSIS: TYPE = TWOLEVEL;\nMODEL: %WITHIN% y ON x; %BETWEEN% y ON size;\n")
	if r.Errors() == 0 || !strings.Contains(r.Problems[0].Msg, "size is on the BETWEEN list but differs within school 2 (150 and 160") {
		t.Fatalf("%+v", r.Problems)
	}
}

func TestOldExcel(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "d.xls"), []byte("\xd0\xcf\x11\xe0"), 0o644)
	r := prepare(t, dir, "m.inp", "DATA: FILE = d.xls;\nMODEL: y ON x;\n")
	if r.Errors() == 0 || !strings.Contains(r.Problems[0].Msg, "Save d.xls as .xlsx or .csv") {
		t.Fatalf("%+v", r.Problems)
	}
}

func TestMixtureNeedsUsev(t *testing.T) {
	dir := setup(t, "plain.sav")
	r := prepare(t, dir, "m.inp", "DATA: FILE = plain.sav;\nVARIABLE: CLASSES = c(2);\nANALYSIS: TYPE = MIXTURE;\nMODEL: %OVERALL%\n  [autf1];\n")
	if r.Errors() == 0 || !strings.Contains(r.Problems[0].Msg, "Add USEVARIABLES: TYPE = MIXTURE") {
		t.Fatalf("%+v", r.Problems)
	}
	r = prepare(t, dir, "m.inp", "DATA: FILE = plain.sav;\nVARIABLE: USEVARIABLES = autf1 edadanos; CLASSES = c(2);\nANALYSIS: TYPE = MIXTURE;\nMODEL: %OVERALL%\n")
	if r.Errors() > 0 {
		t.Fatalf("%+v", r.Problems)
	}
}

func TestProblemLineAfterInsertedNames(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "d.csv"), []byte("y1,y2,y3,y4,x\n1,2,3,4,5\n2,3,4,5,6\n3,4,5,6,8\n"), 0o644)
	src := "DATA: FILE = d.csv;\nMODEL: f BY y1-y4;\nOUTPUT: STDYX;\n\n  f ON x;\n"
	res, err := Prepare(filepath.Join(dir, "m.inp"), src)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Problems {
		if strings.Contains(p.Msg, "not under OUTPUT") {
			if p.Line != 5 {
				t.Errorf("line %d, want 5", p.Line)
			}
			return
		}
	}
	t.Errorf("no problem reported: %+v", res.Problems)
}

func TestSyntaxWithDataProblem(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "d.csv"), []byte("y1,y2,y3,grp\n1,2,3,a\n2,3,4,b\n3,4,6,a\n"), 0o644)
	src := "DATA: FILE = d.csv;\nVARIABLE: USEVARIABLES = y1-y3 grp;\nMODEL: f BY y1-y3\n  f ON grp;\n"
	res, _ := Prepare(filepath.Join(dir, "m.inp"), src)
	var text, semi bool
	for _, p := range res.Problems {
		text = text || strings.Contains(p.Msg, "holds text")
		semi = semi || strings.HasPrefix(p.Msg, "Missing semicolon") && p.Line == 3
	}
	if !text || !semi {
		t.Errorf("want both problems: %+v", res.Problems)
	}
}

func TestCheckWritesNothing(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "d.csv"), []byte("y1,y2,y3,y4,x\n1,2,3,4,5\n2,3,4,5,6\n3,4,5,6,8\n"), 0o644)
	ps, err := Check(filepath.Join(dir, "m.inp"), "DATA: FILE = d.csv;\nMODEL: f BY y1-y4;\n  f ON z;\n")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range ps {
		found = found || strings.Contains(p.Msg, "z") && p.Line == 3
	}
	if !found {
		t.Errorf("unknown z not reported on line 3: %+v", ps)
	}
	if _, err := os.Stat(filepath.Join(dir, Dir, "d.dat")); err == nil {
		t.Error("Check wrote the data")
	}
	for _, p := range ps {
		if strings.Contains(p.Msg, "Can't find the data file") {
			t.Errorf("complains about the data it didn't write: %s", p.Msg)
		}
	}
}

func TestUnknownNameWithTextColumn(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "d.csv"), []byte("y1,y2,y3,grp\n1,2,3,a\n2,3,4,b\n3,4,6,a\n"), 0o644)
	ps, _ := Check(filepath.Join(dir, "m.inp"), "DATA: FILE = d.csv;\nMODEL: f BY y1-y3;\n  f ON grp agee;\n")
	var text, unknown bool
	for _, p := range ps {
		text = text || strings.Contains(p.Msg, "holds text")
		unknown = unknown || strings.Contains(p.Msg, "agee") && p.Line == 3
	}
	if !text || !unknown {
		t.Errorf("want the text column and the unknown name: %+v", ps)
	}
}
