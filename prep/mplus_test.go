//go:build mplus

package prep

// Runs prepared inputs through a real Mplus: go test -tags mplus ./prep
// with NINETY_MPLUS pointing at Mplus.exe (default C:\Program Files\Mplus\Mplus.exe).

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func mplus(t *testing.T) string {
	p := os.Getenv("NINETY_MPLUS")
	if p == "" {
		p = `C:\Program Files\Mplus\Mplus.exe`
	}
	if _, err := os.Stat(p); err != nil {
		t.Skip("Mplus not found")
	}
	return p
}

func runMplus(t *testing.T, r *Result) string {
	t.Helper()
	dir := filepath.Dir(r.Input)
	rel, _ := filepath.Rel(dir, r.FullPath)
	cmd := exec.Command(mplus(t), rel, filepath.Base(r.OutPath))
	cmd.Dir = dir
	cmd.CombinedOutput()
	out, err := os.ReadFile(r.OutPath)
	if err != nil {
		t.Fatalf("no output: %v", err)
	}
	return string(out)
}

func observations(t *testing.T, out string) string {
	m := regexp.MustCompile(`Number of observations\s+(\d+)`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no observations in output:\n%s", out[:min(len(out), 3000)])
	}
	return m[1]
}

func clean(t *testing.T, out string) {
	t.Helper()
	for _, bad := range []string{"*** ERROR", "exceeded 90 characters", "Invalid symbol", "terminated"} {
		if strings.Contains(out, bad) && !strings.Contains(out, "TERMINATED NORMALLY") {
			t.Errorf("output has %q", bad)
		}
		if bad == "*** ERROR" && strings.Contains(out, bad) {
			i := strings.Index(out, bad)
			t.Fatalf("Mplus error:\n%s", out[i:min(len(out), i+600)])
		}
	}
}

func TestMplusSav(t *testing.T) {
	for _, f := range []string{"plain.sav", "bytecode.sav", "zlib.zsav"} {
		t.Run(f, func(t *testing.T) {
			dir := setup(t, f)
			src := strings.Replace(savModel, "plain.sav", f, 1)
			r := prepare(t, dir, "cfa.inp", src)
			out := runMplus(t, r)
			clean(t, out)
			if n := observations(t, out); n != "57" {
				t.Errorf("%s observations, want 57", n)
			}
		})
	}
}

func TestMplusCSVAfterAnswer(t *testing.T) {
	dir := setup(t, "excel_es.csv")
	src := "DATA: FILE = excel_es.csv;\nMODEL: ingreso ON edad;\nANALYSIS: ESTIMATOR = ML;\n"
	Answer(filepath.Join(dir, "m.inp"), "excel_es.csv", -999, true)
	r := prepare(t, dir, "m.inp", src)
	out := runMplus(t, r)
	clean(t, out)
	if n := observations(t, out); n != "2" {
		t.Errorf("%s observations, want 2 (two rows have -999)", n)
	}
}

func TestMplusXlsx(t *testing.T) {
	dir := setup(t, "scores.xlsx")
	r := prepare(t, dir, "m.inp", "DATA: FILE = scores.xlsx;\nMODEL: Puntutot ON Grupo;\n")
	if r.Errors() > 0 {
		t.Fatalf("%+v", r.Problems)
	}
	out := runMplus(t, r)
	clean(t, out)
	if n := observations(t, out); n != "36" {
		t.Errorf("%s observations, want 36 (4 rows have NA)", n)
	}
}

func TestMplusLongPathsAndAccents(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "Análisis de datos con un nombre de carpeta muy largo", "Ola 1 (octubre)")
	os.MkdirAll(dir, 0o755)
	b, _ := os.ReadFile(filepath.Join("..", "data", "testdata", "plain.sav"))
	os.WriteFile(filepath.Join(dir, "datos con espacios.sav"), b, 0o644)
	src := strings.Replace(savModel, "plain.sav", "datos con espacios.sav", 1)
	r := prepare(t, dir, "modelo final.inp", src)
	out := runMplus(t, r)
	clean(t, out)
	if n := observations(t, out); n != "57" {
		t.Errorf("%s observations", n)
	}
	// A plain .dat in a subfolder with a long, accented name.
	sub := filepath.Join(dir, "datos exportados desde SPSS para Mplus en noviembre")
	os.MkdirAll(sub, 0o755)
	os.WriteFile(filepath.Join(sub, "d.dat"), []byte("1 2\n2 3\n3 5\n4 4\n5 6\n"), 0o644)
	r = prepare(t, dir, "dat.inp", "DATA: FILE = \"datos exportados desde SPSS para Mplus en noviembre/d.dat\";\nVARIABLE: NAMES = a b;\nMODEL: a ON b;\n")
	out = runMplus(t, r)
	clean(t, out)
	if n := observations(t, out); n != "5" {
		t.Errorf("%s observations", n)
	}
}

func TestMplusExportRunsAlone(t *testing.T) {
	dir := setup(t, "plain.sav")
	p := filepath.Join(dir, "cfa.inp")
	os.WriteFile(p, []byte(savModel), 0o644)
	out, err := Export(p, savModel, true)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(mplus(t), "cfa.inp", "cfa.out")
	cmd.Dir = out
	cmd.CombinedOutput()
	o, _ := os.ReadFile(filepath.Join(out, "cfa.out"))
	clean(t, string(o))
	if n := observations(t, string(o)); n != "57" {
		t.Errorf("%s observations", n)
	}
}
