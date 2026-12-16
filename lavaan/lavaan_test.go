package lavaan

import (
	"strings"
	"testing"
)

func TestConvert(t *testing.T) {
	src := `model <- '
  # measurement
  aut =~ autf1 + autf2 + autf3 + autf4
  com =~ NA*comf1 + comf2 + comf3
  com ~~ 1*com
  # structure
  eng ~ a*aut + b*com + sex
  eng ~ 1
  autf1 ~~ autf2
  eng ~~ eng
  u1 | t1 + t2
  ind := a*b
  a == b
'`
	if !Looks(src) {
		t.Fatal("should look like lavaan")
	}
	r := Convert(src)
	got := r.Text(true)
	for _, want := range []string{
		"MODEL:\n  ! measurement\n  aut BY autf1 autf2 autf3 autf4;",
		"  com BY comf1* comf2 comf3;",
		"  com@1;",
		"  eng ON sex;\n  eng ON aut (a);\n  eng ON com (b);",
		"  [eng];",
		"  autf1 WITH autf2;",
		"  eng;",
		"  [u1$1 u1$2];",
		"MODEL CONSTRAINT:\n  NEW(ind);\n  ind = a*b;\n  a = b;",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestNotLavaan(t *testing.T) {
	if Looks("MODEL: f BY y1-y4;\n  f ON x;") {
		t.Error("Mplus syntax taken for lavaan")
	}
}

func TestContinuationAndFixed(t *testing.T) {
	r := Convert("f =~ y1 + y2 +\n  y3 + 0.8*y4\ny5 + y6 ~ start(0.3)*x + 0*z")
	got := r.Text(false)
	for _, want := range []string{"f BY y1 y2 y3 y4@0.8;", "y5 y6 ON x*0.3 z@0;"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestGroupValues(t *testing.T) {
	r := Convert("f =~ c(1,1)*y1 + y2")
	if len(r.Model) != 0 || len(r.Notes) == 0 || !strings.Contains(r.Notes[0], "group") {
		t.Errorf("%+v", r)
	}
}

func TestCallOptions(t *testing.T) {
	src := "model <- '\n  f =~ y1 + y2 + y3\n'\nfit <- cfa(model, data = d, ordered = c(\"y1\", \"y2\", \"y3\"), estimator = \"wlsmv\", std.lv = TRUE)"
	r := Convert(src)
	if got := r.Text(false); !strings.Contains(got, "f BY y1 y2 y3;") {
		t.Errorf("model: %s", got)
	}
	all := strings.Join(r.Notes, "\n")
	for _, want := range []string{"CATEGORICAL = y1 y2 y3;", "ESTIMATOR = WLSMV;", "std.lv"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in notes:\n%s", want, all)
		}
	}
	if n := Convert("model <- '\n  f =~ y1 + y2 + y3\n'").Notes; len(n) != 0 {
		t.Errorf("notes without a call: %v", n)
	}
}
