package data

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
)

type expected struct {
	Rows           int        `json:"rows"`
	Names          []string   `json:"names"`
	TeacherSupport []*float64 `json:"teacher_support"`
	Autf1          []*float64 `json:"autf1"`
	Edad           []*float64 `json:"edad"`
	Big            []float64  `json:"big"`
}

func same(t *testing.T, what string, got []float64, want []*float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d values, want %d", what, len(got), len(want))
	}
	for i := range got {
		switch {
		case want[i] == nil && !math.IsNaN(got[i]):
			t.Fatalf("%s row %d: %v, want missing", what, i+1, got[i])
		case want[i] != nil && math.Abs(got[i]-*want[i]) > 1e-9:
			t.Fatalf("%s row %d: %v, want %v", what, i+1, got[i], *want[i])
		}
	}
}

func TestSav(t *testing.T) {
	raw, _ := os.ReadFile("testdata/expected.json")
	var e expected
	if err := json.Unmarshal(raw, &e); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"plain.sav", "bytecode.sav", "zlib.zsav"} {
		t.Run(f, func(t *testing.T) {
			ds, err := Read("testdata/" + f)
			if err != nil {
				t.Fatal(err)
			}
			if ds.Rows != e.Rows {
				t.Fatalf("rows %d, want %d", ds.Rows, e.Rows)
			}
			var names []string
			for _, v := range ds.Vars {
				names = append(names, v.Name)
			}
			if strings.Join(names, ",") != strings.Join(e.Names, ",") {
				t.Fatalf("names %v, want %v", names, e.Names)
			}
			same(t, "teacher_support", ds.Column(ds.Index("teacher_support")), e.TeacherSupport)
			same(t, "autf1", ds.Column(ds.Index("autf1")), e.Autf1)
			same(t, "edad", ds.Column(ds.Index("edad_años")), e.Edad)
			bigs := make([]*float64, len(e.Big))
			for i := range e.Big {
				bigs[i] = &e.Big[i]
			}
			same(t, "big", ds.Column(ds.Index("big")), bigs)

			ts := ds.Vars[ds.Index("teacher_support")]
			if ts.Label != "Perceived teacher support" || ts.Mplus != "teachsup" {
				t.Errorf("teacher_support: label %q, Mplus name %q", ts.Label, ts.Mplus)
			}
			if v := ds.Vars[ds.Index("edad_años")]; v.Mplus != "edadanos" || v.Label != "Edad en años" {
				t.Errorf("edad_años: Mplus name %q, label %q", v.Mplus, v.Label)
			}
			a := ds.Vars[ds.Index("autf1")]
			if len(a.ValueLabels) != 3 {
				t.Errorf("autf1 value labels: %v", a.ValueLabels)
			}
			if !ds.Vars[ds.Index("school")].Text || !ds.Vars[ds.Index("comment")].Text {
				t.Error("string variables should be text")
			}
		})
	}
}

func TestExcelCSV(t *testing.T) {
	ds, err := Read("testdata/excel_es.csv")
	if err != nil {
		t.Fatal(err)
	}
	if ds.Rows != 4 || len(ds.Vars) != 4 {
		t.Fatalf("rows %d vars %d", ds.Rows, len(ds.Vars))
	}
	if ds.Vars[2].Name != "satisfacción" || ds.Vars[2].Mplus != "satisfac" {
		t.Errorf("name %q -> %q", ds.Vars[2].Name, ds.Vars[2].Mplus)
	}
	inc := ds.Column(3)
	if inc[0] != 1234.5 || inc[2] != 2000 || inc[3] != -999 {
		t.Errorf("ingreso %v", inc)
	}
	if ds.Column(1)[0] != 15.5 || !math.IsNaN(ds.Column(2)[2]) || !math.IsNaN(ds.Column(2)[3]) {
		t.Errorf("edad %v satisf %v", ds.Column(1), ds.Column(2))
	}
	s := ds.Suspects(ds.NumericCols())
	if len(s) != 1 || s[0].Code != -999 || s[0].Rows != 2 || len(s[0].Vars) != 2 {
		t.Errorf("suspects %+v", s)
	}
	if len(ds.Notes) < 2 {
		t.Errorf("notes %v", ds.Notes)
	}
}

func TestRCSV(t *testing.T) {
	ds, err := Read("testdata/r_write.csv")
	if err != nil {
		t.Fatal(err)
	}
	if len(ds.Vars) != 3 || ds.Vars[0].Name != "x1" || !ds.Vars[2].Text {
		t.Fatalf("vars %+v", ds.Vars)
	}
	if !math.IsNaN(ds.Column(1)[0]) {
		t.Error("NA should be missing")
	}
}

func TestTabAndSpaces(t *testing.T) {
	ds, err := Read("testdata/tab.txt")
	if err != nil || ds.Rows != 2 || !math.IsNaN(ds.Column(1)[1]) {
		t.Fatalf("tab: %v %+v", err, ds)
	}
	ds, err = Read("testdata/spaces.dat.txt")
	if err != nil || ds.Rows != 3 || ds.Vars[0].Name != "v1" || !math.IsNaN(ds.Column(1)[2]) {
		t.Fatalf("spaces: %v %+v", err, ds)
	}
}

func TestXlsx(t *testing.T) {
	ds, err := Read("testdata/book.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	if ds.Rows != 3 || len(ds.Vars) != 4 || ds.Vars[1].Name != "score" {
		t.Fatalf("%+v", ds)
	}
	if ds.Column(1)[0] != 3.25 || !math.IsNaN(ds.Column(1)[1]) || !math.IsNaN(ds.Column(1)[2]) {
		t.Errorf("score %v", ds.Column(1))
	}
	if !ds.Vars[2].Text || ds.Column(3)[0] != 1 || ds.Column(3)[1] != 0 {
		t.Errorf("note text %v flag %v", ds.Vars[2].Text, ds.Column(3))
	}
}

func TestWriteDat(t *testing.T) {
	ds, _ := Read("testdata/r_write.csv")
	var b bytes.Buffer
	if err := ds.WriteDat(&b, ds.NumericCols()); err != nil {
		t.Fatal(err)
	}
	if got := b.String(); got != "1.5 .\r\n2.5 3\r\n3.5 4\r\n" {
		t.Errorf("got %q", got)
	}
}

func TestMplusName(t *testing.T) {
	for in, want := range map[string]string{
		"teacher_support": "teachsup", "q1": "q1", "1st": "v1st", "x.y": "x_y",
		"Autonomía": "Autonomi", "": "v3", "motivation_aut": "motivaut", "need_frust_aut_1": "needfa1",
	} {
		if got := mplusName(in, 3); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
